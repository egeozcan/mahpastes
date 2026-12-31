package com.mahpastes.android.data

import java.time.Instant
import java.util.Base64
import java.util.Locale
import kotlin.math.abs

enum class InviteMode {
    SYNC,
    SHARE,
}

sealed class InviteErrorKind {
    data class Self(val message: String) : InviteErrorKind()
    data class Invalid(val message: String) : InviteErrorKind()
    data class Unreachable(val message: String) : InviteErrorKind()
    data class Generic(val message: String) : InviteErrorKind()
}

data class TagTreeNode(
    val tag: Tag,
    val depth: Int,
    val leafName: String,
    val rootName: String,
    val descendantCount: Int = 0,
)

enum class AggregateSyncKind {
    IDLE,
    OFFLINE_LOCAL_ONLY,
    SYNCING,
    SYNCED_ONLINE,
    WAITING_FOR_PEERS,
    PAUSED,
}

data class AggregateSyncState(
    val kind: AggregateSyncKind,
    val label: String,
)

enum class SaveDestinationKind {
    LOCAL_ONLY,
    TWO_WAY_SYNC,
    SYNC_PAUSED,
    BROADCAST,
}

data class SaveDestination(
    val kind: SaveDestinationKind,
    val message: String,
)

object InviteLinkParser {
    private const val SHARE_PREFIX = "mp-share:v1:"
    private const val SYNC_PREFIX = "mp-sync:v1:"
    private val BASE64_URL_REGEX = Regex("^[A-Za-z0-9_-]+$")

    /**
     * Detects whether [raw] is a valid `mp-sync:v1:...` or `mp-share:v1:...` capability string.
     */
    fun detectMode(raw: String): InviteMode? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return null
        if (trimmed.startsWith(SYNC_PREFIX)) {
            val payload = trimmed.removePrefix(SYNC_PREFIX)
            return if (payload.isNotEmpty() && BASE64_URL_REGEX.matches(payload)) InviteMode.SYNC else null
        }
        if (trimmed.startsWith(SHARE_PREFIX)) {
            val payload = trimmed.removePrefix(SHARE_PREFIX)
            return if (payload.isNotEmpty() && BASE64_URL_REGEX.matches(payload)) InviteMode.SHARE else null
        }
        return null
    }

    /**
     * Extracts optional CBOR integer key `3` (sender tag hint) from an `mp-sync:v1:` or
     * `mp-share:v1:` payload. Returns null if absent, malformed, or not a valid tag name.
     */
    fun extractTagHint(raw: String): String? {
        val trimmed = raw.trim()
        val encoded = when {
            trimmed.startsWith(SYNC_PREFIX) -> trimmed.removePrefix(SYNC_PREFIX)
            trimmed.startsWith(SHARE_PREFIX) -> trimmed.removePrefix(SHARE_PREFIX)
            else -> return null
        }
        if (encoded.isEmpty() || !BASE64_URL_REGEX.matches(encoded)) return null
        val bytes = runCatching { Base64.getUrlDecoder().decode(encoded) }.getOrNull() ?: return null
        val reader = MiniCborReader(bytes)
        val hint = runCatching { reader.readMapStringField(targetKey = 3L) }.getOrNull()?.trim() ?: return null
        return hint.takeIf { isValidTagName(it) }
    }

    /**
     * Maps raw backend errors into user-friendly categories matching desktop share.js.
     */
    fun classifyError(rawMessage: String?): InviteErrorKind {
        val msg = rawMessage.orEmpty().trim()
        val lower = msg.lowercase()
        return when {
            lower.contains("cannot follow your own share") || lower.contains("can't join yourself") ->
                InviteErrorKind.Self("This is your own link — you can't connect to yourself.")
            lower.contains("invalid share string") || lower.contains("invalid sync invite") || lower.contains("peer id") ->
                InviteErrorKind.Invalid("Not a valid share or sync link.")
            lower.contains("already syncing this group") ->
                InviteErrorKind.Generic(msg)
            lower.contains("initial dial") || lower.contains("dht find peer") ||
                lower.contains("dial") || lower.contains("connect") ->
                InviteErrorKind.Unreachable("Can't reach that peer right now. They may be offline or on a different network.")
            else ->
                InviteErrorKind.Generic(msg.ifBlank { "Unknown error" })
        }
    }

    /**
     * Validates a Mahpastes tag path (e.g. `work` or `work/notes`).
     */
    fun isValidTagName(raw: String): Boolean {
        val trimmed = raw.trim()
        if (trimmed.isEmpty() || trimmed.length > 50) return false
        val segments = trimmed.split("/")
        return segments.all { seg ->
            seg.isNotEmpty() && seg.trim() == seg && seg != "_api"
        }
    }

    /**
     * Picks a non-conflicting default local root tag name for joining a sync/follow.
     */
    fun suggestDefaultLocalTag(existingTags: List<Tag>, base: String = "synced"): String {
        val names = existingTags.map { it.name.lowercase() }.toSet()
        if (base.lowercase() !in names) return base
        var idx = 2
        while ("$base-$idx".lowercase() in names) {
            idx++
        }
        return "$base-$idx"
    }
}

