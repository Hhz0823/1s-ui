package com.onesui.monitor.data

import java.util.Locale

/** One connection per round. All rates below come from five-second receiver reports. */
data class LivePlan(val target: Int = 18, val minimum: Int = 15, val rounds: Int = 2) {
    init {
        require(target in 1..50 && minimum in 1..target && rounds in 1..2)
    }
    val bytesPerSecond get() = target * 125_000L
    val estimatedMB get() = bytesPerSecond * rounds * SECONDS / 1_000_000.0

    companion object {
        const val SECONDS = 60
        const val INTERVAL = 5
        const val WINDOWS = SECONDS / INTERVAL
    }
}

data class LiveState(
    val plan: LivePlan = LivePlan(),
    val startedAt: Long = 0,
    val running: Boolean = false,
    val samples: List<Double> = emptyList(),
    val error: String? = null,
    val stopped: Boolean = false,
) {
    val complete get() = !running && samples.size == plan.rounds * LivePlan.WINDOWS && error == null && !stopped
    val below get() = samples.count { it < plan.minimum }
    val verdict: String get() = when {
        running -> "测试中"
        !complete -> "测试未完成"
        below > 0 -> "未达标"
        else -> "全部达标"
    }

    /** Deliberately leave out addresses, server names, tokens and raw errors. */
    fun report(): String = buildString {
        appendLine("直播上行体检 · " + Format.dateTime(startedAt))
        appendLine("手机 → 测速服务 · 单 TCP 连接 · 每轮 60 秒")
        appendLine("目标 ${plan.target} Mbps，最低 ${plan.minimum} Mbps，计划 ${plan.rounds} 轮")
        appendLine("$verdict · 收到 ${samples.size}/${plan.rounds * LivePlan.WINDOWS} 组，低于要求 $below 组")
        samples.chunked(LivePlan.WINDOWS).forEachIndexed { index, row ->
            appendLine("第 ${index+1} 轮 · 最低 ${rate(row.min())}，平均 ${rate(row.average())} Mbps")
            row.forEachIndexed { i, v ->
                appendLine("${i * LivePlan.INTERVAL}–${(i + 1) * LivePlan.INTERVAL} 秒  ${rate(v)} Mbps" + if (v < plan.minimum) "  低于要求" else "")
            }
        }
    }.trimEnd()

    companion object {
        fun rate(value: Double): String {
            // A value just below an integer threshold must not round up to a passing reading.
            val next = value.toInt() + 1
            return if (next - value <= 0.0005) "<$next" else String.format(Locale.US, "%.3f", value)
        }
    }
}
