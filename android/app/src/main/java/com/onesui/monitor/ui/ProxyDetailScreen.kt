package com.onesui.monitor.ui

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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.onesui.monitor.data.Capability
import com.onesui.monitor.data.Format
import com.onesui.monitor.data.Messages
import com.onesui.monitor.data.MonitorController
import com.onesui.monitor.data.MonitorKind
import com.onesui.monitor.data.NodeItem
import com.onesui.monitor.data.ProbeResult
import com.onesui.monitor.data.ProxyMonitor
import com.onesui.monitor.data.UiState

private val ranges = listOf(3_600L to "1 小时", 21_600L to "6 小时", 86_400L to "24 小时", 259_200L to "3 天")

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun ProxyDetailScreen(state: UiState, vm: MonitorController) {
    val detail = state.proxyDetail
    val monitor = detail?.monitor ?: state.proxies.firstOrNull { it.panel.id == state.proxyPanelId && it.monitor.id == state.proxyId }?.monitor
    val canManage = state.features(state.proxyPanelId).manageProxies
    var deleting by remember { mutableStateOf(false) }
    Scaffold(
        topBar = {
            TopAppBar(
                title = {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        if (monitor != null) {
                            StatusBadge(monitor.status)
                            Spacer(Modifier.width(8.dp))
                        }
                        Text(monitor?.name ?: "代理监测", maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                },
                navigationIcon = {
                    IconButton(onClick = { vm.back() }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回") }
                },
                actions = {
                    if (canManage && monitor != null) {
                        IconButton(enabled = !state.proxyBusy, onClick = { state.proxyPanelId?.let { vm.editProxy(it, monitor) } }) {
                            Icon(Icons.Default.Edit, contentDescription = "编辑")
                        }
                    }
                    IconButton(onClick = vm::refresh) { Icon(Icons.Default.Refresh, contentDescription = "刷新") }
                },
            )
        },
    ) { padding ->
        Column(
            Modifier
                .fillMaxSize()
                .padding(padding)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 12.dp, vertical = 4.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            state.proxyError?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
            if (monitor == null) {
                Box(Modifier.fillMaxWidth().padding(48.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
                return@Column
            }
            Section("状态") {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        proxyStatusText(monitor.status),
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                        color = proxyStatusColor(monitor.status),
                    )
                    Spacer(Modifier.weight(1f))
                    Tag(monitorTag(monitor))
                }
                SelectionContainer {
                    Text(
                        "${monitor.host}:${monitor.port}" + if (monitor.username.isNotBlank()) " · 用户 ${monitor.username}" else "",
                        style = MaterialTheme.typography.bodyMedium,
                    )
                }
                nodeSource(monitor)?.let { Text(it, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                Text(
                    "${checkedBy(monitor)} · 每 ${Format.interval(monitor.interval)}" + if (monitor.target.isNotBlank()) " · ${monitor.target}" else "",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                monitor.last?.let { last ->
                    Spacer(Modifier.height(8.dp))
                    ProbeSummary(last, monitor.isNode)
                }
            }
            state.proxyAction?.let { action ->
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(action, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
                    if (!state.proxyBusy) TextButton(onClick = vm::clearProxyAction) { Text("知道了") }
                }
            }
            if (canManage) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(enabled = !state.proxyBusy, onClick = vm::checkProxyNow) { Text("立即检测") }
                    OutlinedButton(enabled = !state.proxyBusy, onClick = { vm.setProxyEnabled(!monitor.enabled) }) { Text(if (monitor.enabled) "暂停检测" else "恢复检测") }
                    OutlinedButton(enabled = !state.proxyBusy, onClick = { deleting = true }) { Text("删除", color = MaterialTheme.colorScheme.error) }
                }
            }

            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                ranges.forEach { (seconds, label) ->
                    FilterChip(selected = state.proxyRange == seconds, onClick = { vm.setProxyRange(seconds) }, label = { Text(label) })
                }
            }
            if (detail != null) {
                val checks = detail.points.sumOf { it.checks }
                val failures = detail.points.sumOf { it.failures }
                Section("延迟与可用率") {
                    Row {
                        LabelValue("可用率", if (checks > 0) String.format(java.util.Locale.US, "%.2f%%", (checks - failures) * 100.0 / checks) else "-", Modifier.weight(1f))
                        LabelValue("检测次数", checks.toString(), Modifier.weight(1f))
                        LabelValue("失败", failures.toString(), Modifier.weight(1f))
                    }
                    if (detail.missedChecks > 0) {
                        Text("探测服务器未完成 ${detail.missedChecks} 次检测，已从可用率中排除。", style = MaterialTheme.typography.bodySmall)
                    }
                    val points = remember(detail) { detail.timeline(System.currentTimeMillis() / 1000) }
                    if (checks > failures && points.size >= 2) {
                        Spacer(Modifier.height(8.dp))
                        LineChart(
                            series = listOf(
                                ChartSeries("末段均值", MaterialTheme.colorScheme.primary, points.map { p -> p.latencyMs.takeIf { p.checks > p.failures } }),
                                ChartSeries("末段峰值", MaterialTheme.colorScheme.tertiary, points.map { p -> p.maxMs.toDouble().takeIf { p.checks > p.failures } }),
                            ),
                            maxValue = null,
                            formatValue = { "${it.toLong()} ms" },
                            startLabel = if (detail.range >= 86400) Format.dateTime(points.first().time) else Format.time(points.first().time),
                            endLabel = if (detail.range >= 86400) Format.dateTime(points.last().time) else Format.time(points.last().time),
                        )
                    } else {
                        Text(if (checks > 0) "该时段没有成功的延迟样本。" else "该时段暂无检测数据。", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                if (detail.exitIps.isNotEmpty()) {
                    Section("出口 IP") {
                        detail.exitIps.forEach { exit ->
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text("${Format.flag(exit.country)} ${exit.ip}", style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
                                Text(
                                    "${exit.checks} 次 · 最近 ${Format.dateTime(exit.lastSeen)}",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                }
                if (detail.failures.isNotEmpty()) {
                    Section("最近失败") {
                        detail.failures.forEach { failure ->
                            Column(Modifier.padding(vertical = 3.dp)) {
                                Text(Format.dateTime(failure.time), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                Text(Messages.probe(failure, monitor.isNode), style = MaterialTheme.typography.bodySmall)
                            }
                        }
                    }
                }
            }
            Spacer(Modifier.height(16.dp))
        }
    }

    if (deleting) {
        AlertDialog(
            onDismissRequest = { deleting = false },
            title = { Text("删除这个代理监测？") },
            text = { Text("面板会删除它和全部检测记录。") },
            confirmButton = { TextButton(onClick = { deleting = false; vm.deleteProxy() }) { Text("删除") } },
            dismissButton = { TextButton(onClick = { deleting = false }) { Text("取消") } },
        )
    }
}

/** One check: latency broken into steps, exit IP, or why it failed. */
@Composable
fun ProbeSummary(result: ProbeResult, node: Boolean = false) {
    if (!result.ok) {
        Text(Messages.probe(result, node), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error)
        if (result.time > 0) {
            Text(Format.dateTime(result.time), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        return
    }
    Row {
        LabelValue("总延迟", "${result.latencyMs} ms", Modifier.weight(1f))
        LabelValue(if (node) "连接节点" else "连接代理", "${result.connectMs} ms", Modifier.weight(1f))
        LabelValue(if (node) "节点握手" else "代理握手", if (result.handshakeMs > 0) "${result.handshakeMs} ms" else "-", Modifier.weight(1f))
    }
    Row {
        LabelValue("TLS", if (result.tlsMs > 0) "${result.tlsMs} ms" else "-", Modifier.weight(1f))
        LabelValue("首包", "${result.ttfbMs} ms", Modifier.weight(1f))
        LabelValue("检测时间", if (result.time > 0) Format.dateTime(result.time).replace(" ", "\n") else "—", Modifier.weight(1f))
    }
    if (result.exitIp.isNotBlank()) {
        SelectionContainer {
            Text("出口 IP  ${Format.flag(result.country)} ${result.exitIp}", style = MaterialTheme.typography.bodyMedium)
        }
    }
}

private val intervals = listOf(30, 60, 300, 600, 1800, 3600)
private val targets = mapOf(
    "https://www.cloudflare.com/cdn-cgi/trace" to "Cloudflare",
    "https://api.ip.sb/geoip" to "IP.SB",
    "https://api-ipv4.ip.sb/geoip" to "IP.SB IPv4",
    "https://api-ipv6.ip.sb/geoip" to "IP.SB IPv6",
    "https://api.ipapi.is" to "ipapi.is",
    "https://api.internetdata.io/myip" to "InternetData",
)

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun ProxyEditScreen(state: UiState, vm: MonitorController) {
    val editing = state.editing ?: return
    val input = editing.input
    val kind = editing.kind
    val features = state.features(editing.panelId)
    val servers = state.data[editing.panelId]?.overview?.servers.orEmpty()
    var portText by remember(editing.panelId, input.id) { mutableStateOf(if (input.port > 0) input.port.toString() else "") }
    var serverMenu by remember { mutableStateOf(false) }
    var sourceMenu by remember { mutableStateOf(false) }
    var inboundMenu by remember { mutableStateOf(false) }
    var advanced by remember(editing.panelId, input.id) { mutableStateOf(false) }
    val node = kind != MonitorKind.PROXY
    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(if (input.id == 0L) "添加监测" else "编辑监测") },
                navigationIcon = {
                    IconButton(onClick = { vm.back() }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回") }
                },
            )
        },
    ) { padding ->
        Column(
            Modifier
                .fillMaxSize()
                .padding(padding)
                .verticalScroll(rememberScrollState())
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            if (state.panels.size > 1) {
                Text("面板：${state.panels.firstOrNull { it.id == editing.panelId }?.name.orEmpty()}", style = MaterialTheme.typography.labelLarge)
            }
            if (features.nodeMonitors || node) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    listOf(
                        MonitorKind.PROXY to "SOCKS5 / HTTP 代理",
                        MonitorKind.LINK to "节点链接",
                        MonitorKind.INBOUND to "服务器上的节点",
                    ).forEach { (value, label) ->
                        FilterChip(selected = kind == value, onClick = { vm.setEditKind(value) }, label = { Text(label) })
                    }
                }
            }

            when (kind) {
                MonitorKind.PROXY -> {
                    OutlinedTextField(
                        value = input.link,
                        onValueChange = { value -> vm.updateEditing { it.copy(link = value) } },
                        label = { Text("粘贴代理链接（可选）") },
                        placeholder = { Text("socks5://用户:密码@IP:端口") },
                        supportingText = { Text("支持 socks5://、http://、v2rayN 的 socks:// 链接和 IP:端口:用户名:密码；填了链接会代替下面的地址和账号") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                MonitorKind.LINK -> {
                    OutlinedTextField(
                        value = input.link,
                        onValueChange = { value -> vm.updateEditing { it.copy(link = value.trim()) } },
                        label = { Text("节点分享链接") },
                        placeholder = { Text(if (editing.original?.isNode == true && editing.original.nodeInboundId == 0L) "留空保留已保存链接" else "vless://… vmess://… hy2://…") },
                        supportingText = { Text("vless://、vmess://、trojan://、ss://、hy2://、tuic://、anytls:// 和 naive 链接；链接只保存在面板，App 之后不会再显示它") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                MonitorKind.INBOUND -> {
                    Text("节点所在服务器", style = MaterialTheme.typography.labelLarge)
                    Box {
                        val source = servers.firstOrNull { !it.local && it.id == input.nodeServerId }
                        OutlinedButton(onClick = { sourceMenu = true }, modifier = Modifier.fillMaxWidth()) {
                            Text(if (input.nodeServerId == 0L) "主控本机" else source?.name ?: "服务器 #${input.nodeServerId}", modifier = Modifier.weight(1f))
                            Text("更换", color = MaterialTheme.colorScheme.primary)
                        }
                        DropdownMenu(expanded = sourceMenu, onDismissRequest = { sourceMenu = false }) {
                            DropdownMenuItem(text = { Text("主控本机") }, onClick = { sourceMenu = false; vm.setNodeServer(0) })
                            servers.filter { !it.local }.forEach { server ->
                                val ready = server.can(Capability.NODE_LINK)
                                DropdownMenuItem(
                                    text = { Text(server.name + when { !ready -> "（需更新面板）"; !server.online -> "（离线）"; else -> "" }) },
                                    enabled = ready,
                                    onClick = { sourceMenu = false; vm.setNodeServer(server.id) },
                                )
                            }
                        }
                    }
                    Text("节点", style = MaterialTheme.typography.labelLarge)
                    Box {
                        val inbounds = editing.inbounds
                        val chosen = inbounds?.firstOrNull { it.id == input.nodeInboundId }
                        OutlinedButton(onClick = { inboundMenu = true }, enabled = !inbounds.isNullOrEmpty(), modifier = Modifier.fillMaxWidth()) {
                            Text(
                                when {
                                    inbounds == null -> "正在读取节点…"
                                    chosen != null -> inboundLabel(chosen)
                                    input.nodeInboundId != 0L -> "入站 #${input.nodeInboundId}"
                                    else -> "选择节点"
                                },
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f),
                            )
                        }
                        DropdownMenu(expanded = inboundMenu, onDismissRequest = { inboundMenu = false }) {
                            inbounds.orEmpty().forEach { inbound ->
                                DropdownMenuItem(
                                    text = { Text(inboundLabel(inbound)) },
                                    onClick = { inboundMenu = false; vm.updateEditing { it.copy(nodeInboundId = inbound.id) } },
                                )
                            }
                        }
                    }
                    editing.inboundsError?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
                    Text(
                        "面板用这个节点第一个启用用户的链接来检测，并且跟随服务器上的改动；链接不会发到手机。",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            OutlinedTextField(
                value = input.name,
                onValueChange = { value -> vm.updateEditing { it.copy(name = value) } },
                label = { Text("名称（可选）") },
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            if (kind == MonitorKind.PROXY && input.link.isBlank()) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterChip(selected = input.type != "http", onClick = { vm.updateEditing { it.copy(type = "socks5") } }, label = { Text("SOCKS5") })
                    FilterChip(selected = input.type == "http", onClick = { vm.updateEditing { it.copy(type = "http") } }, label = { Text("HTTP") })
                }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = input.host,
                        onValueChange = { value -> vm.updateEditing { it.copy(host = value.trim()) } },
                        label = { Text("地址") },
                        singleLine = true,
                        modifier = Modifier.weight(2f),
                    )
                    OutlinedTextField(
                        value = portText,
                        onValueChange = { value ->
                            portText = value.filter { it.isDigit() }.take(5)
                            vm.updateEditing { it.copy(port = portText.toIntOrNull() ?: 0) }
                        },
                        label = { Text("端口") },
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                        modifier = Modifier.weight(1f),
                    )
                }
                OutlinedTextField(
                    value = input.username,
                    onValueChange = { value -> vm.updateEditing { it.copy(username = value) } },
                    label = { Text("用户名（可选）") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = input.password.orEmpty(),
                    enabled = !editing.forgetPassword,
                    onValueChange = { value -> vm.updateEditing { it.copy(password = value.ifEmpty { null }) } },
                    label = { Text("密码（可选）") },
                    placeholder = { if (editing.canReusePassword && !editing.forgetPassword) Text("留空保留已保存密码") },
                    singleLine = true,
                    visualTransformation = PasswordVisualTransformation(),
                    modifier = Modifier.fillMaxWidth(),
                )
                if (editing.original?.hasPassword == true) {
                    SwitchRow("移除已保存的密码", editing.forgetPassword, vm::forgetProxyPassword)
                    if (!editing.canReusePassword && !editing.forgetPassword && input.password == null) {
                        Text("代理或探测服务器已变更，请重新填写密码。", color = MaterialTheme.colorScheme.error)
                    }
                }
            }

            Text("由哪台服务器检测", style = MaterialTheme.typography.labelLarge)
            Box {
                val current = servers.firstOrNull { !it.local && it.id == input.serverId }
                OutlinedButton(onClick = { serverMenu = true }, modifier = Modifier.fillMaxWidth()) {
                    Text(
                        if (input.serverId == 0L) "主控本机" else current?.name ?: "服务器 #${input.serverId}",
                        modifier = Modifier.weight(1f),
                    )
                    Text("更换", color = MaterialTheme.colorScheme.primary)
                }
                DropdownMenu(expanded = serverMenu, onDismissRequest = { serverMenu = false }) {
                    DropdownMenuItem(text = { Text("主控本机") }, onClick = { serverMenu = false; vm.updateEditing { it.copy(serverId = 0) } })
                    servers.filter { !it.local }.forEach { server ->
                        // Old panels check SOCKS5 / HTTP only; their capability list has no node checks.
                        val ready = !node || server.capabilities.isEmpty() || server.can(Capability.NODE_CHECKS)
                        DropdownMenuItem(
                            text = { Text(server.name + when { !ready -> "（需更新面板）"; !server.online -> "（离线）"; else -> "" }) },
                            enabled = ready,
                            onClick = { serverMenu = false; vm.updateEditing { it.copy(serverId = server.id) } },
                        )
                    }
                }
            }
            Text(
                if (node) {
                    "检测从这台服务器发起，经节点访问测试网址。选家里的飞牛 NAS 或 OpenWrt，就能看到节点在家里网络下能不能用。"
                } else {
                    "检测从这台服务器发起。代理只允许中转服务器 IP 连接时，选那台中转服务器；子服务器需要已更新到支持代理检测的版本。"
                },
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )

            val target = input.target.ifBlank { targets.keys.first() }
            val targetName = targets[target] ?: "自定义"
            TextButton(onClick = { advanced = !advanced }) {
                Text(if (advanced) "收起进阶配置" else "进阶配置 · 每 ${Format.interval(input.interval)} · $targetName")
            }
            if (advanced) {
                Text("检测间隔", style = MaterialTheme.typography.labelLarge)
                ChoiceRow(intervals, input.interval, { Format.interval(it) }) { value -> vm.updateEditing { it.copy(interval = value) } }
                Text("IP 检测点", style = MaterialTheme.typography.labelLarge)
                ChoiceRow(targets.keys.toList(), target, { targets.getValue(it) }) { value -> vm.updateEditing { it.copy(target = value) } }
                OutlinedTextField(
                    value = input.target,
                    isError = !editing.validTarget,
                    onValueChange = { value -> vm.updateEditing { it.copy(target = value.trim()) } },
                    label = { Text("自定义测试网址（可选）") },
                    placeholder = { Text("留空使用 Cloudflare") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
            if (!editing.validTarget) {
                Text("请在进阶配置填写有效的 HTTP 或 HTTPS 网址，不要包含账号或密码。", color = MaterialTheme.colorScheme.error)
            }
            SwitchRow("启用检测", input.enabled) { value -> vm.updateEditing { it.copy(enabled = value) } }

            editing.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            editing.testResult?.let { result ->
                Section(if (result.ok) "测试通过" else "测试失败") { ProbeSummary(result, node) }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = vm::testEditing, enabled = !editing.busy && editing.validTarget, modifier = Modifier.weight(1f)) { Text("测试") }
                Button(onClick = vm::saveEditing, enabled = !editing.busy && editing.validTarget, modifier = Modifier.weight(1f)) {
                    if (editing.busy) CircularProgressIndicator(Modifier.height(18.dp), strokeWidth = 2.dp) else Text("保存")
                }
            }
            Spacer(Modifier.height(24.dp))
        }
    }
}

private fun inboundLabel(inbound: NodeItem): String =
    "${inbound.tag} · ${Format.protocol(inbound.type)} · ${inbound.port}"

/** The protocol a monitor checks: SOCKS5, HTTP, or a node's (VLESS, HY2…). */
fun monitorTag(monitor: ProxyMonitor): String =
    if (monitor.isNode) Format.protocol(monitor.protocol.ifBlank { "节点" }) else Format.protocol(monitor.type)

/** Where a node picked from a server's inbounds comes from. */
fun nodeSource(monitor: ProxyMonitor): String? = when {
    !monitor.isNode || monitor.nodeInboundId == 0L -> null
    monitor.nodeServerId == 0L -> "节点来自主控本机"
    else -> "节点来自 ${monitor.nodeServerName.ifBlank { "服务器 #${monitor.nodeServerId}" }}"
}
