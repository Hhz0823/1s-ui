<template>
  <section v-if="counts.length || transfers.length" class="fleet-summary" :aria-label="t('ops.fleet')">
    <div class="metrics">
      <h2 v-if="orbit && visible.online !== false" class="fleet-title" aria-live="polite" aria-atomic="true">
        {{ t(online.length === nodes.length ? 'ops.allOnline' : 'ops.fleetStatus', { online:online.length, offline:nodes.length-online.length }) }}
      </h2>
      <div v-if="counts.length" class="counts">
        <div v-for="stat in counts" :key="stat.key" :data-stat="stat.key">
          <button v-if="stat.key === 'alerts'" class="alert-filter" :aria-pressed="attention" type="button"
            :aria-label="t(stat.title) + ' · ' + stat.value" @click="$emit('attention')" />
          <template v-if="orbit && stat.key === 'online'">{{ t('ops.fleetSize', { total:nodes.length }) }}</template>
          <template v-else-if="orbit && stat.key === 'regions'">{{ t('ops.regionCount', { count:regions.length }) }}</template>
          <template v-else>
            <span class="label"><v-icon v-if="!orbit" :icon="stat.icon" size="16" />{{ t(stat.title) }}</span>
            <strong dir="ltr" :class="{ warning: stat.key === 'alerts' && stat.value }">
              {{ ready ? stat.value : '—' }}
              <small v-if="ready && stat.total != null">/ {{ stat.total }}</small>
            </strong>
          </template>
        </div>
      </div>
      <div v-if="transfers.length" class="transfers">
        <div v-for="item in transfers" :key="item.key">
          <span class="label">{{ t(item.title) }}</span>
          <span class="reading" dir="ltr" :title="t('dash.download')">
            <v-icon icon="mdi-arrow-down" size="16" />{{ item.download }}
          </span>
          <span class="reading" dir="ltr" :title="t('dash.upload')">
            <v-icon icon="mdi-arrow-up" size="16" />{{ item.upload }}
          </span>
        </div>
      </div>
    </div>
    <div v-if="visible.regions !== false" class="map" role="group" :aria-label="t('monitor.regionOverview')">
      <button v-for="pin in pins" :key="pin.code" type="button"
        :data-state="pin.state"
        :style="{ left: pin.x + '%', top: pin.y + '%' }"
        :aria-label="pin.title" :title="pin.title" :aria-pressed="region === pin.code"
        @click="region = region === pin.code ? '' : pin.code" />
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useTheme } from 'vuetify'
import { useI18n } from 'vue-i18n'
import type { AgentNode } from '@/types/agents'
import { bytes, rate, type monitorRegions, regionName, serverNeedsAttention } from '@/utils/monitor'
import centers from '@/assets/region-centers.json'

const { t, locale } = useI18n()
const theme = useTheme()
const orbit = computed(() => theme.global.name.value === 'orbit')
const props = withDefaults(defineProps<{
  nodes: AgentNode[]
  regions: ReturnType<typeof monitorRegions>
  ready: boolean
  attention: boolean
  visible?: Record<string, boolean>
}>(), { visible: () => ({}) })
defineEmits<{ attention: [] }>()
const region = defineModel<string>('region', { required: true })
const online = computed(() => props.nodes.filter(n => n.online))
const counts = computed(() => [
  {key:'online', title:'monitor.currentOnline', icon:'mdi-server-outline', value:online.value.length, total:props.nodes.length},
  {key:'regions', title:'monitor.regionOverview', icon:'mdi-earth', value:props.regions.length},
  {key:'cores', title:'agent.cores', icon:'mdi-chip', value:online.value.filter(n => n.report.cores?.singbox_running || n.report.cores?.xray_running).length, total:online.value.length},
  {key:'alerts', title:'monitor.attention', icon:'mdi-alert-circle-outline', value:props.nodes.filter(serverNeedsAttention).length},
].filter(item => props.visible[item.key] !== false))

function total(field: 'net_rate'|'network'|'traffic', direction: 'recv'|'sent') {
  const nodes = field === 'net_rate' ? online.value : props.nodes
  let sum: number | undefined
  for (const node of nodes) {
    const value = (field === 'traffic' ? node.traffic : node.report[field])?.[direction]
    if (value != null) sum = (sum ?? 0) + value
  }
  return sum == null ? '—' : field === 'net_rate' ? rate(sum) : bytes(sum)
}
const transfers = computed(() => ([
  {key:'speed', title:'monitor.networkSpeed', field:'net_rate'},
  {key:'traffic', title:'monitor.trafficOverview', field:'network'},
  {key:'period', title:'monitor.periodTraffic', field:'traffic'},
] as const).filter(item => props.visible[item.key] !== false)
  .map(item => ({...item, download:total(item.field,'recv'), upload:total(item.field,'sent')})))

// Natural Earth 1:50m country label points projected onto world-dots.svg.
// Only the configured region is used. No IP lookup or map tile requests.
const pins = computed(() => props.regions.flatMap(({code, count, online}) => {
  if (!Object.hasOwn(centers, code)) return []
  const [x, y] = centers[code as keyof typeof centers]
  const name = regionName(code, locale.value) || code
  const title = name + ' · ' + t('monitor.totalNodes', { total: count, online })
  const state = online === 0 ? 'offline' : online < count ? 'partial' : 'online'
  return [{code, x:x/360*100, y:y/152*100, title, state}]
}))
</script>

