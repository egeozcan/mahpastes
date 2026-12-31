package com.mahpastes.android.core

import org.junit.Assert.assertEquals
import org.junit.Test

class RecentTagStoreTest {
    @Test
    fun mergesNewestFirstAndDeduplicatesWithinCap() {
        val merged = RecentTagStore.mergeRecentTagIds(
            existing = listOf(10L, 20L, 30L, 40L, 50L),
            newlyUsed = listOf(30L, 60L),
            maxSize = 5,
        )
        assertEquals(listOf(30L, 60L, 10L, 20L, 40L), merged)
    }

    @Test
    fun ignoresNonPositiveIdsAndHandlesEmptyInputs() {
        val merged = RecentTagStore.mergeRecentTagIds(
            existing = listOf(1L, -2L, 0L, 2L),
            newlyUsed = listOf(0L, -5L, 3L),
            maxSize = 5,
        )
        assertEquals(listOf(3L, 1L, 2L), merged)
        assertEquals(listOf(1L, 2L), RecentTagStore.parseStoredIds("1, bad, -3, 0, 2, 1"))
        assertEquals("3,1,2", RecentTagStore.formatStoredIds(listOf(3L, 1L, 2L)))
    }
}
