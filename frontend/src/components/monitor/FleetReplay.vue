<template>
  <v-dialog :model-value="true" max-width="1000" scrollable :aria-label="t('atlas.replay')" @update:model-value="!$event && emit('close')">
    <v-card class="replay">
      <header>
        <div>
          <h2>{{ t('atlas.replay') }}</h2>
          <small>{{ t('atlas.recent') }}</small>
        </div>
        <v-btn variant="outlined" size="small" prepend-icon="mdi-download-outline" :title="t('atlas.exportHint')" @click="download">{{ t('atlas.export') }}</v-btn>
        <v-btn icon="mdi-close" variant="text" size="small" :aria-label="t('actions.close')" @click="emit('close')" />
      </header>
      <v-card-text>
        <div class="metric-list" role="group" :aria-label="t('atlas.compare')">
          <button v-for="key in metrics" :key="key" :aria-pressed="metric===key" type="button" @click="metric=key">{{ t(titles[key]) }}</button>
        </div>
        <div class="legends">
          <span v-for="line in chart.datasets" :key="line.id">
            <i :style="{background:line.borderColor}"/><bdi>{{ line.label }}</bdi> <b dir="ltr">{{ format(line.data[minute],metric) }}</b>
          </span>
        </div>
        <div class="replay-chart" dir="ltr">
          <Line :data="chart" :options="options" :cursor="minute" inspectable @inspect="minute=$event"/>
        </div>
        <div class="scrub">
          <time dir="ltr">{{ labels[minute] }}</time>
          <input type="range" min="0" max="59" dir="ltr" v-model.number="minute" :aria-label="t('atlas.minute')" :aria-valuetext="labels[minute]" />
          <button type="button" @click="minute=peak" :disabled="peak<0"><v-icon icon="mdi-chart-bell-curve" size="17" />{{ t('atlas.peak') }}</button>
        </div>
        <div class="table-title">
          <strong>{{ t('atlas.compare') }}</strong>
          <small role="status">{{ t('atlas.reports',{count:timeline.totals[minute].count,total:nodes.length}) }}</small>
          <button v-if="selected.length" class="reset" type="button" @click="selected=[]">{{ t('atlas.showAll') }}</button>
          <small>{{ t('atlas.choose') }}</small>
        </div>
        <table :aria-label="t('atlas.rank')">
          <thead>
            <tr>
              <th scope="col">{{ t('agent.name') }}</th>
              <th scope="col" v-for="key in metrics" :key="key" :aria-sort="metric===key?'descending':undefined">
                <button type="button" @click="metric=key">{{ t(titles[key]) }} <span v-if="metric===key">↓</span></button>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="{node,point} in ranking" :key="node.id" :class="{chosen:selected.includes(node.id)}">
              <th scope="row">
                <label>
                  <input type="checkbox" :value="node.id" v-model="selected" :disabled="!timeline.series.has(node.id) || (selected.length>=4 && !selected.includes(node.id))">
                  <RegionFlag :region="node.region" decorative />
                  <span>{{ node.name }}</span>
                </label>
                <button v-if="openServer" type="button" :aria-label="t('atlas.openServer')+' · '+node.name" @click="emit('close');openServer(node.id)"><v-icon icon="mdi-arrow-top-right" size="16"/></button>
                <router-link v-else :to="'/agents/'+node.id" :aria-label="t('atlas.openServer')+' · '+node.name" @click="emit('close')"><v-icon icon="mdi-arrow-top-right" size="16" /></router-link>
              </th>
              <td v-for="key in metrics" :key="key" :class="{active:key===metric}" :data-label="t(titles[key])">
                <bdi dir="ltr">{{ format(point?.[key],key) }}</bdi>
              </td>
            </tr>
          </tbody>
        </table>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Line from '@/components/dashboard/SvgLineChart.vue'
import RegionFlag from '@/components/RegionFlag.vue'
import type { AgentNode } from '@/types/agents'
import { metrics, timelineValues, timelineCsv, type Metric, type FleetTimeline } from '@/utils/fleetTimeline'
import { percent,rate } from '@/utils/monitor'
import { downloadBlob } from '@/utils/backend'

