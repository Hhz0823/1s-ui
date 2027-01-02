<template>
  <section class="fleet-summary" :aria-label="t('ops.fleet')" v-if="counts.length || transfers.length || visible.speed !== false || showMap">
    <div class="atlas" :class="{'no-map':!showMap,compact,wall,handset}">
      <div class="counts" :class="{large:nodes.length >= 100}" v-if="counts.length">
        <Card v-for="stat in counts" :key="stat.key" :data-stat="stat.key" class="metric">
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
          <span class="label">
            {{ t(stat.title) }}
            <Icons.ChevronRight v-if="stat.key==='alerts'" :size="13" aria-hidden="true"/>
            <Icons.ChevronDown v-else-if="stat.key==='regions' && regions.length" :size="13" aria-hidden="true"/>
            <component :is="stat.icon" class="metric-icon" :size="17" aria-hidden="true"/>
          </span>
          <strong dir="ltr" :class="{ warning: stat.key === 'alerts' && stat.value }">
            {{ stat.value }} <small v-if="stat.total != null">/ {{ stat.total }}</small>
          </strong>
        </Card>
      </div>
      <Card v-if="visible.speed !== false || transfers.length || showMap" class="signals">
        <div v-if="visible.speed !== false" class="bandwidth">
          <div class="flow">
            <template v-if="mode==='bandwidth' || (compact && !probes)">
            <span dir="ltr" :title="t('monitor.downSpeed')"><Icons.ArrowDown :size="16" aria-hidden="true"/>{{ total('net_rate','recv') }}</span>
            <span dir="ltr" :title="t('monitor.upSpeed')"><Icons.ArrowUp :size="16" aria-hidden="true"/>{{ total('net_rate','sent') }}</span>
            </template>
            <template v-else>
              <span v-for="(line,i) in chart?.datasets" :key="line.label" class="metric-readout">
                <i :style="{background:line.borderColor}"/>{{line.label}}
                <bdi dir="ltr">{{ format(line.data.at(-1),i===1) }}</bdi>
              </span>
            </template>
            <RateUnit v-if="!wall && (mode==='bandwidth' || (compact && !probes))"/>
            <span v-if="wall && chart" class="inspect">{{ t('atlas.history') }}</span>
            <button v-else-if="chart && !(compact && handset)" type="button" class="inspect" :aria-label="t('atlas.history')" :title="t('atlas.replayHint')" @click="$emit('inspect',undefined,keys[0])">
              <v-icon icon="mdi-history" size="16" /><bdi>{{ t('atlas.history') }}</bdi><v-icon icon="mdi-chevron-right" size="15" />
            </button>
            <button v-if="!wall" type="button" class="fold" :aria-expanded="!compact" :aria-label="foldLabel"
              :title="foldLabel" @click="folded = !compact">
              <span v-if="handset && compact">{{ t('fleet.trendToggle') }}</span>
              <v-icon :icon="compact?'mdi-chevron-down':'mdi-chevron-up'" size="19"/>
            </button>
          </div>
          <Tabs v-if="chart && !compact" v-model="mode" :dir="locale==='fa'?'rtl':'ltr'" class="cn:gap-1">
            <div class="trend-options">
              <TabsList :aria-label="t('atlas.history')" class="cn:h-auto cn:max-w-full cn:flex-wrap cn:p-1">
                <TabsTrigger v-for="item in modes" :key="item" :value="item" :data-metric="item"
                  class="cn:h-auto cn:text-xs cn:min-h-7">{{ t('fleet.signals.'+item) }}</TabsTrigger>
              </TabsList>
              <small>{{ t(mode==='bandwidth'?'atlas.sum':'atlas.maximum') }}</small>
            </div>
            <TabsContent v-for="item in modes" :key="item" :value="item" class="cn:flex-none">
              <div v-if="item===mode&&probes&&!chart.datasets.some(d=>d.data.some(v=>v!=null))" class="waiting" role="status">
                {{item==='network'?'暂无网络采样':'通过 SSH 或 Agent 授权后显示资源数据'}}
              </div>
              <div v-else-if="item===mode" class="graph">
                <Line :data="chart" :options="chartOptions" :inspectable="!wall" @inspect="$emit('inspect',$event,keys[0])" />
              </div>
            </TabsContent>
          </Tabs>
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
        <FleetGlobe v-else-if="showMap" :replies="probes" v-model:region="region" :regions="regions" :paths="probes?undefined:shown" :wall="wall" class="map"
          @routes="openMap" />
        <button v-if="region && showMap" type="button" class="region-chip" @click="region = ''">
          {{ regionName(region,locale) || region }} <v-icon icon="mdi-close" size="15"/>
        </button>
        <footer v-if="!wall && !local && !probes && visible.regions!==false" class="route-summary">
          <button v-if="compact && region" type="button" class="route-link" @click="region=''">
            {{ regionName(region,locale) || region }}<v-icon icon="mdi-close" size="15"/>
          </button>
          <button type="button" class="route-link" @click="openMap({})">
            <Icons.Route :size="17" aria-hidden="true"/>
            <b>{{ t('routes.title') }}</b>
            <Badge variant="secondary" class="cn:px-1.5 cn:rounded-md cn:tabular-nums">{{ shown.length }}</Badge>
            <Icons.ChevronRight :size="15" aria-hidden="true"/>
          </button>
          <div v-if="shown.length && !compact" class="legend" :aria-label="t('routes.legend')">
            <span><i class="running"/>{{t('routes.active')}} {{active}}</span>
            <span><i/>{{t('routes.configured')}} {{configured}}</span>
            <span v-if="offline"><i class="faded"/>{{t('routes.offline')}} {{offline}}</span>
            <span v-if="stale"><i class="faded"/>{{t('routes.stale')}} {{stale}}</span>
            <span v-if="checks"><i class="check"/>{{t('routes.probe')}} {{checks}}</span>
            <button v-if="unknown" type="button" @click="openMap({unknown:true})">{{t('routes.unknown')}} {{unknown}}</button>
          </div>
          <span v-else-if="!shown.length" class="no-exit">{{ t('routes.noData') }}</span>
          <a href="https://db-ip.com" rel="noreferrer noopener" target="_blank">IP Geolocation by DB-IP</a>
        </footer>
      </Card>
    </div>
    <a v-if="wall || (local || visible.regions === false) && nodes.some(n=>n.geo_region)" class="credit" href="https://db-ip.com" target="_blank" rel="noopener noreferrer">IP Geolocation by DB-IP</a>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Card } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/components/ui/tabs'
