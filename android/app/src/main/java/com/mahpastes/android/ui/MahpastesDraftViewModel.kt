package com.mahpastes.android.ui

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel

/**
 * In-memory draft for the "Save Paste" compose dialog. Held in [MahpastesDraftViewModel]
 * so screen rotation preserves arbitrarily large drafts without hitting Android's
 * 1 MB Binder [android.os.TransactionTooLargeException] limit.
 */
data class ComposePasteDraft(
    val initialText: String = "",
    val text: String = "",
    val filename: String = "",
    val selectedTags: Set<Long> = emptySet(),
    val forceLocalOnly: Boolean = false,
) {
    /** True when the user has typed or changed text/filename relative to initial dialog state. */
    val isDirty: Boolean
        get() = text != initialText || filename.isNotBlank()

    /** True when the dialog contains any non-blank text or filename that should not be lost on accidental outside tap. */
    val hasContent: Boolean
        get() = text.isNotBlank() || filename.isNotBlank()
}

/**
 * In-memory draft for [com.mahpastes.android.ui.pastes.ClipDetailScreen] text editing.
 */
data class ClipEditDraft(
    val clipId: Long,
    val draftText: String,
    val baselineHash: String,
    val remoteChangedWhileEditing: Boolean = false,
)

class MahpastesDraftViewModel : ViewModel() {
    var composeDraft by mutableStateOf<ComposePasteDraft?>(null)
        private set

    var clipEditDraft by mutableStateOf<ClipEditDraft?>(null)
        private set

    fun openComposeDraft(
        initialText: String,
        initialSelectedTags: Set<Long>,
        forceLocalOnly: Boolean = false,
    ) {
        composeDraft = ComposePasteDraft(
            initialText = initialText,
            text = initialText,
            filename = "",
            selectedTags = initialSelectedTags,
            forceLocalOnly = forceLocalOnly,
        )
    }

    fun updateComposeText(text: String) {
        composeDraft = composeDraft?.copy(text = text)
    }

    fun updateComposeFilename(filename: String) {
        composeDraft = composeDraft?.copy(filename = filename)
    }

    fun updateComposeSelectedTags(selectedTags: Set<Long>) {
        composeDraft = composeDraft?.copy(selectedTags = selectedTags)
    }

    fun clearComposeDraft() {
        composeDraft = null
    }

    fun startClipEdit(clipId: Long, initialText: String, baselineHash: String) {
        clipEditDraft = ClipEditDraft(
            clipId = clipId,
            draftText = initialText,
            baselineHash = baselineHash,
            remoteChangedWhileEditing = false,
        )
    }

    fun updateClipDraftText(clipId: Long, text: String) {
        val current = clipEditDraft
        if (current != null && current.clipId == clipId) {
            clipEditDraft = current.copy(draftText = text)
        }
    }

    fun markClipRemoteChanged(clipId: Long) {
        val current = clipEditDraft
        if (current != null && current.clipId == clipId && !current.remoteChangedWhileEditing) {
            clipEditDraft = current.copy(remoteChangedWhileEditing = true)
        }
    }

    fun clearClipEdit(clipId: Long? = null) {
        if (clipId == null || clipEditDraft?.clipId == clipId) {
            clipEditDraft = null
        }
    }
}
