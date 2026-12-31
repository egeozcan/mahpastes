package com.mahpastes.android.ui.components

import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.PauseCircleOutline
import androidx.compose.material.icons.outlined.RssFeed
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.minimumInteractiveComponentSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.mahpastes.android.core.AndroidContentHelper
import com.mahpastes.android.data.InviteLinkParser
import com.mahpastes.android.data.QrCodeGenerator
import com.mahpastes.android.data.SaveDestination
import com.mahpastes.android.data.SaveDestinationKind
import com.mahpastes.android.data.ShareLogEntry
import com.mahpastes.android.data.Tag
import com.mahpastes.android.data.TagTreeHelper
import com.mahpastes.android.ui.theme.MahpastesThemeTokens
import com.mahpastes.android.ui.theme.parseHexColor
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

class SnackbarController(
    private val hostState: SnackbarHostState,
    private val scope: CoroutineScope,
) {
    fun show(
        message: String,
        actionLabel: String? = null,
        onAction: (() -> Unit)? = null,
    ) {
        scope.launch {
            hostState.currentSnackbarData?.dismiss()
            val result = hostState.showSnackbar(
                message = message,
                actionLabel = actionLabel,
                duration = if (actionLabel != null) SnackbarDuration.Long else SnackbarDuration.Short,
            )
            if (result == SnackbarResult.ActionPerformed) {
                onAction?.invoke()
            }
        }
    }
}

@Composable
fun StatusDot(
    color: Color,
    modifier: Modifier = Modifier,
    pulsing: Boolean = false,
) {
    val dotAlpha = if (pulsing) {
        val transition = rememberInfiniteTransition(label = "status-dot-pulse")
        val anim by transition.animateFloat(
            initialValue = 1f,
            targetValue = 0.25f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 700),
                repeatMode = RepeatMode.Reverse,
            ),
            label = "status-dot-alpha",
        )
        anim
    } else {
        1f
    }
    Box(
        modifier = modifier
            .size(8.dp)
            .alpha(dotAlpha)
            .clip(CircleShape)
            .background(color)
    )
}

