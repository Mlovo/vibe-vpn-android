package io.github.mlovo.vibevpn.core

import android.util.Log

/**
 * The only logging entry point. Everything that reaches logcat or the in-app log goes
 * through [mask]: node links, subscription URLs, UUIDs, keys and passwords never leave masked.
 */
object SafeLog {
    private const val TAG = "VibeVPN"

    private val patterns = listOf(
        // sing-box colours its log lines
        Regex("""\u001B\[[0-9;]*m""") to "",
        // node links and any URL (subscription URLs carry tokens in path/query)
        Regex("""\b([a-zA-Z][a-zA-Z0-9+.-]{1,15})://\S+""") to "$1://***",
        Regex("""\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b""") to "<uuid>",
        Regex(
            """(?i)\b(private[_-]?key|public[_-]?key|pre[_-]?shared[_-]?key|password|passwd|uuid|secret|token|pbk|sid|auth)(["']?\s*[:=]\s*["']?)[^\s"',}]+""",
        ) to "$1$2***",
        // long base64 blobs: WireGuard keys, base64 subscriptions
        Regex("""[A-Za-z0-9+/_-]{32,}={0,2}""") to "<redacted>",
    )

    fun mask(text: String): String = patterns.fold(text) { acc, (re, repl) -> re.replace(acc, repl) }

    fun i(message: String) {
        Log.i(TAG, mask(message))
    }

    fun w(message: String, error: Throwable? = null) {
        Log.w(TAG, mask(message + (error?.let { ": ${it.message}" } ?: "")))
    }

    fun e(message: String, error: Throwable? = null) {
        Log.e(TAG, mask(message + (error?.let { ": ${it.message}" } ?: "")))
    }
}

/** Best-effort cleanup call whose failure does not matter (closing, unregistering). */
inline fun quietly(block: () -> Unit) {
    try {
        block()
    } catch (_: Exception) {
    }
}