<style scoped>
[data-stat="alerts"] { position: relative; }
.alert-filter { z-index: 1; position: absolute; inset: -4px; border-radius: var(--ui-radius-control); }
.alert-filter:is(:hover,[aria-pressed=true]) { background: rgba(var(--v-theme-primary),.09); }
.alert-filter[aria-pressed=true] { outline: 1px solid var(--ui-accent); }
[data-stat="alerts"] .label::after { content: '›'; color: var(--ui-link); }

.fleet-summary {
  display: flex;
  align-items: center;
  gap: 4%;
  padding: 22px clamp(20px, 2.3vw, 34px);
  border: 1px solid var(--ops-border);
  border-radius: var(--ops-radius);
  box-shadow: var(--ops-card-shadow);
  background: radial-gradient(ellipse 42% 140% at 85% 55%, rgba(var(--v-theme-primary),.055), transparent), var(--ops-surface);
  font-variant-numeric: tabular-nums;
  container-type: inline-size;
}
.metrics { min-width: 0; flex: 1; }
.counts, .transfers { display: flex; gap: 12px; }
.counts > div, .transfers > div { display: flex; flex-direction: column; justify-content: space-between; flex: 1; min-width: 0; }
.label, .reading { display: flex; gap: 6px; align-items: center; }
.label { font-size: .82rem; color: rgba(var(--v-theme-on-surface),.68); line-height: 1.45; }
.label .v-icon { color: var(--ui-link); }
.counts strong { display: block; width: fit-content; margin-top: 4px; font-weight: 550; font-size: 1.85rem; line-height: 1.25; letter-spacing: -.035em; }
.counts small { font-size: .58em; font-weight: 450; color: var(--ops-muted); letter-spacing: 0; }
.warning { color: rgb(var(--v-theme-warning)); }
.counts + .transfers { border-top: 1px solid var(--ops-border); margin-top: 17px; padding-top: 15px; }
.transfers .label { margin-bottom: 5px; }
.reading { font-size: 1rem; line-height: 1.6; font-weight: 500; gap: 4px; width: fit-content; }
.reading .v-icon { color: var(--ui-accent); }
.reading + .reading .v-icon { color: #13ae86; }
.map {
  flex: 0 0 42%; max-width: 540px; margin-block: -15px;
  position: relative; aspect-ratio: 360 / 152; direction: ltr;
}
.map::before {
  content: ''; position: absolute; inset: 0;
  -webkit-mask: url('@/assets/world-dots.svg') center / contain no-repeat;
  mask: url('@/assets/world-dots.svg') center / contain no-repeat;
  background: color-mix(in srgb, var(--ui-link) 31%, var(--ui-surface));
}
.map button {
  --pin:var(--ui-accent);
  appearance: none; background: none; border: 0; padding: 0;
  position: absolute; transform: translate(-50%,-50%); width: 22px; height: 22px;
  display: grid; place-items: center; border-radius: 50%; cursor: pointer;
}
.map button[data-state=offline] { --pin:rgb(var(--v-theme-error)); }
.map button[data-state=partial] { --pin:rgb(var(--v-theme-warning)); }
.map button::before {
  content: ''; position: static; width: 9px; height: 9px; border-radius: 50%; box-sizing: content-box;
  background: var(--pin); border: 1.5px solid var(--ui-surface);
  box-shadow: 0 0 0 4px color-mix(in srgb, var(--pin) 17%, transparent);
  transition: transform var(--ui-duration) var(--ui-ease);
}
.map button:is(:hover,:focus-visible,[aria-pressed=true]) { z-index: 1; }
.map button:is(:hover,:focus-visible,[aria-pressed=true])::before { transform: scale(1.28); outline: 1px solid var(--pin); outline-offset:2px; }
.map:has([aria-pressed=true]) button:not([aria-pressed=true]) { opacity:.45; }
@container (max-width: 900px) {
  .map { flex-basis: 35%; }
  .counts strong { font-size: 1.55rem; }
  .label { font-size: .76rem; }
}
@container (max-width: 745px) {
  .map { display: none; }
}
@container (max-width: 460px) {
  .label { font-size: .72rem; }
  .counts { gap: 5px; }
  .counts .v-icon { display: none; }
  .counts .label { overflow-wrap: anywhere; }
  .counts strong { max-width: 100%; overflow-wrap: anywhere; }
  .counts strong { font-size: 1.32rem; }
  .counts + .transfers { margin-top: 12px; padding-top: 10px; }
  .transfers { gap: 5px; }
  .reading { font-size: clamp(.68rem, 3.55cqi, .82rem); gap: 1px; }
  .reading .v-icon { font-size: 12px !important; }
}
@container (max-width: 280px) {
  .label { font-size: .67rem; }
  .counts strong { font-size: 1.14rem; }
  .reading { font-size: .66rem; }
}
@media(max-width:600px) {
  .fleet-summary { padding: 15px 12px; }
}
</style>
