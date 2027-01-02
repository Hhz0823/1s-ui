package com.onesui.monitor.data

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Base64

class DataTest {
    @Test
    fun landingUsesPanelClockAndNeverShowsOldSessionsAsLive() {
        val node = JSONObject("""{"online":true,"last_seen":100,"geo_region":"JP",
            "landing_notes":{"2":{"region":"us"}},"report":{"panel":{"landings":{"at":98,"omitted":1,
            "exits":[{"id":1,"region":"DE","protocol":"http"},{"id":2,"region":"CA","protocol":"socks5","active":4}]}}}}""")
        val parsed = MonitorJson.parseServer(node)
        assertEquals("JP", parsed.region)
        assertEquals(LandingSummary("US","SOCKS5",3,4), parsed.landing)
        assertNull(MonitorJson.parseServer(node, 190).landing?.active)
        assertNull(MonitorJson.parseServer(node.put("online", false)).landing?.active)
        assertNull(MonitorJson.parseServer(JSONObject()).landing)
    }

    @Test
    fun liveVerdictRequiresAllWindowsAndDoesNotLeakErrors() {
        val plan = LivePlan()
        assertEquals(270.0, plan.estimatedMB, 0.001)
        assertTrue(runCatching { LivePlan(51, 1) }.isFailure)
        assertTrue(runCatching { LivePlan(12, 15) }.isFailure)
        assertTrue(runCatching { LivePlan(rounds = 3) }.isFailure)
        val samples = List(24) { if (it == 13) 14.9999 else 18.0 }
        val live = LiveState(samples = samples)
        assertEquals("未达标", live.verdict)
        assertEquals(1, live.below)
        assertTrue(live.report().contains("第 2 轮"))
        assertTrue(live.report().contains("5–10 秒  <15 Mbps  低于要求"))
        assertEquals("全部达标", live.copy(samples = List(24) { 15.0 }).verdict)
        assertEquals("测试未完成", live.copy(samples = samples.take(23)).verdict)
        assertEquals("测试未完成", live.copy(stopped = true).verdict)
        val interrupted = live.copy(error = "test.example/SECRET")
        assertTrue(!interrupted.complete && "SECRET" !in interrupted.report() && "example" !in interrupted.report())
        val old = MonitorJson.parseSpeedtest(JSONObject("""{"port":5201}"""))
        assertTrue(!old.liveUpload && old.reversePing == null)
        val current = MonitorJson.parseSpeedtest(JSONObject("""{"live_upload":true,"reverse_ping":true}"""))
        assertTrue(current.liveUpload && current.reversePing == true)
    }

    @Test
    fun rankingMatchesPortRangesWithoutAssumingMissingCounters() {
        val ports = MonitorJson.parseNodes(JSONObject("""{"items":[
            {"id":1,"port":443,"type":"masque","listen_network":"tcp","listening":false,"supported":false},
            {"id":2,"port":31000,"type":"hysteria2","listen_network":"udp","hop_ports":16,"hop_interval_seconds":30,
             "obfs_type":"salamander","upload_bps":40,"traffic_used":80,"traffic_limit":100},
            {"id":3,"port":65535,"type":"vless","transport":"xhttp","listen_network":"udp","hop_ports":6,
             "upload_bps":10,"download_bps":90,"download_bytes":300,"traffic_used":79,"traffic_limit":100}
        ]}"""))
        assertTrue(!ports[0].udpOnly && ports[1].udpOnly && ports[2].udpOnly)
        assertEquals("31000–31015", ports[1].ports)
        assertEquals(65535, ports[2].lastPort)
        fun order(o: PortOrder, f: PortFilter = PortFilter.ALL, q: String = "") = rankedPorts(ports, q, o, f).map { it.port }
        assertEquals(listOf(31000,65535,443), order(PortOrder.UP))
        assertEquals(listOf(65535,31000), order(PortOrder.DOWN, PortFilter.ACTIVE))
        assertEquals(listOf(31000), order(PortOrder.QUOTA, PortFilter.QUOTA))
        assertEquals(listOf(443), order(PortOrder.PORT, PortFilter.INACTIVE))
        assertEquals(listOf(31000), order(PortOrder.TOTAL, q = "31011"))
        assertEquals(listOf(31000), order(PortOrder.UP, q = "SALAMANDER"))
        assertTrue(order(PortOrder.PORT, q = "31016").isEmpty())
    }

    @Test
    fun icmpKeepsLossSeparateFromUnsupportedDevices() {
        val ping = SpeedTester.parseIcmp("64 bytes time=4.6 ms\n64 bytes time=8 ms\n4 packets transmitted, 2 received")
        assertEquals(listOf(4.6, 8.0), ping.samples)
        assertEquals(50.0, ping.lossPct, 0.001)
        assertEquals(0, SpeedTester.parseIcmp("4 packets transmitted, 0 received, 100% packet loss").received)
        assertTrue(runCatching { SpeedTester.parseIcmp("Operation not permitted") }.exceptionOrNull() is SpeedTestError)
    }

