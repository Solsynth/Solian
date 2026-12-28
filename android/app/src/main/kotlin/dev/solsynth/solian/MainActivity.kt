package dev.solsynth.solian

import android.content.Intent
import dev.solsynth.solian.push.NotificationPushService
import io.flutter.embedding.android.FlutterFragmentActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel
import io.flutter.plugins.sharedpreferences.LegacySharedPreferencesPlugin

class MainActivity : FlutterFragmentActivity() {
    private val CHANNEL = "dev.solsynth.solian/notifications"
    private val BACKGROUND_PUSH_CHANNEL = "dev.solsynth.solian/background_push"

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        // https://github.com/flutter/flutter/issues/153075#issuecomment-2693189362
        flutterEngine.plugins.add(LegacySharedPreferencesPlugin())

        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, CHANNEL).setMethodCallHandler { call, result ->
            if (call.method == "initialLink") {
                val roomId = intent.getStringExtra("room_id")
                if (roomId != null) {
                    result.success("/rooms/$roomId")
                } else {
                    result.success(null)
                }
            } else {
                result.notImplemented()
            }
        }

        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, BACKGROUND_PUSH_CHANNEL).setMethodCallHandler { call, result ->
            when (call.method) {
                "start" -> {
                    val serverUrl = call.argument<String>("serverUrl")
                    val appId = call.argument<String>("appId")
                    val pollInterval = call.argument<Int>("pollIntervalSeconds") ?: 900
                    NotificationPushService.startService(this, serverUrl, appId, pollInterval)
                    result.success(true)
                }
                "stop" -> {
                    NotificationPushService.stopService(this)
                    result.success(true)
                }
                "setForeground" -> {
                    NotificationPushService.isAppInForeground =
                        call.argument<Boolean>("inForeground") ?: false
                    result.success(null)
                }
                "isRunning" -> {
                    result.success(NotificationPushService.isRunning)
                }
                else -> result.notImplemented()
            }
        }
    }

    override fun onResume() {
        super.onResume()
        NotificationPushService.isAppInForeground = true
    }

    override fun onPause() {
        NotificationPushService.isAppInForeground = false
        super.onPause()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        val roomId = intent.getStringExtra("room_id")
        if (roomId != null) {
            MethodChannel(flutterEngine!!.dartExecutor.binaryMessenger, CHANNEL).invokeMethod("newLink", "/rooms/$roomId")
        }
    }
}
