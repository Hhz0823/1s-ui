package com.onesui.monitor.ui

import android.os.Build
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import com.onesui.monitor.data.AppSettings
import com.onesui.monitor.data.ThemeMode

private val LightColors = lightColorScheme(
    primary = Color(0xFF175FE5),
    secondary = Color(0xFF087A70),
    background = Color(0xFFF2F5FA),
    surface = Color(0xFFFFFFFF),
    surfaceVariant = Color(0xFFEDEFF3),
)

private val DarkColors = darkColorScheme(
    primary = Color(0xFF5DDBF5),
    secondary = Color(0xFF54E1B6),
    background = Color(0xFF070D17),
    surface = Color(0xFF101927),
    surfaceVariant = Color(0xFF19273A),
)

@Composable
fun MonitorTheme(settings: AppSettings, content: @Composable () -> Unit) {
    val dark = when (settings.themeMode) {
        ThemeMode.SYSTEM -> isSystemInDarkTheme()
        ThemeMode.LIGHT -> false
        ThemeMode.DARK -> true
    }
    val context = LocalContext.current
    val colors = when {
        settings.dynamicColor && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S ->
            if (dark) dynamicDarkColorScheme(context) else dynamicLightColorScheme(context)
        dark -> DarkColors
        else -> LightColors
    }
    MaterialTheme(colorScheme = colors, content = content)
}
