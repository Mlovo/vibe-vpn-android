package io.github.mlovo.vibevpn.core

import android.content.Context
import io.github.mlovo.vibevpn.core.libbox.Libbox
import io.github.mlovo.vibevpn.core.libbox.SetupOptions
import io.github.mlovo.vibevpn.core.mobile.Mobile
import java.io.File
import java.nio.file.FileAlreadyExistsException
import java.nio.file.Files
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
     * Shared by the UI and `:vpn` processes, so it lives in a private file. Created with a hard
     * link so that two processes racing on first start agree on one value.
     */
    private fun commandSecret(dir: File): String {
        val target = File(dir, "command.secret")
        if (!target.exists()) {
            val bytes = ByteArray(32).also { SecureRandom().nextBytes(it) }
            val tmp = File.createTempFile("secret", ".tmp", dir)
            try {
                tmp.writeText(bytes.joinToString("") { "%02x".format(it) })
                Files.createLink(target.toPath(), tmp.toPath())
            } catch (_: FileAlreadyExistsException) {
                // the other process won the race
            } finally {
                tmp.delete()
            }
        }
        return target.readText().trim()
    }
}
