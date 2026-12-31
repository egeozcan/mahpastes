package com.mahpastes.android.core

import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.os.PersistableBundle
import android.os.Process
import android.provider.MediaStore
import android.provider.OpenableColumns
import androidx.core.content.FileProvider
import com.mahpastes.android.BuildConfig
import com.mahpastes.android.data.MahpastesApiClient
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.job
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout
import java.io.File
import java.io.IOException

data class FileMetadata(
    val filename: String,
    val contentType: String,
    val sizeBytes: Long? = null,
)

data class StagedUploadFile(
    val file: File,
    val filename: String,
    val contentType: String,
    val sizeBytes: Long,
)

object AndroidContentHelper {
    private const val SHARED_CACHE_DIR = "shared"
    private const val UPLOAD_TMP_DIR = "upload_tmp"
    private const val STAGING_TIMEOUT_MS = 120_000L
    // Per-process subdirectory isolates active uploads from startup cleanup of prior-process leftovers.
    private val currentProcessTmpDirName: String by lazy {
        "proc_${Process.myPid()}_${System.nanoTime()}"
    }
    private const val SHARED_CACHE_MAX_FILES = 12
    private const val SHARED_CACHE_MAX_BYTES = 64L * 1024L * 1024L
    private const val SHARED_CACHE_HARD_MAX_BYTES = 128L * 1024L * 1024L
    private const val SHARED_CACHE_MIN_AGE_MS = 10L * 60L * 1000L
    // Safely below Android's shared 1 MB Binder transaction buffer.
    private const val MAX_CLIPBOARD_INLINE_BYTES = 256 * 1024

