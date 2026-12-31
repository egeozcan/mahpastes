package com.mahpastes.android.ui.sync

import androidx.compose.foundation.BorderStroke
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
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.DriveFileRenameOutline
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.Pause
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.QrCode2
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.mahpastes.android.core.AndroidContentHelper
import com.mahpastes.android.core.EngineRepository
import com.mahpastes.android.core.RefreshScope
import com.mahpastes.android.core.RunningEngine
import com.mahpastes.android.core.runCatchingNonCancellation
import com.mahpastes.android.data.FollowInfo
import com.mahpastes.android.data.FormatUtils
import com.mahpastes.android.data.InviteErrorKind
import com.mahpastes.android.data.InviteLinkParser
import com.mahpastes.android.data.InviteMode
import com.mahpastes.android.data.ShareInfo
import com.mahpastes.android.data.ShareLogEntry
import com.mahpastes.android.data.ShareStatus
import com.mahpastes.android.data.SyncInfo
import com.mahpastes.android.data.Tag
import com.mahpastes.android.data.TagTreeHelper
import com.mahpastes.android.ui.components.QrDisplayDialog
import com.mahpastes.android.ui.components.SnackbarController
import com.mahpastes.android.ui.components.StatusDot
import com.mahpastes.android.ui.components.SyncLogsDialog
import com.mahpastes.android.ui.theme.Amber500
import com.mahpastes.android.ui.theme.Emerald500
import com.mahpastes.android.ui.theme.MahpastesThemeTokens
import com.mahpastes.android.ui.theme.Sky500
import com.mahpastes.android.ui.theme.Stone400
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private data class QrModalRequest(
    val title: String,
    val subtitle: String,
    val value: String,
    val warning: String,
    val copyLabel: String,
)

