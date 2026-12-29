package com.onesui.monitor.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.LazyRow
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
import androidx.compose.runtime.remember
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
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
    val inScope = remember(state.data, state.panels, state.panelId, panelFilter) {
        val selected = panelFilter.takeIf { state.allPanels && state.panels.any { p -> p.id == it } }
        state.servers.filter { selected == null || it.panel.id == selected }
    }
    val groups = remember(inScope) { inScope.map { it.server.group }.filter { it.isNotBlank() }.distinct().sorted() }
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
                (needle.isEmpty() || listOf(server.name, server.hostname, server.remoteIp, server.publicHost, server.remark, item.panel.name)
                    .any { it.contains(needle, ignoreCase = true) })
        }
    }
    val loaded = state.scopedPanels.any { state.data[it.id]?.overview != null }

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
        LazyVerticalGrid(
            columns = GridCells.Adaptive(minSize = 320.dp),
            contentPadding = PaddingValues(start = 12.dp, end = 12.dp, top = padding.calculateTopPadding() + 4.dp, bottom = padding.calculateBottomPadding() + 16.dp),
            horizontalArrangement = Arrangement.spacedBy(10.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
            modifier = Modifier.fillMaxSize(),
        ) {
            if (searching) {
                item(span = { GridItemSpan(maxLineSpan) }) {
                    OutlinedTextField(
                        value = query,
                        onValueChange = { query = it },
                        placeholder = { Text("按名称、主机名、IP 或面板搜索") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
            if (state.update.appUpdate && !state.update.dismissed) {
                item(span = { GridItemSpan(maxLineSpan) }, key = "update") { UpdateBanner(state, vm) }
            }
            item(span = { GridItemSpan(maxLineSpan) }) { SummaryCard(inScope.map { it.server }, state, loaded) }
            state.panelErrors.forEach { (panel, error) ->
                item(span = { GridItemSpan(maxLineSpan) }, key = "error-${panel.id}") {
                    Text(
                        "${panel.name}：$error",
                        color = MaterialTheme.colorScheme.error,
                        style = MaterialTheme.typography.bodySmall,
                        modifier = Modifier.padding(horizontal = 4.dp),
                    )
                }
            }
            item(span = { GridItemSpan(maxLineSpan) }) {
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
                item(span = { GridItemSpan(maxLineSpan) }) {
                    Box(Modifier.fillMaxWidth().padding(48.dp), contentAlignment = Alignment.Center) {
                        if (state.panelErrors.isNotEmpty()) {
                            TextButton(onClick = vm::refresh) { Text("重试") }
                        } else {
                            CircularProgressIndicator()
                        }
                    }
                }
            }
            items(shown, key = { it.key }) { item ->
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
    val online = servers.filter { it.online }
    val failures = state.panelErrors.size
    SignalBanner(state.settings.particleMotion) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text("在线 ${online.size} / ${servers.size}", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
            Spacer(Modifier.width(12.dp))
            Text(
                if (failures > 0) "${failures} 个面板连接中断" else if (loaded) "实时" else "采样中",
                style = MaterialTheme.typography.labelSmall,
                color = if (failures > 0) Color(0xFFFFC781) else Color(0xFF68EBCB),
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false),
            )
        }
        Spacer(Modifier.height(14.dp))
        Row(Modifier.fillMaxWidth()) {
            Column(Modifier.weight(1f)) {
                Text("↑ 实时上传", color = Color(0xFF72F1DF), style = MaterialTheme.typography.labelMedium)
                Text(if (loaded) Format.rate(online.sumOf { it.netRate.sent }) else "—", style = MaterialTheme.typography.titleLarge)
                Text("累计 " + Format.bytes(servers.sumOf { it.network.sent }), style = MaterialTheme.typography.labelSmall)
            }
            Column(Modifier.weight(1f)) {
                Text("↓ 实时下载", color = Color(0xFFC4C2FF), style = MaterialTheme.typography.labelMedium)
                Text(if (loaded) Format.rate(online.sumOf { it.netRate.recv }) else "—", style = MaterialTheme.typography.titleLarge)
                Text("累计 " + Format.bytes(servers.sumOf { it.network.recv }), style = MaterialTheme.typography.labelSmall)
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
        elevation = CardDefaults.cardElevation(defaultElevation = 1.dp),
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
            val os = Format.osLabel(server)
            if (os.isNotBlank()) {
                Text(os, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Spacer(Modifier.height(10.dp))
            UsageBar("CPU", server.cpuPercent, if (server.cpuCores > 0) "${server.cpuCores} 核" else "")
            Spacer(Modifier.height(6.dp))
            UsageBar("内存", server.memory.percent, "${Format.bytes(server.memory.used)} / ${Format.bytes(server.memory.total)}")
            Spacer(Modifier.height(6.dp))
            UsageBar("磁盘", server.disk.percent, "${Format.bytes(server.disk.used)} / ${Format.bytes(server.disk.total)}")
            Spacer(Modifier.height(10.dp))
            Row {
                RateText("↑", server.netRate.sent, StatusColors.upload, Modifier.weight(1f))
                RateText("↓", server.netRate.recv, StatusColors.download, Modifier.weight(1f))
                Text(
                    "负载 %.2f".format(server.load1),
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    "总流量 ↑ ${Format.bytes(server.network.sent)}  ↓ ${Format.bytes(server.network.recv)}",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.weight(1f),
                )
                if (onPing != null) TextButton(onClick = onPing) { Text("Ping") }
            }
        }
    }
}

@Composable
private fun RateText(arrow: String, value: Long, color: Color, modifier: Modifier) {
    Text("$arrow ${Format.rate(value)}", style = MaterialTheme.typography.labelMedium, color = color, modifier = modifier)
}

@Composable
fun Tag(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.labelSmall,
        color = MaterialTheme.colorScheme.onSecondaryContainer,
        modifier = Modifier
            .padding(end = 6.dp)
            .background(MaterialTheme.colorScheme.secondaryContainer, RoundedCornerShape(4.dp))
            .padding(horizontal = 6.dp, vertical = 1.dp),
    )
}
