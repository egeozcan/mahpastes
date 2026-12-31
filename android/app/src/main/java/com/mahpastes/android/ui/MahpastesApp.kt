package com.mahpastes.android.ui

import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Label
import androidx.compose.material.icons.automirrored.outlined.Label
import androidx.compose.material.icons.filled.ContentPaste
import androidx.compose.material.icons.filled.Sync
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.automirrored.outlined.InsertDriveFile
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage
import com.mahpastes.android.core.AndroidContentHelper
import com.mahpastes.android.core.EngineRepository
import com.mahpastes.android.core.EngineState
import com.mahpastes.android.core.FileMetadata
import com.mahpastes.android.core.RefreshScope
import com.mahpastes.android.core.RunningEngine
import com.mahpastes.android.core.runCatchingNonCancellation
import com.mahpastes.android.data.AggregateSyncKind
import com.mahpastes.android.data.FormatUtils
import com.mahpastes.android.data.ShareStatus
import com.mahpastes.android.data.SyncStatusHelper
import com.mahpastes.android.data.Tag
import com.mahpastes.android.data.TagTreeHelper
import com.mahpastes.android.ui.components.SnackbarController
import com.mahpastes.android.ui.components.TagSelectorSection
import com.mahpastes.android.ui.pastes.ClipDetailScreen
import com.mahpastes.android.ui.pastes.PastesScreen
import com.mahpastes.android.ui.scanner.QrScannerScreen
import com.mahpastes.android.ui.sync.SyncScreen
import com.mahpastes.android.ui.tags.TagsScreen
import com.mahpastes.android.ui.theme.Amber500
import com.mahpastes.android.ui.theme.Emerald500
import com.mahpastes.android.ui.theme.Sky500
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

enum class TopTab(val label: String) {
    PASTES("Pastes"),
    TAGS("Tags"),
    SYNC("Sync"),
}

/**
 * Outer shell leaves status bar / top insets untouched so each child screen's TopAppBar
 * receives the real system status bar + display cutout insets.
 */
internal fun outerShellContentWindowInsets(): WindowInsets = WindowInsets(0, 0, 0, 0)

/**
 * Consumes ONLY the bottom bar padding applied by the outer shell (never top insets).
 */
internal fun consumedShellPadding(scaffoldPadding: PaddingValues, showBottomBar: Boolean): PaddingValues =
    if (showBottomBar) {
        PaddingValues(bottom = scaffoldPadding.calculateBottomPadding())
    } else {
        PaddingValues(0.dp)
    }

data class IncomingSharePayload(
    val text: String? = null,
    val subject: String? = null,
    val uris: List<Uri> = emptyList(),
    val mimeType: String? = null,
)

@Composable
fun MahpastesApp(
    repository: EngineRepository,
    incomingShare: IncomingSharePayload?,
    onClearIncomingShare: () -> Unit,
    onRequestNotificationPermission: () -> Unit = {},
) {
    val engineState by repository.state.collectAsState()
    val snackbarHostState = remember { SnackbarHostState() }
    val scope = rememberCoroutineScope()
    val snackbar = remember(snackbarHostState, scope) {
        SnackbarController(snackbarHostState, scope)
    }

    Surface(
        color = MaterialTheme.colorScheme.background,
        modifier = Modifier.fillMaxSize(),
    ) {
        when (val state = engineState) {
            is EngineState.Starting -> {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .safeDrawingPadding(),
                    contentAlignment = Alignment.Center,
                ) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        CircularProgressIndicator(
                            modifier = Modifier.semantics { contentDescription = "Loading Mahpastes engine" }
                        )
                        Spacer(Modifier.height(14.dp))
                        Text("Starting Mahpastes P2P engine…", style = MaterialTheme.typography.bodyMedium)
                    }
                }
            }
            is EngineState.Failed -> {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .safeDrawingPadding()
                        .padding(28.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        Text(
                            "Failed to start Mahpastes engine",
                            style = MaterialTheme.typography.titleMedium,
                            textAlign = TextAlign.Center,
                        )
                        Spacer(Modifier.height(8.dp))
                        Text(
                            state.message,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.error,
                            textAlign = TextAlign.Center,
                        )
                        Spacer(Modifier.height(16.dp))
                        Button(onClick = { repository.ensureStarted() }) {
                            Text("Retry")
                        }
                    }
                }
            }
            is EngineState.Running -> {
                MainShell(
                    engine = state.engine,
                    repository = repository,
                    snackbarHostState = snackbarHostState,
                    snackbar = snackbar,
                    incomingShare = incomingShare,
                    onClearIncomingShare = onClearIncomingShare,
                    onRequestNotificationPermission = onRequestNotificationPermission,
                )
            }
        }
    }
}

