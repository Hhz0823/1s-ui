<template>
  <v-dialog :model-value="true" fullscreen :transition="{css:false}" :aria-label="t('atlas.wall')" @update:model-value="!$event && emit('close')">
    <section class="watch-room">
      <header>
        <div class="title"><PanelBrand/>1S-UI <span>{{ t('atlas.wall') }}</span></div>
        <time :class="{stale}"><i/> {{ t(stale?'atlas.stale':manual?'fleet.manual':'atlas.live') }} · {{ new Date(updated).toLocaleTimeString([], {hourCycle:'h23'}) }}</time>
        <button type="button" :aria-label="t(names?'atlas.hideNames':'atlas.showNames')" @click="names=!names">
          <v-icon :icon="names?'mdi-eye-off-outline':'mdi-eye-outline'" size="18"/><span>{{ t(names?'atlas.hideNames':'atlas.showNames') }}</span>
        </button>
        <button type="button" :aria-label="t('actions.close')" @click="emit('close')"><v-icon icon="mdi-close" size="20"/></button>
      </header>
      <div class="board">
        <FleetSummary :probes="probes" v-model:region="region" :nodes="nodes" :paths="paths" :regions="regions" :alerts="issues.size" :attention="attention"
          :timeline="timeline" :failed="historyError" :visible="{}" wall @retry="emit('retry')" @attention="toggleIssues" />
        <div class="monitors">
          <div class="toolbar">
            <strong>{{ regionName(region,locale) || t('monitor.serverList') }} · {{ filtered.length }}</strong>
            <button type="button" :aria-pressed="attention" @click="toggleIssues"><v-icon icon="mdi-alert-circle-outline" size="16"/>{{ t('atlas.onlyIssues') }}</button>
            <template v-if="pages>1">
              <button type="button" :aria-pressed="auto" :aria-label="t(auto?'atlas.pause':'atlas.autoPage')" :title="t(auto?'atlas.pause':'atlas.autoPage')" @click="auto=!auto">
                <v-icon :icon="auto?'mdi-pause':'mdi-play'" size="16"/>15s
              </button>
              <button type="button" :aria-label="t('topo.previous')" @click="step(-1)"><v-icon icon="mdi-chevron-left" size="18"/></button>
              <span dir="ltr">{{ page+1 }} / {{ pages }}</span>
              <button type="button" :aria-label="t('topo.next')" @click="step(1)"><v-icon icon="mdi-chevron-right" size="18"/></button>
            </template>
          </div>
          <div v-if="shown.length" class="tiles" :style="{'--columns':Math.min(columns,filtered.length),'--rows':Math.ceil(Math.min(size,filtered.length)/columns)}">
            <article v-for="n in shown" :key="n.id" :class="{alert:issues.has(n.id),offline:!n.online}">
              <div class="identity">
                <RegionFlag :region="regionCode(n)" decorative />
                <strong>{{ names ? n.name : t('list.server') + ' ' + String(n.id).padStart(2,'0') }}</strong>
                <small><i/>{{ reason(n) }}</small>
              </div>
              <div class="plot">
                <Line v-if="sparks.has(n.id)" spark :data="sparks.get(n.id)!" />
                <small v-else>{{ t('atlas.missing') }}</small>
              </div>
              <div class="speeds">
                <bdi dir="ltr"><em>↓</em> {{ n.online ? rate(n.report.net_rate?.recv) : '—' }}</bdi>
                <bdi dir="ltr"><em>↑</em> {{ n.online ? rate(n.report.net_rate?.sent) : '—' }}</bdi>
                <bdi dir="ltr">{{ ping(n) }}</bdi>
              </div>
              <div class="resources">
                <UsageBar label="CPU" :value="n.online ? n.report.cpu_percent : undefined" />
                <UsageBar :label="t('monitor.ram')" metric="memory" :value="n.online ? usagePercent(n.report.memory) : undefined" />
                <UsageBar :label="t('agent.disk')" metric="disk" :value="n.online ? usagePercent(n.report.disk) : undefined" />
              </div>
            </article>
          </div>
          <p v-else>{{ t(attention ? 'atlas.healthy' : 'agent.noNodes') }}</p>
        </div>
      </div>
    </section>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useDisplay } from 'vuetify'
