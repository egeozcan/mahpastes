package com.mahpastes.android.core

import com.mahpastes.android.data.NativeStartResponse
import kotlinx.serialization.json.Json

object NativeBridge {
    private val json = Json { ignoreUnknownKeys = true }

    init {
        System.loadLibrary("mahpastes")
    }

    private external fun nativeStart(dataDirUtf8: ByteArray): ByteArray
    private external fun nativeStop(): ByteArray
    private external fun nativeNotifyNetworkChanged()

    fun start(dataDir: String): NativeStartResponse {
        val rawBytes = nativeStart(dataDir.encodeToByteArray())
        return json.decodeFromString(rawBytes.decodeToString())
    }

    fun stop() {
        nativeStop()
    }

    fun notifyNetworkChanged() {
        nativeNotifyNetworkChanged()
    }
}
