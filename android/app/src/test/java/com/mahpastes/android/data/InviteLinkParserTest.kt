package com.mahpastes.android.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Locale

class InviteLinkParserTest {
    @Test
    fun detectsSyncAndShareLinks() {
        assertEquals(InviteMode.SYNC, InviteLinkParser.detectMode("mp-sync:v1:oQFhgVggABC_123-xyz"))
        assertEquals(InviteMode.SYNC, InviteLinkParser.detectMode("  mp-sync:v1:oQFhgVggABC_123-xyz \n"))
        assertEquals(InviteMode.SHARE, InviteLinkParser.detectMode("mp-share:v1:AAABBBCCC_123-456"))
    }

    @Test
    fun rejectsMalformedLinks() {
        assertNull(InviteLinkParser.detectMode(""))
        assertNull(InviteLinkParser.detectMode("   "))
        assertNull(InviteLinkParser.detectMode("https://example.com"))
        assertNull(InviteLinkParser.detectMode("mp-sync:v1:"))
        assertNull(InviteLinkParser.detectMode("mp-sync:v1:not valid!@#"))
        assertNull(InviteLinkParser.detectMode("mp-share:v1:bad+chars="))
    }

    @Test
    fun classifiesBackendErrors() {
        assertTrue(InviteLinkParser.classifyError("can't join yourself") is InviteErrorKind.Self)
        assertTrue(InviteLinkParser.classifyError("cannot follow your own share") is InviteErrorKind.Self)
        assertTrue(InviteLinkParser.classifyError("invalid sync invite: bad cbor") is InviteErrorKind.Invalid)
        assertTrue(InviteLinkParser.classifyError("initial dial failed: timeout") is InviteErrorKind.Unreachable)
        val dup = InviteLinkParser.classifyError("already syncing this group under work")
        assertTrue(dup is InviteErrorKind.Generic)
        assertEquals("already syncing this group under work", (dup as InviteErrorKind.Generic).message)
    }

    @Test
    fun validatesTagNames() {
        assertTrue(InviteLinkParser.isValidTagName("work"))
        assertTrue(InviteLinkParser.isValidTagName("work/notes/q1"))
        assertFalse(InviteLinkParser.isValidTagName(""))
        assertFalse(InviteLinkParser.isValidTagName("   "))
        assertFalse(InviteLinkParser.isValidTagName("work//notes"))
        assertFalse(InviteLinkParser.isValidTagName("/leading"))
        assertFalse(InviteLinkParser.isValidTagName("trailing/"))
        assertFalse(InviteLinkParser.isValidTagName("_api"))
        assertFalse(InviteLinkParser.isValidTagName("work/_api"))
        assertFalse(InviteLinkParser.isValidTagName("a".repeat(51)))
    }

    @Test
    fun suggestsNonConflictingDefaultLocalTag() {
        assertEquals("synced", InviteLinkParser.suggestDefaultLocalTag(emptyList()))
        assertEquals(
            "synced-2",
            InviteLinkParser.suggestDefaultLocalTag(listOf(Tag(1, "synced")))
        )
        assertEquals(
            "synced-3",
            InviteLinkParser.suggestDefaultLocalTag(listOf(Tag(1, "synced"), Tag(2, "synced-2")))
        )
    }

    @Test
    fun enforcesSingleTagPerRootTree() {
        val tags = listOf(
            Tag(1, "work"),
            Tag(2, "work/a"),
            Tag(3, "work/b"),
            Tag(4, "personal"),
        )
        var sel = TagTreeHelper.toggleTagRespectingTree(emptySet(), 2L, tags)
        assertEquals(setOf(2L), sel)
        sel = TagTreeHelper.toggleTagRespectingTree(sel, 4L, tags)
        assertEquals(setOf(2L, 4L), sel)
        // Selecting work/b replaces work/a in the same root tree while keeping personal.
        sel = TagTreeHelper.toggleTagRespectingTree(sel, 3L, tags)
        assertEquals(setOf(3L, 4L), sel)
        // Deduplicating same-tree requested list keeps last per tree.
        assertEquals(listOf(3L, 4L), TagTreeHelper.deduplicateByRootTree(listOf(1L, 2L, 3L, 4L), tags))
    }

