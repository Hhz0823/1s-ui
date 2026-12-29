<template>
  <section class="fleet-summary" :aria-label="t('ops.fleet')" v-if="counts.length || transfers.length || visible.speed !== false">
    <div class="atlas" :class="{'no-map':!showMap,compact,wall}">
      <div class="counts" v-if="counts.length">
        <div v-for="stat in counts" :key="stat.key" :data-stat="stat.key">
          <button v-if="stat.key === 'alerts'" class="alert-filter" :aria-pressed="attention" type="button"
            :aria-label="t(stat.title) + ' · ' + stat.value" :title="t('atlas.alertHint')" @click="$emit('attention')" />
          <v-menu v-if="stat.key === 'regions' && regions.length" location="bottom start" :offset="6">
            <template #activator="{ props }">
              <button class="region-filter" v-bind="props" type="button" :aria-label="t(stat.title)+' · '+stat.value" />
            </template>
            <v-list nav min-width="220" density="compact" :aria-label="t('monitor.regionOverview')">
              <v-list-item :active="!region" :title="t('atlas.allRegions')" @click="region = ''" />
              <v-list-item v-for="r in regions" :key="r.code" :active="r.code === region" :title="regionName(r.code,locale) || r.code" @click="region = region === r.code ? '' : r.code">
                <template #prepend><RegionFlag :region="r.code" decorative class="me-3"/></template>
                <template #append><small>{{ t('online') }} {{ r.online }} / {{ r.count }}</small></template>
              </v-list-item>
            </v-list>
          </v-menu>
          <span class="label"><v-icon :icon="stat.icon" size="16" />{{ t(stat.title) }}<v-icon v-if="stat.key==='alerts' || stat.key==='regions' && regions.length" :icon="stat.key==='alerts'?'mdi-chevron-right':'mdi-chevron-down'" size="14"/></span>
          <strong dir="ltr" :class="{ warning: stat.key === 'alerts' && stat.value }">
            {{ stat.value }} <small v-if="stat.total != null">/ {{ stat.total }}</small>
          </strong>
        </div>
      </div>
      <div v-if="visible.speed !== false" class="bandwidth">
        <div class="flow">
          <template v-if="mode==='bandwidth' || compact">
          <span dir="ltr" :title="t('monitor.downSpeed')"><v-icon icon="mdi-arrow-down" size="17" />{{ total('net_rate','recv') }}</span>
          <span dir="ltr" :title="t('monitor.upSpeed')"><v-icon icon="mdi-arrow-up" size="17" />{{ total('net_rate','sent') }}</span>
          </template>
          <template v-else>
            <span v-for="(line,i) in chart?.datasets" :key="line.label" class="metric-readout">
              <i :style="{background:line.borderColor}"/>{{line.label}}
              <bdi dir="ltr">{{ format(line.data.at(-1),i===1) }}</bdi>
            </span>
          </template>
          <RateUnit v-if="!wall && (mode==='bandwidth' || compact)"/>
          <span v-if="wall && chart" class="inspect">{{ t('atlas.history') }}</span>
          <button v-else-if="chart" type="button" class="inspect" :aria-label="t('atlas.history')" :title="t('atlas.replayHint')" @click="$emit('inspect',undefined,keys[0])">
            <v-icon icon="mdi-history" size="16" /><bdi>{{ t('atlas.history') }}</bdi><v-icon icon="mdi-chevron-right" size="15" />
          </button>
          <button v-if="!wall" type="button" class="fold" :aria-expanded="!compact" :aria-label="foldLabel"
            :title="foldLabel" @click="folded = !folded">
            <v-icon :icon="compact?'mdi-chevron-down':'mdi-chevron-up'" size="19"/>
          </button>
        </div>
        <div v-if="chart && !compact" class="trend-options">
          <div role="group" :aria-label="t('atlas.history')">
            <button v-for="item in modes" :key="item" type="button" :data-metric="item" :aria-pressed="mode===item" @click="mode=item">{{ t('fleet.signals.'+item) }}</button>
          </div>
          <small>{{ t(mode==='bandwidth'?'atlas.sum':'atlas.maximum') }}</small>
        </div>
        <div class="graph" v-if="!compact && chart">
          <Line :key="mode" :data="chart" :options="chartOptions" :inspectable="!wall" @inspect="$emit('inspect',$event,keys[0])" />
        </div>
        <div v-else-if="!compact" class="waiting" role="status">
          <v-icon :icon="failed ? 'mdi-alert-circle-outline' : 'mdi-chart-timeline-variant'" size="18" />
          {{ t(failed ? 'atlas.historyError' : timeline ? 'atlas.empty' : 'loading') }}
          <button v-if="failed" type="button" @click="$emit('retry')">{{ t('topo.refresh') }}</button>
        </div>
      </div>
      <div v-if="!compact && transfers.length" class="totals">
        <div v-for="item in transfers" :key="item.key">
          {{ t(item.title) }}
          <bdi dir="ltr">↓ {{ item.download }}</bdi>
          <bdi dir="ltr">↑ {{ item.upload }}</bdi>
        </div>
      </div>
      <div v-if="local && showMap" class="map local-wave"><SpectrumWave/></div>
      <FleetGlobe v-else-if="showMap" v-model:region="region" :regions="regions" :paths="shown" :wall="wall" class="map"
        @routes="openMap" />
      <button v-if="region && showMap" type="button" class="region-chip" @click="region = ''">
        {{ regionName(region,locale) || region }} <v-icon icon="mdi-close" size="15"/>
      </button>
    </div>
    <footer v-if="!wall && !local && visible.regions!==false" class="route-summary">
      <button v-if="compact && region" type="button" class="route-link" @click="region=''">
        {{ regionName(region,locale) || region }}<v-icon icon="mdi-close" size="15"/>
      </button>
      <button type="button" class="route-link" @click="openMap({})">
        <v-icon icon="mdi-transit-connection-variant" size="19"/>
        <b>{{ t('routes.title') }}</b>
        <span>{{ shown.length }}</span>
        <v-icon icon="mdi-chevron-right" size="16"/>
      </button>
      <div v-if="shown.length" class="legend" :aria-label="t('routes.legend')">
        <span><i class="running"/>{{t('routes.active')}} {{active}}</span>
        <span><i/>{{t('routes.configured')}} {{configured}}</span>
        <span v-if="offline"><i class="faded"/>{{t('routes.offline')}} {{offline}}</span>
        <span v-if="stale"><i class="faded"/>{{t('routes.stale')}} {{stale}}</span>
        <span v-if="checks"><i class="check"/>{{t('routes.probe')}} {{checks}}</span>
        <button v-if="unknown" type="button" @click="openMap({unknown:true})">{{t('routes.unknown')}} {{unknown}}</button>
      </div>
      <span v-else class="no-exit">{{ t('routes.noData') }}</span>
      <a href="https://db-ip.com" rel="noreferrer noopener" target="_blank">IP Geolocation by DB-IP</a>
    </footer>
    <a v-else-if="wall || nodes.some(n=>n.geo_region)" class="credit" href="https://db-ip.com" target="_blank" rel="noopener noreferrer">IP Geolocation by DB-IP</a>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { FleetPath, MapFilter } from '@/utils/fleetRoutes'
