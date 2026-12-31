package com.mahpastes.android.ui.share

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ShareIntentParserTest {
    @Test
    fun allowsOnlySafeShareUriSchemes() {
        assertTrue(ShareIntentParser.isSupportedShareUriScheme("content"))
        assertTrue(ShareIntentParser.isSupportedShareUriScheme("CONTENT"))
        assertTrue(ShareIntentParser.isSupportedShareUriScheme("android.resource"))
        assertFalse(ShareIntentParser.isSupportedShareUriScheme("file"))
        assertFalse(ShareIntentParser.isSupportedShareUriScheme("http"))
        assertFalse(ShareIntentParser.isSupportedShareUriScheme("https"))
        assertFalse(ShareIntentParser.isSupportedShareUriScheme("javascript"))
        assertFalse(ShareIntentParser.isSupportedShareUriScheme(null))
        assertFalse(ShareIntentParser.isSupportedShareUriScheme(""))
    }

    @Test
    fun combinesMultiItemAndScalarSharedTexts() {
        assertEquals(
            "First\n\nSecond",
            ShareIntentParser.combineSharedTexts(listOf("First", "  ", null, "Second"), "Ignored"),
        )
        assertEquals(
            "Scalar fallback",
            ShareIntentParser.combineSharedTexts(listOf("   ", null), "Scalar fallback"),
        )
        assertNull(ShareIntentParser.combineSharedTexts(emptyList(), "   "))
    }

    @Test
    fun tracksRemainingWorkForTextAndPendingTagRetries() {
        val textOnly = ShareReceiveUiState(
            initialized = true,
            payload = IncomingSharePayload(text = "hello"),
            textDraft = "hello",
        )
        assertTrue(textOnly.hasRemainingWork)
        assertFalse(textOnly.copy(textAlreadySaved = true).hasRemainingWork)

        val tagRetryOnly = textOnly.copy(
            textAlreadySaved = true,
            pendingTagRetries = mapOf(42L to listOf(1L, 2L)),
        )
        assertTrue(tagRetryOnly.hasRemainingWork)
    }
}
