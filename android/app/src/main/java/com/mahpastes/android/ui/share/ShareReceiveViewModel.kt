package com.mahpastes.android.ui.share

import android.content.Context
import android.net.Uri
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.mahpastes.android.core.AndroidContentHelper
import com.mahpastes.android.core.EngineRepository
import com.mahpastes.android.core.FileMetadata
import com.mahpastes.android.core.RecentTagStore
import com.mahpastes.android.core.RefreshScope
import com.mahpastes.android.core.RunningEngine
import com.mahpastes.android.core.runCatchingNonCancellation
import com.mahpastes.android.data.ShareStatus
import com.mahpastes.android.data.Tag
import com.mahpastes.android.data.TagTreeHelper
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.IOException

data class ShareCompletion(
    val message: String,
    val openClipId: Long?,
)

data class ShareReceiveUiState(
    val initialized: Boolean = false,
    val payload: IncomingSharePayload = IncomingSharePayload(),
    val tags: List<Tag> = emptyList(),
    val shareStatus: ShareStatus = ShareStatus(),
    val tagsReady: Boolean = false,
    val statusLoadError: String? = null,
    // Strictly local-only by default — never auto-select synced tags.
    val selectedTagIds: Set<Long> = emptySet(),
    val recentTagIds: List<Long> = emptyList(),
    val pendingUris: List<Uri> = emptyList(),
    /** Clip IDs already stored on the backend whose tag attachments failed and only need tag retry. */
    val pendingTagRetries: Map<Long, List<Long>> = emptyMap(),
    val uriMetadata: Map<Uri, FileMetadata> = emptyMap(),
    val savedCountTotal: Int = 0,
    val lastSavedClipId: Long? = null,
    val textDraft: String = "",
    val includeMixedText: Boolean = true,
    val textAlreadySaved: Boolean = false,
    val filename: String = "",
    val saving: Boolean = false,
    val saveError: String? = null,
    val completion: ShareCompletion? = null,
) {
    val hasRemainingWork: Boolean
        get() {
            val needUris = payload.hasUris && pendingUris.isNotEmpty()
            val needTagRetries = pendingTagRetries.isNotEmpty()
            val needText = when {
                payload.isMixed -> includeMixedText && !textAlreadySaved && textDraft.isNotBlank()
                !payload.hasUris -> !textAlreadySaved && textDraft.isNotBlank()
                else -> false
            }
            return needUris || needTagRetries || needText
        }
}

/**
 * Activity-scoped ViewModel that owns incoming-share draft state and in-flight upload
 * coroutines so configuration changes (e.g. screen rotation) never cancel uploads,
 * duplicate work, or wipe user edits.
 */
class ShareReceiveViewModel : ViewModel() {
    private val _uiState = MutableStateFlow(ShareReceiveUiState())
    val uiState: StateFlow<ShareReceiveUiState> = _uiState.asStateFlow()

    private var metadataJob: Job? = null
    private var saveJob: Job? = null
    private var tagsLoadedOnce = false

    fun initialize(context: Context, payload: IncomingSharePayload) {
        if (_uiState.value.initialized) return
        replacePayload(context, payload)
    }

