package com.onesui.monitor.ui

import androidx.compose.runtime.remember
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.Box
import androidx.compose.ui.Alignment
import androidx.compose.foundation.layout.imePadding
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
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
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import com.onesui.monitor.data.BindCode
import com.onesui.monitor.data.BindResult
import com.onesui.monitor.data.MonitorController
import com.onesui.monitor.data.UiState
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun BindScreen(state: UiState, vm: MonitorController) {
    var name by rememberSaveable { mutableStateOf("") }
    var url by rememberSaveable { mutableStateOf("") }
    var key by remember { mutableStateOf("") }
    var showKey by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var error by rememberSaveable { mutableStateOf<String?>(null) }
    var trustPrompt by remember { mutableStateOf<String?>(null) }
    var httpPrompt by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    val clipboard = LocalClipboardManager.current

    fun submit(pin: String = "", confirmedHttp: String? = null) {
        if (busy) return
        busy = true
        error = null
        scope.launch {
            when (val result = vm.bind(name, url, key, pin, confirmedHttp = confirmedHttp)) {
                BindResult.Success -> Unit
                is BindResult.NeedsHttpConfirmation -> httpPrompt = result.url
                is BindResult.NeedsTrust -> trustPrompt = result.fingerprint
                is BindResult.Failure -> error = result.message
            }
            busy = false
        }
    }

    fun applyCode(text: String): Boolean {
        val code = BindCode.parse(text) ?: return false
        url = code.url
        key = code.key
        submit()
        return true
    }

    val scanner = rememberLauncherForActivityResult(ScanContract()) { result ->
        val text = result.contents ?: return@rememberLauncherForActivityResult
        if (!applyCode(text)) error = "这不是面板的绑定二维码"
    }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text("绑定面板") },
                navigationIcon = {
                    if (state.panels.isNotEmpty()) {
                        IconButton(onClick = { vm.back() }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回") }
                    }
                },
            )
        },
    ) { padding ->
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
            Column(
                Modifier
                    .widthIn(max = 620.dp)
                    .fillMaxWidth().imePadding()
                    .padding(padding)
                    .verticalScroll(rememberScrollState())
                    .padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                SignalBanner(state.settings.particleMotion) {
                    Text("1S-UI", style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
                    Text("服务器监控  ·  线路状态  ·  资源告警", style = MaterialTheme.typography.labelLarge)
                }
                ThemeChoice(state.settings.themeMode, vm)
                Text(
                    "在主控「设置 → 监控与桌面」生成绑定码。仅需查看时，可关闭测速、代理监测管理和客户端代理管理权限。",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(
                        onClick = {
                            scanner.launch(
                                ScanOptions()
                                    .setDesiredBarcodeFormats(ScanOptions.QR_CODE)
                                    .setPrompt("扫描面板里的绑定二维码")
                                    .setBeepEnabled(false)
                                    .setOrientationLocked(false)
                            )
                        },
                        enabled = !busy,
                        modifier = Modifier.weight(1f),
                    ) { Text("扫码绑定") }
                    OutlinedButton(
                        onClick = {
                            val text = clipboard.getText()?.text.orEmpty()
                            if (!applyCode(text)) error = "剪贴板里没有绑定码，请在网页复制绑定码后重试"
                        },
                        enabled = !busy,
                        modifier = Modifier.weight(1f),
                    ) { Text("粘贴绑定码") }
                }
                Text("手动连接", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                OutlinedTextField(
                    value = name,
                    onValueChange = { name = it },
                    label = { Text("名称（可选）") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = url,
                    onValueChange = { url = it },
                    label = { Text("面板地址") },
                    placeholder = { Text("https://panel.example.com/") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = key,
                    onValueChange = { key = it },
                    label = { Text("监控密钥") },
                    singleLine = true,
                    visualTransformation = if (showKey) VisualTransformation.None else PasswordVisualTransformation(),
                    trailingIcon = { TextButton(onClick = { showKey = !showKey }) { Text(if (showKey) "隐藏" else "显示") } },
                    modifier = Modifier.fillMaxWidth(),
                )
                error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                Button(onClick = { submit() }, enabled = !busy, modifier = Modifier.fillMaxWidth().height(48.dp)) {
                    if (busy) CircularProgressIndicator(Modifier.height(18.dp), strokeWidth = 2.dp) else Text("连接并绑定")
                }
                Spacer(Modifier.height(24.dp))
            }
        }
    }

    httpPrompt?.let { address ->
        ConfirmHttp(address, { httpPrompt = null }) { submit(confirmedHttp = address) }
    }
    trustPrompt?.let { fingerprint ->
        AlertDialog(
            onDismissRequest = { trustPrompt = null },
            title = { Text("信任这个证书吗？") },
            text = {
                Text(
                    "面板使用的 HTTPS 证书不被系统信任（常见于自签证书）。请确认下面的指纹与面板证书一致，再选择信任。之后证书一旦变化，App 会拒绝连接。\n\nSHA-256：\n$fingerprint",
                )
            },
            confirmButton = {
                TextButton(onClick = { trustPrompt = null; submit(fingerprint) }) { Text("信任并绑定") }
            },
            dismissButton = { TextButton(onClick = { trustPrompt = null }) { Text("取消") } },
        )
    }
}

@Composable
internal fun ConfirmHttp(address: String, dismiss: () -> Unit, confirm: () -> Unit) {
    AlertDialog(
        onDismissRequest = dismiss,
        title = { Text("确认使用远程 HTTP？") },
        text = { Text("连接和后续刷新会向以下地址明文发送监控密钥。建议改用 HTTPS。\n\n$address") },
        confirmButton = { TextButton(onClick = { dismiss(); confirm() }) { Text("确认并连接") } },
        dismissButton = { TextButton(onClick = dismiss) { Text("取消") } },
    )
}
