package com.mahpastes.android.ui.pastes

import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.lazy.staggeredgrid.LazyVerticalStaggeredGrid
import androidx.compose.foundation.lazy.staggeredgrid.StaggeredGridCells
import androidx.compose.foundation.lazy.staggeredgrid.StaggeredGridItemSpan
import androidx.compose.foundation.lazy.staggeredgrid.items
import androidx.compose.foundation.lazy.staggeredgrid.rememberLazyStaggeredGridState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Archive
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Archive
import androidx.compose.material.icons.outlined.AudioFile
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.GridView
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material.icons.automirrored.outlined.InsertDriveFile
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Tag
import androidx.compose.material.icons.outlined.Unarchive
import androidx.compose.material.icons.outlined.VideoFile
import androidx.compose.material.icons.outlined.ViewAgenda
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.toggleableState
import androidx.compose.ui.state.ToggleableState
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.DialogProperties
import coil3.compose.AsyncImage
import com.mahpastes.android.AppQuickAction
import com.mahpastes.android.core.AndroidContentHelper
import com.mahpastes.android.core.FileMetadata
import com.mahpastes.android.core.RecentTagStore
import com.mahpastes.android.core.RefreshScope
import com.mahpastes.android.core.RunningEngine
import com.mahpastes.android.core.runCatchingNonCancellation
import com.mahpastes.android.data.AggregateSyncKind
import com.mahpastes.android.data.Clip
import com.mahpastes.android.data.FormatUtils
import com.mahpastes.android.data.MahpastesApiClient
import com.mahpastes.android.data.ShareStatus
import com.mahpastes.android.data.SyncStatusHelper
import com.mahpastes.android.data.Tag
import com.mahpastes.android.data.TagTreeHelper
import com.mahpastes.android.data.UploadClipResult
import com.mahpastes.android.ui.ComposePasteDraft
import com.mahpastes.android.ui.MahpastesDraftViewModel
import com.mahpastes.android.ui.components.SnackbarController
import com.mahpastes.android.ui.components.TagFilterChip
import com.mahpastes.android.ui.components.TagPill
import com.mahpastes.android.ui.components.TagSelectorSection
import com.mahpastes.android.ui.theme.MahpastesThemeTokens
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private const val PAGE_SIZE = 50

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PastesScreen(
    engine: RunningEngine,
    shareStatus: ShareStatus,
    shareStatusLoaded: Boolean = true,
    selectedTagId: Long?,
    onSelectTagId: (Long?) -> Unit,
    refreshTick: Int,
    draftViewModel: MahpastesDraftViewModel,
    pendingQuickAction: AppQuickAction? = null,
    onClearQuickAction: () -> Unit = {},
    onUnsavedWorkChanged: (Boolean) -> Unit = {},
    onOpenClip: (Long) -> Unit,
    snackbar: SnackbarController,
    onDataChanged: (RefreshScope) -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val extColors = MahpastesThemeTokens.colors
    val scrollBehavior = TopAppBarDefaults.pinnedScrollBehavior()

    var clips by remember { mutableStateOf<List<Clip>>(emptyList()) }
    var totalClips by remember { mutableIntStateOf(0) }
    var loadingMore by remember { mutableStateOf(false) }
    var queryGeneration by remember { mutableIntStateOf(0) }
    var tags by remember { mutableStateOf<List<Tag>>(emptyList()) }
    var initialLoading by remember { mutableStateOf(true) }
    var reloading by remember { mutableStateOf(false) }
    var isRefreshing by remember { mutableStateOf(false) }
    var showArchived by rememberSaveable { mutableStateOf(false) }
    var gridView by rememberSaveable { mutableStateOf(true) }
    var searchOpen by rememberSaveable { mutableStateOf(false) }
    var searchQuery by rememberSaveable { mutableStateOf("") }

    var showNewPasteSheet by remember { mutableStateOf(false) }
    val composeDraft = draftViewModel.composeDraft
    var pendingFileUri by remember { mutableStateOf<Uri?>(null) }
    var pendingFileForceLocalOnly by remember { mutableStateOf(false) }
    var quickTaggingClip by remember { mutableStateOf<Clip?>(null) }

    val hasUnsavedDialogWork = composeDraft != null || pendingFileUri != null
    LaunchedEffect(hasUnsavedDialogWork) {
        onUnsavedWorkChanged(hasUnsavedDialogWork)
    }
    DisposableEffect(Unit) {
        onDispose { onUnsavedWorkChanged(false) }
    }

    fun openTextCompose(initialText: String, forceLocalOnly: Boolean = false) {
        val safeInitialTags = if (
            forceLocalOnly ||
            SyncStatusHelper.isSharedOrSyncedTag(selectedTagId, tags, shareStatus, shareStatusLoaded, engine.p2pEnabled)
        ) {
            emptySet()
        } else {
            setOfNotNull(selectedTagId)
        }
        draftViewModel.openComposeDraft(
            initialText = initialText,
            initialSelectedTags = safeInitialTags,
            forceLocalOnly = forceLocalOnly,
        )
    }

    val syncedTagIds = remember(shareStatus, tags) {
        SyncStatusHelper.activeSyncedTagIds(tags, shareStatus)
    }
    val pausedSyncedTagIds = remember(shareStatus, tags) {
        SyncStatusHelper.pausedSyncedTagIds(tags, shareStatus)
    }
    val publishedTagIds = remember(shareStatus, tags) {
        SyncStatusHelper.activePublishedTagIds(tags, shareStatus)
    }

    val aggregateSync = remember(shareStatus, engine.p2pEnabled) {
        SyncStatusHelper.aggregateState(shareStatus, engine.p2pEnabled)
    }

    val treeNodes = remember(tags) { TagTreeHelper.buildTreeNodes(tags) }
    val rootTags = remember(treeNodes) { treeNodes.filter { it.depth == 0 }.map { it.tag } }
    val selectedTag = remember(tags, selectedTagId) { tags.firstOrNull { it.id == selectedTagId } }
    val activeRootName = remember(selectedTag) { selectedTag?.let { TagTreeHelper.rootSegment(it.name) } }
    val activeRootTag = remember(rootTags, activeRootName) {
        activeRootName?.let { rn -> rootTags.firstOrNull { it.name == rn } }
    }
    val subtagsForActiveRoot = remember(treeNodes, activeRootName) {
        if (activeRootName == null) emptyList()
        else treeNodes.filter { it.depth > 0 && it.rootName == activeRootName }
    }

    suspend fun fetchPageZero(isUserPull: Boolean = false) {
        val gen = ++queryGeneration
        loadingMore = false
        if (isUserPull) {
            isRefreshing = true
        } else if (!initialLoading) {
            reloading = true
        }
        runCatchingNonCancellation {
            val loadedTags = engine.api.listTags()
            val effectiveTagId = if (selectedTagId != null && loadedTags.none { it.id == selectedTagId }) {
                onSelectTagId(null)
                null
            } else {
                selectedTagId
            }
            val loadedClips = engine.api.listClips(
                archived = showArchived,
                tagId = effectiveTagId,
                search = searchQuery,
                limit = PAGE_SIZE,
                offset = 0,
            )
            if (gen == queryGeneration) {
                tags = loadedTags
                clips = loadedClips.clips
                totalClips = loadedClips.total
            }
        }.onFailure {
            snackbar.show("Failed to load pastes: ${it.message}")
        }
        initialLoading = false
        reloading = false
        isRefreshing = false
    }

    // Single latest-query pipeline using fixed-size pages (offset = 0 on refresh/filter).
    LaunchedEffect(selectedTagId, showArchived, searchQuery, refreshTick) {
        if (searchOpen && searchQuery.isNotBlank()) {
            delay(250)
        }
        fetchPageZero()
    }

    fun loadNextPage() {
        if (loadingMore || clips.size >= totalClips) return
        val gen = queryGeneration
        val nextOffset = clips.size
        val tagFilter = selectedTagId
        val archivedFilter = showArchived
        val query = searchQuery
        loadingMore = true
        scope.launch {
            try {
                runCatchingNonCancellation {
                    engine.api.listClips(
                        archived = archivedFilter,
                        tagId = tagFilter,
                        search = query,
                        limit = PAGE_SIZE,
                        offset = nextOffset,
                    )
                }.onSuccess { page ->
                    if (gen == queryGeneration) {
                        val existingIds = clips.map { it.id }.toHashSet()
                        clips = clips + page.clips.filter { it.id !in existingIds }
                        totalClips = page.total
                    }
                }.onFailure {
                    snackbar.show("Failed to load more pastes: ${it.message}")
                }
            } finally {
                if (gen == queryGeneration) {
                    loadingMore = false
                }
            }
        }
    }

    val filePickerLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocument()
    ) { uri ->
        if (uri != null) {
            pendingFileUri = uri
        }
    }

    fun formatUploadFeedback(result: UploadClipResult, baseCreatedMsg: String): String {
        val base = when {
            result.created -> baseCreatedMsg
            result.appliedTagIds.isNotEmpty() -> "Already saved — added new tag(s)"
            result.skippedTagIds.isNotEmpty() -> "Already saved (existing tag kept)"
            else -> "Already saved"
        }
        return if (result.taggingErrors.isNotEmpty()) {
            "$base (${result.taggingErrors.joinToString("; ")})"
        } else {
            base
        }
    }

    suspend fun createTagAndReturn(name: String): Tag? {
        val createdRes = runCatchingNonCancellation { engine.api.createTag(name) }
        return createdRes.fold(
            onSuccess = { created ->
                if (tags.none { it.id == created.id }) {
                    tags = (tags + created).sortedBy { it.name.lowercase() }
                }
                runCatchingNonCancellation { engine.api.listTags() }
                    .onSuccess { tags = it }
                    .onFailure { snackbar.show("Tag created, but refresh failed: ${it.message}") }
                onDataChanged(RefreshScope.TAGS)
                created
            },
            onFailure = {
                snackbar.show("Tag error: ${it.message}")
                null
            },
        )
    }

    fun pasteClipboardNow(forceLocalOnly: Boolean = false) {
        val text = AndroidContentHelper.readClipboardDirectText(context)
        val uri = AndroidContentHelper.readClipboardUri(context)
        when {
            !text.isNullOrBlank() -> {
                val filterTag = if (forceLocalOnly) null else selectedTag
                val authoritativeSync = shareStatusLoaded && engine.p2pEnabled
                val filterIsSharedOrSynced = if (forceLocalOnly) {
                    false
                } else {
                    SyncStatusHelper.isSharedOrSyncedTag(
                        tagId = selectedTagId,
                        tags = tags,
                        shareStatus = shareStatus,
                        shareStatusLoaded = shareStatusLoaded,
                        p2pEnabled = engine.p2pEnabled,
                    )
                }
                // Never silently push clipboard contents to a synced (active or paused),
                // broadcast, stale, or P2P-unavailable tag; external quick captures are always local-only.
                val initialTagIds = if (filterTag != null && authoritativeSync && !filterIsSharedOrSynced) {
                    listOf(filterTag.id)
                } else {
                    emptyList()
                }
                val knownTagsSnapshot = tags
                scope.launch {
                    runCatchingNonCancellation {
                        engine.api.uploadClip(
                            bytes = text.encodeToByteArray(),
                            filename = "paste_${System.currentTimeMillis() % 100000}.txt",
                            contentType = "text/plain",
                            tagIds = initialTagIds,
                            knownTags = knownTagsSnapshot,
                        )
                    }.onSuccess { result ->
                        if (showArchived) {
                            showArchived = false
                        }
                        onDataChanged(RefreshScope.ALL)
                        if (filterTag != null && (!authoritativeSync || filterIsSharedOrSynced)) {
                            snackbar.show(
                                message = formatUploadFeedback(result, "Saved locally (not synced yet)"),
                                actionLabel = "Add to ${filterTag.name}",
                                onAction = {
                                    scope.launch {
                                        runCatchingNonCancellation {
                                            engine.api.addTagToClip(result.clip.id, filterTag.id)
                                        }.onSuccess {
                                            snackbar.show("Added to ${filterTag.name}")
                                            onDataChanged(RefreshScope.ALL)
                                        }.onFailure { err ->
                                            snackbar.show("Could not tag paste: ${err.message}")
                                        }
                                    }
                                },
                            )
                        } else if (filterTag != null) {
                            snackbar.show(formatUploadFeedback(result, "Saved to ${filterTag.name}"))
                        } else {
                            snackbar.show(
                                message = formatUploadFeedback(result, "Saved locally"),
                                actionLabel = "View",
                                onAction = { onOpenClip(result.clip.id) },
                            )
                        }
                    }.onFailure {
                        snackbar.show("Paste failed: ${it.message}")
                    }
                }
            }
            uri != null -> {
                pendingFileForceLocalOnly = forceLocalOnly
                pendingFileUri = uri
            }
            else -> snackbar.show("Clipboard is empty")
        }
    }

    fun openClipboardForReview() {
        val text = AndroidContentHelper.readClipboardDirectText(context)
        val uri = AndroidContentHelper.readClipboardUri(context)
        when {
            !text.isNullOrBlank() -> {
                openTextCompose(initialText = text, forceLocalOnly = true)
            }
            uri != null -> {
                pendingFileForceLocalOnly = true
                pendingFileUri = uri
            }
            else -> snackbar.show("Clipboard is empty")
        }
    }

    fun copyClipQuick(clip: Clip) {
        scope.launch {
            runCatchingNonCancellation {
                if (clip.isText) {
                    val textRes = engine.api.getClipText(clip.id)
                    if (textRes.tooLarge || !textRes.validUtf8) {
                        AndroidContentHelper.copyClipFileToClipboard(context, engine.api, clip.id, clip.displayName)
                    } else {
                        AndroidContentHelper.copyTextToClipboardSafe(
                            context = context,
                            label = clip.displayName,
                            text = textRes.text,
                            filename = clip.displayName,
                        )
                    }
                } else {
                    AndroidContentHelper.copyClipFileToClipboard(context, engine.api, clip.id, clip.displayName)
                }
            }.onSuccess {
                snackbar.show("Copied to clipboard")
            }.onFailure {
                snackbar.show("Copy failed: ${it.message}")
            }
        }
    }

    fun toggleArchiveClip(clip: Clip) {
        val nextArchived = !clip.isArchived
        scope.launch {
            runCatchingNonCancellation {
                engine.api.setArchived(clip.id, nextArchived)
            }.onSuccess {
                onDataChanged(RefreshScope.CLIPS)
                snackbar.show(
                    message = if (nextArchived) "Archived" else "Unarchived",
                    actionLabel = "Undo",
                    onAction = {
                        scope.launch {
                            runCatchingNonCancellation { engine.api.setArchived(clip.id, !nextArchived) }
                                .onSuccess { onDataChanged(RefreshScope.CLIPS) }
                                .onFailure { snackbar.show("Undo failed: ${it.message}") }
                        }
                    },
                )
            }.onFailure {
                snackbar.show("Action failed: ${it.message}")
            }
        }
    }

    BackHandler(enabled = searchOpen) {
        searchQuery = ""
        searchOpen = false
    }

    val searchFocusRequester = remember { FocusRequester() }
    val keyboardController = LocalSoftwareKeyboardController.current
    val windowInfo = LocalWindowInfo.current
    LaunchedEffect(searchOpen) {
        if (searchOpen) {
            delay(50)
            runCatching { searchFocusRequester.requestFocus() }
        }
    }

    LaunchedEffect(pendingQuickAction, windowInfo.isWindowFocused) {
        when (val action = pendingQuickAction) {
            is AppQuickAction.NewNote -> {
                openTextCompose(initialText = "", forceLocalOnly = true)
                onClearQuickAction()
            }
            is AppQuickAction.PasteClipboard -> {
                if (windowInfo.isWindowFocused) {
                    // Android 10+ requires window focus before ClipboardManager returns primaryClip.
                    onClearQuickAction()
                    if (action.autoSave) {
                        pasteClipboardNow(forceLocalOnly = true)
                    } else {
                        openClipboardForReview()
                    }
                }
            }
            else -> Unit
        }
    }

    Scaffold(
        contentWindowInsets = WindowInsets.statusBars,
        modifier = Modifier.nestedScroll(scrollBehavior.nestedScrollConnection),
        topBar = {
            if (searchOpen) {
                TopAppBar(
                    scrollBehavior = scrollBehavior,
                    colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.background),
                    title = {
                        TextField(
                            value = searchQuery,
                            onValueChange = { searchQuery = it },
                            placeholder = { Text("Search pastes…") },
                            singleLine = true,
                            colors = TextFieldDefaults.colors(
                                focusedContainerColor = Color.Transparent,
                                unfocusedContainerColor = Color.Transparent,
                                focusedIndicatorColor = Color.Transparent,
                                unfocusedIndicatorColor = Color.Transparent,
                            ),
                            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                            keyboardActions = KeyboardActions(onSearch = { keyboardController?.hide() }),
                            trailingIcon = if (searchQuery.isNotEmpty()) {
                                {
                                    IconButton(onClick = { searchQuery = "" }) {
                                        Icon(Icons.Outlined.Close, contentDescription = "Clear search query")
                                    }
                                }
                            } else null,
                            modifier = Modifier
                                .fillMaxWidth()
                                .focusRequester(searchFocusRequester),
                        )
                    },
                    actions = {
                        TextButton(
                            onClick = {
                                searchQuery = ""
                                searchOpen = false
                            }
                        ) {
                            Text("Cancel")
                        }
                    },
                )
            } else {
                TopAppBar(
                    scrollBehavior = scrollBehavior,
                    colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.background),
                    title = {
                        Column {
                            Text(
                                text = if (showArchived) "Archived Pastes" else "Pastes",
                                style = MaterialTheme.typography.titleLarge,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            if (aggregateSync.label.isNotBlank()) {
                                val statusColor = when (aggregateSync.kind) {
                                    AggregateSyncKind.SYNCED_ONLINE -> extColors.successText
                                    AggregateSyncKind.SYNCING -> extColors.infoText
                                    AggregateSyncKind.PAUSED, AggregateSyncKind.OFFLINE_LOCAL_ONLY -> extColors.onWarningContainer
                                    AggregateSyncKind.WAITING_FOR_PEERS, AggregateSyncKind.IDLE -> MaterialTheme.colorScheme.onSurfaceVariant
                                }
                                Text(
                                    text = aggregateSync.label,
                                    style = MaterialTheme.typography.labelSmall,
                                    color = statusColor,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                    },
                    actions = {
                        IconButton(onClick = { pasteClipboardNow() }) {
                            Icon(Icons.Outlined.ContentPaste, contentDescription = "Paste from clipboard")
                        }
                        IconButton(onClick = { searchOpen = true }) {
                            Icon(Icons.Outlined.Search, contentDescription = "Search pastes")
                        }
                        IconButton(onClick = { gridView = !gridView }) {
                            Icon(
                                if (gridView) Icons.Outlined.ViewAgenda else Icons.Outlined.GridView,
                                contentDescription = if (gridView) "Switch to list view" else "Switch to grid view",
                            )
                        }
                        IconButton(
                            onClick = { showArchived = !showArchived },
                            modifier = Modifier.semantics {
                                toggleableState = if (showArchived) ToggleableState.On else ToggleableState.Off
                            },
                        ) {
                            Icon(
                                if (showArchived) Icons.Filled.Archive else Icons.Outlined.Archive,
                                contentDescription = if (showArchived) "Show active pastes" else "Show archived pastes",
                                tint = if (showArchived) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    },
                )
            }
        },
        floatingActionButton = {
            FloatingActionButton(
                onClick = { showNewPasteSheet = true },
                containerColor = MaterialTheme.colorScheme.primary,
                contentColor = MaterialTheme.colorScheme.onPrimary,
            ) {
                Icon(Icons.Outlined.Add, contentDescription = "New paste")
            }
        },
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
        ) {
            if (reloading) {
                LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
            }

            // Tier 1: All + Root tags
            if (tags.isNotEmpty() || selectedTagId != null) {
                val tier1Tags = if (rootTags.isNotEmpty()) rootTags else tags
                LazyRow(
                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 4.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    item {
                        FilterChip(
                            selected = selectedTagId == null,
                            onClick = { onSelectTagId(null) },
                            label = { Text("All") },
                        )
                    }
                    items(tier1Tags, key = { it.id }) { tag ->
                        val isRootActive = selectedTagId == tag.id || activeRootName == tag.name
                        TagFilterChip(
                            tag = tag,
                            selected = isRootActive,
                            isSynced = tag.id in syncedTagIds,
                            isSyncPaused = tag.id in pausedSyncedTagIds,
                            isPublished = tag.id in publishedTagIds,
                            onClick = {
                                onSelectTagId(if (selectedTagId == tag.id) null else tag.id)
                            },
                        )
                    }
                }

                // Tier 2: Subtags under the currently selected root tree
                if (subtagsForActiveRoot.isNotEmpty()) {
                    LazyRow(
                        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 4.dp),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        activeRootTag?.let { root ->
                            item(key = "all-in-${root.id}") {
                                FilterChip(
                                    selected = selectedTagId == root.id,
                                    onClick = { onSelectTagId(root.id) },
                                    label = { Text("All in ${root.name}", maxLines = 1, overflow = TextOverflow.Ellipsis) },
                                )
                            }
                        }
                        items(subtagsForActiveRoot, key = { "sub-${it.tag.id}" }) { node ->
                            val subPath = node.tag.name.removePrefix("${node.rootName}/")
                            TagFilterChip(
                                tag = node.tag,
                                labelText = subPath,
                                selected = selectedTagId == node.tag.id,
                                isSynced = node.tag.id in syncedTagIds,
                                isSyncPaused = node.tag.id in pausedSyncedTagIds,
                                isPublished = node.tag.id in publishedTagIds,
                                onClick = {
                                    onSelectTagId(if (selectedTagId == node.tag.id) activeRootTag?.id else node.tag.id)
                                },
                            )
                        }
                    }
                }
            }

            PullToRefreshBox(
                isRefreshing = isRefreshing,
                onRefresh = {
                    scope.launch {
                        onDataChanged(RefreshScope.SYNC)
                        fetchPageZero(isUserPull = true)
                    }
                },
                modifier = Modifier.fillMaxSize(),
            ) {
                if (initialLoading) {
                    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(
                            modifier = Modifier.semantics { contentDescription = "Loading pastes" }
                        )
                    }
                } else if (clips.isEmpty()) {
                    val isFiltered = selectedTagId != null || searchQuery.isNotBlank() || showArchived
                    EmptyPastesState(
                        filtered = isFiltered,
                        onClearFilters = {
                            onSelectTagId(null)
                            searchQuery = ""
                            searchOpen = false
                            showArchived = false
                        },
                        onPasteClipboard = { pasteClipboardNow() },
                        onNewText = {
                            openTextCompose(initialText = "")
                        },
                    )
                } else if (gridView) {
                    val gridState = rememberLazyStaggeredGridState()
                    LaunchedEffect(gridState, clips.size, totalClips) {
                        snapshotFlow {
                            val lastVisible = gridState.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0
                            lastVisible >= clips.size - 6
                        }.distinctUntilChanged().collect { nearEnd ->
                            if (nearEnd && clips.size < totalClips && !loadingMore) {
                                loadNextPage()
                            }
                        }
                    }

                    LazyVerticalStaggeredGrid(
                        state = gridState,
                        columns = StaggeredGridCells.Fixed(2),
                        contentPadding = PaddingValues(start = 12.dp, end = 12.dp, top = 6.dp, bottom = 92.dp),
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        verticalItemSpacing = 10.dp,
                        modifier = Modifier.fillMaxSize(),
                    ) {
                        items(clips, key = { it.id }) { clip ->
                            ClipCard(
                                clip = clip,
                                engine = engine,
                                compact = true,
                                syncedTagIds = syncedTagIds,
                                pausedSyncedTagIds = pausedSyncedTagIds,
                                publishedTagIds = publishedTagIds,
                                onClick = { onOpenClip(clip.id) },
                                onCopyQuick = { copyClipQuick(clip) },
                                onTagQuick = { quickTaggingClip = clip },
                                onArchiveQuick = { toggleArchiveClip(clip) },
                                onTagClick = { tid -> onSelectTagId(tid) },
                            )
                        }

                        if (clips.size < totalClips) {
                            item(span = StaggeredGridItemSpan.FullLine) {
                                PaginationFooter(loadingMore = loadingMore, loaded = clips.size, total = totalClips, onLoadMore = ::loadNextPage)
                            }
                        }
                    }
                } else {
                    val listState = rememberLazyListState()
                    LaunchedEffect(listState, clips.size, totalClips) {
                        snapshotFlow {
                            val lastVisible = listState.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0
                            lastVisible >= clips.size - 6
                        }.distinctUntilChanged().collect { nearEnd ->
                            if (nearEnd && clips.size < totalClips && !loadingMore) {
                                loadNextPage()
                            }
                        }
                    }

                    LazyColumn(
                        state = listState,
                        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 6.dp, bottom = 92.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                        modifier = Modifier.fillMaxSize(),
                    ) {
                        items(clips, key = { it.id }) { clip ->
                            ClipCard(
                                clip = clip,
                                engine = engine,
                                compact = false,
                                syncedTagIds = syncedTagIds,
                                pausedSyncedTagIds = pausedSyncedTagIds,
                                publishedTagIds = publishedTagIds,
                                onClick = { onOpenClip(clip.id) },
                                onCopyQuick = { copyClipQuick(clip) },
                                onTagQuick = { quickTaggingClip = clip },
                                onArchiveQuick = { toggleArchiveClip(clip) },
                                onTagClick = { tid -> onSelectTagId(tid) },
                            )
                        }

                        if (clips.size < totalClips) {
                            item {
                                PaginationFooter(loadingMore = loadingMore, loaded = clips.size, total = totalClips, onLoadMore = ::loadNextPage)
                            }
                        }
                    }
                }
            }
        }
    }

    if (showNewPasteSheet) {
        ModalBottomSheet(onDismissRequest = { showNewPasteSheet = false }) {
            Column(
                verticalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 20.dp, vertical = 8.dp),
            ) {
                Text("Save a Paste", style = MaterialTheme.typography.titleMedium)
                Spacer(Modifier.height(4.dp))
                SheetActionRow(
                    icon = Icons.Outlined.ContentPaste,
                    title = "Paste from Clipboard",
                    subtitle = "Review & tag clipboard text before saving",
                    onClick = {
                        showNewPasteSheet = false
                        val text = AndroidContentHelper.readClipboardDirectText(context)
                        val uri = AndroidContentHelper.readClipboardUri(context)
                        if (text != null) {
                            openTextCompose(initialText = text)
                        } else if (uri != null) {
                            pendingFileUri = uri
                        } else {
                            openTextCompose(initialText = "")
                        }
                    },
                )
                SheetActionRow(
                    icon = Icons.Outlined.Description,
                    title = "New Text / Note",
                    subtitle = "Write a paste and choose tags to sync",
                    onClick = {
                        showNewPasteSheet = false
                        openTextCompose(initialText = "")
                    },
                )
                SheetActionRow(
                    icon = Icons.Outlined.Image,
                    title = "Import Image or File",
                    subtitle = "Pick a photo or file from your phone",
                    onClick = {
                        showNewPasteSheet = false
                        filePickerLauncher.launch(arrayOf("*/*"))
                    },
                )
                Spacer(Modifier.height(20.dp))
            }
        }
    }

    composeDraft?.let { activeDraft ->
        NewTextPasteDialog(
            draft = activeDraft,
            tags = tags,
            shareStatus = shareStatus,
            syncedTagIds = syncedTagIds,
            pausedSyncedTagIds = pausedSyncedTagIds,
            publishedTagIds = publishedTagIds,
            onTextChange = { draftViewModel.updateComposeText(it) },
            onFilenameChange = { draftViewModel.updateComposeFilename(it) },
            onSelectedTagsChange = { draftViewModel.updateComposeSelectedTags(it) },
            onCreateTagSuspend = ::createTagAndReturn,
            onSaveSuspend = { filename, text, chosenTags ->
                val knownTagsSnapshot = tags
                runCatchingNonCancellation {
                    val fn = filename.trim().ifBlank { "paste_${System.currentTimeMillis() % 100000}.txt" }
                    val ct = if (fn.endsWith(".md", ignoreCase = true) || fn.endsWith(".markdown", ignoreCase = true)) {
                        "text/markdown"
                    } else {
                        "text/plain"
                    }
                    engine.api.uploadClip(
                        bytes = text.encodeToByteArray(),
                        filename = fn,
                        contentType = ct,
                        tagIds = chosenTags.toList(),
                        knownTags = knownTagsSnapshot,
                    )
                }
            },
            onSuccess = { result ->
                draftViewModel.clearComposeDraft()
                if (showArchived) showArchived = false
                RecentTagStore.recordUsedTags(context, result.appliedTagIds)
                snackbar.show(formatUploadFeedback(result, "Paste saved"))
                onDataChanged(RefreshScope.ALL)
            },
            onDismiss = {
                draftViewModel.clearComposeDraft()
            },
        )
    }

    pendingFileUri?.let { uri ->
        val safeFileTags = if (
            pendingFileForceLocalOnly ||
            SyncStatusHelper.isSharedOrSyncedTag(selectedTagId, tags, shareStatus, shareStatusLoaded, engine.p2pEnabled)
        ) {
            emptySet()
        } else {
            setOfNotNull(selectedTagId)
        }
        ImportFileDialog(
            uri = uri,
            tags = tags,
            shareStatus = shareStatus,
            initialSelectedTags = safeFileTags,
            syncedTagIds = syncedTagIds,
            pausedSyncedTagIds = pausedSyncedTagIds,
            publishedTagIds = publishedTagIds,
            onCreateTagSuspend = ::createTagAndReturn,
            onImportSuspend = { filename, chosenTags ->
                val knownTagsSnapshot = tags
                runCatchingNonCancellation {
                    AndroidContentHelper.withStagedUriFile(context, uri) { staged ->
                        engine.api.uploadClipFile(
                            file = staged.file,
                            filename = filename.trim().ifBlank { staged.filename },
                            contentType = staged.contentType,
                            tagIds = chosenTags.toList(),
                            knownTags = knownTagsSnapshot,
                        )
                    }
                }
            },
            onSuccess = { result ->
                pendingFileUri = null
                pendingFileForceLocalOnly = false
                if (showArchived) showArchived = false
                RecentTagStore.recordUsedTags(context, result.appliedTagIds)
                snackbar.show(formatUploadFeedback(result, "File saved"))
                onDataChanged(RefreshScope.ALL)
            },
            onDismiss = {
                pendingFileUri = null
                pendingFileForceLocalOnly = false
            },
        )
    }

    quickTaggingClip?.let { clip ->
        QuickTagClipSheet(
            clip = clip,
            allTags = tags,
            shareStatus = shareStatus,
            syncedTagIds = syncedTagIds,
            pausedSyncedTagIds = pausedSyncedTagIds,
            publishedTagIds = publishedTagIds,
            onToggleTag = { tagId ->
                val attached = clip.tags.any { it.id == tagId }
                scope.launch {
                    runCatchingNonCancellation {
                        if (attached) {
                            engine.api.removeTagFromClip(clip.id, tagId)
                        } else {
                            engine.api.addTagToClip(clip.id, tagId)
                            RecentTagStore.recordUsedTags(context, listOf(tagId))
                        }
                        engine.api.getClip(clip.id)
                    }.onSuccess { updated ->
                        quickTaggingClip = updated
                        onDataChanged(RefreshScope.ALL)
                    }.onFailure { err ->
                        snackbar.show("Tag update failed: ${err.message}")
                    }
                }
            },
            onCreateTag = { name ->
                scope.launch {
                    val created = createTagAndReturn(name)
                    if (created != null) {
                        runCatchingNonCancellation {
                            engine.api.addTagToClip(clip.id, created.id)
                            engine.api.getClip(clip.id)
                        }.onSuccess { updated ->
                            quickTaggingClip = updated
                            onDataChanged(RefreshScope.ALL)
                        }.onFailure { err ->
                            snackbar.show("Tag attach failed: ${err.message}")
                        }
                    }
                }
            },
            onDismiss = { quickTaggingClip = null },
        )
    }
}