import { useI18n } from 'vue-i18n'
import { currentLatency, rate, regionCode, regionName, usagePercent, type monitorRegions, type ServerIssue } from '@/utils/monitor'
import type { AgentNode } from '@/types/agents'
import type { sparkSeries, FleetTimeline } from '@/utils/fleetTimeline'
import PanelBrand from '@/components/PanelBrand.vue'
import RegionFlag from '@/components/RegionFlag.vue'
import Line from '@/components/dashboard/SvgLineChart.vue'
import type {FleetPath} from '@/utils/fleetRoutes'
import FleetSummary from './FleetSummary.vue'
import UsageBar from './UsageBar.vue'

const props=defineProps<{
  probes?:boolean, paths:FleetPath[], nodes:AgentNode[], regions:ReturnType<typeof monitorRegions>, issues:Map<number,ServerIssue[]>,
  timeline?:FleetTimeline, sparks:Map<number,ReturnType<typeof sparkSeries>>, historyError:boolean, updated:number, stale:boolean, manual?:boolean
}>()
const emit=defineEmits<{close:[],retry:[]}>()
const {t,locale}=useI18n()
const {width,height}=useDisplay()
const names=ref(false), attention=ref(false), auto=ref(false), region=ref(''), page=ref(0)
const filtered=computed(()=>props.nodes.filter(n=>(!region.value || regionCode(n)===region.value) && (!attention.value || props.issues.has(n.id))).sort((a,b)=>a.id-b.id))
const columns=computed(()=>Math.max(1,Math.min(6,Math.floor((width.value-(width.value>=1050?Math.min(568,width.value*.32):0)-54)/260))))
const size=computed(()=>columns.value*Math.max(2,Math.floor((height.value-146)/172)))
const pages=computed(()=>Math.ceil(filtered.value.length/size.value))
const shown=computed(()=>filtered.value.slice(page.value*size.value,(page.value+1)*size.value))
function reason(n:AgentNode) {
  const issue=props.issues.get(n.id)?.[0]
  if(props.probes&&!issue&&n.report.cpu_percent==null)return n.online?'网络应答':'无采样'
  if (issue?.kind==='billing') return t(issue.label)
  return issue ? [t(issue.label),issue.value].join(' ') : t('online')
}
function ping(n:AgentNode) {
  const ms = currentLatency(n,props.updated)?.last_ms
  return ms==null?'—':Number(ms.toFixed(1))+' ms'
}
function toggleIssues() {
  attention.value=!attention.value
  region.value=''
}
function step(dir:number) { page.value=(page.value+dir+pages.value)%pages.value }
watch([region,attention,size],()=>page.value=0)
watch(()=>props.regions, regions=>{ if(region.value && !regions.some(r=>r.code===region.value)) region.value='' })
watch(pages,n=>{ if(page.value>=n) page.value=0 })
watch([auto,pages],([play,count],_,cleanup)=>{
  if (!play || count<2) return
  const timer=window.setInterval(()=>{ if (!document.hidden) step(1) },15000)
  cleanup(()=>window.clearInterval(timer))
})
</script>

