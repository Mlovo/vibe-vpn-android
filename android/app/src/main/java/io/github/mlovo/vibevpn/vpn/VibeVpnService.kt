package io.github.mlovo.vibevpn.vpn

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.IpPrefix
import android.net.Network
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.os.Process
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import io.github.mlovo.vibevpn.R
import io.github.mlovo.vibevpn.core.BoxClient
import io.github.mlovo.vibevpn.core.SafeLog
import io.github.mlovo.vibevpn.core.quietly
import io.github.mlovo.vibevpn.core.libbox.BridgeOptions
import io.github.mlovo.vibevpn.core.libbox.BridgeSession
import io.github.mlovo.vibevpn.core.libbox.CommandServer
import io.github.mlovo.vibevpn.core.libbox.CommandServerHandler
import io.github.mlovo.vibevpn.core.libbox.ConnectionOwner
import io.github.mlovo.vibevpn.core.libbox.InterfaceUpdateListener
import io.github.mlovo.vibevpn.core.libbox.Libbox
import io.github.mlovo.vibevpn.core.libbox.LocalDNSTransport
import io.github.mlovo.vibevpn.core.libbox.NeighborUpdateListener
import io.github.mlovo.vibevpn.core.libbox.NetworkInterfaceIterator
import io.github.mlovo.vibevpn.core.libbox.Notification as BoxNotification
import io.github.mlovo.vibevpn.core.libbox.OverrideOptions
import io.github.mlovo.vibevpn.core.libbox.PlatformInterface
import io.github.mlovo.vibevpn.core.libbox.PlatformUser
import io.github.mlovo.vibevpn.core.libbox.ShellSession
import io.github.mlovo.vibevpn.core.libbox.StringIterator
import io.github.mlovo.vibevpn.core.libbox.SystemProxyStatus
import io.github.mlovo.vibevpn.core.libbox.TunOptions
import io.github.mlovo.vibevpn.core.libbox.WIFIState
import io.github.mlovo.vibevpn.core.mobile.Mobile
import io.github.mlovo.vibevpn.ui.MainActivity
import java.net.InetAddress
import java.net.InetSocketAddress
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

/**
 * The VPN. Runs in `:vpn`; the config comes only from Go (`Mobile.buildConfig`, Platform=android),
 * libbox runs it behind a command server on a private unix socket that the UI talks to.
 */
class VibeVpnService : VpnService(), PlatformInterface, CommandServerHandler {

    private val worker = Executors.newSingleThreadExecutor()
    private lateinit var cm: ConnectivityManager
    private lateinit var monitor: NetworkMonitor
    private var resolver: LocalResolver? = null

    private var server: CommandServer? = null
    private var tun: ParcelFileDescriptor? = null
    private var statusClient: BoxClient? = null

    @Volatile
    private var showSpeed = false

