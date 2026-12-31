package com.mahpastes.android.ui.pastes

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Archive
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.DriveFileRenameOutline
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.PauseCircleOutline
import androidx.compose.material.icons.outlined.RssFeed
import androidx.compose.material.icons.outlined.Save
import androidx.compose.material.icons.outlined.Share
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.material.icons.outlined.Unarchive
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.ZoomIn
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import coil3.compose.AsyncImage
import com.mahpastes.android.core.AndroidContentHelper
import com.mahpastes.android.core.RecentTagStore
import com.mahpastes.android.core.RefreshScope
import com.mahpastes.android.core.RunningEngine
import com.mahpastes.android.core.runCatchingNonCancellation
import com.mahpastes.android.data.ApiException
import com.mahpastes.android.data.Clip
import com.mahpastes.android.data.ClipTextResult
import com.mahpastes.android.data.FormatUtils
import com.mahpastes.android.data.ShareStatus
import com.mahpastes.android.data.SyncStatusHelper
import com.mahpastes.android.data.Tag
import com.mahpastes.android.ui.components.SnackbarController
import com.mahpastes.android.ui.components.TagPill
import com.mahpastes.android.ui.components.TagSelectorSection
import com.mahpastes.android.ui.theme.MahpastesThemeTokens
import kotlinx.coroutines.launch
import java.io.File

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun ClipDetailScreen(
    clipId: Long,
    refreshTick: Int,
    engine: RunningEngine,
    shareStatus: ShareStatus,
    onBack: () -> Unit,
    onOpenSync: () -> Unit,
    onUnsavedEditsChanged: (Boolean) -> Unit = {},
    snackbar: SnackbarController,
    onDataChanged: (RefreshScope) -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val extColors = MahpastesThemeTokens.colors
    val scrollBehavior = TopAppBarDefaults.pinnedScrollBehavior()

    var clip by remember(clipId) { mutableStateOf<Clip?>(null) }
    // Always holds the latest remote text snapshot (independent of any open edit draft).
    var latestRemoteText by remember(clipId) { mutableStateOf<ClipTextResult?>(null) }
    var textLoadError by remember(clipId) { mutableStateOf<String?>(null) }
    var allTags by remember(clipId) { mutableStateOf<List<Tag>>(emptyList()) }
    var loading by remember(clipId) { mutableStateOf(true) }

    // Keep draft state strictly in memory (never in rememberSaveable / Binder bundle)
    // so large text clips (up to 16 MiB) never throw TransactionTooLargeException.
    var editingText by remember(clipId) { mutableStateOf(false) }
    var savingText by remember(clipId) { mutableStateOf(false) }
    var draftText by remember(clipId) { mutableStateOf("") }
    var editBaselineHash by remember(clipId) { mutableStateOf("") }
    var remoteChangedWhileEditing by remember(clipId) { mutableStateOf(false) }
    var showConflictDialog by remember(clipId) { mutableStateOf(false) }
    var showDiscardConfirm by remember(clipId) { mutableStateOf(false) }
    var showRenameDialog by remember(clipId) { mutableStateOf(false) }
    var showDeleteConfirm by remember(clipId) { mutableStateOf(false) }
    var showTagSheet by remember(clipId) { mutableStateOf(false) }
    var showImageLightbox by remember(clipId) { mutableStateOf(false) }
    var overflowOpen by remember(clipId) { mutableStateOf(false) }
    var markdownPreviewMode by remember(clipId) { mutableStateOf(true) }
    var stagedMediaFile by remember(clipId) { mutableStateOf<File?>(null) }
    var stagedMediaHash by remember(clipId) { mutableStateOf("") }
    var mediaLoading by remember(clipId) { mutableStateOf(false) }
    var mediaLoadError by remember(clipId) { mutableStateOf<String?>(null) }
    var savingToDevice by remember(clipId) { mutableStateOf(false) }

    val syncedTagIds = remember(allTags, shareStatus) {
        SyncStatusHelper.activeSyncedTagIds(allTags, shareStatus)
    }
    val pausedSyncedTagIds = remember(allTags, shareStatus) {
        SyncStatusHelper.pausedSyncedTagIds(allTags, shareStatus)
    }
    val publishedTagIds = remember(allTags, shareStatus) {
        SyncStatusHelper.activePublishedTagIds(allTags, shareStatus)
    }

    suspend fun reload() {
        runCatchingNonCancellation {
            val loadedClip = engine.api.getClip(clipId)
            val loadedTags = engine.api.listTags()
            clip = loadedClip
            allTags = loadedTags

            if (loadedClip.isText) {
                runCatchingNonCancellation { engine.api.getClipText(clipId) }
                    .onSuccess { res ->
                        textLoadError = null
                        latestRemoteText = res
                        val effectiveHash = res.contentHash.ifBlank { loadedClip.contentHash }
                        if (editingText && editBaselineHash.isNotBlank() && effectiveHash != editBaselineHash) {
                            remoteChangedWhileEditing = true
                        }
                    }
                    .onFailure { err ->
                        textLoadError = err.message ?: "Could not load text"
                    }
            }
        }.onFailure {
            snackbar.show("Failed to load clip: ${it.message}")
        }
        loading = false
    }

    LaunchedEffect(clipId, refreshTick) {
        reload()
    }

    LaunchedEffect(clip?.id, clip?.contentHash, clip?.isPdf, clip?.isAudio, clip?.isVideo) {
        val current = clip ?: return@LaunchedEffect
        if (!current.isPdf && !current.isAudio && !current.isVideo) return@LaunchedEffect
        val key = current.contentHash.ifBlank { "${current.id}_${current.size}" }
        if (stagedMediaFile != null && stagedMediaFile!!.exists() && stagedMediaHash == key) return@LaunchedEffect
        mediaLoading = true
        mediaLoadError = null
        runCatchingNonCancellation {
            AndroidContentHelper.downloadToSharedCache(context, engine.api, current.id, current.displayName)
        }.onSuccess { file ->
            stagedMediaFile = file
            stagedMediaHash = key
        }.onFailure { err ->
            mediaLoadError = err.message ?: "Could not load media file"
        }
        mediaLoading = false
    }

    fun openExternally(current: Clip) {
        scope.launch {
            runCatchingNonCancellation {
                AndroidContentHelper.openClipExternally(
                    context = context,
                    api = engine.api,
                    clipId = current.id,
                    filename = current.displayName,
                    contentType = current.contentType,
                )
            }.onFailure { err ->
                snackbar.show(err.message ?: "Could not open file")
            }
        }
    }

    fun saveToDevice(current: Clip) {
        if (savingToDevice) return
        savingToDevice = true
        scope.launch {
            try {
                runCatchingNonCancellation {
                    AndroidContentHelper.saveClipToDevice(
                        context = context,
                        api = engine.api,
                        clipId = current.id,
                        filename = current.displayName,
                        contentType = current.contentType,
                    )
                }.onSuccess { destination ->
                    snackbar.show("Saved to $destination")
                }.onFailure { err ->
                    snackbar.show("Save failed: ${err.message}")
                }
            } finally {
                savingToDevice = false
            }
        }
    }

    val hasUnsavedDraft = editingText && draftText != (latestRemoteText?.text ?: "")

    LaunchedEffect(hasUnsavedDraft) {
        onUnsavedEditsChanged(hasUnsavedDraft)
    }
    DisposableEffect(clipId) {
        onDispose { onUnsavedEditsChanged(false) }
    }

    fun exitEditOrConfirm() {
        if (hasUnsavedDraft) {
            showDiscardConfirm = true
        } else {
            editingText = false
            draftText = ""
            editBaselineHash = ""
            remoteChangedWhileEditing = false
        }
    }

    fun handleBack() {
        if (editingText) {
            exitEditOrConfirm()
        } else {
            onBack()
        }
    }

    BackHandler(enabled = editingText) {
        exitEditOrConfirm()
    }

    fun saveTextEdits(current: Clip) {
        if (savingText) return
        savingText = true
        scope.launch {
            try {
                runCatchingNonCancellation {
                    // Pass empty filename alongside expectedContentHash so the
                    // server preserves any concurrent remote rename atomically.
                    engine.api.updateClipData(
                        id = current.id,
                        contentType = current.contentType,
                        bytes = draftText.encodeToByteArray(),
                        filename = if (editBaselineHash.isNotBlank()) "" else current.filename,
                        expectedContentHash = editBaselineHash.ifBlank { null },
                    )
                }.onSuccess {
                    editingText = false
                    draftText = ""
                    editBaselineHash = ""
                    remoteChangedWhileEditing = false
                    snackbar.show("Saved changes")
                    onDataChanged(RefreshScope.CLIPS)
                    reload()
                }.onFailure { err ->
                    if (err is ApiException && err.statusCode == 409) {
                        showConflictDialog = true
                    } else {
                        snackbar.show("Save failed: ${err.message}")
                    }
                }
            } finally {
                savingText = false
            }
        }
    }

    fun toggleArchive(current: Clip) {
        val nextArchived = !current.isArchived
        scope.launch {
            runCatchingNonCancellation {
                engine.api.setArchived(current.id, nextArchived)
            }.onSuccess {
                onDataChanged(RefreshScope.CLIPS)
                reload()
                snackbar.show(
                    message = if (nextArchived) "Archived" else "Unarchived",
                    actionLabel = "Undo",
                    onAction = {
                        scope.launch {
                            runCatchingNonCancellation { engine.api.setArchived(current.id, !nextArchived) }
                                .onSuccess {
                                    onDataChanged(RefreshScope.CLIPS)
                                    reload()
                                }
                                .onFailure { snackbar.show("Undo failed: ${it.message}") }
                        }
                    },
                )
            }.onFailure {
                snackbar.show("Action failed: ${it.message}")
            }
        }
    }

    Scaffold(
        modifier = Modifier.nestedScroll(scrollBehavior.nestedScrollConnection),
        topBar = {
            TopAppBar(
                scrollBehavior = scrollBehavior,
                colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.background),
                title = {
                    Text(
                        text = if (editingText) "Editing Paste" else (clip?.displayName ?: "Paste"),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                },
                navigationIcon = {
                    IconButton(onClick = ::handleBack) {
                        Icon(
                            if (editingText) Icons.Outlined.Close else Icons.AutoMirrored.Outlined.ArrowBack,
                            contentDescription = if (editingText) "Cancel edit" else "Back",
                        )
                    }
                },
                actions = {
                    val current = clip
                    if (editingText && current != null) {
                        TextButton(
                            enabled = !savingText,
                            onClick = { saveTextEdits(current) },
                        ) {
                            Icon(Icons.Outlined.Save, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text(if (savingText) "Saving…" else "Save")
                        }
                    } else if (current != null) {
                        IconButton(
                            onClick = {
                                scope.launch {
                                    runCatchingNonCancellation {
                                        AndroidContentHelper.shareClipOut(
                                            context = context,
                                            api = engine.api,
                                            clipId = current.id,
                                            filename = current.displayName,
                                            contentType = current.contentType,
                                            isText = current.isText,
                                            sizeBytes = current.size,
                                        )
                                    }.onFailure {
                                        snackbar.show("Share failed: ${it.message}")
                                    }
                                }
                            }
                        ) {
                            Icon(Icons.Outlined.Share, contentDescription = "Share paste")
                        }
                        Box {
                            IconButton(onClick = { overflowOpen = true }) {
                                Icon(Icons.Outlined.MoreVert, contentDescription = "More paste actions")
                            }
                            DropdownMenu(
                                expanded = overflowOpen,
                                onDismissRequest = { overflowOpen = false },
                            ) {
                                DropdownMenuItem(
                                    text = { Text("Open with…") },
                                    leadingIcon = { Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = null) },
                                    onClick = {
                                        overflowOpen = false
                                        openExternally(current)
                                    },
                                )
                                DropdownMenuItem(
                                    text = { Text(if (savingToDevice) "Saving…" else "Save to device") },
                                    leadingIcon = { Icon(Icons.Outlined.Download, contentDescription = null) },
                                    enabled = !savingToDevice,
                                    onClick = {
                                        overflowOpen = false
                                        saveToDevice(current)
                                    },
                                )
                                HorizontalDivider()
                                DropdownMenuItem(
                                    text = { Text("Rename file") },
                                    leadingIcon = { Icon(Icons.Outlined.DriveFileRenameOutline, contentDescription = null) },
                                    onClick = {
                                        overflowOpen = false
                                        showRenameDialog = true
                                    },
                                )
                                DropdownMenuItem(
                                    text = { Text(if (current.isArchived) "Unarchive" else "Archive") },
                                    leadingIcon = {
                                        Icon(
                                            if (current.isArchived) Icons.Outlined.Unarchive else Icons.Outlined.Archive,
                                            contentDescription = null,
                                        )
                                    },
                                    onClick = {
                                        overflowOpen = false
                                        toggleArchive(current)
                                    },
                                )
                                HorizontalDivider()
                                DropdownMenuItem(
                                    text = { Text("Delete", color = MaterialTheme.colorScheme.error) },
                                    leadingIcon = {
                                        Icon(
                                            Icons.Outlined.Delete,
                                            contentDescription = null,
                                            tint = MaterialTheme.colorScheme.error,
                                        )
                                    },
                                    onClick = {
                                        overflowOpen = false
                                        showDeleteConfirm = true
                                    },
                                )
                            }
                        }
                    }
                },
            )
        }
    ) { padding ->
        if (loading) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(padding),
                contentAlignment = Alignment.Center,
            ) {
                CircularProgressIndicator(
                    modifier = Modifier.semantics { contentDescription = "Loading paste" }
                )
            }
            return@Scaffold
        }

        val current = clip
        if (current == null) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(padding),
                contentAlignment = Alignment.Center,
            ) {
                Text("Clip not found")
            }
            return@Scaffold
        }

        val loadedText = latestRemoteText
        val canEditText = current.isText && loadedText != null && loadedText.isEditable && textLoadError == null
        val clipSync = remember(current.tags, shareStatus) {
            current.tags.firstNotNullOfOrNull { SyncStatusHelper.findSyncForTag(it.name, shareStatus) }
        }
        val clipShare = remember(current.tags, shareStatus) {
            current.tags.firstNotNullOfOrNull { SyncStatusHelper.findShareForTag(it.name, shareStatus) }
        }
        val expiryLabel = remember(current.expiresAt) { FormatUtils.formatExpiryRelative(current.expiresAt) }

        Column(
            verticalArrangement = Arrangement.spacedBy(12.dp),
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .imePadding()
                .verticalScroll(rememberScrollState())
                .padding(16.dp),
        ) {
            // Metadata + expiry line
            val expirySuffix = expiryLabel?.let { " · $it" }.orEmpty()
            Text(
                text = "${current.contentType} · ${FormatUtils.formatFileSize(current.size)} · ${FormatUtils.formatRelativeIso(current.createdAt)}$expirySuffix",
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )

            // Per-clip sync confidence pill
            val (pillBg, pillBorder, pillFg, pillIcon, pillText, pillClickable) = when {
                clipSync != null && (clipSync.paused || clipSync.status == "paused") ->
                    Sextuple(
                        extColors.warningContainer,
                        extColors.warningBorder,
                        extColors.onWarningContainer,
                        Icons.Outlined.PauseCircleOutline,
                        "Sync paused (${clipSync.localTagName})",
                        true,
                    )
                clipSync != null -> {
                    val peerSuffix = if (clipSync.onlinePeers > 0) {
                        " · ${clipSync.onlinePeers} peer${if (clipSync.onlinePeers == 1) "" else "s"} online"
                    } else {
                        " · waiting for peers"
                    }
                    Sextuple(
                        extColors.successContainer,
                        extColors.successBorder,
                        extColors.successText,
                        Icons.Outlined.Sync,
                        "Synced via ${clipSync.localTagName}$peerSuffix",
                        true,
                    )
                }
                clipShare != null ->
                    Sextuple(
                        extColors.infoContainer,
                        extColors.infoBorder,
                        extColors.infoText,
                        Icons.Outlined.RssFeed,
                        "Broadcasting via ${clipShare.tagName}",
                        true,
                    )
                else ->
                    Sextuple(
                        MaterialTheme.colorScheme.surfaceVariant,
                        MaterialTheme.colorScheme.outline,
                        MaterialTheme.colorScheme.onSurfaceVariant,
                        Icons.Outlined.Lock,
                        "Local only — not synced",
                        false,
                    )
            }

            Surface(
                shape = RoundedCornerShape(8.dp),
                color = pillBg,
                border = BorderStroke(1.dp, pillBorder),
                modifier = if (pillClickable) Modifier.clickable(onClick = onOpenSync) else Modifier,
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                ) {
                    Icon(pillIcon, contentDescription = null, tint = pillFg, modifier = Modifier.size(14.dp))
                    Text(
                        text = pillText,
                        style = MaterialTheme.typography.labelSmall,
                        color = pillFg,
                    )
                }
            }

            // Primary actions (FlowRow prevents squeezing at 2.0x font scale)
            if (!editingText) {
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Button(
                        onClick = {
                            scope.launch {
                                runCatchingNonCancellation {
                                    if (current.isText) {
                                        val res = loadedText ?: engine.api.getClipText(current.id)
                                        if (res.tooLarge || !res.validUtf8) {
                                            AndroidContentHelper.copyClipFileToClipboard(context, engine.api, current.id, current.displayName)
                                        } else {
                                            AndroidContentHelper.copyTextToClipboardSafe(
                                                context = context,
                                                label = current.displayName,
                                                text = res.text,
                                                filename = current.displayName,
                                            )
                                        }
                                    } else {
                                        AndroidContentHelper.copyClipFileToClipboard(context, engine.api, current.id, current.displayName)
                                    }
                                }.onSuccess {
                                    snackbar.show("Copied to clipboard")
                                }.onFailure {
                                    snackbar.show("Copy failed: ${it.message}")
                                }
                            }
                        },
                    ) {
                        Icon(Icons.Outlined.ContentCopy, contentDescription = null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("Copy")
                    }

                    if (current.isText) {
                        OutlinedButton(
                            enabled = canEditText,
                            onClick = {
                                if (loadedText != null && loadedText.isEditable) {
                                    draftText = loadedText.text
                                    editBaselineHash = loadedText.contentHash.ifBlank { current.contentHash }
                                    remoteChangedWhileEditing = false
                                    editingText = true
                                }
                            },
                        ) {
                            Icon(Icons.Outlined.Edit, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("Edit")
                        }
                    } else {
                        OutlinedButton(onClick = { openExternally(current) }) {
                            Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("Open")
                        }
                        OutlinedButton(
                            enabled = !savingToDevice,
                            onClick = { saveToDevice(current) },
                        ) {
                            Icon(Icons.Outlined.Download, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(6.dp))
                            Text(if (savingToDevice) "Saving…" else "Save")
                        }
                    }

                    OutlinedButton(onClick = { toggleArchive(current) }) {
                        Icon(
                            if (current.isArchived) Icons.Outlined.Unarchive else Icons.Outlined.Archive,
                            contentDescription = if (current.isArchived) "Unarchive paste" else "Archive paste",
                            modifier = Modifier.size(16.dp),
                        )
                        Spacer(Modifier.width(6.dp))
                        Text(if (current.isArchived) "Unarchive" else "Archive")
                    }
                }
            }

            // Fast top-of-detail tag bar (no scrolling past long text to manage tags!)
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier.fillMaxWidth(),
            ) {
                current.tags.forEach { tag ->
                    TagPill(
                        tag = tag,
                        isSynced = tag.id in syncedTagIds,
                        isSyncPaused = tag.id in pausedSyncedTagIds,
                        isPublished = tag.id in publishedTagIds,
                        onClick = { showTagSheet = true },
                    )
                }
                AssistChip(
                    onClick = { showTagSheet = true },
                    label = { Text(if (current.tags.isEmpty()) "Add tag" else "Edit tags") },
                    leadingIcon = {
                        Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(16.dp))
                    },
                )
            }

            if (remoteChangedWhileEditing) {
                Surface(
                    shape = RoundedCornerShape(8.dp),
                    color = extColors.warningContainer,
                    border = BorderStroke(1.dp, extColors.warningBorder),
                    modifier = Modifier
                        .fillMaxWidth()
                        .semantics { liveRegion = LiveRegionMode.Polite },
                ) {
                    Text(
                        text = "This paste was updated by another peer while you were editing. Saving will let you keep a separate copy or reload the latest version.",
                        color = extColors.onWarningContainer,
                        style = MaterialTheme.typography.bodySmall,
                        modifier = Modifier.padding(10.dp),
                    )
                }
            }

            when {
                current.isImage -> {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(MaterialTheme.colorScheme.surfaceVariant)
                            .clickable { showImageLightbox = true },
                    ) {
                        AsyncImage(
                            model = engine.api.clipDataUrl(current.id),
                            imageLoader = engine.imageLoader,
                            contentDescription = "${current.displayName}, tap to zoom",
                            contentScale = ContentScale.Fit,
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 180.dp, max = 420.dp),
                        )
                        Surface(
                            shape = RoundedCornerShape(6.dp),
                            color = Color.Black.copy(alpha = 0.55f),
                            modifier = Modifier
                                .align(Alignment.BottomEnd)
                                .padding(8.dp),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp),
                                modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                            ) {
                                Icon(
                                    Icons.Outlined.ZoomIn,
                                    contentDescription = null,
                                    tint = Color.White,
                                    modifier = Modifier.size(14.dp),
                                )
                                Text("Zoom", style = MaterialTheme.typography.labelSmall, color = Color.White)
                            }
                        }
                    }
                }
                current.isText -> {
                    when {
                        editingText -> {
                            OutlinedTextField(
                                value = draftText,
                                onValueChange = { draftText = it },
                                minLines = 10,
                                maxLines = 24,
                                textStyle = MaterialTheme.typography.bodyMedium.copy(
                                    fontFamily = if (current.isCodeLike) FontFamily.Monospace else FontFamily.Default,
                                ),
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                        textLoadError != null -> {
                            Surface(
                                shape = RoundedCornerShape(10.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .semantics { liveRegion = LiveRegionMode.Polite },
                            ) {
                                Text(
                                    text = "Unable to load text content: $textLoadError",
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = MaterialTheme.colorScheme.error,
                                    modifier = Modifier.padding(16.dp),
                                )
                            }
                        }
                        loadedText == null -> {
                            Box(
                                contentAlignment = Alignment.Center,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(24.dp),
                            ) {
                                CircularProgressIndicator(
                                    modifier = Modifier
                                        .size(24.dp)
                                        .semantics { contentDescription = "Loading text content" }
                                )
                            }
                        }
                        loadedText.tooLarge -> {
                            Surface(
                                shape = RoundedCornerShape(10.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant,
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Text(
                                    text = "This text paste is too large (${FormatUtils.formatFileSize(loadedText.size.toLong())}) to view or edit inline. Use Copy or Share to handle it as a file.",
                                    style = MaterialTheme.typography.bodyMedium,
                                    modifier = Modifier.padding(16.dp),
                                )
                            }
                        }
                        !loadedText.validUtf8 -> {
                            Surface(
                                shape = RoundedCornerShape(10.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant,
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Text(
                                    text = "This clip contains non-UTF-8 bytes and cannot be edited as text. Use Copy or Share to handle it as a file.",
                                    style = MaterialTheme.typography.bodyMedium,
                                    modifier = Modifier.padding(16.dp),
                                )
                            }
                        }
                        else -> {
                            if (current.isMarkdown) {
                                Row(
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    FilterChip(
                                        selected = markdownPreviewMode,
                                        onClick = { markdownPreviewMode = true },
                                        label = { Text("Preview") },
                                        leadingIcon = {
                                            Icon(Icons.Outlined.Visibility, contentDescription = null, modifier = Modifier.size(16.dp))
                                        },
                                    )
                                    FilterChip(
                                        selected = !markdownPreviewMode,
                                        onClick = { markdownPreviewMode = false },
                                        label = { Text("Raw") },
                                        leadingIcon = {
                                            Icon(Icons.Outlined.Code, contentDescription = null, modifier = Modifier.size(16.dp))
                                        },
                                    )
                                }
                            }

                            if (current.isMarkdown && markdownPreviewMode) {
                                MarkdownPreview(markdown = loadedText.text)
                            } else {
                                Surface(
                                    shape = RoundedCornerShape(10.dp),
                                    color = if (current.isCodeLike) extColors.codeSurface else MaterialTheme.colorScheme.surface,
                                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    SelectionContainer {
                                        Text(
                                            text = loadedText.text.ifEmpty { "(empty paste)" },
                                            style = MaterialTheme.typography.bodyMedium,
                                            color = if (loadedText.text.isEmpty()) {
                                                MaterialTheme.colorScheme.onSurfaceVariant
                                            } else {
                                                MaterialTheme.colorScheme.onSurface
                                            },
                                            fontFamily = if (current.isCodeLike) FontFamily.Monospace else FontFamily.Default,
                                            modifier = Modifier.padding(14.dp),
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
                current.isPdf || current.isAudio || current.isVideo -> {
                    when {
                        mediaLoading -> {
                            Surface(
                                shape = RoundedCornerShape(10.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant,
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                                    modifier = Modifier.padding(16.dp),
                                ) {
                                    CircularProgressIndicator(
                                        modifier = Modifier
                                            .size(22.dp)
                                            .semantics { contentDescription = "Loading media preview" },
                                    )
                                    Text("Loading media preview…", style = MaterialTheme.typography.bodyMedium)
                                }
                            }
                        }
                        mediaLoadError != null -> {
                            Surface(
                                shape = RoundedCornerShape(10.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant,
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Column(
                                    verticalArrangement = Arrangement.spacedBy(8.dp),
                                    modifier = Modifier.padding(16.dp),
                                ) {
                                    Text(
                                        text = "Could not preview media: $mediaLoadError",
                                        style = MaterialTheme.typography.bodyMedium,
                                        color = MaterialTheme.colorScheme.error,
                                    )
                                    OutlinedButton(onClick = { openExternally(current) }) {
                                        Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = null, modifier = Modifier.size(16.dp))
                                        Spacer(Modifier.width(6.dp))
                                        Text("Open with another app")
                                    }
                                }
                            }
                        }
                        stagedMediaFile != null -> {
                            val file = stagedMediaFile!!
                            when {
                                current.isPdf -> PdfClipViewer(
                                    file = file,
                                    onOpenExternally = { openExternally(current) },
                                )
                                current.isAudio -> AudioClipPlayer(
                                    file = file,
                                    filename = current.displayName,
                                )
                                else -> VideoClipPlayer(file = file)
                            }
                        }
                    }
                }
                else -> {
                    Surface(
                        shape = RoundedCornerShape(10.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(
                            verticalArrangement = Arrangement.spacedBy(10.dp),
                            modifier = Modifier.padding(16.dp),
                        ) {
                            Text(
                                text = "${current.displayName} (${current.contentType}, ${FormatUtils.formatFileSize(current.size)})",
                                style = MaterialTheme.typography.bodyMedium,
                            )
                            Text(
                                text = "Preview isn't available for this file type. Open it in another app or save it to your device.",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }

            Spacer(Modifier.height(16.dp))
        }
    }

    if (showTagSheet && clip != null) {
        val current = clip!!
        val selectedIds = remember(current.tags) { current.tags.map { it.id }.toSet() }
        val destination = remember(selectedIds, allTags, shareStatus) {
            SyncStatusHelper.describeSaveDestination(selectedIds, allTags, shareStatus)
        }
        ModalBottomSheet(onDismissRequest = { showTagSheet = false }) {
            Column(
                verticalArrangement = Arrangement.spacedBy(10.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 20.dp, vertical = 8.dp),
            ) {
                Text("Manage Tags", style = MaterialTheme.typography.titleMedium)
                TagSelectorSection(
                    tags = allTags,
                    selectedTagIds = selectedIds,
                    syncedTagIds = syncedTagIds,
                    pausedSyncedTagIds = pausedSyncedTagIds,
                    publishedTagIds = publishedTagIds,
                    destination = destination,
                    onToggleTag = { tagId ->
                        val attached = current.tags.any { it.id == tagId }
                        scope.launch {
                            runCatchingNonCancellation {
                                if (attached) {
                                    engine.api.removeTagFromClip(current.id, tagId)
                                } else {
                                    engine.api.addTagToClip(current.id, tagId)
                                    RecentTagStore.recordUsedTags(context, listOf(tagId))
                                }
                            }.onSuccess {
                                onDataChanged(RefreshScope.ALL)
                                reload()
                            }.onFailure {
                                snackbar.show("Tag update failed: ${it.message}")
                            }
                        }
                    },
                    onCreateTag = { name ->
                        scope.launch {
                            runCatchingNonCancellation {
                                val created = engine.api.createTag(name)
                                engine.api.addTagToClip(current.id, created.id)
                                created
                            }.onSuccess {
                                onDataChanged(RefreshScope.ALL)
                                reload()
                            }.onFailure {
                                snackbar.show("Create tag failed: ${it.message}")
                            }
                        }
                    },
                )
                Spacer(Modifier.height(16.dp))
            }
        }
    }

    if (showImageLightbox && clip != null) {
        val current = clip!!
        FullscreenImageLightbox(
            model = engine.api.clipDataUrl(current.id),
            imageLoader = engine.imageLoader,
            title = current.displayName,
            onDismiss = { showImageLightbox = false },
        )
    }

    if (showDiscardConfirm) {
        AlertDialog(
            onDismissRequest = { showDiscardConfirm = false },
            title = { Text("Discard unsaved edits?") },
            text = { Text("You have unsaved text changes that will be lost.") },
            confirmButton = {
                Button(
                    colors = ButtonDefaults.buttonColors(
                        containerColor = extColors.destructiveContainer,
                        contentColor = extColors.onDestructive,
                    ),
                    onClick = {
                        showDiscardConfirm = false
                        editingText = false
                        draftText = ""
                        editBaselineHash = ""
                        remoteChangedWhileEditing = false
                    },
                ) { Text("Discard") }
            },
            dismissButton = {
                TextButton(onClick = { showDiscardConfirm = false }) { Text("Keep Editing") }
            },
        )
    }

    if (showConflictDialog && clip != null) {
        val current = clip!!
        var showRemotePreview by remember { mutableStateOf(false) }
        val remoteSnippet = remember(latestRemoteText) {
            latestRemoteText?.text?.lines()?.take(6)?.joinToString("\n").orEmpty()
        }
        AlertDialog(
            onDismissRequest = { showConflictDialog = false },
            title = { Text("Paste Modified Remotely") },
            text = {
                Column(
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                    modifier = Modifier.verticalScroll(rememberScrollState()),
                ) {
                    Text("Another peer edited this paste while you were editing. Save your draft as a new copy so nothing is lost, or reload the latest remote version.")
                    if (remoteSnippet.isNotBlank()) {
                        TextButton(onClick = { showRemotePreview = !showRemotePreview }) {
                            Text(if (showRemotePreview) "Hide remote preview" else "Preview remote version")
                        }
                        if (showRemotePreview) {
                            Surface(
                                shape = RoundedCornerShape(8.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant,
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Text(
                                    text = remoteSnippet,
                                    style = MaterialTheme.typography.bodySmall,
                                    fontFamily = FontFamily.Monospace,
                                    maxLines = 6,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.padding(10.dp),
                                )
                            }
                        }
                    }
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        scope.launch {
                            runCatchingNonCancellation {
                                val base = current.filename.ifBlank { "paste.txt" }
                                val dot = base.lastIndexOf('.')
                                val copyName = if (dot > 0) {
                                    "${base.substring(0, dot)} (edit copy)${base.substring(dot)}"
                                } else {
                                    "$base (edit copy)"
                                }
                                val res = engine.api.uploadClip(
                                    bytes = draftText.encodeToByteArray(),
                                    filename = copyName,
                                    contentType = current.contentType,
                                    tagIds = emptyList(),
                                    knownTags = allTags,
                                )
                                if (res.created) {
                                    val tagErrors = mutableListOf<String>()
                                    for (t in current.tags) {
                                        runCatchingNonCancellation {
                                            engine.api.addTagToClip(res.clip.id, t.id)
                                        }.onFailure { err ->
                                            tagErrors.add("${t.name}: ${err.message}")
                                        }
                                    }
                                    res.copy(taggingErrors = tagErrors)
                                } else {
                                    res
                                }
                            }.onSuccess { res ->
                                showConflictDialog = false
                                when {
                                    !res.created -> {
                                        snackbar.show("Identical text already exists as clip #${res.clip.id}; draft kept open")
                                    }
                                    res.taggingErrors.isNotEmpty() -> {
                                        editingText = false
                                        draftText = ""
                                        editBaselineHash = ""
                                        remoteChangedWhileEditing = false
                                        snackbar.show("Saved copy #${res.clip.id}, but tagging failed: ${res.taggingErrors.joinToString("; ")}")
                                        onDataChanged(RefreshScope.ALL)
                                        reload()
                                    }
                                    else -> {
                                        editingText = false
                                        draftText = ""
                                        editBaselineHash = ""
                                        remoteChangedWhileEditing = false
                                        snackbar.show("Saved your edits as a new copy")
                                        onDataChanged(RefreshScope.ALL)
                                        reload()
                                    }
                                }
                            }.onFailure {
                                snackbar.show("Could not save copy: ${it.message}")
                            }
                        }
                    },
                ) { Text("Save as Copy") }
            },
            dismissButton = {
                TextButton(
                    onClick = {
                        showConflictDialog = false
                        editingText = false
                        draftText = ""
                        editBaselineHash = ""
                        remoteChangedWhileEditing = false
                        scope.launch { reload() }
                    },
                ) { Text("Reload Latest") }
            },
        )
    }

    if (showRenameDialog && clip != null) {
        var newName by remember { mutableStateOf(clip!!.filename) }
        fun submitRename() {
            if (newName.isBlank()) return
            scope.launch {
                runCatchingNonCancellation { engine.api.renameClip(clipId, newName.trim()) }
                    .onSuccess {
                        showRenameDialog = false
                        snackbar.show("Renamed")
                        onDataChanged(RefreshScope.CLIPS)
                        reload()
                    }
                    .onFailure { snackbar.show("Rename failed: ${it.message}") }
            }
        }
        AlertDialog(
            onDismissRequest = { showRenameDialog = false },
            title = { Text("Rename Paste") },
            text = {
                OutlinedTextField(
                    value = newName,
                    onValueChange = { newName = it },
                    label = { Text("Filename") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { submitRename() }),
                    modifier = Modifier.fillMaxWidth(),
                )
            },
            confirmButton = {
                Button(
                    enabled = newName.isNotBlank(),
                    onClick = ::submitRename,
                ) { Text("Save") }
            },
            dismissButton = {
                TextButton(onClick = { showRenameDialog = false }) { Text("Cancel") }
            },
        )
    }

    if (showDeleteConfirm && clip != null) {
        val current = clip!!
        val syncedRoot = remember(current.tags, shareStatus) {
            current.tags.firstNotNullOfOrNull { SyncStatusHelper.findSyncForTag(it.name, shareStatus) }
        }
        AlertDialog(
            onDismissRequest = { showDeleteConfirm = false },
            title = { Text("Delete Paste?") },
            text = {
                Text(
                    if (syncedRoot != null) {
                        "Permanently deletes this paste here and on all peers synced to \"${syncedRoot.localTagName}\"."
                    } else {
                        "Permanently deletes this local paste from this device."
                    }
                )
            },
            confirmButton = {
                Button(
                    colors = ButtonDefaults.buttonColors(
                        containerColor = extColors.destructiveContainer,
                        contentColor = extColors.onDestructive,
                    ),
                    onClick = {
                        scope.launch {
                            runCatchingNonCancellation { engine.api.deleteClip(clipId) }
                                .onSuccess {
                                    showDeleteConfirm = false
                                    snackbar.show("Deleted")
                                    onDataChanged(RefreshScope.ALL)
                                    onBack()
                                }
                                .onFailure { snackbar.show("Delete failed: ${it.message}") }
                        }
                    },
                ) { Text("Delete") }
            },
            dismissButton = {
                TextButton(onClick = { showDeleteConfirm = false }) { Text("Cancel") }
            },
        )
    }
}

@Composable
private fun FullscreenImageLightbox(
    model: Any,
    imageLoader: coil3.ImageLoader,
    title: String,
    onDismiss: () -> Unit,
) {
    var scale by remember { mutableFloatStateOf(1f) }
    var offset by remember { mutableStateOf(Offset.Zero) }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false),
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(Color.Black)
                .safeDrawingPadding(),
        ) {
            AsyncImage(
                model = model,
                imageLoader = imageLoader,
                contentDescription = title,
                contentScale = ContentScale.Fit,
                modifier = Modifier
                    .fillMaxSize()
                    .pointerInput(Unit) {
                        detectTapGestures(
                            onDoubleTap = {
                                if (scale > 1.2f) {
                                    scale = 1f
                                    offset = Offset.Zero
                                } else {
                                    scale = 2.5f
                                }
                            },
                        )
                    }
                    .pointerInput(Unit) {
                        detectTransformGestures { _, pan, zoom, _ ->
                            val nextScale = (scale * zoom).coerceIn(1f, 5f)
                            scale = nextScale
                            offset = if (nextScale > 1f) offset + pan else Offset.Zero
                        }
                    }
                    .graphicsLayer(
                        scaleX = scale,
                        scaleY = scale,
                        translationX = offset.x,
                        translationY = offset.y,
                    ),
            )
            IconButton(
                onClick = onDismiss,
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(12.dp),
            ) {
                Icon(Icons.Outlined.Close, contentDescription = "Close fullscreen image", tint = Color.White)
            }
        }
    }
}

private data class Sextuple<A, B, C, D, E, F>(
    val a: A,
    val b: B,
    val c: C,
    val d: D,
    val e: E,
    val f: F,
)
