package com.mahpastes.android.core

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class CoroutineUtilsTest {
    @Test(expected = CancellationException::class)
    fun runCatchingNonCancellationRethrowsCancellationException() = runTest {
        var onFailureCalled = false
        try {
            runCatchingNonCancellation {
                throw CancellationException("LaunchedEffect restarted on SSE tick")
            }.onFailure {
                onFailureCalled = true
            }
        } finally {
            assertFalse("CancellationException must not trigger onFailure snackbar", onFailureCalled)
        }
    }

    @Test
    fun runCatchingNonCancellationCapturesRegularExceptions() = runTest {
        val result = runCatchingNonCancellation {
            throw IllegalStateException("real network error")
        }
        assertTrue(result.isFailure)
        assertEquals("real network error", result.exceptionOrNull()?.message)
    }

    @Test
    fun runCatchingNonCancellationReturnsSuccessValue() = runTest {
        val result = runCatchingNonCancellation { 42 }
        assertTrue(result.isSuccess)
        assertEquals(42, result.getOrNull())
    }
}
