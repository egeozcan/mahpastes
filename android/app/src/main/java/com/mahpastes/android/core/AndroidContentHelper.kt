package com.mahpastes.android.core

import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.PersistableBundle
import android.provider.OpenableColumns
import androidx.core.content.FileProvider
import com.mahpastes.android.BuildConfig
import com.mahpastes.android.data.MahpastesApiClient
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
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

    private suspend fun downloadToSharedCache(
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
