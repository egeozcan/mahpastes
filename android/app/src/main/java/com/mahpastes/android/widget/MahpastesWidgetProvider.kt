package com.mahpastes.android.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.util.Log
import android.view.View
import android.widget.RemoteViews
import com.mahpastes.android.AppQuickAction
import com.mahpastes.android.InternalQuickActionActivity
import com.mahpastes.android.MahpastesApplication
import com.mahpastes.android.MainActivity
import com.mahpastes.android.R
import com.mahpastes.android.core.runCatchingNonCancellation
import com.mahpastes.android.data.Clip
import com.mahpastes.android.data.FormatUtils
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import java.util.concurrent.atomic.AtomicLong

internal data class WidgetRenderDecision(
    val clips: List<Clip>,
    val emptyMessage: String?,
)

/**
 * Lightweight native AppWidget showing quick capture buttons (Paste, Note, QR)
 * and the latest 4 non-archived clips from the embedded Mahpastes engine.
 *
 * Updates are strictly time-bounded (< 4.5s total including HTTP), serialized with
 * a generation counter to prevent out-of-order overwrites, and preserve the last
 * known clip list across transient errors.
 */
class MahpastesWidgetProvider : AppWidgetProvider() {

    override fun onUpdate(
        context: Context,
        appWidgetManager: AppWidgetManager,
        appWidgetIds: IntArray,
    ) {
        if (appWidgetIds.isEmpty()) return
        val pendingResult = goAsync()
        val appContext = context.applicationContext
        val myGeneration = updateGeneration.incrementAndGet()

        widgetScope.launch {
            try {
                // Single bounded budget covering engine wait + HTTP fetch so we always
                // finish well within Android's broadcast execution deadline.
                val fetchResult: FetchOutcome? = withTimeoutOrNull(TOTAL_UPDATE_BUDGET_MS) {
                    val repo = (appContext as? MahpastesApplication)?.engineRepository
                        ?: return@withTimeoutOrNull FetchOutcome.EngineUnavailable
                    val engine = repo.awaitRunningEngine(
                        timeoutMs = ENGINE_WAIT_BUDGET_MS,
                        retryOnFailure = false,
                    ) ?: return@withTimeoutOrNull FetchOutcome.EngineUnavailable
                    runCatchingNonCancellation {
                        engine.api.listClipsBounded(
                            archived = false,
                            limit = MAX_WIDGET_CLIPS,
                            offset = 0,
                            callTimeoutMs = HTTP_BUDGET_MS,
                        ).clips
                    }.fold(
                        onSuccess = { FetchOutcome.Success(it) },
                        onFailure = { FetchOutcome.TransientError },
                    )
                }

                publishMutex.withLock {
                    // Drop stale results if a newer update has already been requested.
                    if (myGeneration < latestPublishedGeneration) return@withLock
                    val decision = resolveRenderDecision(
                        outcome = fetchResult ?: FetchOutcome.TransientError,
                        cachedClips = lastKnownClips,
                    )
                    if (fetchResult is FetchOutcome.Success) {
                        lastKnownClips = fetchResult.clips
                    }
                    latestPublishedGeneration = myGeneration
                    val views = buildRemoteViews(appContext, decision)
                    // Always push the latest snapshot to ALL installed widget instances so
                    // partial-ID broadcasts can never leave another widget stale or suppressed.
                    val allIds = runCatching {
                        appWidgetManager.getAppWidgetIds(
                            ComponentName(appContext, MahpastesWidgetProvider::class.java)
                        )
                    }.getOrNull()?.takeIf { it.isNotEmpty() } ?: appWidgetIds
                    for (widgetId in allIds) {
                        runCatching { appWidgetManager.updateAppWidget(widgetId, views) }
                            .onFailure { Log.w(TAG, "Failed to update widget $widgetId: ${it.message}") }
                    }
                }
            } finally {
                runCatching { pendingResult.finish() }
            }
        }
    }

