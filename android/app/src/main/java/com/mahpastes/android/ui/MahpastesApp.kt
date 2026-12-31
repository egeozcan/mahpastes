package com.mahpastes.android.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Label
import androidx.compose.material.icons.automirrored.outlined.Label
import androidx.compose.material.icons.filled.ContentPaste
import androidx.compose.material.icons.filled.Sync
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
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
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.viewmodel.compose.viewModel
import com.mahpastes.android.AppQuickAction
import com.mahpastes.android.core.EngineRepository
import com.mahpastes.android.core.EngineState
import com.mahpastes.android.core.RefreshScope
import com.mahpastes.android.core.RunningEngine
import com.mahpastes.android.core.runCatchingNonCancellation
import com.mahpastes.android.data.AggregateSyncKind
import com.mahpastes.android.data.ShareStatus
import com.mahpastes.android.data.SyncStatusHelper
import com.mahpastes.android.ui.components.SnackbarController
import com.mahpastes.android.ui.pastes.ClipDetailScreen
import com.mahpastes.android.ui.pastes.PastesScreen
import com.mahpastes.android.ui.scanner.QrScannerScreen
import com.mahpastes.android.ui.sync.SyncScreen
import com.mahpastes.android.ui.tags.TagsScreen
import com.mahpastes.android.ui.theme.Amber500
import com.mahpastes.android.ui.theme.Emerald500
import com.mahpastes.android.ui.theme.Sky500
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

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

@Composable
fun MahpastesApp(
    repository: EngineRepository,
    pendingQuickAction: AppQuickAction? = null,
    onClearQuickAction: () -> Unit = {},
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
                    pendingQuickAction = pendingQuickAction,
                    onClearQuickAction = onClearQuickAction,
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
    pendingQuickAction: AppQuickAction?,
    onClearQuickAction: () -> Unit,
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
    val draftViewModel: MahpastesDraftViewModel = viewModel()

    // Hoisted single source of truth for ShareStatus across all tabs & detail views.
    var shareStatus by remember { mutableStateOf(ShareStatus()) }
    var shareStatusLoaded by remember { mutableStateOf(false) }

    // Unsaved edit guard so incoming quick actions never silently discard an open clip edit,
    // new-note composer draft, or in-progress file import.
    var clipHasUnsavedEdits by remember { mutableStateOf(false) }
    var pastesHasUnsavedWork by remember { mutableStateOf(false) }
    var guardedQuickAction by remember { mutableStateOf<AppQuickAction?>(null) }
    var forwardedPastesAction by remember { mutableStateOf<AppQuickAction?>(null) }

    var clipsTick by remember { mutableIntStateOf(0) }
    var tagsTick by remember { mutableIntStateOf(0) }
    var syncTick by remember { mutableIntStateOf(0) }

    fun dispatchQuickAction(action: AppQuickAction) {
        when (action) {
            is AppQuickAction.ScanQr -> {
                openClipId = null
                draftViewModel.clearClipEdit()
                draftViewModel.clearComposeDraft()
                clipHasUnsavedEdits = false
                pastesHasUnsavedWork = false
                scannerOpen = true
            }
            is AppQuickAction.OpenClip -> {
                scannerOpen = false
                activeTabName = TopTab.PASTES.name
                if (openClipId != action.clipId) {
                    draftViewModel.clearClipEdit()
                    clipHasUnsavedEdits = false
                }
                draftViewModel.clearComposeDraft()
                pastesHasUnsavedWork = false
                openClipId = action.clipId
            }
            is AppQuickAction.PasteClipboard, is AppQuickAction.NewNote -> {
                scannerOpen = false
                openClipId = null
                draftViewModel.clearClipEdit()
                clipHasUnsavedEdits = false
                activeTabName = TopTab.PASTES.name
                forwardedPastesAction = action
            }
        }
    }

    LaunchedEffect(pendingQuickAction) {
        val action = pendingQuickAction ?: return@LaunchedEffect
        val opensSameClip = action is AppQuickAction.OpenClip && openClipId == action.clipId
        val activeClipUnsaved = openClipId != null && clipHasUnsavedEdits && !opensSameClip
        val activePastesUnsaved = !scannerOpen && openClipId == null && activeTab == TopTab.PASTES && pastesHasUnsavedWork
        if (activeClipUnsaved || activePastesUnsaved) {
            guardedQuickAction = action
            onClearQuickAction()
        } else {
            dispatchQuickAction(action)
            onClearQuickAction()
        }
    }

    LaunchedEffect(engine, syncTick) {
        if (!engine.p2pEnabled) {
            shareStatusLoaded = false
            return@LaunchedEffect
        }
        runCatchingNonCancellation { engine.api.getShareStatus() }
            .onSuccess {
                shareStatus = it
                shareStatusLoaded = true
            }
            .onFailure {
                // Invalidate readiness on refresh failure so stale sync status is never trusted.
                shareStatusLoaded = false
            }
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
                    draftViewModel = draftViewModel,
                    onBack = {
                        draftViewModel.clearClipEdit(openClipId)
                        clipHasUnsavedEdits = false
                        openClipId = null
                    },
                    onOpenSync = {
                        draftViewModel.clearClipEdit(openClipId)
                        clipHasUnsavedEdits = false
                        openClipId = null
                        activeTabName = TopTab.SYNC.name
                    },
                    onUnsavedEditsChanged = { clipHasUnsavedEdits = it },
                    snackbar = snackbar,
                    onDataChanged = { repository.emitLocalRefresh(it) },
                )
                else -> when (activeTab) {
                    TopTab.PASTES -> PastesScreen(
                        engine = engine,
                        shareStatus = shareStatus,
                        shareStatusLoaded = shareStatusLoaded && engine.p2pEnabled,
                        selectedTagId = selectedTagFilter,
                        onSelectTagId = { selectedTagFilter = it },
                        refreshTick = clipsTick,
                        draftViewModel = draftViewModel,
                        pendingQuickAction = forwardedPastesAction,
                        onClearQuickAction = { forwardedPastesAction = null },
                        onUnsavedWorkChanged = { pastesHasUnsavedWork = it },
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
                        onUpdateShareStatus = {
                            shareStatus = it
                            shareStatusLoaded = true
                        },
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

    guardedQuickAction?.let { pending ->
        AlertDialog(
            onDismissRequest = { guardedQuickAction = null },
            title = { Text("Discard unsaved changes?") },
            text = {
                Text("You have an open draft or in-progress upload. Continuing will discard it.")
            },
            confirmButton = {
                Button(
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error,
                        contentColor = MaterialTheme.colorScheme.onError,
                    ),
                    onClick = {
                        val action = pending
                        guardedQuickAction = null
                        dispatchQuickAction(action)
                    },
                ) {
                    Text("Discard & continue")
                }
            },
            dismissButton = {
                TextButton(onClick = { guardedQuickAction = null }) {
                    Text("Keep editing")
                }
            },
        )
    }
}
