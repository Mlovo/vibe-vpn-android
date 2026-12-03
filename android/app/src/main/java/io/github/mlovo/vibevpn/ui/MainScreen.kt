package io.github.mlovo.vibevpn.ui

import android.content.ClipboardManager
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.mlovo.vibevpn.R
import io.github.mlovo.vibevpn.core.libbox.Libbox
import io.github.mlovo.vibevpn.vpn.VpnPhase

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MainScreen(viewModel: MainViewModel, onConnect: () -> Unit) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    var showLogs by rememberSaveable { mutableStateOf(false) }
    var showSettings by rememberSaveable { mutableStateOf(false) }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.app_name)) },
                actions = {
                    TextButton(onClick = { showLogs = true }) { Text(stringResource(R.string.btn_logs)) }
                    TextButton(onClick = { showSettings = true }) { Text(stringResource(R.string.nav_settings)) }
                },
            )
        },
    ) { padding ->
        Column(
            modifier = Modifier.fillMaxSize().padding(padding).padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            StatusCard(state, onConnect = onConnect, onDisconnect = viewModel::disconnect)
            AddNodeRow(onAdd = viewModel::addLink, onWarp = viewModel::generateWarp, busy = state.busy)
            state.message?.let {
                Text(stringResource(R.string.error_prefix, it), color = MaterialTheme.colorScheme.error)
            }
            Text(stringResource(R.string.active_node_label), style = MaterialTheme.typography.titleSmall)
            if (state.nodes.isEmpty()) {
                Text(stringResource(R.string.no_nodes_add), color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            LazyColumn(modifier = Modifier.weight(1f)) {
                items(state.nodes, key = { it.id }) { node ->
                    Row(
                        modifier = Modifier.fillMaxWidth()
                            .selectable(selected = node.id == state.activeId, onClick = { viewModel.select(node.id) })
                            .padding(vertical = 4.dp),
                    ) {
                        RadioButton(selected = node.id == state.activeId, onClick = null)
                        Column(modifier = Modifier.padding(start = 8.dp)) {
                            Text(node.name.ifBlank { node.protocol })
                            Text(node.protocol, style = MaterialTheme.typography.bodySmall)
                        }
                    }
                }
            }
        }
    }

    if (showLogs) LogDialog(state.logs, onClear = viewModel::clearLogs, onClose = { showLogs = false })
    if (showSettings) {
        AlertDialog(
            onDismissRequest = { showSettings = false },
            title = { Text(stringResource(R.string.nav_settings)) },
            text = { Text(stringResource(R.string.settings_placeholder)) },
            confirmButton = { TextButton(onClick = { showSettings = false }) { Text(stringResource(R.string.btn_close)) } },
        )
    }
}

@Composable
private fun StatusCard(state: UiState, onConnect: () -> Unit, onDisconnect: () -> Unit) {
    val phase = state.status.phase
    Text(
        stringResource(
            when (phase) {
                VpnPhase.CONNECTED -> R.string.status_connected
                VpnPhase.STARTING -> R.string.status_connecting
                VpnPhase.STOPPING -> R.string.status_disconnecting
                VpnPhase.STOPPED -> R.string.status_disconnected
            },
        ),
        style = MaterialTheme.typography.headlineSmall,
    )
    if (phase == VpnPhase.STOPPED) {
        state.status.error?.let { Text(stringResource(R.string.error_prefix, it), color = MaterialTheme.colorScheme.error) }
    }
    Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
        Text(stringResource(R.string.speed_up, Libbox.formatBytes(state.traffic.up)))
        Text(stringResource(R.string.speed_down, Libbox.formatBytes(state.traffic.down)))
    }
    when (phase) {
        VpnPhase.STOPPED -> Button(
            onClick = onConnect,
            enabled = state.nodes.isNotEmpty(),
            modifier = Modifier.fillMaxWidth(),
        ) { Text(stringResource(R.string.btn_connect)) }
        else -> OutlinedButton(
            onClick = onDisconnect,
            enabled = phase != VpnPhase.STOPPING,
            modifier = Modifier.fillMaxWidth(),
        ) { Text(stringResource(R.string.btn_disconnect)) }
    }
}

@Composable
private fun AddNodeRow(onAdd: (String) -> Unit, onWarp: () -> Unit, busy: Boolean) {
    val context = LocalContext.current
    var link by remember { mutableStateOf("") }
    OutlinedTextField(
        value = link,
        onValueChange = { link = it },
        label = { Text(stringResource(R.string.modal_add_node_subtitle), maxLines = 1) },
        placeholder = { Text(stringResource(R.string.node_link_hint)) },
        singleLine = true,
        modifier = Modifier.fillMaxWidth(),
    )
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        Button(enabled = !busy && link.isNotBlank(), onClick = { onAdd(link.trim()); link = "" }) {
            Text(stringResource(R.string.btn_add))
        }
        OutlinedButton(enabled = !busy, onClick = {
            val clip = context.getSystemService(ClipboardManager::class.java)?.primaryClip
            val text = clip?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.coerceToText(context)?.toString()
            if (!text.isNullOrBlank()) onAdd(text.trim())
        }) { Text(stringResource(R.string.btn_paste)) }
        OutlinedButton(enabled = !busy, onClick = onWarp) { Text(stringResource(R.string.btn_warp)) }
    }
}

@Composable
private fun LogDialog(logs: List<String>, onClear: () -> Unit, onClose: () -> Unit) {
    val listState = rememberLazyListState()
    LaunchedEffect(logs.size) { if (logs.isNotEmpty()) listState.scrollToItem(logs.lastIndex) }
    AlertDialog(
        onDismissRequest = onClose,
        title = { Text(stringResource(R.string.modal_logs_title)) },
        text = {
            if (logs.isEmpty()) {
                Text(stringResource(R.string.logs_empty))
            } else {
                SelectionContainer {
                    LazyColumn(state = listState, modifier = Modifier.heightIn(max = 480.dp)) {
                        items(logs) { line -> Text(line, fontFamily = FontFamily.Monospace, fontSize = 11.sp) }
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = onClose) { Text(stringResource(R.string.btn_close)) } },
        dismissButton = { TextButton(onClick = onClear) { Text(stringResource(R.string.btn_clear)) } },
    )
}
