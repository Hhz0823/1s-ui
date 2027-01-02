<template>
  <section class="network-pulse" :aria-label="t('fleet.pulse.network')">
    <div v-if="trend" class="signal-trend">
      <slot v-if="sampled || hasHistory" />
      <small v-else>{{ t(paused ? 'fleet.pulse.paused' : 'fleet.pulse.connecting') }}</small>
    </div>
    <div v-else class="signal-art"><SpectrumWave /></div>
    <div class="pulse-title">
      <span class="beacon" :class="{paused}" />
      <h2>{{ t('fleet.pulse.network') }}</h2>
      <small>{{ paused ? t('fleet.pulse.paused') : sampled ? interval : t('fleet.pulse.connecting') }}</small>
      <RateUnit />
    </div>
    <div class="rates">
      <div v-for="item in directions" :key="item.label" class="direction">
        <span><v-icon :icon="item.icon" size="16" /> {{ item.label }}</span>
        <div dir="ltr" class="speed"><strong :class="{pending:item.number==='—'}">{{item.number}}</strong><span>{{item.unit}}</span></div>
        <small v-if="item.total != null">{{ item.totalLabel }} <bdi>{{bytes(item.total)}}</bdi></small>
      </div>
    </div>
    <div class="pulse-tools">
      <button type="button" :aria-pressed="trend" :aria-label="t('fleet.trend')" :title="t(trend ? 'fleet.motion.title' : 'fleet.trend')"
        @click="toggleTrend">
        <v-icon :icon="trend ? 'mdi-waveform' : 'mdi-chart-line'" size="18"/>
      </button>
      <button v-if="!trend" type="button" class="motion" :aria-label="motionLabel" :title="motionLabel"
        @click="setAppearance('motion', stopped ? 'auto' : 'static')">
        <v-icon :icon="stopped ? 'mdi-play' : 'mdi-pause'" size="17"/>
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { HumanReadable } from '@/plugins/utils'
import { appearance, setAppearance } from '@/plugins/themes'
import { rate, rateInBits } from '@/utils/monitor'
import RateUnit from '@/components/monitor/RateUnit.vue'
import SpectrumWave from '@/components/SpectrumWave.vue'

const props = defineProps<{ up?: number, down?: number, sent?: number, recv?: number, paused?: boolean, hasHistory?: boolean, interval?: string }>()
const { t } = useI18n()
const trend=ref(false)
try{trend.value=localStorage.getItem('networkTrend')==='1'}catch{/* private window */}
function toggleTrend(){
  trend.value=!trend.value
  try{localStorage.setItem('networkTrend',trend.value?'1':'0')}catch{/* keep this tab's choice */}
}
const stopped = computed(() => appearance.motion === 'static')
const motionLabel = computed(() => t(stopped.value ? 'fleet.motion.play' : 'fleet.motion.pause'))
const sampled = computed(() => Number.isFinite(props.up) || Number.isFinite(props.down))
const bytes = (n: number) => n === 0 ? '0 ' + t('stats.B') : HumanReadable.sizeFormat(n, 1)
const directions = computed(() => [
  { label:t('fleet.pulse.upload'), icon:'mdi-arrow-top-right', speed:props.up, totalLabel:t('dash.totalSent'), total:props.sent },
  { label:t('fleet.pulse.download'), icon:'mdi-arrow-bottom-left', speed:props.down, totalLabel:t('dash.totalRecv'), total:props.recv },
].map(item => {
  const [number, unit] = Number.isFinite(item.speed) && !props.paused ? rate(item.speed).split(' ') : ['—', rateInBits.value ? 'bps' : 'B/s']
  return { ...item, number, unit }
}))
</script>

