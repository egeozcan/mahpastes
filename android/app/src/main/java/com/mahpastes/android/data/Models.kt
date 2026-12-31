package com.mahpastes.android.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class Tag(
    val id: Long,
    val name: String,
    val color: String = "#78716C",
    val count: Int = 0,
)

@Serializable
data class Clip(
    val id: Long,
    val filename: String = "",
    @SerialName("content_type") val contentType: String = "application/octet-stream",
    val size: Long = 0L,
    @SerialName("is_archived") val isArchived: Boolean = false,
    @SerialName("created_at") val createdAt: String = "",
    val preview: String = "",
    val tags: List<Tag> = emptyList(),
    @SerialName("content_hash") val contentHash: String = "",
    @SerialName("expires_at") val expiresAt: String? = null,
) {
    val isImage: Boolean
        get() = contentType.startsWith("image/", ignoreCase = true)

    val isText: Boolean
        get() = contentType.startsWith("text/", ignoreCase = true) ||
            contentType.equals("application/json", ignoreCase = true) ||
            contentType.equals("application/xml", ignoreCase = true) ||
            contentType.equals("application/javascript", ignoreCase = true) ||
            contentType.equals("application/x-yaml", ignoreCase = true) ||
            contentType.equals("application/yaml", ignoreCase = true)

    val isVideo: Boolean
        get() = contentType.startsWith("video/", ignoreCase = true)

    val isAudio: Boolean
        get() = contentType.startsWith("audio/", ignoreCase = true)

    val isPdf: Boolean
        get() = contentType.equals("application/pdf", ignoreCase = true) ||
            filename.endsWith(".pdf", ignoreCase = true)

    val isMarkdown: Boolean
        get() = contentType.contains("markdown", ignoreCase = true) ||
            filename.endsWith(".md", ignoreCase = true) ||
            filename.endsWith(".markdown", ignoreCase = true)

    val isCodeLike: Boolean
        get() {
            val ct = contentType.lowercase()
            if (ct.contains("json") || ct.contains("xml") || ct.contains("javascript") ||
                ct.contains("typescript") || ct.contains("markdown") || ct.contains("yaml") ||
                ct.contains("csv") || ct.contains("tsv") || ct.contains("html") ||
                ct.contains("css") || ct.contains("shell") || ct.contains("sql") ||
                ct.contains("code")
            ) {
                return true
            }
            val ext = filename.substringAfterLast('.', "").lowercase()
            return ext in CODE_EXTENSIONS
        }

    val fileExtensionBadge: String
        get() {
            val ext = filename.substringAfterLast('.', "").trim()
            if (ext.isNotEmpty() && ext.length <= 5 && ext != filename) {
                return ext.uppercase()
            }
            val sub = contentType.substringAfter('/', "").substringBefore(';').trim()
            return when {
                sub.equals("pdf", ignoreCase = true) -> "PDF"
                sub.contains("zip", ignoreCase = true) -> "ZIP"
                sub.equals("octet-stream", ignoreCase = true) -> "BIN"
                sub.isNotEmpty() -> sub.take(5).uppercase()
                else -> "FILE"
            }
        }

    val hasExplicitFilename: Boolean
        get() = filename.isNotBlank()

    val displayName: String
        get() = filename.ifBlank {
            when {
                isImage -> "Image #$id"
                isText -> preview.lineSequence().firstOrNull()?.trim()?.take(48)?.ifBlank { null } ?: "Paste #$id"
                else -> "Clip #$id"
            }
        }

    companion object {
        private val CODE_EXTENSIONS = setOf(
            "json", "xml", "js", "mjs", "cjs", "ts", "tsx", "jsx", "md", "markdown",
            "yml", "yaml", "toml", "ini", "csv", "tsv", "html", "htm", "css", "scss",
            "sh", "bash", "zsh", "py", "go", "kt", "kts", "java", "rs", "c", "h", "cpp",
            "sql", "log", "env", "conf", "cfg", "diff", "patch",
        )
    }
}