import { Icons } from '@/components/ui/icons'
import { useDisplay } from 'vuetify'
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
  probes?:boolean
}>()
const emit=defineEmits<{attention:[], inspect:[index?:number,metric?:Metric], retry:[], routes:[filter:MapFilter]}>()
const region = defineModel<string>('region', { required: true })
const { width } = useDisplay()
const handset = computed(() => !props.wall && !props.local && width.value < 700)
const folded = ref(handset.value)
watch(handset, small => { folded.value = small })
const compact = computed(() => folded.value && !props.wall && props.visible.speed !== false)
const showMap = computed(() => (!compact.value || handset.value) && props.visible.regions !== false)
const foldLabel = computed(() => handset.value
  ? t(compact.value ? 'fleet.showTrend' : 'fleet.hideTrend')
  : t(compact.value ? 'fleet.expandOverview' : 'fleet.foldOverview'))
const shown=computed(()=>props.paths.filter(p=>!region.value || region.value===p.from))
const active=computed(()=>shown.value.filter(p=>p.active).length)
const configured=computed(()=>shown.value.filter(p=>p.state==='configured').length)
const offline=computed(()=>shown.value.filter(p=>!p.probe && p.state==='offline').length)
const stale=computed(()=>shown.value.filter(p=>!p.probe && p.state==='stale').length)
const checks=computed(()=>shown.value.filter(p=>p.probe).length)
const unknown=computed(()=>shown.value.filter(p=>!p.to || !p.from).length)
function openMap(filter:MapFilter){if(!props.wall)emit('routes',{from:region.value,...filter})}
const online = computed(() => props.nodes.filter(n => n.online))
const counts = computed(() => props.probes&&!props.wall?[]:[
  {key:'online', title:'monitor.currentOnline', icon:Icons.Server, value:online.value.length, total:props.nodes.length},
  {key:'regions', title:'monitor.regionOverview', icon:Icons.Earth, value:props.regions.length},
  {key:'cores', title:'agent.cores', icon:Icons.Cpu, value:online.value.filter(n => n.report.cores?.singbox_running || n.report.cores?.xray_running).length, total:online.value.length},
  {key:'alerts', title:'monitor.attention', icon:Icons.TriangleAlert, value:props.alerts},
].filter(item => props.visible[item.key] !== false && !(props.local && item.key==='regions') && !(props.probes && item.key==='cores')))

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
  .map(item => ({...item, download:total(item.field,'recv'), upload:total(item.field,'sent')}))
  .filter(item=>!props.probes||item.download!=='—'||item.upload!=='—'))