<style scoped>
.network-pulse {
  position:relative; isolation:isolate; overflow:hidden; color:var(--ui-label);
  border-radius:calc(var(--app-surface-radius,var(--ui-radius-card)) + 2px);
  border:1px solid color-mix(in srgb,var(--signal-blue) 28%,var(--ui-separator));
  background:var(--instrument);
  backdrop-filter:var(--card-blur,none); -webkit-backdrop-filter:var(--card-blur,none);
  box-shadow:inset 0 1px 0 color-mix(in srgb,var(--signal-blue) 28%,transparent),var(--ui-shadow);
  padding:clamp(20px,2.2vw,30px) clamp(22px,2.6vw,34px); font-variant-numeric:tabular-nums;
  container-type:inline-size;
}
.network-pulse::after {
  content:''; position:absolute; inset:0 0 auto; height:1.5px; pointer-events:none;
  background:linear-gradient(90deg,transparent,color-mix(in srgb,var(--signal-cyan,var(--signal-blue)) 65%,transparent) 32%,color-mix(in srgb,var(--signal-purple) 55%,transparent) 72%,transparent);
}
.signal-art { position:absolute; inset:0 0 0 auto; width:min(70%,calc(100% - 280px)); z-index:-1; mask-image:linear-gradient(90deg,transparent,#000 32%); }
.signal-art::before { content:''; position:absolute; inset:0;
  background-image:linear-gradient(var(--instrument-grid) 1px,transparent 1px),linear-gradient(90deg,var(--instrument-grid) 1px,transparent 1px);
  background-size:38px 38px; mask-image:radial-gradient(ellipse,black 12%,transparent 80%); }
[dir="rtl"] .signal-art { left:0; right:auto; transform:scaleX(-1); }
.pulse-title,.rates,.direction>span,.speed { display:flex; align-items:center; }
.pulse-title { gap:10px; padding-inline-end:72px; flex-wrap:wrap; }
.pulse-title small { order:2; }
.pulse-title h2 { font-size:.98rem; font-weight:620; color:inherit; letter-spacing:.02em; }
.beacon { position:relative; width:7px; height:7px; border-radius:100%; background:#53efc4; box-shadow:0 0 12px #21edc891; }
.beacon.paused { background:#ffcb86; box-shadow:none; }
@media(prefers-reduced-motion:no-preference) {
  :root:not([data-motion=static]) .beacon:not(.paused)::before { content:''; position:absolute; inset:0; border-radius:inherit; border:1px solid #53efc4; animation:ping 3s ease-out infinite; }
}
@keyframes ping { 0% {transform:scale(1);opacity:.8} 52%,100% {transform:scale(3);opacity:0} }
small { color:var(--ui-secondary); font-size:.76rem; line-height:1.45; }
.rates { margin-top:18px; gap:clamp(34px,4vw,74px); }
.direction { --ink:var(--signal-teal); min-width:138px; }
.direction+.direction { --ink:var(--signal-purple); }
.direction>span { font-size:.85rem; color:var(--ink); gap:4px; font-weight:550; }
.speed { margin:5px 0 6px; align-items:baseline; gap:.44em; line-height:1.08; }
[dir="rtl"] .speed { justify-content:flex-end; }
.speed strong { font-size:clamp(2rem,3.8cqw,2.8rem); letter-spacing:-.046em; font-weight:610; }
.speed strong.pending { font-size:clamp(1.35rem,2.4cqw,1.75rem); font-weight:450; color:var(--ui-secondary); opacity:.72; letter-spacing:0; }
.speed span { font-size:.9rem; color:var(--ui-secondary); }
bdi { color:var(--ui-secondary); margin-inline-start:4px; }
.signal-trend { position:absolute; inset:48px 24px 15px auto; width:calc(100% - 440px); display:grid; place-items:center; }
[dir=rtl] .signal-trend { left:24px; right:auto; }
.signal-trend :deep(.monitor-chart) { height:100%; }
.signal-trend :deep(.svg-chart) { color:var(--ui-secondary); }
.pulse-tools { position:absolute; inset-block-start:10px; inset-inline-end:12px; display:flex; gap:6px; }
.pulse-tools button {
  border-radius:10px; width:34px; height:34px; display:grid; place-items:center;
  color:var(--ui-label); background:var(--hud-glass,color-mix(in srgb,var(--ui-surface) 74%,transparent));
  border:1px solid color-mix(in srgb,var(--signal-blue) 24%,var(--ui-separator));
  backdrop-filter:blur(10px); -webkit-backdrop-filter:blur(10px);
  transition:border-color var(--ui-duration),color var(--ui-duration),background-color var(--ui-duration);
}
@media (hover:hover) and (pointer:fine) {
  .pulse-tools button:hover { color:var(--ui-link); border-color:var(--ui-link); background:var(--ui-surface); }
}
@media (prefers-reduced-motion:reduce) { .motion { display:none; } }
@container (max-width:760px) {
  .signal-art { width:62%; mask-image:linear-gradient(90deg,transparent 5%,#000 56%); }
}
@container (max-width:740px) {
  .signal-trend { width:auto; height:126px; inset:auto 12px 12px!important; }
  .signal-trend ~ .rates { margin-bottom:142px; }
}
@container (max-width:570px) {
  .signal-art { width:110%; height:100px; top:auto; bottom:-8px; mask-image:linear-gradient(transparent,#000 35%); }
  .rates { display:grid; grid-template-columns:1fr 1fr; gap:12px; margin-block:14px 75px; }
  .direction { min-width:0; }
  .speed { flex-wrap:wrap; gap:4px; }
  .speed strong { font-size:clamp(1.44rem,8cqw,2.25rem); }
  small,.speed span { font-size:.72rem; }
  bdi { display:inline-block; margin:0; }
}
@container (max-width:325px) {
  .direction small bdi { display:block; }
  .pulse-title { gap:5px; }
}
</style>
