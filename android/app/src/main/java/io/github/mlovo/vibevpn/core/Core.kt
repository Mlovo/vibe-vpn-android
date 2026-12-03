package io.github.mlovo.vibevpn.core

import android.content.Context
import io.github.mlovo.vibevpn.core.libbox.Libbox
import io.github.mlovo.vibevpn.core.libbox.SetupOptions
import io.github.mlovo.vibevpn.core.mobile.Mobile
import java.io.File
import java.io.RandomAccessFile
import java.security.SecureRandom

/** Go side initialisation; called once per process from [io.github.mlovo.vibevpn.VibeApp]. */
object Core {
    fun init(context: Context) {
        val files = context.filesDir
        Mobile.init(files.absolutePath)
        val base = File(files, "box").apply { mkdirs() }
        val work = File(base, "work").apply { mkdirs() }
        Libbox.setup(
            SetupOptions().apply {
                basePath = base.absolutePath // command.sock lives here: app-private, no TCP port
                workingPath = work.absolutePath
                tempPath = context.cacheDir.absolutePath
                commandServerListenPort = 0
                commandServerSecret = commandSecret(files)
                fixAndroidStack = true
                logMaxLines = 3000
            },
        )
    }

    /**
     * Shared by the UI and `:vpn` processes, so it lives in a private file. An exclusive file lock
     * makes two processes racing on first start agree on one value (SELinux forbids hard links).
     */
    private fun commandSecret(dir: File): String {
        val target = File(dir, "command.secret")
        RandomAccessFile(File(dir, "command.secret.lock"), "rw").channel.use { ch ->
            ch.lock().use {
                if (target.length() == 0L) {
                    val bytes = ByteArray(32).also { SecureRandom().nextBytes(it) }
                    target.writeText(bytes.joinToString("") { "%02x".format(it) })
                }
                return target.readText().trim()
            }
        }
    }
}
