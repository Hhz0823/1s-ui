package com.onesui.monitor.data

import org.json.JSONArray
import org.json.JSONObject

data class Usage(val used: Long, val total: Long) {
    val percent: Double get() = if (total > 0) used.toDouble() * 100.0 / total else 0.0
}

data class NetPair(val sent: Long, val recv: Long)

data class Latency(
    val lastMs: Long?,
    val averageMs: Double,
    val p95Ms: Long,
    val lossPct: Double,
    val samples: Int,
)

data class MetricSample(
    val time: Long,
    val cpu: Double,
    val mem: Double,
    val swap: Double,
    val disk: Double,
    val processes: Int,
    val netSentRate: Long,
    val netRecvRate: Long,
)

/** The first busy exit, plus the count, is enough to identify a route in the list. */
data class LandingSummary(
    val region: String,
    val protocol: String,
    val count: Int,
    val active: Int?,
)

data class Server(
    val id: Long,
    val name: String,
    val local: Boolean,
    val online: Boolean,
    val lastSeen: Long,
    val remoteIp: String,
    val publicHost: String,
    val version: String,
    val connMode: String,
    val hostname: String,
    val os: String,
    val arch: String,
    val platform: String,
    val kernel: String,
    val virtualization: String,
    val cpuModel: String,
    val uptime: Long,
    val cpuPercent: Double,
    val cpuCores: Int,
    val memory: Usage,
    val swap: Usage,
    val disk: Usage,
    val network: NetPair,
    val netRate: NetPair,
    val load1: Double,
    val load5: Double,
    val load15: Double,
    val processCount: Int,
    val tcpConns: Int,
    val udpConns: Int,
    val ipv4: List<String>,
    val ipv6: List<String>,
    val singBoxRunning: Boolean,
    val xrayRunning: Boolean,
    val xrayVersion: String,
    val latency: Latency?,
    val history: List<MetricSample>,
    // Optional fields added by newer panels (group, region, billing).
    val group: String,
    val region: String,
    val remark: String,
    val expireAt: Long,
    val price: Double,
    val currency: String,
    /** What the server's panel can do ([Capability]); empty for the panel host and old panels. */
    val capabilities: List<String> = emptyList(),
    val landing: LandingSummary? = null,
) {
    /** The panel host has every feature its panel reports; a managed server lists its own. */
    fun can(capability: String): Boolean = local || capability in capabilities
}

/** Capabilities a managed server's panel reports, as named by the panel. */
object Capability {
    const val NODE_CHECKS = "probe.node.v1"
    const val SPEEDTEST_CLIENT = "speedtest.client.v1"
    const val PROXY_CLIENT = "client.v1"
    /** The server can hand its inbounds' share links to the panel for node monitors. */
    const val NODE_LINK = "nodes.link.v1"
}

/** What a panel lets its monitor key do; older panels report nothing. */
data class Features(
    val nodes: Boolean = false,
    val proxyMonitors: Boolean = false,
    val manageProxies: Boolean = false,
    val speedtest: Boolean = false,
    val speedtestPort: Int = 0,
    /** Monitors for nodes of any protocol, from a share link or a server's inbound. */
    val nodeMonitors: Boolean = false,
    /** Speed tests run from another server, such as a home NAS or router. */
    val relaySpeedtest: Boolean = false,
    /** The proxy client of the panel and its devices can be read, and with [manageClients] used. */
    val clients: Boolean = false,
    val manageClients: Boolean = false,
)

data class Overview(
    val panelVersion: String,
    val serverTime: Long,
    val servers: List<Server>,
    val features: Features = Features(),
)

