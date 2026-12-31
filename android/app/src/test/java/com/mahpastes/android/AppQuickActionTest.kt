package com.mahpastes.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AppQuickActionTest {
    @Test
    fun parsesTrustedAndUntrustedQuickActions() {
        assertEquals(
            AppQuickAction.PasteClipboard(autoSave = false),
            AppQuickAction.parse(AppQuickAction.ACTION_PASTE_CLIPBOARD, trustedInternal = false),
        )
        assertEquals(
            AppQuickAction.PasteClipboard(autoSave = true),
            AppQuickAction.parse(AppQuickAction.ACTION_PASTE_CLIPBOARD, trustedInternal = true),
        )
        assertEquals(AppQuickAction.NewNote, AppQuickAction.parse(AppQuickAction.ACTION_NEW_NOTE))
        assertEquals(AppQuickAction.ScanQr, AppQuickAction.parse(AppQuickAction.ACTION_SCAN_QR))
        assertEquals(AppQuickAction.OpenClip(42L), AppQuickAction.parse(AppQuickAction.ACTION_OPEN_CLIP, 42L))
    }

    @Test
    fun validatesProcessTokenStrictly() {
        assertTrue(AppQuickAction.isTrustedInternalToken(AppQuickAction.processToken))
        assertFalse(AppQuickAction.isTrustedInternalToken(null))
        assertFalse(AppQuickAction.isTrustedInternalToken(""))
        assertFalse(AppQuickAction.isTrustedInternalToken("forged-token"))
    }

    @Test
    fun rejectsInvalidOpenClipIdsAndUnknownActions() {
        assertNull(AppQuickAction.parse(AppQuickAction.ACTION_OPEN_CLIP, -1L))
        assertNull(AppQuickAction.parse(AppQuickAction.ACTION_OPEN_CLIP, 0L))
        assertNull(AppQuickAction.parse("android.intent.action.MAIN"))
        assertNull(AppQuickAction.parse(null))
    }
}
