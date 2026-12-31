package com.mahpastes.android

import android.content.Intent
import android.os.Bundle
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import com.mahpastes.android.ui.share.ShareIntentParser
import com.mahpastes.android.ui.share.ShareReceiveOverlay
import com.mahpastes.android.ui.share.ShareReceiveViewModel
import com.mahpastes.android.ui.theme.MahpastesTheme

/**
 * Translucent bottom-sheet Activity for `ACTION_SEND` / `ACTION_SEND_MULTIPLE`.
 * Lets the user save shared text, links, images, or files directly over the calling
 * app without switching tasks, surviving rotation via [ShareReceiveViewModel].
 */
class ShareReceiveActivity : ComponentActivity() {
    private val viewModel: ShareReceiveViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()

        if (!viewModel.uiState.value.initialized) {
            val payload = ShareIntentParser.extract(intent)
            if (payload == null) {
                Toast.makeText(this, "Nothing supported to save", Toast.LENGTH_SHORT).show()
                finish()
                return
            }
            viewModel.initialize(this, payload)
        }

        val repo = (application as MahpastesApplication).engineRepository
        repo.ensureStarted()

        setContent {
            MahpastesTheme {
                ShareReceiveOverlay(
                    repository = repo,
                    viewModel = viewModel,
                    onSavedAndFinish = { message, openClipId ->
                        Toast.makeText(applicationContext, message, Toast.LENGTH_SHORT).show()
                        if (openClipId != null) {
                            startActivity(MainActivity.createOpenClipIntent(this, openClipId))
                        }
                        finish()
                    },
                    onDismiss = { finish() },
                )
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        if (viewModel.uiState.value.saving) {
            Toast.makeText(this, "Please finish or cancel the current save first", Toast.LENGTH_SHORT).show()
            return
        }
        val payload = ShareIntentParser.extract(intent)
        if (payload != null) {
            viewModel.replacePayload(this, payload)
        }
    }
}