@Composable
fun TagPill(
    tag: Tag,
    isSynced: Boolean = false,
    isSyncPaused: Boolean = false,
    isPublished: Boolean = false,
    onClick: (() -> Unit)? = null,
) {
    val extColors = MahpastesThemeTokens.colors
    val dotColor = parseHexColor(tag.color)
    val clickModifier = if (onClick != null) {
        Modifier
            .minimumInteractiveComponentSize()
            .clickable(onClick = onClick)
    } else {
        Modifier
    }
    Surface(
        shape = RoundedCornerShape(6.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        modifier = clickModifier,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier.padding(horizontal = 7.dp, vertical = 3.dp),
        ) {
            Box(
                modifier = Modifier
                    .size(7.dp)
                    .clip(CircleShape)
                    .background(dotColor)
            )
            Spacer(Modifier.width(5.dp))
            Text(
                text = tag.name,
                style = MaterialTheme.typography.labelSmall,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            when {
                isSynced -> {
                    Spacer(Modifier.width(4.dp))
                    Icon(
                        imageVector = Icons.Outlined.Sync,
                        contentDescription = "Two-way synced",
                        tint = extColors.successText,
                        modifier = Modifier.size(11.dp),
                    )
                }
                isSyncPaused -> {
                    Spacer(Modifier.width(4.dp))
                    Icon(
                        imageVector = Icons.Outlined.PauseCircleOutline,
                        contentDescription = "Two-way sync paused",
                        tint = extColors.onWarningContainer,
                        modifier = Modifier.size(11.dp),
                    )
                }
                isPublished -> {
                    Spacer(Modifier.width(4.dp))
                    Icon(
                        imageVector = Icons.Outlined.RssFeed,
                        contentDescription = "One-way broadcast",
                        tint = extColors.infoText,
                        modifier = Modifier.size(11.dp),
                    )
                }
            }
        }
    }
}

@Composable
fun TagFilterChip(
    tag: Tag,
    labelText: String = tag.name,
    selected: Boolean,
    isSynced: Boolean = false,
    isSyncPaused: Boolean = false,
    isPublished: Boolean = false,
    enabled: Boolean = true,
    showCheckLeading: Boolean = false,
    onClick: () -> Unit,
) {
    val extColors = MahpastesThemeTokens.colors
    FilterChip(
        selected = selected,
        enabled = enabled,
        onClick = onClick,
        label = {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(
                    modifier = Modifier
                        .size(8.dp)
                        .clip(CircleShape)
                        .background(parseHexColor(tag.color))
                )
                Spacer(Modifier.width(6.dp))
                Text(
                    text = labelText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                when {
                    isSynced -> {
                        Spacer(Modifier.width(4.dp))
                        Icon(
                            Icons.Outlined.Sync,
                            contentDescription = "Two-way synced",
                            tint = extColors.successText,
                            modifier = Modifier.size(13.dp),
                        )
                    }
                    isSyncPaused -> {
                        Spacer(Modifier.width(4.dp))
                        Icon(
                            Icons.Outlined.PauseCircleOutline,
                            contentDescription = "Two-way sync paused",
                            tint = extColors.onWarningContainer,
                            modifier = Modifier.size(13.dp),
                        )
                    }
                    isPublished -> {
                        Spacer(Modifier.width(4.dp))
                        Icon(
                            Icons.Outlined.RssFeed,
                            contentDescription = "One-way broadcast",
                            tint = extColors.infoText,
                            modifier = Modifier.size(13.dp),
                        )
                    }
                }
            }
        },
        leadingIcon = if (showCheckLeading && selected) {
            { Icon(Icons.Outlined.Check, contentDescription = null, modifier = Modifier.size(16.dp)) }
        } else null,
    )
}

@Composable
fun SaveDestinationBanner(
    destination: SaveDestination,
    modifier: Modifier = Modifier,
) {
    val extColors = MahpastesThemeTokens.colors
    val (bg, border, fg, icon) = when (destination.kind) {
        SaveDestinationKind.LOCAL_ONLY -> Quad(
            MaterialTheme.colorScheme.surfaceVariant,
            MaterialTheme.colorScheme.outline,
            MaterialTheme.colorScheme.onSurfaceVariant,
            Icons.Outlined.Lock,
        )
        SaveDestinationKind.TWO_WAY_SYNC -> Quad(
            extColors.successContainer,
            extColors.successBorder,
            extColors.successText,
            Icons.Outlined.Sync,
        )
        SaveDestinationKind.SYNC_PAUSED -> Quad(
            extColors.warningContainer,
            extColors.warningBorder,
            extColors.onWarningContainer,
            Icons.Outlined.PauseCircleOutline,
        )
        SaveDestinationKind.BROADCAST -> Quad(
            extColors.infoContainer,
            extColors.infoBorder,
            extColors.infoText,
            Icons.Outlined.RssFeed,
        )
    }

    Surface(
        shape = RoundedCornerShape(8.dp),
        color = bg,
        border = BorderStroke(1.dp, border),
        modifier = modifier
            .fillMaxWidth()
            .semantics { liveRegion = LiveRegionMode.Polite },
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
        ) {
            Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(15.dp))
            Text(
                text = destination.message,
                style = MaterialTheme.typography.bodySmall,
                color = fg,
            )
        }
    }
}