private class MiniCborReader(private val data: ByteArray) {
    private var pos = 0

    fun readMapStringField(targetKey: Long): String? {
        if (pos >= data.size) return null
        val header = data[pos++].toInt() and 0xFF
        val major = header ushr 5
        val ai = header and 0x1F
        if (major != 5) return null
        val count = if (ai == 31) Int.MAX_VALUE else readLength(ai).toInt()
        var i = 0
        while (i < count && pos < data.size) {
            if (ai == 31 && (data[pos].toInt() and 0xFF) == 0xFF) {
                pos++
                break
            }
            val keyHeader = data[pos].toInt() and 0xFF
            val keyMajor = keyHeader ushr 5
            if (keyMajor == 0) {
                pos++
                val key = readLength(keyHeader and 0x1F)
                if (key == targetKey) {
                    val valHeader = data[pos].toInt() and 0xFF
                    if ((valHeader ushr 5) == 3) {
                        pos++
                        val len = readLength(valHeader and 0x1F).toInt()
                        if (len < 0 || pos + len > data.size) return null
                        val out = String(data, pos, len, Charsets.UTF_8)
                        pos += len
                        return out
                    }
                    skipValue()
                } else {
                    skipValue()
                }
            } else {
                skipValue()
                skipValue()
            }
            i++
        }
        return null
    }

    private fun readLength(ai: Int): Long {
        return when {
            ai < 24 -> ai.toLong()
            ai == 24 -> (data[pos++].toInt() and 0xFF).toLong()
            ai == 25 -> {
                val v = ((data[pos].toInt() and 0xFF) shl 8) or (data[pos + 1].toInt() and 0xFF)
                pos += 2
                v.toLong()
            }
            ai == 26 -> {
                val v = ((data[pos].toLong() and 0xFF) shl 24) or
                    ((data[pos + 1].toLong() and 0xFF) shl 16) or
                    ((data[pos + 2].toLong() and 0xFF) shl 8) or
                    (data[pos + 3].toLong() and 0xFF)
                pos += 4
                v
            }
            ai == 27 -> {
                var v = 0L
                repeat(8) {
                    v = (v shl 8) or (data[pos++].toLong() and 0xFF)
                }
                v
            }
            else -> throw IllegalArgumentException("Unsupported CBOR additional info: $ai")
        }
    }

    private fun skipValue() {
        if (pos >= data.size) throw IllegalArgumentException("Unexpected EOF")
        val header = data[pos++].toInt() and 0xFF
        val major = header ushr 5
        val ai = header and 0x1F
        when (major) {
            0, 1 -> readLength(ai)
            2, 3 -> {
                if (ai == 31) {
                    while (pos < data.size && (data[pos].toInt() and 0xFF) != 0xFF) {
                        skipValue()
                    }
                    if (pos < data.size) pos++
                } else {
                    val len = readLength(ai).toInt()
                    if (len < 0 || pos + len > data.size) throw IllegalArgumentException("Truncated CBOR bytes")
                    pos += len
                }
            }
            4 -> {
                if (ai == 31) {
                    while (pos < data.size && (data[pos].toInt() and 0xFF) != 0xFF) {
                        skipValue()
                    }
                    if (pos < data.size) pos++
                } else {
                    val count = readLength(ai).toInt()
                    repeat(count) { skipValue() }
                }
            }
            5 -> {
                if (ai == 31) {
                    while (pos < data.size && (data[pos].toInt() and 0xFF) != 0xFF) {
                        skipValue()
                        skipValue()
                    }
                    if (pos < data.size) pos++
                } else {
                    val count = readLength(ai).toInt()
                    repeat(count) {
                        skipValue()
                        skipValue()
                    }
                }
            }
            6 -> {
                readLength(ai)
                skipValue()
            }
            7 -> {
                when {
                    ai < 24 -> Unit
                    ai == 24 -> pos += 1
                    ai == 25 -> pos += 2
                    ai == 26 -> pos += 4
                    ai == 27 -> pos += 8
                    else -> throw IllegalArgumentException("Unsupported CBOR simple/float: $ai")
                }
            }
        }
    }
}

