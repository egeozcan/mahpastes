package com.mahpastes.android

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle

/**
 * Non-exported internal trampoline launched by widget [android.app.PendingIntent]s.
 *
 * Because `android:exported="false"` restricts launches strictly to our own UID
 * (including PendingIntents that survive process death), this activity safely mints
 * and attaches the current process's [AppQuickAction.processToken] before forwarding
 * to [MainActivity], preserving one-tap Paste even after process restart while keeping
 * `MainActivity` safe from untrusted external callers.
 */
class InternalQuickActionActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val action = intent?.action
        val clipId = intent?.getLongExtra(AppQuickAction.EXTRA_CLIP_ID, -1L) ?: -1L
        val forward = when (action) {
            AppQuickAction.ACTION_OPEN_CLIP -> {
                if (clipId > 0L) MainActivity.createOpenClipIntent(this, clipId)
                else Intent(this, MainActivity::class.java).apply {
                    flags = Intent.FLAG_ACTIVITY_NEW_TASK or
                        Intent.FLAG_ACTIVITY_SINGLE_TOP or
                        Intent.FLAG_ACTIVITY_REORDER_TO_FRONT
                }
            }
            AppQuickAction.ACTION_PASTE_CLIPBOARD,
            AppQuickAction.ACTION_NEW_NOTE,
            AppQuickAction.ACTION_SCAN_QR -> MainActivity.createQuickActionIntent(this, action)
            else -> Intent(this, MainActivity::class.java).apply {
                flags = Intent.FLAG_ACTIVITY_NEW_TASK or
                    Intent.FLAG_ACTIVITY_SINGLE_TOP or
                    Intent.FLAG_ACTIVITY_REORDER_TO_FRONT
            }
        }
        startActivity(forward)
        finish()
    }

    companion object {
        fun createActionIntent(context: Context, action: String): Intent =
            Intent(context, InternalQuickActionActivity::class.java).apply {
                this.action = action
                data = Uri.parse("mahpastes://internal/action/$action")
            }

        fun createOpenClipIntent(context: Context, clipId: Long): Intent =
            Intent(context, InternalQuickActionActivity::class.java).apply {
                action = AppQuickAction.ACTION_OPEN_CLIP
                putExtra(AppQuickAction.EXTRA_CLIP_ID, clipId)
                // Unique data URI ensures Android PendingIntent never collides across different clip IDs.
                data = Uri.parse("mahpastes://internal/clip/$clipId")
            }
    }
}
