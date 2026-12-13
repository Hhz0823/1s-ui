<template>
  <div class="usage-bar" :data-metric="metric" :class="{ 'usage-bar--compact': compact }">
    <div v-if="!compact" class="usage-bar__head">
      <span>{{ label }}</span>
      <strong>{{ valueText }}</strong>
    </div>
    <svg class="usage-bar__track" width="100%" aria-hidden="true">
      <rect width="100%" height="100%" fill="rgba(var(--v-theme-on-surface), .1)" />
      <rect class="usage-bar__fill" :class="`usage-bar__fill--${tone}`" :width="`${fill}%`" height="100%" />
    </svg>
    <small v-if="compact" class="usage-bar__value">{{ valueText }}</small>
    <small v-if="!compact && detail" class="usage-bar__detail" dir="ltr">{{ detail }}</small>
  </div>
</template>

<script lang="ts" setup>
import { computed } from 'vue'
import { clampPercent, percent, usageTone } from '@/utils/monitor'

const props = defineProps<{ label?: string, metric?: 'memory' | 'disk', value?: number, detail?: string, compact?: boolean, text?: string }>()
const fill = computed(() => clampPercent(props.value))
const tone = computed(() => props.value == null ? 'idle' : usageTone(props.value))
const valueText = computed(() => props.text ?? percent(props.value))
</script>

<style scoped>
.usage-bar { min-width: 0; display: flex; flex-direction: column; gap: 4px; }
.usage-bar__head { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; font-size: 0.8rem; }
.usage-bar__head span { color: rgba(var(--v-theme-on-surface), 0.6); }
.usage-bar__head strong { font-weight: 500; white-space: nowrap; }
.usage-bar__track { display: block; height: 8px; border-radius: 4px; overflow: hidden; }
.usage-bar--compact .usage-bar__track { height: 6px; border-radius: 3px; }
.usage-bar[data-metric=memory] { --meter-color: #7166df; }
.usage-bar[data-metric=disk] { --meter-color: #13ae86; }
.usage-bar__fill--success { fill: var(--meter-color, var(--ui-accent)); }
.usage-bar__fill--warning { fill: #f76b15; }
.usage-bar__fill--error { fill: #e5484d; }
.usage-bar__fill--idle { fill: transparent; }
.usage-bar__detail, .usage-bar__value { color: rgba(var(--v-theme-on-surface), 0.58); font-size: 0.7rem; line-height: 1.2; }
.usage-bar__value { text-align: center; }
</style>
