package com.onesui.monitor.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.onesui.monitor.data.Format
import com.onesui.monitor.data.LivePlan
import com.onesui.monitor.data.LiveState
import com.onesui.monitor.data.MonitorController
import com.onesui.monitor.data.PingRecord
import com.onesui.monitor.data.UiState
import com.onesui.monitor.data.pingDelta
import java.util.Locale

@Composable
private fun CopyReport(text: String) {
    val clipboard = LocalClipboardManager.current
    var copied by rememberSaveable(text.hashCode()) { mutableStateOf(false) }
    OutlinedButton(onClick = { clipboard.setText(AnnotatedString(text)); copied = true }) {
        Text(if (copied) "已复制" else "复制脱敏报告")
    }
}

@Composable
fun PingHistory(history: List<PingRecord>, clear: () -> Unit) {
    Section("最近测试 · ${history.size} / 10") {
        Text("只保留本次查看的服务器结果。切换服务器后清空。", style = MaterialTheme.typography.bodySmall)
        pingDelta(history)?.let { Text(it, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.primary) }
        history.forEach { p ->
            Spacer(Modifier.height(8.dp))
            Text("${Format.dateTime(p.time)} · ${p.kind.label}", style = MaterialTheme.typography.labelMedium)
            val first = if (p.forward.received > 0) Format.ms(p.forward.avgMs) else "超时"
            Text("手机 $first · ${p.forward.received}/${p.forward.sent}" +
                (p.reverse?.let { "    服务器 ${Format.ms(it.avgMs)} · ${it.received}/${it.sent}" } ?: ""),
                style = MaterialTheme.typography.bodyMedium)
        }
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            CopyReport(history.joinToString("\n\n") { it.report() })
            TextButton(onClick = clear) { Text("清空") }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun LiveTab(state: UiState, vm: MonitorController) {
    val live = state.live
    var target by rememberSaveable(state.detailKey) { mutableStateOf(live.plan.target.toString()) }
    var minimum by rememberSaveable(state.detailKey) { mutableStateOf(live.plan.minimum.toString()) }
    var rounds by rememberSaveable(state.detailKey) { mutableStateOf(live.plan.rounds) }
    var confirm by rememberSaveable(state.detailKey) { mutableStateOf(false) }
    val rate = target.toIntOrNull() ?: 0
    val threshold = minimum.toIntOrNull() ?: 0
    val plan = if (rate in 1..50 && threshold in 1..rate) LivePlan(rate, threshold, rounds) else null
    val view = LocalView.current
    if (live.running) {
        DisposableEffect(view) {
            val previous = view.keepScreenOn
            view.keepScreenOn = true
            onDispose { view.keepScreenOn = previous }
        }
    }
    if (confirm && plan != null) {
        AlertDialog(
            onDismissRequest = { confirm = false },
            title = { Text("确认使用上行带宽") },
            text = { Text("目标 $rate Mbps，$rounds 轮各 60 秒。预计上传 ${plan.estimatedMB} MB 数据，另有协议开销。可能影响同一宽带的直播，请在空闲时测试。退出详情或切到后台将停止体检。") },
            confirmButton = { Button(onClick = { confirm = false; vm.startLiveUpload(plan) }) { Text("确认开始") } },
            dismissButton = { TextButton(onClick = { confirm = false }) { Text("取消") } },
        )
    }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Section("直播上行体检") {
            Text("手机到目标服务器的测速端口。每轮用一条 TCP 连接，按服务端每 5 秒实收判断，不代表经代理节点或推流平台的速度。",
                style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (!live.running) {
                Spacer(Modifier.height(10.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    OutlinedTextField(target, { target = it.filter(Char::isDigit).take(2) }, Modifier.weight(1f),
                        label = { Text("目标 Mbps") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number))
                    OutlinedTextField(minimum, { minimum = it.filter(Char::isDigit).take(2) }, Modifier.weight(1f),
                        label = { Text("最低要求 Mbps") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number))
                }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    for (n in 1..2) FilterChip(rounds == n, { rounds = n }, { Text("$n 轮 × 60 秒") })
                }
                if (plan == null) Text("请输入 1–50 的整数，最低要求不能高于目标。", color = MaterialTheme.colorScheme.error)
                else Text("预计上传 ${plan.estimatedMB} MB · 全部 ${rounds * LivePlan.WINDOWS} 组需达标", style = MaterialTheme.typography.labelMedium)
                Button(onClick = { confirm = true }, enabled = !state.testing && !state.pingingNodes && plan != null) {
                    Text(if (state.testing || state.pingingNodes) "其他测试进行中" else "开始体检")
                }
            } else {
                val total = live.plan.rounds * LivePlan.WINDOWS
                Spacer(Modifier.height(12.dp))
                LinearProgressIndicator(progress = { live.samples.size.toFloat() / total }, modifier = Modifier.fillMaxWidth())
                Text("已收到 ${live.samples.size} / $total 组 · 每 5 秒刷新")
                OutlinedButton(onClick = vm::stopSpeedTest) { Text("停止体检") }
            }
        }
        live.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        if (live.stopped) Text("测试已停止，仅显示已收到的结果。")
        if (live.samples.isNotEmpty()) LiveReport(live, state.previousLive)
    }
}

@Composable
private fun LiveReport(result: LiveState, previous: LiveState?) {
    val plan = result.plan
    Section(result.verdict + " · " + Format.dateTime(result.startedAt)) {
        Text("目标 ${plan.target} Mbps · 要求 ≥ ${plan.minimum} Mbps · ${result.below} 组低于要求",
            style = MaterialTheme.typography.bodySmall, color = if (result.below > 0) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant)
        if (result.complete && previous != null && previous.plan == plan) {
            val diff = result.samples.min() - previous.samples.min()
            Text(String.format(Locale.US, "最低值比上次相同设置 %+.2f Mbps", diff), color = MaterialTheme.colorScheme.primary)
        }
        if (!result.running) CopyReport(result.report())
    }
    result.samples.chunked(LivePlan.WINDOWS).forEachIndexed { index, row ->
        Section("第 ${index+1} 轮 · 实收 Mbps") {
            Row {
                LabelValue("最低", LiveState.rate(row.min()), Modifier.weight(1f))
                LabelValue("平均", LiveState.rate(row.average()), Modifier.weight(1f))
                LabelValue("最高", LiveState.rate(row.max()), Modifier.weight(1f))
            }
            Spacer(Modifier.height(8.dp))
            row.forEachIndexed { i, rate ->
                val bad = rate < plan.minimum
                Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("${i * LivePlan.INTERVAL}–${(i + 1) * LivePlan.INTERVAL} 秒", style = MaterialTheme.typography.labelMedium)
                    LinearProgressIndicator(progress = { (rate / plan.target).toFloat().coerceIn(0f, 1f) }, modifier = Modifier.weight(1f),
                        color = if (bad) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary)
                    Text(LiveState.rate(rate) + if (bad) " ↓" else "", color = if (bad) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface)
                }
            }
        }
    }
}
