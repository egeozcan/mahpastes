package com.mahpastes.android.ui.pastes

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color as AndroidColor
import android.graphics.pdf.PdfRenderer
import android.media.MediaPlayer
import android.net.Uri
import android.os.ParcelFileDescriptor
import android.widget.MediaController
import android.widget.VideoView
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.NavigateBefore
import androidx.compose.material.icons.automirrored.outlined.NavigateNext
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.AudioFile
import androidx.compose.material.icons.outlined.Pause
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Slider
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import java.io.File
import java.util.Locale
import java.util.concurrent.Executors
import kotlin.math.floor
import kotlin.math.sqrt

internal fun formatMediaDurationMs(ms: Int): String {
    val totalSec = (ms / 1000).coerceAtLeast(0)
    val mins = totalSec / 60
    val secs = totalSec % 60
    return String.format(Locale.US, "%d:%02d", mins, secs)
}

internal data class PdfRenderSize(
    val width: Int,
    val height: Int,
)

/**
 * Computes bounded bitmap dimensions for a PDF page using overflow-safe arithmetic.
 * Permits downscaling below 1.0x for oversized pages and caps both individual dimensions
 * and total pixel budget (~10 MiB ARGB_8888 by default).
 */
internal fun computePdfRenderSize(
    pageWidth: Int,
    pageHeight: Int,
    maxDimPx: Int = 1440,
    maxPixels: Long = 2_500_000L,
    maxUpscale: Double = 2.0,
): PdfRenderSize? {
    if (pageWidth <= 0 || pageHeight <= 0 || maxDimPx <= 0 || maxPixels <= 0L) return null
    val w = pageWidth.toDouble()
    val h = pageHeight.toDouble()

    var scale = minOf(maxDimPx / w, maxDimPx / h, maxUpscale)
    if (!scale.isFinite() || scale <= 0.0) return null

    val scaledPixels = (w * scale) * (h * scale)
    if (scaledPixels > maxPixels.toDouble()) {
        scale *= sqrt(maxPixels.toDouble() / scaledPixels)
    }

    val outW = floor(w * scale).toInt().coerceAtMost(maxDimPx)
    val outH = floor(h * scale).toInt().coerceAtMost(maxDimPx)
    if (outW <= 0 || outH <= 0) return null
    if (outW.toLong() * outH.toLong() > maxPixels) return null
    return PdfRenderSize(outW, outH)
}

private sealed interface PdfPageUiState {
    data object Loading : PdfPageUiState
    data class Ready(val bitmap: Bitmap) : PdfPageUiState
    data class Error(val message: String) : PdfPageUiState
}

/**
 * Single-threaded owner for [ParcelFileDescriptor] + [PdfRenderer].
 * Construction, page rendering, and closure all execute sequentially on one worker
 * thread so disposal can never race with an active `page.render()` call.
 */
private class PdfRenderSession(private val file: File) {
    private val executor = Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "mahpastes-pdf-worker").apply { isDaemon = true }
    }
    private val dispatcher = executor.asCoroutineDispatcher()

    @Volatile
    private var closed = false
    private var pfd: ParcelFileDescriptor? = null
    private var renderer: PdfRenderer? = null

    suspend fun open(): Result<Int> = withContext(dispatcher) {
        if (closed) return@withContext Result.failure(IllegalStateException("PDF viewer closed"))
        var openedPfd: ParcelFileDescriptor? = null
        try {
            openedPfd = ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY)
            val createdRenderer = PdfRenderer(openedPfd)
            pfd = openedPfd
            renderer = createdRenderer
            Result.success(createdRenderer.pageCount)
        } catch (t: Throwable) {
            runCatching { openedPfd?.close() }
            Result.failure(t)
        }
    }

    suspend fun renderPage(pageIndex: Int): PdfPageUiState = withContext(dispatcher) {
        val currentRenderer = renderer
        if (closed || currentRenderer == null) {
            return@withContext PdfPageUiState.Error("PDF is not open")
        }
        if (currentRenderer.pageCount <= 0) {
            return@withContext PdfPageUiState.Error("PDF has no pages")
        }
        val safeIdx = pageIndex.coerceIn(0, currentRenderer.pageCount - 1)
        try {
            currentRenderer.openPage(safeIdx).use { page ->
                val size = computePdfRenderSize(page.width, page.height)
                    ?: return@withContext PdfPageUiState.Error("Page dimensions are unsupported for inline preview. Open in an external PDF app.")
                val bitmap = Bitmap.createBitmap(size.width, size.height, Bitmap.Config.ARGB_8888)
                try {
                    val canvas = Canvas(bitmap)
                    canvas.drawColor(AndroidColor.WHITE)
                    page.render(bitmap, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY)
                    PdfPageUiState.Ready(bitmap)
                } catch (t: Throwable) {
                    bitmap.recycle()
                    throw t
                }
            }
        } catch (t: Throwable) {
            PdfPageUiState.Error(t.message ?: "Could not render PDF page")
        }
    }

    fun closeAsync() {
        closed = true
        runCatching {
            executor.execute {
                val r = renderer
                val d = pfd
                renderer = null
                pfd = null
                runCatching { r?.close() }
                runCatching { d?.close() }
            }
        }
        executor.shutdown()
    }
}

