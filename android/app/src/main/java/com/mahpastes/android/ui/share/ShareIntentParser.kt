package com.mahpastes.android.ui.share

import android.content.Intent
import android.net.Uri
import androidx.core.content.IntentCompat

data class IncomingSharePayload(
    val text: String? = null,
    val subject: String? = null,
    val uris: List<Uri> = emptyList(),
    val mimeType: String? = null,
    val rejectedUriCount: Int = 0,
    val streamExtractionError: Boolean = false,
) {
    val hasUris: Boolean get() = uris.isNotEmpty()
    val hasText: Boolean get() = !text.isNullOrBlank()
    val isMixed: Boolean get() = hasUris && hasText
}

object ShareIntentParser {
    private val ALLOWED_SCHEMES = setOf("content", "android.resource")

    fun isSupportedShareUriScheme(scheme: String?): Boolean {
        val normalized = scheme?.trim()?.lowercase() ?: return false
        return normalized in ALLOWED_SCHEMES
    }

    internal fun filterValidUris(candidates: List<Uri>): Pair<List<Uri>, Int> {
        val valid = mutableListOf<Uri>()
        var rejected = 0
        for (uri in candidates) {
            if (isSupportedShareUriScheme(uri.scheme)) {
                valid.add(uri)
            } else {
                rejected++
            }
        }
        return valid to rejected
    }

    internal fun combineSharedTexts(
        multiTexts: List<CharSequence?>?,
        scalarText: CharSequence?,
    ): String? {
        val fromList = multiTexts
            ?.mapNotNull { it?.toString()?.takeIf { s -> s.isNotBlank() } }
            ?.takeIf { it.isNotEmpty() }
            ?.joinToString("\n\n")
        if (fromList != null) return fromList
        return scalarText?.toString()?.takeIf { it.isNotBlank() }
    }

    fun extract(intent: Intent?): IncomingSharePayload? {
        if (intent == null) return null
        val subject = runCatching {
            intent.getCharSequenceExtra(Intent.EXTRA_SUBJECT)?.toString()
        }.getOrNull()?.takeIf { it.isNotBlank() }

        return when (intent.action) {
            Intent.ACTION_SEND -> {
                val text = combineSharedTexts(
                    multiTexts = null,
                    scalarText = runCatching { intent.getCharSequenceExtra(Intent.EXTRA_TEXT) }.getOrNull(),
                )
                val streamResult = runCatching {
                    IntentCompat.getParcelableExtra(intent, Intent.EXTRA_STREAM, Uri::class.java)
                }
                val streamError = streamResult.isFailure
                val (validUris, rejected) = filterValidUris(listOfNotNull(streamResult.getOrNull()))
                if (validUris.isEmpty() && text == null) return null
                IncomingSharePayload(
                    text = text,
                    subject = subject,
                    uris = validUris,
                    mimeType = intent.type,
                    rejectedUriCount = rejected,
                    streamExtractionError = streamError,
                )
            }
            Intent.ACTION_SEND_MULTIPLE -> {
                val multiTexts = runCatching {
                    intent.getCharSequenceArrayListExtra(Intent.EXTRA_TEXT)
                }.getOrNull()
                val scalarText = runCatching {
                    intent.getCharSequenceExtra(Intent.EXTRA_TEXT)
                }.getOrNull()
                val text = combineSharedTexts(multiTexts, scalarText)

                val streamResult = runCatching {
                    IntentCompat.getParcelableArrayListExtra(intent, Intent.EXTRA_STREAM, Uri::class.java)
                        ?.filterNotNull()
                        .orEmpty()
                }
                val streamError = streamResult.isFailure
                val (validUris, rejected) = filterValidUris(streamResult.getOrDefault(emptyList()))
                if (validUris.isEmpty() && text == null) return null
                IncomingSharePayload(
                    text = text,
                    subject = subject,
                    uris = validUris,
                    mimeType = intent.type,
                    rejectedUriCount = rejected,
                    streamExtractionError = streamError,
                )
            }
            else -> null
        }
    }
}
