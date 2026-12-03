package io.github.mlovo.vibevpn.core

import io.github.mlovo.vibevpn.core.libbox.CommandClient
import io.github.mlovo.vibevpn.core.libbox.CommandClientHandler
import io.github.mlovo.vibevpn.core.libbox.CommandClientOptions
import io.github.mlovo.vibevpn.core.libbox.ConnectionEvents
import io.github.mlovo.vibevpn.core.libbox.DnsQuery
import io.github.mlovo.vibevpn.core.libbox.Libbox
import io.github.mlovo.vibevpn.core.libbox.LogIterator
import io.github.mlovo.vibevpn.core.libbox.OutboundGroupItemIterator
import io.github.mlovo.vibevpn.core.libbox.OutboundGroupIterator
import io.github.mlovo.vibevpn.core.libbox.StatusMessage
import io.github.mlovo.vibevpn.core.libbox.StringIterator

data class Traffic(val up: Long = 0, val down: Long = 0)

/**
 * Command client over the libbox unix socket (no TCP port, see docs/android-core.md).
 * Callbacks arrive on Go threads; log lines are masked before they reach any UI.
 */
class BoxClient(
    private val withLogs: Boolean,
    private val onConnected: (Boolean) -> Unit = {},
    private val onTraffic: (Traffic) -> Unit = {},
    private val onLogs: (List<String>, Boolean) -> Unit = { _, _ -> },
) : CommandClientHandler {
    private var client: CommandClient? = null

    /** Blocks for up to a few seconds while libbox retries the socket; throws if no server. */
    fun connect() {
        val options = CommandClientOptions().apply {
            addCommand(Libbox.CommandStatus)
            if (withLogs) addCommand(Libbox.CommandLog)
            statusInterval = 1_000_000_000L // ns
        }
        val c = Libbox.newCommandClient(this, options)
        c.connect()
        client = c
    }

    fun disconnect() {
        quietly { client?.disconnect() }
        client = null
    }

    /** Asks the core to drop its log buffer; the result arrives via [clearLogs]. */
    fun requestClearLogs() {
        quietly { client?.clearLogs() }
    }

    override fun connected() = onConnected(true)
    override fun disconnected(message: String?) = onConnected(false)
    override fun writeStatus(message: StatusMessage) = onTraffic(Traffic(message.uplink, message.downlink))

    override fun writeLogs(messageList: LogIterator) {
        val lines = buildList { while (messageList.hasNext()) add(SafeLog.mask(messageList.next().message)) }
        onLogs(lines, false)
    }

    override fun clearLogs() = onLogs(emptyList(), true)

    override fun setDefaultLogLevel(level: Int) {}
    override fun writeGroups(message: OutboundGroupIterator?) {}
    override fun writeOutbounds(message: OutboundGroupItemIterator?) {}
    override fun initializeClashMode(modeList: StringIterator?, currentMode: String?) {}
    override fun updateClashMode(newMode: String?) {}
    override fun writeConnectionEvents(events: ConnectionEvents?) {}
    override fun writeDNSQuery(query: DnsQuery?) {}
}