import type { AgentNode } from '@/types/agents'
import { bytes, rate, type monitorRegions, regionName } from '@/utils/monitor'
import { timelineValues, type Metric, type FleetTimeline } from '@/utils/fleetTimeline'
import Line from '@/components/dashboard/SvgLineChart.vue'
import SpectrumWave from '@/components/SpectrumWave.vue'
import FleetGlobe from './FleetGlobe.vue'
import RateUnit from './RateUnit.vue'
import RegionFlag from '@/components/RegionFlag.vue'

const { t, locale } = useI18n()
const props = defineProps<{
  paths: FleetPath[]
  nodes: AgentNode[]
  regions: ReturnType<typeof monitorRegions>
  alerts: number
  attention: boolean
  visible: Record<string, boolean>
  timeline?:FleetTimeline
  failed:boolean
  wall?:boolean
  local?:boolean
}>()
const emit=defineEmits<{attention:[], inspect:[index?:number,metric?:Metric], retry:[], routes:[filter:MapFilter]}>()
const region = defineModel<string>('region', { required: true })
const folded = ref(false)
const compact = computed(() => folded.value && !props.wall && props.visible.speed !== false)
const showMap = computed(() => !compact.value && props.visible.regions !== false)
const foldLabel = computed(() => t(compact.value ? 'fleet.expandOverview' : 'fleet.foldOverview'))
const shown=computed(()=>props.paths.filter(p=>!region.value || region.value===p.from))
const active=computed(()=>shown.value.filter(p=>p.active).length)
const configured=computed(()=>shown.value.filter(p=>p.state==='configured').length)
const offline=computed(()=>shown.value.filter(p=>!p.probe && p.state==='offline').length)
const stale=computed(()=>shown.value.filter(p=>!p.probe && p.state==='stale').length)
const checks=computed(()=>shown.value.filter(p=>p.probe).length)
const unknown=computed(()=>shown.value.filter(p=>!p.to || !p.from).length)
function openMap(filter:MapFilter){if(!props.wall)emit('routes',{from:region.value,...filter})}
const online = computed(() => props.nodes.filter(n => n.online))
const counts = computed(() => [
  {key:'online', title:'monitor.currentOnline', icon:'mdi-server-outline', value:online.value.length, total:props.nodes.length},
  {key:'regions', title:'monitor.regionOverview', icon:'mdi-earth', value:props.regions.length},
  {key:'cores', title:'agent.cores', icon:'mdi-chip', value:online.value.filter(n => n.report.cores?.singbox_running || n.report.cores?.xray_running).length, total:online.value.length},
  {key:'alerts', title:'monitor.attention', icon:'mdi-alert-circle-outline', value:props.alerts},
].filter(item => props.visible[item.key] !== false && !(props.local && item.key==='regions')))