object TagTreeHelper {
    fun rootSegment(tagName: String): String = tagName.substringBefore('/').trim()

    fun leafSegment(tagName: String): String = tagName.substringAfterLast('/').trim()

    fun depthOf(tagName: String): Int = tagName.count { it == '/' }

    /**
     * Sorts tags into hierarchical tree order (parents before children, alphabetical per segment)
     * and computes indentation depth + descendant count.
     */
    fun buildTreeNodes(tags: List<Tag>): List<TagTreeNode> {
        val sorted = tags.sortedWith { a, b ->
            val segsA = a.name.split("/")
            val segsB = b.name.split("/")
            val minLen = minOf(segsA.size, segsB.size)
            for (i in 0 until minLen) {
                val cmp = segsA[i].compareTo(segsB[i], ignoreCase = true)
                if (cmp != 0) return@sortedWith cmp
            }
            segsA.size.compareTo(segsB.size)
        }
        return sorted.map { tag ->
            val prefix = "${tag.name}/"
            val descendants = sorted.count { other -> other.id != tag.id && other.name.startsWith(prefix) }
            TagTreeNode(
                tag = tag,
                depth = depthOf(tag.name),
                leafName = leafSegment(tag.name),
                rootName = rootSegment(tag.name),
                descendantCount = descendants,
            )
        }
    }

    /**
     * Returns only tags that are eligible to start a new two-way sync or share (not already bound
     * to a sync root, subtag of a sync root, ancestor of a sync root, active share, or follow).
     */
    fun filterEligibleSyncTags(tags: List<Tag>, shareStatus: ShareStatus): List<Tag> {
        val syncRoots = shareStatus.syncs.map { it.localTagName }.filter { it.isNotBlank() }
        val pubTagIds = shareStatus.shares.map { it.tagId }.toSet()
        val pubTagNames = shareStatus.shares.map { it.tagName }.filter { it.isNotBlank() }
        val followTagIds = shareStatus.follows.map { it.localTagId }.toSet()
        val followTagNames = shareStatus.follows.map { it.localTagName }.filter { it.isNotBlank() }

        return buildTreeNodes(tags).map { it.tag }.filter { tag ->
            val overlapsSync = syncRoots.any { root ->
                tag.name == root || tag.name.startsWith("$root/") || root.startsWith("${tag.name}/")
            }
            val overlapsPub = tag.id in pubTagIds || pubTagNames.any { pub ->
                tag.name == pub || tag.name.startsWith("$pub/") || pub.startsWith("${tag.name}/")
            }
            val overlapsFollow = tag.id in followTagIds || followTagNames.any { fol ->
                tag.name == fol || tag.name.startsWith("$fol/") || fol.startsWith("${tag.name}/")
            }
            !overlapsSync && !overlapsPub && !overlapsFollow
        }
    }

    /**
     * Enforces Mahpastes's one-tag-per-root-tree invariant when toggling a tag in UI:
     * selecting `work/b` replaces any previously selected tag under `work` (such as `work` or `work/a`).
     */
    fun toggleTagRespectingTree(selectedIds: Set<Long>, toggledId: Long, allTags: List<Tag>): Set<Long> {
        if (toggledId in selectedIds) {
            return selectedIds - toggledId
        }
        val byId = allTags.associateBy { it.id }
        val targetRoot = byId[toggledId]?.let { rootSegment(it.name) } ?: return selectedIds + toggledId
        val filtered = selectedIds.filterTo(mutableSetOf()) { id ->
            val existing = byId[id] ?: return@filterTo true
            rootSegment(existing.name) != targetRoot
        }
        filtered.add(toggledId)
        return filtered
    }

    /**
     * Deduplicates requested tags so at most one tag per root tree is applied (last wins).
     */
    fun deduplicateByRootTree(tagIds: List<Long>, allTags: List<Tag>): List<Long> {
        if (tagIds.size <= 1 || allTags.isEmpty()) return tagIds.distinct()
        val byId = allTags.associateBy { it.id }
        val byRoot = LinkedHashMap<String, Long>()
        for (id in tagIds) {
            val tag = byId[id]
            val key = if (tag != null) "root:${rootSegment(tag.name)}" else "id:$id"
            byRoot[key] = id
        }
        return byRoot.values.toList()
    }
}

