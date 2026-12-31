package com.mahpastes.android.data

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SyncStatusQuickPasteSafetyTest {
    private val localTag = Tag(id = 1, name = "local")
    private val activeSyncRoot = Tag(id = 2, name = "work")
    private val activeSyncChild = Tag(id = 3, name = "work/notes")
    private val pausedSyncRoot = Tag(id = 4, name = "personal")
    private val pausedSyncChild = Tag(id = 5, name = "personal/receipts")
    private val publishedTag = Tag(id = 6, name = "public")
    private val allTags = listOf(localTag, activeSyncRoot, activeSyncChild, pausedSyncRoot, pausedSyncChild, publishedTag)

    private val shareStatus = ShareStatus(
        syncs = listOf(
            SyncInfo(id = 10, localTagId = 2, localTagName = "work", status = "online", paused = false),
            SyncInfo(id = 11, localTagId = 4, localTagName = "personal", status = "paused", paused = true),
        ),
        shares = listOf(
            ShareInfo(id = 20, tagId = 6, tagName = "public", status = "active"),
        ),
    )

    @Test
    fun treatsActivePausedPublishedAndUnknownTagsAsSyncedForQuickPasteSafety() {
        // Active sync + subtag
        assertTrue(SyncStatusHelper.isSharedOrSyncedTag(activeSyncRoot.id, allTags, shareStatus, shareStatusLoaded = true))
        assertTrue(SyncStatusHelper.isSharedOrSyncedTag(activeSyncChild.id, allTags, shareStatus, shareStatusLoaded = true))

        // Paused sync + subtag MUST still be treated as synced so clipboard is never silently queued
        assertTrue(SyncStatusHelper.isSharedOrSyncedTag(pausedSyncRoot.id, allTags, shareStatus, shareStatusLoaded = true))
        assertTrue(SyncStatusHelper.isSharedOrSyncedTag(pausedSyncChild.id, allTags, shareStatus, shareStatusLoaded = true))

        // Active broadcast share
        assertTrue(SyncStatusHelper.isSharedOrSyncedTag(publishedTag.id, allTags, shareStatus, shareStatusLoaded = true))

        // Local-only tag is safe ONLY once share status has loaded AND P2P is initialized
        assertFalse(
            SyncStatusHelper.isSharedOrSyncedTag(
                localTag.id, allTags, shareStatus, shareStatusLoaded = true, p2pEnabled = true
            )
        )

        // When P2P failed to initialize (p2pEnabled = false), /api/v1/share returns empty arrays;
        // every tag MUST be treated as unsafe so clipboard is never silently queued for later sync
        assertTrue(
            SyncStatusHelper.isSharedOrSyncedTag(
                localTag.id, allTags, ShareStatus(), shareStatusLoaded = true, p2pEnabled = false
            )
        )

        // Before share status loads (or after a refresh error), any selected tag is unsafe
        assertTrue(
            SyncStatusHelper.isSharedOrSyncedTag(
                localTag.id, allTags, ShareStatus(), shareStatusLoaded = false, p2pEnabled = true
            )
        )

        // Unknown tag ID not present in tag list is treated conservatively as unsafe
        assertTrue(SyncStatusHelper.isSharedOrSyncedTag(999L, allTags, shareStatus, shareStatusLoaded = true))

        // Null tag (no filter) is always local-only
        assertFalse(SyncStatusHelper.isSharedOrSyncedTag(null, allTags, ShareStatus(), shareStatusLoaded = false))
    }
}
