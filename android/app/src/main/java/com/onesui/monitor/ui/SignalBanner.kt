package com.onesui.monitor.ui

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
    val ink = remember { Brush.horizontalGradient(listOf(Color(0xFF0F2036), Color(0xFF171A3D))) }
    val spectrum = remember { Brush.horizontalGradient(listOf(Color(0xFF34FFDE), Color(0xFF549FFF), Color(0xFFFF89DD))) }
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
        CompositionLocalProvider(LocalContentColor provides Color.White) {
            Column(Modifier.padding(start = 18.dp, top = 18.dp, end = 18.dp, bottom = 53.dp), content = content)
        }
        // Only invalidate this draw layer. The measurements and server list
        // do not recompose as the phase changes.
        Canvas(Modifier.fillMaxWidth().height(48.dp).align(Alignment.BottomCenter)) {
            val time = phase.floatValue
            val count = (size.width / 5.dp.toPx()).toInt().coerceIn(42, 128)
            for (row in 0..6) {
                for (i in 0..count) {
                    val x = i.toFloat() / count
                    val y = .55f + sin(x * 8f + row * .32f + time) * .28f + sin(x * 12f - time) * .12f
                    drawCircle(spectrum, 1.dp.toPx(), Offset(x * size.width, y * size.height), .95f - row * .09f)
                }
            }
        }
    }
}
