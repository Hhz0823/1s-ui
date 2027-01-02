package com.onesui.monitor.data

import org.json.JSONObject
import java.net.URI
import java.util.Base64

/** A bound panel: its API base URL, read-only monitor key and optional pinned certificate. */
data class Panel(
    val id: String,
    val name: String,
    val url: String,
    val key: String,
    /** SHA-256 of a self-signed HTTPS certificate the user chose to trust. */
    val certPin: String = "",
    val confirmedHttp: String = "",
) {
    val needsHttpConfirmation: Boolean get() = confirmedHttp != url && PanelUrl.isRemoteHttp(url)
}

object PanelUrl {
    private val loopback = Regex("""localhost|127(?:\.\d{1,3}){3}|::1|0:0:0:0:0:0:0:1""", RegexOption.IGNORE_CASE)

    fun isRemoteHttp(url: String) = url.startsWith("http://") && !loopback.matches(displayHost(url))

    /** Keep reverse-proxy prefixes such as /office/app/ when pasting a panel page. */
    fun normalize(input: String): String? {
        val value = input.trim().substringBefore('#').substringBefore('?')
        if (value.isEmpty()) return null
        val explicit = value.contains("://")
        val uri = runCatching { URI(if (explicit) value else "https://$value") }.getOrNull() ?: return null
        if (uri.host.isNullOrBlank() || uri.rawUserInfo != null || uri.port == 0 || uri.port > 65535) return null
        val scheme = if (!explicit && loopback.matches(uri.host.trim('[', ']'))) "http" else uri.scheme?.lowercase()
        if (scheme != "http" && scheme != "https") return null
        val path = uri.rawPath.orEmpty().trimEnd('/').replace(Regex("/(settings|login|setup)$"), "") + "/"
        val port = if (uri.port > 0) ":${uri.port}" else ""
        val host = if (uri.host.contains(':') && !uri.host.startsWith("[")) "[${uri.host}]" else uri.host
        return "$scheme://$host$port$path"
    }

    fun displayHost(url: String): String = runCatching { URI(url).host?.trim('[', ']') }.getOrNull() ?: url
}

/** The panel encodes "1sui-monitor:" + base64url({"v":1,"url":...,"key":...}) in its QR code. */
object BindCode {
    const val PREFIX = "1sui-monitor:"

    data class Result(val url: String, val key: String)

    fun parse(text: String): Result? {
        val value = text.trim()
        if (!value.startsWith(PREFIX, ignoreCase = true)) return null
        val payload = value.substring(PREFIX.length).trim().trimStart('/')
        val json = runCatching {
            String(Base64.getUrlDecoder().decode(payload), Charsets.UTF_8)
        }.getOrNull() ?: return null
        return parseJson(json)
    }

    fun parseJson(json: String): Result? {
        val obj = runCatching { JSONObject(json) }.getOrNull() ?: return null
        val url = PanelUrl.normalize(obj.optString("url")) ?: return null
        val key = obj.optString("key").trim()
        if (key.isEmpty()) return null
        return Result(url, key)
    }
}
