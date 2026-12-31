package com.mahpastes.android

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.content.ContextCompat
import com.mahpastes.android.ui.MahpastesApp
import com.mahpastes.android.ui.theme.MahpastesTheme

class MainActivity : ComponentActivity() {
    private var pendingQuickAction by mutableStateOf<AppQuickAction?>(null)

    private val notificationPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { /* optional notification permission for background sync indicator */ }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()

        // Only consume launch quick actions on fresh creation (not config-change recreation
        // after it was already consumed).
        if (savedInstanceState == null || !savedInstanceState.getBoolean(KEY_QUICK_ACTION_CONSUMED, false)) {
            handleQuickActionIntent(intent)
        }

        val repo = (application as MahpastesApplication).engineRepository
        repo.ensureStarted()

        setContent {
            MahpastesTheme {
                MahpastesApp(
                    repository = repo,
                    pendingQuickAction = pendingQuickAction,
                    onClearQuickAction = {
                        pendingQuickAction = null
                        clearConsumedQuickActionIntent()
                    },
                    onRequestNotificationPermission = ::requestNotificationPermissionIfNeeded,
                )
            }
        }
    }

    override fun onStart() {
        super.onStart()
        (application as MahpastesApplication).engineRepository.onAppForegrounded()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putBoolean(KEY_QUICK_ACTION_CONSUMED, pendingQuickAction == null)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleQuickActionIntent(intent)
    }

    private fun handleQuickActionIntent(intent: Intent?) {
        if (intent == null) return
        val clipId = intent.getLongExtra(AppQuickAction.EXTRA_CLIP_ID, -1L)
        val token = intent.getStringExtra(AppQuickAction.EXTRA_INTERNAL_TOKEN)
        val trusted = AppQuickAction.isTrustedInternalToken(token)
        val parsed = AppQuickAction.parse(intent.action, clipId, trustedInternal = trusted)
        if (parsed != null) {
            pendingQuickAction = parsed
        }
    }

    private fun clearConsumedQuickActionIntent() {
        val cur = intent ?: return
        val clipId = cur.getLongExtra(AppQuickAction.EXTRA_CLIP_ID, -1L)
        if (AppQuickAction.parse(cur.action, clipId) != null) {
            cur.action = Intent.ACTION_MAIN
            cur.removeExtra(AppQuickAction.EXTRA_CLIP_ID)
            cur.removeExtra(AppQuickAction.EXTRA_INTERNAL_TOKEN)
        }
    }

    private fun requestNotificationPermissionIfNeeded() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val granted = ContextCompat.checkSelfPermission(
                this,
                Manifest.permission.POST_NOTIFICATIONS,
            ) == PackageManager.PERMISSION_GRANTED
            if (!granted) {
                notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
    }

    companion object {
        private const val KEY_QUICK_ACTION_CONSUMED = "mahpastes_quick_action_consumed"

        fun createQuickActionIntent(context: Context, action: String): Intent =
            Intent(context, MainActivity::class.java).apply {
                this.action = action
                putExtra(AppQuickAction.EXTRA_INTERNAL_TOKEN, AppQuickAction.processToken)
                flags = Intent.FLAG_ACTIVITY_NEW_TASK or
                    Intent.FLAG_ACTIVITY_SINGLE_TOP or
                    Intent.FLAG_ACTIVITY_REORDER_TO_FRONT
            }

        fun createOpenClipIntent(context: Context, clipId: Long): Intent =
            Intent(context, MainActivity::class.java).apply {
                action = AppQuickAction.ACTION_OPEN_CLIP
                putExtra(AppQuickAction.EXTRA_CLIP_ID, clipId)
                putExtra(AppQuickAction.EXTRA_INTERNAL_TOKEN, AppQuickAction.processToken)
                flags = Intent.FLAG_ACTIVITY_NEW_TASK or
                    Intent.FLAG_ACTIVITY_SINGLE_TOP or
                    Intent.FLAG_ACTIVITY_REORDER_TO_FRONT
            }
    }
}
