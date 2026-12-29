package com.onesui.monitor.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.onesui.monitor.data.Format
import com.onesui.monitor.data.Messages
import com.onesui.monitor.data.MonitorController
import com.onesui.monitor.data.PanelProxy
import com.onesui.monitor.data.ProbePoint
import com.onesui.monitor.data.summarizeProbes
import com.onesui.monitor.data.ProxyMonitor
import com.onesui.monitor.data.Screen
import com.onesui.monitor.data.UiState

/** Colors and words for a monitor's status. */
@Composable
fun proxyStatusColor(status: String): Color = when (status) {
    "up" -> StatusColors.online
    "down" -> StatusColors.offline
    "unknown", "stale" -> StatusColors.warn
    else -> MaterialTheme.colorScheme.outline
}

fun proxyStatusText(status: String): String = when (status) {
    "up" -> "可用"
    "down" -> "不可用"
    "unknown" -> "无法检测"
    "stale" -> "已过期"
    "paused" -> "已暂停"
    else -> "等待检测"
}

fun checkedBy(monitor: ProxyMonitor): String =
    if (monitor.serverId == 0L) "主控检测" else "经 ${monitor.serverName.ifBlank { "服务器 #${monitor.serverId}" }} 检测"

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ProxiesScreen(state: UiState, vm: MonitorController) {
    val proxies = remember(state.data, state.panels, state.panelId) { state.proxies }
    var filter by rememberSaveable(state.panelId) { mutableStateOf("") }
    var query by rememberSaveable(state.panelId) { mutableStateOf("") }
    val results = remember(proxies, query) {
        proxies.filter { it.panel.name.contains(query.trim(), ignoreCase = true) || it.monitor.matches(query) }
    }
    val counts = remember(results) { results.groupingBy { it.monitor.status }.eachCount() + ("" to results.size) }
    val visible = remember(results, filter) {
        if (filter.isBlank()) results else results.filter { it.monitor.status == filter }
    }
    val manageable = state.scopedPanels.filter { state.features(it.id).manageProxies }
    var choosing by remember { mutableStateOf(false) }
    Scaffold(
        topBar = {
            TopAppBar(
                title = { PanelSwitcher(state, vm, "代理与节点监测") },
                actions = {
                    if (manageable.isNotEmpty()) {
                        IconButton(onClick = {
                            if (manageable.size > 1) choosing = true else vm.editProxy(manageable.first().id)
                        }) { Icon(Icons.Default.Add, contentDescription = "添加监测", tint = MaterialTheme.colorScheme.primary) }
                    }
                    IconButton(onClick = vm::refresh) { Icon(Icons.Default.Refresh, contentDescription = "刷新") }
                    IconButton(onClick = { vm.navigate(Screen.SETTINGS) }) { Icon(Icons.Default.Settings, contentDescription = "设置") }
                },
            )
        },
        bottomBar = { HomeBar(state, vm) },
    ) { padding ->
        HomeGrid(padding) {
            fullRow { ProxySummary(proxies.map { it.monitor }, state.settings.particleMotion) }
            if (proxies.isNotEmpty()) {
                fullRow {
                    OutlinedTextField(
                        value = query, onValueChange = { query = it }, singleLine = true,
                        label = { Text("搜索名称、协议、地址或服务器") },
                        trailingIcon = if (query.isEmpty()) null else { { TextButton(onClick = { query = "" }) { Text("清除") } } },
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                fullRow {
                    LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        val choices = listOf("", "up", "down", "unknown", "stale", "pending", "paused")
                        items(choices.filter { it in counts || it == filter }, key = { it }) { status ->
                            val label = if (status.isEmpty()) "全部" else proxyStatusText(status)
                            FilterChip(selected = filter == status, onClick = { filter = status },
                                label = { Text("$label ${counts[status] ?: 0}") })
                        }
                    }
                }
                if (visible.isEmpty()) fullRow { TextButton(onClick = { filter = ""; query = "" }) { Text("没有匹配的监测，显示全部") } }
            }
            state.scopedPanels.forEach { panel ->
                val data = state.data[panel.id]
                val features = state.features(panel.id)
                val note = when {
                    data?.proxiesError != null -> "${panel.name}：${data.proxiesError}"
                    data?.overview != null && !features.proxyMonitors -> "${panel.name}：面板版本过旧，不支持代理监测，请先更新面板"
                    data?.overview != null && !features.manageProxies -> "${panel.name}：代理监测为只读"
                    else -> null
                }
                if (note != null) {
                    fullRow(key = "note-${panel.id}") {
                        val tint = if (data?.proxiesError != null || !features.proxyMonitors) MaterialTheme.colorScheme.error
                            else MaterialTheme.colorScheme.onSurfaceVariant
                        Text(note, color = tint, style = MaterialTheme.typography.bodySmall, modifier = Modifier.padding(horizontal = 4.dp))
                    }
                }
            }
            val loaded = state.scopedPanels.any { state.data[it.id]?.proxies != null }
            if (!loaded && state.scopedPanels.none { state.data[it.id]?.proxiesError != null }) {
                fullRow {
                    Row(Modifier.fillMaxWidth().padding(48.dp), horizontalArrangement = Arrangement.Center) { CircularProgressIndicator() }
                }
            } else if (proxies.isEmpty()) {
                fullRow {
                    val nodes = state.scopedPanels.any { state.features(it.id).nodeMonitors }
                    Section(if (manageable.isEmpty()) "暂无可查看的监测" else "添加第一项监测") {
                        val kind = if (nodes) "SOCKS5、HTTP 或服务器上的节点" else "SOCKS5 或 HTTP 代理"
                        Text("选择 $kind，持续查看延迟、可用率和出口 IP。指定中转服务器后，可从该服务器检查落地线路。",
                            style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        if (manageable.isEmpty()) {
                            Text("请在主控中添加监测，或为当前绑定启用管理权限。", modifier = Modifier.padding(top = 8.dp),
                                style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.primary)
                        } else {
                            TextButton(onClick = { if (manageable.size > 1) choosing = true else vm.editProxy(manageable.first().id) }) {
                                Text("添加监测")
                            }
                        }
                    }
                }
            }
            items(visible, key = { "${it.panel.id}:${it.monitor.id}" }) { item ->
                ProxyCard(item, showPanel = state.allPanels) { vm.openProxy(item) }
            }
        }
    }

    if (choosing) {
        AlertDialog(
            onDismissRequest = { choosing = false },
            title = { Text("添加到哪个面板？") },
            text = {
                Column {
                    manageable.forEach { panel ->
                        TextButton(onClick = { choosing = false; vm.editProxy(panel.id) }, modifier = Modifier.fillMaxWidth()) {
                            Text(panel.name)
                        }
                    }
                }
            },
            confirmButton = {},
            dismissButton = { TextButton(onClick = { choosing = false }) { Text("取消") } },
        )
    }
}

@Composable
private fun ProxySummary(monitors: List<ProxyMonitor>, animate: Boolean) {
    val available = monitors.count { it.enabled && it.status == "up" }
    val enabled = monitors.count { it.enabled }
    val paused = monitors.size - enabled
    val summary = remember(monitors) { summarizeProbes(monitors) }
    SignalBanner(animate) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Text("可用 $available / $enabled", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
            if (paused > 0) Text("已暂停 $paused", style = MaterialTheme.typography.labelLarge)
        }
        Spacer(Modifier.height(10.dp))
        Row {
            BannerFact("24 小时可用率", summary.uptime?.let { String.format(java.util.Locale.US, "%.2f%%", it) } ?: "—", Modifier.weight(1f))
            BannerFact("延迟中位数", summary.median?.let { "${it.toString().removeSuffix(".0")} ms" } ?: "—", Modifier.weight(1f))
            BannerFact("有效检测", summary.checks.toString(), Modifier.weight(1f))
        }
    }
}

@Composable
private fun ProxyCard(item: PanelProxy, showPanel: Boolean, onClick: () -> Unit) {
    val monitor = item.monitor
    Card(
        onClick = onClick,
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Column(Modifier.padding(14.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                StatusBadge(monitor.status)
                Spacer(Modifier.width(8.dp))
                Text(
                    monitor.name,
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                if (showPanel) Tag(item.panel.name)
                Tag(monitorTag(monitor))
                Text(
                    monitor.last?.takeIf { it.ok && monitor.status == "up" }?.let { "${it.latencyMs} ms" } ?: proxyStatusText(monitor.status),
                    style = MaterialTheme.typography.labelLarge,
                    color = proxyStatusColor(monitor.status),
                )
            }
            Text(
                "${monitor.host}:${monitor.port} · ${checkedBy(monitor)} · 每 ${Format.interval(monitor.interval)}",
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(top = 2.dp),
            )
            if (monitor.recent.isNotEmpty()) {
                Spacer(Modifier.height(8.dp))
                RecentStrip(monitor.recent)
            }
            Spacer(Modifier.height(6.dp))
            val exit = monitor.last?.exitIp.orEmpty()
            Text(
                buildString {
                    if (monitor.checks > 0) append("24 小时可用 ${String.format(java.util.Locale.US, "%.1f%%", monitor.uptime)}")
                    if (monitor.avgLatency > 0) append(" · 平均 ${monitor.avgLatency.toLong()} ms")
                    if (exit.isNotEmpty()) append(" · 出口 ${Format.flag(monitor.last?.country.orEmpty())} $exit")
                }.trimStart(' ', '·'),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            val last = monitor.last
            if (last != null && !last.ok && monitor.status != "paused") {
                Text(
                    Messages.probe(last, monitor.isNode),
                    style = MaterialTheme.typography.labelSmall,
                    color = proxyStatusColor(monitor.status),
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(top = 2.dp),
                )
            }
        }
    }
}

@Composable
fun StatusBadge(status: String) {
    val color = proxyStatusColor(status)
    Canvas(Modifier.width(10.dp).height(10.dp)) { drawCircle(color) }
}

/** The last checks as bars: height is latency, red is a failure, amber could not run. */
@Composable
fun RecentStrip(points: List<ProbePoint>, modifier: Modifier = Modifier) {
    val failed = StatusColors.offline
    val good = StatusColors.online
    val empty = MaterialTheme.colorScheme.surfaceVariant
    val maxLatency = points.filter { it.ok }.maxOfOrNull { it.latencyMs }?.coerceAtLeast(1) ?: 1
    Canvas(modifier.fillMaxWidth().height(28.dp)) {
        val slots = maxOf(points.size, 30)
        val gap = 2.dp.toPx()
        val width = (size.width - gap * (slots - 1)) / slots
        for (i in 0 until slots) {
            val x = i * (width + gap)
            drawRect(empty, topLeft = Offset(x, 0f), size = Size(width, size.height))
        }
        val offset = slots - points.size
        points.forEachIndexed { index, point ->
            val x = (index + offset) * (width + gap)
            val height = if (point.ok) size.height * (0.25f + 0.75f * point.latencyMs / maxLatency.toFloat()) else size.height
            drawRect(if (point.stage == "server") empty else if (point.ok) good else failed, topLeft = Offset(x, size.height - height), size = Size(width, height))
        }
    }
}
