package com.onesui.monitor.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.FilterChip
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.onesui.monitor.data.Format
import com.onesui.monitor.data.MonitorController
import com.onesui.monitor.data.NodeItem
import com.onesui.monitor.data.NodePing
import com.onesui.monitor.data.UiState
import com.onesui.monitor.data.PortFilter
import com.onesui.monitor.data.PortOrder
import com.onesui.monitor.data.rankedPorts

/** The server's inbounds: protocol, port, security, users and traffic, never their secrets. */
@Composable
fun NodesTab(state: UiState, vm: MonitorController) {
    val nodes = state.nodes
    LazyColumn(
        modifier = Modifier.fillMaxSize().padding(horizontal = 12.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        state.nodesError?.let { item { Text(it, color = MaterialTheme.colorScheme.error) } }
        if (nodes == null) {
            if (state.nodesError == null) item {
                Box(Modifier.fillMaxWidth().padding(48.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
            }
            return@LazyColumn
        }
        item {
            val measured = nodes.filter { it.supported }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text("${nodes.size} 个节点", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                    if (nodes.isNotEmpty()) {
                        val rate = if (measured.isEmpty()) "实时速率未上报" else
                            "↑ ${networkRate(measured.sumOf { it.uploadBps })}  ↓ ${networkRate(measured.sumOf { it.downloadBps })}"
                        Text(rate, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        if (measured.isNotEmpty() && measured.size < nodes.size) {
                            Text("仅统计 ${measured.size} 个已上报节点", style = MaterialTheme.typography.labelSmall)
                        }
                    }
                }
                OutlinedButton(onClick = vm::pingNodes, enabled = !state.testing && !state.pingingNodes && nodes.any { !it.udpOnly && it.port > 0 }) {
                    Text(if (state.pingingNodes) "测试中…" else "测延迟")
                }
            }
            val address = vm.serverAddress(state)
            if (address != null && state.nodePings.isNotEmpty()) {
                Text(
                    "延迟是手机到 $address 各端口的 TCP 连接时间。Hysteria2、TUIC 等 UDP 协议不适用。",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            if (nodes.isEmpty()) Text("这台服务器还没有节点。", style = MaterialTheme.typography.bodyMedium)
        }
        items(nodes, key = { it.id }) { node -> NodeCard(node, state.nodePings[node.id]) }
        item { Spacer(Modifier.height(16.dp)) }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun NodeCard(node: NodeItem, ping: NodePing?) {
    Card(
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(Modifier.padding(14.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (node.listening != null) {
                    StatusDot(node.listening, size = 8.dp)
                    Spacer(Modifier.width(8.dp))
                }
                Text(
                    node.tag.ifBlank { Format.protocol(node.type) },
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Text("端口 ${node.ports}", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Spacer(Modifier.height(6.dp))
            FlowRow(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Tag(Format.protocol(node.type))
                when (node.security) {
                    "reality" -> Tag("REALITY")
                    "tls" -> Tag("TLS")
                }
                if (node.transport.isNotBlank()) Tag(node.transport.uppercase())
                if (node.wireInfo.isNotBlank()) Tag(node.wireInfo)
                if (node.encryption) Tag("ENC")
                Tag(node.coreName)
                Tag(node.listenerState)
                if (node.cdn.isNotBlank()) Tag("CDN ${node.cdn}")
                if (node.exhausted) Tag("流量用完")
            }
            Spacer(Modifier.height(6.dp))
            Row {
                LabelValue("↑ 实时", if (node.supported) networkRate(node.uploadBps) else "未上报", Modifier.weight(1f))
                LabelValue("↓ 实时", if (node.supported) networkRate(node.downloadBps) else "未上报", Modifier.weight(1f))
                LabelValue("用户", node.users.toString(), Modifier.weight(1f))
            }
            Row {
                LabelValue("↑ 总计", node.total(node.uploadBytes), Modifier.weight(1f))
                LabelValue("↓ 总计", node.total(node.downloadBytes), Modifier.weight(1f))
                LabelValue(
                    "延迟",
                    when {
                        node.udpOnly -> "UDP"
                        ping == null -> "-"
                        else -> ping.ms?.let { Format.ms(it) } ?: ping.error ?: "失败"
                    },
                    Modifier.weight(1f),
                )
            }
            if (node.trafficLimit > 0 && (node.supported || node.trafficUsed > 0)) {
                Spacer(Modifier.height(4.dp))
                UsageBar(
                    "本月流量",
                    node.trafficUsed * 100.0 / node.trafficLimit,
                    "${Format.bytes(node.trafficUsed)} / ${Format.bytes(node.trafficLimit)}",
                )
            }
            if (node.ipLimit > 0 || node.activeIps > 0) {
                Text(
                    "在线 IP ${node.activeIps}" + if (node.ipLimit > 0) " / 限 ${node.ipLimit}" else "",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 4.dp),
                )
            }
        }
    }
}

private fun NodeItem.total(bytes: Long) = if (supported || bytes > 0) Format.bytes(bytes) else "未上报"

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PortsTab(state: UiState) {
    var query by rememberSaveable(state.detailKey) { mutableStateOf("") }
    val nodes = state.nodes
    var order by rememberSaveable(state.detailKey) { mutableStateOf(PortOrder.PORT) }
    var filter by rememberSaveable(state.detailKey) { mutableStateOf(PortFilter.ALL) }
    var sorting by rememberSaveable { mutableStateOf(false) }
    val rows = rankedPorts(nodes.orEmpty(), query, order, filter)
    LazyColumn(
        modifier = Modifier.fillMaxSize().padding(horizontal = 12.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item {
            Spacer(Modifier.height(8.dp))
            OutlinedTextField(
                value = query, onValueChange = { query = it }, singleLine = true,
                placeholder = { Text("搜索端口、地址、协议或节点") },
                modifier = Modifier.fillMaxWidth(),
            )
            FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                PortFilter.entries.forEach { option ->
                    FilterChip(selected = filter == option, onClick = { filter = option }, label = { Text(option.label) })
                }
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("显示 ${rows.size} / ${nodes?.size ?: 0} 条", modifier = Modifier.weight(1f))
                Box {
                    OutlinedButton(onClick = { sorting = true }) { Text("排序 · ${order.label}") }
                    DropdownMenu(expanded = sorting, onDismissRequest = { sorting = false }) {
                        PortOrder.entries.forEach { option ->
                            DropdownMenuItem(text = { Text(option.label) }, onClick = { order = option; sorting = false })
                        }
                    }
                }
            }
        }
        state.nodesError?.let { item { Text(it, color = MaterialTheme.colorScheme.error) } }
        if (nodes == null) {
            if (state.nodesError == null) item { CircularProgressIndicator() }
        } else {
            item {
                Text(
                    "面板管理的入站 · ${rows.size} 条  /  ${rows.count { it.listening == true }} 条已确认监听",
                    style = MaterialTheme.typography.labelMedium,
                )
                if (rows.any { !it.supported }) Text(
                    "部分内核未提供实时统计，缺失的数据标为“未上报”。",
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            if (rows.isEmpty()) item { Text(if (nodes.isEmpty()) "暂无入站端口" else "没有匹配的端口") }
            items(rows, key = { it.id }) { node ->
                Section(node.address) {
                    Text(listOf(node.tag, Format.protocol(node.type), node.coreName, node.wireInfo, node.listenerState).filter { it.isNotBlank() }.joinToString(" · "),
                        style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Row {
                        LabelValue("实时上传", if (node.supported) networkRate(node.uploadBps) else "未上报", Modifier.weight(1f))
                        LabelValue("实时下载", if (node.supported) networkRate(node.downloadBps) else "未上报", Modifier.weight(1f))
                    }
                    Row {
                        LabelValue("累计上传", node.total(node.uploadBytes), Modifier.weight(1f))
                        LabelValue("累计下载", node.total(node.downloadBytes), Modifier.weight(1f))
                    }
                    if (node.trafficUsed > 0 || (node.supported && node.trafficLimit > 0)) {
                        val cap = if (node.trafficLimit > 0) " / ${Format.bytes(node.trafficLimit)}" else ""
                        LabelValue("本月用量", Format.bytes(node.trafficUsed) + cap)
                        if (node.nextReset > 0) LabelValue("下次重置", Format.dateTime(node.nextReset))
                    }
                }
            }
        }
        item { Spacer(Modifier.height(8.dp)) }
    }
}