const props = defineProps<{nodes:AgentNode[],timeline:FleetTimeline,index?:number,server?:number,metric?:Metric,openServer?:(id:number)=>void,saveCSV?:(csv:string)=>void}>()
const emit = defineEmits<{close:[]}>()
const { t } = useI18n()
const {times,series,totals} = props.timeline
const selected = ref<number[]>(props.server!=null ? [props.server] : [])
const minute = ref(props.index ?? timelineValues(props.timeline,props.metric??'down',props.server).findLastIndex(value=>value!=null))
if(minute.value<0)minute.value=totals.findLastIndex(row=>row.count>0)
const clock = new Intl.DateTimeFormat([],{hour:'2-digit',minute:'2-digit',hourCycle:'h23'})
const labels = times.map(time=>clock.format(time*1000))
const metric = ref<Metric>(props.metric??'down')
const titles = {down:'monitor.downSpeed',up:'monitor.upSpeed',cpu:'atlas.cpu',mem:'monitor.ram',ping:'monitor.latency',loss:'monitor.loss'}
const colors = ['var(--ui-accent)','#0ead8f','#e37b1d','#a267f4']
function format(value:number|null|undefined, key:Metric) {
  if (value == null) return '—'
  if (key==='down' || key==='up') return rate(value)
  if (key==='ping') return Number(value.toFixed(1))+' ms'
  return percent(value)
}
const chart = computed(()=>{
  const key = metric.value
  const ids = selected.value.length ? selected.value : [undefined]
  const isRate = key === 'down' || key === 'up'
  const datasets = ids.map((id,index)=>{
    const node = props.nodes.find(n=>n.id===id)
    const data=timelineValues(props.timeline,key,id)
    const label = node?.name ?? t(isRate?'atlas.sum':'atlas.maximum')
    return {id,label,data,borderColor:colors[index],fill:ids.length===1,fade:true,tension:.22}
  })
  return {labels,datasets}
})
const peak = computed(()=>{
  let index=-1, max=-1
  for (const line of chart.value.datasets) line.data.forEach((value,i)=>{
    if (value!=null && value>max) { index=i; max=value }
  })
  return index
})
const options = computed(()=>({
  plugins:{legend:{display:false}},
  scales:{y:{ticks:{callback:(v:number)=>format(v,metric.value)}}},
}))
const ranking = computed(()=>{
  const k = metric.value
  return props.nodes.map(node=>({node,point:series.get(node.id)?.[minute.value]}))
    .sort((a,b)=>(b.point?.[k] ?? -1)-(a.point?.[k] ?? -1))
})
function download() {
  const ids = selected.value.length ? selected.value : props.nodes.map(n=>n.id).filter(id=>series.has(id))
  const csv=timelineCsv(props.timeline,ids)
  if(props.saveCSV)return props.saveCSV(csv)
  downloadBlob(new Blob([csv],{type:'text/csv;charset=utf-8'}),'1s-ui-'+times[0]+'.csv')
}
</script>