    fun replacePayload(context: Context, payload: IncomingSharePayload) {
        if (_uiState.value.saving) return
        metadataJob?.cancel()
        val recent = RecentTagStore.getRecentTagIds(context.applicationContext)
        val prevTags = _uiState.value.tags
        val prevStatus = _uiState.value.shareStatus
        val prevTagsReady = _uiState.value.tagsReady
        val prevStatusErr = _uiState.value.statusLoadError
        _uiState.value = ShareReceiveUiState(
            initialized = true,
            payload = payload,
            tags = prevTags,
            shareStatus = prevStatus,
            tagsReady = prevTagsReady,
            statusLoadError = prevStatusErr,
            recentTagIds = recent,
            pendingUris = payload.uris,
            textDraft = payload.text.orEmpty(),
            includeMixedText = payload.isMixed,
            filename = payload.subject.orEmpty(),
        )
        if (payload.uris.isNotEmpty()) {
            val appCtx = context.applicationContext
            metadataJob = viewModelScope.launch {
                val loadedMeta = withContext(Dispatchers.IO) {
                    payload.uris.associateWith { uri ->
                        runCatching { AndroidContentHelper.queryMetadata(appCtx, uri, payload.mimeType) }
                            .getOrElse { FileMetadata("shared_item", payload.mimeType ?: "application/octet-stream", null) }
                    }
                }
                _uiState.update { cur ->
                    val nextFilename = if (cur.payload.uris.size == 1 && cur.filename.isBlank()) {
                        loadedMeta[cur.payload.uris.first()]?.filename.orEmpty()
                    } else {
                        cur.filename
                    }
                    cur.copy(uriMetadata = loadedMeta, filename = nextFilename)
                }
            }
        }
    }

    fun loadTagsIfNeeded(engine: RunningEngine) {
        if (tagsLoadedOnce) return
        tagsLoadedOnce = true
        viewModelScope.launch {
            val res = runCatchingNonCancellation {
                val loadedTags = engine.api.listTags()
                val loadedStatus = engine.api.getShareStatus()
                loadedTags to loadedStatus
            }
            res.onSuccess { (loadedTags, loadedStatus) ->
                _uiState.update {
                    it.copy(
                        tags = loadedTags,
                        shareStatus = loadedStatus,
                        tagsReady = true,
                        statusLoadError = null,
                    )
                }
            }.onFailure { err ->
                tagsLoadedOnce = false
                _uiState.update {
                    it.copy(
                        tagsReady = false,
                        statusLoadError = "Could not load tag sync status (${err.message}). You can still save locally without tags.",
                    )
                }
            }
        }
    }

    fun updateTextDraft(value: String) {
        _uiState.update { it.copy(textDraft = value, saveError = null) }
    }

    fun updateFilename(value: String) {
        _uiState.update { it.copy(filename = value) }
    }

    fun toggleIncludeMixedText(include: Boolean) {
        _uiState.update { it.copy(includeMixedText = include, saveError = null) }
    }

    fun toggleTag(tagId: Long) {
        _uiState.update { cur ->
            cur.copy(
                selectedTagIds = TagTreeHelper.toggleTagRespectingTree(cur.selectedTagIds, tagId, cur.tags)
            )
        }
    }

    fun createTag(engine: RunningEngine, name: String) {
        viewModelScope.launch {
            val createdRes = runCatchingNonCancellation { engine.api.createTag(name) }
            createdRes.onSuccess { created ->
                _uiState.update { cur ->
                    val mergedTags = if (cur.tags.none { it.id == created.id }) {
                        (cur.tags + created).sortedBy { it.name.lowercase() }
                    } else {
                        cur.tags
                    }
                    cur.copy(
                        tags = mergedTags,
                        selectedTagIds = TagTreeHelper.toggleTagRespectingTree(cur.selectedTagIds, created.id, mergedTags),
                    )
                }
                runCatchingNonCancellation { engine.api.listTags() }
                    .onSuccess { fresh -> _uiState.update { it.copy(tags = fresh) } }
                    .onFailure { err ->
                        _uiState.update { it.copy(saveError = "Tag created, but refresh failed: ${err.message}") }
                    }
            }.onFailure { err ->
                _uiState.update { it.copy(saveError = "Tag error: ${err.message}") }
            }
        }
    }

    /**
     * Explicitly cancels an in-flight save (e.g. if a cloud-backed content provider stalls).
     * Closes active staging streams immediately and keeps all already-committed items.
     */
    fun cancelActiveSave() {
        val active = saveJob ?: return
        saveJob = null
        active.cancel()
        _uiState.update { cur ->
            val note = if (cur.savedCountTotal > 0) {
                "Cancelled — ${cur.savedCountTotal} item(s) already saved."
            } else {
                "Save cancelled."
            }
            cur.copy(saving = false, saveError = note)
        }
    }

