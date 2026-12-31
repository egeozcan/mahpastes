package com.mahpastes.android.ui.tags

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.Label
import androidx.compose.material.icons.outlined.SubdirectoryArrowRight
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.CreateNewFolder
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.mahpastes.android.core.RefreshScope
import com.mahpastes.android.core.RunningEngine
import com.mahpastes.android.core.runCatchingNonCancellation
import com.mahpastes.android.data.InviteLinkParser
import com.mahpastes.android.data.ShareStatus
import com.mahpastes.android.data.Tag
import com.mahpastes.android.data.TagTreeHelper
import com.mahpastes.android.ui.components.SnackbarController
import com.mahpastes.android.ui.theme.MahpastesThemeTokens
import com.mahpastes.android.ui.theme.TagColorOptions
import com.mahpastes.android.ui.theme.TagColorPalette
import com.mahpastes.android.ui.theme.parseHexColor
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TagsScreen(
    engine: RunningEngine,
    shareStatus: ShareStatus,
    refreshTick: Int,
    onOpenTagPastes: (Long) -> Unit,
    onSyncTag: (Tag) -> Unit,
    onManageSync: () -> Unit,
    snackbar: SnackbarController,
    onDataChanged: (RefreshScope) -> Unit,
) {
    val scope = rememberCoroutineScope()
    val extColors = MahpastesThemeTokens.colors
    val scrollBehavior = TopAppBarDefaults.pinnedScrollBehavior()

    var tags by remember { mutableStateOf<List<Tag>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var isRefreshing by remember { mutableStateOf(false) }

    var createPrefix by remember { mutableStateOf<String?>(null) }
    var editingTag by remember { mutableStateOf<Tag?>(null) }
    var deletingTag by remember { mutableStateOf<Tag?>(null) }

    suspend fun reload(userPull: Boolean = false) {
        if (userPull) isRefreshing = true
        runCatchingNonCancellation {
            tags = engine.api.listTags()
        }.onFailure {
            snackbar.show("Failed to load tags: ${it.message}")
        }
        loading = false
        isRefreshing = false
    }

    LaunchedEffect(refreshTick) {
        reload()
    }

    val treeNodes = remember(tags) { TagTreeHelper.buildTreeNodes(tags) }
    val syncRootByName = remember(shareStatus) {
        shareStatus.syncs.associateBy { it.localTagName }
    }
    val pubByTagId = remember(shareStatus) {
        shareStatus.shares.associateBy { it.tagId }
    }
    val followByTagId = remember(shareStatus) {
        shareStatus.follows.associateBy { it.localTagId }
    }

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
                            "Tags",
                            style = MaterialTheme.typography.titleLarge,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            "Organize pastes & subtags for P2P sync",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            )
        },
        floatingActionButton = {
            FloatingActionButton(
                onClick = { createPrefix = "" },
                containerColor = MaterialTheme.colorScheme.primary,
                contentColor = MaterialTheme.colorScheme.onPrimary,
            ) {
                Icon(Icons.Outlined.Add, contentDescription = "Create tag")
            }
        },
    ) { padding ->
        PullToRefreshBox(
            isRefreshing = isRefreshing,
            onRefresh = {
                scope.launch {
                    onDataChanged(RefreshScope.SYNC)
                    reload(userPull = true)
                }
            },
            modifier = Modifier
                .fillMaxSize()
                .padding(padding),
        ) {
            if (loading) {
                Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(
                        modifier = Modifier.semantics { contentDescription = "Loading tags" }
                    )
                }
            } else if (treeNodes.isEmpty()) {
                Column(
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.CenterHorizontally,
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(32.dp),
                ) {
                    Icon(
                        Icons.AutoMirrored.Outlined.Label,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.size(40.dp),
                    )
                    Spacer(Modifier.height(12.dp))
                    Text("No tags yet", style = MaterialTheme.typography.titleMedium, textAlign = TextAlign.Center)
                    Spacer(Modifier.height(6.dp))
                    Text(
                        "Tags control what gets synced with your desktop or other devices. Create a tag to get started.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                    )
                    Spacer(Modifier.height(16.dp))
                    Button(onClick = { createPrefix = "" }) {
                        Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("Create Tag")
                    }
                }
            } else {
                LazyColumn(
                    contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 92.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                    modifier = Modifier.fillMaxSize(),
                ) {
                    items(treeNodes, key = { it.tag.id }) { node ->
                        val tag = node.tag
                        val syncExact = syncRootByName[tag.name]
                        val parentSync = syncRootByName.entries.firstOrNull { (root, _) ->
                            tag.name.startsWith("$root/")
                        }?.value
                        val pub = pubByTagId[tag.id]
                        val follow = followByTagId[tag.id]
                        val canStartSync = syncExact == null && parentSync == null && pub == null && follow == null &&
                            syncRootByName.keys.none { root -> root.startsWith("${tag.name}/") }
                        val indentDp = (minOf(node.depth, 3) * 16).dp
                        var menuOpen by remember(tag.id) { mutableStateOf(false) }

                        Card(
                            onClick = { onOpenTagPastes(tag.id) },
                            shape = RoundedCornerShape(10.dp),
                            colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(start = indentDp),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(start = 12.dp, end = 4.dp, top = 10.dp, bottom = 10.dp),
                            ) {
                                if (node.depth > 0) {
                                    Icon(
                                        Icons.Outlined.SubdirectoryArrowRight,
                                        contentDescription = null,
                                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.size(16.dp),
                                    )
                                    Spacer(Modifier.width(6.dp))
                                }
                                Box(
                                    modifier = Modifier
                                        .size(11.dp)
                                        .clip(CircleShape)
                                        .background(parseHexColor(tag.color))
                                )
                                Spacer(Modifier.width(10.dp))
                                Column(
                                    verticalArrangement = Arrangement.spacedBy(3.dp),
                                    modifier = Modifier.weight(1f),
                                ) {
                                    Text(
                                        text = if (node.depth > 0) node.leafName else tag.name,
                                        style = MaterialTheme.typography.titleSmall,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    val countText = buildString {
                                        append("${tag.count} clip${if (tag.count == 1) "" else "s"}")
                                        if (node.descendantCount > 0) {
                                            append(" · ${node.descendantCount} subtag${if (node.descendantCount == 1) "" else "s"}")
                                        }
                                    }
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        Text(
                                            text = countText,
                                            style = MaterialTheme.typography.labelSmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f, fill = false),
                                        )
                                        when {
                                            syncExact != null && (syncExact.paused || syncExact.status == "paused") ->
                                                StatusBadge("Sync paused", extColors.warningContainer, extColors.onWarningContainer)
                                            syncExact != null ->
                                                StatusBadge("Two-way", extColors.successContainer, extColors.successText)
                                            parentSync != null && (parentSync.paused || parentSync.status == "paused") ->
                                                StatusBadge("Paused subtag", extColors.warningContainer, extColors.onWarningContainer)
                                            parentSync != null ->
                                                StatusBadge("Synced subtag", extColors.successContainer, extColors.successText)
                                            pub != null && pub.status == "paused" ->
                                                StatusBadge("Share paused", extColors.warningContainer, extColors.onWarningContainer)
                                            pub != null ->
                                                StatusBadge("Broadcasting", extColors.infoContainer, extColors.infoText)
                                            follow != null && follow.paused ->
                                                StatusBadge("Follow paused", extColors.warningContainer, extColors.onWarningContainer)
                                            follow != null ->
                                                StatusBadge("Following", extColors.infoContainer, extColors.infoText)
                                        }
                                    }
                                }
                                Box {
                                    IconButton(onClick = { menuOpen = true }) {
                                        Icon(
                                            Icons.Outlined.MoreVert,
                                            contentDescription = "Actions for ${tag.name}",
                                        )
                                    }
                                    DropdownMenu(
                                        expanded = menuOpen,
                                        onDismissRequest = { menuOpen = false },
                                    ) {
                                        DropdownMenuItem(
                                            text = { Text("Add subtag") },
                                            leadingIcon = { Icon(Icons.Outlined.CreateNewFolder, contentDescription = null) },
                                            onClick = {
                                                menuOpen = false
                                                createPrefix = "${tag.name}/"
                                            },
                                        )
                                        if (canStartSync) {
                                            DropdownMenuItem(
                                                text = { Text("Start two-way sync") },
                                                leadingIcon = {
                                                    Icon(
                                                        Icons.Outlined.Sync,
                                                        contentDescription = null,
                                                        tint = extColors.successText,
                                                    )
                                                },
                                                onClick = {
                                                    menuOpen = false
                                                    onSyncTag(tag)
                                                },
                                            )
                                        }
                                        DropdownMenuItem(
                                            text = { Text("Edit tag") },
                                            leadingIcon = { Icon(Icons.Outlined.Edit, contentDescription = null) },
                                            onClick = {
                                                menuOpen = false
                                                editingTag = tag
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
                                                menuOpen = false
                                                deletingTag = tag
                                            },
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    createPrefix?.let { prefix ->
        val defaultColor = remember(tags.size) {
            TagColorPalette[tags.size % TagColorPalette.size]
        }
        CreateOrEditTagDialog(
            title = if (prefix.isNotEmpty()) "Create Subtag" else "Create Tag",
            initialName = prefix,
            initialColor = defaultColor,
            onConfirm = { name, color ->
                scope.launch {
                    runCatchingNonCancellation {
                        val created = engine.api.createTag(name)
                        if (!created.color.equals(color, ignoreCase = true)) {
                            engine.api.updateTag(created.id, created.name, color)
                        }
                    }.onSuccess {
                        createPrefix = null
                        snackbar.show("Tag created")
                        onDataChanged(RefreshScope.ALL)
                        reload()
                    }.onFailure { snackbar.show("Create tag failed: ${it.message}") }
                }
            },
            onDismiss = { createPrefix = null },
        )
    }

    editingTag?.let { tag ->
        CreateOrEditTagDialog(
            title = "Edit Tag",
            initialName = tag.name,
            initialColor = tag.color,
            onConfirm = { name, color ->
                scope.launch {
                    runCatchingNonCancellation { engine.api.updateTag(tag.id, name, color) }
                        .onSuccess {
                            editingTag = null
                            snackbar.show("Tag updated")
                            onDataChanged(RefreshScope.ALL)
                            reload()
                        }
                        .onFailure { snackbar.show("Update failed: ${it.message}") }
                }
            },
            onDismiss = { editingTag = null },
        )
    }

    deletingTag?.let { tag ->
        val isSyncRoot = syncRootByName.containsKey(tag.name)
        val parentSync = syncRootByName.entries.firstOrNull { (root, _) ->
            tag.name.startsWith("$root/")
        }?.value

        if (isSyncRoot) {
            AlertDialog(
                onDismissRequest = { deletingTag = null },
                title = { Text("Active Sync Root") },
                text = {
                    Text("\"${tag.name}\" is the root tag of an active two-way sync. Stop syncing it first in the Sync tab before deleting it.")
                },
                confirmButton = {
                    Button(
                        onClick = {
                            deletingTag = null
                            onManageSync()
                        },
                    ) { Text("Manage Sync") }
                },
                dismissButton = {
                    TextButton(onClick = { deletingTag = null }) { Text("Cancel") }
                },
            )
        } else {
            AlertDialog(
                onDismissRequest = { deletingTag = null },
                title = { Text("Delete tag \"${tag.name}\"?") },
                text = {
                    Text(
                        if (parentSync != null) {
                            "Deletes this subtag under synced root \"${parentSync.localTagName}\". Local pastes are kept, though removing this subtag propagates to synced peers."
                        } else {
                            "Deletes this local tag. All pastes with this tag will be kept on this device."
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
                                runCatchingNonCancellation { engine.api.deleteTag(tag.id) }
                                    .onSuccess {
                                        deletingTag = null
                                        snackbar.show("Tag deleted")
                                        onDataChanged(RefreshScope.ALL)
                                        reload()
                                    }
                                    .onFailure { snackbar.show("Delete failed: ${it.message}") }
                            }
                        },
                    ) { Text("Delete") }
                },
                dismissButton = {
                    TextButton(onClick = { deletingTag = null }) { Text("Cancel") }
                },
            )
        }
    }
}

@Composable
private fun StatusBadge(label: String, containerColor: Color, textColor: Color) {
    Surface(
        shape = RoundedCornerShape(5.dp),
        color = containerColor,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall,
            color = textColor,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun CreateOrEditTagDialog(
    title: String,
    initialName: String,
    initialColor: String,
    onConfirm: (name: String, color: String) -> Unit,
    onDismiss: () -> Unit,
) {
    var name by remember { mutableStateOf(initialName) }
    var color by remember { mutableStateOf(initialColor) }

    fun submit() {
        if (InviteLinkParser.isValidTagName(name)) {
            onConfirm(name.trim(), color)
        }
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = {
            Column(
                verticalArrangement = Arrangement.spacedBy(12.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
            ) {
                OutlinedTextField(
                    value = name,
                    onValueChange = { name = it },
                    label = { Text("Tag name") },
                    placeholder = { Text("e.g. work or work/notes") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { submit() }),
                    modifier = Modifier.fillMaxWidth(),
                )
                Text(
                    "COLOR",
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                    modifier = Modifier.selectableGroup(),
                ) {
                    TagColorOptions.forEach { option ->
                        val selected = color.equals(option.hex, ignoreCase = true)
                        Box(
                            contentAlignment = Alignment.Center,
                            modifier = Modifier
                                .size(48.dp)
                                .clip(CircleShape)
                                .selectable(
                                    selected = selected,
                                    role = Role.RadioButton,
                                    onClick = { color = option.hex },
                                )
                                .semantics {
                                    contentDescription = "${option.name} color"
                                },
                        ) {
                            Box(
                                contentAlignment = Alignment.Center,
                                modifier = Modifier
                                    .size(34.dp)
                                    .clip(CircleShape)
                                    .background(parseHexColor(option.hex))
                                    .then(
                                        if (selected) {
                                            Modifier.border(2.5.dp, MaterialTheme.colorScheme.onSurface, CircleShape)
                                        } else Modifier
                                    ),
                            ) {
                                if (selected) {
                                    Icon(
                                        Icons.Outlined.Check,
                                        contentDescription = null,
                                        tint = Color.White,
                                        modifier = Modifier.size(18.dp),
                                    )
                                }
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            Button(
                enabled = InviteLinkParser.isValidTagName(name),
                onClick = ::submit,
            ) { Text("Save") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("Cancel") }
        },
    )
}