    @Test
    fun formatsFileSizesConsistentlyAcrossLocales() {
        val prev = Locale.getDefault()
        try {
            Locale.setDefault(Locale.GERMANY)
            assertEquals("512 B", FormatUtils.formatFileSize(512))
            assertEquals("1.5 KB", FormatUtils.formatFileSize(1536))
            assertEquals("2.0 MB", FormatUtils.formatFileSize(2L * 1024 * 1024))
        } finally {
            Locale.setDefault(prev)
        }
        assertEquals("45s ago", FormatUtils.formatRelativeUnixSeconds(1000, nowSec = 1045))
        assertEquals("5m ago", FormatUtils.formatRelativeUnixSeconds(1000, nowSec = 1300))
        assertEquals("2h ago", FormatUtils.formatRelativeUnixSeconds(1000, nowSec = 8200))
        assertEquals("3d ago", FormatUtils.formatRelativeUnixSeconds(1000, nowSec = 1000 + 3 * 86400))
    }

    @Test
    fun extractsTagHintFromSyncAndShareCborPayloads() {
        // CBOR map {1: [h'01'*32], 2: h'02'*32, 3: "glasnost"}
        val syncWithHintBytes = byteArrayOf(
            0xA3.toByte(), // map(3)
            0x01, // key 1
            0x81.toByte(), // array(1)
            0x58, 0x20, // bytes(32)
        ) + ByteArray(32) { 0x11 } + byteArrayOf(
            0x02, // key 2
            0x58, 0x20, // bytes(32)
        ) + ByteArray(32) { 0x22 } + byteArrayOf(
            0x03, // key 3
            0x68, // text(8)
        ) + "glasnost".encodeToByteArray()

        val syncInvite = "mp-sync:v1:" + java.util.Base64.getUrlEncoder().withoutPadding()
            .encodeToString(syncWithHintBytes)
        assertEquals("glasnost", InviteLinkParser.extractTagHint(syncInvite))

        // CBOR map {1: h'AB'*32, 2: h'CD'*32, 3: "work/notes"}
        val shareWithHintBytes = byteArrayOf(
            0xA3.toByte(),
            0x01, 0x58, 0x20,
        ) + ByteArray(32) { 0xAB.toByte() } + byteArrayOf(
            0x02, 0x58, 0x20,
        ) + ByteArray(32) { 0xCD.toByte() } + byteArrayOf(
            0x03, 0x6A, // text(10)
        ) + "work/notes".encodeToByteArray()

        val shareInvite = "mp-share:v1:" + java.util.Base64.getUrlEncoder().withoutPadding()
            .encodeToString(shareWithHintBytes)
        assertEquals("work/notes", InviteLinkParser.extractTagHint(shareInvite))

        // Legacy map without key 3 returns null.
        val legacySyncBytes = byteArrayOf(
            0xA2.toByte(),
            0x01, 0x81.toByte(), 0x58, 0x20,
        ) + ByteArray(32) { 0x11 } + byteArrayOf(
            0x02, 0x58, 0x20,
        ) + ByteArray(32) { 0x22 }
        val legacyInvite = "mp-sync:v1:" + java.util.Base64.getUrlEncoder().withoutPadding()
            .encodeToString(legacySyncBytes)
        assertNull(InviteLinkParser.extractTagHint(legacyInvite))

        // Invalid tag hint (e.g. "_api") is rejected.
        val badHintBytes = byteArrayOf(
            0xA3.toByte(),
            0x01, 0x58, 0x20,
        ) + ByteArray(32) { 0x01 } + byteArrayOf(
            0x02, 0x58, 0x20,
        ) + ByteArray(32) { 0x02 } + byteArrayOf(
            0x03, 0x64,
        ) + "_api".encodeToByteArray()
        val badHintInvite = "mp-share:v1:" + java.util.Base64.getUrlEncoder().withoutPadding()
            .encodeToString(badHintBytes)
        assertNull(InviteLinkParser.extractTagHint(badHintInvite))
    }

