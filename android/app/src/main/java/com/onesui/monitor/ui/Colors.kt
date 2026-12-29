package com.onesui.monitor.ui

import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance

internal val lightSurface: Boolean
    @Composable get() = MaterialTheme.colorScheme.surface.luminance() > 0.5f

object StatusColors {
    val online: Color @Composable get() = if (lightSurface) Color(0xFF067454) else Color(0xFF53DBB4)
    val offline: Color @Composable get() = MaterialTheme.colorScheme.error
    val warn: Color @Composable get() = if (lightSurface) Color(0xFF915000) else Color(0xFFFFC166)
    val upload: Color @Composable get() = MaterialTheme.colorScheme.tertiary
    val download: Color @Composable get() = MaterialTheme.colorScheme.primary
}

@Composable
fun usageColor(percent: Double): Color = when {
    percent >= 90 -> StatusColors.offline
    percent >= 75 -> StatusColors.warn
    else -> StatusColors.online
}
