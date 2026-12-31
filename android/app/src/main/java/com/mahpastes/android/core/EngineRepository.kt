package com.mahpastes.android.core

import android.content.Context
import android.net.wifi.WifiManager
import android.system.Os
import android.util.Log
import coil3.ImageLoader
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import com.mahpastes.android.data.MahpastesApiClient
import com.mahpastes.android.widget.MahpastesWidgetProvider
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.sse.EventSource
import okhttp3.sse.EventSourceListener
import okhttp3.sse.EventSources
import java.io.File
import java.util.concurrent.TimeUnit

data class RunningEngine(
    val port: Int,
    val token: String,
    val peerId: String,
    val p2pEnabled: Boolean,
    val api: MahpastesApiClient,
    val imageLoader: ImageLoader,
)

sealed interface EngineState {
    data object Starting : EngineState
    data class Running(val engine: RunningEngine) : EngineState
    data class Failed(val message: String) : EngineState
}

enum class RefreshScope {
    CLIPS,
    TAGS,
    SYNC,
    ALL,
}

class EngineRepository(private val appContext: Context) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val startMutex = Mutex()
    private val fgsMutex = Mutex()
    private val pairingLockObj = Any()

    private val _state = MutableStateFlow<EngineState>(EngineState.Starting)
    val state: StateFlow<EngineState> = _state.asStateFlow()

    private val _events = MutableSharedFlow<RefreshScope>(extraBufferCapacity = 32)
    val events: SharedFlow<RefreshScope> = _events.asSharedFlow()

    @Volatile
    private var sseEventSource: EventSource? = null
    @Volatile
    private var sseJob: Job? = null
    @Volatile
    private var sseClient: OkHttpClient? = null
    @Volatile
    private var widgetRefreshJob: Job? = null
    @Volatile
    private var lastKnownActiveWork: Boolean? = null

    private var pairingRefCount = 0
    private var pairingMulticastLock: WifiManager.MulticastLock? = null

    fun ensureStarted() {
        scope.launch {
            var startedSuccessfully = false
            startMutex.withLock {
                if (_state.value is EngineState.Running) return@withLock
                _state.value = EngineState.Starting
                try {
                    val dataDir = File(appContext.filesDir, "mahpastes-data").apply { mkdirs() }
                    // Set SQLITE_TMPDIR/TMPDIR BEFORE touching NativeBridge (which loads
                    // libmahpastes.so and triggers modernc.org/libc's one-time env snapshot)
                    // so SQLite never fails with SQLITE_IOERR_GETTEMPPATH (6410) on Android
                    // when deleting or vacuuming large synced files.
                    val sqliteTmpDir = File(appContext.cacheDir, "sqlite-tmp").apply { mkdirs() }
                    runCatching {
                        Os.setenv("SQLITE_TMPDIR", sqliteTmpDir.absolutePath, true)
                        Os.setenv("TMPDIR", sqliteTmpDir.absolutePath, true)
                    }.onFailure { err ->
                        Log.w(TAG, "Failed to set SQLITE_TMPDIR/TMPDIR", err)
                    }
                    val res = NativeBridge.start(dataDir.absolutePath)
                    if (!res.error.isNullOrBlank() || res.port <= 0 || res.token.isBlank()) {
                        _state.value = EngineState.Failed(res.error ?: "Failed to start Mahpastes engine")
                        return@withLock
                    }
                    val baseUrl = "http://127.0.0.1:${res.port}"
                    val httpClient = MahpastesApiClient.defaultClient(res.token)
                    val api = MahpastesApiClient(baseUrl = baseUrl, token = res.token, httpClient = httpClient)
                    val imageLoader = ImageLoader.Builder(appContext)
                        .components {
                            add(OkHttpNetworkFetcherFactory(callFactory = { httpClient }))
                        }
                        .build()

                    val running = RunningEngine(
                        port = res.port,
                        token = res.token,
                        peerId = res.peerId,
                        p2pEnabled = res.p2pEnabled,
                        api = api,
                        imageLoader = imageLoader,
                    )
                    _state.value = EngineState.Running(running)
                    startSseLoopLocked(baseUrl, res.token)
                    reconcileBackgroundService(api)
                    startedSuccessfully = true
                } catch (t: Throwable) {
                    Log.e(TAG, "Engine start failed", t)
                    _state.value = EngineState.Failed(t.message ?: t.javaClass.simpleName)
                    return@withLock
                }
            }
            // Schedule widget refresh ONLY after a successful transition into Running,
            // preventing a persistent startup failure from creating a refresh/retry loop.
            if (startedSuccessfully) {
                scheduleWidgetRefresh()
            }
        }
    }

    suspend fun awaitRunningEngine(
        timeoutMs: Long = 5_000L,
        retryOnFailure: Boolean = false,
    ): RunningEngine? {
        when (val current = _state.value) {
            is EngineState.Running -> return current.engine
            is EngineState.Failed -> {
                if (!retryOnFailure) return null
                ensureStarted()
            }
            is EngineState.Starting -> ensureStarted()
        }
        val settled = withTimeoutOrNull(timeoutMs) {
            _state.first { it !is EngineState.Starting }
        }
        return (settled as? EngineState.Running)?.engine
    }

    private fun scheduleWidgetRefresh() {
        widgetRefreshJob?.cancel()
        widgetRefreshJob = scope.launch {
            delay(300)
            MahpastesWidgetProvider.requestUpdate(appContext)
        }
    }

    fun emitLocalRefresh(refreshScope: RefreshScope) {
        _events.tryEmit(refreshScope)
        if (refreshScope == RefreshScope.CLIPS || refreshScope == RefreshScope.ALL) {
            scheduleWidgetRefresh()
        }
        if (refreshScope == RefreshScope.SYNC || refreshScope == RefreshScope.ALL) {
            val running = (_state.value as? EngineState.Running)?.engine ?: return
            scope.launch { reconcileBackgroundService(running.api) }
        }
    }

    fun onAppForegrounded() {
        val running = (_state.value as? EngineState.Running)?.engine ?: return
        _events.tryEmit(RefreshScope.ALL)
        scope.launch {
            runCatching { NativeBridge.notifyNetworkChanged() }
            reconcileBackgroundService(running.api)
        }
    }

    /**
     * Acquires a scoped multicast lock and triggers an mDNS refresh while the
     * user is pairing (e.g., on the Sync screen / Join dialog / QR scanner),
     * even before any sync group is active and the foreground service is running.
     */
    fun acquirePairingDiscovery(): () -> Unit {
        synchronized(pairingLockObj) {
            pairingRefCount++
            if (pairingRefCount == 1) {
                runCatching {
                    val wifi = appContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager
                    pairingMulticastLock = wifi?.createMulticastLock("mahpastes-pairing-mdns")?.apply {
                        setReferenceCounted(false)
                        acquire()
                    }
                }
                scope.launch {
                    runCatching { NativeBridge.notifyNetworkChanged() }
                }
            }
        }
        var released = false
        return {
            synchronized(pairingLockObj) {
                if (!released) {
                    released = true
                    pairingRefCount = (pairingRefCount - 1).coerceAtLeast(0)
                    if (pairingRefCount == 0) {
                        runCatching { pairingMulticastLock?.takeIf { it.isHeld }?.release() }
                        pairingMulticastLock = null
                    }
                }
            }
        }
    }

    /**
     * Called when the user taps "Pause & Stop" on the foreground sync notification:
     * pauses active syncs/shares/follows under [fgsMutex] and reconciles service
     * state afterward so concurrent SSE refreshes cannot race and restart it.
     */
    fun pauseAllBackgroundSync() {
        val running = (_state.value as? EngineState.Running)?.engine ?: return
        scope.launch {
            fgsMutex.withLock {
                runCatchingNonCancellation {
                    val status = running.api.getShareStatus()
                    status.syncs.filter { !it.paused }.forEach { s ->
                        runCatchingNonCancellation { running.api.setSyncPaused(s.id, true) }
                    }
                    status.follows.filter { !it.paused }.forEach { f ->
                        runCatchingNonCancellation { running.api.setFollowPaused(f.id, true) }
                    }
                    status.shares.filter { it.status == "active" }.forEach { pub ->
                        runCatchingNonCancellation { running.api.setSharePaused(pub.tagId, true) }
                    }
                }
                reconcileBackgroundServiceLocked(running.api)
            }
            _events.tryEmit(RefreshScope.SYNC)
        }
    }

    private suspend fun reconcileBackgroundService(api: MahpastesApiClient) {
        fgsMutex.withLock {
            reconcileBackgroundServiceLocked(api)
        }
    }

    private suspend fun reconcileBackgroundServiceLocked(api: MahpastesApiClient) {
        val fetched = runCatchingNonCancellation {
            api.getShareStatus().hasActiveBackgroundWork
        }.getOrNull()
        // Keep last known state on transient API errors rather than stopping the service.
        val active = fetched ?: lastKnownActiveWork ?: return
        lastKnownActiveWork = active
        if (active) {
            SyncForegroundService.start(appContext)
        } else {
            SyncForegroundService.stop(appContext)
        }
    }

    private fun startSseLoopLocked(baseUrl: String, token: String) {
        sseJob?.cancel()
        sseEventSource?.cancel()
        sseClient?.dispatcher?.executorService?.shutdown()

        val client = OkHttpClient.Builder()
            .connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(0, TimeUnit.MILLISECONDS)
            .addInterceptor { chain ->
                val req = chain.request().newBuilder()
                    .header("Authorization", "Bearer $token")
                    .header("Accept", "text/event-stream")
                    .build()
                chain.proceed(req)
            }
            .build()
        sseClient = client

        sseJob = scope.launch {
            var reconnects = 0
            while (isActive && _state.value is EngineState.Running) {
                val closed = CompletableDeferred<Unit>()
                val req = Request.Builder().url("$baseUrl/api/v1/events").build()
                val factory = EventSources.createFactory(client)
                sseEventSource = factory.newEventSource(req, object : EventSourceListener() {
                    override fun onOpen(eventSource: EventSource, response: Response) {
                        if (reconnects > 0) {
                            _events.tryEmit(RefreshScope.ALL)
                            val running = (_state.value as? EngineState.Running)?.engine
                            if (running != null) {
                                scope.launch { reconcileBackgroundService(running.api) }
                            }
                        }
                        reconnects++
                    }

                    override fun onEvent(
                        eventSource: EventSource,
                        id: String?,
                        type: String?,
                        data: String,
                    ) {
                        val scopeToEmit = when (type) {
                            "clip:created", "clip:updated", "clip:deleted", "clip:archived", "clip:unarchived" ->
                                RefreshScope.CLIPS
                            "tag:changed", "tag:created", "tag:updated", "tag:deleted" ->
                                RefreshScope.ALL
                            "share:sync-updated", "share:publication-updated", "share:publication-removed",
                            "share:follow-updated", "share:follow-removed" ->
                                RefreshScope.SYNC
                            "share:clip-received" ->
                                RefreshScope.ALL
                            else -> null
                        }
                        if (scopeToEmit != null) {
                            _events.tryEmit(scopeToEmit)
                            if (scopeToEmit == RefreshScope.CLIPS || scopeToEmit == RefreshScope.ALL) {
                                scheduleWidgetRefresh()
                            }
                            if (scopeToEmit == RefreshScope.SYNC || scopeToEmit == RefreshScope.ALL) {
                                val running = (_state.value as? EngineState.Running)?.engine
                                if (running != null) {
                                    scope.launch { reconcileBackgroundService(running.api) }
                                }
                            }
                        }
                    }

                    override fun onClosed(eventSource: EventSource) {
                        closed.complete(Unit)
                    }

                    override fun onFailure(eventSource: EventSource, t: Throwable?, response: Response?) {
                        Log.w(TAG, "SSE disconnected: ${t?.message ?: response?.code}")
                        closed.complete(Unit)
                    }
                })
                closed.await()
                delay(2000)
            }
        }
    }

    companion object {
        private const val TAG = "MahpastesEngine"
    }
}
