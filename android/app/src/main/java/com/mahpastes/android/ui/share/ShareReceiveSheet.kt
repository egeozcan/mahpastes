package com.mahpastes.android.ui.share

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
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
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.InsertDriveFile
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.History
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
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
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage
import com.mahpastes.android.core.EngineRepository
import com.mahpastes.android.core.EngineState
import com.mahpastes.android.core.RunningEngine
import com.mahpastes.android.data.FormatUtils
import com.mahpastes.android.data.ShareStatus
import com.mahpastes.android.data.SyncStatusHelper
import com.mahpastes.android.ui.components.TagFilterChip
import com.mahpastes.android.ui.components.TagSelectorSection

@Composable
fun ShareReceiveOverlay(
    repository: EngineRepository,
    viewModel: ShareReceiveViewModel,
    onSavedAndFinish: (message: String, openClipId: Long?) -> Unit,
    onDismiss: () -> Unit,
) {
    val engineState by repository.state.collectAsState()
    val uiState by viewModel.uiState.collectAsState()

    // Guard system Back while an upload is in flight so saves are never interrupted mid-stream.
    BackHandler(enabled = uiState.saving) { /* block dismissal while saving */ }

    LaunchedEffect(uiState.completion) {
        val done = uiState.completion ?: return@LaunchedEffect
        onSavedAndFinish(done.message, done.openClipId)
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .statusBarsPadding()
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = { if (!uiState.saving) onDismiss() },
            ),
        contentAlignment = Alignment.BottomCenter,
    ) {
        Surface(
            shape = RoundedCornerShape(topStart = 20.dp, topEnd = 20.dp),
            color = MaterialTheme.colorScheme.surface,
            tonalElevation = 4.dp,
            shadowElevation = 12.dp,
            modifier = Modifier
                .fillMaxWidth()
                .imePadding()
                .navigationBarsPadding()
                .clickable(
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                    onClick = {},
                ),
        ) {
            when (val state = engineState) {
                is EngineState.Starting -> {
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 24.dp, vertical = 28.dp),
                    ) {
                        CircularProgressIndicator(
                            modifier = Modifier.semantics { contentDescription = "Starting Mahpastes engine" },
                        )
                        Text(
                            text = "Preparing Mahpastes…",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                is EngineState.Failed -> {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(20.dp),
                    ) {
                        Text("Could not start Mahpastes", style = MaterialTheme.typography.titleMedium)
                        Text(
                            text = state.message,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.error,
                        )
                        Row(
                            horizontalArrangement = Arrangement.End,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            TextButton(onClick = onDismiss) { Text("Close") }
                            Spacer(Modifier.width(8.dp))
                            Button(onClick = { repository.ensureStarted() }) { Text("Retry") }
                        }
                    }
                }
                is EngineState.Running -> {
                    ShareReceiveSheetBody(
                        engine = state.engine,
                        repository = repository,
                        viewModel = viewModel,
                        uiState = uiState,
                        onDismiss = onDismiss,
                    )
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ShareReceiveSheetBody(
    engine: RunningEngine,
    repository: EngineRepository,
    viewModel: ShareReceiveViewModel,
    uiState: ShareReceiveUiState,
    onDismiss: () -> Unit,
) {
    val context = LocalContext.current
    val payload = uiState.payload

    LaunchedEffect(engine) {
        viewModel.loadTagsIfNeeded(engine)
    }

    val syncedTagIds = remember(uiState.tags, uiState.shareStatus) {
        SyncStatusHelper.activeSyncedTagIds(uiState.tags, uiState.shareStatus)
    }
    val pausedSyncedTagIds = remember(uiState.tags, uiState.shareStatus) {
        SyncStatusHelper.pausedSyncedTagIds(uiState.tags, uiState.shareStatus)
    }
    val publishedTagIds = remember(uiState.tags, uiState.shareStatus) {
        SyncStatusHelper.activePublishedTagIds(uiState.tags, uiState.shareStatus)
    }
    val saveDestination = remember(uiState.selectedTagIds, uiState.tags, uiState.shareStatus, uiState.tagsReady) {
        if (uiState.tagsReady) {
            SyncStatusHelper.describeSaveDestination(uiState.selectedTagIds, uiState.tags, uiState.shareStatus)
        } else {
            SyncStatusHelper.describeSaveDestination(emptySet(), emptyList(), ShareStatus())
        }
    }
    val recentTags = remember(uiState.recentTagIds, uiState.tags) {
        val byId = uiState.tags.associateBy { it.id }
        uiState.recentTagIds.mapNotNull { byId[it] }
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = 12.dp, bottom = 14.dp),
    ) {
        // Drag handle indicator
        Box(
            modifier = Modifier
                .align(Alignment.CenterHorizontally)
                .width(36.dp)
                .height(4.dp)
                .clip(RoundedCornerShape(2.dp))
                .background(MaterialTheme.colorScheme.outline),
        )
        Spacer(Modifier.height(10.dp))

        // Pinned Header
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp),
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text("Save to Mahpastes", style = MaterialTheme.typography.titleMedium)
                Text(
                    text = "Stay in your current app after saving",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            IconButton(enabled = !uiState.saving, onClick = onDismiss) {
                Icon(Icons.Outlined.Close, contentDescription = "Cancel share")
            }
        }

        Spacer(Modifier.height(8.dp))
        HorizontalDivider(color = MaterialTheme.colorScheme.outline)

        // Bounded scrollable content: weight(1f, fill = false) reserves room for pinned footer
        // on short screens, landscape, split-screen, and when the IME keyboard is open.
        Column(
            verticalArrangement = Arrangement.spacedBy(10.dp),
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f, fill = false)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp, vertical = 12.dp),
        ) {
            if (payload.streamExtractionError) {
                Text(
                    text = "Some shared attachments could not be read from the source app.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                )
            }
            if (payload.rejectedUriCount > 0) {
                Text(
                    text = "Skipped ${payload.rejectedUriCount} unsupported item(s).",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }

            if (payload.hasUris) {
                val savedPrefix = if (uiState.savedCountTotal > 0) "Saved ${uiState.savedCountTotal} item(s). " else ""
                if (uiState.pendingUris.size == 1) {
                    val singleUri = uiState.pendingUris.first()
                    val meta = uiState.uriMetadata[singleUri]
                    val isImage = (meta?.contentType ?: payload.mimeType).orEmpty().startsWith("image/", ignoreCase = true)
                    if (isImage) {
                        AsyncImage(
                            model = singleUri,
                            contentDescription = "Shared image preview",
                            contentScale = ContentScale.Crop,
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(150.dp)
                                .clip(RoundedCornerShape(10.dp))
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
                    if (payload.uris.size == 1) {
                        OutlinedTextField(
                            value = uiState.filename,
                            onValueChange = viewModel::updateFilename,
                            label = { Text("Filename") },
                            singleLine = true,
                            enabled = !uiState.saving,
                            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                } else if (uiState.pendingUris.isNotEmpty()) {
                    Text(
                        text = "${savedPrefix}${uiState.pendingUris.size} shared items ready to save:",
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
                            uiState.pendingUris.take(6).forEach { uri ->
                                val meta = uiState.uriMetadata[uri]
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
                            if (uiState.pendingUris.size > 6) {
                                Text(
                                    text = "+${uiState.pendingUris.size - 6} more",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                }

                // Mixed payload: preserve accompanying text/caption as an optional note
                if (payload.isMixed && !uiState.textAlreadySaved) {
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(
                            verticalArrangement = Arrangement.spacedBy(6.dp),
                            modifier = Modifier.padding(10.dp),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Checkbox(
                                    checked = uiState.includeMixedText,
                                    enabled = !uiState.saving,
                                    onCheckedChange = viewModel::toggleIncludeMixedText,
                                )
                                Text(
                                    text = "Also save shared text as a note",
                                    style = MaterialTheme.typography.bodySmall,
                                )
                            }
                            if (uiState.includeMixedText) {
                                OutlinedTextField(
                                    value = uiState.textDraft,
                                    onValueChange = viewModel::updateTextDraft,
                                    label = { Text("Accompanying text") },
                                    minLines = 2,
                                    maxLines = 4,
                                    enabled = !uiState.saving,
                                    modifier = Modifier.fillMaxWidth(),
                                )
                            }
                        }
                    }
                }
            } else {
                OutlinedTextField(
                    value = uiState.textDraft,
                    onValueChange = viewModel::updateTextDraft,
                    label = { Text("Shared text") },
                    minLines = 3,
                    maxLines = 7,
                    enabled = !uiState.saving,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = uiState.filename,
                    onValueChange = viewModel::updateFilename,
                    label = { Text("Filename (optional)") },
                    singleLine = true,
                    enabled = !uiState.saving,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                    modifier = Modifier.fillMaxWidth(),
                )
            }

            if (uiState.statusLoadError != null) {
                Text(
                    text = uiState.statusLoadError,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    style = MaterialTheme.typography.bodySmall,
                )
            }

            if (uiState.saveError != null) {
                Text(
                    text = uiState.saveError,
                    color = MaterialTheme.colorScheme.error,
                    style = MaterialTheme.typography.bodySmall,
                    modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                )
            }

            if (uiState.tagsReady && recentTags.isNotEmpty()) {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        Icon(
                            Icons.Outlined.History,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(13.dp),
                        )
                        Text(
                            text = "RECENT TAGS",
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        recentTags.forEach { tag ->
                            TagFilterChip(
                                tag = tag,
                                selected = tag.id in uiState.selectedTagIds,
                                isSynced = tag.id in syncedTagIds,
                                isSyncPaused = tag.id in pausedSyncedTagIds,
                                isPublished = tag.id in publishedTagIds,
                                enabled = !uiState.saving,
                                showCheckLeading = true,
                                onClick = { viewModel.toggleTag(tag.id) },
                            )
                        }
                    }
                }
            }

            if (uiState.tagsReady) {
                TagSelectorSection(
                    tags = uiState.tags,
                    selectedTagIds = uiState.selectedTagIds,
                    syncedTagIds = syncedTagIds,
                    pausedSyncedTagIds = pausedSyncedTagIds,
                    publishedTagIds = publishedTagIds,
                    enabled = !uiState.saving,
                    destination = saveDestination,
                    onToggleTag = viewModel::toggleTag,
                    onCreateTag = { name -> viewModel.createTag(engine, name) },
                )
            } else if (uiState.statusLoadError == null) {
                Text(
                    text = "Loading tags and sync status…",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }

        HorizontalDivider(color = MaterialTheme.colorScheme.outline)
        Spacer(Modifier.height(10.dp))

        // Pinned Action Footer
        Row(
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp),
        ) {
            if (uiState.saving) {
                TextButton(onClick = { viewModel.cancelActiveSave() }) {
                    Text("Cancel save")
                }
            } else {
                OutlinedButton(
                    enabled = uiState.hasRemainingWork,
                    onClick = { viewModel.submitSave(context, engine, repository, openAfterSave = true) },
                ) {
                    Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(6.dp))
                    Text("Save & Open")
                }
            }
            Spacer(Modifier.weight(1f))
            Button(
                enabled = !uiState.saving && uiState.hasRemainingWork,
                onClick = { viewModel.submitSave(context, engine, repository, openAfterSave = false) },
            ) {
                Text(
                    when {
                        uiState.saving -> "Saving…"
                        uiState.saveError != null && uiState.pendingUris.isNotEmpty() -> "Retry (${uiState.pendingUris.size})"
                        uiState.saveError != null && uiState.pendingTagRetries.isNotEmpty() -> "Retry Tags"
                        uiState.saveError != null -> "Retry"
                        else -> "Save"
                    }
                )
            }
        }
    }
}