<style scoped>
.watch-room {
  --edge:var(--ui-separator); --chart-down:var(--signal-blue); --chart-up:var(--signal-teal); --ops-radius:14px;
  background:var(--ui-bg); color:var(--ui-label); padding:0 clamp(14px,1.65vw,32px) 22px;
  min-height:100%; font:400 14px/1.4 var(--ui-font); font-variant-numeric:tabular-nums;
  display:flex; flex-direction:column; overflow:auto;
}
header,.title,time,button,small,.identity,.speeds,.toolbar { display:flex; align-items:center; gap:8px; }
header { min-height:76px; border-bottom:1px solid var(--edge); }
.title { font-size:1.27rem; font-weight:650; letter-spacing:-.04em; gap:12px; margin-inline-end:auto; }
.title span { padding-inline-start:14px; border-inline-start:1px solid #7085a766; color:var(--ui-secondary); font-size:1rem; letter-spacing:0; }
time { margin-inline-end:16px; color:var(--ui-secondary); }
time i,.identity small i { display:inline-block; width:7px; height:7px; border-radius:50%; background:#48e9b7; box-shadow:0 0 0 4px #48e9b718; }
.stale i,.offline small i { background:#ff897f; box-shadow:0 0 0 4px #ff897f18; }
.watch-room button { justify-content:center; color:var(--ui-label); background:var(--ui-control); border:1px solid var(--edge); border-radius:8px; min-width:36px; min-height:36px; font-size:.8rem; padding:5px 9px; }
.watch-room button:hover,.watch-room button[aria-pressed=true] { background:rgba(var(--v-theme-primary),.11); border-color:#5184cf; color:var(--ui-label); }
.board { flex:1; display:grid; align-items:stretch; grid-template-columns:min(32vw,568px) minmax(0,1fr); gap:20px; margin-top:18px; }
.monitors { display:flex; flex-direction:column; gap:14px; }
.toolbar { color:var(--ui-secondary); font-size:.85rem; flex-wrap:wrap; }
.toolbar strong { font-size:1rem; color:var(--ui-label); margin-inline-end:auto; }
.toolbar button { min-height:32px; padding:4px 7px; }
.tiles { display:grid; flex:1; gap:12px; grid-template-columns:repeat(var(--columns),minmax(0,1fr)); grid-template-rows:repeat(var(--rows),minmax(158px,1fr)); }
article { display:flex; flex-direction:column; gap:10px; padding:clamp(12px,1.05vw,22px); border:1px solid var(--edge); border-radius:13px; background:var(--ui-surface); container-type:inline-size; }
article.alert { border-color:#eaac565c; background:linear-gradient(118deg,rgba(var(--v-theme-warning),.085),transparent),var(--ui-surface); }
article.offline { border-color:#ff8a8042; background:linear-gradient(118deg,rgba(var(--v-theme-error),.085),transparent),var(--ui-surface); }
.identity strong { font-size:clamp(.9rem,5cqi,1.12rem); margin-inline-end:auto; min-width:0; white-space:nowrap; overflow:hidden; text-overflow:ellipsis; }
.identity small { font-size:.765rem; color:var(--mint); max-width:60%; }
.alert small { color:rgb(var(--v-theme-warning)); }
.offline small { color:rgb(var(--v-theme-error)); }
.alert:not(.offline) small i { background:#ffc475; box-shadow:0 0 0 4px #ffc47518; }
.plot { flex:1; min-height:32px; position:relative; display:grid; place-items:center; color:#9baeca; }
.plot .svg-chart { position:absolute; inset:0; }
.speeds { justify-content:space-between; gap:4px; font-size:clamp(.74rem,4.6cqi,1rem); font-weight:550; }
.speeds em { font-style:normal; color:var(--chart-down); }
.speeds bdi:nth-child(2) em { color:var(--chart-up); }
.resources { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:8px; }
.resources :deep(.usage-bar__head) { font-size:clamp(.66rem,4.1cqi,.875rem); gap:2px; flex-wrap:wrap; }
.resources :deep(.usage-bar__head span) { color:var(--ui-secondary); }
.resources :deep(.usage-bar__track) { height:4px; background:var(--ui-control); }
.resources :deep(.usage-bar__fill--success) { fill:var(--meter-color,#6abaff); }
@media(max-width:1049px) {
  .board { grid-template-columns:minmax(0,1fr); align-content:start; }
  .tiles { grid-template-rows:none; grid-auto-rows:180px; }
}
@media(max-width:650px) {
  .watch-room { padding-inline:10px; }
  header { min-height:62px; gap:6px; }
  .title { font-size:1rem; --brand-size:30px; gap:7px; }
  .title span,header button span { display:none; }
  time { margin-inline-end:2px; font-size:.73rem; }
  .toolbar { gap:6px; }
  .toolbar strong { width:100%; }
  .toolbar button { min-height:40px; }
}
</style>