    fun submitSave(
        context: Context,
        engine: RunningEngine,
        repository: EngineRepository,
        openAfterSave: Boolean,
    ) {
        val snapshot = _uiState.value
        if (snapshot.saving || !snapshot.hasRemainingWork) return

        _uiState.update { it.copy(saving = true, saveError = null) }

        val appCtx = context.applicationContext
        val chosenTagList = if (snapshot.tagsReady) snapshot.selectedTagIds.toList() else emptyList()
        val knownTagsSnapshot = snapshot.tags
        val knownTagsById = knownTagsSnapshot.associateBy { it.id }
        val batchUris = snapshot.pendingUris.toList()
        val tagRetriesToRun = snapshot.pendingTagRetries.toMap()
        val customSingleName = if (snapshot.payload.uris.size == 1 && batchUris.size == 1) {
            snapshot.filename.trim()
        } else {
            ""
        }
        val shouldSaveText = when {
            snapshot.payload.isMixed -> snapshot.includeMixedText && !snapshot.textAlreadySaved && snapshot.textDraft.isNotBlank()
            !snapshot.payload.hasUris -> !snapshot.textAlreadySaved && snapshot.textDraft.isNotBlank()
            else -> false
        }
        val textToSave = snapshot.textDraft
        val textFilename = if (!snapshot.payload.hasUris) {
            snapshot.filename.trim().ifBlank { "shared_${System.currentTimeMillis() % 100000}.txt" }
        } else {
            snapshot.payload.subject?.trim()?.takeIf { it.isNotBlank() }?.let { "$it.txt" }
                ?: "shared_note_${System.currentTimeMillis() % 100000}.txt"
        }

        saveJob = viewModelScope.launch {
            try {
                val remainingFailed = mutableListOf<Uri>()
                val remainingTagRetries = LinkedHashMap<Long, MutableList<Long>>()
                val failureMessages = mutableListOf<String>()
                var newlySaved = 0
                var appliedAnyTags = false
                var newestClipId = snapshot.lastSavedClipId
                var textSavedNow = snapshot.textAlreadySaved
                var textFailed = false
                var createdTextClip = true

                // 0. Retry any previously failed tag attachments against already-uploaded clips
                //    (never re-uploading the underlying files).
                for ((clipId, tagIds) in tagRetriesToRun) {
                    val stillFailed = mutableListOf<Long>()
                    for (tid in tagIds) {
                        try {
                            engine.api.addTagToClip(clipId, tid)
                            appliedAnyTags = true
                        } catch (e: IOException) {
                            stillFailed.add(tid)
                            val label = knownTagsById[tid]?.name ?: "#$tid"
                            failureMessages.add("Tag $label: ${e.message ?: "failed"}")
                        }
                    }
                    if (stillFailed.isNotEmpty()) {
                        remainingTagRetries[clipId] = stillFailed
                    }
                }

                // 1. Save pending URI streams (one by one, committing progress per item)
                for ((idx, uri) in batchUris.withIndex()) {
                    try {
                        val res = AndroidContentHelper.withStagedUriFile(
                            context = appCtx,
                            uri = uri,
                            fallbackMime = snapshot.payload.mimeType,
                        ) { staged ->
                            val uploadName = customSingleName.ifBlank { staged.filename }
                            engine.api.uploadClipFile(
                                file = staged.file,
                                filename = uploadName,
                                contentType = staged.contentType,
                                tagIds = chosenTagList,
                                knownTags = knownTagsSnapshot,
                            )
                        }
                        newlySaved++
                        newestClipId = res.clip.id
                        if (res.appliedTagIds.isNotEmpty()) appliedAnyTags = true
                        if (res.failedTagIds.isNotEmpty()) {
                            remainingTagRetries.getOrPut(res.clip.id) { mutableListOf() }.addAll(res.failedTagIds)
                        }
                        if (res.taggingErrors.isNotEmpty()) {
                            failureMessages.add("${res.clip.displayName}: ${res.taggingErrors.joinToString()}")
                        }
                        // Commit uploaded clip immediately so retry only retries missing tags, never the upload.
                        _uiState.update { cur ->
                            cur.copy(
                                pendingUris = cur.pendingUris - uri,
                                savedCountTotal = cur.savedCountTotal + 1,
                                lastSavedClipId = res.clip.id,
                            )
                        }
                    } catch (te: TimeoutCancellationException) {
                        remainingFailed.add(uri)
                        failureMessages.add("Item ${idx + 1}: timed out reading file from provider")
                    } catch (ce: CancellationException) {
                        throw ce
                    } catch (e: Throwable) {
                        remainingFailed.add(uri)
                        failureMessages.add("Item ${idx + 1}: ${e.message ?: "unreadable"}")
                    }
                }

                // 2. Save text (for text-only or mixed shares when included)
                if (shouldSaveText) {
                    val textRes = runCatchingNonCancellation {
                        engine.api.uploadClip(
                            bytes = textToSave.encodeToByteArray(),
                            filename = textFilename,
                            contentType = "text/plain",
                            tagIds = chosenTagList,
                            knownTags = knownTagsSnapshot,
                        )
                    }
                    textRes.onSuccess { uploaded ->
                        newlySaved++
                        textSavedNow = true
                        createdTextClip = uploaded.created
                        if (uploaded.appliedTagIds.isNotEmpty()) appliedAnyTags = true
                        if (newestClipId == null) {
                            newestClipId = uploaded.clip.id
                        }
                        if (uploaded.failedTagIds.isNotEmpty()) {
                            remainingTagRetries.getOrPut(uploaded.clip.id) { mutableListOf() }.addAll(uploaded.failedTagIds)
                        }
                        if (uploaded.taggingErrors.isNotEmpty()) {
                            failureMessages.add("Note: ${uploaded.taggingErrors.joinToString("; ")}")
                        }
                        _uiState.update { cur ->
                            cur.copy(
                                textAlreadySaved = true,
                                savedCountTotal = cur.savedCountTotal + 1,
                                lastSavedClipId = cur.lastSavedClipId ?: uploaded.clip.id,
                            )
                        }
                    }.onFailure { err ->
                        textFailed = true
                        failureMessages.add(err.message ?: "Failed to save shared text")
                    }
                }

                if (newlySaved > 0 || appliedAnyTags) {
                    if (appliedAnyTags) {
                        RecentTagStore.recordUsedTags(appCtx, chosenTagList)
                    }
                    repository.emitLocalRefresh(RefreshScope.ALL)
                }

                val totalSaved = _uiState.value.savedCountTotal
                if (remainingFailed.isEmpty() && !textFailed && remainingTagRetries.isEmpty()) {
                    val summary = when {
                        failureMessages.isNotEmpty() ->
                            "Saved $totalSaved item(s) with warnings: ${failureMessages.first()}"
                        !snapshot.payload.hasUris && !createdTextClip ->
                            "Already saved in Mahpastes"
                        totalSaved == 1 ->
                            "Saved to Mahpastes"
                        else ->
                            "Saved $totalSaved shared items to Mahpastes"
                    }
                    _uiState.update {
                        it.copy(
                            saving = false,
                            pendingTagRetries = emptyMap(),
                            saveError = null,
                            completion = ShareCompletion(
                                message = summary,
                                openClipId = if (openAfterSave) newestClipId else null,
                            ),
                        )
                    }
                } else {
                    _uiState.update {
                        it.copy(
                            saving = false,
                            pendingUris = remainingFailed,
                            pendingTagRetries = remainingTagRetries.mapValues { (_, v) -> v.distinct() },
                            textAlreadySaved = textSavedNow,
                            saveError = failureMessages.joinToString("\n"),
                        )
                    }
                }
            } catch (ce: CancellationException) {
                _uiState.update { it.copy(saving = false) }
                throw ce
            } finally {
                saveJob = null
            }
        }
    }
}
