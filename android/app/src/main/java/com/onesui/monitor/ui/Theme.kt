package com.onesui.monitor.ui

import androidx.compose.material3.Shapes
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.unit.dp
import android.os.Build
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.compositionLocalOf
import com.onesui.monitor.data.Format
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import com.onesui.monitor.data.AppSettings
import com.onesui.monitor.data.ThemeMode

private val PanelShapes = Shapes(
    small = RoundedCornerShape(10.dp),
    medium = RoundedCornerShape(14.dp),
    large = RoundedCornerShape(18.dp),
)

private val LightColors = lightColorScheme(
    primary = Color(0xFF235AF3),
    onPrimary = Color.White,
    primaryContainer = Color(0xFFDFEBFF),
    onPrimaryContainer = Color(0xFF0C4099),
    secondary = Color(0xFF007864),
    secondaryContainer = Color(0xFFDDF0FF),
    onSecondaryContainer = Color(0xFF0C4D92),
    tertiary = Color(0xFF7146C2),
    background = Color(0xFFF5F8FC),
    onBackground = Color(0xFF111E36),
    surface = Color.White,
    onSurface = Color(0xFF111E36),
    surfaceVariant = Color(0xFFEAF0F7),
    onSurfaceVariant = Color(0xFF455975),
    surfaceContainer = Color.White,
    outline = Color(0xFF7788A0),
    outlineVariant = Color(0xFFDCE3EE),
)

private val DarkColors = darkColorScheme(
    primary = Color(0xFF68DBFF),
    onPrimary = Color(0xFF042A38),
    primaryContainer = Color(0xFF12374B),
    onPrimaryContainer = Color(0xFFB7EEFF),
    secondary = Color(0xFF46E4BE),
    secondaryContainer = Color(0xFF133749),
    onSecondaryContainer = Color(0xFF7CE5FA),
    tertiary = Color(0xFFBAACFF),
    background = Color(0xFF060A12),
    onBackground = Color(0xFFF0F5FF),
    surface = Color(0xFF101725),
    onSurface = Color(0xFFF0F5FF),
    surfaceVariant = Color(0xFF192435),
    onSurfaceVariant = Color(0xFFA9BCD5),
    surfaceContainer = Color(0xFF101725),
    outline = Color(0xFF889CBB),
    outlineVariant = Color(0xFF26364D),
)

private val LocalRateInBits = compositionLocalOf { false }

@Composable
internal fun networkRate(bytesPerSecond: Long) = Format.rate(bytesPerSecond, LocalRateInBits.current)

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
    CompositionLocalProvider(LocalRateInBits provides settings.rateInBits) {
        MaterialTheme(colorScheme = colors, shapes = PanelShapes, content = content)
    }
}