@Composable
fun PdfClipViewer(
    file: File,
    onOpenExternally: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var pageIndex by remember(file) { mutableIntStateOf(0) }
    var pageCount by remember(file) { mutableIntStateOf(0) }
    var openReady by remember(file) { mutableStateOf(false) }
    var pageState by remember(file) { mutableStateOf<PdfPageUiState>(PdfPageUiState.Loading) }

    val session = remember(file) { PdfRenderSession(file) }

    DisposableEffect(session) {
        onDispose {
            pageState = PdfPageUiState.Loading
            session.closeAsync()
        }
    }

    LaunchedEffect(session) {
        pageState = PdfPageUiState.Loading
        session.open()
            .onSuccess { count ->
                pageCount = count
                if (count <= 0) {
                    pageState = PdfPageUiState.Error("PDF has no pages")
                } else {
                    openReady = true
                }
            }
            .onFailure { err ->
                pageState = PdfPageUiState.Error(err.message ?: "Unable to open PDF")
            }
    }

    LaunchedEffect(session, openReady, pageIndex) {
        if (!openReady) return@LaunchedEffect
        // Always reset previous error state before rendering the newly selected page.
        pageState = PdfPageUiState.Loading
        pageState = session.renderPage(pageIndex)
    }

    val isLoading = pageState is PdfPageUiState.Loading

    Surface(
        shape = RoundedCornerShape(10.dp),
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        modifier = modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            // Controls header
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
                modifier = Modifier
                    .fillMaxWidth()
                    .background(MaterialTheme.colorScheme.surfaceVariant)
                    .padding(horizontal = 8.dp, vertical = 4.dp),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    IconButton(
                        enabled = openReady && pageIndex > 0 && !isLoading,
                        onClick = { pageIndex-- },
                    ) {
                        Icon(Icons.AutoMirrored.Outlined.NavigateBefore, contentDescription = "Previous page")
                    }
                    Text(
                        text = if (pageCount > 0) "Page ${pageIndex + 1} of $pageCount" else "PDF",
                        style = MaterialTheme.typography.labelMedium,
                    )
                    IconButton(
                        enabled = openReady && pageIndex + 1 < pageCount && !isLoading,
                        onClick = { pageIndex++ },
                    ) {
                        Icon(Icons.AutoMirrored.Outlined.NavigateNext, contentDescription = "Next page")
                    }
                }
                TextButton(onClick = onOpenExternally) {
                    Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = null, modifier = Modifier.size(15.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("Open")
                }
            }

            Box(
                contentAlignment = Alignment.Center,
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 240.dp, max = 520.dp)
                    .background(Color(0xFFE7E5E4))
                    .padding(8.dp),
            ) {
                when (val currentState = pageState) {
                    is PdfPageUiState.Error -> {
                        Text(
                            text = currentState.message,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.error,
                            modifier = Modifier.padding(16.dp),
                        )
                    }
                    is PdfPageUiState.Ready -> {
                        Image(
                            bitmap = currentState.bitmap.asImageBitmap(),
                            contentDescription = "PDF page ${pageIndex + 1}",
                            contentScale = ContentScale.Fit,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(4.dp)),
                        )
                    }
                    is PdfPageUiState.Loading -> {
                        CircularProgressIndicator(
                            modifier = Modifier.semantics { contentDescription = "Rendering PDF page" },
                        )
                    }
                }
            }
        }
    }
}

