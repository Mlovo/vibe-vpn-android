package io.github.mlovo.vibevpn.vpn

import android.net.DnsResolver
import android.os.Build
import android.os.CancellationSignal
import androidx.annotation.RequiresApi
import io.github.mlovo.vibevpn.core.libbox.ExchangeContext
import io.github.mlovo.vibevpn.core.libbox.LocalDNSTransport
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors

/**
 * "local" DNS for the core: system resolver bound to the underlying (non-VPN) network, so
 * lookups for the proxy server itself never loop through the tunnel. API 29+ only; below that
 * the core falls back to the DNS servers reported by getInterfaces.
 */
@RequiresApi(Build.VERSION_CODES.Q)
class LocalResolver(private val monitor: NetworkMonitor) : LocalDNSTransport {
    private val executor = Executors.newCachedThreadPool()

    override fun raw(): Boolean = true

    override fun lookup(ctx: ExchangeContext, network: String, domain: String) {
        throw UnsupportedOperationException("raw DNS only")
    }

    override fun exchange(ctx: ExchangeContext, message: ByteArray) {
        val underlying = monitor.current ?: run {
            ctx.errorCode(RCODE_SERVFAIL)
            return
        }
        val done = CountDownLatch(1)
        val cancel = CancellationSignal()
        ctx.onCancel {
            cancel.cancel() // the resolver will not call back after this
            done.countDown()
        }
        DnsResolver.getInstance().rawQuery(
            underlying,
            message,
            DnsResolver.FLAG_NO_RETRY,
            executor,
            cancel,
            object : DnsResolver.Callback<ByteArray> {
                override fun onAnswer(answer: ByteArray, rcode: Int) {
                    ctx.rawSuccess(answer)
                    done.countDown()
                }

                override fun onError(error: DnsResolver.DnsException) {
                    val errno = (error.cause as? android.system.ErrnoException)?.errno
                    if (errno != null) ctx.errnoCode(errno) else ctx.errorCode(RCODE_SERVFAIL)
                    done.countDown()
                }
            },
        )
        done.await() // the core reads the result right after exchange() returns
    }

    fun close() {
        executor.shutdownNow()
    }

    private companion object {
        const val RCODE_SERVFAIL = 2
    }
}
