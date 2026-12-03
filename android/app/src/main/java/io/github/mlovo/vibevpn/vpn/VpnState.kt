package io.github.mlovo.vibevpn.vpn

import android.app.ActivityManager
import android.content.Context
import android.content.Intent
import java.io.File

enum class VpnPhase { STOPPED, STARTING, CONNECTED, STOPPING }

data class VpnStatus(val phase: VpnPhase, val error: String? = null)

/**
 * Connection phase shared between processes: `:vpn` writes a private file and pings the app with
 * a package-local broadcast. Readers treat the phase as STOPPED when `:vpn` is not running, so a
 * killed service process never leaves a stale "connected".
 */
object VpnState {
    const val ACTION_CHANGED = "io.github.mlovo.vibevpn.VPN_STATE_CHANGED"
    private const val FILE = "vpn_state"

    fun write(context: Context, status: VpnStatus) {
        val dir = context.filesDir
        val tmp = File(dir, "$FILE.tmp")
        tmp.writeText(status.phase.name + "\n" + (status.error ?: ""))
        tmp.renameTo(File(dir, FILE))
        context.sendBroadcast(Intent(ACTION_CHANGED).setPackage(context.packageName))
    }

    fun read(context: Context): VpnStatus {
        val lines = runCatching { File(context.filesDir, FILE).readLines() }.getOrDefault(emptyList())
        val phase = lines.firstOrNull()?.let { runCatching { VpnPhase.valueOf(it) }.getOrNull() } ?: VpnPhase.STOPPED
        val error = lines.drop(1).joinToString("\n").ifBlank { null }
        if (phase != VpnPhase.STOPPED && !vpnProcessAlive(context)) return VpnStatus(VpnPhase.STOPPED, error)
        return VpnStatus(phase, error)
    }

    private fun vpnProcessAlive(context: Context): Boolean {
        val am = context.getSystemService(ActivityManager::class.java) ?: return false
        val name = context.packageName + ":vpn"
        return am.runningAppProcesses.orEmpty().any { it.processName == name }
    }
}