/** One inbound of a server: what it is and its traffic, never its secrets. */
data class NodeItem(
    val id: Long,
    val tag: String,
    val type: String,
    val coreType: String,
    val listen: String,
    val port: Int,
    val online: Boolean,
    val uploadBps: Long,
    val downloadBps: Long,
    val uploadBytes: Long,
    val downloadBytes: Long,
    val trafficLimit: Long,
    val trafficUsed: Long,
    val exhausted: Boolean,
    val ipLimit: Int,
    val activeIps: Int,
    val security: String,
    val transport: String,
    val encryption: Boolean,
    val users: Int,
    val cdn: String,
    val listening: Boolean? = null,
    val supported: Boolean = true,
    val nextReset: Long = 0,
    val listenNetwork: String = "",
    val hopPorts: Int = 0,
    val hopInterval: Int = 0,
    val obfsType: String = "",
) {
    val coreName: String get() = when (coreType) {
        "xray" -> "Xray-core"
        "hysteria2" -> "官方 HY2"
        "", "sing-box" -> "sing-box"
        else -> coreType
    }
    val lastPort: Int get() = if (hopPorts in 2..1024 && port in 1..(65536-hopPorts)) port + hopPorts - 1 else port
    val ports: String get() = if (lastPort > port) "$port–$lastPort" else port.toString()
    val wireInfo: String get() = listOfNotNull(
        listenNetwork.uppercase().replace(",", "/").ifEmpty { null },
        obfsType.ifEmpty { null },
        if (lastPort > port && hopInterval > 0) "每 $hopInterval 秒跳跃" else null,
    ).joinToString(" · ")
    val address: String get() = when {
        listen.isBlank() -> "端口 $ports"
        ':' in listen && !listen.startsWith("[") -> "[$listen]:$ports"
        else -> "$listen:$ports"
    }
    val listenerState: String get() = when (listening) {
        true -> if (online) "有流量" else "监听中"
        false -> "未监听"
        null -> if (online) "有流量" else "未上报"
    }

    /** Protocols that carry their traffic over UDP, where a TCP ping says nothing. */
    val udpOnly: Boolean get() = when (listenNetwork) {
        "udp" -> true
        "tcp", "tcp,udp" -> false
        else -> type in setOf("hysteria", "hysteria2", "tuic", "wireguard", "masque") || transport in setOf("quic", "kcp", "mkcp")
    }
}

/** One proxy check, from the panel host or the server chosen to run it. */
data class ProbeResult(
    val ok: Boolean,
    val time: Long,
    val connectMs: Long,
    val handshakeMs: Long,
    val tlsMs: Long,
    val ttfbMs: Long,
    val latencyMs: Long,
    val status: Int,
    val exitIp: String,
    val country: String,
    val stage: String,
    val error: String,
)

data class ProbePoint(val time: Long, val ok: Boolean, val latencyMs: Long, val stage: String = "")

data class ProxyMonitor(
    val id: Long,
    val name: String,
    val type: String,
    val host: String,
    val port: Int,
    val username: String,
    val hasPassword: Boolean,
    val target: String,
    val serverId: Long,
    val serverName: String,
    val interval: Int,
    val enabled: Boolean,
    val status: String,
    val last: ProbeResult?,
    val uptime: Double,
    val avgLatency: Double,
    val checks: Int,
    val recent: List<ProbePoint>,
    /** For a node: its protocol, and the server and inbound it was picked from. */
    val protocol: String = "",
    val nodeServerId: Long = 0,
    val nodeInboundId: Long = 0,
    val nodeServerName: String = "",
    val sampledAt: Long = 0,
) {
    val isNode: Boolean get() = type == "node"

    fun matches(query: String) = query.isBlank() || listOf(
        name, type, protocol, "$host:$port", serverName, nodeServerName, last?.exitIp.orEmpty()
    ).any { it.contains(query.trim(), ignoreCase = true) }
}

data class ProbeSummary(val checks: Int, val uptime: Double?, val median: Double?)

fun summarizeProbes(monitors: List<ProxyMonitor>): ProbeSummary {
    val checks = monitors.sumOf { it.checks }
    val success = monitors.sumOf { kotlin.math.round(it.checks * it.uptime / 100.0) }
    val ms = monitors.filter { it.status == "up" && it.last?.ok == true }.mapNotNull { it.last?.latencyMs }.sorted()
    val median = if (ms.isEmpty()) null else (ms[(ms.size - 1) / 2].toDouble() + ms[ms.size / 2]) / 2
    return ProbeSummary(checks, if (checks > 0) 100 * success / checks else null, median)
}

data class ProxyBucket(val time: Long, val checks: Int, val failures: Int, val latencyMs: Double, val maxMs: Long)

data class ExitIp(val ip: String, val country: String, val firstSeen: Long, val lastSeen: Long, val checks: Int)