@Composable
private fun MainShell(
    engine: RunningEngine,
    repository: EngineRepository,
    snackbarHostState: SnackbarHostState,
    snackbar: SnackbarController,
    incomingShare: IncomingSharePayload?,
    onClearIncomingShare: () -> Unit,
    onRequestNotificationPermission: () -> Unit,
) {
    var activeTabName by rememberSaveable { mutableStateOf(TopTab.PASTES.name) }
    val activeTab = remember(activeTabName) { TopTab.valueOf(activeTabName) }
    var selectedTagFilter by rememberSaveable { mutableStateOf<Long?>(null) }
    var openClipId by rememberSaveable { mutableStateOf<Long?>(null) }
    var scannerOpen by rememberSaveable { mutableStateOf(false) }
    var pendingScannedInvite by remember { mutableStateOf<String?>(null) }
    var pendingOpenJoinManual by remember { mutableStateOf(false) }
    var pendingSyncTagId by remember { mutableStateOf<Long?>(null) }

    // Hoisted single source of truth for ShareStatus across all tabs & detail views.
    var shareStatus by remember { mutableStateOf(ShareStatus()) }

    var clipsTick by remember { mutableIntStateOf(0) }
    var tagsTick by remember { mutableIntStateOf(0) }
    var syncTick by remember { mutableIntStateOf(0) }

    LaunchedEffect(engine, syncTick) {
        runCatchingNonCancellation { engine.api.getShareStatus() }
            .onSuccess { shareStatus = it }
    }

    LaunchedEffect(repository) {
        var flushJob: Job? = null
        var needClips = false
        var needTags = false
        var needSync = false
        repository.events.collect { refreshScope ->
            when (refreshScope) {
                RefreshScope.CLIPS -> needClips = true
                RefreshScope.TAGS -> needTags = true
                RefreshScope.SYNC -> needSync = true
                RefreshScope.ALL -> {
                    needClips = true
                    needTags = true
                    needSync = true
                }
            }
            if (flushJob?.isActive != true) {
                flushJob = launch {
                    delay(200)
                    if (needClips) {
                        needClips = false
                        clipsTick++
                    }
                    if (needTags) {
                        needTags = false
                        tagsTick++
                    }
                    if (needSync) {
                        needSync = false
                        syncTick++
                    }
                }
            }
        }
    }

    BackHandler(enabled = scannerOpen) {
        scannerOpen = false
    }
    BackHandler(enabled = !scannerOpen && openClipId != null) {
        openClipId = null
    }

    val aggregateSync = remember(shareStatus, engine.p2pEnabled) {
        SyncStatusHelper.aggregateState(shareStatus, engine.p2pEnabled)
    }
    val syncTabBadgeColor = when (aggregateSync.kind) {
        AggregateSyncKind.SYNCED_ONLINE -> Emerald500
        AggregateSyncKind.SYNCING -> Sky500
        AggregateSyncKind.PAUSED, AggregateSyncKind.OFFLINE_LOCAL_ONLY -> Amber500
        AggregateSyncKind.WAITING_FOR_PEERS, AggregateSyncKind.IDLE -> null
    }

    val showBottomBar = !scannerOpen && openClipId == null

    Scaffold(
        contentWindowInsets = outerShellContentWindowInsets(),
        snackbarHost = { SnackbarHost(snackbarHostState) },
        bottomBar = {
            if (showBottomBar) {
                Column {
                    HorizontalDivider(thickness = 1.dp, color = MaterialTheme.colorScheme.outline)
                    NavigationBar(containerColor = MaterialTheme.colorScheme.surface) {
                        NavigationBarItem(
                            selected = activeTab == TopTab.PASTES,
                            onClick = { activeTabName = TopTab.PASTES.name },
                            icon = {
                                Icon(
                                    if (activeTab == TopTab.PASTES) Icons.Filled.ContentPaste else Icons.Outlined.ContentPaste,
                                    contentDescription = null,
                                )
                            },
                            label = { Text(TopTab.PASTES.label) },
                        )
                        NavigationBarItem(
                            selected = activeTab == TopTab.TAGS,
                            onClick = { activeTabName = TopTab.TAGS.name },
                            icon = {
                                Icon(
                                    if (activeTab == TopTab.TAGS) Icons.AutoMirrored.Filled.Label else Icons.AutoMirrored.Outlined.Label,
                                    contentDescription = null,
                                )
                            },
                            label = { Text(TopTab.TAGS.label) },
                        )
                        NavigationBarItem(
                            selected = activeTab == TopTab.SYNC,
                            onClick = { activeTabName = TopTab.SYNC.name },
                            icon = {
                                BadgedBox(
                                    badge = {
                                        if (syncTabBadgeColor != null) {
                                            Badge(containerColor = syncTabBadgeColor)
                                        }
                                    }
                                ) {
                                    Icon(
                                        if (activeTab == TopTab.SYNC) Icons.Filled.Sync else Icons.Outlined.Sync,
                                        contentDescription = null,
                                    )
                                }
                            },
                            label = { Text(TopTab.SYNC.label) },
                        )
                    }
                }
            }
        },
    ) { padding ->
        val shellPadding = consumedShellPadding(padding, showBottomBar)
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(shellPadding)
                .consumeWindowInsets(shellPadding)
        ) {
            when {
                scannerOpen -> {
                    DisposableEffect(repository) {
                        val release = repository.acquirePairingDiscovery()
                        onDispose { release() }
                    }
                    QrScannerScreen(
                        onScanned = { scanned ->
                            scannerOpen = false
                            pendingScannedInvite = scanned
                            activeTabName = TopTab.SYNC.name
                        },
                        onPasteLinkInstead = {
                            scannerOpen = false
                            pendingOpenJoinManual = true
                            activeTabName = TopTab.SYNC.name
                        },
                        onClose = { scannerOpen = false },
                    )
                }
                openClipId != null -> ClipDetailScreen(
                    clipId = openClipId!!,
                    refreshTick = clipsTick,
                    engine = engine,
                    shareStatus = shareStatus,
                    onBack = { openClipId = null },
                    onOpenSync = {
                        openClipId = null
                        activeTabName = TopTab.SYNC.name
                    },
                    snackbar = snackbar,
                    onDataChanged = { repository.emitLocalRefresh(it) },
                )
                else -> when (activeTab) {
                    TopTab.PASTES -> PastesScreen(
                        engine = engine,
                        shareStatus = shareStatus,
                        selectedTagId = selectedTagFilter,
                        onSelectTagId = { selectedTagFilter = it },
                        refreshTick = clipsTick,
                        onOpenClip = { openClipId = it },
                        snackbar = snackbar,
                        onDataChanged = { repository.emitLocalRefresh(it) },
                    )
                    TopTab.TAGS -> TagsScreen(
                        engine = engine,
                        shareStatus = shareStatus,
                        refreshTick = tagsTick,
                        onOpenTagPastes = { tid ->
                            selectedTagFilter = tid
                            activeTabName = TopTab.PASTES.name
                        },
                        onSyncTag = { tag ->
                            pendingSyncTagId = tag.id
                            activeTabName = TopTab.SYNC.name
                        },
                        onManageSync = {
                            activeTabName = TopTab.SYNC.name
                        },
                        snackbar = snackbar,
                        onDataChanged = { repository.emitLocalRefresh(it) },
                    )
                    TopTab.SYNC -> SyncScreen(
                        engine = engine,
                        repository = repository,
                        shareStatus = shareStatus,
                        onUpdateShareStatus = { shareStatus = it },
                        refreshTick = syncTick,
                        pendingScannedInvite = pendingScannedInvite,
                        onConsumedScannedInvite = { pendingScannedInvite = null },
                        pendingOpenJoinManual = pendingOpenJoinManual,
                        onConsumedOpenJoinManual = { pendingOpenJoinManual = false },
                        pendingSyncTagId = pendingSyncTagId,
                        onConsumedSyncTagId = { pendingSyncTagId = null },
                        onOpenQrScanner = { scannerOpen = true },
                        onOpenTagPastes = { tid ->
                            selectedTagFilter = tid
                            activeTabName = TopTab.PASTES.name
                        },
                        onRequestNotificationPermission = onRequestNotificationPermission,
                        snackbar = snackbar,
                        onDataChanged = { repository.emitLocalRefresh(it) },
                    )
                }
            }
        }
    }

    incomingShare?.let { payload ->
        IncomingShareDialog(
            engine = engine,
            payload = payload,
            onSaved = { msg ->
                onClearIncomingShare()
                snackbar.show(msg)
                repository.emitLocalRefresh(RefreshScope.ALL)
                activeTabName = TopTab.PASTES.name
            },
            onPartialSaved = {
                repository.emitLocalRefresh(RefreshScope.ALL)
            },
            onDismiss = onClearIncomingShare,
        )
    }
}

