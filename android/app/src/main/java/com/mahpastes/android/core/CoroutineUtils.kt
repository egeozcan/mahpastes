package com.mahpastes.android.core

import kotlinx.coroutines.CancellationException

/**
 * Like [kotlin.runCatching], but rethrows [CancellationException] so coroutine
 * cancellation (e.g. a Compose [androidx.compose.runtime.LaunchedEffect]
 * restarting on an SSE refresh tick) is never mistaken for a network/API failure.
 */
inline fun <T> runCatchingNonCancellation(block: () -> T): Result<T> {
    return try {
        Result.success(block())
    } catch (ce: CancellationException) {
        throw ce
    } catch (t: Throwable) {
        Result.failure(t)
    }
}
