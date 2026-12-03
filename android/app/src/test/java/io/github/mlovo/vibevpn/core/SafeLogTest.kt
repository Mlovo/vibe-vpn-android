package io.github.mlovo.vibevpn.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SafeLogTest {
    private fun assertMasked(input: String, vararg secrets: String) {
        val out = SafeLog.mask(input)
        secrets.forEach { assertFalse("leaked '$it' in '$out'", out.contains(it)) }
    }

    @Test
    fun masksNodeLinksAndUrls() {
        assertMasked("added vless://11111111-2222-3333-4444-555555555555@host:443?pbk=abc#name", "11111111", "pbk=abc", "host:443")
        assertMasked("fetch https://panel.example.com/sub/SECRETTOKEN failed", "SECRETTOKEN", "panel.example.com")
        assertMasked("hy2://p4ssw0rd@h:1", "p4ssw0rd")
    }

    @Test
    fun masksKeysPasswordsAndUuids() {
        assertMasked("""{"private_key":"aGVsbG8gd29ybGQ=","password":"hunter2"}""", "aGVsbG8gd29ybGQ=", "hunter2")
        assertMasked("uuid=0a1b2c3d-0000-4000-8000-123456789abc", "0a1b2c3d")
        assertMasked("key bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=", "bmXOC+F1FxEMF9dyiK2H5")
        assertMasked("secret: s3cr3t token=abc123", "s3cr3t", "abc123")
    }

    @Test
    fun keepsOrdinaryText() {
        val line = "inbound/tun[tun-in]: connection to 1.1.1.1:443 established"
        assertTrue(SafeLog.mask(line) == line)
    }

    @Test
    fun stripsAnsiColours() {
        assertEquals("INFO[0057] router: match", SafeLog.mask("\u001B[36mINFO\u001B[0m[0057] router: match"))
    }
}
