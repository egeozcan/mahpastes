package com.mahpastes.android.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MahpastesDraftViewModelTest {
    @Test
    fun composeDraftTracksDirtyContentAndClears() {
        val vm = MahpastesDraftViewModel()
        assertNull(vm.composeDraft)

        vm.openComposeDraft(initialText = "", initialSelectedTags = setOf(1L), forceLocalOnly = false)
        assertFalse(vm.composeDraft!!.isDirty)
        assertFalse(vm.composeDraft!!.hasContent)

        vm.updateComposeText("hello across rotation")
        assertTrue(vm.composeDraft!!.isDirty)
        assertTrue(vm.composeDraft!!.hasContent)
        assertEquals("hello across rotation", vm.composeDraft!!.text)

        vm.updateComposeFilename("note.md")
        vm.updateComposeSelectedTags(setOf(1L, 2L))
        assertEquals("note.md", vm.composeDraft!!.filename)
        assertEquals(setOf(1L, 2L), vm.composeDraft!!.selectedTags)

        vm.clearComposeDraft()
        assertNull(vm.composeDraft)
    }

    @Test
    fun composeDraftWithPrepopulatedClipboardProtectsOutsideTap() {
        val vm = MahpastesDraftViewModel()
        vm.openComposeDraft(initialText = "from clipboard", initialSelectedTags = emptySet(), forceLocalOnly = true)
        // Even before typing, non-blank clipboard text is protected from accidental outside-tap dismiss.
        assertTrue(vm.composeDraft!!.hasContent)
        assertFalse(vm.composeDraft!!.isDirty)

        vm.updateComposeText("from clipboard (edited)")
        assertTrue(vm.composeDraft!!.isDirty)
    }

    @Test
    fun clipEditDraftSurvivesAcrossRecompositionAndScopesByClipId() {
        val vm = MahpastesDraftViewModel()
        vm.startClipEdit(clipId = 42L, initialText = "original", baselineHash = "hash1")
        vm.updateClipDraftText(clipId = 42L, text = "edited across rotation")
        // Updates for another clip ID must be ignored.
        vm.updateClipDraftText(clipId = 99L, text = "wrong clip")
        vm.markClipRemoteChanged(clipId = 42L)

        val draft = vm.clipEditDraft!!
        assertEquals(42L, draft.clipId)
        assertEquals("edited across rotation", draft.draftText)
        assertEquals("hash1", draft.baselineHash)
        assertTrue(draft.remoteChangedWhileEditing)

        // Clearing a non-matching clipId keeps the active draft intact.
        vm.clearClipEdit(clipId = 99L)
        assertEquals(42L, vm.clipEditDraft?.clipId)

        vm.clearClipEdit(clipId = 42L)
        assertNull(vm.clipEditDraft)
    }
}