<style scoped>
.replay { font-variant-numeric:tabular-nums; --sub:rgba(var(--v-theme-on-surface),.7); }
.replay header,.legends,.legends span,.scrub,.scrub button,.table-title,tbody th,tbody label { display:flex; align-items:center; gap:9px; }
.replay header { border-bottom:1px solid var(--ui-separator); padding:16px var(--ui-inset); }
.replay header > div { flex:1; }
.replay h2 { font-size:1.22rem; font-weight:650; margin:0 0 2px; }
.replay small { font-size:.78rem; color:var(--sub); }
.metric-list { display:grid; grid-template-columns:repeat(6,1fr); background:rgba(var(--v-theme-on-surface),.055); padding:4px; border-radius:var(--ui-radius-control); gap:4px; }
.metric-list button { background:none; min-height:34px; border-radius:calc(var(--ui-radius-control) - 2px); font-weight:550; font-size:.84rem; color:var(--sub); }
.metric-list button[aria-pressed=true] { color:var(--ui-link); background:var(--ui-segment-fill); box-shadow:var(--ui-segment-shadow); }
.legends { gap:8px 20px; flex-wrap:wrap; margin:17px 0 7px; min-height:24px; }
.legends span { min-width:0; font-size:.83rem; gap:6px; color:var(--sub); }
.legends bdi { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
.legends i { width:9px; height:9px; border-radius:50%; flex:none; }
.legends b { color:var(--ui-label); font-weight:600; white-space:nowrap; }
.replay-chart { height:clamp(155px,25vh,240px); }
.replay-chart :deep(.svg-chart__tip) { max-width:70%; overflow-wrap:anywhere; box-shadow:var(--ui-shadow); }
.scrub { background:rgba(var(--v-theme-primary),.065); margin-block:10px 20px; padding:4px 12px; border-radius:var(--ui-radius-control); gap:15px; }
.scrub input { min-width:0; flex:1; height:34px; cursor:pointer; }
.replay input { appearance:auto; accent-color:var(--ui-accent); }
.scrub time { font-weight:600; }
.scrub button,.reset { color:var(--ui-link); font-size:.81rem; min-height:34px; gap:5px; }
.scrub button:disabled { color:var(--sub); opacity:.65; }
.table-title { flex-wrap:wrap; gap:4px 12px; margin-bottom:12px; }
.table-title small:last-child { margin-inline-start:auto; }
.replay table { border-collapse:collapse; width:100%; font-size:.82rem; }
.replay :is(th,td) { white-space:nowrap; padding:10px 8px; text-align:end; }
.replay tr { border-bottom:1px solid var(--ui-separator); }
.replay thead th { font-size:.78rem; font-weight:500; background:rgba(var(--v-theme-on-surface),.04); color:var(--sub); }
.replay th:first-child { text-align:start; }
.replay label { min-width:0; flex:1; cursor:pointer; }
.replay label input { width:16px; height:16px; flex:none; }
.replay label span { max-width:220px; text-overflow:ellipsis; overflow:hidden; font-weight:550; }
.replay tbody th { min-height:46px; }
.replay tbody a { display:grid; place-items:center; width:28px; height:28px; margin-block:-3px; }
.replay td.active,.replay th[aria-sort] { color:var(--ui-link); font-weight:600; }
.replay .chosen { background:rgba(var(--v-theme-primary),.06); }
@media(max-width:920px) {
  .replay table, .replay tbody { display:block; }
  .replay thead { display:none; }
  .replay tbody tr { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); padding:6px 0 10px; border-top:1px solid var(--ui-separator); }
  .replay tbody th { grid-column:1/-1; }
  .replay tbody :is(th,td) { border:none; padding:5px; text-align:start; }
  .replay td::before { content:attr(data-label); display:block; color:var(--sub); font-size:.72rem; font-weight:400; white-space:normal; }
  .replay tbody td { font-size:.78rem; }
  .replay label { min-height:36px; }
  .table-title small:last-child { margin-inline-start:0; width:100%; }
}
@media(max-width:600px) {
  .replay header { padding:12px; gap:4px; flex-wrap:wrap; }
  .replay header > div { min-width:6em; }
  .replay header :deep(.v-btn--icon) { margin-inline-start:auto; }
  .replay header small { display:none; }
  .replay .v-card-text { padding:12px!important; }
  .replay h2 { font-size:1.04rem; }
  .metric-list { grid-template-columns:repeat(3,1fr); }
  .metric-list button { min-height:38px; }
  .legends { margin-top:12px; }
  .legends span { font-size:.78rem; }
  .replay-chart { height:145px; }
  .replay header :deep(.v-btn:not(.v-btn--icon)) { white-space:normal; min-height:36px; height:auto; max-width:48%; padding:4px 7px; }
  .replay header :deep(.v-btn__content) { white-space:normal; }
}
</style>