data class ProxyDetail(
    val monitor: ProxyMonitor,
    val range: Long,
    val points: List<ProxyBucket>,
    val failures: List<ProbeResult>,
    val exitIps: List<ExitIp>,
    val missedChecks: Int = 0,
) {
    // Match the controller's time buckets. Bound the window even for a malformed response.
    fun timeline(now: Long): List<ProxyBucket> {
        if (points.isEmpty()) return emptyList()
        val seconds = range.coerceIn(1L, 259_200L)
        val step = maxOf(seconds / 360, monitor.interval.toLong(), 1L)
        val span = (seconds + step - 1) / step
        val clock = (monitor.sampledAt.takeIf { it > 0 } ?: now) / step * step
        val end = maxOf(points.last().time, minOf(clock, points.first().time + span * step))
        val index = points.associateBy { it.time }
        return (0L..span).map { i ->
            val time = end - (span - i) * step
            index[time] ?: ProxyBucket(time, 0, 0, 0.0, 0)
        }
    }
}

/** What the editor sends; a null password keeps the stored one. */
data class ProxyInput(
    val id: Long = 0,
    val name: String = "",
    val link: String = "",
    val type: String = "socks5",
    val host: String = "",
    val port: Int = 0,
    val username: String = "",
    val password: String? = null,
    val target: String = "",
    val serverId: Long = 0,
    val interval: Int = 60,
    val enabled: Boolean = true,
    /** A node picked from a server's inbound; the panel reads its link itself. */
    val nodeServerId: Long = 0,
    val nodeInboundId: Long = 0,
) {
    fun toJson(): JSONObject = JSONObject()
        .put("id", id)
        .put("name", name)
        .put("link", link)
        .put("type", type)
        .put("host", host)
        .put("port", port)
        .put("username", username)
        .put("password", password ?: JSONObject.NULL)
        .put("target", target)
        .put("server_id", serverId)
        .put("interval", interval)
        .put("enabled", enabled)
        .put("node_server_id", nodeServerId)
        .put("node_inbound_id", nodeInboundId)
}

/** What a relay speed test runs: from [relayId] (0 is the panel host) to the chosen server. */
data class RelayOptions(
    val relayId: Long,
    val tests: List<String>,
    val seconds: Int,
    val streams: Int,
    val udpMbps: Int,
) {
    fun toJson(): JSONObject = JSONObject()
        .put("relay_id", relayId)
        .put("tests", JSONArray(tests))
        .put("seconds", seconds)
        .put("streams", streams)
        .put("udp_mbps", udpMbps)
}

/** One test of a relay speed test, measured by the relay. */
data class RelayResult(
    val test: String,
    val host: String,
    val ping: PingStats?,
    val throughput: ThroughputStats?,
    val udp: UdpStats?,
    val error: String,
)

/** A relay speed test the panel runs in the background; the app polls it. */
data class RelayJob(
    val id: String,
    val serverName: String,
    val relayId: Long,
    val relayName: String,
    val status: String,
    val tests: List<String>,
    val current: String,
    val host: String,
    val results: List<RelayResult>,
    val error: String,
) {
    val running: Boolean get() = status == "running"
}

/** A speed test session on one server. */
data class SpeedtestTarget(
    val token: String,
    val port: Int,
    val expiresAt: Long,
    val maxSeconds: Int,
    val maxUdpMbps: Int,
    val hosts: List<String>,
    val liveUpload: Boolean = false,
    val reversePing: Boolean? = null,
)

object MonitorJson {
    fun parseOverview(obj: JSONObject): Overview {
        val servers = obj.optJSONArray("servers")
        val serverTime = obj.optLong("server_time")
        val features = obj.optJSONObject("features")
        return Overview(
            panelVersion = obj.optString("panel_version"),
            serverTime = serverTime,
            servers = servers.objects().map { parseServer(it, serverTime) },
            features = if (features == null) Features() else Features(
                nodes = features.optBoolean("nodes"),
                proxyMonitors = features.optBoolean("proxy_monitors"),
                manageProxies = features.optBoolean("manage_proxies"),
                speedtest = features.optBoolean("speedtest"),
                speedtestPort = features.optInt("speedtest_port"),
                nodeMonitors = features.optBoolean("node_monitors"),
                relaySpeedtest = features.optBoolean("relay_speedtest"),
                clients = features.optBoolean("clients"),
                manageClients = features.optBoolean("manage_clients"),
            ),
        )
    }

