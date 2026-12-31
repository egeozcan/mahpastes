package com.mahpastes.android.quick

import android.annotation.SuppressLint
import android.app.PendingIntent
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import com.mahpastes.android.AppQuickAction
import com.mahpastes.android.MainActivity

/**
 * Android Quick Settings tile for one-tap clipboard capture from anywhere.
 * Because Android 10+ restricts clipboard reads to the focused foreground Activity,
 * tapping the tile collapses the shade and launches [MainActivity] with
 * [AppQuickAction.ACTION_PASTE_CLIPBOARD], which reads and saves the clipboard
 * as soon as the window receives focus.
 */
class MahpastesQuickPasteTileService : TileService() {

    override fun onStartListening() {
        super.onStartListening()
        val tile = qsTile ?: return
        tile.state = Tile.STATE_INACTIVE
        tile.label = "Paste to Mahpastes"
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = "Save clipboard"
        }
        tile.updateTile()
    }

    override fun onClick() {
        super.onClick()
        unlockAndRun {
            launchPasteActivity()
        }
    }

    @SuppressLint("StartActivityAndCollapseDeprecated")
    @Suppress("DEPRECATION")
    private fun launchPasteActivity() {
        val intent = MainActivity.createQuickActionIntent(this, AppQuickAction.ACTION_PASTE_CLIPBOARD)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            val pendingIntent = PendingIntent.getActivity(
                this,
                REQUEST_CODE_TILE_PASTE,
                intent,
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )
            startActivityAndCollapse(pendingIntent)
        } else {
            startActivityAndCollapse(intent)
        }
    }

    companion object {
        private const val REQUEST_CODE_TILE_PASTE = 44601
    }
}
