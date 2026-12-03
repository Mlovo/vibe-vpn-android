package io.github.mlovo.vibevpn.vpn

import io.github.mlovo.vibevpn.core.quietly
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.net.VpnService
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import androidx.core.content.ContextCompat
import io.github.mlovo.vibevpn.R
import io.github.mlovo.vibevpn.ui.MainActivity

class VpnTileService : TileService() {
    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) = refresh()
    }

    override fun onStartListening() {
        ContextCompat.registerReceiver(this, receiver, IntentFilter(VpnState.ACTION_CHANGED), ContextCompat.RECEIVER_NOT_EXPORTED)
        refresh()
    }

    override fun onStopListening() {
        quietly { unregisterReceiver(receiver) }
    }

    override fun onClick() {
        when (VpnState.read(this).phase) {
            VpnPhase.CONNECTED, VpnPhase.STARTING -> VibeVpnService.stop(this)
            VpnPhase.STOPPING -> Unit
            VpnPhase.STOPPED -> if (VpnService.prepare(this) == null) {
                VibeVpnService.start(this)
            } else {
                openApp() // the VPN consent dialog needs an activity
            }
        }
    }

    private fun openApp() {
        val intent = Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startActivityAndCollapse(PendingIntent.getActivity(this, 0, intent, PendingIntent.FLAG_IMMUTABLE))
        } else {
            @Suppress("DEPRECATION", "StartActivityAndCollapseDeprecated")
            startActivityAndCollapse(intent)
        }
    }

    private fun refresh() {
        val tile = qsTile ?: return
        val phase = VpnState.read(this).phase
        tile.state = when (phase) {
            VpnPhase.CONNECTED, VpnPhase.STARTING -> Tile.STATE_ACTIVE // clickable: tap cancels a hung start
            VpnPhase.STOPPED -> Tile.STATE_INACTIVE
            VpnPhase.STOPPING -> Tile.STATE_UNAVAILABLE
        }
        tile.label = getString(R.string.app_name)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = getString(
                when (phase) {
                    VpnPhase.CONNECTED -> R.string.status_connected
                    VpnPhase.STARTING -> R.string.status_connecting
                    VpnPhase.STOPPING -> R.string.status_disconnecting
                    VpnPhase.STOPPED -> R.string.status_disconnected
                },
            )
        }
        tile.updateTile()
    }
}