    fun parseNodes(obj: JSONObject): List<NodeItem> = obj.optJSONArray("items").objects().map { item ->
        val coreType = item.optString("core_type")
        NodeItem(
            id = item.optLong("id"),
            tag = item.optString("tag"),
            type = item.optString("type"),
            coreType = coreType,
            listen = item.optString("listen"),
            port = item.optInt("port"),
            online = item.optBoolean("online"),
            uploadBps = item.optLong("upload_bps"),
            downloadBps = item.optLong("download_bps"),
            uploadBytes = item.optLong("upload_bytes"),
            downloadBytes = item.optLong("download_bytes"),
            trafficLimit = item.optLong("traffic_limit"),
            trafficUsed = item.optLong("traffic_used"),
            exhausted = item.optBoolean("exhausted"),
            ipLimit = item.optInt("ip_limit"),
            activeIps = item.optInt("active_ips"),
            security = item.optString("security"),
            transport = item.optString("transport"),
            encryption = item.optBoolean("encryption"),
            users = item.optInt("users"),
            cdn = item.optString("cdn"),
            listening = if (item.isNull("listening")) null else item.getBoolean("listening"),
            supported = item.optBoolean("supported", coreType == "" || coreType == "sing-box"),
            nextReset = item.optLong("next_reset"),
            listenNetwork = item.optString("listen_network"),
            obfsType = item.optString("obfs_type"),
            hopPorts = item.optInt("hop_ports"),
            hopInterval = item.optInt("hop_interval_seconds"),
        )
    }

    fun parseProbe(obj: JSONObject) = ProbeResult(
        ok = obj.optBoolean("ok"),
        time = obj.optLong("time"),
        connectMs = obj.optLong("connect_ms"),
        handshakeMs = obj.optLong("handshake_ms"),
        tlsMs = obj.optLong("tls_ms"),
        ttfbMs = obj.optLong("ttfb_ms"),
        latencyMs = obj.optLong("latency_ms"),
        status = obj.optInt("status"),
        exitIp = obj.optString("exit_ip"),
        country = obj.optString("country"),
        stage = obj.optString("stage"),
        error = obj.optString("error"),
    )

    fun parseProxy(obj: JSONObject) = ProxyMonitor(
        id = obj.optLong("id"),
        name = obj.optString("name"),
        type = obj.optString("type"),
        host = obj.optString("host"),
        port = obj.optInt("port"),
        username = obj.optString("username"),
        hasPassword = obj.optBoolean("has_password"),
        target = obj.optString("target"),
        serverId = obj.optLong("server_id"),
        serverName = obj.optString("server_name"),
        interval = obj.optInt("interval"),
        enabled = obj.optBoolean("enabled"),
        status = obj.optString("status"),
        last = obj.optJSONObject("last")?.let(::parseProbe),
        uptime = obj.optDouble("uptime", 0.0).finite(),
        avgLatency = obj.optDouble("avg_latency", 0.0).finite(),
        checks = obj.optInt("checks"),
        recent = obj.optJSONArray("recent").objects().map {
            ProbePoint(it.optLong("time"), it.optBoolean("ok"), it.optLong("latency_ms"), it.optString("stage"))
        },
        protocol = obj.optString("protocol"),
        nodeServerId = obj.optLong("node_server_id"),
        nodeInboundId = obj.optLong("node_inbound_id"),
        nodeServerName = obj.optString("node_server_name"),
        sampledAt = obj.optLong("sampled_at"),
    ).let { m ->
        val last = m.last?.time ?: 0
        val age = m.sampledAt - last
        if (m.enabled && m.interval > 0 && last > 0 && m.sampledAt > 0 && age !in -15L..(2L * m.interval + 15))
            m.copy(status = "stale") else m
    }

    fun parseProxies(array: JSONArray?): List<ProxyMonitor> = array.objects().map(::parseProxy)

    fun parseProxyDetail(obj: JSONObject) = ProxyDetail(
        monitor = parseProxy(obj),
        range = obj.optLong("range"),
        points = obj.optJSONArray("points").objects().map {
            ProxyBucket(
                time = it.optLong("time"),
                checks = it.optInt("checks"),
                failures = it.optInt("failures"),
                latencyMs = it.optDouble("latency_ms", 0.0).finite(),
                maxMs = it.optLong("max_ms", it.optDouble("latency_ms", 0.0).toLong()),
            )
        },
        failures = obj.optJSONArray("failures").objects().map(::parseProbe),
        missedChecks = obj.optInt("missed_checks"),
        exitIps = obj.optJSONArray("exit_ips").objects().map {
            ExitIp(it.optString("ip"), it.optString("country"), it.optLong("first_seen"), it.optLong("last_seen"), it.optInt("checks"))
        },
    )

