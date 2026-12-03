package io.github.mlovo.vibevpn.vpn

import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Build
import android.os.Handler
import android.os.HandlerThread
import io.github.mlovo.vibevpn.core.SafeLog
import io.github.mlovo.vibevpn.core.quietly
import io.github.mlovo.vibevpn.core.libbox.InterfaceUpdateListener
import io.github.mlovo.vibevpn.core.libbox.Libbox
import io.github.mlovo.vibevpn.core.libbox.NetworkInterface as BoxInterface
import java.net.NetworkInterface

/**
 * Tracks the best non-VPN network (the VPN's own network must never be the "default
 * interface", or the core would route into itself) and reports it to libbox.
 */
class NetworkMonitor(
    private val cm: ConnectivityManager,
    private val onUnderlyingChanged: (Network?) -> Unit,
) {
    @Volatile
    var current: Network? = null
        private set

    private var listener: InterfaceUpdateListener? = null
    private var callback: ConnectivityManager.NetworkCallback? = null
    private val thread = HandlerThread("network-monitor").apply { start() }
    private val handler = Handler(thread.looper)

    private val request: NetworkRequest = NetworkRequest.Builder()
        .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
        .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
        .build()

    fun start(listener: InterfaceUpdateListener) {
        this.listener = listener
        val cb = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) = update(network)
            override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) = update(network)
            override fun onLinkPropertiesChanged(network: Network, lp: LinkProperties) = update(network)
            override fun onLost(network: Network) {
                if (network == current) update(null)
            }
        }
        callback = cb
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            cm.registerBestMatchingNetworkCallback(request, cb, handler)
        } else {
            // requestNetwork keeps tracking the best match; before API 31 there is no passive equivalent
            cm.requestNetwork(request, cb, handler)
        }
    }

    fun stop() {
        callback?.let { quietly { cm.unregisterNetworkCallback(it) } }
        callback = null
        listener = null
        current = null
    }

    fun close() {
        stop()
        thread.quitSafely()
    }

    private fun update(network: Network?) {
        current = network
        onUnderlyingChanged(network)
        val l = listener ?: return
        if (network == null) {
            l.updateDefaultInterface("", -1, false, false)
            return
        }
        val lp = cm.getLinkProperties(network) ?: return
        val name = lp.interfaceName ?: return
        val caps = cm.getNetworkCapabilities(network)
        val metered = caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED) != true
        val index = runCatching { NetworkInterface.getByName(name)?.index }.getOrNull() ?: -1
        runCatching { l.updateDefaultInterface(name, index, metered, false) }
            .onFailure { SafeLog.w("updateDefaultInterface failed", it) }
    }

    /** Snapshot of all non-VPN networks for PlatformInterface.getInterfaces. */
    fun interfaces(): List<BoxInterface> {
        @Suppress("DEPRECATION") // allNetworks is the only API that lists every network
        val networks = cm.allNetworks
        return networks.mapNotNull { network ->
            val caps = cm.getNetworkCapabilities(network) ?: return@mapNotNull null
            if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) return@mapNotNull null
            val lp = cm.getLinkProperties(network) ?: return@mapNotNull null
            val name = lp.interfaceName ?: return@mapNotNull null
            val nif = runCatching { NetworkInterface.getByName(name) }.getOrNull()
            BoxInterface().apply {
                this.name = name
                index = nif?.index ?: -1
                mtu = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) lp.mtu else (nif?.mtu ?: 0)
                addresses = StringListIterator(lp.linkAddresses.map { it.toString() })
                dnsServer = StringListIterator(lp.dnsServers.mapNotNull { it.hostAddress })
                type = when {
                    caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> Libbox.InterfaceTypeWIFI
                    caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> Libbox.InterfaceTypeCellular
                    caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> Libbox.InterfaceTypeEthernet
                    else -> Libbox.InterfaceTypeOther
                }
                flags = interfaceFlags(nif)
                metered = !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)
            }
        }
    }

    // Go net.Flags bits: up=1, broadcast=2, loopback=4, pointtopoint=8, multicast=16, running=32
    private fun interfaceFlags(nif: NetworkInterface?): Int {
        if (nif == null) return 0
        var flags = 0
        quietly {
            if (nif.isUp) flags = flags or 1 or 32
            if (nif.isLoopback) flags = flags or 4
            if (nif.isPointToPoint) flags = flags or 8
            if (nif.supportsMulticast()) flags = flags or 16
            if (!nif.isLoopback && !nif.isPointToPoint) flags = flags or 2
        }
        return flags
    }
}