@Composable
private fun IncomingShareDialog(
    engine: RunningEngine,
    payload: IncomingSharePayload,
    onSaved: (String) -> Unit,
    onPartialSaved: () -> Unit,
    onDismiss: () -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var tags by remember { mutableStateOf<List<Tag>>(emptyList()) }
    var shareStatus by remember { mutableStateOf(ShareStatus()) }
    var tagsReady by remember(payload) { mutableStateOf(false) }
    var statusLoadError by remember(payload) { mutableStateOf<String?>(null) }

    // Default incoming shares strictly to local storage (no silent auto-selection of synced tags).
    var selectedTagIds by remember(payload) { mutableStateOf<Set<Long>>(emptySet()) }
    var pendingUris by remember(payload) { mutableStateOf(payload.uris) }
    var uriMetadata by remember(payload) { mutableStateOf<Map<Uri, FileMetadata>>(emptyMap()) }
    var savedCountTotal by remember(payload) { mutableIntStateOf(0) }
    var textDraft by remember(payload) { mutableStateOf(payload.text.orEmpty()) }
    var filename by remember(payload) { mutableStateOf(payload.subject.orEmpty()) }
    var saving by remember { mutableStateOf(false) }
    var saveError by remember(payload) { mutableStateOf<String?>(null) }

    val syncedTagIds = remember(tags, shareStatus) { SyncStatusHelper.activeSyncedTagIds(tags, shareStatus) }
    val pausedSyncedTagIds = remember(tags, shareStatus) { SyncStatusHelper.pausedSyncedTagIds(tags, shareStatus) }
    val publishedTagIds = remember(tags, shareStatus) { SyncStatusHelper.activePublishedTagIds(tags, shareStatus) }
    val saveDestination = remember(selectedTagIds, tags, shareStatus, tagsReady) {
        if (tagsReady) SyncStatusHelper.describeSaveDestination(selectedTagIds, tags, shareStatus)
        else SyncStatusHelper.describeSaveDestination(emptySet(), emptyList(), ShareStatus())
    }

    LaunchedEffect(payload) {
        if (payload.uris.isNotEmpty()) {
            val loadedMeta = withContext(Dispatchers.IO) {
                payload.uris.associateWith { uri ->
                    runCatching { AndroidContentHelper.queryMetadata(context, uri, payload.mimeType) }
                        .getOrElse { FileMetadata("shared_item", payload.mimeType ?: "application/octet-stream", null) }
                }
            }
            uriMetadata = loadedMeta
            if (payload.uris.size == 1 && filename.isBlank()) {
                filename = loadedMeta[payload.uris.first()]?.filename.orEmpty()
            }
        }
        val loadRes = runCatchingNonCancellation {
            val loadedTags = engine.api.listTags()
            val loadedStatus = engine.api.getShareStatus()
            loadedTags to loadedStatus
        }
        loadRes.onSuccess { (loadedTags, loadedStatus) ->
            tags = loadedTags
            shareStatus = loadedStatus
            tagsReady = true
            statusLoadError = null
        }.onFailure { err ->
            tagsReady = false
            statusLoadError = "Could not load tag sync status (${err.message}). You can still save locally without tags."
        }
    }

    AlertDialog(
        onDismissRequest = { if (!saving) onDismiss() },
        title = { Text("Save to Mahpastes") },
        text = {
            Column(
                verticalArrangement = Arrangement.spacedBy(10.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
            ) {
                if (payload.uris.isNotEmpty()) {
                    val savedPrefix = if (savedCountTotal > 0) "Saved $savedCountTotal item(s). " else ""
                    if (pendingUris.size == 1) {
                        val singleUri = pendingUris.first()
                        val meta = uriMetadata[singleUri]
                        val isImage = (meta?.contentType ?: payload.mimeType).orEmpty().startsWith("image/", ignoreCase = true)
                        if (isImage) {
                            AsyncImage(
                                model = singleUri,
                                contentDescription = "Shared image preview",
                                contentScale = ContentScale.Crop,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(150.dp)
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(MaterialTheme.colorScheme.surfaceVariant),
                            )
                        }
                        if (meta != null) {
                            val sizePart = meta.sizeBytes?.let { " · ${FormatUtils.formatFileSize(it)}" }.orEmpty()
                            Text(
                                text = "${savedPrefix}${meta.contentType}$sizePart",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        OutlinedTextField(
                            value = filename,
                            onValueChange = { filename = it },
                            label = { Text("Filename") },
                            singleLine = true,
                            enabled = !saving,
                            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                            modifier = Modifier.fillMaxWidth(),
                        )
                    } else {
                        Text(
                            text = "${savedPrefix}${pendingUris.size} shared items ready to save:",
                            style = MaterialTheme.typography.bodyMedium,
                        )
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant,
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Column(
                                verticalArrangement = Arrangement.spacedBy(4.dp),
                                modifier = Modifier.padding(10.dp),
                            ) {
                                pendingUris.take(6).forEach { uri ->
                                    val meta = uriMetadata[uri]
                                    val name = meta?.filename ?: "Item"
                                    val size = meta?.sizeBytes?.let { " (${FormatUtils.formatFileSize(it)})" }.orEmpty()
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        Icon(
                                            Icons.AutoMirrored.Outlined.InsertDriveFile,
                                            contentDescription = null,
                                            modifier = Modifier.size(14.dp),
                                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                        Text(
                                            text = "$name$size",
                                            style = MaterialTheme.typography.bodySmall,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                }
                                if (pendingUris.size > 6) {
                                    Text(
                                        text = "+${pendingUris.size - 6} more",
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }
                        }
                    }
                } else {
                    OutlinedTextField(
                        value = textDraft,
                        onValueChange = {
                            textDraft = it
                            saveError = null
                        },
                        label = { Text("Shared text") },
                        minLines = 3,
                        maxLines = 8,
                        enabled = !saving,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    OutlinedTextField(
                        value = filename,
                        onValueChange = { filename = it },
                        label = { Text("Filename (optional)") },
                        singleLine = true,
                        enabled = !saving,
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }

                if (statusLoadError != null) {
                    Text(
                        text = statusLoadError.orEmpty(),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        style = MaterialTheme.typography.bodySmall,
                    )
                }

                if (saveError != null) {
                    Text(
                        text = saveError.orEmpty(),
                        color = MaterialTheme.colorScheme.error,
                        style = MaterialTheme.typography.bodySmall,
                        modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                    )
                }

                if (tagsReady) {
                    TagSelectorSection(
                        tags = tags,
                        selectedTagIds = selectedTagIds,
                        syncedTagIds = syncedTagIds,
                        pausedSyncedTagIds = pausedSyncedTagIds,
                        publishedTagIds = publishedTagIds,
                        enabled = !saving,
                        destination = saveDestination,
                        onToggleTag = { tid ->
                            selectedTagIds = TagTreeHelper.toggleTagRespectingTree(selectedTagIds, tid, tags)
                        },
                        onCreateTag = { name ->
                            scope.launch {
                                val createdRes = runCatchingNonCancellation { engine.api.createTag(name) }
                                createdRes.onSuccess { created ->
                                    if (tags.none { it.id == created.id }) {
                                        tags = (tags + created).sortedBy { it.name.lowercase() }
                                    }
                                    selectedTagIds = TagTreeHelper.toggleTagRespectingTree(selectedTagIds, created.id, tags)
                                    runCatchingNonCancellation { engine.api.listTags() }
                                        .onSuccess { tags = it }
                                        .onFailure { err -> saveError = "Tag created, but refresh failed: ${err.message}" }
                                }.onFailure { err ->
                                    saveError = "Tag error: ${err.message}"
                                }
                            }
                        },
                    )
                } else if (statusLoadError == null) {
                    Text(
                        text = "Loading tags and sync status…",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        },
        confirmButton = {
            val hasWork = if (payload.uris.isNotEmpty()) pendingUris.isNotEmpty() else textDraft.isNotBlank()
            Button(
                enabled = !saving && hasWork,
                onClick = {
                    val chosenTagList = if (tagsReady) selectedTagIds.toList() else emptyList()
                    val knownTagsSnapshot = tags
                    val batchUris = pendingUris.toList()
                    val customSingleName = if (batchUris.size == 1) filename.trim() else ""
                    saving = true
                    saveError = null
                    scope.launch {
                        try {
                            if (payload.uris.isNotEmpty()) {
                                val remainingFailed = mutableListOf<Uri>()
                                val failureMessages = mutableListOf<String>()
                                var newlySaved = 0
                                for ((idx, uri) in batchUris.withIndex()) {
                                    try {
                                        val staged = withContext(Dispatchers.IO) {
                                            AndroidContentHelper.streamUriToTempFile(context, uri, payload.mimeType)
                                        }
                                        val uploadName = customSingleName.ifBlank { staged.filename }
                                        val res = try {
                                            engine.api.uploadClipFile(
                                                file = staged.file,
                                                filename = uploadName,
                                                contentType = staged.contentType,
                                                tagIds = chosenTagList,
                                                knownTags = knownTagsSnapshot,
                                            )
                                        } finally {
                                            runCatching { staged.file.delete() }
                                        }
                                        newlySaved++
                                        if (res.taggingErrors.isNotEmpty()) {
                                            failureMessages.add("$uploadName: ${res.taggingErrors.joinToString()}")
                                        }
                                    } catch (ce: CancellationException) {
                                        throw ce
                                    } catch (e: Throwable) {
                                        remainingFailed.add(uri)
                                        failureMessages.add("Item ${idx + 1}: ${e.message ?: "unreadable"}")
                                    }
                                }
                                savedCountTotal += newlySaved
                                pendingUris = remainingFailed
                                if (newlySaved > 0) {
                                    onPartialSaved()
                                }
                                if (remainingFailed.isEmpty()) {
                                    val summary = if (failureMessages.isNotEmpty()) {
                                        "Saved $savedCountTotal item(s) with warnings: ${failureMessages.first()}"
                                    } else {
                                        "Saved $savedCountTotal shared item${if (savedCountTotal == 1) "" else "s"}"
                                    }
                                    onSaved(summary)
                                } else {
                                    saveError = failureMessages.joinToString("\n")
                                }
                            } else {
                                val res = runCatchingNonCancellation {
                                    val fn = filename.trim().ifBlank { "shared_${System.currentTimeMillis() % 100000}.txt" }
                                    engine.api.uploadClip(
                                        bytes = textDraft.encodeToByteArray(),
                                        filename = fn,
                                        contentType = "text/plain",
                                        tagIds = chosenTagList,
                                        knownTags = knownTagsSnapshot,
                                    )
                                }
                                res.onSuccess { uploaded ->
                                    val msg = when {
                                        uploaded.taggingErrors.isNotEmpty() -> "Saved paste (${uploaded.taggingErrors.joinToString("; ")})"
                                        !uploaded.created -> "Already saved"
                                        else -> "Saved shared paste"
                                    }
                                    onSaved(msg)
                                }.onFailure { err ->
                                    saveError = err.message ?: "Failed to save shared content"
                                }
                            }
                        } finally {
                            saving = false
                        }
                    }
                },
            ) {
                Text(
                    when {
                        saving -> "Saving…"
                        saveError != null && payload.uris.isNotEmpty() -> "Retry Failed (${pendingUris.size})"
                        saveError != null -> "Retry"
                        else -> "Save"
                    }
                )
            }
        },
        dismissButton = {
            TextButton(enabled = !saving, onClick = onDismiss) {
                Text(if (savedCountTotal > 0) "Done" else "Cancel")
            }
        },
    )
}