    fun parseRelayJob(obj: JSONObject) = RelayJob(
        id = obj.optString("id"),
        serverName = obj.optString("server_name"),
        relayId = obj.optLong("relay_id"),
        relayName = obj.optString("relay_name"),
        status = obj.optString("status"),
        tests = obj.optJSONArray("tests").strings(),
        current = obj.optString("current"),
        host = obj.optString("host"),
        results = obj.optJSONArray("results").objects().map { result ->
            RelayResult(
                test = result.optString("test"),
                host = result.optString("host"),
                ping = result.optJSONObject("ping")?.let {
                    PingStats(
                        sent = it.optInt("sent"),
                        received = it.optInt("received"),
                        minMs = it.optDouble("min_ms", 0.0).finite(),
                        avgMs = it.optDouble("avg_ms", 0.0).finite(),
                        maxMs = it.optDouble("max_ms", 0.0).finite(),
                        jitterMs = it.optDouble("jitter_ms", 0.0).finite(),
                    )
                },
                throughput = result.optJSONObject("throughput")?.let {
                    ThroughputStats(
                        bytes = it.optLong("bytes"),
                        seconds = it.optDouble("seconds", 0.0).finite(),
                        bitsPerSecond = it.optDouble("bits_per_second", 0.0).finite(),
                        streams = it.optInt("streams"),
                    )
                },
                udp = result.optJSONObject("udp")?.let {
                    UdpStats(
                        targetMbps = it.optInt("target_mbps"),
                        sentPackets = it.optLong("sent_packets"),
                        receivedPackets = it.optLong("received_packets"),
                        bytes = it.optLong("bytes"),
                        seconds = it.optDouble("seconds", 0.0).finite(),
                        bitsPerSecond = it.optDouble("bits_per_second", 0.0).finite(),
                        jitterMs = it.optDouble("jitter_ms", 0.0).finite(),
                        outOfOrder = it.optLong("out_of_order"),
                    )
                },
                error = result.optString("error"),
            )
        },
        error = obj.optString("error"),
    )

    fun parseSpeedtest(obj: JSONObject) = SpeedtestTarget(
        token = obj.optString("token"),
        port = obj.optInt("port"),
        expiresAt = obj.optLong("expires_at"),
        maxSeconds = obj.optInt("max_seconds", 15),
        maxUdpMbps = obj.optInt("max_udp_mbps", 1000),
        hosts = obj.optJSONArray("hosts").strings(),
        liveUpload = obj.optBoolean("live_upload"),
        reversePing = if (obj.has("reverse_ping")) obj.optBoolean("reverse_ping") else null,
    )

    private fun landing(obj: JSONObject, panel: JSONObject, serverTime: Long): LandingSummary? {
        val report = panel.optJSONObject("landings") ?: return null
        val exits = report.optJSONArray("exits") ?: return null
        val age = serverTime - report.optLong("at")
        val live = obj.optBoolean("online") && serverTime > 0 && report.optLong("at") > 0 && age in -15L..75L
        var best: JSONObject? = null
        var count = 0
        for (i in 0 until minOf(256, exits.length())) {
            val row = exits.optJSONObject(i) ?: continue
            count++
            if (best == null || (live && row.optInt("active") > best.optInt("active"))) best = row
        }
        val first = best ?: return null
        val region = obj.optJSONObject("landing_notes")?.optJSONObject(first.optString("id"))
            ?.optString("region").orEmpty().ifBlank { first.optString("region") }.uppercase()
        return LandingSummary(
            region = region.takeIf { it.length == 2 && it.all { ch -> ch in 'A'..'Z' } }.orEmpty(),
            protocol = first.optString("protocol").take(20).uppercase(),
            count = count + report.optInt("omitted").coerceIn(0, 1_000_000),
            active = if (live) first.optInt("active").coerceAtLeast(0) else null,
        )
    }