object SyncStatusHelper {
    fun activeSyncedTagIds(tags: List<Tag>, shareStatus: ShareStatus): Set<Long> {
        val activeRoots = shareStatus.syncs
            .filter { !it.paused && it.status != "paused" }
            .map { it.localTagName }
            .filter { it.isNotBlank() }
        if (activeRoots.isEmpty()) return emptySet()
        return tags.filter { tag ->
            activeRoots.any { root -> tag.name == root || tag.name.startsWith("$root/") }
        }.map { it.id }.toSet()
    }

    fun pausedSyncedTagIds(tags: List<Tag>, shareStatus: ShareStatus): Set<Long> {
        val pausedRoots = shareStatus.syncs
            .filter { it.paused || it.status == "paused" }
            .map { it.localTagName }
            .filter { it.isNotBlank() }
        if (pausedRoots.isEmpty()) return emptySet()
        return tags.filter { tag ->
            pausedRoots.any { root -> tag.name == root || tag.name.startsWith("$root/") }
        }.map { it.id }.toSet()
    }

    fun activePublishedTagIds(tags: List<Tag>, shareStatus: ShareStatus): Set<Long> {
        val pubNames = shareStatus.shares
            .filter { it.status == "active" }
            .map { it.tagName }
            .filter { it.isNotBlank() }
        if (pubNames.isEmpty()) return emptySet()
        return tags.filter { tag ->
            pubNames.any { root -> tag.name == root || tag.name.startsWith("$root/") }
        }.map { it.id }.toSet()
    }

    fun aggregateState(shareStatus: ShareStatus, p2pEnabled: Boolean): AggregateSyncState {
        if (!p2pEnabled) {
            return AggregateSyncState(AggregateSyncKind.OFFLINE_LOCAL_ONLY, "Sync offline (local-only)")
        }
        val syncs = shareStatus.syncs
        val shares = shareStatus.shares
        val follows = shareStatus.follows
        if (syncs.isEmpty() && shares.isEmpty() && follows.isEmpty()) {
            return AggregateSyncState(AggregateSyncKind.IDLE, "")
        }
        if (syncs.any { !it.paused && it.status == "syncing" }) {
            return AggregateSyncState(AggregateSyncKind.SYNCING, "Syncing…")
        }
        val onlineSyncPeers = syncs.filter { !it.paused }.sumOf { it.onlinePeers }
        val connectedFollows = follows.count { !it.paused && (it.status == "connected" || it.status == "connected_relayed") }
        val activePubFollowers = shares.filter { it.status == "active" }.sumOf { it.followers }
        val totalOnline = onlineSyncPeers + connectedFollows + activePubFollowers
        if (totalOnline > 0) {
            val label = if (onlineSyncPeers > 0) {
                "Synced · $onlineSyncPeers peer${if (onlineSyncPeers == 1) "" else "s"} online"
            } else {
                "Connected · $totalOnline active"
            }
            return AggregateSyncState(AggregateSyncKind.SYNCED_ONLINE, label)
        }
        val hasUnpaused = syncs.any { !it.paused } || shares.any { it.status == "active" } || follows.any { !it.paused }
        if (hasUnpaused) {
            return AggregateSyncState(AggregateSyncKind.WAITING_FOR_PEERS, "Waiting for peers")
        }
        return AggregateSyncState(AggregateSyncKind.PAUSED, "Sync paused")
    }

    fun findSyncForTag(tagName: String, shareStatus: ShareStatus): SyncInfo? {
        return shareStatus.syncs.firstOrNull { sync ->
            sync.localTagName.isNotBlank() &&
                (tagName == sync.localTagName || tagName.startsWith("${sync.localTagName}/"))
        }
    }

    fun findShareForTag(tagName: String, shareStatus: ShareStatus): ShareInfo? {
        return shareStatus.shares.firstOrNull { pub ->
            pub.status == "active" && pub.tagName.isNotBlank() &&
                (tagName == pub.tagName || tagName.startsWith("${pub.tagName}/"))
        }
    }

    /**
     * Returns true if attaching [tagId] could synchronize or broadcast the clip
     * (including paused syncs, which queue clips until resumed), OR if authoritative
     * sync status is unavailable ([shareStatusLoaded] == false or [p2pEnabled] == false).
     */
    fun isSharedOrSyncedTag(
        tagId: Long?,
        tags: List<Tag>,
        shareStatus: ShareStatus,
        shareStatusLoaded: Boolean = true,
        p2pEnabled: Boolean = true,
    ): Boolean {
        if (tagId == null) return false
        if (!shareStatusLoaded || !p2pEnabled) return true
        val tag = tags.firstOrNull { it.id == tagId } ?: return true
        if (findSyncForTag(tag.name, shareStatus) != null) return true
        return findShareForTag(tag.name, shareStatus) != null
    }

