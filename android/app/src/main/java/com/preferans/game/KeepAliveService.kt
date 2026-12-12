package com.preferans.game

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.net.wifi.WifiManager
import android.os.Build
import android.os.IBinder
import android.os.PowerManager

/**
 * Служба переднего плана на время партии и сбора игроков в комнате: пока игрок за столом, процесс не усыпляют при
 * блокировке экрана или сворачивании (свёрнутое приложение продолжает разговор), а Wi-Fi и процессор не переходят в
 * экономный режим. Без неё на телефоне ведущего связь со всеми
 * участниками рвалась разом (тайм-аут «нет ответа канала» у всех игроков одновременно).
 */
class KeepAliveService : Service() {
    private var wifiLock: WifiManager.WifiLock? = null
    private var wakeLock: PowerManager.WakeLock? = null
    private var multicastLock: WifiManager.MulticastLock? = null

    companion object {
        // Состояние службы для журнала: пауза приложения при живых блокировках указывает на систему, а не на нашу службу.
        @Volatile var running = false
        @Volatile var wakeHeld = false
        @Volatile var wifiHeld = false
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val channelId = "keepalive"
        val manager = getSystemService(NOTIFICATION_SERVICE) as NotificationManager
        if (Build.VERSION.SDK_INT >= 26) {
            manager.createNotificationChannel(
                NotificationChannel(channelId, intent?.getStringExtra("channel") ?: "Preferans", NotificationManager.IMPORTANCE_LOW)
            )
        }
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_REORDER_TO_FRONT),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        val builder = if (Build.VERSION.SDK_INT >= 26) Notification.Builder(this, channelId) else @Suppress("DEPRECATION") Notification.Builder(this)
        val notification = builder
            .setSmallIcon(applicationInfo.icon)
            .setContentTitle(intent?.getStringExtra("title") ?: "Preferans")
            .setContentText(intent?.getStringExtra("text") ?: "")
            .setContentIntent(open)
            .setOngoing(true)
            .build()
        if (Build.VERSION.SDK_INT >= 29) {
            // Тип «микрофон» нужен, чтобы звук не пропадал при свёрнутом приложении. Его можно объявить, только когда
            // разрешение на запись звука уже выдано (иначе SecurityException): после выдачи служба перезапускается.
            var type = ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
            if (Build.VERSION.SDK_INT >= 30 && checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED)
                type = type or ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE
            try {
                startForeground(1, notification, type)
            } catch (e: Exception) {
                startForeground(1, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
            }
        } else startForeground(1, notification)
        running = true
        acquireLocks()
        wakeHeld = wakeLock?.isHeld == true
        wifiHeld = wifiLock?.isHeld == true
        return START_NOT_STICKY
    }

    @Suppress("DEPRECATION")
    private fun acquireLocks() {
        try {
            if (wifiLock?.isHeld != true) {
                val wifi = applicationContext.getSystemService(Context.WIFI_SERVICE) as WifiManager
                val mode = if (Build.VERSION.SDK_INT >= 29) WifiManager.WIFI_MODE_FULL_LOW_LATENCY else WifiManager.WIFI_MODE_FULL_HIGH_PERF
                wifiLock = wifi.createWifiLock(mode, "preferans:wifi").apply { setReferenceCounted(false); acquire() }
            }
        } catch (_: Exception) {}
        try {
            // Без неё Wi-Fi при погашенном экране отбрасывает широковещательные пакеты, а по ним соседи находят друг друга без интернета.
            if (multicastLock?.isHeld != true) {
                val wifi = applicationContext.getSystemService(Context.WIFI_SERVICE) as WifiManager
                multicastLock = wifi.createMulticastLock("preferans:lan").apply { setReferenceCounted(false); acquire() }
            }
        } catch (_: Exception) {}
        try {
            if (wakeLock?.isHeld != true) {
                val power = getSystemService(POWER_SERVICE) as PowerManager
                // Не дольше 6 часов: партия не длится дольше, а забытая блокировка не посадит батарею.
                wakeLock = power.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "preferans:game").apply {
                    setReferenceCounted(false)
                    acquire(6 * 60 * 60 * 1000L)
                }
            }
        } catch (_: Exception) {}
    }

    private fun releaseLocks() {
        try { wifiLock?.takeIf { it.isHeld }?.release() } catch (_: Exception) {}
        try { wakeLock?.takeIf { it.isHeld }?.release() } catch (_: Exception) {}
        try { multicastLock?.takeIf { it.isHeld }?.release() } catch (_: Exception) {}
        multicastLock = null
        wifiLock = null
        wakeLock = null
        wakeHeld = false
        wifiHeld = false
    }

    // Android 15 ограничивает службы типа dataSync шестью часами в сутки: останавливаемся, а не падаем.
    override fun onTimeout(startId: Int, fgsType: Int) {
        stopSelf()
    }

    override fun onDestroy() {
        running = false
        releaseLocks()
        super.onDestroy()
    }
}
