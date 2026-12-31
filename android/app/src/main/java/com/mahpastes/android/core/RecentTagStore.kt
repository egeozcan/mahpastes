package com.mahpastes.android.core

import android.content.Context

/**
 * Stores recently used tag IDs (LRU order, newest first) so capture flows like
 * the share sheet can surface one-tap quick picks without ever auto-selecting
 * a synced tag behind the user's back.
 */
object RecentTagStore {
    private const val PREFS_NAME = "mahpastes_prefs"
    private const val KEY_RECENT_TAG_IDS = "recent_tag_ids"
    const val DEFAULT_MAX_RECENT = 5

    fun getRecentTagIds(context: Context): List<Long> {
        val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        val raw = prefs.getString(KEY_RECENT_TAG_IDS, "").orEmpty()
        return parseStoredIds(raw)
    }

    fun recordUsedTags(context: Context, tagIds: Collection<Long>, maxSize: Int = DEFAULT_MAX_RECENT) {
        if (tagIds.isEmpty()) return
        val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        val existing = parseStoredIds(prefs.getString(KEY_RECENT_TAG_IDS, "").orEmpty())
        val updated = mergeRecentTagIds(existing, tagIds, maxSize)
        prefs.edit().putString(KEY_RECENT_TAG_IDS, formatStoredIds(updated)).apply()
    }

    internal fun parseStoredIds(raw: String): List<Long> {
        if (raw.isBlank()) return emptyList()
        return raw.split(",")
            .mapNotNull { it.trim().toLongOrNull() }
            .filter { it > 0L }
            .distinct()
    }

    internal fun formatStoredIds(ids: List<Long>): String = ids.joinToString(",")

    internal fun mergeRecentTagIds(
        existing: List<Long>,
        newlyUsed: Collection<Long>,
        maxSize: Int = DEFAULT_MAX_RECENT,
    ): List<Long> {
        if (maxSize <= 0) return emptyList()
        val validNew = newlyUsed.filter { it > 0L }.distinct()
        if (validNew.isEmpty()) return existing.take(maxSize)
        val combined = LinkedHashSet<Long>(validNew.size + existing.size)
        combined.addAll(validNew)
        combined.addAll(existing.filter { it > 0L })
        return combined.take(maxSize)
    }
}
