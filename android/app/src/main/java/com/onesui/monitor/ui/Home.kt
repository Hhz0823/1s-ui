package com.onesui.monitor.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyGridItemScope
import androidx.compose.foundation.lazy.grid.LazyGridScope
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Home
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.onesui.monitor.data.ALL_PANELS
import com.onesui.monitor.data.MonitorController
import com.onesui.monitor.data.Screen
import com.onesui.monitor.data.UiState

/** Keep the summary, search and filters above the responsive card grid. */
@Composable
internal fun HomeGrid(padding: PaddingValues, hasFab: Boolean = false, content: LazyGridScope.() -> Unit) {
    LazyVerticalGrid(
        columns = GridCells.Adaptive(minSize = 320.dp),
        contentPadding = PaddingValues(
            start = 12.dp, end = 12.dp, top = padding.calculateTopPadding() + 4.dp,
            bottom = padding.calculateBottomPadding() + if (hasFab) 88.dp else 16.dp,
        ),
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
        modifier = Modifier.fillMaxSize(),
        content = content,
    )
}

internal fun LazyGridScope.fullRow(key: String? = null, content: @Composable LazyGridItemScope.() -> Unit) {
    item(key = key, span = { GridItemSpan(maxLineSpan) }, content = content)
}

/** The home tabs: servers of every panel, client devices, and proxy and node monitors. */
@Composable
fun HomeBar(state: UiState, vm: MonitorController) {
    NavigationBar(containerColor = MaterialTheme.colorScheme.surface, tonalElevation = 0.dp) {
        NavigationBarItem(
            selected = state.screen == Screen.SERVERS,
            onClick = { vm.showHome(Screen.SERVERS) },
            icon = { Icon(Icons.Default.Home, contentDescription = null) },
            label = { Text("服务器") },
        )
        NavigationBarItem(
            selected = state.screen == Screen.CLIENTS,
            onClick = { vm.showHome(Screen.CLIENTS) },
            icon = { Icon(Icons.AutoMirrored.Filled.Send, contentDescription = null) },
            label = { Text("客户端") },
        )
        NavigationBarItem(
            selected = state.screen == Screen.PROXIES,
            onClick = { vm.showHome(Screen.PROXIES) },
            icon = { Icon(Icons.Default.CheckCircle, contentDescription = null) },
            label = { Text("监测") },
        )
    }
}

/** Title that switches between one panel and all panels. */
@Composable
fun PanelSwitcher(state: UiState, vm: MonitorController, fallback: String) {
    var open by remember { mutableStateOf(false) }
    Box {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier.heightIn(min = 48.dp).clickable { open = true },
        ) {
            val title = when {
                state.allPanels -> "全部面板（${state.panels.size}）"
                else -> state.panel?.name ?: fallback
            }
            Column(Modifier.weight(1f, fill = false)) {
                Text(fallback, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.primary)
                Text(title, maxLines = 1, overflow = TextOverflow.Ellipsis,
                    style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
            }
            Icon(Icons.Default.ArrowDropDown, contentDescription = "切换面板")
        }
        DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
            if (state.panels.size > 1) {
                DropdownMenuItem(
                    text = { Text("全部面板") },
                    leadingIcon = { if (state.allPanels) Icon(Icons.Default.Check, contentDescription = null) },
                    onClick = { open = false; vm.selectPanel(ALL_PANELS) },
                )
                HorizontalDivider()
            }
            state.panels.forEach { panel ->
                DropdownMenuItem(
                    text = { Text(panel.name) },
                    leadingIcon = { if (panel.id == state.panelId) Icon(Icons.Default.Check, contentDescription = null) },
                    onClick = { open = false; vm.selectPanel(panel.id) },
                )
            }
            HorizontalDivider()
            DropdownMenuItem(
                text = { Text("绑定新面板…", color = MaterialTheme.colorScheme.primary) },
                onClick = { open = false; vm.navigate(Screen.BIND) },
            )
        }
    }
}