private data class LogsModalState(
    val title: String,
    val syncId: Long = 0L,
    val followId: Long = 0L,
    val pubId: Long = 0L,
)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SyncScreen(
    engine: RunningEngine,
    repository: EngineRepository,
    shareStatus: ShareStatus,
    onUpdateShareStatus: (ShareStatus) -> Unit,
    refreshTick: Int,
    pendingScannedInvite: String?,
    onConsumedScannedInvite: () -> Unit,
    pendingOpenJoinManual: Boolean,
    onConsumedOpenJoinManual: () -> Unit,
    pendingSyncTagId: Long?,
    onConsumedSyncTagId: () -> Unit,
    onOpenQrScanner: () -> Unit,
    onOpenTagPastes: (Long?) -> Unit,
    onRequestNotificationPermission: () -> Unit,
    snackbar: SnackbarController,
    onDataChanged: (RefreshScope) -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val extColors = MahpastesThemeTokens.colors
    val scrollBehavior = TopAppBarDefaults.pinnedScrollBehavior()

    // Keep LAN mDNS & multicast lock active while the user is on the Sync tab
    // so initial pairing works on Wi-Fi even before any sync group exists.
    DisposableEffect(repository) {
        val release = repository.acquirePairingDiscovery()
        onDispose { release() }
    }

    var tags by remember { mutableStateOf<List<Tag>>(emptyList()) }
    var tagsLoaded by remember { mutableStateOf(false) }
    var loading by remember { mutableStateOf(true) }
    var isRefreshing by remember { mutableStateOf(false) }

    var showCreateDialog by remember { mutableStateOf(false) }
    var createPreselectTagId by remember { mutableStateOf<Long?>(null) }

    var showJoinDialog by remember { mutableStateOf(false) }
    var joinInitialInvite by remember { mutableStateOf("") }
    var joinOpenedFromScanner by remember { mutableStateOf(false) }

    var qrRequest by remember { mutableStateOf<QrModalRequest?>(null) }
    var logsModal by remember { mutableStateOf<LogsModalState?>(null) }
    var logEntries by remember { mutableStateOf<List<ShareLogEntry>>(emptyList()) }

    var renamingSync by remember { mutableStateOf<SyncInfo?>(null) }
    var confirmStopSync by remember { mutableStateOf<SyncInfo?>(null) }
    var confirmStopShare by remember { mutableStateOf<ShareInfo?>(null) }
    var confirmUnfollow by remember { mutableStateOf<FollowInfo?>(null) }

    suspend fun reload(userPull: Boolean = false) {
        if (userPull) isRefreshing = true
        runCatchingNonCancellation {
            val freshStatus = engine.api.getShareStatus()
            val freshTags = engine.api.listTags()
            onUpdateShareStatus(freshStatus)
            tags = freshTags
            tagsLoaded = true
        }.onFailure {
            snackbar.show("Failed to load sync status: ${it.message}")
        }
        loading = false
        isRefreshing = false
    }

    LaunchedEffect(refreshTick) {
        reload()
    }

    LaunchedEffect(pendingScannedInvite) {
        if (!pendingScannedInvite.isNullOrBlank()) {
            joinInitialInvite = pendingScannedInvite
            joinOpenedFromScanner = true
            showJoinDialog = true
            onConsumedScannedInvite()
        }
    }

    LaunchedEffect(pendingOpenJoinManual) {
        if (pendingOpenJoinManual) {
            joinInitialInvite = ""
            joinOpenedFromScanner = false
            showJoinDialog = true
            onConsumedOpenJoinManual()
        }
    }

    LaunchedEffect(pendingSyncTagId) {
        if (pendingSyncTagId != null && pendingSyncTagId > 0L) {
            createPreselectTagId = pendingSyncTagId
            showCreateDialog = true
            onConsumedSyncTagId()
        }
    }

    fun openLogs(modal: LogsModalState) {
        logsModal = modal
        logEntries = emptyList()
        scope.launch {
            runCatchingNonCancellation {
                if (modal.syncId > 0L) {
                    engine.api.getSyncLogs(modal.syncId)
                } else {
                    engine.api.getShareLogs(followId = modal.followId, publicationId = modal.pubId)
                }
            }.onSuccess {
                logEntries = it
            }.onFailure {
                snackbar.show("Failed to load logs: ${it.message}")
            }
        }
    }

    val hasAnyConnections = shareStatus.syncs.isNotEmpty() || shareStatus.shares.isNotEmpty() || shareStatus.follows.isNotEmpty()

    Scaffold(
        contentWindowInsets = WindowInsets.statusBars,
        modifier = Modifier.nestedScroll(scrollBehavior.nestedScrollConnection),
        topBar = {
            TopAppBar(
                scrollBehavior = scrollBehavior,
                colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.background),
                title = {
                    Column {
                        Text(
                            "Sync & Share",
                            style = MaterialTheme.typography.titleLarge,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            "Encrypted peer-to-peer tag sync",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                },
                actions = {
                    IconButton(onClick = { scope.launch { reload(userPull = true) } }) {
                        Icon(Icons.Outlined.Refresh, contentDescription = "Refresh sync status")
                    }
                },
            )
        }
    ) { padding ->
        PullToRefreshBox(
            isRefreshing = isRefreshing,
            onRefresh = { scope.launch { reload(userPull = true) } },
            modifier = Modifier
                .fillMaxSize()
                .padding(padding),
        ) {
            if (loading) {
                Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(
                        modifier = Modifier.semantics { contentDescription = "Loading sync status" }
                    )
                }
            } else {
                LazyColumn(
                    contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 36.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                    modifier = Modifier.fillMaxSize(),
                ) {
                    // Local-only warning banner if P2P failed to initialize
                    if (!engine.p2pEnabled) {
                        item {
                            Surface(
                                shape = RoundedCornerShape(10.dp),
                                color = extColors.warningContainer,
                                border = BorderStroke(1.dp, extColors.warningBorder),
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Text(
                                    text = "P2P networking is unavailable in this session (local-only mode). Restart the app or check network permissions to sync with peers.",
                                    color = extColors.onWarningContainer,
                                    style = MaterialTheme.typography.bodySmall,
                                    modifier = Modifier.padding(12.dp),
                                )
                            }
                        }
                    }

                    // Adaptive Connect header: full hero when empty, compact strip when syncs already exist
                    item {
                        if (!hasAnyConnections) {
                            Card(
                                shape = RoundedCornerShape(10.dp),
                                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Column(
                                    verticalArrangement = Arrangement.spacedBy(10.dp),
                                    modifier = Modifier.padding(14.dp),
                                ) {
                                    Text("Connect a Device", style = MaterialTheme.typography.titleMedium)
                                    Text(
                                        "Scan a QR code from Mahpastes desktop to join a synced tag, or start syncing a local tag to share its QR.",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                    Row(
                                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                                        modifier = Modifier.fillMaxWidth(),
                                    ) {
                                        Button(
                                            onClick = onOpenQrScanner,
                                            modifier = Modifier.weight(1f),
                                        ) {
                                            Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, modifier = Modifier.size(18.dp))
                                            Spacer(Modifier.width(6.dp))
                                            Text("Scan QR")
                                        }
                                        OutlinedButton(
                                            onClick = {
                                                joinInitialInvite = ""
                                                joinOpenedFromScanner = false
                                                showJoinDialog = true
                                            },
                                            modifier = Modifier.weight(1f),
                                        ) {
                                            Icon(Icons.Outlined.ContentPaste, contentDescription = null, modifier = Modifier.size(18.dp))
                                            Spacer(Modifier.width(6.dp))
                                            Text("Paste Link")
                                        }
                                    }
                                    OutlinedButton(
                                        onClick = {
                                            createPreselectTagId = null
                                            showCreateDialog = true
                                        },
                                        modifier = Modifier.fillMaxWidth(),
                                    ) {
                                        Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(18.dp))
                                        Spacer(Modifier.width(6.dp))
                                        Text("Sync or Share a Local Tag")
                                    }
                                }
                            }
                        } else {
                            Row(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Button(
                                    onClick = onOpenQrScanner,
                                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 10.dp),
                                    modifier = Modifier.weight(1f),
                                ) {
                                    Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, modifier = Modifier.size(18.dp))
                                    Spacer(Modifier.width(6.dp))
                                    Text("Scan QR", maxLines = 1, overflow = TextOverflow.Ellipsis)
                                }
                                OutlinedButton(
                                    onClick = {
                                        joinInitialInvite = ""
                                        joinOpenedFromScanner = false
                                        showJoinDialog = true
                                    },
                                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 10.dp),
                                    modifier = Modifier.weight(1f),
                                ) {
                                    Icon(Icons.Outlined.ContentPaste, contentDescription = null, modifier = Modifier.size(18.dp))
                                    Spacer(Modifier.width(6.dp))
                                    Text("Paste", maxLines = 1, overflow = TextOverflow.Ellipsis)
                                }
                                OutlinedButton(
                                    onClick = {
                                        createPreselectTagId = null
                                        showCreateDialog = true
                                    },
                                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 10.dp),
                                ) {
                                    Icon(Icons.Outlined.Add, contentDescription = "Sync or share a local tag", modifier = Modifier.size(18.dp))
                                }
                            }
                        }
                    }

                    // Section 1: Two-Way Sync
                    item { SectionHeader("TWO-WAY SYNC") }
                    if (shareStatus.syncs.isEmpty()) {
                        item {
                            EmptySectionCard("No two-way synced tags yet. Scan a QR from desktop or start syncing a tag above.")
                        }
                    } else {
                        items(shareStatus.syncs, key = { "sync-${it.id}" }) { sync ->
                            TwoWaySyncCard(
                                sync = sync,
                                onOpenPastes = { onOpenTagPastes(sync.localTagId.takeIf { it > 0L }) },
                                onShowQr = {
                                    qrRequest = QrModalRequest(
                                        title = "Sync invite QR · ${sync.localTagName}",
                                        subtitle = "Scan on another device or paste this invite link in Mahpastes desktop.",
                                        value = sync.inviteString,
                                        warning = "Treat this like a password. Anyone with this invite link can read, edit, and delete clips in this synced tag.",
                                        copyLabel = "Copy invite",
                                    )
                                },
                                onCopy = {
                                    AndroidContentHelper.copyTextToClipboard(context, "Sync invite", sync.inviteString, sensitive = true)
                                    snackbar.show("Invite link copied")
                                },
                                onReconnect = {
                                    scope.launch {
                                        runCatchingNonCancellation { engine.api.reconnectSync(sync.id) }
                                            .onSuccess { snackbar.show("Syncing now…") }
                                            .onFailure { snackbar.show("Sync failed: ${it.message}") }
                                    }
                                },
                                onTogglePause = {
                                    scope.launch {
                                        runCatchingNonCancellation { engine.api.setSyncPaused(sync.id, !sync.paused) }
                                            .onSuccess {
                                                snackbar.show(if (sync.paused) "Sync resumed" else "Sync paused")
                                                onDataChanged(RefreshScope.ALL)
                                                reload()
                                            }
                                            .onFailure { snackbar.show("Update failed: ${it.message}") }
                                    }
                                },
                                onRename = { renamingSync = sync },
                                onLogs = {
                                    openLogs(LogsModalState(title = "Sync logs · ${sync.localTagName}", syncId = sync.id))
                                },
                                onStop = { confirmStopSync = sync },
                            )
                        }
                    }

                    // Section 2: One-Way Sharing
                    if (shareStatus.shares.isNotEmpty()) {
                        item { SectionHeader("SHARING (ONE-WAY)") }
                        items(shareStatus.shares, key = { "pub-${it.id}" }) { pub ->
                            SharePubCard(
                                pub = pub,
                                onOpenPastes = { onOpenTagPastes(pub.tagId.takeIf { it > 0L }) },
                                onShowQr = {
                                    qrRequest = QrModalRequest(
                                        title = "Share link QR · ${pub.tagName}",
                                        subtitle = "Scan on another device to follow this one-way share.",
                                        value = pub.shareString,
                                        warning = "Treat this like a password. It contains the decryption key.",
                                        copyLabel = "Copy link",
                                    )
                                },
                                onCopy = {
                                    AndroidContentHelper.copyTextToClipboard(context, "Share link", pub.shareString, sensitive = true)
                                    snackbar.show("Share link copied")
                                },
                                onTogglePause = {
                                    val paused = pub.status == "paused"
                                    scope.launch {
                                        runCatchingNonCancellation { engine.api.setSharePaused(pub.tagId, !paused) }
                                            .onSuccess {
                                                snackbar.show(if (paused) "Share resumed" else "Share paused")
                                                onDataChanged(RefreshScope.ALL)
                                                reload()
                                            }
                                            .onFailure { snackbar.show("Action failed: ${it.message}") }
                                    }
                                },
                                onLogs = {
                                    openLogs(LogsModalState(title = "Share logs · ${pub.tagName}", pubId = pub.id))
                                },
                                onStop = { confirmStopShare = pub },
                            )
                        }
                    }

                    // Section 3: Following (One-Way)
                    if (shareStatus.follows.isNotEmpty()) {
                        item { SectionHeader("FOLLOWING (ONE-WAY)") }
                        items(shareStatus.follows, key = { "follow-${it.id}" }) { follow ->
                            FollowCard(
                                follow = follow,
                                onOpenPastes = { onOpenTagPastes(follow.localTagId.takeIf { it > 0L }) },
                                onReconnect = {
                                    scope.launch {
                                        runCatchingNonCancellation { engine.api.reconnectFollow(follow.id) }
                                            .onSuccess { snackbar.show("Reconnecting…") }
                                            .onFailure { snackbar.show("Reconnect failed: ${it.message}") }
                                    }
                                },
                                onTogglePause = {
                                    scope.launch {
                                        runCatchingNonCancellation { engine.api.setFollowPaused(follow.id, !follow.paused) }
                                            .onSuccess {
                                                snackbar.show(if (follow.paused) "Follow resumed" else "Follow paused")
                                                onDataChanged(RefreshScope.ALL)
                                                reload()
                                            }
                                            .onFailure { snackbar.show("Action failed: ${it.message}") }
                                    }
                                },
                                onLogs = {
                                    openLogs(LogsModalState(title = "Follow logs · ${follow.localTagName}", followId = follow.id))
                                },
                                onUnfollow = { confirmUnfollow = follow },
                            )
                        }
                    }

                    // Peer ID diagnostic footer with clear copy affordance
                    if (engine.peerId.isNotBlank()) {
                        item {
                            Surface(
                                shape = RoundedCornerShape(10.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant,
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable(onClickLabel = "Copy Device Peer ID") {
                                        AndroidContentHelper.copyTextToClipboard(context, "Peer ID", engine.peerId)
                                        snackbar.show("Device Peer ID copied")
                                    },
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                                    modifier = Modifier.padding(12.dp),
                                ) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            "THIS DEVICE PEER ID",
                                            style = MaterialTheme.typography.labelSmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                        Spacer(Modifier.height(2.dp))
                                        Text(
                                            engine.peerId,
                                            style = MaterialTheme.typography.bodySmall,
                                            fontFamily = FontFamily.Monospace,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                    Icon(
                                        Icons.Outlined.ContentCopy,
                                        contentDescription = null,
                                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.size(18.dp),
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (showCreateDialog) {
        val eligibleTags = remember(tags, shareStatus) {
            TagTreeHelper.filterEligibleSyncTags(tags, shareStatus)
        }
        CreateSyncOrShareDialog(
            tags = eligibleTags,
            hasIneligibleTags = tags.size > eligibleTags.size,
            preselectTagId = createPreselectTagId,
            onCreateTag = { name ->
                scope.launch {
                    val createdRes = runCatchingNonCancellation { engine.api.createTag(name) }
                    createdRes.onSuccess { created ->
                        if (tags.none { it.id == created.id }) {
                            tags = (tags + created).sortedBy { it.name.lowercase() }
                        }
                        runCatchingNonCancellation { engine.api.listTags() }
                            .onSuccess { tags = it }
                            .onFailure { snackbar.show("Tag created, but refresh failed: ${it.message}") }
                        onDataChanged(RefreshScope.TAGS)
                    }.onFailure { snackbar.show("Tag error: ${it.message}") }
                }
            },
            onCreateSync = { tagId ->
                onRequestNotificationPermission()
                scope.launch {
                    runCatchingNonCancellation { engine.api.startSync(tagId) }
                        .onSuccess { info ->
                            showCreateDialog = false
                            onDataChanged(RefreshScope.ALL)
                            reload()
                            qrRequest = QrModalRequest(
                                title = "Sync invite QR · ${info.localTagName}",
                                subtitle = "Scan on another device or paste this invite link in Mahpastes desktop.",
                                value = info.inviteString,
                                warning = "Treat this like a password. Anyone with this invite link can read, edit, and delete clips in this synced tag.",
                                copyLabel = "Copy invite",
                            )
                        }
                        .onFailure { snackbar.show("Start sync failed: ${it.message}") }
                }
            },
            onCreateShare = { tagId ->
                onRequestNotificationPermission()
                scope.launch {
                    runCatchingNonCancellation { engine.api.startShare(tagId) }
                        .onSuccess { info ->
                            showCreateDialog = false
                            onDataChanged(RefreshScope.ALL)
                            reload()
                            qrRequest = QrModalRequest(
                                title = "Share link QR · ${info.tagName}",
                                subtitle = "Scan on another device to follow this one-way share.",
                                value = info.shareString,
                                warning = "Treat this like a password. It contains the decryption key.",
                                copyLabel = "Copy link",
                            )
                        }
                        .onFailure { snackbar.show("Start share failed: ${it.message}") }
                }
            },
            onDismiss = { showCreateDialog = false },
        )
    }

    if (showJoinDialog) {
        JoinSyncOrFollowDialog(
            engine = engine,
            initialLink = joinInitialInvite,
            openedFromScanner = joinOpenedFromScanner,
            existingTags = tags,
            existingTagsLoaded = tagsLoaded,
            shareStatus = shareStatus,
            onOpenScanner = {
                showJoinDialog = false
                onOpenQrScanner()
            },
            onJoined = { msg, localTagName ->
                onRequestNotificationPermission()
                showJoinDialog = false
                onDataChanged(RefreshScope.ALL)
                scope.launch {
                    reload()
                    val matchedTagId = tags.firstOrNull { it.name.equals(localTagName, ignoreCase = true) }?.id
                    snackbar.show(
                        message = msg,
                        actionLabel = "View pastes",
                        onAction = { onOpenTagPastes(matchedTagId) },
                    )
                }
            },
            onDismiss = { showJoinDialog = false },
        )
    }

    renamingSync?.let { sync ->
        val existingTag = remember(tags, sync.localTagId) { tags.firstOrNull { it.id == sync.localTagId } }
        var newName by remember(sync.id) { mutableStateOf(sync.localTagName) }
        fun submitRename() {
            if (!InviteLinkParser.isValidTagName(newName) || newName.trim() == sync.localTagName) return
            scope.launch {
                runCatchingNonCancellation {
                    engine.api.updateTag(sync.localTagId, newName.trim(), existingTag?.color ?: "#78716C")
                }.onSuccess {
                    renamingSync = null
                    snackbar.show("Renamed synced tag to \"${newName.trim()}\"")
                    onDataChanged(RefreshScope.ALL)
                    reload()
                }.onFailure { snackbar.show("Rename failed: ${it.message}") }
            }
        }
        AlertDialog(
            onDismissRequest = { renamingSync = null },
            title = { Text("Rename Synced Tag") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        "Renames this local root tag and its subtags on this device without affecting remote peers' tag names.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    OutlinedTextField(
                        value = newName,
                        onValueChange = { newName = it },
                        label = { Text("Local root tag") },
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                        keyboardActions = KeyboardActions(onDone = { submitRename() }),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = {
                Button(
                    enabled = InviteLinkParser.isValidTagName(newName) && newName.trim() != sync.localTagName,
                    onClick = ::submitRename,
                ) { Text("Save") }
            },
            dismissButton = {
                TextButton(onClick = { renamingSync = null }) { Text("Cancel") }
            },
        )
    }

    qrRequest?.let { req ->
        QrDisplayDialog(
            title = req.title,
            subtitle = req.subtitle,
            value = req.value,
            warningText = req.warning,
            copyLabel = req.copyLabel,
            onDismiss = { qrRequest = null },
            onCopied = { /* Inline "Copied" feedback is shown inside QrDisplayDialog */ },
        )
    }

    logsModal?.let { modal ->
        SyncLogsDialog(
            title = modal.title,
            entries = logEntries,
            onRefresh = { openLogs(modal) },
            onDismiss = { logsModal = null },
        )
    }

    confirmStopSync?.let { sync ->
        AlertDialog(
            onDismissRequest = { confirmStopSync = null },
            title = { Text("Stop syncing \"${sync.localTagName}\"?") },
            text = { Text("Syncing will stop for this tag, but all your local pastes and tags will be kept untouched.") },
            confirmButton = {
                Button(
                    colors = ButtonDefaults.buttonColors(
                        containerColor = extColors.destructiveContainer,
                        contentColor = extColors.onDestructive,
                    ),
                    onClick = {
                        scope.launch {
                            runCatchingNonCancellation { engine.api.stopSync(sync.id) }
                                .onSuccess {
                                    confirmStopSync = null
                                    snackbar.show("Sync stopped. Local pastes kept.")
                                    onDataChanged(RefreshScope.ALL)
                                    reload()
                                }
                                .onFailure { snackbar.show("Stop failed: ${it.message}") }
                        }
                    },
                ) { Text("Stop Sync") }
            },
            dismissButton = {
                TextButton(onClick = { confirmStopSync = null }) { Text("Cancel") }
            },
        )
    }

    confirmStopShare?.let { pub ->
        AlertDialog(
            onDismissRequest = { confirmStopShare = null },
            title = { Text("Stop sharing \"${pub.tagName}\"?") },
            text = { Text("Followers will stop receiving new clips from this tag.") },
            confirmButton = {
                Button(
                    colors = ButtonDefaults.buttonColors(
                        containerColor = extColors.destructiveContainer,
                        contentColor = extColors.onDestructive,
                    ),
                    onClick = {
                        scope.launch {
                            runCatchingNonCancellation { engine.api.stopShare(pub.tagId) }
                                .onSuccess {
                                    confirmStopShare = null
                                    snackbar.show("Share stopped")
                                    onDataChanged(RefreshScope.ALL)
                                    reload()
                                }
                                .onFailure { snackbar.show("Stop failed: ${it.message}") }
                        }
                    },
                ) { Text("Stop") }
            },
            dismissButton = {
                TextButton(onClick = { confirmStopShare = null }) { Text("Cancel") }
            },
        )
    }

    confirmUnfollow?.let { follow ->
        AlertDialog(
            onDismissRequest = { confirmUnfollow = null },
            title = { Text("Unfollow \"${follow.localTagName}\"?") },
            text = { Text("You will stop receiving clips from this share. Already received pastes stay on this device.") },
            confirmButton = {
                Button(
                    colors = ButtonDefaults.buttonColors(
                        containerColor = extColors.destructiveContainer,
                        contentColor = extColors.onDestructive,
                    ),
                    onClick = {
                        scope.launch {
                            runCatchingNonCancellation { engine.api.unfollow(follow.id) }
                                .onSuccess {
                                    confirmUnfollow = null
                                    snackbar.show("Unfollowed")
                                    onDataChanged(RefreshScope.ALL)
                                    reload()
                                }
                                .onFailure { snackbar.show("Unfollow failed: ${it.message}") }
                        }
                    },
                ) { Text("Unfollow") }
            },
            dismissButton = {
                TextButton(onClick = { confirmUnfollow = null }) { Text("Cancel") }
            },
        )
    }
}

@Composable
private fun SectionHeader(title: String) {
    Text(
        text = title,
        style = MaterialTheme.typography.labelMedium,
        fontWeight = FontWeight.SemiBold,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier
            .padding(top = 6.dp)
            .semantics { heading() },
    )
}

@Composable
private fun EmptySectionCard(text: String) {
    Surface(
        shape = RoundedCornerShape(10.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(14.dp),
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TwoWaySyncCard(
    sync: SyncInfo,
    onOpenPastes: () -> Unit,
    onShowQr: () -> Unit,
    onCopy: () -> Unit,
    onReconnect: () -> Unit,
    onTogglePause: () -> Unit,
    onRename: () -> Unit,
    onLogs: () -> Unit,
    onStop: () -> Unit,
) {
    val isSyncing = !sync.paused && sync.status == "syncing"
    val (dotColor, statusText) = when {
        sync.paused || sync.status == "paused" -> Amber500 to "Paused"
        sync.status == "syncing" -> Sky500 to "Syncing…"
        sync.status == "synced" -> Emerald500 to "Synced · ${sync.onlinePeers} peer${if (sync.onlinePeers == 1) "" else "s"} online"
        sync.knownPeers > 0 -> Stone400 to "Waiting for peers · ${sync.knownPeers} known"
        else -> Stone400 to "Waiting for peers"
    }
    val timeLabel = sync.lastSyncedAt?.let { "last synced ${FormatUtils.formatRelativeUnixSeconds(it)}" }
        ?: "since ${FormatUtils.formatRelativeUnixSeconds(sync.createdAt)}"
    var menuOpen by remember { mutableStateOf(false) }

    Card(
        onClick = onOpenPastes,
        shape = RoundedCornerShape(10.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier.padding(start = 14.dp, end = 6.dp, top = 10.dp, bottom = 12.dp),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = sync.localTagName,
                        style = MaterialTheme.typography.titleMedium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(3.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        StatusDot(dotColor, pulsing = isSyncing)
                        Spacer(Modifier.width(6.dp))
                        Text(
                            text = "$statusText · ${sync.clipCount} clip${if (sync.clipCount == 1L) "" else "s"} · $timeLabel",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                Box {
                    IconButton(onClick = { menuOpen = true }) {
                        Icon(
                            Icons.Outlined.MoreVert,
                            contentDescription = "More actions for ${sync.localTagName}",
                        )
                    }
                    DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                        if (sync.inviteString.isNotBlank()) {
                            DropdownMenuItem(
                                text = { Text("Copy invite link") },
                                leadingIcon = { Icon(Icons.Outlined.ContentCopy, contentDescription = null) },
                                onClick = {
                                    menuOpen = false
                                    onCopy()
                                },
                            )
                        }
                        DropdownMenuItem(
                            text = { Text(if (sync.paused) "Resume sync" else "Pause sync") },
                            leadingIcon = {
                                Icon(
                                    if (sync.paused) Icons.Outlined.PlayArrow else Icons.Outlined.Pause,
                                    contentDescription = null,
                                )
                            },
                            onClick = {
                                menuOpen = false
                                onTogglePause()
                            },
                        )
                        if (sync.localTagId > 0L) {
                            DropdownMenuItem(
                                text = { Text("Rename local tag") },
                                leadingIcon = { Icon(Icons.Outlined.DriveFileRenameOutline, contentDescription = null) },
                                onClick = {
                                    menuOpen = false
                                    onRename()
                                },
                            )
                        }
                        DropdownMenuItem(
                            text = { Text("View logs") },
                            leadingIcon = { Icon(Icons.Outlined.Description, contentDescription = null) },
                            onClick = {
                                menuOpen = false
                                onLogs()
                            },
                        )
                        HorizontalDivider()
                        DropdownMenuItem(
                            text = { Text("Stop sync", color = MaterialTheme.colorScheme.error) },
                            leadingIcon = {
                                Icon(
                                    Icons.Outlined.DeleteOutline,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.error,
                                )
                            },
                            onClick = {
                                menuOpen = false
                                onStop()
                            },
                        )
                    }
                }
            }

            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.padding(end = 8.dp),
            ) {
                if (sync.inviteString.isNotBlank()) {
                    FilledTonalButton(onClick = onShowQr) {
                        Icon(Icons.Outlined.QrCode2, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("Show QR")
                    }
                }
                if (sync.paused) {
                    OutlinedButton(onClick = onTogglePause) {
                        Icon(Icons.Outlined.PlayArrow, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("Resume")
                    }
                } else {
                    OutlinedButton(onClick = onReconnect) {
                        Icon(Icons.Outlined.Refresh, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("Sync now")
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SharePubCard(
    pub: ShareInfo,
    onOpenPastes: () -> Unit,
    onShowQr: () -> Unit,
    onCopy: () -> Unit,
    onTogglePause: () -> Unit,
    onLogs: () -> Unit,
    onStop: () -> Unit,
) {
    val paused = pub.status == "paused"
    var menuOpen by remember { mutableStateOf(false) }

    Card(
        onClick = onOpenPastes,
        shape = RoundedCornerShape(10.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier.padding(start = 14.dp, end = 6.dp, top = 10.dp, bottom = 12.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        pub.tagName,
                        style = MaterialTheme.typography.titleMedium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(3.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        StatusDot(if (paused) Amber500 else Emerald500)
                        Spacer(Modifier.width(6.dp))
                        Text(
                            "${if (paused) "Paused" else "Active"} · ${pub.followers} followers · ${pub.clipsPushed} pushed",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                Box {
                    IconButton(onClick = { menuOpen = true }) {
                        Icon(
                            Icons.Outlined.MoreVert,
                            contentDescription = "More actions for ${pub.tagName}",
                        )
                    }
                    DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                        if (pub.shareString.isNotBlank()) {
                            DropdownMenuItem(
                                text = { Text("Copy share link") },
                                leadingIcon = { Icon(Icons.Outlined.ContentCopy, contentDescription = null) },
                                onClick = {
                                    menuOpen = false
                                    onCopy()
                                },
                            )
                        }
                        DropdownMenuItem(
                            text = { Text(if (paused) "Resume share" else "Pause share") },
                            leadingIcon = {
                                Icon(
                                    if (paused) Icons.Outlined.PlayArrow else Icons.Outlined.Pause,
                                    contentDescription = null,
                                )
                            },
                            onClick = {
                                menuOpen = false
                                onTogglePause()
                            },
                        )
                        DropdownMenuItem(
                            text = { Text("View logs") },
                            leadingIcon = { Icon(Icons.Outlined.Description, contentDescription = null) },
                            onClick = {
                                menuOpen = false
                                onLogs()
                            },
                        )
                        HorizontalDivider()
                        DropdownMenuItem(
                            text = { Text("Stop sharing", color = MaterialTheme.colorScheme.error) },
                            leadingIcon = {
                                Icon(
                                    Icons.Outlined.DeleteOutline,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.error,
                                )
                            },
                            onClick = {
                                menuOpen = false
                                onStop()
                            },
                        )
                    }
                }
            }

            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.padding(end = 8.dp),
            ) {
                if (pub.shareString.isNotBlank()) {
                    FilledTonalButton(onClick = onShowQr) {
                        Icon(Icons.Outlined.QrCode2, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("Show QR")
                    }
                }
                OutlinedButton(onClick = onTogglePause) {
                    Icon(
                        if (paused) Icons.Outlined.PlayArrow else Icons.Outlined.Pause,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(Modifier.width(6.dp))
                    Text(if (paused) "Resume" else "Pause")
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun FollowCard(
    follow: FollowInfo,
    onOpenPastes: () -> Unit,
    onReconnect: () -> Unit,
    onTogglePause: () -> Unit,
    onLogs: () -> Unit,
    onUnfollow: () -> Unit,
) {
    val isConnecting = !follow.paused && follow.status == "connecting"
    val (dotColor, statusText) = when {
        follow.paused -> Amber500 to "Paused"
        follow.status == "connected" || follow.status == "connected_relayed" -> Emerald500 to "Connected"
        follow.status == "connecting" -> Sky500 to "Connecting…"
        else -> Stone400 to "Offline · will resume"
    }
    var menuOpen by remember { mutableStateOf(false) }

    Card(
        onClick = onOpenPastes,
        shape = RoundedCornerShape(10.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier.padding(start = 14.dp, end = 6.dp, top = 10.dp, bottom = 12.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        follow.localTagName,
                        style = MaterialTheme.typography.titleMedium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(3.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        StatusDot(dotColor, pulsing = isConnecting)
                        Spacer(Modifier.width(6.dp))
                        Text(
                            "$statusText · ${follow.clipsReceived} received",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                Box {
                    IconButton(onClick = { menuOpen = true }) {
                        Icon(
                            Icons.Outlined.MoreVert,
                            contentDescription = "More actions for ${follow.localTagName}",
                        )
                    }
                    DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                        DropdownMenuItem(
                            text = { Text(if (follow.paused) "Resume follow" else "Pause follow") },
                            leadingIcon = {
                                Icon(
                                    if (follow.paused) Icons.Outlined.PlayArrow else Icons.Outlined.Pause,
                                    contentDescription = null,
                                )
                            },
                            onClick = {
                                menuOpen = false
                                onTogglePause()
                            },
                        )
                        DropdownMenuItem(
                            text = { Text("View logs") },
                            leadingIcon = { Icon(Icons.Outlined.Description, contentDescription = null) },
                            onClick = {
                                menuOpen = false
                                onLogs()
                            },
                        )
                        HorizontalDivider()
                        DropdownMenuItem(
                            text = { Text("Unfollow", color = MaterialTheme.colorScheme.error) },
                            leadingIcon = {
                                Icon(
                                    Icons.Outlined.DeleteOutline,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.error,
                                )
                            },
                            onClick = {
                                menuOpen = false
                                onUnfollow()
                            },
                        )
                    }
                }
            }

            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.padding(end = 8.dp),
            ) {
                if (follow.paused) {
                    OutlinedButton(onClick = onTogglePause) {
                        Icon(Icons.Outlined.PlayArrow, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("Resume")
                    }
                } else {
                    OutlinedButton(onClick = onReconnect) {
                        Icon(Icons.Outlined.Refresh, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("Reconnect")
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun CreateSyncOrShareDialog(
    tags: List<Tag>,
    hasIneligibleTags: Boolean,
    preselectTagId: Long?,
    onCreateTag: (String) -> Unit,
    onCreateSync: (Long) -> Unit,
    onCreateShare: (Long) -> Unit,
    onDismiss: () -> Unit,
) {
    var selectedTagId by remember(preselectTagId) {
        mutableStateOf(preselectTagId?.takeIf { id -> tags.any { it.id == id } } ?: tags.firstOrNull()?.id)
    }
    LaunchedEffect(tags) {
        if (selectedTagId != null && tags.none { it.id == selectedTagId }) {
            selectedTagId = tags.firstOrNull()?.id
        } else if (selectedTagId == null && tags.isNotEmpty()) {
            selectedTagId = preselectTagId?.takeIf { id -> tags.any { it.id == id } } ?: tags.first().id
        }
    }
    var isTwoWay by remember { mutableStateOf(true) }
    var newTagName by remember { mutableStateOf("") }

    fun submitNewTag() {
        if (InviteLinkParser.isValidTagName(newTagName)) {
            onCreateTag(newTagName.trim())
            newTagName = ""
        }
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(if (isTwoWay) "Sync a Tag" else "Share a Tag") },
        text = {
            Column(
                verticalArrangement = Arrangement.spacedBy(12.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
            ) {
                Text("MODE", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Column(
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                    modifier = Modifier.selectableGroup(),
                ) {
                    ModeOptionRow(
                        selected = isTwoWay,
                        title = "Two-way sync",
                        subtitle = "Keep tag, subtags, edits, and deletes synced both ways.",
                        onClick = { isTwoWay = true },
                    )
                    ModeOptionRow(
                        selected = !isTwoWay,
                        title = "One-way broadcast",
                        subtitle = "Read-only stream of new clips to followers.",
                        onClick = { isTwoWay = false },
                    )
                }

                Text("CHOOSE TAG", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                if (tags.isEmpty()) {
                    Text(
                        if (hasIneligibleTags) {
                            "All existing tags are already syncing or shared. Create a new tag below:"
                        } else {
                            "No tags yet. Create one below first:"
                        },
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        OutlinedTextField(
                            value = newTagName,
                            onValueChange = { newTagName = it },
                            placeholder = { Text("e.g. work") },
                            singleLine = true,
                            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                            keyboardActions = KeyboardActions(onDone = { submitNewTag() }),
                            modifier = Modifier.weight(1f),
                        )
                        Button(
                            enabled = InviteLinkParser.isValidTagName(newTagName),
                            onClick = ::submitNewTag,
                        ) { Text("Add") }
                    }
                } else {
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        tags.forEach { tag ->
                            FilterChip(
                                selected = selectedTagId == tag.id,
                                onClick = { selectedTagId = tag.id },
                                label = { Text(tag.name, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                            )
                        }
                    }
                }
            }
        },
        confirmButton = {
            Button(
                enabled = selectedTagId != null,
                onClick = {
                    val tid = selectedTagId ?: return@Button
                    if (isTwoWay) onCreateSync(tid) else onCreateShare(tid)
                },
            ) {
                Text(if (isTwoWay) "Start Sync" else "Start Share")
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("Cancel") }
        },
    )
}

@Composable
private fun ModeOptionRow(
    selected: Boolean,
    title: String,
    subtitle: String,
    onClick: () -> Unit,
) {
    Surface(
        shape = RoundedCornerShape(8.dp),
        color = if (selected) MaterialTheme.colorScheme.surfaceVariant else MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline),
        modifier = Modifier
            .fillMaxWidth()
            .selectable(
                selected = selected,
                role = Role.RadioButton,
                onClick = onClick,
            ),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier.padding(10.dp),
        ) {
            RadioButton(selected = selected, onClick = null)
            Spacer(Modifier.width(8.dp))
            Column {
                Text(title, style = MaterialTheme.typography.titleSmall)
                Text(subtitle, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}

private enum class ProbeState {
    IDLE,
    INVALID,
    PROBING,
    CONNECTED,
    UNREACHABLE,
    ERROR,
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun JoinSyncOrFollowDialog(
    engine: RunningEngine,
    initialLink: String,
    openedFromScanner: Boolean,
    existingTags: List<Tag>,
    existingTagsLoaded: Boolean,
    shareStatus: ShareStatus,
    onOpenScanner: () -> Unit,
    onJoined: (message: String, localTagName: String) -> Unit,
    onDismiss: () -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val extColors = MahpastesThemeTokens.colors

    var knownTags by remember { mutableStateOf(existingTags) }
    var tagsReady by remember { mutableStateOf(existingTagsLoaded) }
    var linkText by remember { mutableStateOf(initialLink) }
    var expandScannedLink by remember(initialLink, openedFromScanner) {
        mutableStateOf(!openedFromScanner || initialLink.isBlank())
    }

    val detectedMode = remember(linkText) { InviteLinkParser.detectMode(linkText) }
    val senderTagHint = remember(linkText) { InviteLinkParser.extractTagHint(linkText) }

    // Never silently pre-fill "synced": use the sender's TagHint if present, otherwise stay empty
    // so the user consciously chooses their local root tag name (matching Desktop).
    var localTagName by remember(initialLink) { mutableStateOf(InviteLinkParser.extractTagHint(initialLink).orEmpty()) }
    var userEditedTag by remember(initialLink) { mutableStateOf(false) }

    var probeState by remember { mutableStateOf(ProbeState.IDLE) }
    var probeMessage by remember { mutableStateOf<String?>(null) }
    var submitError by remember { mutableStateOf<String?>(null) }
    var joinAnywayArmed by remember { mutableStateOf(false) }
    var submitting by remember { mutableStateOf(false) }
    var probeAttempt by remember { mutableIntStateOf(0) }

    val tagFocusRequester = remember { FocusRequester() }

    // Sync tag hint when user pastes a link manually
    LaunchedEffect(senderTagHint) {
        if (!userEditedTag && !senderTagHint.isNullOrBlank()) {
            localTagName = senderTagHint
        }
    }

    // Load existing tags so collision detection & eligible quick-pick chips are accurate
    LaunchedEffect(existingTags, existingTagsLoaded) {
        if (existingTagsLoaded) {
            knownTags = existingTags
            tagsReady = true
        } else {
            runCatchingNonCancellation { engine.api.listTags() }
                .onSuccess { fetched ->
                    knownTags = fetched
                    tagsReady = true
                }
                .onFailure {
                    tagsReady = true
                }
        }
    }

    val eligibleQuickPickTags = remember(knownTags, shareStatus) {
        TagTreeHelper.filterEligibleSyncTags(knownTags, shareStatus)
    }

    val collidingTag = remember(localTagName, knownTags) {
        val trimmed = localTagName.trim().lowercase()
        if (trimmed.isEmpty()) null
        else knownTags.firstOrNull {
            val existing = it.name.lowercase()
            existing == trimmed || existing.startsWith("$trimmed/") || trimmed.startsWith("$existing/")
        }
    }

    LaunchedEffect(linkText, probeAttempt) {
        val trimmed = linkText.trim()
        joinAnywayArmed = false
        probeMessage = null
        submitError = null
        if (trimmed.isEmpty()) {
            probeState = ProbeState.IDLE
            return@LaunchedEffect
        }
        val mode = InviteLinkParser.detectMode(trimmed)
        if (mode == null) {
            probeState = ProbeState.INVALID
            probeMessage = "Not a valid mp-sync:v1: or mp-share:v1: link."
            return@LaunchedEffect
        }
        delay(300)
        probeState = ProbeState.PROBING
        val result = runCatchingNonCancellation {
            if (mode == InviteMode.SYNC) {
                engine.api.testSyncConnection(trimmed)
            } else {
                engine.api.testFollowConnection(trimmed)
            }
        }
        result.onSuccess {
            probeState = ProbeState.CONNECTED
        }.onFailure { err ->
            when (val kind = InviteLinkParser.classifyError(err.message)) {
                is InviteErrorKind.Unreachable -> {
                    probeState = ProbeState.UNREACHABLE
                    probeMessage = kind.message
                }
                is InviteErrorKind.Self -> {
                    probeState = ProbeState.ERROR
                    probeMessage = kind.message
                }
                is InviteErrorKind.Invalid -> {
                    probeState = ProbeState.INVALID
                    probeMessage = kind.message
                }
                is InviteErrorKind.Generic -> {
                    probeState = ProbeState.ERROR
                    probeMessage = kind.message
                }
            }
        }
    }

    val canShowTagPicker = probeState == ProbeState.CONNECTED || (probeState == ProbeState.UNREACHABLE && joinAnywayArmed)
    val canSubmit = canShowTagPicker && tagsReady && !submitting && InviteLinkParser.isValidTagName(localTagName)

    // Auto-focus tag name field when peer becomes reachable and tag name is empty
    LaunchedEffect(canShowTagPicker) {
        if (canShowTagPicker && localTagName.isBlank()) {
            delay(80)
            runCatching { tagFocusRequester.requestFocus() }
        }
    }

    fun submitJoin() {
        if (!canSubmit) return
        val mode = detectedMode ?: return
        val direct = probeState == ProbeState.UNREACHABLE && joinAnywayArmed
        val chosenTag = localTagName.trim()
        submitting = true
        submitError = null
        scope.launch {
            runCatchingNonCancellation {
                if (mode == InviteMode.SYNC) {
                    engine.api.joinSync(linkText.trim(), chosenTag, withoutDial = direct)
                    "Joined two-way sync under \"$chosenTag\""
                } else {
                    engine.api.follow(linkText.trim(), chosenTag, withoutDial = direct)
                    "Following share under \"$chosenTag\""
                }
            }.onSuccess { msg ->
                submitting = false
                onJoined(msg, chosenTag)
            }.onFailure { err ->
                submitting = false
                submitError = err.message ?: "Failed to connect"
            }
        }
    }

    AlertDialog(
        onDismissRequest = { if (!submitting) onDismiss() },
        title = {
            Text(
                when (detectedMode) {
                    InviteMode.SYNC -> "Join Two-Way Sync"
                    InviteMode.SHARE -> "Follow One-Way Share"
                    null -> "Join Sync or Follow"
                }
            )
        },
        text = {
            Column(
                verticalArrangement = Arrangement.spacedBy(10.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
            ) {
                if (!expandScannedLink && detectedMode != null) {
                    // Compact 1-line badge when coming from QR scanner so tag naming stays above the fold!
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = extColors.successContainer,
                        border = BorderStroke(1.dp, extColors.successBorder),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                        ) {
                            Icon(
                                Icons.Outlined.CheckCircle,
                                contentDescription = null,
                                tint = extColors.successText,
                                modifier = Modifier.size(16.dp),
                            )
                            Text(
                                text = if (detectedMode == InviteMode.SYNC) "Two-way sync QR scanned" else "One-way share QR scanned",
                                style = MaterialTheme.typography.bodySmall,
                                color = extColors.successText,
                                modifier = Modifier.weight(1f),
                            )
                            TextButton(onClick = { expandScannedLink = true }) {
                                Text("Change")
                            }
                        }
                    }
                } else {
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        OutlinedButton(onClick = onOpenScanner) {
                            Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("Scan QR")
                        }
                        OutlinedButton(
                            onClick = {
                                val pasted = AndroidContentHelper.readClipboardDirectText(context)
                                if (!pasted.isNullOrBlank()) {
                                    linkText = pasted.trim()
                                }
                            },
                        ) {
                            Icon(Icons.Outlined.ContentPaste, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("Paste")
                        }
                    }

                    OutlinedTextField(
                        value = linkText,
                        onValueChange = { linkText = it },
                        label = { Text("Sync or Share link") },
                        placeholder = { Text("mp-sync:v1:... or mp-share:v1:...") },
                        minLines = 2,
                        maxLines = 4,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }

                when (probeState) {
                    ProbeState.PROBING -> {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                            modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                        ) {
                            CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp)
                            Text("Connecting to peer…", style = MaterialTheme.typography.bodySmall)
                        }
                    }
                    ProbeState.CONNECTED -> {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                        ) {
                            StatusDot(Emerald500)
                            Spacer(Modifier.width(6.dp))
                            Text("Peer reachable!", style = MaterialTheme.typography.bodySmall, color = extColors.successText)
                        }
                    }
                    ProbeState.UNREACHABLE -> {
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = extColors.warningContainer,
                            border = BorderStroke(1.dp, extColors.warningBorder),
                            modifier = Modifier
                                .fillMaxWidth()
                                .semantics { liveRegion = LiveRegionMode.Polite },
                        ) {
                            Column(
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                                modifier = Modifier.padding(10.dp),
                            ) {
                                Text(
                                    probeMessage ?: "Can't reach peer right now.",
                                    color = extColors.onWarningContainer,
                                    style = MaterialTheme.typography.bodySmall,
                                )
                                FlowRow(
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    verticalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    OutlinedButton(
                                        onClick = { probeAttempt++ },
                                        colors = ButtonDefaults.outlinedButtonColors(contentColor = extColors.onWarningContainer),
                                        border = BorderStroke(1.dp, extColors.warningBorder),
                                    ) {
                                        Text("Retry")
                                    }
                                    OutlinedButton(
                                        onClick = { joinAnywayArmed = true },
                                        colors = ButtonDefaults.outlinedButtonColors(contentColor = extColors.onWarningContainer),
                                        border = BorderStroke(1.dp, extColors.warningBorder),
                                    ) {
                                        Text(if (detectedMode == InviteMode.SYNC) "Join anyway" else "Follow anyway")
                                    }
                                }
                            }
                        }
                    }
                    ProbeState.INVALID, ProbeState.ERROR -> {
                        Text(
                            probeMessage ?: "Invalid link",
                            color = MaterialTheme.colorScheme.error,
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                        )
                    }
                    ProbeState.IDLE -> Unit
                }

                if (canShowTagPicker) {
                    if (!senderTagHint.isNullOrBlank()) {
                        Text(
                            text = "Sender's tag is \"$senderTagHint\" — keep it or rename locally below.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    OutlinedTextField(
                        value = localTagName,
                        onValueChange = {
                            localTagName = it
                            userEditedTag = true
                            submitError = null
                        },
                        label = { Text("Local root tag") },
                        placeholder = { Text(if (tagsReady) "e.g. work or shared/desktop" else "Loading tags…") },
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                        keyboardActions = KeyboardActions(onDone = { submitJoin() }),
                        modifier = Modifier
                            .fillMaxWidth()
                            .focusRequester(tagFocusRequester),
                    )

                    val trimmedTag = localTagName.trim()
                    if (trimmedTag.isNotEmpty() && InviteLinkParser.isValidTagName(trimmedTag)) {
                        Text(
                            text = if (detectedMode == InviteMode.SYNC) {
                                "Incoming clips appear under \"$trimmedTag\", and subtags under \"$trimmedTag/subtag\"."
                            } else {
                                "Incoming clips will be tagged \"$trimmedTag\"."
                            },
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }

                    if (collidingTag != null && detectedMode == InviteMode.SYNC) {
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = extColors.warningContainer,
                            border = BorderStroke(1.dp, extColors.warningBorder),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                "Note: existing tag \"${collidingTag.name}\" (and its clips) will merge into this two-way sync group.",
                                color = extColors.onWarningContainer,
                                style = MaterialTheme.typography.bodySmall,
                                modifier = Modifier.padding(10.dp),
                            )
                        }
                    }

                    if (submitError != null) {
                        Text(
                            submitError.orEmpty(),
                            color = MaterialTheme.colorScheme.error,
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                        )
                    }

                    if (eligibleQuickPickTags.isNotEmpty()) {
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            verticalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            eligibleQuickPickTags.take(8).forEach { tag ->
                                FilterChip(
                                    selected = localTagName.trim() == tag.name,
                                    onClick = {
                                        localTagName = tag.name
                                        userEditedTag = true
                                        submitError = null
                                    },
                                    label = { Text(tag.name, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                                )
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            Button(
                enabled = canSubmit,
                onClick = ::submitJoin,
            ) {
                Text(
                    when {
                        submitting -> "Connecting…"
                        detectedMode == InviteMode.SYNC -> "Join Sync"
                        else -> "Follow"
                    }
                )
            }
        },
        dismissButton = {
            TextButton(enabled = !submitting, onClick = onDismiss) { Text("Cancel") }
        },
    )
}
