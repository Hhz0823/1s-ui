package com.onesui.monitor.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.onesui.monitor.data.DetailTab
import com.onesui.monitor.data.Format
import com.onesui.monitor.data.MonitorController
import com.onesui.monitor.data.Screen
import com.onesui.monitor.data.Server
import com.onesui.monitor.data.UiState

private enum class StatusFilter(val label: String) { ALL("全部"), ONLINE("在线"), OFFLINE("离线") }

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ServersScreen(state: UiState, vm: MonitorController) {
    var filter by rememberSaveable { mutableStateOf(StatusFilter.ALL) }
    var panelFilter by rememberSaveable(state.panelId) { mutableStateOf("") }
    var group by rememberSaveable(state.panelId, panelFilter) { mutableStateOf("") }
    var query by rememberSaveable { mutableStateOf("") }
    var searching by rememberSaveable { mutableStateOf(false) }
    val selected = panelFilter.takeIf { state.allPanels && state.panels.any { p -> p.id == it } }
    val inScope = remember(state.data, state.panels, state.panelId, selected) {
        state.servers.filter { selected == null || it.panel.id == selected }
    }
    val groups = remember(inScope) { inScope.map { it.server.group }.filter { it.isNotBlank() }.distinct().sorted() }
    val scopeServers = remember(inScope) { inScope.map { it.server } }
    val onlineCount = remember(inScope) { inScope.count { it.server.online } }
    val shown = remember(inScope, filter, group, query) {
        val needle = query.trim()
        val selectedGroup = group.takeIf { it in groups }
        inScope.filter { item ->
            val server = item.server
            when (filter) {
                StatusFilter.ALL -> true
                StatusFilter.ONLINE -> server.online
                StatusFilter.OFFLINE -> !server.online
            } && (selectedGroup == null || server.group == selectedGroup) &&
                (needle.isEmpty() || listOf(server.name, server.hostname, server.remoteIp, server.publicHost, server.remark, server.region, server.landing?.region.orEmpty(), server.landing?.protocol.orEmpty(), item.panel.name)
                    .any { it.contains(needle, ignoreCase = true) })
        }
    }
    val loaded = state.scopedPanels.any { (selected == null || selected == it.id) && state.data[it.id]?.liveOverview != null }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { PanelSwitcher(state, vm, "服务器监控") },
                actions = {
                    IconButton(onClick = { searching = !searching; if (!searching) query = "" }) {
                        Icon(Icons.Default.Search, contentDescription = "搜索")
                    }
                    IconButton(onClick = vm::refresh) { Icon(Icons.Default.Refresh, contentDescription = "刷新") }
                    IconButton(onClick = { vm.navigate(Screen.SETTINGS) }) { Icon(Icons.Default.Settings, contentDescription = "设置") }
                },
            )
        },
        bottomBar = { HomeBar(state, vm) },
    ) { padding ->
        HomeGrid(padding) {
            if (searching) {
                fullRow {
                    OutlinedTextField(
                        value = query,
                        onValueChange = { query = it },
                        placeholder = { Text("搜索服务器、地区、协议或面板") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
            if (state.update.appUpdate && !state.update.dismissed) {
                fullRow(key = "update") { UpdateBanner(state, vm) }
            }
            fullRow { SummaryCard(scopeServers, state, loaded) }
            state.panelErrors.forEach { (panel, error) ->
                fullRow(key = "error-${panel.id}") {
                    val cached = state.data[panel.id]?.overview?.servers.orEmpty()
                    val previous = if (cached.isEmpty()) "" else "\n上次采样 ${cached.size} 台，已从实时统计中排除"
                    Text(
                        "${panel.name}：$error$previous",
                        color = MaterialTheme.colorScheme.error,
                        style = MaterialTheme.typography.bodySmall,
                        modifier = Modifier.padding(horizontal = 4.dp),
                    )
                }
            }
            fullRow {
                LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    items(StatusFilter.entries.toList()) { f ->
                        val count = when (f) {
                            StatusFilter.ALL -> inScope.size
                            StatusFilter.ONLINE -> onlineCount
                            StatusFilter.OFFLINE -> inScope.size - onlineCount
                        }
                        FilterChip(selected = filter == f, onClick = { filter = f }, label = { Text("${f.label} $count") })
                    }
                    if (state.allPanels) {
                        items(state.panels) { panel ->
                            FilterChip(
                                selected = panelFilter == panel.id,
                                onClick = { panelFilter = if (panelFilter == panel.id) "" else panel.id },
                                label = { Text(panel.name) },
                            )
                        }
                    }
                    items(groups) { g ->
                        FilterChip(selected = group == g, onClick = { group = if (group == g) "" else g }, label = { Text(g) })
                    }
                }
            }
            if (!loaded) {
                fullRow {
                    Box(Modifier.fillMaxWidth().padding(48.dp), contentAlignment = Alignment.Center) {
                        if (state.panelErrors.isNotEmpty()) {
                            TextButton(onClick = vm::refresh) { Text("重试") }
                        } else {
                            CircularProgressIndicator()
                        }
                    }
                }
            }
            if (loaded && shown.isEmpty()) {
                fullRow {
                    Section(if (inScope.isEmpty()) "暂无服务器" else "没有匹配的服务器") {
                        if (filter != StatusFilter.ALL || query.isNotBlank() || panelFilter.isNotBlank() || group.isNotBlank()) {
                            TextButton(onClick = { query = ""; panelFilter = ""; group = ""; filter = StatusFilter.ALL }) {
                                Text("清除筛选")
                            }
                        } else {
                            Text("在主控的服务器监控页添加子服务器，等待首次上报。", style = MaterialTheme.typography.bodyMedium)
                        }
                    }
                }
            }
            items(shown, key = { it.key }, contentType = { "server" }) { item ->
                ServerCard(
                    item.server, if (state.allPanels) item.panel.name else "", state.update.outdated(item.server.version),
                    onPing = if (state.features(item.panel.id).speedtest) ({ vm.openServer(item, DetailTab.PING) }) else null,
                    onClick = { vm.openServer(item) },
                )
            }
        }
    }
}

@Composable
private fun SummaryCard(servers: List<Server>, state: UiState, loaded: Boolean) {
    val online = remember(servers) { servers.filter { it.online } }
    val failures = state.panelErrors.size
    SignalBanner(state.settings.particleMotion) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(if (loaded) "在线 ${online.size} / ${servers.size}" else "在线 —", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
            val exits = servers.sumOf { it.landing?.count ?: 0 }
            if (exits > 0) Text(
                "落地线路 $exits", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.padding(start = 12.dp),
            )
            Spacer(Modifier.weight(1f))
            Text(
                if (failures > 0) "${failures} 个面板连接中断" else if (loaded) "实时" else "采样中",
                style = MaterialTheme.typography.labelSmall,
                color = if (failures > 0) StatusColors.warn else StatusColors.online,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.widthIn(max = 108.dp),
            )
        }
        Spacer(Modifier.height(14.dp))
        Row(Modifier.fillMaxWidth()) {
            Column(Modifier.weight(1f)) {
                Text("↑ 实时上传", color = MaterialTheme.colorScheme.secondary, style = MaterialTheme.typography.labelMedium)
                Text(if (loaded) networkRate(online.sumOf { it.netRate.sent }) else "—", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.SemiBold)
                if (loaded) Text("累计 " + Format.bytes(servers.sumOf { it.network.sent }), style = MaterialTheme.typography.labelSmall)
            }
            Column(Modifier.weight(1f)) {
                Text("↓ 实时下载", color = MaterialTheme.colorScheme.tertiary, style = MaterialTheme.typography.labelMedium)
                Text(if (loaded) networkRate(online.sumOf { it.netRate.recv }) else "—", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.SemiBold)
                if (loaded) Text("累计 " + Format.bytes(servers.sumOf { it.network.recv }), style = MaterialTheme.typography.labelSmall)
            }
        }
    }
}

@Composable
fun ServerCard(
    server: Server, panelName: String = "", outdated: Boolean = false,
    onPing: (() -> Unit)? = null, onClick: () -> Unit,
) {
    Card(
        onClick = onClick,
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Column(Modifier.padding(14.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                StatusDot(server.online)
                Spacer(Modifier.width(8.dp))
                val flag = Format.flag(server.region)
                Text(
                    (if (flag.isNotEmpty()) "$flag " else "") + server.name.ifBlank { server.hostname },
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                if (panelName.isNotBlank()) Tag(panelName)
                if (server.local) Tag("主控")
                if (outdated) Tag("可更新")
                Text(
                    if (server.online) Format.uptime(server.uptime) else Format.ago(server.lastSeen),
                    style = MaterialTheme.typography.labelSmall,
                    color = if (server.online) MaterialTheme.colorScheme.onSurfaceVariant else StatusColors.offline,
                )
            }
            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(top = 3.dp)) {
                Text(Format.osLabel(server), style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.weight(1f),
                    maxLines = 1, overflow = TextOverflow.Ellipsis)
                if (server.online && server.singBoxRunning) Tag("sing-box")
                if (server.online && server.xrayRunning) Tag("Xray")
            }
            LandingRow(server)
            Spacer(Modifier.height(13.dp))
            if (server.online) {
                Row(horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                    Meter("CPU", server.cpuPercent, if (server.cpuCores > 0) "${server.cpuCores} 核" else "", Modifier.weight(1f))
                    Meter("内存", server.memory.percent.takeIf { server.memory.total > 0 },
                        if (server.memory.total > 0) Format.bytes(server.memory.total) else "", Modifier.weight(1f))
                    Meter("磁盘", server.disk.percent.takeIf { server.disk.total > 0 },
                        if (server.disk.total > 0) Format.bytes(server.disk.total) else "", Modifier.weight(1f))
                }
                HorizontalDivider(Modifier.padding(vertical = 12.dp), color = MaterialTheme.colorScheme.outlineVariant)
                Row {
                    RateText("↑", server.netRate.sent, MaterialTheme.colorScheme.secondary, Modifier.weight(1f))
                    RateText("↓", server.netRate.recv, MaterialTheme.colorScheme.primary, Modifier.weight(1f))
                    Text("负载 %.2f".format(server.load1), style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            } else {
                Text("服务器离线，实时指标暂停更新", style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    if (server.online || server.lastSeen > 0) "总流量 ↑ ${Format.bytes(server.network.sent)}  ↓ ${Format.bytes(server.network.recv)}" else "尚未收到采样",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.weight(1f),
                )
                if (onPing != null && server.online) TextButton(onClick = onPing) { Text("Ping") }
            }
        }
    }
}

@Composable
internal fun LandingRow(server: Server) {
    val path = server.landing ?: return
    val accent = if (path.active != null && path.active > 0) MaterialTheme.colorScheme.secondary else MaterialTheme.colorScheme.onSurfaceVariant
    val origin = server.region.takeIf { Format.flag(it).isNotEmpty() } ?: "中转"
    val destination = path.region.ifBlank { "待定位" }
    val status = when {
        !server.online -> "已离线"
        path.active == null -> "上报已过期"
        path.active == 0 -> "已配置"
        else -> "${path.active} 连接"
    }
    Row(
        Modifier.fillMaxWidth().padding(top = 9.dp)
            .background(accent.copy(alpha = .09f), RoundedCornerShape(9.dp)).padding(horizontal = 10.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text("$origin  →  ${Format.flag(path.region)} $destination", color = accent,
            fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.labelMedium)
        Text(path.protocol.ifBlank { "落地" }, style = MaterialTheme.typography.labelSmall,
            modifier = Modifier.weight(1f).padding(horizontal = 9.dp), maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(status + if (path.count > 1) " · +${path.count - 1}" else "", color = accent,
            style = MaterialTheme.typography.labelSmall)
    }
}

@Composable
private fun Meter(title: String, value: Double?, detail: String, modifier: Modifier) {
    val accent = metricColor(title, value ?: 0.0)
    Column(modifier) {
        Text(if (detail.isBlank()) title else "$title · $detail", color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.labelSmall)
        Text(value?.let(Format::percent) ?: "—", fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.titleMedium)
        Box(Modifier.padding(top = 4.dp).fillMaxWidth().height(5.dp).clip(RoundedCornerShape(3.dp))
            .background(MaterialTheme.colorScheme.surfaceVariant)) {
            if (value != null) Box(Modifier.fillMaxWidth((value / 100).toFloat().coerceIn(0f, 1f)).height(5.dp).background(accent))
        }
    }
}

@Composable
private fun RateText(arrow: String, value: Long, color: Color, modifier: Modifier) {
    Text("$arrow ${networkRate(value)}", style = MaterialTheme.typography.labelMedium, color = color, modifier = modifier)
}

@Composable
fun Tag(text: String) {
    Text(
        text, maxLines = 1, overflow = TextOverflow.Ellipsis,
        style = MaterialTheme.typography.labelSmall,
        color = MaterialTheme.colorScheme.onSecondaryContainer,
        modifier = Modifier
            .padding(end = 6.dp).widthIn(max = 96.dp)
            .background(MaterialTheme.colorScheme.secondaryContainer, RoundedCornerShape(4.dp))
            .padding(horizontal = 6.dp, vertical = 1.dp),
    )
}
