package io.github.mlovo.vibevpn

import android.app.Application
import io.github.mlovo.vibevpn.core.Core

/** Runs in both the UI process and the `:vpn` process. */
class VibeApp : Application() {
    override fun onCreate() {
        super.onCreate()
        Core.init(this)
    }
}
