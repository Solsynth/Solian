package dev.solsynth.solian.push

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.util.Base64
import android.util.Log
import androidx.core.app.NotificationCompat
import dev.solsynth.solian.MainActivity
import dev.solsynth.solian.R
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.BufferedReader
import java.io.InputStreamReader
import java.net.URLEncoder
import java.time.Instant
import java.util.LinkedHashSet
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Native Android foreground service that delivers Solar Network notifications
 * via a mixed SSE stream + periodic polling strategy using the user's main
 * access token (no Firebase Cloud Messaging required).
 */
class NotificationPushService : Service() {

    companion object {
        private const val TAG = "SolianBgPush"
        private const val PREFS_NAME = "solian_background_push"
        private const val FLUTTER_PREFS_NAME = "FlutterSharedPreferences"

        private const val KEY_ENABLED = "enabled"
        private const val KEY_SERVER_URL = "server_url"
        private const val KEY_APP_ID = "app_id"
        private const val KEY_POLL_INTERVAL_SECONDS = "poll_interval_seconds"
        private const val KEY_LAST_SEEN_AT = "last_seen_at"
        private const val KEY_SEEN_IDS = "seen_ids"

        private const val FLUTTER_TOKEN_KEY = "flutter.dyn_user_tk"
        private const val FLUTTER_SERVER_URL_KEY = "flutter.app_server_url"

        private const val DEFAULT_SERVER_URL = "https://api.solian.app"
        private const val DEFAULT_APP_ID = "dev.solsynth.solian"

        private const val SERVICE_CHANNEL_ID = "solian_background_push_service"
        private const val NOTIFICATION_CHANNEL_ID = "solar_network_notifications"
        private const val FOREGROUND_NOTIFICATION_ID = 42001

        private const val MAX_SEEN_IDS = 256
        private const val TOKEN_EXPIRY_SKEW_SECONDS = 45L
        private const val DISCONNECTED_POLL_INTERVAL_SECONDS = 60L

        const val ACTION_START = "dev.solsynth.solian.push.ACTION_START"
        const val ACTION_STOP = "dev.solsynth.solian.push.ACTION_STOP"
        const val EXTRA_SERVER_URL = "server_url"
        const val EXTRA_APP_ID = "app_id"
        const val EXTRA_POLL_INTERVAL_SECONDS = "poll_interval_seconds"

        @Volatile
        var isRunning: Boolean = false
            private set

        @Volatile
        var isAppInForeground: Boolean = false

        fun startService(
            context: Context,
            serverUrl: String? = null,
            appId: String? = null,
            pollIntervalSeconds: Int = 900,
        ) {
            val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            prefs.edit().apply {
                putBoolean(KEY_ENABLED, true)
                if (!serverUrl.isNullOrBlank()) putString(KEY_SERVER_URL, serverUrl)
                if (!appId.isNullOrBlank()) putString(KEY_APP_ID, appId)
                putInt(KEY_POLL_INTERVAL_SECONDS, pollIntervalSeconds)
                apply()
            }

            val intent = Intent(context, NotificationPushService::class.java).apply {
                action = ACTION_START
                if (!serverUrl.isNullOrBlank()) putExtra(EXTRA_SERVER_URL, serverUrl)
                if (!appId.isNullOrBlank()) putExtra(EXTRA_APP_ID, appId)
                putExtra(EXTRA_POLL_INTERVAL_SECONDS, pollIntervalSeconds)
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                context.startForegroundService(intent)
            } else {
                context.startService(intent)
            }
        }

        fun stopService(context: Context) {
            val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            prefs.edit().putBoolean(KEY_ENABLED, false).apply()
            context.stopService(Intent(context, NotificationPushService::class.java))
        }

        fun isEnabled(context: Context): Boolean {
            val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            return prefs.getBoolean(KEY_ENABLED, false)
        }
    }

    private val running = AtomicBoolean(false)
    private val streamConnected = AtomicBoolean(false)
    private val seenIdsLock = Any()
    private val seenIds = LinkedHashSet<String>()
    private val tokenRefreshLock = Any()

    private var streamThread: Thread? = null
    private var pollScheduler: ScheduledExecutorService? = null
    private var pollTask: ScheduledFuture<*>? = null