private data class Quad<A, B, C, D>(val a: A, val b: B, val c: C, val d: D)

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TagSelectorSection(
    tags: List<Tag>,
    selectedTagIds: Set<Long>,
    syncedTagIds: Set<Long>,
    pausedSyncedTagIds: Set<Long> = emptySet(),
    publishedTagIds: Set<Long> = emptySet(),
    enabled: Boolean = true,
    onToggleTag: (Long) -> Unit,
    onCreateTag: ((String) -> Unit)? = null,
    destination: SaveDestination? = null,
) {
    var addingTag by remember { mutableStateOf(false) }
    var newTagName by remember { mutableStateOf("") }
    val newTagFocusRequester = remember { FocusRequester() }
    val orderedNodes = remember(tags) { TagTreeHelper.buildTreeNodes(tags) }
    val hasSubtags = remember(orderedNodes) { orderedNodes.any { it.depth > 0 } }

    LaunchedEffect(addingTag) {
        if (addingTag) {
            runCatching { newTagFocusRequester.requestFocus() }
        }
    }

    fun submitNewTag() {
        if (InviteLinkParser.isValidTagName(newTagName) && onCreateTag != null) {
            onCreateTag(newTagName.trim())
            newTagName = ""
            addingTag = false
        }
    }

    Column(
        verticalArrangement = Arrangement.spacedBy(6.dp),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                text = "TAGS",
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            if (onCreateTag != null && !addingTag && enabled) {
                TextButton(onClick = { addingTag = true }) {
                    Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("New tag")
                }
            }
        }

        if (addingTag && onCreateTag != null && enabled) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(bottom = 4.dp),
            ) {
                OutlinedTextField(
                    value = newTagName,
                    onValueChange = { newTagName = it },
                    placeholder = { Text("e.g. work or work/notes") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { submitNewTag() }),
                    modifier = Modifier
                        .weight(1f)
                        .focusRequester(newTagFocusRequester),
                )
                Button(
                    enabled = InviteLinkParser.isValidTagName(newTagName),
                    onClick = { submitNewTag() },
                ) {
                    Text("Add")
                }
            }
        }

        if (orderedNodes.isEmpty()) {
            Text(
                text = "No tags yet. Create a tag to organize or sync clips.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        } else {
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                orderedNodes.forEach { node ->
                    val tag = node.tag
                    TagFilterChip(
                        tag = tag,
                        selected = tag.id in selectedTagIds,
                        isSynced = tag.id in syncedTagIds,
                        isSyncPaused = tag.id in pausedSyncedTagIds,
                        isPublished = tag.id in publishedTagIds,
                        enabled = enabled,
                        showCheckLeading = true,
                        onClick = { onToggleTag(tag.id) },
                    )
                }
            }
            if (hasSubtags) {
                Text(
                    text = "One tag per root tree can be active at a time.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }

        if (destination != null) {
            Spacer(Modifier.height(2.dp))
            SaveDestinationBanner(destination = destination)
        }
    }
}

@Composable
fun QrDisplayDialog(
    title: String,
    subtitle: String,
    value: String,
    warningText: String,
    copyLabel: String = "Copy invite",
    onDismiss: () -> Unit,
    onCopied: (String) -> Unit,
) {
    val context = LocalContext.current
    val extColors = MahpastesThemeTokens.colors
    val qrBitmap = remember(value) { QrCodeGenerator.generate(value, 720) }
    var copiedInline by remember(value) { mutableStateOf(false) }
    var expandInvite by remember(value) { mutableStateOf(false) }

    LaunchedEffect(copiedInline) {
        if (copiedInline) {
            delay(1500)
            copiedInline = false
        }
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title, style = MaterialTheme.typography.titleMedium) },
        text = {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
            ) {
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.fillMaxWidth(),
                )
                Spacer(Modifier.height(12.dp))
                if (qrBitmap != null) {
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(10.dp))
                            .background(Color.White)
                            .border(1.dp, MaterialTheme.colorScheme.outline, RoundedCornerShape(10.dp))
                            .padding(12.dp),
                    ) {
                        Image(
                            bitmap = qrBitmap.asImageBitmap(),
                            contentDescription = "Invite QR code",
                            modifier = Modifier.size(220.dp),
                        )
                    }
                    Spacer(Modifier.height(12.dp))
                } else {
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = "Could not render QR code. Copy the invite link below instead.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(12.dp),
                        )
                    }
                    Spacer(Modifier.height(10.dp))
                }
                Surface(
                    shape = RoundedCornerShape(8.dp),
                    color = MaterialTheme.colorScheme.surfaceVariant,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { expandInvite = !expandInvite },
                ) {
                    Column(modifier = Modifier.padding(10.dp)) {
                        Text(
                            text = value,
                            fontFamily = FontFamily.Monospace,
                            fontSize = 11.sp,
                            lineHeight = 15.sp,
                            maxLines = if (expandInvite) Int.MAX_VALUE else 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Spacer(Modifier.height(4.dp))
                        Text(
                            text = if (expandInvite) "Tap to collapse" else "Tap to show full link",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                Spacer(Modifier.height(10.dp))
                Surface(
                    shape = RoundedCornerShape(8.dp),
                    color = extColors.warningContainer,
                    border = BorderStroke(1.dp, extColors.warningBorder),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = warningText,
                        color = extColors.onWarningContainer,
                        style = MaterialTheme.typography.bodySmall,
                        modifier = Modifier.padding(10.dp),
                    )
                }
            }
        },
        confirmButton = {
            Button(
                onClick = {
                    AndroidContentHelper.copyTextToClipboard(context, title, value, sensitive = true)
                    copiedInline = true
                    onCopied("Copied to clipboard")
                },
            ) {
                Icon(
                    if (copiedInline) Icons.Outlined.Check else Icons.Outlined.ContentCopy,
                    contentDescription = null,
                    modifier = Modifier.size(16.dp),
                )
                Spacer(Modifier.width(6.dp))
                Text(if (copiedInline) "Copied" else copyLabel)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("Done")
            }
        },
    )
}