    internal sealed interface FetchOutcome {
        data class Success(val clips: List<Clip>) : FetchOutcome
        data object EngineUnavailable : FetchOutcome
        data object TransientError : FetchOutcome
    }

    companion object {
        private const val TAG = "MahpastesWidget"
        private const val MAX_WIDGET_CLIPS = 4
        private const val TOTAL_UPDATE_BUDGET_MS = 4_500L
        private const val ENGINE_WAIT_BUDGET_MS = 2_000L
        private const val HTTP_BUDGET_MS = 2_200L

        private val widgetScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
        private val publishMutex = Mutex()
        private val updateGeneration = AtomicLong(0L)
        @Volatile
        private var latestPublishedGeneration = 0L
        @Volatile
        private var lastKnownClips: List<Clip>? = null

        private val ROW_CONTAINER_IDS = intArrayOf(
            R.id.widget_clip_row_0,
            R.id.widget_clip_row_1,
            R.id.widget_clip_row_2,
            R.id.widget_clip_row_3,
        )
        private val ROW_TITLE_IDS = intArrayOf(
            R.id.widget_clip_title_0,
            R.id.widget_clip_title_1,
            R.id.widget_clip_title_2,
            R.id.widget_clip_title_3,
        )
        private val ROW_META_IDS = intArrayOf(
            R.id.widget_clip_meta_0,
            R.id.widget_clip_meta_1,
            R.id.widget_clip_meta_2,
            R.id.widget_clip_meta_3,
        )

        /**
         * Pure decision logic for what to render on success, timeout, or transient failure:
         * retains [cachedClips] on transient failures instead of flashing "No pastes yet".
         */
        internal fun resolveRenderDecision(
            outcome: FetchOutcome,
            cachedClips: List<Clip>?,
        ): WidgetRenderDecision = when (outcome) {
            is FetchOutcome.Success -> {
                if (outcome.clips.isEmpty()) {
                    WidgetRenderDecision(emptyList(), "No pastes yet — tap Paste to save clipboard")
                } else {
                    WidgetRenderDecision(outcome.clips.take(MAX_WIDGET_CLIPS), null)
                }
            }
            is FetchOutcome.EngineUnavailable -> {
                if (!cachedClips.isNullOrEmpty()) {
                    WidgetRenderDecision(cachedClips.take(MAX_WIDGET_CLIPS), null)
                } else {
                    WidgetRenderDecision(emptyList(), "Tap to open Mahpastes")
                }
            }
            is FetchOutcome.TransientError -> {
                if (!cachedClips.isNullOrEmpty()) {
                    WidgetRenderDecision(cachedClips.take(MAX_WIDGET_CLIPS), null)
                } else {
                    WidgetRenderDecision(emptyList(), "Tap Refresh or open Mahpastes")
                }
            }
        }

        /**
         * Best-effort request to refresh all placed Mahpastes widgets.
         * Never throws into callers.
         */
        fun requestUpdate(context: Context) {
            runCatching {
                val appContext = context.applicationContext
                val mgr = AppWidgetManager.getInstance(appContext)
                val ids = mgr.getAppWidgetIds(ComponentName(appContext, MahpastesWidgetProvider::class.java))
                if (ids.isEmpty()) return
                val intent = Intent(appContext, MahpastesWidgetProvider::class.java).apply {
                    action = AppWidgetManager.ACTION_APPWIDGET_UPDATE
                    putExtra(AppWidgetManager.EXTRA_APPWIDGET_IDS, ids)
                }
                appContext.sendBroadcast(intent)
            }.onFailure { err ->
                Log.w(TAG, "Best-effort widget update failed: ${err.message}")
            }
        }

        internal fun formatClipMeta(clip: Clip): String {
            val parts = mutableListOf<String>()
            val typeLabel = when {
                clip.isImage -> "Image"
                clip.isVideo -> "Video"
                clip.isAudio -> "Audio"
                else -> clip.fileExtensionBadge
            }
            parts.add(typeLabel)
            if (clip.size > 0L) {
                parts.add(FormatUtils.formatFileSize(clip.size))
            }
            val rel = FormatUtils.formatRelativeIso(clip.createdAt)
            if (rel.isNotBlank()) {
                parts.add(rel)
            }
            if (clip.tags.isNotEmpty()) {
                parts.add("#${clip.tags.first().name}")
            }
            return parts.joinToString(" · ")
        }

        private fun buildRemoteViews(
            context: Context,
            decision: WidgetRenderDecision,
        ): RemoteViews {
            val views = RemoteViews(context.packageName, R.layout.widget_mahpastes)

            val openAppIntent = Intent(context, MainActivity::class.java).apply {
                flags = Intent.FLAG_ACTIVITY_NEW_TASK or
                    Intent.FLAG_ACTIVITY_SINGLE_TOP or
                    Intent.FLAG_ACTIVITY_REORDER_TO_FRONT
            }
            views.setOnClickPendingIntent(
                R.id.widget_header_title,
                PendingIntent.getActivity(
                    context,
                    44700,
                    openAppIntent,
                    PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
                ),
            )

            // Refresh button targets the non-exported WidgetRefreshReceiver
            val refreshIntent = Intent(context, WidgetRefreshReceiver::class.java)
            views.setOnClickPendingIntent(
                R.id.widget_btn_refresh,
                PendingIntent.getBroadcast(
                    context,
                    44701,
                    refreshIntent,
                    PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
                ),
            )

            // Trusted internal quick action buttons routed via non-exported InternalQuickActionActivity
            // so one-tap Paste continues working reliably even after process death.
            views.setOnClickPendingIntent(
                R.id.widget_btn_paste,
                PendingIntent.getActivity(
                    context,
                    44702,
                    InternalQuickActionActivity.createActionIntent(context, AppQuickAction.ACTION_PASTE_CLIPBOARD),
                    PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
                ),
            )
            views.setOnClickPendingIntent(
                R.id.widget_btn_note,
                PendingIntent.getActivity(
                    context,
                    44703,
                    InternalQuickActionActivity.createActionIntent(context, AppQuickAction.ACTION_NEW_NOTE),
                    PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
                ),
            )
            views.setOnClickPendingIntent(
                R.id.widget_btn_qr,
                PendingIntent.getActivity(
                    context,
                    44704,
                    InternalQuickActionActivity.createActionIntent(context, AppQuickAction.ACTION_SCAN_QR),
                    PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
                ),
            )

            if (decision.clips.isEmpty()) {
                views.setViewVisibility(R.id.widget_empty_text, View.VISIBLE)
                views.setTextViewText(
                    R.id.widget_empty_text,
                    decision.emptyMessage ?: "Tap to open Mahpastes",
                )
                for (rowId in ROW_CONTAINER_IDS) {
                    views.setViewVisibility(rowId, View.GONE)
                }
            } else {
                views.setViewVisibility(R.id.widget_empty_text, View.GONE)
                for (i in 0 until MAX_WIDGET_CLIPS) {
                    val clip = decision.clips.getOrNull(i)
                    if (clip == null) {
                        views.setViewVisibility(ROW_CONTAINER_IDS[i], View.GONE)
                    } else {
                        views.setViewVisibility(ROW_CONTAINER_IDS[i], View.VISIBLE)
                        views.setTextViewText(ROW_TITLE_IDS[i], clip.displayName)
                        views.setTextViewText(ROW_META_IDS[i], formatClipMeta(clip))
                        val openClipIntent = InternalQuickActionActivity.createOpenClipIntent(context, clip.id)
                        val clipRequestCode = 45000 + ((clip.id and 0x7FFF_FFFF).toInt() % 100_000)
                        views.setOnClickPendingIntent(
                            ROW_CONTAINER_IDS[i],
                            PendingIntent.getActivity(
                                context,
                                clipRequestCode,
                                openClipIntent,
                                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
                            ),
                        )
                    }
                }
            }
            return views
        }
    }
}
