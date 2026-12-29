package com.onesui.monitor.ui

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.ui.text.font.FontWeight
import android.animation.ValueAnimator
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.LocalContentColor
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.delay
import kotlin.math.sin

@Composable
internal fun SignalBanner(animate: Boolean, content: @Composable ColumnScope.() -> Unit) {
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    val phase = remember { mutableFloatStateOf(0f) }
    val light = lightSurface
    val ink = remember(light) {
        Brush.linearGradient(if (light) listOf(Color.White, Color(0xFFE8F4FF), Color(0xFFE9EAFF))
            else listOf(Color(0xFF102840), Color(0xFF0A1830), Color(0xFF251F50)))
    }
    val spectrum = remember(light) {
        Brush.horizontalGradient(if (light) listOf(Color(0xFF008982), Color(0xFF235AF3), Color(0xFF943FDA))
            else listOf(Color(0xFF34FFDE), Color(0xFF549FFF), Color(0xFFFF89DD)))
    }
    LaunchedEffect(lifecycle, animate) {
        if (!animate) return@LaunchedEffect
        lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) {
            while (ValueAnimator.areAnimatorsEnabled()) {
                delay(80)
                phase.floatValue = (phase.floatValue + .035f) % 6.2831855f
            }
        }
    }
    Box(Modifier.fillMaxWidth().clip(RoundedCornerShape(18.dp)).background(ink)) {
        CompositionLocalProvider(LocalContentColor provides MaterialTheme.colorScheme.onSurface) {
            Column(Modifier.padding(start = 18.dp, top = 18.dp, end = 18.dp, bottom = 53.dp), content = content)
        }
        // Only invalidate this draw layer. The measurements and server list
        // do not recompose as the phase changes.
        Canvas(Modifier.fillMaxWidth().height(48.dp).align(Alignment.BottomCenter)) {
            val time = phase.floatValue
            val count = (size.width / 5.dp.toPx()).toInt().coerceIn(42, 128)
            val radius = .95.dp.toPx()
            for (i in 0..count) {
                val x = i.toFloat() / count
                val mid = .56f + sin(x * 10f - time) * .14f
                val spread = sin(x * 7f + time) * .29f
                for (row in -4..4) {
                    val y = mid + spread * row / 4f
                    drawCircle(spectrum, radius, Offset(x * size.width, y * size.height), .86f - (row+4)*.066f)
                }
                if (i % 9 == 0) {
                    val y = .32f + sin(14f * i + time) * .27f
                    drawCircle(spectrum, radius * 1.35f, Offset(x * size.width, y * size.height), .72f)
                }
            }
        }
    }
}


@Composable
internal fun BannerFact(label: String, value: String, modifier: Modifier = Modifier) {
    Column(modifier) {
        Text(label, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(value, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
    }
}