@Composable
fun SyncLogsDialog(
    title: String,
    entries: List<ShareLogEntry>,
    onRefresh: () -> Unit,
    onDismiss: () -> Unit,
) {
    val context = LocalContext.current
    val extColors = MahpastesThemeTokens.colors
    val timeFormatter = remember {
        DateTimeFormatter.ofPattern("HH:mm:ss").withZone(ZoneId.systemDefault())
    }
    var copiedLogs by remember { mutableStateOf(false) }

    LaunchedEffect(copiedLogs) {
        if (copiedLogs) {
            delay(1500)
            copiedLogs = false
        }
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = {
            Column {
                Text(title, style = MaterialTheme.typography.titleMedium)
                Text(
                    "In-memory session logs — cleared on app restart",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        },
        text = {
            if (entries.isEmpty()) {
                Text(
                    "No log entries yet.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            } else {
                LazyColumn(
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 360.dp),
                ) {
                    items(entries) { entry ->
                        val timeText = timeFormatter.format(Instant.ofEpochSecond(entry.timestamp))
                        val levelText = entry.level.uppercase()
                        val levelColor = when (entry.level.lowercase()) {
                            "error" -> MaterialTheme.colorScheme.error
                            "warn" -> extColors.onWarningContainer
                            else -> MaterialTheme.colorScheme.onSurfaceVariant
                        }
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .semantics(mergeDescendants = true) {
                                    contentDescription = "$timeText $levelText ${entry.message}"
                                },
                        ) {
                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Text(
                                    text = timeText,
                                    fontFamily = FontFamily.Monospace,
                                    fontSize = 11.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                Text(
                                    text = levelText,
                                    fontFamily = FontFamily.Monospace,
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = levelColor,
                                )
                            }
                            Text(
                                text = entry.message,
                                fontFamily = FontFamily.Monospace,
                                fontSize = 11.sp,
                                lineHeight = 15.sp,
                            )
                        }
                    }
                }
            }
        },
        confirmButton = {
            Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                if (entries.isNotEmpty()) {
                    TextButton(
                        onClick = {
                            val formatted = entries.joinToString("\n") { e ->
                                val t = timeFormatter.format(Instant.ofEpochSecond(e.timestamp))
                                "$t [${e.level.uppercase()}] ${e.message}"
                            }
                            AndroidContentHelper.copyTextToClipboard(context, title, formatted)
                            copiedLogs = true
                        },
                    ) {
                        Text(if (copiedLogs) "Copied" else "Copy logs")
                    }
                }
                TextButton(onClick = onRefresh) { Text("Refresh") }
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("Close") }
        },
    )
}