    private val streamClient: OkHttpClient by lazy {
        OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            // Server sends `: keepalive` every 25s; a 70s read timeout detects
            // half-open TCP drops cleanly and triggers reconnect + catch-up poll.
            .readTimeout(70, TimeUnit.SECONDS)
            .writeTimeout(15, TimeUnit.SECONDS)
            .retryOnConnectionFailure(true)
            .build()
    }

    private val pollClient: OkHttpClient by lazy {
        OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            .readTimeout(20, TimeUnit.SECONDS)
            .writeTimeout(15, TimeUnit.SECONDS)
            .build()
    }

    @Volatile
    private var activeCall: okhttp3.Call? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        ensureNotificationChannels()
        loadSeenIds()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            stopSelf()
            return START_NOT_STICKY
        }

        val prefs = getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        intent?.getStringExtra(EXTRA_SERVER_URL)?.takeIf { it.isNotBlank() }?.let {
            prefs.edit().putString(KEY_SERVER_URL, it).apply()
        }
        intent?.getStringExtra(EXTRA_APP_ID)?.takeIf { it.isNotBlank() }?.let {
            prefs.edit().putString(KEY_APP_ID, it).apply()
        }
        val extraPoll = intent?.getIntExtra(EXTRA_POLL_INTERVAL_SECONDS, -1) ?: -1
        if (extraPoll > 0) {
            prefs.edit().putInt(KEY_POLL_INTERVAL_SECONDS, extraPoll).apply()
        }

        startForegroundNotification()

        if (running.compareAndSet(false, true)) {
            isRunning = true
            pollScheduler = Executors.newSingleThreadScheduledExecutor()
            reschedulePolling()
            streamThread = Thread(::runStreamLoop, "SolianNotificationSSE").apply {
                isDaemon = true
                start()
            }
            Log.i(TAG, "Background notification service started")
        }

        return START_STICKY
    }

    override fun onDestroy() {
        running.set(false)
        streamConnected.set(false)
        isRunning = false
        try {
            activeCall?.cancel()
        } catch (_: Exception) {
        }
        streamThread?.interrupt()
        streamThread = null
        pollTask?.cancel(true)
        pollTask = null
        pollScheduler?.shutdownNow()
        pollScheduler = null
        Log.i(TAG, "Background notification service stopped")
        super.onDestroy()
    }

    private fun startForegroundNotification() {
        val launchIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val pendingIntent = PendingIntent.getActivity(
            this,
            0,
            launchIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val notification: Notification = NotificationCompat.Builder(this, SERVICE_CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle("Solian")
            .setContentText("Background notification service is active")
            .setPriority(NotificationCompat.PRIORITY_MIN)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setOngoing(true)
            .setSilent(true)
            .setContentIntent(pendingIntent)
            .build()

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(
                FOREGROUND_NOTIFICATION_ID,
                notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC,
            )
        } else {
            startForeground(FOREGROUND_NOTIFICATION_ID, notification)
        }
    }

    private fun ensureNotificationChannels() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        val manager = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager

        val serviceChannel = NotificationChannel(
            SERVICE_CHANNEL_ID,
            "Background Notification Service",
            NotificationManager.IMPORTANCE_MIN,
        ).apply {
            description = "Keeps the direct notification stream active without Firebase Push"
            setShowBadge(false)
            enableLights(false)
            enableVibration(false)
        }
        manager.createNotificationChannel(serviceChannel)

        val alertChannel = NotificationChannel(
            NOTIFICATION_CHANNEL_ID,
            "Notifications",
            NotificationManager.IMPORTANCE_HIGH,
        ).apply {
            description = "Receive notifications from the Solar Network"
        }
        manager.createNotificationChannel(alertChannel)
    }

    private fun reschedulePolling() {
        val scheduler = pollScheduler ?: return
        pollTask?.cancel(false)
        val prefs = getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        val connectedInterval = prefs.getInt(KEY_POLL_INTERVAL_SECONDS, 900).toLong().coerceAtLeast(60L)
        val intervalSeconds = if (streamConnected.get()) {
            connectedInterval
        } else {
            DISCONNECTED_POLL_INTERVAL_SECONDS
        }
        pollTask = scheduler.scheduleWithFixedDelay(
            {
                if (running.get()) {
                    pollOnce()
                }
            },
            intervalSeconds,
            intervalSeconds,
            TimeUnit.SECONDS,
        )
    }

    private fun runStreamLoop() {
        val backoffSeconds = longArrayOf(2, 5, 15, 30, 60)
        var backoffIdx = 0

        while (running.get()) {
            val token = getValidAccessToken()
            if (token.isNullOrBlank()) {
                Log.w(TAG, "No valid access token available; waiting before retry")
                sleepInterruptibly(30_000L)
                continue
            }

            val serverUrl = getServerUrl().trimEnd('/')
            val appId = getAppId()
            val since = getLastSeenAt()
            val urlBuilder = StringBuilder("$serverUrl/metoer/notifications/stream?app=")
                .append(URLEncoder.encode(appId, "UTF-8"))
            if (!since.isNullOrBlank()) {
                urlBuilder.append("&since=").append(URLEncoder.encode(since, "UTF-8"))
            }

            val request = Request.Builder()
                .url(urlBuilder.toString())
                .header("Authorization", "Bearer $token")
                .header("Accept", "text/event-stream")
                .header("Cache-Control", "no-cache")
                .get()
                .build()

            try {
                val call = streamClient.newCall(request)
                activeCall = call
                call.execute().use { response ->
                    if (response.code == 401) {
                        Log.i(TAG, "SSE returned 401; attempting token refresh")
                        refreshAccessToken(force = true)
                        return@use
                    }
                    if (!response.isSuccessful) {
                        Log.w(TAG, "SSE connect failed: HTTP ${response.code}")
                        return@use
                    }

                    val body = response.body ?: return@use
                    streamConnected.set(true)
                    backoffIdx = 0
                    reschedulePolling()
                    Log.i(TAG, "SSE stream connected")

                    val reader = BufferedReader(InputStreamReader(body.byteStream(), Charsets.UTF_8))
                    var eventName: String? = null
                    val dataLines = ArrayList<String>()

                    while (running.get()) {
                        val rawLine = reader.readLine() ?: break
                        val line = rawLine.removeSuffix("\r")
                        if (line.isEmpty()) {
                            if (dataLines.isNotEmpty()) {
                                val resolvedEvent = eventName ?: "message"
                                val payload = dataLines.joinToString("\n")
                                eventName = null
                                dataLines.clear()
                                if (resolvedEvent == "notification") {
                                    handleNotificationJsonString(payload)
                                }
                            } else {
                                eventName = null
                            }
                            continue
                        }
                        if (line.startsWith(":")) {
                            continue
                        }
                        val colonIdx = line.indexOf(':')
                        val field = if (colonIdx == -1) line else line.substring(0, colonIdx)
                        var value = if (colonIdx == -1) "" else line.substring(colonIdx + 1)
                        if (value.startsWith(" ")) {
                            value = value.substring(1)
                        }
                        when (field) {
                            "event" -> eventName = value
                            "data" -> dataLines.add(value)
                        }
                    }
                }
            } catch (e: Exception) {
                if (running.get()) {
                    Log.d(TAG, "SSE stream interrupted: ${e.message}")
                }
            } finally {
                activeCall = null
                val wasConnected = streamConnected.getAndSet(false)
                if (running.get() && wasConnected) {
                    reschedulePolling()
                }
            }

            if (!running.get()) break
            pollOnce()

            val delaySec = backoffSeconds[backoffIdx]
            if (backoffIdx < backoffSeconds.lastIndex) {
                backoffIdx++
            }
            sleepInterruptibly(delaySec * 1000L)
        }
    }

    private fun pollOnce() {
        val token = getValidAccessToken() ?: return
        val serverUrl = getServerUrl().trimEnd('/')
        val appId = getAppId()
        val since = getLastSeenAt()

        val urlBuilder = StringBuilder("$serverUrl/metoer/notifications/poll?take=20&app=")
            .append(URLEncoder.encode(appId, "UTF-8"))
        if (!since.isNullOrBlank()) {
            urlBuilder.append("&since=").append(URLEncoder.encode(since, "UTF-8"))
        }

        val request = Request.Builder()
            .url(urlBuilder.toString())
            .header("Authorization", "Bearer $token")
            .header("Accept", "application/json")
            .get()
            .build()

        try {
            pollClient.newCall(request).execute().use { response ->
                if (response.code == 401) {
                    refreshAccessToken(force = true)
                    return
                }
                if (!response.isSuccessful) return
                val text = response.body?.string() ?: return
                val arr = JSONArray(text)
                // Server returns newest-first; process oldest-first.
                for (i in arr.length() - 1 downTo 0) {
                    val obj = arr.optJSONObject(i) ?: continue
                    handleNotificationObject(obj)
                }
            }
        } catch (e: Exception) {
            Log.d(TAG, "Poll failed: ${e.message}")
        }
    }

    private fun handleNotificationJsonString(payload: String) {
        try {
            handleNotificationObject(JSONObject(payload))
        } catch (e: Exception) {
            Log.w(TAG, "Invalid notification payload: ${e.message}")
        }
    }

    private fun handleNotificationObject(obj: JSONObject) {
        val id = obj.optString("id", "")
        if (id.isBlank()) return
        if (!markSeenIfNew(id)) return

        val createdAt = obj.optString("created_at", "")
        if (createdAt.isNotBlank()) {
            advanceLastSeenAt(createdAt)
        }

        // Suppress system notifications while the Flutter UI is in foreground.
        if (isAppInForeground) return

        val title = obj.optString("title", "").ifBlank { "Notification" }
        val subtitle = obj.optString("subtitle", "")
        val content = obj.optString("content", "")
        val body = listOf(subtitle, content).filter { it.isNotBlank() }.joinToString("\n")
        val meta = obj.optJSONObject("meta")
        val roomId = meta?.optString("room_id", "")?.takeIf { it.isNotBlank() }

        postSystemNotification(id, title, body, roomId)
    }

    private fun postSystemNotification(
        notificationId: String,
        title: String,
        body: String,
        roomId: String?,
    ) {
        val intent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
            if (!roomId.isNullOrBlank()) {
                putExtra("room_id", roomId)
            }
        }
        val pendingIntent = PendingIntent.getActivity(
            this,
            notificationId.hashCode(),
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val builder = NotificationCompat.Builder(this, NOTIFICATION_CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(title)
            .setContentText(body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(body))
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setAutoCancel(true)
            .setGroup(NOTIFICATION_CHANNEL_ID)
            .setContentIntent(pendingIntent)

        val manager = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        manager.notify(notificationId.hashCode(), builder.build())
    }

    private fun getServerUrl(): String {
        val prefs = getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        val stored = prefs.getString(KEY_SERVER_URL, null)
        if (!stored.isNullOrBlank()) return stored
        val flutterPrefs = getSharedPreferences(FLUTTER_PREFS_NAME, Context.MODE_PRIVATE)
        return flutterPrefs.getString(FLUTTER_SERVER_URL_KEY, null)?.takeIf { it.isNotBlank() }
            ?: DEFAULT_SERVER_URL
    }

    private fun getAppId(): String {
        val prefs = getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        return prefs.getString(KEY_APP_ID, null)?.takeIf { it.isNotBlank() } ?: DEFAULT_APP_ID
    }

    private fun getLastSeenAt(): String? {
        val prefs = getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        return prefs.getString(KEY_LAST_SEEN_AT, null)
    }

    private fun advanceLastSeenAt(iso: String) {
        val prefs = getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        val current = prefs.getString(KEY_LAST_SEEN_AT, null)
        try {
            val nextInstant = Instant.parse(iso)
            val currentInstant = current?.let { Instant.parse(it) }
            if (currentInstant == null || nextInstant.isAfter(currentInstant)) {
                prefs.edit().putString(KEY_LAST_SEEN_AT, nextInstant.toString()).apply()
            }
        } catch (_: Exception) {
            if (current == null) {
                prefs.edit().putString(KEY_LAST_SEEN_AT, iso).apply()
            }
        }
    }

    private fun loadSeenIds() {
        val prefs = getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        val raw = prefs.getString(KEY_SEEN_IDS, null) ?: return
        synchronized(seenIdsLock) {
            seenIds.clear()
            raw.split(',').filter { it.isNotBlank() }.forEach { seenIds.add(it) }
        }
    }

    private fun markSeenIfNew(id: String): Boolean {
        synchronized(seenIdsLock) {
            if (seenIds.contains(id)) return false
            seenIds.add(id)
            while (seenIds.size > MAX_SEEN_IDS) {
                val first = seenIds.iterator().next()
                seenIds.remove(first)
            }
            val serialized = seenIds.joinToString(",")
            getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
                .edit()
                .putString(KEY_SEEN_IDS, serialized)
                .apply()
            return true
        }
    }

    private fun getValidAccessToken(): String? {
        val flutterPrefs = getSharedPreferences(FLUTTER_PREFS_NAME, Context.MODE_PRIVATE)
        val raw = flutterPrefs.getString(FLUTTER_TOKEN_KEY, null) ?: return null
        val pair = parseTokenPair(raw) ?: return null
        if (isNotExpired(pair.expiresAtEpochSec)) {
            return pair.token
        }
        return refreshAccessToken(force = false) ?: pair.token
    }

    private fun refreshAccessToken(force: Boolean): String? {
        synchronized(tokenRefreshLock) {
            val flutterPrefs = getSharedPreferences(FLUTTER_PREFS_NAME, Context.MODE_PRIVATE)
            val raw = flutterPrefs.getString(FLUTTER_TOKEN_KEY, null) ?: return null
            val current = parseTokenPair(raw) ?: return null
            if (!force && isNotExpired(current.expiresAtEpochSec)) {
                return current.token
            }
            val refreshToken = current.refreshToken?.takeIf { it.isNotBlank() } ?: return null

            val serverUrl = getServerUrl().trimEnd('/')
            val bodyJson = JSONObject()
                .put("grant_type", "refresh_token")
                .put("refresh_token", refreshToken)
                .toString()

            val request = Request.Builder()
                .url("$serverUrl/stargate/auth/token")
                .header("Accept", "application/json")
                .post(bodyJson.toRequestBody("application/json; charset=utf-8".toMediaType()))
                .build()

            return try {
                pollClient.newCall(request).execute().use { response ->
                    if (!response.isSuccessful) return null
                    val respText = response.body?.string() ?: return null
                    val data = JSONObject(respText)
                    val nextToken = data.optString("token", "").takeIf { it.isNotBlank() }
                        ?: return null
                    val nextRefresh = data.optString("refresh_token", "").takeIf { it.isNotBlank() }
                        ?: refreshToken
                    val now = Instant.now()
                    val expiresIn = data.optLong("expires_in", -1L)
                    val refreshExpiresIn = data.optLong("refresh_expires_in", -1L)

                    val stored = JSONObject().apply {
                        put("token", nextToken)
                        put("refresh_token", nextRefresh)
                        if (expiresIn > 0) {
                            put("expires_at", now.plusSeconds(expiresIn).toString())
                        }
                        if (refreshExpiresIn > 0) {
                            put("refresh_expires_at", now.plusSeconds(refreshExpiresIn).toString())
                        }
                    }
                    flutterPrefs.edit().putString(FLUTTER_TOKEN_KEY, stored.toString()).apply()
                    Log.i(TAG, "Refreshed access token in background service")
                    nextToken
                }
            } catch (e: Exception) {
                Log.w(TAG, "Background token refresh failed: ${e.message}")
                null
            }
        }
    }

    private data class StoredTokenPair(
        val token: String,
        val refreshToken: String?,
        val expiresAtEpochSec: Long?,
    )

    private fun parseTokenPair(raw: String): StoredTokenPair? {
        return try {
            val trimmed = raw.trim()
            if (!trimmed.startsWith("{")) {
                return StoredTokenPair(trimmed, null, decodeJwtExp(trimmed))
            }
            val obj = JSONObject(trimmed)
            val token = obj.optString("token", "").ifBlank { obj.optString("access_token", "") }
            if (token.isBlank()) return null
            val refresh = obj.optString("refresh_token", "").takeIf { it.isNotBlank() }
            val expiresAtStr = obj.optString("expires_at", "").takeIf { it.isNotBlank() }
            val expSec = expiresAtStr?.let {
                try {
                    Instant.parse(it).epochSecond
                } catch (_: Exception) {
                    null
                }
            } ?: decodeJwtExp(token)
            StoredTokenPair(token, refresh, expSec)
        } catch (_: Exception) {
            null
        }
    }

    private fun decodeJwtExp(jwt: String): Long? {
        return try {
            val parts = jwt.split('.')
            if (parts.size < 2) return null
            val decoded = String(
                Base64.decode(parts[1], Base64.URL_SAFE or Base64.NO_PADDING or Base64.NO_WRAP),
                Charsets.UTF_8,
            )
            val exp = JSONObject(decoded).optLong("exp", -1L)
            if (exp > 0) exp else null
        } catch (_: Exception) {
            null
        }
    }

    private fun isNotExpired(expiresAtEpochSec: Long?): Boolean {
        if (expiresAtEpochSec == null) return true
        return expiresAtEpochSec > (Instant.now().epochSecond + TOKEN_EXPIRY_SKEW_SECONDS)
    }

    private fun sleepInterruptibly(millis: Long) {
        try {
            Thread.sleep(millis)
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
        }
    }
}
