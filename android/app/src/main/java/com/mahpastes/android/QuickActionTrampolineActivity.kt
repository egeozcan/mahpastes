package com.mahpastes.android

import android.app.Activity
import android.content.Intent
import android.os.Bundle

/**
 * Lightweight no-UI trampoline for static launcher shortcuts (`res/xml/shortcuts.xml`).
 *
 * Android automatically attaches `FLAG_ACTIVITY_NEW_TASK | FLAG_ACTIVITY_CLEAR_TASK`
 * when launching static shortcuts. By routing shortcuts through a dedicated activity
 * with an empty `taskAffinity`, `CLEAR_TASK` never tears down an existing [MainActivity]
 * task or discards unsaved edits; this activity simply brings [MainActivity] forward
 * with `FLAG_ACTIVITY_SINGLE_TOP | FLAG_ACTIVITY_REORDER_TO_FRONT` and finishes.
 */
class QuickActionTrampolineActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val action = intent?.action
        val clipId = intent?.getLongExtra(AppQuickAction.EXTRA_CLIP_ID, -1L) ?: -1L
        val parsed = AppQuickAction.parse(action, clipId, trustedInternal = false)
        val forward = Intent(this, MainActivity::class.java).apply {
            if (parsed != null && action != null) {
                this.action = action
                if (clipId > 0L) {
                    putExtra(AppQuickAction.EXTRA_CLIP_ID, clipId)
                }
            }
            // Deliberately omit FLAG_ACTIVITY_CLEAR_TASK so existing MainActivity task survives.
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or
                Intent.FLAG_ACTIVITY_SINGLE_TOP or
                Intent.FLAG_ACTIVITY_REORDER_TO_FRONT
        }
        startActivity(forward)
        finish()
    }
}