const clock = new Intl.DateTimeFormat([], {hour:'2-digit',minute:'2-digit',hourCycle:'h23'})
const modes=['bandwidth','load','network'] as const
const selectedMode=ref<typeof modes[number]>()
const mode=computed({
  get:()=>{
    if(selectedMode.value)return selectedMode.value
    if(!props.probes)return 'bandwidth'
    if(props.nodes.some(n=>n.latency_history?.length))return 'network'
    if(props.timeline?.totals.some(p=>p.down!=null||p.up!=null))return 'bandwidth'
    return online.value.some(n=>n.report.cpu_percent!=null)?'load':'network'
  },
  set:(value:typeof modes[number])=>{selectedMode.value=value},
})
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
    footer:(items:{dataIndex:number}[])=>t('atlas.reports',{count:props.probes?[...props.timeline?.series.values()??[]].filter(row=>keys.value.some(k=>row[items[0].dataIndex]?.[k]!=null)).length:props.timeline?.totals[items[0].dataIndex].count,total:props.nodes.length}),
  }}},
  scales:{
    y:{ticks:{callback:(n:number)=>format(n)},suggestedMax:mode.value==='load'?100:undefined},
    y1:mode.value==='network'?{max:100,ticks:{callback:(n:number)=>format(n,true)}}:undefined,
    x:{ticks:{maxTicksLimit:6}},
  },
}))
</script>

<style scoped>
.fleet-summary { container-type:inline-size; position:relative; min-width:0; }
.atlas { --inset:clamp(16px,1.8cqi,24px); font-variant-numeric:tabular-nums; }
.atlas,.signals,.counts {min-width:0}
.counts {display:grid;grid-auto-flow:column;grid-auto-columns:minmax(0,1fr);gap:14px;margin-bottom:14px}
.counts .metric {
  position:relative;gap:6px;min-width:0;justify-content:space-between;padding:16px var(--inset);
  box-shadow:var(--ui-shadow);
  border-color:var(--card-glass-border,var(--ui-separator));
  background:linear-gradient(160deg,color-mix(in srgb,var(--signal-blue) 5%,var(--card-glass,var(--ui-surface))),var(--card-glass,var(--ui-surface)) 70%);
  backdrop-filter:var(--card-blur,none);-webkit-backdrop-filter:var(--card-blur,none);
  transition:border-color var(--ui-duration) var(--ui-ease),box-shadow var(--ui-duration) var(--ui-ease);
}
.counts .metric:hover { border-color:color-mix(in srgb,var(--ui-link) 42%,var(--ui-separator)); }
.metric-icon {margin-inline-start:auto;flex:none;stroke-width:1.7;color:var(--ui-link);opacity:.88}
.label svg {flex:none}
[dir=rtl] .label .lucide-chevron-right {transform:scaleX(-1)}
.signals {
  display:grid;gap:0;grid-template-columns:minmax(0,55fr) minmax(0,45fr);grid-template-rows:1fr auto auto;
  position:relative;overflow:hidden;padding:0;box-shadow:var(--ui-shadow);
  border-color:var(--card-glass-border,var(--ui-separator));
  background:linear-gradient(180deg,color-mix(in srgb,var(--signal-blue) 3.5%,var(--card-glass,var(--ui-surface))),var(--card-glass,var(--ui-surface)) 58%);
  backdrop-filter:var(--card-blur,none);-webkit-backdrop-filter:var(--card-blur,none);
}
.no-map .signals {grid-template-columns:100%}
.bandwidth,.totals {grid-column:1;min-width:0;padding-inline:var(--inset)}
.bandwidth {align-self:center}
.totals {align-self:end}
.signals .map {grid-area:1/2/3/3;align-self:stretch;min-height:248px;border-inline-start:1px solid var(--card-glass-border,var(--ui-separator))}
.signals:not(:has(.bandwidth,.totals)) .map {grid-column:1/-1;border-inline-start:0}
.map {
  background:var(--atlas-surface,radial-gradient(ellipse at 52% 52%,color-mix(in srgb,var(--signal-blue) 12%,transparent),transparent 72%),radial-gradient(circle,var(--instrument-grid) .8px,transparent 1px) 0 0/17px 17px);
  box-shadow:inset 0 1px 0 color-mix(in srgb,var(--signal-blue) 10%,transparent);
}
.map.local-wave {background:var(--instrument)}
.signals .route-summary {grid-column:1/-1;border-top:1px solid var(--ui-separator);padding:6px var(--inset)}
.route-summary .route-link { min-height:30px; }
.fleet-summary button:focus-visible { outline:2px solid var(--ui-link);outline-offset:1px; }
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
.counts .label { overflow-wrap:anywhere; }
.counts strong { max-width:100%; }
.label,.flow,.flow span,.inspect,.totals,.totals div,.waiting,.region-chip { display:flex; align-items:center; }
.label { font-weight:500; color:var(--ui-secondary); font-size:.805rem; gap:6px; line-height:1.35; }
.counts strong { display:block; font-size:clamp(1.55rem,2.6cqi,1.9rem); line-height:1.1; font-weight:600; letter-spacing:-.035em; width:fit-content; }
.counts small { display:inline-block; color:var(--ui-tertiary); font-size:.52em; font-weight:500; letter-spacing:0; }
.warning { color:rgb(var(--v-theme-warning)); }
.alert-filter,.region-filter { z-index:1; position:absolute; inset:0; border-radius:inherit; }
.alert-filter:is(:hover,[aria-pressed=true]),.region-filter:hover { background:rgba(var(--v-theme-on-surface),.04); }
.alert-filter[aria-pressed=true] { outline:1px solid rgb(var(--v-theme-warning)); }
.bandwidth { padding-block:11px 10px; }