    @Test
    fun portDetailsKeepUnknownAndInactiveListenersDistinct() {
        val nodes = MonitorJson.parseNodes(JSONObject("""{"items":[
            {"listen":"::","port":8443,"listening":true,"supported":true,"upload_bytes":230,"next_reset":1893456000},
            {"listen":"0.0.0.0","port":443,"listening":false},
            {"listen":"127.0.0.1","port":444,"core_type":"xray","supported":false}
        ]}"""))
        assertEquals("[::]:8443", nodes[0].address)
        assertEquals("监听中", nodes[0].listenerState)
        assertEquals(230L, nodes[0].uploadBytes)
        assertEquals(1893456000L, nodes[0].nextReset)
        assertEquals("未监听", nodes[1].listenerState)
        assertEquals("未上报", nodes[2].listenerState)
        assertEquals(false, nodes[2].supported)
    }

    @Test
    fun normalizesPanelAddresses() {
        assertEquals("https://1.2.3.4:2095/", PanelUrl.normalize("1.2.3.4:2095"))
        assertEquals("http://127.0.0.1:22095/app/", PanelUrl.normalize("127.0.0.1:22095/app/settings"))
        assertEquals("https://panel.example.com/office/app/", PanelUrl.normalize("panel.example.com/office/app/login?from=setup"))
        assertEquals("http://[::1]:2095/", PanelUrl.normalize("[::1]:2095"))
        assertNull(PanelUrl.normalize("https://user:pass@example.org/"))
        assertNull(PanelUrl.normalize("https://example.org:65536"))
        assertEquals("https://panel.example.com/app/", PanelUrl.normalize(" https://panel.example.com/app/#/agents?x=1 "))
        assertEquals("http://[2001:db8::1]:2095/", PanelUrl.normalize("http://[2001:db8::1]:2095"))
        assertNull(PanelUrl.normalize("ftp://host/"))
        assertNull(PanelUrl.normalize(""))
    }

    @Test
    fun parsesBindCodeFromPanel() {
        // Same encoding as frontend/src/components/MonitorAppKey.vue.
        val json = """{"v":1,"url":"http://1.2.3.4:2095/","key":"abc_DEF-123"}"""
        val encoded = Base64.getUrlEncoder().withoutPadding().encodeToString(json.toByteArray())
        val result = BindCode.parse("1sui-monitor:$encoded")
        assertEquals("http://1.2.3.4:2095/", result?.url)
        assertEquals("abc_DEF-123", result?.key)
        assertNull(BindCode.parse("vless://whatever"))
        assertNull(BindCode.parse("1sui-monitor:not-base64!"))
    }

    @Test
    fun parsesMonitorOverview() {
        val json = JSONObject(
            """
            {"panel_version":"1.6.4","server_time":100,"servers":[
              {"id":0,"name":"main","local":true,"online":true,"report":{"cpu_percent":12.5,
                "memory":{"used":512,"total":1024},"disk":{"used":1,"total":4},
                "net_rate":{"sent":10,"recv":20},"load":{"load1":0.5},"cores":{"singbox_running":true}}},
              {"id":3,"name":"hk","online":false,"last_seen":90,"region":"hk",
                "latency":{"last_ms":null,"average_ms":20.5,"p95_ms":40,"loss_pct":10,"samples":5},
                "history":[{"time":1,"cpu_percent":5,"net_sent_rate":7}]}
            ]}
            """.trimIndent()
        )
        val overview = MonitorJson.parseOverview(json)
        assertEquals(2, overview.servers.size)
        val main = overview.servers[0]
        assertTrue(main.local)
        assertEquals(50.0, main.memory.percent, 0.01)
        assertEquals(20L, main.netRate.recv)
        assertTrue(main.singBoxRunning)
        val hk = overview.servers[1]
        assertNull(hk.latency?.lastMs)
        assertEquals(1, hk.history.size)
        assertEquals("🇭🇰", Format.flag(hk.region))
    }

    @Test
    fun alertsFireOnlyOnChanges() {
        val panel = Panel("p", "Panel", "http://x/", "k")
        val settings = AppSettings(cpuThreshold = 90)
        fun server(online: Boolean, cpu: Double) = MonitorJson.parseServer(
            JSONObject().put("id", 1).put("name", "hk").put("online", online)
                .put("report", JSONObject().put("cpu_percent", cpu))
        )

        val (first, s1) = AlertEvaluator.evaluate(panel, listOf(server(false, 0.0)), emptyMap(), settings)
        assertTrue("first sight only records state", first.isEmpty())
        val (back, s2) = AlertEvaluator.evaluate(panel, listOf(server(true, 95.0)), s1, settings)
        assertEquals(listOf("hk 已恢复在线", "hk CPU 过高"), back.map { it.title })
        val (same, s3) = AlertEvaluator.evaluate(panel, listOf(server(true, 96.0)), s2, settings)
        assertTrue(same.isEmpty())
        val (down, _) = AlertEvaluator.evaluate(panel, listOf(server(false, 0.0)), s3, settings)
        assertEquals(listOf("hk 已离线"), down.map { it.title })
    }

    @Test
    fun formatsSizes() {
        assertEquals("0 B", Format.bytes(0))
        assertEquals("1.5 KB", Format.bytes(1536))
        assertEquals("1.0 GB/s", Format.rate(1L shl 30))
    }
}
