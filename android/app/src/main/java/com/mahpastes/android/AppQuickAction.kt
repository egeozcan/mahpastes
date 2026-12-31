package com.mahpastes.android

import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64

/**
 * Actions delivered to [MainActivity] from launcher shortcuts, the Quick Settings tile,
 * the home screen widget, or the translucent share sheet's "Save & Open" button.
 */
sealed interface AppQuickAction {
    /**
     * Paste clipboard content. [autoSave] is true ONLY for trusted in-process launches
     * (Quick Settings tile, home screen widget) so an untrusted external intent can
     * never silently auto-save clipboard contents without user confirmation.
     */
    data class PasteClipboard(val autoSave: Boolean) : AppQuickAction
    data object NewNote : AppQuickAction
    data object ScanQr : AppQuickAction
    data class OpenClip(val clipId: Long) : AppQuickAction

    companion object {
        const val ACTION_PASTE_CLIPBOARD = "com.mahpastes.android.ACTION_PASTE_CLIPBOARD"
        const val ACTION_NEW_NOTE = "com.mahpastes.android.ACTION_NEW_NOTE"
        const val ACTION_SCAN_QR = "com.mahpastes.android.ACTION_SCAN_QR"
        const val ACTION_OPEN_CLIP = "com.mahpastes.android.ACTION_OPEN_CLIP"
        const val EXTRA_CLIP_ID = "com.mahpastes.android.EXTRA_CLIP_ID"
        const val EXTRA_INTERNAL_TOKEN = "com.mahpastes.android.EXTRA_INTERNAL_TOKEN"

        /**
         * Ephemeral per-process token attached to intents constructed by trusted
         * internal components ([MahpastesQuickPasteTileService], [MahpastesWidgetProvider],
         * [ShareReceiveActivity]). External callers cannot forge this value.
         */
        internal val processToken: String by lazy {
            val bytes = ByteArray(24)
            SecureRandom().nextBytes(bytes)
            Base64.getUrlEncoder().withoutPadding().encodeToString(bytes)
        }

        fun isTrustedInternalToken(token: String?): Boolean {
            if (token.isNullOrEmpty()) return false
            return MessageDigest.isEqual(
                token.toByteArray(Charsets.UTF_8),
                processToken.toByteArray(Charsets.UTF_8),
            )
        }

        fun parse(
            action: String?,
            clipId: Long = -1L,
            trustedInternal: Boolean = false,
        ): AppQuickAction? = when (action) {
            ACTION_PASTE_CLIPBOARD -> PasteClipboard(autoSave = trustedInternal)
            ACTION_NEW_NOTE -> NewNote
            ACTION_SCAN_QR -> ScanQr
            ACTION_OPEN_CLIP -> if (clipId > 0L) OpenClip(clipId) else null
            else -> null
        }
    }
}
