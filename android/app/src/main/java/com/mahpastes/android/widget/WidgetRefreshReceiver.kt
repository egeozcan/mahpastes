package com.mahpastes.android.widget

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/**
 * Non-exported internal receiver for the home screen widget's Refresh button.
 * Keeps custom refresh broadcasts strictly internal instead of exposing a custom
 * action on the exported [MahpastesWidgetProvider].
 */
class WidgetRefreshReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent?) {
        MahpastesWidgetProvider.requestUpdate(context)
    }
}
