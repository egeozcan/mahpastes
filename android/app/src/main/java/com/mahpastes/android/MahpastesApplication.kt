package com.mahpastes.android

import android.app.Application
import com.mahpastes.android.core.EngineRepository

class MahpastesApplication : Application() {
    lateinit var engineRepository: EngineRepository
        private set

    override fun onCreate() {
        super.onCreate()
        engineRepository = EngineRepository(applicationContext)
        engineRepository.ensureStarted()
    }
}