    fun describeSaveDestination(selectedTagIds: Set<Long>, tags: List<Tag>, shareStatus: ShareStatus): SaveDestination {
        if (selectedTagIds.isEmpty()) {
            return SaveDestination(SaveDestinationKind.LOCAL_ONLY, "Local only — stays on this device")
        }
        val selectedTags = tags.filter { it.id in selectedTagIds }
        val activeSyncs = selectedTags.mapNotNull { findSyncForTag(it.name, shareStatus) }
            .filter { !it.paused && it.status != "paused" }
            .distinctBy { it.id }
        if (activeSyncs.isNotEmpty()) {
            val names = activeSyncs.joinToString(", ") { it.localTagName }
            return SaveDestination(SaveDestinationKind.TWO_WAY_SYNC, "Will two-way sync via $names")
        }
        val activePubs = selectedTags.mapNotNull { findShareForTag(it.name, shareStatus) }.distinctBy { it.id }
        if (activePubs.isNotEmpty()) {
            val followers = activePubs.sumOf { it.followers }
            val names = activePubs.joinToString(", ") { it.tagName }
            val suffix = if (followers > 0) " ($followers follower${if (followers == 1) "" else "s"})" else ""
            return SaveDestination(SaveDestinationKind.BROADCAST, "Will broadcast via $names$suffix")
        }
        val pausedSyncs = selectedTags.mapNotNull { findSyncForTag(it.name, shareStatus) }
            .filter { it.paused || it.status == "paused" }
            .distinctBy { it.id }
        if (pausedSyncs.isNotEmpty()) {
            val names = pausedSyncs.joinToString(", ") { it.localTagName }
            return SaveDestination(SaveDestinationKind.SYNC_PAUSED, "Sync paused ($names) — queued until resumed")
        }
        return SaveDestination(SaveDestinationKind.LOCAL_ONLY, "Local only — stays on this device")
    }
}

object FormatUtils {
    fun formatFileSize(bytes: Long, locale: Locale = Locale.US): String {
        if (bytes < 1024L) return "$bytes B"
        val kb = bytes / 1024.0
        if (kb < 1024.0) return String.format(locale, "%.1f KB", kb)
        val mb = kb / 1024.0
        if (mb < 1024.0) return String.format(locale, "%.1f MB", mb)
        return String.format(locale, "%.2f GB", mb / 1024.0)
    }

    fun formatRelativeUnixSeconds(unixSec: Long, nowSec: Long = Instant.now().epochSecond): String {
        if (unixSec <= 0L) return "just now"
        val diff = (nowSec - unixSec).coerceAtLeast(0L)
        return when {
            diff < 60L -> "${diff}s ago"
            diff < 3600L -> "${diff / 60L}m ago"
            diff < 86400L -> "${diff / 3600L}h ago"
            else -> "${diff / 86400L}d ago"
        }
    }

    fun formatRelativeIso(iso: String, nowSec: Long = Instant.now().epochSecond): String {
        if (iso.isBlank()) return ""
        val parsed = runCatching { Instant.parse(iso).epochSecond }.getOrNull()
            ?: runCatching {
                Instant.parse(iso.replace(" ", "T") + if (iso.endsWith("Z")) "" else "Z").epochSecond
            }.getOrNull()
            ?: return iso.take(10)
        val diff = abs(nowSec - parsed)
        return when {
            diff < 60L -> "just now"
            diff < 3600L -> "${diff / 60L}m ago"
            diff < 86400L -> "${diff / 3600L}h ago"
            else -> "${diff / 86400L}d ago"
        }
    }

    fun formatExpiryRelative(iso: String?, nowSec: Long = Instant.now().epochSecond): String? {
        if (iso.isNullOrBlank()) return null
        val parsed = runCatching { Instant.parse(iso).epochSecond }.getOrNull()
            ?: runCatching {
                Instant.parse(iso.replace(" ", "T") + if (iso.endsWith("Z")) "" else "Z").epochSecond
            }.getOrNull()
            ?: return "Expires soon"
        val diff = parsed - nowSec
        return when {
            diff <= 0L -> "Expiring"
            diff < 60L -> "<1m left"
            diff < 3600L -> "${diff / 60L}m left"
            diff < 86400L -> "${diff / 3600L}h left"
            else -> "${diff / 86400L}d left"
        }
    }
}