    @Test
    fun buildsHierarchicalTagTreeAndFiltersEligibleSyncTags() {
        val tags = listOf(
            Tag(1, "work/notes/q1"),
            Tag(2, "alpha"),
            Tag(3, "work"),
            Tag(4, "work/notes"),
            Tag(5, "glasnost"),
            Tag(6, "glasnost/sub"),
            Tag(7, "broadcast"),
        )
        val tree = TagTreeHelper.buildTreeNodes(tags)
        assertEquals(
            listOf("alpha", "broadcast", "glasnost", "glasnost/sub", "work", "work/notes", "work/notes/q1"),
            tree.map { it.tag.name },
        )
        assertEquals(listOf(0, 0, 0, 1, 0, 1, 2), tree.map { it.depth })
        assertEquals("q1", tree.last().leafName)

        val status = ShareStatus(
            syncs = listOf(SyncInfo(id = 10, localTagId = 5, localTagName = "glasnost", status = "synced", onlinePeers = 1)),
            shares = listOf(ShareInfo(id = 20, tagId = 7, tagName = "broadcast", status = "active")),
        )
        val eligible = TagTreeHelper.filterEligibleSyncTags(tags, status)
        // glasnost, glasnost/sub, and broadcast are already bound; alpha and work tree remain eligible.
        assertEquals(listOf("alpha", "work", "work/notes", "work/notes/q1"), eligible.map { it.name })
    }

    @Test
    fun distinguishesActivePausedSyncsAndComputesAccurateSyncState() {
        val tags = listOf(
            Tag(1, "glasnost"),
            Tag(2, "glasnost/sub"),
            Tag(3, "pausedtag"),
            Tag(4, "pub"),
            Tag(5, "local"),
        )
        val status = ShareStatus(
            syncs = listOf(
                SyncInfo(id = 1, localTagId = 1, localTagName = "glasnost", status = "synced", paused = false, onlinePeers = 1),
                SyncInfo(id = 2, localTagId = 3, localTagName = "pausedtag", status = "paused", paused = true, onlinePeers = 0),
            ),
            shares = listOf(
                ShareInfo(id = 3, tagId = 4, tagName = "pub", status = "active", followers = 2),
            ),
        )

        assertEquals(setOf(1L, 2L), SyncStatusHelper.activeSyncedTagIds(tags, status))
        assertEquals(setOf(3L), SyncStatusHelper.pausedSyncedTagIds(tags, status))
        assertEquals(setOf(4L), SyncStatusHelper.activePublishedTagIds(tags, status))

        // Aggregate state checks
        assertEquals(
            AggregateSyncKind.OFFLINE_LOCAL_ONLY,
            SyncStatusHelper.aggregateState(status, p2pEnabled = false).kind,
        )
        assertEquals(
            AggregateSyncKind.SYNCED_ONLINE,
            SyncStatusHelper.aggregateState(status, p2pEnabled = true).kind,
        )
        val waitingStatus = ShareStatus(
            syncs = listOf(SyncInfo(id = 1, localTagId = 1, localTagName = "glasnost", status = "waiting", paused = false, onlinePeers = 0))
        )
        assertEquals(
            AggregateSyncKind.WAITING_FOR_PEERS,
            SyncStatusHelper.aggregateState(waitingStatus, p2pEnabled = true).kind,
        )
        val allPausedStatus = ShareStatus(
            syncs = listOf(SyncInfo(id = 2, localTagId = 3, localTagName = "pausedtag", status = "paused", paused = true))
        )
        assertEquals(
            AggregateSyncKind.PAUSED,
            SyncStatusHelper.aggregateState(allPausedStatus, p2pEnabled = true).kind,
        )

        // Save destination & quick-paste safety checks
        val localDest = SyncStatusHelper.describeSaveDestination(setOf(5L), tags, status)
        assertEquals(SaveDestinationKind.LOCAL_ONLY, localDest.kind)
        val syncDest = SyncStatusHelper.describeSaveDestination(setOf(2L), tags, status)
        assertEquals(SaveDestinationKind.TWO_WAY_SYNC, syncDest.kind)
        assertTrue(syncDest.message.contains("glasnost"))
        val pausedDest = SyncStatusHelper.describeSaveDestination(setOf(3L), tags, status)
        assertEquals(SaveDestinationKind.SYNC_PAUSED, pausedDest.kind)
        val pubDest = SyncStatusHelper.describeSaveDestination(setOf(4L), tags, status)
        assertEquals(SaveDestinationKind.BROADCAST, pubDest.kind)
        assertTrue(pubDest.message.contains("2"))

        assertTrue(SyncStatusHelper.isSharedOrSyncedTag(2L, tags, status))
        assertTrue(SyncStatusHelper.isSharedOrSyncedTag(4L, tags, status))
        assertFalse(SyncStatusHelper.isSharedOrSyncedTag(5L, tags, status))
    }
}
