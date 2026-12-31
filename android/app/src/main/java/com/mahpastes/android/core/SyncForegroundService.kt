package com.mahpastes.android.core

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.wifi.WifiManager
import android.os.Build
import android.os.IBinder
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import com.mahpastes.android.MahpastesApplication
import com.mahpastes.android.MainActivity
import java.util.concurrent.Executors

/**
 * Keeps the embedded libp2p sync engine alive when active syncs/shares exist,
 * holds a WifiManager.MulticastLock so mDNS LAN peer discovery works on Android,
 * refreshes Go discovery on network changes off the main/binder thread, and
 * handles Android 15's dataSync foreground-service timeout cleanly.
 */
class SyncForegroundService : Service() {
    private var multicastLock: WifiManager.MulticastLock? = null
    private var networkCallback: ConnectivityManager.NetworkCallback? = null
    private val networkExecutor = Executors.newSingleThreadExecutor()

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        createChannel()
        acquireMulticastLock()
        registerNetworkCallback()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            // Pause active sync/share work so "Stop" genuinely suspends background sync.
            (application as? MahpastesApplication)?.engineRepository?.pauseAllBackgroundSync()
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
            return START_NOT_STICKY
        }

        val notification = buildNotification()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(
                NOTIFICATION_ID,
                notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC,
            )
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }
        return START_NOT_STICKY
    }

    /**
     * Required on Android 15 (API 35) for `dataSync` foreground services when the
     * OS 6-hour background quota expires. Stopping promptly avoids RemoteServiceException.
     */
    override fun onTimeout(startId: Int, fgsType: Int) {
        Log.i(TAG, "dataSync FGS timeout reached (fgsType=$fgsType); stopping foreground service cleanly")
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    override fun onDestroy() {
        super.onDestroy()
        unregisterNetworkCallback()
        releaseMulticastLock()
        networkExecutor.shutdownNow()
    }

    private fun acquireMulticastLock() {
        runCatching {
            val wifi = applicationContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager
            multicastLock = wifi?.createMulticastLock("mahpastes-mdns")?.apply {
                setReferenceCounted(false)
                acquire()
            }
        }.onFailure {
            Log.w(TAG, "Unable to acquire multicast lock: ${it.message}")
        }
    }

    private fun releaseMulticastLock() {
        runCatching {
            multicastLock?.takeIf { it.isHeld }?.release()
        }
        multicastLock = null
    }

    private fun registerNetworkCallback() {
        val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return
        val cb = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                dispatchNetworkChanged()
            }

            override fun onLinkPropertiesChanged(network: Network, linkProperties: LinkProperties) {
                dispatchNetworkChanged()
            }
        }
        runCatching {
            cm.registerDefaultNetworkCallback(cb)
            networkCallback = cb
        }.onFailure {
            Log.w(TAG, "NetworkCallback registration failed: ${it.message}")
        }
    }

    private fun dispatchNetworkChanged() {
        if (networkExecutor.isShutdown) return
        runCatching {
            networkExecutor.execute {
                runCatching { NativeBridge.notifyNetworkChanged() }
            }
        }
    }

    private fun unregisterNetworkCallback() {
        val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return
        networkCallback?.let { cb ->
            runCatching { cm.unregisterNetworkCallback(cb) }
        }
        networkCallback = null
    }

    private fun createChannel() {
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val channel = NotificationChannel(
            CHANNEL_ID,
            "Mahpastes P2P Sync",
            NotificationManager.IMPORTANCE_LOW,
        ).apply {
            description = "Keeps peer-to-peer tag sync active on LAN and over the internet."
            setShowBadge(false)
        }
        nm.createNotificationChannel(channel)
    }

    private fun buildNotification(): Notification {
        val openIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP
        }
        val openPending = PendingIntent.getActivity(
            this,
            0,
            openIntent,
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )

        val stopIntent = Intent(this, SyncForegroundService::class.java).apply {
            action = ACTION_STOP
        }
        val stopPending = PendingIntent.getService(
            this,
            1,
            stopIntent,
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )

        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.stat_notify_sync)
            .setContentTitle("Mahpastes Sync active")
            .setContentText("Peer-to-peer clipboard sync is running")
            .setOngoing(true)
            .setSilent(true)
            .setContentIntent(openPending)
            .addAction(0, "Pause & Stop", stopPending)
            .build()
    }

    companion object {
        private const val TAG = "MahpastesSyncSvc"
        private const val CHANNEL_ID = "mahpastes_sync"
        private const val NOTIFICATION_ID = 44557
        private const val ACTION_STOP = "com.mahpastes.android.STOP_SYNC_SERVICE"

        fun start(context: Context) {
            runCatching {
                val intent = Intent(context, SyncForegroundService::class.java)
                ContextCompat.startForegroundService(context, intent)
            }.onFailure {
                Log.w(TAG, "Foreground service start deferred: ${it.message}")
            }
        }

        fun stop(context: Context) {
            runCatching {
                context.stopService(Intent(context, SyncForegroundService::class.java))
            }
        }
    }
}