function total(field: 'net_rate'|'network'|'traffic', direction:'recv'|'sent') {
  const nodes = field === 'net_rate' ? online.value : props.nodes
  let sum: number | undefined
  for (const node of nodes) {
    const value = (field === 'traffic' ? node.traffic : node.report[field])?.[direction]
    if (value != null) sum = (sum ?? 0) + value
  }
  return sum == null ? '—' : field === 'net_rate' ? rate(sum) : bytes(sum)
}
const transfers = computed(() => ([
  {key:'traffic', title:'monitor.totalTraffic', field:'network'},
  {key:'period', title:'monitor.periodTraffic', field:'traffic'},
] as const).filter(item => props.visible[item.key] !== false && !(props.local && item.key==='period'))
  .map(item => ({...item, download:total(item.field,'recv'), upload:total(item.field,'sent')})))

const clock = new Intl.DateTimeFormat([], {hour:'2-digit',minute:'2-digit',hourCycle:'h23'})
const modes=['bandwidth','load','network'] as const
const mode=ref<typeof modes[number]>('bandwidth')
const keys=computed<Metric[]>(()=>mode.value==='load'?['cpu','mem']:mode.value==='network'?['ping','loss']:['down','up'])
const labels={down:'monitor.downSpeed',up:'monitor.upSpeed',cpu:'atlas.cpu',mem:'monitor.ram',ping:'monitor.latency',loss:'monitor.loss'}
function format(value:number|null|undefined,second=false){
  if(value==null)return '—'
  if(mode.value==='bandwidth')return rate(value).replace(' ','')
  return Number(value.toFixed(1)) + (mode.value==='network' && !second?' ms':'%')
}
const chart = computed(() => {
  const timeline = props.timeline
  if (!timeline?.series.size) return
  return {
    labels:timeline.times.map(at=>clock.format(at*1000)),
    datasets:keys.value.map((key,i)=>({
      label:t(labels[key]), data:timelineValues(timeline,key),
      borderColor:i?(key==='up'?'var(--signal-teal)':'var(--signal-purple)'):'var(--signal-blue)',
      yAxisID:key==='loss'?'y1':'y',fill:true,fade:true,tension:.25,
    })),
  }
})
const chartOptions=computed(()=>({
  plugins:{legend:{display:false},tooltip:{callbacks:{
    empty:()=>t('fleet.signals.gap'),
    footer:(items:{dataIndex:number}[])=>t('atlas.reports',{count:props.timeline?.totals[items[0].dataIndex].count,total:props.nodes.length}),
  }}},
  scales:{
    y:{ticks:{callback:(n:number)=>format(n)},suggestedMax:mode.value==='load'?100:undefined},
    y1:mode.value==='network'?{max:100,ticks:{callback:(n:number)=>format(n,true)}}:undefined,
    x:{ticks:{maxTicksLimit:6}},
  },
}))
</script>