    override fun onCreate() {
        super.onCreate()
        cm = getSystemService(ConnectivityManager::class.java)
        monitor = NetworkMonitor(cm) { network -> setUnderlyingNetworks(network?.let { arrayOf<Network>(it) }) }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) resolver = LocalResolver(monitor)
        createChannel()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            worker.execute { stopVpn(null) }
            return START_NOT_STICKY
        }
        // ACTION_START from the app/tile, or android.net.VpnService from always-on VPN
        if (!startForegroundCompat(buildNotification(getString(R.string.notification_connecting)))) {
            stopSelf()
            return START_NOT_STICKY
        }
        worker.execute { startVpn() }
        return START_NOT_STICKY
    }

    override fun onRevoke() {
        // another VPN took over, or the user revoked us in system settings
        worker.execute { stopVpn(null) }
    }

    override fun onDestroy() {
        quietly { worker.submit { stopVpn(null) }.get(5, TimeUnit.SECONDS) }
        worker.shutdown()
        monitor.close()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) resolver?.close()
        super.onDestroy()
    }

    private fun startVpn() {
        if (server != null) return
        VpnState.write(this, VpnStatus(VpnPhase.STARTING))
        try {
            val config = Mobile.buildConfig("")
            val s = Libbox.newCommandServer(this, this)
            server = s
            s.start()
            s.startOrReloadService(config, OverrideOptions())
            VpnState.write(this, VpnStatus(VpnPhase.CONNECTED))
            SafeLog.i("vpn started")
            startStatusUpdates()
        } catch (e: Exception) {
            SafeLog.e("vpn start failed", e)
            stopVpn(SafeLog.mask(e.message ?: e.javaClass.simpleName))
        }
    }

    private fun stopVpn(error: String?) {
        if (server == null && tun == null && error == null) {
            // nothing running (or already stopped): keep the last state, it may carry an error
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
            return
        }
        VpnState.write(this, VpnStatus(VpnPhase.STOPPING))
        showSpeed = false // a status tick already in flight must not re-post the notification
        statusClient?.disconnect()
        statusClient = null
        server?.let { s ->
            try {
                s.closeService()
            } catch (e: Exception) {
                SafeLog.w("closeService", e)
            }
            quietly { s.close() }
        }
        server = null
        quietly { tun?.close() }
        tun = null
        monitor.stop()
        VpnState.write(this, VpnStatus(VpnPhase.STOPPED, error))
        stopForeground(STOP_FOREGROUND_REMOVE)
        getSystemService(NotificationManager::class.java).cancel(NOTIFICATION_ID)
        stopSelf()
        SafeLog.i("vpn stopped")
    }

    private fun startStatusUpdates() {
        val nm = getSystemService(NotificationManager::class.java)
        showSpeed = true
        val client = BoxClient(withLogs = false, onTraffic = { t ->
            if (showSpeed) {
                val text = getString(R.string.notification_speed, Libbox.formatBytes(t.up), Libbox.formatBytes(t.down))
                nm.notify(NOTIFICATION_ID, buildNotification(text))
            }
        })
        statusClient = client
        runCatching { client.connect() }.onFailure { SafeLog.w("status client", it) }
    }

    // --- foreground service ---

    /**
     * targetSdk 36 requires a foreground service type. The docs reserve `systemExempted` for
     * "VPN apps (configured using Settings > Network & Internet > VPN)", which a prepared
     * VpnService is; if the system still refuses it (ForegroundServiceTypeNotAllowedException)
     * we fall back to `specialUse` (subtype "vpn" in the manifest). Both are declared there.
     */
    private fun startForegroundCompat(notification: Notification): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) {
            startForeground(NOTIFICATION_ID, notification)
            return true
        }
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_MANIFEST)
            return true
        }
        return try {
            startForeground(NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_SYSTEM_EXEMPTED)
            true
        } catch (e: RuntimeException) {
            SafeLog.w("systemExempted refused, using specialUse", e)
            runCatching {
                startForeground(NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
            }.onFailure { SafeLog.e("foreground start refused", it) }.isSuccess
        }
    }

    private fun createChannel() {
        val channel = NotificationChannel(CHANNEL_ID, getString(R.string.notification_channel), NotificationManager.IMPORTANCE_LOW)
        getSystemService(NotificationManager::class.java).createNotificationChannel(channel)
    }

    private fun buildNotification(text: String): Notification {
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE,
        )
        val stop = PendingIntent.getService(
            this, 1, Intent(this, VibeVpnService::class.java).setAction(ACTION_STOP), PendingIntent.FLAG_IMMUTABLE,
        )
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_tile)
            .setContentTitle(getString(R.string.app_name))
            .setContentText(text)
            .setContentIntent(open)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setSilent(true)
            .addAction(0, getString(R.string.btn_disconnect), stop)
            .build()
    }

    // --- PlatformInterface ---

    override fun openTun(options: TunOptions): Int {
        if (prepare(this) != null) throw IllegalStateException("android: missing VPN permission")
        val builder = Builder().setSession(getString(R.string.app_name)).setMtu(options.mtu)
        val inet4 = options.inet4Address.toList()
        val inet6 = options.inet6Address.toList()
        inet4.forEach { builder.addAddress(it.address(), it.prefix()) }
        inet6.forEach { builder.addAddress(it.address(), it.prefix()) }
        if (options.autoRoute) {
            options.dnsServerAddress.toList().forEach { builder.addDnsServer(it) }
            val routes4 = options.inet4RouteAddress.toList()
            if (routes4.isEmpty()) builder.addRoute("0.0.0.0", 0) else routes4.forEach { builder.addRoute(it.address(), it.prefix()) }
            if (inet6.isNotEmpty()) {
                val routes6 = options.inet6RouteAddress.toList()
                if (routes6.isEmpty()) builder.addRoute("::", 0) else routes6.forEach { builder.addRoute(it.address(), it.prefix()) }
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                (options.inet4RouteExcludeAddress.toList() + options.inet6RouteExcludeAddress.toList()).forEach {
                    builder.excludeRoute(IpPrefix(InetAddress.getByName(it.address()), it.prefix()))
                }
            }
            options.includePackage.toList().forEach { pkg ->
                quietly { builder.addAllowedApplication(pkg) }
            }
            options.excludePackage.toList().forEach { pkg ->
                quietly { builder.addDisallowedApplication(pkg) }
            }
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) builder.setMetered(false)
        monitor.current?.let { builder.setUnderlyingNetworks(arrayOf(it)) }
        val pfd = builder.establish() ?: throw IllegalStateException("android: VPN permission revoked")
        tun = pfd
        return pfd.fd
    }

    override fun usePlatformAutoDetectInterfaceControl(): Boolean = true

    override fun autoDetectInterfaceControl(fd: Int) {
        if (!protect(fd)) throw IllegalStateException("protect failed")
    }

    override fun findConnectionOwner(
        ipProtocol: Int,
        sourceAddress: String,
        sourcePort: Int,
        destinationAddress: String,
        destinationPort: Int,
    ): ConnectionOwner {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) {
            // no owner lookup before API 29: package_name rules simply do not match
            throw UnsupportedOperationException("connection owner lookup needs Android 10+")
        }
        val uid = cm.getConnectionOwnerUid(
            ipProtocol,
            InetSocketAddress(sourceAddress, sourcePort),
            InetSocketAddress(destinationAddress, destinationPort),
        )
        if (uid == Process.INVALID_UID) throw IllegalStateException("connection owner not found")
        val packages = packageManager.getPackagesForUid(uid)?.toList().orEmpty()
        return ConnectionOwner().apply {
            userId = uid
            userName = packageManager.getNameForUid(uid).orEmpty()
            setAndroidPackageNames(StringListIterator(packages))
        }
    }

    override fun startDefaultInterfaceMonitor(listener: InterfaceUpdateListener) = monitor.start(listener)
    override fun closeDefaultInterfaceMonitor(listener: InterfaceUpdateListener) = monitor.stop()
    override fun getInterfaces(): NetworkInterfaceIterator = InterfaceListIterator(monitor.interfaces())
    override fun localDNSTransport(): LocalDNSTransport? = resolver
    override fun underNetworkExtension(): Boolean = false
    override fun includeAllNetworks(): Boolean = false
    override fun readWIFIState(): WIFIState? = null
    override fun clearDNSCache() {}
    override fun registerMyInterface(name: String?) {}
    override fun sendNotification(notification: BoxNotification?) {}
    override fun cancelNotification(identifier: String?, typeID: Int) {}
    override fun startNeighborMonitor(listener: NeighborUpdateListener?) {}
    override fun closeNeighborMonitor(listener: NeighborUpdateListener?) {}
    override fun usePlatformShell(): Boolean = false
    override fun checkPlatformShell() = throw UnsupportedOperationException()
    override fun openShellSession(
        user: PlatformUser?, command: String?, environ: StringIterator?, term: String?, rows: Int, cols: Int,
    ): ShellSession = throw UnsupportedOperationException()
    override fun lookupUser(username: String?): PlatformUser = throw UnsupportedOperationException()
    override fun lookupSFTPServer(): String = throw UnsupportedOperationException()
    override fun readSystemSSHHostKey(): String = throw UnsupportedOperationException()
    override fun tailscaleHostname(): String = ""
    override fun usePlatformBridge(): Boolean = false
    override fun createBridge(options: BridgeOptions?): BridgeSession = throw UnsupportedOperationException()

    // --- CommandServerHandler ---

    override fun serviceStop() {
        worker.execute { stopVpn(null) }
    }

    override fun serviceReload() {
        worker.execute {
            runCatching { server?.startOrReloadService(Mobile.buildConfig(""), OverrideOptions()) }
                .onFailure { SafeLog.e("reload failed", it) }
        }
    }

    override fun getSystemProxyStatus(): SystemProxyStatus = SystemProxyStatus()
    override fun setSystemProxyEnabled(enabled: Boolean) {}
    override fun triggerNativeCrash() = throw UnsupportedOperationException()
    override fun writeDebugMessage(message: String?) {
        SafeLog.i(message.orEmpty())
    }
    override fun connectSSHAgent(): Int = throw UnsupportedOperationException()

    companion object {
        const val ACTION_START = "io.github.mlovo.vibevpn.START"
        const val ACTION_STOP = "io.github.mlovo.vibevpn.STOP"
        private const val CHANNEL_ID = "vpn"
        private const val NOTIFICATION_ID = 1

        fun start(context: Context) {
            ContextCompat.startForegroundService(
                context, Intent(context, VibeVpnService::class.java).setAction(ACTION_START),
            )
        }

        fun stop(context: Context) {
            context.startService(Intent(context, VibeVpnService::class.java).setAction(ACTION_STOP))
        }
    }
}