    fun parseServer(obj: JSONObject, serverTime: Long = obj.optLong("last_seen")): Server {
        val report = obj.optJSONObject("report") ?: JSONObject()
        val panel = report.optJSONObject("panel") ?: JSONObject()
        val load = report.optJSONObject("load") ?: JSONObject()
        val cores = report.optJSONObject("cores") ?: JSONObject()
        return Server(
            id = obj.optLong("id"),
            name = obj.optString("name"),
            local = obj.optBoolean("local"),
            online = obj.optBoolean("online"),
            lastSeen = obj.optLong("last_seen"),
            remoteIp = obj.optString("remote_ip"),
            publicHost = obj.optString("public_host"),
            version = obj.optString("version"),
            connMode = obj.optString("conn_mode"),
            hostname = report.optString("hostname"),
            os = report.optString("os"),
            arch = report.optString("arch"),
            platform = report.optString("platform"),
            kernel = report.optString("kernel"),
            virtualization = report.optString("virtualization"),
            cpuModel = report.optString("cpu_model"),
            uptime = report.optLong("uptime"),
            cpuPercent = report.optDouble("cpu_percent", 0.0).finite(),
            cpuCores = report.optInt("cpu_cores"),
            memory = usage(report.optJSONObject("memory")),
            swap = usage(report.optJSONObject("swap")),
            disk = usage(report.optJSONObject("disk")),
            network = net(report.optJSONObject("network")),
            netRate = net(report.optJSONObject("net_rate")),
            load1 = load.optDouble("load1", 0.0).finite(),
            load5 = load.optDouble("load5", 0.0).finite(),
            load15 = load.optDouble("load15", 0.0).finite(),
            processCount = report.optInt("process_count"),
            tcpConns = report.optInt("tcp_conns"),
            udpConns = report.optInt("udp_conns"),
            ipv4 = report.optJSONArray("ipv4").strings(),
            ipv6 = report.optJSONArray("ipv6").strings(),
            singBoxRunning = cores.optBoolean("singbox_running"),
            xrayRunning = cores.optBoolean("xray_running"),
            xrayVersion = cores.optString("xray_version"),
            latency = obj.optJSONObject("latency")?.let(::latency),
            history = obj.optJSONArray("history").objects().map(::sample),
            group = obj.optString("group"),
            region = obj.optString("region").ifBlank { obj.optString("geo_region") },
            remark = obj.optString("remark"),
            expireAt = obj.optLong("expire_at"),
            price = obj.optDouble("price", 0.0).finite(),
            currency = obj.optString("currency"),
            capabilities = panel.optJSONArray("capabilities").strings(),
            landing = landing(obj, panel, serverTime),
        )
    }

    private fun usage(obj: JSONObject?) = Usage(obj?.optLong("used") ?: 0, obj?.optLong("total") ?: 0)

    private fun net(obj: JSONObject?) = NetPair(obj?.optLong("sent") ?: 0, obj?.optLong("recv") ?: 0)

    private fun latency(obj: JSONObject): Latency? {
        val samples = obj.optInt("samples")
        if (samples <= 0) return null
        return Latency(
            lastMs = if (obj.isNull("last_ms")) null else obj.optLong("last_ms"),
            averageMs = obj.optDouble("average_ms", 0.0).finite(),
            p95Ms = obj.optLong("p95_ms"),
            lossPct = obj.optDouble("loss_pct", 0.0).finite(),
            samples = samples,
        )
    }

    private fun sample(obj: JSONObject) = MetricSample(
        time = obj.optLong("time"),
        cpu = obj.optDouble("cpu_percent", 0.0).finite(),
        mem = obj.optDouble("mem_percent", 0.0).finite(),
        swap = obj.optDouble("swap_percent", 0.0).finite(),
        disk = obj.optDouble("disk_percent", 0.0).finite(),
        processes = obj.optInt("process_count"),
        netSentRate = obj.optLong("net_sent_rate"),
        netRecvRate = obj.optLong("net_recv_rate"),
    )

    private fun Double.finite() = if (isNaN() || isInfinite()) 0.0 else this

    private fun JSONArray?.objects(): List<JSONObject> {
        if (this == null) return emptyList()
        return (0 until length()).mapNotNull { optJSONObject(it) }
    }

    private fun JSONArray?.strings(): List<String> {
        if (this == null) return emptyList()
        return (0 until length()).map { optString(it) }.filter { it.isNotBlank() }
    }
}