    /**
     * Copies text to the Android clipboard. For small text, copies inline; for
     * large text (> 256 KB), falls back to a FileProvider URI so Android never
     * throws TransactionTooLargeException on the 1 MB Binder buffer.
     */
    suspend fun copyTextToClipboardSafe(
        context: Context,
        label: String,
        text: String,
        filename: String = "paste.txt",
        sensitive: Boolean = false,
    ) {
        val bytes = text.encodeToByteArray()
        if (bytes.size <= MAX_CLIPBOARD_INLINE_BYTES) {
            withContext(Dispatchers.Main) {
                copyTextToClipboard(context, label, text, sensitive)
            }
            return
        }
        val file = withContext(Dispatchers.IO) {
            val dir = File(context.cacheDir, SHARED_CACHE_DIR).apply { mkdirs() }
            pruneSharedCache(dir)
            val safeName = filename.replace(Regex("[^A-Za-z0-9._-]"), "_").ifBlank { "paste.txt" }
            val outFile = File(dir, "${System.currentTimeMillis()}_$safeName")
            try {
                outFile.writeBytes(bytes)
                outFile
            } catch (t: Throwable) {
                runCatching { outFile.delete() }
                throw t
            }
        }
        val uri = FileProvider.getUriForFile(context, "${BuildConfig.APPLICATION_ID}.fileprovider", file)
        withContext(Dispatchers.Main) {
            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
            val clip = ClipData.newUri(context.contentResolver, label, uri)
            if (sensitive && Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                clip.description.extras = PersistableBundle().apply {
                    putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true)
                }
            }
            cm.setPrimaryClip(clip)
        }
    }

    fun copyTextToClipboard(
        context: Context,
        label: String,
        text: String,
        sensitive: Boolean = false,
    ) {
        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
        val clip = ClipData.newPlainText(label, text)
        if (sensitive && Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            clip.description.extras = PersistableBundle().apply {
                putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true)
            }
        }
        cm.setPrimaryClip(clip)
    }

    suspend fun copyClipFileToClipboard(
        context: Context,
        api: MahpastesApiClient,
        clipId: Long,
        filename: String,
    ) {
        val file = downloadToSharedCache(context, api, clipId, filename)
        val uri = FileProvider.getUriForFile(context, "${BuildConfig.APPLICATION_ID}.fileprovider", file)
        withContext(Dispatchers.Main) {
            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
            val clip = ClipData.newUri(context.contentResolver, filename, uri)
            cm.setPrimaryClip(clip)
        }
    }

    suspend fun shareClipOut(
        context: Context,
        api: MahpastesApiClient,
        clipId: Long,
        filename: String,
        contentType: String,
        isText: Boolean,
        sizeBytes: Long,
    ) {
        val intent = if (isText && sizeBytes < MAX_CLIPBOARD_INLINE_BYTES) {
            val textResult = api.getClipText(clipId)
            if (textResult.validUtf8 && !textResult.tooLarge) {
                Intent(Intent.ACTION_SEND).apply {
                    type = "text/plain"
                    putExtra(Intent.EXTRA_TEXT, textResult.text)
                    if (filename.isNotBlank()) putExtra(Intent.EXTRA_SUBJECT, filename)
                }
            } else {
                val file = downloadToSharedCache(context, api, clipId, filename)
                val uri = FileProvider.getUriForFile(context, "${BuildConfig.APPLICATION_ID}.fileprovider", file)
                Intent(Intent.ACTION_SEND).apply {
                    type = contentType
                    putExtra(Intent.EXTRA_STREAM, uri)
                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                }
            }
        } else {
            val file = downloadToSharedCache(context, api, clipId, filename)
            val uri = FileProvider.getUriForFile(context, "${BuildConfig.APPLICATION_ID}.fileprovider", file)
            Intent(Intent.ACTION_SEND).apply {
                type = contentType
                putExtra(Intent.EXTRA_STREAM, uri)
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            }
        }
        withContext(Dispatchers.Main) {
            context.startActivity(Intent.createChooser(intent, "Share paste"))
        }
    }

    /**
     * Downloads a clip to the FileProvider cache and opens it in an external viewer
     * via `Intent.ACTION_VIEW` with temporary read permission.
     */
    suspend fun openClipExternally(
        context: Context,
        api: MahpastesApiClient,
        clipId: Long,
        filename: String,
        contentType: String,
    ) {
        val file = downloadToSharedCache(context, api, clipId, filename)
        val uri = FileProvider.getUriForFile(context, "${BuildConfig.APPLICATION_ID}.fileprovider", file)
        val viewIntent = Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, contentType.ifBlank { "*/*" })
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
        withContext(Dispatchers.Main) {
            try {
                context.startActivity(Intent.createChooser(viewIntent, "Open with"))
            } catch (_: ActivityNotFoundException) {
                throw IOException("No app installed to open $contentType")
            }
        }
    }

    /**
     * Exports a clip to the user's device storage (Pictures/Movies/Music/Downloads
     * via MediaStore on Android 10+, with zero storage permission required).
     * Returns a short human-readable destination label.
     */
    suspend fun saveClipToDevice(
        context: Context,
        api: MahpastesApiClient,
        clipId: Long,
        filename: String,
        contentType: String,
    ): String = withContext(Dispatchers.IO) {
        val safeName = sanitizeExportFilename(filename, contentType)
        val staged = downloadToSharedCache(context, api, clipId, safeName)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val mime = contentType.ifBlank { "application/octet-stream" }
            val (collection, relativeDir, label) = when {
                mime.startsWith("image/", ignoreCase = true) ->
                    Triple(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, "${Environment.DIRECTORY_PICTURES}/Mahpastes", "Pictures/Mahpastes")
                mime.startsWith("video/", ignoreCase = true) ->
                    Triple(MediaStore.Video.Media.EXTERNAL_CONTENT_URI, "${Environment.DIRECTORY_MOVIES}/Mahpastes", "Movies/Mahpastes")
                mime.startsWith("audio/", ignoreCase = true) ->
                    Triple(MediaStore.Audio.Media.EXTERNAL_CONTENT_URI, "${Environment.DIRECTORY_MUSIC}/Mahpastes", "Music/Mahpastes")
                else ->
                    Triple(MediaStore.Downloads.EXTERNAL_CONTENT_URI, "${Environment.DIRECTORY_DOWNLOADS}/Mahpastes", "Downloads/Mahpastes")
            }
            val resolver = context.contentResolver
            val values = ContentValues().apply {
                put(MediaStore.MediaColumns.DISPLAY_NAME, safeName)
                put(MediaStore.MediaColumns.MIME_TYPE, mime)
                put(MediaStore.MediaColumns.RELATIVE_PATH, relativeDir)
                put(MediaStore.MediaColumns.IS_PENDING, 1)
            }
            val targetUri = resolver.insert(collection, values)
                ?: throw IOException("Could not create destination file in $label")
            try {
                resolver.openOutputStream(targetUri)?.use { out ->
                    staged.inputStream().use { input ->
                        input.copyTo(out, bufferSize = 32 * 1024)
                    }
                } ?: throw IOException("Could not open destination stream")
                val doneValues = ContentValues().apply {
                    put(MediaStore.MediaColumns.IS_PENDING, 0)
                }
                val updated = resolver.update(targetUri, doneValues, null, null)
                if (updated != 1) {
                    throw IOException("Failed to publish saved file to $label")
                }
                label
            } catch (t: Throwable) {
                runCatching { resolver.delete(targetUri, null, null) }
                throw t
            }
        } else {
            val baseDir = context.getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS)
                ?: File(context.filesDir, "downloads")
            baseDir.mkdirs()
            val outFile = resolveUniqueFile(baseDir, safeName)
            staged.copyTo(outFile, overwrite = false)
            "Downloads (app folder)"
        }
    }

    internal fun resolveUniqueFile(dir: File, filename: String): File {
        var candidate = File(dir, filename)
        if (!candidate.exists()) return candidate
        val dot = filename.lastIndexOf('.')
        val stem = if (dot > 0) filename.substring(0, dot) else filename
        val ext = if (dot > 0) filename.substring(dot) else ""
        var counter = 2
        while (candidate.exists()) {
            candidate = File(dir, "${stem}_$counter$ext")
            counter++
        }
        return candidate
    }

    internal fun sanitizeExportFilename(filename: String, contentType: String): String {
        val cleaned = filename.trim().replace(Regex("[/\\\\:*?\"<>|]"), "_")
        if (cleaned.isNotBlank() && cleaned != "." && cleaned != "..") {
            return cleaned
        }
        return defaultFilenameForMime(contentType)
    }

    /**
     * Reads direct in-memory clipboard text only. Deliberately avoids
     * [ClipData.Item.coerceToText] on the UI thread, which can synchronously
     * open and stream provider-backed URIs.
     */
    fun readClipboardDirectText(context: Context): String? {
        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
        val clip = cm.primaryClip ?: return null
        if (clip.itemCount == 0) return null
        val item = clip.getItemAt(0)
        return item.text?.toString()?.takeIf { it.isNotEmpty() }
            ?: item.htmlText?.takeIf { it.isNotEmpty() }
    }

    fun readClipboardUri(context: Context): Uri? {
        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
        val clip = cm.primaryClip ?: return null
        if (clip.itemCount == 0) return null
        return clip.getItemAt(0).uri
    }

    /**
     * Queries display name, MIME type, and size from the content provider without
     * opening or buffering the file stream. Safe to call on [Dispatchers.IO].
     */
    fun queryMetadata(context: Context, uri: Uri, fallbackMime: String? = null): FileMetadata {
        val resolver = context.contentResolver
        val mime = runCatching { resolver.getType(uri) }.getOrNull()
            ?: fallbackMime
            ?: "application/octet-stream"
        var displayName: String? = null
        var size: Long? = null
        runCatching {
            resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)
                ?.use { cursor ->
                    if (cursor.moveToFirst()) {
                        val nameIdx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                        if (nameIdx >= 0 && !cursor.isNull(nameIdx)) {
                            displayName = cursor.getString(nameIdx)
                        }
                        val sizeIdx = cursor.getColumnIndex(OpenableColumns.SIZE)
                        if (sizeIdx >= 0 && !cursor.isNull(sizeIdx)) {
                            size = cursor.getLong(sizeIdx)
                        }
                    }
                }
        }
        return FileMetadata(
            filename = displayName?.takeIf { it.isNotBlank() } ?: defaultFilenameForMime(mime),
            contentType = mime,
            sizeBytes = size,
        )
    }

    /**
     * Stages [uri] to a bounded per-process temporary file, executes [block], and guarantees
     * deletion of the temp file within the same IO coroutine scope. Cancellation closes the
     * active provider stream so stalled cloud-backed content providers abort promptly.
     */
    suspend fun <T> withStagedUriFile(
        context: Context,
        uri: Uri,
        fallbackMime: String? = null,
        maxBytes: Long = MahpastesApiClient.MAX_UPLOAD_BYTES,
        stageTimeoutMs: Long = STAGING_TIMEOUT_MS,
        block: suspend (StagedUploadFile) -> T,
    ): T = withContext(Dispatchers.IO) {
        val processDir = File(File(context.cacheDir, UPLOAD_TMP_DIR), currentProcessTmpDirName).apply { mkdirs() }
        val tmpFile = File.createTempFile("upload_", ".bin", processDir)
        try {
            val staged = withTimeout(stageTimeoutMs) {
                val meta = queryMetadata(context, uri, fallbackMime)
                if (meta.sizeBytes != null && meta.sizeBytes > maxBytes) {
                    throw IOException("File exceeds ${maxBytes / (1024 * 1024)} MB limit")
                }
                val stream = try {
                    context.contentResolver.openInputStream(uri)
                } catch (se: SecurityException) {
                    throw IOException("Permission to read this file expired or was denied", se)
                } ?: throw IOException("Unable to open selected file")

                // Close the blocking InputStream immediately on coroutine cancellation or timeout
                // so a stalled cloud provider read unblocks right away.
                val cancelHandle = currentCoroutineContext().job.invokeOnCompletion { cause ->
                    if (cause != null) {
                        runCatching { stream.close() }
                    }
                }
                var total = 0L
                try {
                    stream.use { input ->
                        tmpFile.outputStream().use { output ->
                            val buf = ByteArray(32 * 1024)
                            while (true) {
                                currentCoroutineContext().ensureActive()
                                val n = input.read(buf)
                                if (n <= 0) break
                                total += n
                                if (total > maxBytes) {
                                    throw IOException("File exceeds ${maxBytes / (1024 * 1024)} MB limit")
                                }
                                output.write(buf, 0, n)
                            }
                        }
                    }
                } finally {
                    cancelHandle.dispose()
                }
                StagedUploadFile(
                    file = tmpFile,
                    filename = meta.filename,
                    contentType = meta.contentType,
                    sizeBytes = total,
                )
            }
            block(staged)
        } finally {
            withContext(NonCancellable) {
                runCatching { tmpFile.delete() }
            }
        }
    }

    /**
     * Deletes abandoned upload temp files/directories left behind by PRIOR processes.
     * Never touches [currentProcessTmpDirName], eliminating any race with cold-start shares.
     */
    fun pruneUploadTempDir(context: Context) {
        val tmpRoot = File(context.cacheDir, UPLOAD_TMP_DIR)
        if (!tmpRoot.isDirectory) return
        val activeDirName = currentProcessTmpDirName
        tmpRoot.listFiles()?.forEach { entry ->
            if (entry.name != activeDirName) {
                runCatching { entry.deleteRecursively() }
            }
        }
    }

    /**
     * Streams [uri] directly to a bounded temporary file using a 32 KB buffer so
     * large imports (up to 100 MB) never allocate multi-hundred-MB Java byte arrays.
     * Caller MUST delete [StagedUploadFile.file] after uploading.
     */
    @Throws(IOException::class)
    fun streamUriToTempFile(
        context: Context,
        uri: Uri,
        fallbackMime: String? = null,
        maxBytes: Long = MahpastesApiClient.MAX_UPLOAD_BYTES,
    ): StagedUploadFile {
        val meta = queryMetadata(context, uri, fallbackMime)
        if (meta.sizeBytes != null && meta.sizeBytes > maxBytes) {
            throw IOException("File exceeds ${maxBytes / (1024 * 1024)} MB limit")
        }
        val stream = try {
            context.contentResolver.openInputStream(uri)
        } catch (se: SecurityException) {
            throw IOException("Permission to read this file expired or was denied", se)
        } ?: throw IOException("Unable to open selected file")

        val tmpDir = File(context.cacheDir, UPLOAD_TMP_DIR).apply { mkdirs() }
        val tmpFile = File.createTempFile("upload_", ".bin", tmpDir)
        var total = 0L
        try {
            stream.use { input ->
                tmpFile.outputStream().use { output ->
                    val buf = ByteArray(32 * 1024)
                    while (true) {
                        val n = input.read(buf)
                        if (n <= 0) break
                        total += n
                        if (total > maxBytes) {
                            throw IOException("File exceeds ${maxBytes / (1024 * 1024)} MB limit")
                        }
                        output.write(buf, 0, n)
                    }
                }
            }
            return StagedUploadFile(
                file = tmpFile,
                filename = meta.filename,
                contentType = meta.contentType,
                sizeBytes = total,
            )
        } catch (t: Throwable) {
            runCatching { tmpFile.delete() }
            throw t
        }
    }

    suspend fun downloadToSharedCache(
        context: Context,
        api: MahpastesApiClient,
        clipId: Long,
        filename: String,
    ): File = withContext(Dispatchers.IO) {
        val dir = File(context.cacheDir, SHARED_CACHE_DIR).apply { mkdirs() }
        pruneSharedCache(dir)
        val safeName = filename.replace(Regex("[^A-Za-z0-9._-]"), "_").ifBlank { "clip.bin" }
        val outFile = File(dir, "${System.currentTimeMillis()}_$safeName")
        try {
            api.downloadClipToFile(clipId, outFile)
            pruneSharedCache(dir, preserve = outFile)
            outFile
        } catch (t: Throwable) {
            runCatching { outFile.delete() }
            throw t
        }
    }

    private fun pruneSharedCache(dir: File, preserve: File? = null) {
        val files = dir.listFiles()?.filter { it.isFile }?.sortedByDescending { it.lastModified() } ?: return
        val cutoff = System.currentTimeMillis() - SHARED_CACHE_MIN_AGE_MS
        var keptCount = 0
        var keptBytes = 0L
        for (f in files) {
            if (preserve != null && f.absolutePath == preserve.absolutePath) {
                keptCount++
                keptBytes += f.length()
                continue
            }
            val size = f.length()
            val overSoftCap = keptCount >= SHARED_CACHE_MAX_FILES || (keptBytes + size) > SHARED_CACHE_MAX_BYTES
            val overHardCap = (keptBytes + size) > SHARED_CACHE_HARD_MAX_BYTES
            if (overHardCap || (overSoftCap && f.lastModified() < cutoff)) {
                runCatching { f.delete() }
            } else {
                keptCount++
                keptBytes += size
            }
        }
    }

    private fun defaultFilenameForMime(mime: String): String {
        val ext = when (mime.lowercase()) {
            "image/png" -> "png"
            "image/jpeg" -> "jpg"
            "image/webp" -> "webp"
            "image/gif" -> "gif"
            "text/plain" -> "txt"
            "text/markdown" -> "md"
            "application/pdf" -> "pdf"
            else -> "bin"
        }
        return "paste_${System.currentTimeMillis()}.$ext"
    }
}
