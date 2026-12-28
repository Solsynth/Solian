package dev.solsynth.solian.push

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/**
 * Restarts [NotificationPushService] after device reboot when the user has
 * enabled background SSE + polling notifications.
 */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent?) {
        if (intent?.action != Intent.ACTION_BOOT_COMPLETED) return
        if (!NotificationPushService.isEnabled(context)) return
        NotificationPushService.startService(context)
    }
}
