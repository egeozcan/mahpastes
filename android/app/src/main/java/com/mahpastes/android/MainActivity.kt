package com.mahpastes.android

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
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
import com.mahpastes.android.ui.IncomingSharePayload
import com.mahpastes.android.ui.MahpastesApp
import com.mahpastes.android.ui.theme.MahpastesTheme

class MainActivity : ComponentActivity() {
    private var incomingShare by mutableStateOf<IncomingSharePayload?>(null)

    private val notificationPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { /* optional notification permission for background sync indicator */ }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()

        // Only consume the launch share intent on fresh creation (not config-change recreation
        // after it was already consumed).
        if (savedInstanceState == null || !savedInstanceState.getBoolean(KEY_SHARE_CONSUMED, false)) {
            handleIncomingIntent(intent)
        }

        val repo = (application as MahpastesApplication).engineRepository
        repo.ensureStarted()

        setContent {
            MahpastesTheme {
                MahpastesApp(
                    repository = repo,
                    incomingShare = incomingShare,
                    onClearIncomingShare = {
                        incomingShare = null
                        clearConsumedShareIntent()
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
        outState.putBoolean(KEY_SHARE_CONSUMED, incomingShare == null)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleIncomingIntent(intent)
    }

    private fun clearConsumedShareIntent() {
        val cur = intent ?: return
        if (cur.action == Intent.ACTION_SEND || cur.action == Intent.ACTION_SEND_MULTIPLE) {
            cur.action = Intent.ACTION_MAIN
            cur.removeExtra(Intent.EXTRA_TEXT)
            cur.removeExtra(Intent.EXTRA_SUBJECT)
            cur.removeExtra(Intent.EXTRA_STREAM)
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

    @Suppress("DEPRECATION")
    private fun handleIncomingIntent(intent: Intent?) {
        if (intent == null) return
        when (intent.action) {
            Intent.ACTION_SEND -> {
                val streamUri = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    intent.getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java)
                } else {
                    intent.getParcelableExtra(Intent.EXTRA_STREAM)
                }
                val text = intent.getStringExtra(Intent.EXTRA_TEXT)
                val subject = intent.getStringExtra(Intent.EXTRA_SUBJECT)
                if (streamUri != null || !text.isNullOrBlank()) {
                    incomingShare = IncomingSharePayload(
                        text = text,
                        subject = subject,
                        uris = listOfNotNull(streamUri),
                        mimeType = intent.type,
                    )
                }
            }
            Intent.ACTION_SEND_MULTIPLE -> {
                val uris = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM, Uri::class.java)
                } else {
                    intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM)
                }
                if (!uris.isNullOrEmpty()) {
                    incomingShare = IncomingSharePayload(
                        uris = uris,
                        mimeType = intent.type,
                    )
                }
            }
        }
    }

    companion object {
        private const val KEY_SHARE_CONSUMED = "mahpastes_share_consumed"
    }
}
