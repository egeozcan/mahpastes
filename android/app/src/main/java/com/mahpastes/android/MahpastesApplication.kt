package com.mahpastes.android

import android.app.Application
import com.mahpastes.android.core.AndroidContentHelper
import com.mahpastes.android.core.EngineRepository
import kotlin.concurrent.thread

class MahpastesApplication : Application() {
    lateinit var engineRepository: EngineRepository
        private set

    override fun onCreate() {
        super.onCreate()
        engineRepository = EngineRepository(applicationContext)
        engineRepository.ensureStarted()
        // Clean up any abandoned staged upload files from previous crashes.
        thread(name = "mahpastes-tmp-prune", isDaemon = true) {
            runCatching { AndroidContentHelper.pruneUploadTempDir(applicationContext) }
        }
    }
}
