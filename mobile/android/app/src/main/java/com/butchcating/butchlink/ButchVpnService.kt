package com.butchcating.butchlink

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import android.net.ProxyInfo
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import androidx.core.app.NotificationCompat
import mobilecore.Mobilecore

class ButchVpnService : VpnService() {

    companion object {
        const val ACTION_START = "com.butchcating.butchlink.START_VPN"
        const val ACTION_STOP = "com.butchcating.butchlink.STOP_VPN"
        const val EXTRA_HTTP_PORT = "http_port"
        const val EXTRA_SOCKS_PORT = "socks_port"
        private const val CHANNEL_ID = "butch_link_vpn"
        private const val NOTIF_ID = 1001
    }

    private var vpnInterface: ParcelFileDescriptor? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopVpn()
                Mobilecore.disconnect()
                stopSelf()
                return START_NOT_STICKY
            }
            ACTION_START -> {
                val httpPort = intent.getIntExtra(EXTRA_HTTP_PORT, 10809)
                startForeground(NOTIF_ID, buildNotification(httpPort))
                establishVpn(httpPort)
            }
        }
        return START_STICKY
    }

    private fun establishVpn(httpPort: Int) {
        stopVpn()
        val builder = Builder()
            .setSession("Butch Link")
            .setMtu(1500)
            .addAddress("10.88.0.2", 32)
            .addRoute("10.88.0.0", 24)

        try {
            // Prevent SSH tunnel traffic from looping back into our own VPN
            builder.addDisallowedApplication(packageName)
        } catch (_: Exception) {
        }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            builder.setMetered(false)
            builder.setHttpProxy(ProxyInfo.buildDirectProxy("127.0.0.1", httpPort))
        }

        vpnInterface = builder.establish()
    }

    private fun stopVpn() {
        try {
            vpnInterface?.close()
        } catch (_: Exception) {
        }
        vpnInterface = null
        stopForeground(STOP_FOREGROUND_REMOVE)
    }

    override fun onRevoke() {
        super.onRevoke()
        stopVpn()
        Mobilecore.disconnect()
        stopSelf()
    }

    override fun onDestroy() {
        super.onDestroy()
        stopVpn()
    }

    private fun buildNotification(httpPort: Int): Notification {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val channel = NotificationChannel(
                CHANNEL_ID,
                "Butch Link SSH 通道",
                NotificationManager.IMPORTANCE_LOW
            )
            val nm = getSystemService(NotificationManager::class.java)
            nm?.createNotificationChannel(channel)
        }

        val openIntent = PendingIntent.getActivity(
            this, 0,
            Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )

        val stopIntent = PendingIntent.getService(
            this, 1,
            Intent(this, ButchVpnService::class.java).apply { action = ACTION_STOP },
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )

        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setContentTitle("Butch Link 已连接")
            .setContentText("本地 SSH 规则路由运行中 (127.0.0.1:$httpPort)")
            .setSmallIcon(R.mipmap.ic_launcher)
            .setOngoing(true)
            .setContentIntent(openIntent)
            .addAction(0, "断开", stopIntent)
            .build()
    }
}
