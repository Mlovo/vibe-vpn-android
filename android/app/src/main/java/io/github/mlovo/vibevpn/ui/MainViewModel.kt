package io.github.mlovo.vibevpn.ui

import android.app.Application
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import androidx.core.content.ContextCompat
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import io.github.mlovo.vibevpn.core.BoxClient
import io.github.mlovo.vibevpn.core.SafeLog
import io.github.mlovo.vibevpn.core.quietly
import io.github.mlovo.vibevpn.core.Traffic
import io.github.mlovo.vibevpn.core.mobile.Mobile
import io.github.mlovo.vibevpn.vpn.VibeVpnService
import io.github.mlovo.vibevpn.vpn.VpnPhase
import io.github.mlovo.vibevpn.vpn.VpnState
import io.github.mlovo.vibevpn.vpn.VpnStatus
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import org.json.JSONObject

data class NodeItem(val id: String, val name: String, val protocol: String)

data class UiState(
    val nodes: List<NodeItem> = emptyList(),
    val activeId: String = "",
    val status: VpnStatus = VpnStatus(VpnPhase.STOPPED),
    val traffic: Traffic = Traffic(),
    val logs: List<String> = emptyList(),
    val message: String? = null,
    val busy: Boolean = false,
)

class MainViewModel(app: Application) : AndroidViewModel(app) {
    private val _state = MutableStateFlow(UiState(status = VpnState.read(app)))
    val state: StateFlow<UiState> = _state.asStateFlow()

    @Volatile
    private var client: BoxClient? = null

    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) = refreshStatus()
    }

    init {
        ContextCompat.registerReceiver(app, receiver, IntentFilter(VpnState.ACTION_CHANGED), ContextCompat.RECEIVER_NOT_EXPORTED)
        loadNodes()
        viewModelScope.launch(Dispatchers.IO) { clientLoop() }
    }

    override fun onCleared() {
        quietly { getApplication<Application>().unregisterReceiver(receiver) }
        client?.disconnect()
    }

    fun refreshStatus() {
        _state.update { it.copy(status = VpnState.read(getApplication())) }
    }

    fun addLink(link: String) = io {
        Mobile.parseLink(link)
        loadNodesNow()
        _state.update { it.copy(message = null) }
    }

    fun generateWarp() = io {
        Mobile.generateWarp("AmneziaWG")
        loadNodesNow()
    }

    fun select(id: String) = io {
        Mobile.setActiveNode(id)
        _state.update { it.copy(activeId = id) }
    }

    fun connect() = VibeVpnService.start(getApplication())

    fun disconnect() = VibeVpnService.stop(getApplication())

    fun clearLogs() {
        client?.requestClearLogs()
        _state.update { it.copy(logs = emptyList()) }
    }

    fun showMessage(text: String?) = _state.update { it.copy(message = text) }

    private fun loadNodes() = io { loadNodesNow() }

    private fun loadNodesNow() {
        val json = JSONObject(Mobile.listNodes())
        val arr = json.getJSONArray("nodes")
        val nodes = List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            NodeItem(o.getString("id"), o.optString("name"), o.optString("protocol"))
        }
        val active = json.optString("active_id").ifEmpty { nodes.firstOrNull()?.id.orEmpty() }
        _state.update { it.copy(nodes = nodes, activeId = active) }
    }

    private fun io(block: () -> Unit) {
        viewModelScope.launch(Dispatchers.IO) {
            _state.update { it.copy(busy = true) }
            runCatching(block).onFailure { e ->
                SafeLog.w("action failed", e)
                _state.update { it.copy(message = SafeLog.mask(e.message ?: e.javaClass.simpleName)) }
            }
            _state.update { it.copy(busy = false) }
        }
    }

    /** Keeps a command client attached while the core runs: status, speed and logs. */
    private suspend fun clientLoop() {
        while (viewModelScope.isActive) {
            val running = _state.value.status.phase == VpnPhase.CONNECTED
            if (running && client == null) {
                lateinit var c: BoxClient
                c = BoxClient(
                    withLogs = true,
                    // called on a Go thread: do not call back into libbox from here
                    onConnected = { up ->
                        if (!up) dropped(c)
                    },
                    onTraffic = { t -> _state.update { it.copy(traffic = t) } },
                    onLogs = { lines, reset ->
                        _state.update { s -> s.copy(logs = if (reset) emptyList() else (s.logs + lines).takeLast(MAX_LOGS)) }
                    },
                )
                client = c
                runCatching { c.connect() }.onFailure { dropClient(); refreshStatus() }
            } else if (!running && client != null) {
                dropClient()
            }
            delay(1_000)
        }
    }

    /** The core went away (stopped or `:vpn` died, which sends no broadcast): re-read the phase. */
    private fun dropped(c: BoxClient) {
        if (client !== c) return // a stale callback from an earlier client
        client = null
        _state.update { it.copy(traffic = Traffic()) }
        refreshStatus()
    }

    private fun dropClient() {
        client?.disconnect()
        client = null
        _state.update { it.copy(traffic = Traffic()) }
    }

    private companion object {
        const val MAX_LOGS = 500
    }
}