<style scoped>
.fleet-summary { container-type:inline-size; position:relative; }
.route-summary,.route-link,.legend,.legend span { display:flex; align-items:center; }
.route-summary { flex-wrap:wrap; gap:6px 22px; padding:9px 17px; color:rgba(var(--v-theme-on-surface),.76); font-size:.77rem; }
.route-summary a,.credit { font-size:.64rem; color:inherit; margin-inline-start:auto; opacity:.84; text-decoration:none; }
.credit { position:absolute; bottom:2px; inset-inline-end:14px; color:var(--ui-secondary); }
.route-link { color:var(--ui-link); padding:4px 0; gap:7px; font-size:.86rem; }
.route-link span { font-variant-numeric:tabular-nums; font-weight:650; }
.route-link:hover b,.route-summary a:hover,.legend button:hover { text-decoration:underline; }
.legend { gap:6px 17px; flex-wrap:wrap; }
.legend span { gap:6px; }
.legend i { width:18px; border-top:2px dashed #7791cd; }
.legend i.running { border-top:2px solid #17b893; }
.legend i.faded { border-color:currentColor; opacity:.55; }
.legend i.check { border-top:2px dotted #3c98de; }
.legend button { color:var(--ui-link); }
@container(max-width:690px){.route-summary { padding:6px 2px 2px;gap:1px 10px; }.legend { order:3; width:100%; gap:4px 12px; }.route-summary a {font-size:.6rem} .no-exit {display:none;} }
.atlas {
  position:relative; display:grid; grid-template-columns:minmax(0,56fr) minmax(0,44fr);
  grid-template-rows:auto auto auto; align-items:center; overflow:hidden;
  color:var(--ui-label); background:var(--instrument);
  border-radius:calc(var(--ops-radius) + 4px);
  border:1px solid color-mix(in srgb,var(--signal-blue) 17%,var(--ui-separator));
  box-shadow:var(--ui-shadow);
  font-variant-numeric:tabular-nums;
  --inset:clamp(18px,2.25cqi,34px);
}
.atlas::before {
  content:''; pointer-events:none; position:absolute; inset:0; opacity:.33;
  background:linear-gradient(var(--instrument-grid) 1px,transparent 1px) 0 0/38px 38px,linear-gradient(90deg,var(--instrument-grid) 1px,transparent 1px) 0 0/38px 38px;
  mask-image:linear-gradient(115deg,transparent 24%,black 55%,transparent 81%);
}
.atlas.no-map { grid-template-columns:100%; padding-inline-end:var(--inset); }
.counts,.bandwidth,.totals { grid-column:1; margin-inline-start:var(--inset); min-width:0; }
.map { position:absolute; inset-block:0; inset-inline-end:0; width:44%; }
.atlas:has(.map) { min-height:202px; }
.local-wave { mask-image:linear-gradient(90deg,transparent,#000 27%); }
.counts { display:flex; gap:12px; padding-block:21px 15px; }
.counts > div { flex:1; position:relative; min-width:0; display:flex; flex-direction:column; justify-content:space-between; }
.counts > div + div { border-inline-start:1px solid var(--ui-separator); padding-inline-start:clamp(12px,2cqi,34px); }
.label,.flow,.flow span,.inspect,.totals,.totals div,.waiting,.region-chip { display:flex; align-items:center; }
.label { font-weight:500; color:var(--ui-secondary); font-size:.805rem; gap:6px; line-height:1.35; }
.label .v-icon { color:var(--signal-blue); }
[data-stat=online] .label .v-icon { color:var(--signal-teal); }
[data-stat=cores] .label .v-icon { color:var(--signal-purple); }
[data-stat="alerts"] .label .v-icon { color:rgb(var(--v-theme-warning)); }
.label .v-icon:last-child:not(:first-child) { margin-inline-start:-4px; }
.counts strong { display:block; margin-top:5px; font-size:clamp(1.6rem,2.95cqi,2.25rem); line-height:1.1; font-weight:600; letter-spacing:-.035em; width:fit-content; }
.counts small { color:var(--ui-tertiary); font-size:.52em; font-weight:500; letter-spacing:0; }
.warning { color:rgb(var(--v-theme-warning)); }
.alert-filter,.region-filter { z-index:1; position:absolute; inset:-6px 0; inset-inline-start:5px; border-radius:var(--ui-radius-control); }
.alert-filter:is(:hover,[aria-pressed=true]),.region-filter:hover { background:#c0dcff18; }
.alert-filter[aria-pressed=true] { outline:1px solid rgb(var(--v-theme-warning)); }
.bandwidth { padding-block:11px 10px; }
.counts + .bandwidth { border-top:1px solid var(--ui-separator); }
.bandwidth:first-child { padding-block-start:var(--inset); }
.bandwidth:not(:has(+ .totals)) { padding-block-end:var(--inset); }
.flow { gap:clamp(12px,2cqi,30px); flex-wrap:wrap; font-size:1.02rem; line-height:1.5; font-weight:550; }
.fold { width:32px; height:32px; display:grid; place-items:center; border-radius:9px; color:var(--ui-secondary); background:#c0dcff12; }
.fold:hover,.fold:focus-visible { background:#c0dcff24; }
.flow:not(:has(.inspect)) .fold { margin-inline-start:auto; }
.atlas.compact .counts { padding-block:14px; }
.atlas.compact .bandwidth { padding-block:8px; }
.atlas.compact .counts strong { font-size:1.5rem; }
.flow span { gap:4px; }
.flow span:first-child .v-icon { color:var(--signal-blue); }
.flow span + span .v-icon { color:var(--signal-teal); }
.inspect { font-size:.755rem; gap:4px; color:var(--ui-secondary); margin-inline-start:auto; min-height:28px; }
button.inspect:hover { color:var(--ui-link); text-decoration:underline; }
.trend-options,.trend-options div {display:flex;align-items:center;gap:4px;flex-wrap:wrap}
.trend-options {justify-content:space-between;margin:6px 0 5px}
.trend-options small {font-size:.71rem;color:var(--ui-secondary)}
.trend-options button {padding:4px 10px;font-size:.77rem;font-weight:500;min-height:29px;line-height:1.4;color:var(--ui-secondary);border:1px solid transparent;border-radius:8px}
.trend-options button:hover {background:#8dbeff14}
.trend-options button[aria-pressed=true] {color:var(--ui-link);background:rgba(var(--v-theme-primary),.085);border-color:rgba(var(--v-theme-primary),.2)}
.trend-options button:focus-visible {outline:2px solid var(--ui-link)}
.metric-readout {font-size:.81rem;color:var(--ui-secondary)}
.metric-readout i {width:7px;height:7px;border-radius:50%}
.metric-readout bdi {font-size:1rem;margin-inline-start:4px;color:var(--ui-label)}
.graph { margin-top:4px; height:clamp(99px,9cqi,135px); direction:ltr; }
.graph :deep(.svg-chart) { color:var(--ui-secondary); }
.graph :deep(.svg-chart__tip) { top:0; color:var(--ui-label); z-index:2; }
.graph :deep(.svg-chart__grid) { opacity:.18; stroke-dasharray:3 4; }
.graph :deep(.svg-chart text) { opacity:.9; }
.totals { column-gap:clamp(16px,2cqi,34px); row-gap:4px; padding-block:4px 18px; color:var(--ui-secondary); flex-wrap:wrap; font-size:.76rem; }
.totals:first-child { padding-top:var(--inset); }
.totals div { gap:10px; flex-wrap:wrap; }
.totals bdi { color:var(--ui-label); font-weight:500; }
.region-chip { position:absolute; bottom:12px; inset-inline-end:16px; font-size:.8rem; padding:5px 10px; gap:8px; background:var(--ui-surface); border:1px solid #6eaffd; border-radius:8px; }
.waiting { color:var(--ui-secondary); justify-content:center; font-size:.84rem; gap:8px; min-height:80px; background:repeating-linear-gradient(transparent 0 25px,#aacdff17 25px 26px); }
.waiting button { text-decoration:underline; }
@container(max-width:930px) {
  .atlas { grid-template-columns:minmax(0,61fr) minmax(0,39fr); }
  .map { width:39%; }
  .counts { gap:6px; }
  .label { font-size:.76rem; }
  .totals { column-gap:14px; }
  .totals div { gap:6px; }
  .flow { font-size:.91rem; }
}
@container(max-width:760px) {
  .atlas { grid-template-columns:53% 47%; --inset:16px; }
  .atlas:has(.map) { min-height:0; }
  .atlas:not(.no-map) .counts { display:grid; grid-template-columns:1fr 1fr; gap:15px 6px; margin-inline-end:0; }
  .counts > div + div { padding-inline-start:0; border:0; }
  .counts strong { font-size:1.48rem; }
  .map { grid-area:1/2; width:100%; position:relative; align-self:stretch; min-height:146px; }
  .map:not(.local-wave) { min-height:182px; }
  .region-chip { top:144px; bottom:auto; }
  .bandwidth,.totals { grid-column:1/-1; margin-inline-end:var(--inset); }
  .no-map { padding-inline-end:0; }
  .graph { height:86px; }
  .totals { justify-content:space-between; font-size:.72rem; }
  .totals div { gap:5px; }
  .alert-filter,.region-filter { inset:-4px 0; }
}
@container(max-width:510px) {
  .trend-options small {display:none}
  .trend-options div {width:100%;gap:2px}
  .trend-options button {flex:auto;padding:4px 5px;min-height:35px;font-size:.74rem}
  .metric-readout,.metric-readout bdi {font-size:.76rem}
  .counts { padding-block:16px; }
  .counts .label { gap:3px; font-size:.72rem; }
  .label .v-icon:first-child { display:none; }
  .counts strong { font-size:1.32rem; overflow-wrap:anywhere; }
  .counts small { font-size:.6em; }
  .totals { display:grid; grid-template-columns:1fr 1fr; gap:8px; padding-bottom:12px; font-size:.69rem; }
  .totals div { display:grid; grid-template-columns:1fr 1fr; gap:2px; }
  .totals bdi { grid-row:2; white-space:nowrap; }
  .flow { font-size:.79rem; gap:6px; }
  .flow span { gap:1px; }
  .inspect { font-size:.7rem; gap:2px; }
  .inspect .v-icon:last-child { display:none; }
  .bandwidth { padding-block:6px; }
  .graph { height:77px; }
  .atlas .flow .v-icon { font-size:14px!important; }
}
@container(max-width:462px) {
  .flow {gap:4px 6px}
  .flow .rate-unit { margin-inline-start:auto; font-size:.7rem; padding:2px 5px; gap:3px; }
  .flow .rate-unit + .inspect {margin-inline-start:0}
  .flow:not(:has(.inspect)) .rate-unit + .fold {margin-inline-start:0}
  button.inspect {justify-content:center;min-width:32px;min-height:32px;border-radius:8px;background:var(--ui-control);color:var(--ui-link)}
  button.inspect bdi {display:none}
  .flow .fold { background:var(--ui-control) }
}
@container(max-width:380px) {
  .flow .rate-unit :deep(.v-icon) {display:none}
  .flow .rate-unit {min-width:31px}
  .flow span {white-space:nowrap}
}
@container(max-width:340px) {
  .atlas { --inset:10px; }
  .counts .label { overflow-wrap:anywhere; }
  .counts .label .v-icon { display:none; }
  .totals { grid-template-columns:1fr; }
  .totals div { display:flex; gap:12px; }
  .flow { font-size:.71rem; gap:3px; }
  .flow:has(.rate-unit) { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)) repeat(3,auto) }
  .flow span { white-space:normal; overflow-wrap:anywhere; word-spacing:-.12em; }
  .atlas .flow span .v-icon { font-size:12px!important; }
  .flow :is(.fold,button.inspect) { min-width:29px; width:29px; }

}
@media(min-width:1050px) {
  .atlas.wall {
    --inset:clamp(18px,5.5cqi,36px);
    height:100%; grid-template-columns:100%; grid-template-rows:auto minmax(210px,1fr) auto auto;
    background:var(--instrument);
  }
  .atlas.wall .map { grid-area:2/1; position:relative; width:100%; align-self:stretch; }
  .wall .region-chip { grid-area:2/1; top:auto; bottom:12px; }
  .atlas.wall .counts { display:grid; grid-template-columns:1fr 1fr; gap:clamp(12px,2.6vh,32px) 8px; padding-block:var(--inset) 14px; }
  .wall .counts > div + div { padding:0; border:0; }
  .wall .label { font-size:.85rem; gap:6px; }
  .wall .label .v-icon:first-child { display:inline-flex; }
  .wall .counts strong { font-size:clamp(1.58rem,4vh,2.65rem); }
  .wall .bandwidth,.wall .totals { margin-inline:var(--inset); }
  .wall .bandwidth { padding-block:14px 10px; }
  .wall .flow { font-size:clamp(.84rem,3.6cqi,1.1rem); gap:12px; }
  .wall .graph { height:clamp(90px,16vh,200px); }
  .wall .totals { display:grid; grid-template-columns:1fr; padding-block:6px var(--inset); gap:8px; font-size:.8rem; }
  .wall .totals div { display:flex; justify-content:space-between; }
}
</style>