.bandwidth:first-child {padding-block-start:16px}
.bandwidth:not(:has(+ .totals)) { padding-block-end:var(--inset); }
.flow { gap:clamp(12px,2cqi,30px); flex-wrap:wrap; font-size:1.02rem; line-height:1.5; font-weight:550; }
.fold { width:32px; height:32px; display:grid; place-items:center; border-radius:9px; color:var(--ui-secondary); background:#c0dcff12; }
.fold:hover,.fold:focus-visible { background:#c0dcff24; }
.flow:not(:has(.inspect)) .fold { margin-inline-start:auto; }

.atlas.compact .bandwidth { padding-block:8px; }
.atlas.compact .counts strong { font-size:1.5rem; }
.handset.compact .flow .fold { width:auto; padding-inline:9px 5px; margin-inline-start:0; display:flex; gap:2px; min-height:36px; font-size:.8rem; color:var(--ui-link); background:var(--ui-control); }
.handset.compact .rate-unit {margin-inline-start:auto}
.handset.compact .counts {align-content:center}
@container (max-width:390px) {
  .counts.large strong small {display:block;white-space:nowrap;font-size:.75rem}
}
.handset.compact .counts strong {font-size:clamp(1.14rem,5.6cqi,1.45rem);margin-top:3px}
.handset.compact .map:not(.local-wave) { min-height:clamp(146px,44cqi,176px) }
.handset.compact .region-chip {top:4px;inset-inline-end:84px;max-width:36%;overflow-wrap:anywhere}
.handset.compact .flow {display:flex;flex-wrap:wrap;gap:5px}
.handset.compact .bandwidth {padding-block:6px}
.handset.compact .route-summary {padding-block:3px}
@container (max-width:340px) {
  .handset.compact .flow .fold {padding-inline:4px;gap:0;font-size:.75rem}
  .handset.compact .flow .fold .v-icon {font-size:12px!important}
  .handset.compact .flow span {word-spacing:0}
}
@container (max-width:600px) {
  .atlas.no-map .counts {display:grid;grid-template-columns:repeat(2,minmax(0,1fr));margin-inline-end:var(--inset);}
  .atlas.no-map {padding-inline-end:0}
}
.flow span { gap:4px; }
.flow span:first-child svg { color:var(--signal-blue); }
.flow span + span svg { color:var(--signal-teal); }
.inspect { font-size:.755rem; gap:4px; color:var(--ui-secondary); margin-inline-start:auto; min-height:28px; }
button.inspect:hover { color:var(--ui-link); text-decoration:underline; }
.trend-options {display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:4px;margin:8px 0 3px}
.trend-options small {font-size:.73rem;color:var(--ui-secondary)}
.trend-options [data-state=active] {background:var(--ui-surface);color:var(--ui-label)}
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
.region-chip {
  position:absolute; bottom:42px; inset-inline-end:12px; z-index:4; font-size:.76rem; padding:4px 9px; gap:6px;
  color:var(--ui-label); background:var(--hud-glass,var(--ui-surface));
  border:1px solid color-mix(in srgb,var(--ui-link) 48%,var(--ui-separator)); border-radius:8px;
  backdrop-filter:blur(10px); -webkit-backdrop-filter:blur(10px);
}
.waiting { color:var(--ui-secondary); justify-content:center; font-size:.84rem; gap:8px; min-height:80px; background:repeating-linear-gradient(transparent 0 25px,#aacdff17 25px 26px); }
.waiting button { text-decoration:underline; }
@container(max-width:930px) {
  .signals {grid-template-columns:minmax(0,60fr) minmax(0,40fr)}
  .counts {gap:10px}
  .label { font-size:.76rem; }
  .totals { column-gap:14px; }
  .totals div { gap:6px; }
  .flow { font-size:.91rem; }
}
@container(max-width:760px) {
  .atlas { display:grid;grid-template-columns:minmax(0,53fr) minmax(0,47fr);--inset:16px;
    border:1px solid var(--ui-separator);border-radius:var(--ui-radius-card);position:relative;
    background:var(--ui-surface);overflow:hidden;box-shadow:var(--ui-shadow) }
  .atlas.no-map {grid-template-columns:minmax(0,1fr)}
  .atlas .signals {display:contents}
  .counts,.atlas.no-map .counts {grid-auto-flow:row;grid-template-columns:repeat(2,minmax(0,1fr));gap:13px 6px;margin:0;padding:16px 0;padding-inline-start:var(--inset);align-content:center}
  .counts .metric {gap:3px;padding:0;border:0;box-shadow:none;background:transparent}
  .metric-icon {display:none}
  .counts strong {font-size:1.48rem}
  .atlas .signals .map {grid-area:1/2;min-height:166px;border:0}
  .atlas:not(:has(.counts)) .signals .map {grid-column:1/-1}
  .bandwidth,.totals {grid-column:1/-1}
  .atlas .bandwidth {border-top:1px solid var(--ui-separator)}
  .region-chip {top:136px;bottom:auto}
  .graph { height:86px; }
  .totals { justify-content:space-between; font-size:.72rem; }
  .totals div { gap:5px; }
  .alert-filter,.region-filter { inset:-4px 0; }
}
@container(max-width:510px) {
  .trend-options small {display:none}
  .trend-options [role=tablist] {width:100%;gap:2px}
  .trend-options button {flex:auto;padding:4px 5px;min-height:35px;font-size:.74rem;white-space:normal;overflow-wrap:anywhere}
  .metric-readout,.metric-readout bdi {font-size:.76rem}
  .counts .label { gap:3px; font-size:.72rem; }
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
  .counts .label svg {display:none}
  .totals { grid-template-columns:1fr; }
  .totals div { display:flex; gap:12px; }
  .flow { font-size:.71rem; gap:3px; }
  .flow:has(.rate-unit) { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)) repeat(3,auto) }
  .flow span { white-space:normal; overflow-wrap:anywhere; word-spacing:-.12em; }
  .atlas .flow span .v-icon { font-size:12px!important; }
  .flow :is(.fold,button.inspect) { min-width:29px; width:29px; }

}
@container(max-width:15rem) {
  .atlas.handset {grid-template-columns:minmax(0,1fr)}
  .atlas.handset .counts {margin-inline-end:var(--inset)}
  .atlas.handset .signals .map {grid-area:2/1}
  .atlas.handset .flow {display:flex;flex-wrap:wrap}
  .atlas.handset .trend-options div {flex-wrap:wrap}
}
@media(min-width:1050px) {
  .atlas.wall {
    --inset:clamp(18px,5.5cqi,36px);
    display:grid;position:relative;overflow:hidden;border-radius:var(--ui-radius-card);height:100%;
    grid-template-columns:100%; grid-template-rows:auto minmax(210px,1fr) auto auto;
    background:var(--instrument);
  }
  .atlas.wall .signals { display:contents; }
  .wall .counts .metric {padding:0;border:0;box-shadow:none;background:transparent}
  .atlas.wall .signals .map { grid-area:2/1; position:relative; width:100%; align-self:stretch; }
  .wall .region-chip { grid-area:2/1; top:auto; bottom:12px; }
  .atlas.wall .counts { display:grid;grid-auto-flow:row; margin:0; padding-inline:var(--inset); grid-template-columns:1fr 1fr; gap:clamp(12px,2.6vh,32px) 8px; padding-block:var(--inset) 14px; }
  .wall .counts > div + div { padding:0; border:0; }
  .wall .label { font-size:.85rem; gap:6px; }
  .wall .counts strong { font-size:clamp(1.58rem,4vh,2.65rem); }
  .wall .bandwidth,.wall .totals { grid-column:1; }
  .wall .bandwidth { padding-block:14px 10px; }
  .wall .flow { font-size:clamp(.84rem,3.6cqi,1.1rem); gap:12px; }
  .wall .graph { height:clamp(90px,16vh,200px); }
  .wall .totals { display:grid; grid-template-columns:1fr; padding-block:6px var(--inset); gap:8px; font-size:.8rem; }
  .wall .totals div { display:flex; justify-content:space-between; }
}
</style>