@Serializable
data class ClipListResponse(
    val clips: List<Clip> = emptyList(),
    val total: Int = 0,
    val limit: Int = 50,
    val offset: Int = 0,
)

@Serializable
data class ClipTextApiResponse(
    val id: Long = 0L,
    val filename: String = "",
    @SerialName("content_type") val contentType: String = "text/plain",
    val data: String = "",
    @SerialName("valid_utf8") val validUtf8: Boolean = true,
    @SerialName("data_encoding") val dataEncoding: String = "base64",
    val size: Int = 0,
    @SerialName("content_hash") val contentHash: String = "",
    @SerialName("too_large") val tooLarge: Boolean = false,
)

data class ClipTextResult(
    val text: String,
    val validUtf8: Boolean,
    val tooLarge: Boolean,
    val size: Int,
    val contentHash: String,
    val filename: String,
    val contentType: String,
) {
    val isEditable: Boolean
        get() = validUtf8 && !tooLarge
}

data class UploadClipResult(
    val clip: Clip,
    val created: Boolean,
    val appliedTagIds: List<Long> = emptyList(),
    val skippedTagIds: List<Long> = emptyList(),
    val failedTagIds: List<Long> = emptyList(),
    val taggingErrors: List<String> = emptyList(),
)

@Serializable
data class ShareInfo(
    val id: Long,
    @SerialName("tag_id") val tagId: Long,
    @SerialName("tag_name") val tagName: String,
    @SerialName("share_string") val shareString: String = "",
    val status: String = "active",
    val followers: Int = 0,
    @SerialName("clips_pushed") val clipsPushed: Long = 0L,
    @SerialName("last_seq") val lastSeq: Long = 0L,
    @SerialName("created_at") val createdAt: Long = 0L,
)

@Serializable
data class FollowInfo(
    val id: Long,
    @SerialName("remote_peer_id") val remotePeerId: String = "",
    @SerialName("local_tag_id") val localTagId: Long = 0L,
    @SerialName("local_tag_name") val localTagName: String = "",
    val status: String = "offline",
    val paused: Boolean = false,
    @SerialName("clips_received") val clipsReceived: Long = 0L,
    @SerialName("last_seq") val lastSeq: Long = 0L,
    @SerialName("last_seen_at") val lastSeenAt: Long? = null,
    @SerialName("created_at") val createdAt: Long = 0L,
)

@Serializable
data class SyncInfo(
    val id: Long,
    @SerialName("local_tag_id") val localTagId: Long = 0L,
    @SerialName("local_tag_name") val localTagName: String = "",
    @SerialName("invite_string") val inviteString: String = "",
    val status: String = "waiting",
    val paused: Boolean = false,
    @SerialName("online_peers") val onlinePeers: Int = 0,
    @SerialName("known_peers") val knownPeers: Int = 0,
    @SerialName("clip_count") val clipCount: Long = 0L,
    @SerialName("last_synced_at") val lastSyncedAt: Long? = null,
    @SerialName("created_at") val createdAt: Long = 0L,
)

@Serializable
data class ShareStatus(
    val shares: List<ShareInfo> = emptyList(),
    val follows: List<FollowInfo> = emptyList(),
    val syncs: List<SyncInfo> = emptyList(),
) {
    val hasActiveBackgroundWork: Boolean
        get() = syncs.any { !it.paused } ||
            shares.any { it.status == "active" } ||
            follows.any { !it.paused }
}

@Serializable
data class ShareLogEntry(
    val timestamp: Long = 0L,
    val level: String = "info",
    val scope: String = "system",
    @SerialName("follow_id") val followId: Long = 0L,
    @SerialName("publication_id") val publicationId: Long = 0L,
    @SerialName("sync_id") val syncId: Long = 0L,
    val message: String = "",
)

@Serializable
data class ApiErrorBody(
    val error: String = "",
)

@Serializable
data class NativeStartResponse(
    val port: Int = 0,
    val token: String = "",
    @SerialName("peer_id") val peerId: String = "",
    @SerialName("data_dir") val dataDir: String = "",
    @SerialName("p2p_enabled") val p2pEnabled: Boolean = false,
    val error: String? = null,
)
