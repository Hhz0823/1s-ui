package com.onesui.monitor.data

import java.util.Locale

data class PingRecord(
    val time: Long,
    val kind: SpeedSuite,
    val forward: PingStats,
    val reverse: PingStats?,
) {
    fun report(): String = buildString {
        appendLine("${Format.dateTime(time)} · ${kind.label}")
        appendLine("手机发起 · ${forward.summary()}")
        if (kind == SpeedSuite.BOTH_PING) {
            appendLine("服务器发起 · " + (reverse?.summary() ?: "未完成"))
        }
    }.trimEnd()

    private fun PingStats.summary(): String {
        val count = "收到 $received/$sent"
        if (received == 0) return count
        return "$count · 平均 ${Format.ms(avgMs)} · 最低 ${Format.ms(minMs)} · 最高 ${Format.ms(maxMs)} · 抖动 ${Format.ms(jitterMs)}"
    }
}

fun pingDelta(history: List<PingRecord>): String? {
    val now = history.firstOrNull() ?: return null
    val previous = history.drop(1).firstOrNull { it.kind == now.kind && it.forward.received > 0 } ?: return null
    if (now.forward.received == 0) return null
    val diff = now.forward.avgMs - previous.forward.avgMs
    return String.format(Locale.US, "手机平均往返比上次同类测试 %+.1f ms", diff)
}

enum class PortOrder(val label: String) {
    PORT("端口号"), UP("上传速率"), DOWN("下载速率"), TOTAL("累计流量"), QUOTA("配额用量")
}

enum class PortFilter(val label: String) {
    ALL("全部"), ACTIVE("有流量"), INACTIVE("未监听"), QUOTA("配额 ≥ 80%")
}

fun rankedPorts(nodes: List<NodeItem>, query: String, order: PortOrder, filter: PortFilter): List<NodeItem> {
    val q = query.trim()
    val filtered = nodes.filter { node ->
        val show = when (filter) {
            PortFilter.ALL -> true
            PortFilter.ACTIVE -> node.online || node.uploadBps > 0 || node.downloadBps > 0
            PortFilter.INACTIVE -> node.listening == false
            PortFilter.QUOTA -> node.exhausted || node.trafficLimit > 0 && node.trafficUsed.toDouble() / node.trafficLimit >= .8
        }
        show && (q.isEmpty() || q.toIntOrNull()?.let { it in node.port..node.lastPort } == true ||
            listOf(node.address, node.type, node.tag, node.wireInfo, Format.protocol(node.type), node.coreName).any { it.contains(q, true) })
    }
    return filtered.sortedWith(compareByDescending<NodeItem> {
        when (order) {
            PortOrder.PORT -> 0.0
            PortOrder.UP -> if (it.supported) it.uploadBps.toDouble() else -1.0
            PortOrder.DOWN -> if (it.supported) it.downloadBps.toDouble() else -1.0
            PortOrder.TOTAL -> it.uploadBytes.toDouble() + it.downloadBytes
            PortOrder.QUOTA -> if (it.trafficLimit > 0) it.trafficUsed.toDouble() / it.trafficLimit else -1.0
        }
    }.thenBy { it.port }.thenBy { it.id })
}