@Composable
private fun PaginationFooter(
    loadingMore: Boolean,
    loaded: Int,
    total: Int,
    onLoadMore: () -> Unit,
) {
    Box(
        contentAlignment = Alignment.Center,
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 10.dp),
    ) {
        if (loadingMore) {
            CircularProgressIndicator(
                modifier = Modifier
                    .size(22.dp)
                    .semantics { contentDescription = "Loading more pastes" },
                strokeWidth = 2.dp,
            )
        } else {
            TextButton(onClick = onLoadMore) {
                Text("Load more ($loaded of $total)")
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ClipCard(
    clip: Clip,
    engine: RunningEngine,
    compact: Boolean,
    syncedTagIds: Set<Long>,
    pausedSyncedTagIds: Set<Long>,
    publishedTagIds: Set<Long>,
    onClick: () -> Unit,
    onCopyQuick: () -> Unit,
    onTagQuick: () -> Unit,
    onArchiveQuick: () -> Unit,
    onTagClick: (Long) -> Unit,
) {
    val extColors = MahpastesThemeTokens.colors
    var menuOpen by remember { mutableStateOf(false) }
    val expiryLabel = remember(clip.expiresAt) { FormatUtils.formatExpiryRelative(clip.expiresAt) }

    Card(
        onClick = onClick,
        shape = RoundedCornerShape(10.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.padding(if (compact) 10.dp else 12.dp)) {
            if (clip.isImage) {
                Box(modifier = Modifier.fillMaxWidth()) {
                    AsyncImage(
                        model = engine.api.clipThumbUrl(clip.id, clip.contentHash),
                        imageLoader = engine.imageLoader,
                        contentDescription = null,
                        contentScale = ContentScale.Crop,
                        modifier = Modifier
                            .fillMaxWidth()
                            .aspectRatio(if (compact) 1f else 1.45f)
                            .clip(RoundedCornerShape(8.dp))
                            .background(MaterialTheme.colorScheme.surfaceVariant),
                    )
                    if (expiryLabel != null) {
                        ExpiryBadge(
                            label = expiryLabel,
                            modifier = Modifier
                                .align(Alignment.TopStart)
                                .padding(6.dp),
                        )
                    }
                }
                Spacer(Modifier.height(8.dp))
            } else if (!clip.isText) {
                // Visual file-type header for binary/PDF/video/audio clips
                Surface(
                    shape = RoundedCornerShape(8.dp),
                    color = MaterialTheme.colorScheme.surfaceVariant,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 12.dp),
                    ) {
                        Icon(
                            imageVector = when {
                                clip.isVideo -> Icons.Outlined.VideoFile
                                clip.isAudio -> Icons.Outlined.AudioFile
                                else -> Icons.AutoMirrored.Outlined.InsertDriveFile
                            },
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(22.dp),
                        )
                        Surface(
                            shape = RoundedCornerShape(4.dp),
                            color = MaterialTheme.colorScheme.surface,
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                        ) {
                            Text(
                                text = clip.fileExtensionBadge,
                                style = MaterialTheme.typography.labelSmall,
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                            )
                        }
                        if (expiryLabel != null) {
                            Spacer(Modifier.weight(1f))
                            ExpiryBadge(label = expiryLabel)
                        }
                    }
                }
                Spacer(Modifier.height(8.dp))
            }

            // Text preview box (for untitled text clips, avoid duplicating the first line as a separate heading)
            val showSeparateTitle = !clip.isText || clip.hasExplicitFilename || clip.preview.isBlank()
            if (showSeparateTitle) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = clip.displayName,
                            style = MaterialTheme.typography.titleSmall,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            text = "${FormatUtils.formatFileSize(clip.size)} · ${FormatUtils.formatRelativeIso(clip.createdAt)}",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    if (!compact) {
                        IconButton(onClick = onCopyQuick) {
                            Icon(
                                Icons.Outlined.ContentCopy,
                                contentDescription = "Copy ${clip.displayName}",
                                modifier = Modifier.size(19.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    Box {
                        IconButton(onClick = { menuOpen = true }) {
                            Icon(
                                Icons.Outlined.MoreVert,
                                contentDescription = "More actions for ${clip.displayName}",
                                modifier = Modifier.size(19.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        ClipCardMenu(
                            expanded = menuOpen,
                            isArchived = clip.isArchived,
                            onDismiss = { menuOpen = false },
                            onCopy = {
                                menuOpen = false
                                onCopyQuick()
                            },
                            onTag = {
                                menuOpen = false
                                onTagQuick()
                            },
                            onArchive = {
                                menuOpen = false
                                onArchiveQuick()
                            },
                        )
                    }
                }
            }

            if (!clip.isImage && clip.preview.isNotBlank()) {
                if (showSeparateTitle) Spacer(Modifier.height(6.dp))
                Surface(
                    shape = RoundedCornerShape(8.dp),
                    color = if (clip.isCodeLike) extColors.codeSurface else MaterialTheme.colorScheme.surfaceVariant,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = clip.preview.trim(),
                        style = MaterialTheme.typography.bodySmall,
                        fontFamily = if (clip.isCodeLike) FontFamily.Monospace else FontFamily.Default,
                        maxLines = if (compact) 5 else 4,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.padding(9.dp),
                    )
                }
                if (!showSeparateTitle) {
                    Spacer(Modifier.height(4.dp))
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = "${FormatUtils.formatFileSize(clip.size)} · ${FormatUtils.formatRelativeIso(clip.createdAt)}",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        if (expiryLabel != null) {
                            ExpiryBadge(label = expiryLabel)
                            Spacer(Modifier.width(4.dp))
                        }
                        if (!compact) {
                            IconButton(onClick = onCopyQuick) {
                                Icon(
                                    Icons.Outlined.ContentCopy,
                                    contentDescription = "Copy ${clip.displayName}",
                                    modifier = Modifier.size(19.dp),
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                        Box {
                            IconButton(onClick = { menuOpen = true }) {
                                Icon(
                                    Icons.Outlined.MoreVert,
                                    contentDescription = "More actions for ${clip.displayName}",
                                    modifier = Modifier.size(19.dp),
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            ClipCardMenu(
                                expanded = menuOpen,
                                isArchived = clip.isArchived,
                                onDismiss = { menuOpen = false },
                                onCopy = {
                                    menuOpen = false
                                    onCopyQuick()
                                },
                                onTag = {
                                    menuOpen = false
                                    onTagQuick()
                                },
                                onArchive = {
                                    menuOpen = false
                                    onArchiveQuick()
                                },
                            )
                        }
                    }
                }
            }

            if (clip.isText && showSeparateTitle && expiryLabel != null) {
                Spacer(Modifier.height(6.dp))
                ExpiryBadge(label = expiryLabel)
            }

            if (clip.tags.isNotEmpty()) {
                Spacer(Modifier.height(6.dp))
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    clip.tags.forEach { tag ->
                        TagPill(
                            tag = tag,
                            isSynced = tag.id in syncedTagIds,
                            isSyncPaused = tag.id in pausedSyncedTagIds,
                            isPublished = tag.id in publishedTagIds,
                            onClick = { onTagClick(tag.id) },
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun ClipCardMenu(
    expanded: Boolean,
    isArchived: Boolean,
    onDismiss: () -> Unit,
    onCopy: () -> Unit,
    onTag: () -> Unit,
    onArchive: () -> Unit,
) {
    DropdownMenu(expanded = expanded, onDismissRequest = onDismiss) {
        DropdownMenuItem(
            text = { Text("Copy") },
            leadingIcon = { Icon(Icons.Outlined.ContentCopy, contentDescription = null) },
            onClick = onCopy,
        )
        DropdownMenuItem(
            text = { Text("Manage tags") },
            leadingIcon = { Icon(Icons.Outlined.Tag, contentDescription = null) },
            onClick = onTag,
        )
        HorizontalDivider()
        DropdownMenuItem(
            text = { Text(if (isArchived) "Unarchive" else "Archive") },
            leadingIcon = {
                Icon(
                    if (isArchived) Icons.Outlined.Unarchive else Icons.Outlined.Archive,
                    contentDescription = null,
                )
            },
            onClick = onArchive,
        )
    }
}

@Composable
private fun ExpiryBadge(label: String, modifier: Modifier = Modifier) {
    val extColors = MahpastesThemeTokens.colors
    Surface(
        shape = RoundedCornerShape(5.dp),
        color = extColors.warningContainer,
        border = BorderStroke(1.dp, extColors.warningBorder),
        modifier = modifier,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(3.dp),
            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
        ) {
            Icon(
                Icons.Outlined.Schedule,
                contentDescription = null,
                tint = extColors.onWarningContainer,
                modifier = Modifier.size(11.dp),
            )
            Text(
                text = label,
                style = MaterialTheme.typography.labelSmall,
                color = extColors.onWarningContainer,
            )
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun QuickTagClipSheet(
    clip: Clip,
    allTags: List<Tag>,
    shareStatus: ShareStatus,
    syncedTagIds: Set<Long>,
    pausedSyncedTagIds: Set<Long>,
    publishedTagIds: Set<Long>,
    onToggleTag: (Long) -> Unit,
    onCreateTag: (String) -> Unit,
    onDismiss: () -> Unit,
) {
    val selectedIds = remember(clip.tags) { clip.tags.map { it.id }.toSet() }
    val destination = remember(selectedIds, allTags, shareStatus) {
        SyncStatusHelper.describeSaveDestination(selectedIds, allTags, shareStatus)
    }
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(
            verticalArrangement = Arrangement.spacedBy(10.dp),
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp, vertical = 8.dp),
        ) {
            Text(
                text = "Tags · ${clip.displayName}",
                style = MaterialTheme.typography.titleMedium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            TagSelectorSection(
                tags = allTags,
                selectedTagIds = selectedIds,
                syncedTagIds = syncedTagIds,
                pausedSyncedTagIds = pausedSyncedTagIds,
                publishedTagIds = publishedTagIds,
                destination = destination,
                onToggleTag = onToggleTag,
                onCreateTag = onCreateTag,
            )
            Spacer(Modifier.height(16.dp))
        }
    }
}

@Composable
private fun SheetActionRow(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    title: String,
    subtitle: String,
    onClick: () -> Unit,
) {
    Surface(
        shape = RoundedCornerShape(10.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier.padding(14.dp),
        ) {
            Icon(icon, contentDescription = null, modifier = Modifier.size(22.dp))
            Spacer(Modifier.width(14.dp))
            Column {
                Text(title, style = MaterialTheme.typography.titleSmall)
                Text(subtitle, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun EmptyPastesState(
    filtered: Boolean,
    onClearFilters: () -> Unit,
    onPasteClipboard: () -> Unit,
    onNewText: () -> Unit,
) {
    Column(
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier
            .fillMaxSize()
            .padding(32.dp),
    ) {
        Icon(
            imageVector = if (filtered) Icons.Outlined.Search else Icons.Outlined.ContentPaste,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.size(40.dp),
        )
        Spacer(Modifier.height(12.dp))
        Text(
            text = if (filtered) "No matching pastes" else "No pastes yet",
            style = MaterialTheme.typography.titleMedium,
            textAlign = TextAlign.Center,
        )
        Spacer(Modifier.height(6.dp))
        Text(
            text = if (filtered) {
                "Nothing matches your current tag, search, or archive filter."
            } else {
                "Save something from your clipboard, share from any app, or join a synced tag in the Sync tab."
            },
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
        )
        Spacer(Modifier.height(16.dp))
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterHorizontally),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            if (filtered) {
                Button(onClick = onClearFilters) {
                    Text("Clear filters")
                }
                OutlinedButton(onClick = onNewText) {
                    Text("New Text")
                }
            } else {
                Button(onClick = onPasteClipboard) {
                    Icon(Icons.Outlined.ContentPaste, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(6.dp))
                    Text("Paste Clipboard")
                }
                OutlinedButton(onClick = onNewText) {
                    Text("New Text")
                }
            }
        }
    }
}

@Composable
fun NewTextPasteDialog(
    draft: ComposePasteDraft,
    tags: List<Tag>,
    shareStatus: ShareStatus,
    syncedTagIds: Set<Long>,
    pausedSyncedTagIds: Set<Long> = emptySet(),
    publishedTagIds: Set<Long> = emptySet(),
    onTextChange: (String) -> Unit,
    onFilenameChange: (String) -> Unit,
    onSelectedTagsChange: (Set<Long>) -> Unit,
    onCreateTagSuspend: suspend (String) -> Tag?,
    onSaveSuspend: suspend (filename: String, text: String, tagIds: Set<Long>) -> Result<UploadClipResult>,
    onSuccess: (UploadClipResult) -> Unit,
    onDismiss: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    val extColors = MahpastesThemeTokens.colors
    val text = draft.text
    val filename = draft.filename
    val selectedTags = draft.selectedTags
    var saving by remember { mutableStateOf(false) }
    var saveError by remember { mutableStateOf<String?>(null) }
    var showDiscardConfirm by remember { mutableStateOf(false) }

    val destination = remember(selectedTags, tags, shareStatus) {
        SyncStatusHelper.describeSaveDestination(selectedTags, tags, shareStatus)
    }

    fun requestDismiss() {
        if (saving) return
        if (draft.isDirty) {
            showDiscardConfirm = true
        } else {
            onDismiss()
        }
    }

    AlertDialog(
        onDismissRequest = { requestDismiss() },
        properties = DialogProperties(
            dismissOnBackPress = !saving,
            dismissOnClickOutside = !draft.hasContent && !saving,
        ),
        title = { Text("Save Paste") },
        text = {
            Column(
                verticalArrangement = Arrangement.spacedBy(10.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
            ) {
                OutlinedTextField(
                    value = text,
                    onValueChange = {
                        onTextChange(it)
                        saveError = null
                    },
                    label = { Text("Content") },
                    minLines = 4,
                    maxLines = 10,
                    enabled = !saving,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = filename,
                    onValueChange = { onFilenameChange(it) },
                    label = { Text("Filename (optional)") },
                    placeholder = { Text("e.g. notes.md or snippet.txt") },
                    singleLine = true,
                    enabled = !saving,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                    modifier = Modifier.fillMaxWidth(),
                )
                if (saveError != null) {
                    Text(
                        text = saveError.orEmpty(),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                        modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                    )
                }
                TagSelectorSection(
                    tags = tags,
                    selectedTagIds = selectedTags,
                    syncedTagIds = syncedTagIds,
                    pausedSyncedTagIds = pausedSyncedTagIds,
                    publishedTagIds = publishedTagIds,
                    enabled = !saving,
                    destination = destination,
                    onToggleTag = { tid ->
                        onSelectedTagsChange(TagTreeHelper.toggleTagRespectingTree(selectedTags, tid, tags))
                    },
                    onCreateTag = { name ->
                        scope.launch {
                            val created = onCreateTagSuspend(name)
                            if (created != null) {
                                val updatedTags = if (tags.any { it.id == created.id }) tags else tags + created
                                onSelectedTagsChange(TagTreeHelper.toggleTagRespectingTree(selectedTags, created.id, updatedTags))
                            }
                        }
                    },
                )
            }
        },
        confirmButton = {
            Button(
                enabled = !saving && text.isNotBlank(),
                onClick = {
                    val chosenName = filename
                    val chosenText = text
                    val chosenTags = selectedTags.toSet()
                    saving = true
                    saveError = null
                    scope.launch {
                        try {
                            onSaveSuspend(chosenName, chosenText, chosenTags)
                                .onSuccess { onSuccess(it) }
                                .onFailure { saveError = it.message ?: "Save failed" }
                        } finally {
                            saving = false
                        }
                    }
                },
            ) {
                Text(if (saving) "Saving…" else if (saveError != null) "Retry" else "Save")
            }
        },
        dismissButton = {
            TextButton(enabled = !saving, onClick = { requestDismiss() }) { Text("Cancel") }
        },
    )

    if (showDiscardConfirm) {
        AlertDialog(
            onDismissRequest = { showDiscardConfirm = false },
            title = { Text("Discard unsaved paste?") },
            text = { Text("You have unsaved text that will be lost.") },
            confirmButton = {
                Button(
                    colors = ButtonDefaults.buttonColors(
                        containerColor = extColors.destructiveContainer,
                        contentColor = extColors.onDestructive,
                    ),
                    onClick = {
                        showDiscardConfirm = false
                        onDismiss()
                    },
                ) { Text("Discard") }
            },
            dismissButton = {
                TextButton(onClick = { showDiscardConfirm = false }) { Text("Keep Editing") }
            },
        )
    }
}

@Composable
private fun ImportFileDialog(
    uri: Uri,
    tags: List<Tag>,
    shareStatus: ShareStatus,
    initialSelectedTags: Set<Long>,
    syncedTagIds: Set<Long>,
    pausedSyncedTagIds: Set<Long>,
    publishedTagIds: Set<Long>,
    onCreateTagSuspend: suspend (String) -> Tag?,
    onImportSuspend: suspend (filename: String, tagIds: Set<Long>) -> Result<UploadClipResult>,
    onSuccess: (UploadClipResult) -> Unit,
    onDismiss: () -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var metadata by remember(uri) { mutableStateOf<FileMetadata?>(null) }
    var filename by remember(uri) { mutableStateOf("") }
    var selectedTags by remember(uri) { mutableStateOf(initialSelectedTags) }
    var importing by remember(uri) { mutableStateOf(false) }
    var importError by remember(uri) { mutableStateOf<String?>(null) }

    val destination = remember(selectedTags, tags, shareStatus) {
        SyncStatusHelper.describeSaveDestination(selectedTags, tags, shareStatus)
    }

    LaunchedEffect(uri) {
        val meta = withContext(Dispatchers.IO) { AndroidContentHelper.queryMetadata(context, uri) }
        metadata = meta
        if (filename.isBlank()) {
            filename = meta.filename
        }
    }

    val tooLarge = (metadata?.sizeBytes ?: 0L) > MahpastesApiClient.MAX_UPLOAD_BYTES
    val isImage = metadata?.contentType?.startsWith("image/", ignoreCase = true) == true

    AlertDialog(
        onDismissRequest = { if (!importing) onDismiss() },
        title = { Text("Import File") },
        text = {
            Column(
                verticalArrangement = Arrangement.spacedBy(10.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
            ) {
                if (isImage) {
                    AsyncImage(
                        model = uri,
                        contentDescription = "Selected image preview",
                        contentScale = ContentScale.Crop,
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(140.dp)
                            .clip(RoundedCornerShape(8.dp))
                            .background(MaterialTheme.colorScheme.surfaceVariant),
                    )
                }
                metadata?.let { meta ->
                    val sizePart = meta.sizeBytes?.let { " · ${FormatUtils.formatFileSize(it)}" }.orEmpty()
                    Text(
                        text = "${meta.contentType}$sizePart",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                if (tooLarge) {
                    Text(
                        text = "This file exceeds the 100 MB upload limit.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                        modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                    )
                }
                if (importError != null) {
                    Text(
                        text = importError.orEmpty(),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                        modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                    )
                }
                OutlinedTextField(
                    value = filename,
                    onValueChange = {
                        filename = it
                        importError = null
                    },
                    label = { Text("Filename") },
                    singleLine = true,
                    enabled = !importing,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                    modifier = Modifier.fillMaxWidth(),
                )
                TagSelectorSection(
                    tags = tags,
                    selectedTagIds = selectedTags,
                    syncedTagIds = syncedTagIds,
                    pausedSyncedTagIds = pausedSyncedTagIds,
                    publishedTagIds = publishedTagIds,
                    enabled = !importing,
                    destination = destination,
                    onToggleTag = { tid ->
                        selectedTags = TagTreeHelper.toggleTagRespectingTree(selectedTags, tid, tags)
                    },
                    onCreateTag = { name ->
                        scope.launch {
                            val created = onCreateTagSuspend(name)
                            if (created != null) {
                                val updatedTags = if (tags.any { it.id == created.id }) tags else tags + created
                                selectedTags = TagTreeHelper.toggleTagRespectingTree(selectedTags, created.id, updatedTags)
                            }
                        }
                    },
                )
            }
        },
        confirmButton = {
            Button(
                enabled = !importing && metadata != null && !tooLarge,
                onClick = {
                    val chosenName = filename
                    val chosenTags = selectedTags.toSet()
                    importing = true
                    importError = null
                    scope.launch {
                        try {
                            val result = onImportSuspend(chosenName, chosenTags)
                            result.onSuccess { res ->
                                onSuccess(res)
                            }.onFailure { err ->
                                importError = err.message ?: "Import failed"
                            }
                        } finally {
                            importing = false
                        }
                    }
                },
            ) {
                Text(if (importing) "Saving…" else if (importError != null) "Retry" else "Save")
            }
        },
        dismissButton = {
            TextButton(enabled = !importing, onClick = onDismiss) { Text("Cancel") }
        },
    )
}