@Composable
fun AudioClipPlayer(
    file: File,
    filename: String,
    modifier: Modifier = Modifier,
) {
    val lifecycleOwner = LocalLifecycleOwner.current
    var prepared by remember(file) { mutableStateOf(false) }
    var isPlaying by remember(file) { mutableStateOf(false) }
    var durationMs by remember(file) { mutableIntStateOf(0) }
    var positionMs by remember(file) { mutableIntStateOf(0) }
    var playerError by remember(file) { mutableStateOf<String?>(null) }
    var playerRef by remember(file) { mutableStateOf<MediaPlayer?>(null) }

    DisposableEffect(file) {
        var released = false
        val mp = MediaPlayer()
        try {
            mp.setOnPreparedListener { ready ->
                if (!released) {
                    durationMs = ready.duration.coerceAtLeast(0)
                    prepared = true
                }
            }
            mp.setOnCompletionListener {
                if (!released) {
                    isPlaying = false
                    positionMs = durationMs
                }
            }
            mp.setOnErrorListener { _, what, extra ->
                if (!released) {
                    isPlaying = false
                    prepared = false
                    playerError = "Audio playback error ($what/$extra)"
                }
                true
            }
            mp.setDataSource(file.absolutePath)
            mp.prepareAsync()
            playerRef = mp
        } catch (t: Throwable) {
            released = true
            runCatching { mp.release() }
            playerError = t.message ?: "Unable to play audio file"
        }

        onDispose {
            released = true
            isPlaying = false
            prepared = false
            playerRef = null
            runCatching {
                if (mp.isPlaying) {
                    mp.stop()
                }
            }
            runCatching { mp.release() }
        }
    }

    // Pause audio and halt progress polling when the app moves to the background.
    DisposableEffect(lifecycleOwner, playerRef) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_STOP) {
                val mp = playerRef
                if (mp != null && isPlaying) {
                    runCatching { mp.pause() }
                    isPlaying = false
                }
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
        }
    }

    LaunchedEffect(playerRef, isPlaying) {
        val mp = playerRef
        while (isPlaying && mp != null) {
            positionMs = runCatching { mp.currentPosition }.getOrDefault(positionMs)
            delay(200)
        }
    }

    Surface(
        shape = RoundedCornerShape(10.dp),
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        modifier = modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier
                .fillMaxWidth()
                .padding(14.dp),
        ) {
            if (playerError != null) {
                Text(
                    text = playerError.orEmpty(),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                )
            } else {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    FilledTonalIconButton(
                        enabled = prepared && playerRef != null,
                        onClick = {
                            val mp = playerRef ?: return@FilledTonalIconButton
                            if (!prepared) return@FilledTonalIconButton
                            if (mp.isPlaying) {
                                runCatching { mp.pause() }
                                isPlaying = false
                            } else {
                                if (durationMs > 0 && positionMs >= durationMs - 200) {
                                    runCatching { mp.seekTo(0) }
                                    positionMs = 0
                                }
                                runCatching { mp.start() }
                                    .onSuccess { isPlaying = true }
                                    .onFailure { err -> playerError = err.message ?: "Playback failed" }
                            }
                        },
                    ) {
                        if (!prepared) {
                            CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp)
                        } else {
                            Icon(
                                if (isPlaying) Icons.Outlined.Pause else Icons.Outlined.PlayArrow,
                                contentDescription = if (isPlaying) "Pause audio" else "Play audio",
                            )
                        }
                    }
                    Column(modifier = Modifier.weight(1f)) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            Icon(
                                Icons.Outlined.AudioFile,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(15.dp),
                            )
                            Text(
                                text = filename,
                                style = MaterialTheme.typography.titleSmall,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Text(
                            text = if (prepared) {
                                "${formatMediaDurationMs(positionMs)} / ${formatMediaDurationMs(durationMs)}"
                            } else {
                                "Preparing audio…"
                            },
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                if (prepared && durationMs > 0) {
                    Slider(
                        value = positionMs.toFloat().coerceIn(0f, durationMs.toFloat()),
                        onValueChange = { target ->
                            positionMs = target.toInt()
                            runCatching { playerRef?.seekTo(positionMs) }
                        },
                        valueRange = 0f..durationMs.toFloat(),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
        }
    }
}

@Composable
fun VideoClipPlayer(
    file: File,
    modifier: Modifier = Modifier,
) {
    val lifecycleOwner = LocalLifecycleOwner.current
    // Defer VideoView initialization until explicit Play so opening a video clip never
    // steals audio focus from background music/podcasts before the user presses Play.
    var playbackRequested by remember(file) { mutableStateOf(false) }
    var videoError by remember(file) { mutableStateOf<String?>(null) }
    var videoViewRef by remember(file) { mutableStateOf<VideoView?>(null) }

    DisposableEffect(file, playbackRequested) {
        onDispose {
            runCatching { videoViewRef?.stopPlayback() }
            videoViewRef = null
        }
    }

    DisposableEffect(lifecycleOwner, videoViewRef) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_STOP) {
                runCatching { videoViewRef?.pause() }
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
        }
    }

    Surface(
        shape = RoundedCornerShape(10.dp),
        color = Color.Black,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        modifier = modifier
            .fillMaxWidth()
            .height(260.dp)
            .clip(RoundedCornerShape(10.dp)),
    ) {
        when {
            videoError != null -> {
                Box(contentAlignment = Alignment.Center, modifier = Modifier.fillMaxWidth().padding(16.dp)) {
                    Text(
                        text = videoError.orEmpty(),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                    )
                }
            }
            !playbackRequested -> {
                Box(contentAlignment = Alignment.Center, modifier = Modifier.fillMaxWidth()) {
                    FilledTonalButton(onClick = { playbackRequested = true }) {
                        Icon(Icons.Outlined.PlayArrow, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("Play video")
                    }
                }
            }
            else -> {
                AndroidView(
                    factory = { ctx ->
                        VideoView(ctx).apply {
                            val controller = MediaController(ctx)
                            controller.setAnchorView(this)
                            setMediaController(controller)
                            setOnErrorListener { _, what, extra ->
                                videoError = "Video playback error ($what/$extra)"
                                true
                            }
                            setOnPreparedListener { mp ->
                                mp.isLooping = false
                                start()
                            }
                            setVideoURI(Uri.fromFile(file))
                            videoViewRef = this
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }
}
