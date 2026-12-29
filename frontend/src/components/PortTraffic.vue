<template>
  <section class="port-traffic" :class="{ 'port-traffic--embedded': embedded }">
    <header class="page-heading traffic-header">
      <div>
        <h1 v-if="!embedded"><v-icon icon="mdi-chart-timeline-variant" class="heading-icon"/>{{ $t('portTraffic.title') }}</h1>
        <h2 v-else>{{ $t('portTraffic.title') }}</h2>
        <p>{{ $t(agentId ? 'portTraffic.remoteHint' : 'portTraffic.hint') }}</p>
      </div>
      <div class="traffic-actions">
        <span v-if="sampledAt" class="text-caption text-medium-emphasis">{{ $t('portTraffic.sampledAt') }} {{ sampledAt }}</span>
        <v-btn icon="mdi-refresh" variant="tonal" :loading="refreshing" :title="$t('actions.update')" :aria-label="$t('actions.update')" @click="load()" />
      </div>
    </header>

    <v-alert v-if="errorMessage" type="error" variant="tonal" density="compact">{{ errorMessage }}</v-alert>
    <v-progress-linear v-if="loading" indeterminate class="mb-3" />
    <v-alert v-else-if="!items.length && !errorMessage" type="info" variant="tonal">{{ $t('portTraffic.empty') }}</v-alert>

    <div v-if="!loading && items.length" class="port-live telemetry-panel" :class="{unavailable:!!errorMessage}">
      <div class="traffic-total">
        <span>{{ $t('fleet.signals.subset') }} · {{ $t('fleet.signals.reportCount',{n:snapshot.count,total:rows.length}) }}</span>
        <div><bdi dir="ltr"><v-icon icon="mdi-arrow-down" size="18"/>{{snapshot.count?rate(snapshot.down):'—'}}</bdi>
          <bdi dir="ltr"><v-icon icon="mdi-arrow-up" size="18"/>{{snapshot.count?rate(snapshot.up):'—'}}</bdi></div>
      </div>
      <div class="port-spark" dir="ltr">
        <Line v-if="samples.length" :data="plot" :options="plotOptions" />
        <small v-else>{{ $t('fleet.signals.noData') }}</small>
      </div>
    </div>
    <div v-if="!loading && items.length" class="telemetry-filters" role="group" :aria-label="$t('topo.trafficFilter')">
      <button v-for="option in statusOptions" :key="option.key" type="button" :data-state="option.key"
        :aria-pressed="filter===option.key" @click="filter=filter===option.key ? 'allRows' : option.key">
        <v-icon :icon="option.icon" size="19"/>
        <span>{{ $t('topo.'+option.key) }}</span>
        <b>{{ option.count }}</b>
      </button>
    </div>
    <div class="traffic-tools" v-if="!loading && items.length">
      <v-text-field v-model="query" class="traffic-search" density="compact" :label="$t('topo.portSearch')" prepend-inner-icon="mdi-magnify" clearable hide-details />
      <v-select v-model="sortBy" density="compact" :items="sortOptions" :label="$t('topo.sortTraffic')" hide-details />
      <small>{{ $t('topo.portCount',{shown:rows.length,count:items.length}) }}</small>
    </div>
    <div v-if="items.length && !rows.length" class="text-center text-medium-emphasis py-4">
      {{ $t('topo.noMatches') }} <v-btn variant="text" @click="query='';filter='allRows'">{{ $t('panelUX.clear') }}</v-btn>
    </div>
    <v-table v-if="!loading && rows.length && !smAndDown" class="traffic-table" density="compact">
      <thead>
        <tr>
          <th>{{ $t('objects.inbound') }}</th>
          <th>{{ $t('portTraffic.port') }}</th>
          <th>{{ $t('portTraffic.protocol') }}</th>
          <th>{{ $t('agent.status') }}</th>
          <th>{{ $t('portTraffic.realtime') }}</th>
          <th>{{ $t('portTraffic.total') }}</th>
          <th>{{ $t('portTraffic.monthly') }}</th>
          <th>{{ $t('portTraffic.limit') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in rows" :key="item.id">
          <td><strong>{{ item.tag }}</strong><small>#{{ item.id }}
            <router-link v-if="item.id>0" :to="inboundChecksLink(agentId||0,item.id)">{{ $t('fleet.signals.checks') }} ↗</router-link>
          </small></td>
          <td dir="ltr">{{ address(item) }}<small>{{ wireInfo(item) }}</small></td>
          <td><strong>{{ item.type }}</strong><small>{{ item.core_type || 'sing-box' }}</small></td>
          <td><v-chip size="small" :color="item.listening===false ? 'warning' : item.online ? 'success' : 'default'" variant="tonal">{{ activity(item) }}</v-chip></td>
          <td v-if="item.supported" dir="ltr">↑ {{ rate(item.upload_bps) }}<br>↓ {{ rate(item.download_bps) }}</td>
          <td v-else>{{ $t('topo.missingStats') }}</td>
          <td dir="ltr">↑ {{ total(item, item.upload_bytes) }}<br>↓ {{ total(item, item.download_bytes) }}</td>
          <td class="traffic-quota">
            <div class="traffic-quota__line">
              <span dir="ltr">{{ quota(item) }}</span>
              <v-chip v-if="item.exhausted" size="x-small" color="error" variant="tonal">{{ $t('portTraffic.exhausted') }}</v-chip>
              <v-btn v-if="canReset(item)" icon="mdi-restore" size="x-small" variant="text" :disabled="!!resetting || !!errorMessage" :aria-label="$t('portTraffic.resetUsage')+' '+item.tag" :loading="resetting == item.id" :title="$t('portTraffic.resetUsage')" @click="resetUsage(item)" />
            </div>
            <v-progress-linear v-if="item.traffic_limit > 0" :model-value="quotaPercent(item)" :color="quotaColor(item)" height="4" rounded />
            <small v-if="item.traffic_limit > 0 && item.next_reset > 0">{{ $t('portTraffic.nextReset') }} {{ resetDate(item) }}</small>
          </td>
          <td>{{ limits(item) }}<small v-if="item.supported && item.ip_limit > 0">{{ ipText(item) }}</small></td>
        </tr>
      </tbody>
    </v-table>

    <div v-if="!loading && rows.length && smAndDown" class="traffic-cards">
      <article v-for="item in rows" :key="item.id" class="traffic-card">
        <header>
          <div><strong>{{ item.tag }}</strong><small dir="ltr">{{ [address(item), wireInfo(item)].filter(Boolean).join(" · ") }}</small></div>
          <v-chip size="small" :color="item.listening===false ? 'warning' : item.online ? 'success' : 'default'" variant="tonal">{{ activity(item) }}</v-chip>
        </header>
        <div class="traffic-card__meta"><span>{{ item.type }}</span><span>{{ item.core_type || 'sing-box' }}</span>
          <router-link v-if="item.id>0" :to="inboundChecksLink(agentId||0,item.id)">{{ $t('fleet.signals.checks') }} ↗</router-link>
        </div>
        <dl>
          <div><dt>{{ $t('portTraffic.realtime') }}</dt><dd v-if="item.supported" dir="ltr">↑ {{ rate(item.upload_bps) }} · ↓ {{ rate(item.download_bps) }}</dd><dd v-else>{{ $t('topo.missingStats') }}</dd></div>
          <div><dt>{{ $t('portTraffic.total') }}</dt><dd dir="ltr">↑ {{ total(item, item.upload_bytes) }} · ↓ {{ total(item, item.download_bytes) }}</dd></div>
          <div>
            <dt>{{ $t('portTraffic.monthly') }}</dt>
            <dd>
              <span dir="ltr">{{ quota(item) }}</span>
              <v-chip v-if="item.exhausted" size="x-small" color="error" variant="tonal" class="ms-1">{{ $t('portTraffic.exhausted') }}</v-chip>
              <v-btn v-if="canReset(item)" icon="mdi-restore" size="x-small" variant="text" :disabled="!!resetting || !!errorMessage" :aria-label="$t('portTraffic.resetUsage')+' '+item.tag" :loading="resetting == item.id" :title="$t('portTraffic.resetUsage')" @click="resetUsage(item)" />
              <v-progress-linear v-if="item.traffic_limit > 0" :model-value="quotaPercent(item)" :color="quotaColor(item)" height="4" rounded class="mt-1" />
              <small v-if="item.traffic_limit > 0 && item.next_reset > 0" class="d-block">{{ $t('portTraffic.nextReset') }} {{ resetDate(item) }}</small>
            </dd>
          </div>
          <div><dt>{{ $t('portTraffic.limit') }}</dt><dd>{{ limits(item) }}<small v-if="item.supported && item.ip_limit > 0" class="d-block">{{ ipText(item) }}</small></dd></div>
        </dl>
      </article>
    </div>
  </section>
</template>

<script lang="ts" setup>
import Line from '@/components/dashboard/SvgLineChart.vue'
import { inboundChecksLink } from '@/utils/inboundChecks'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useStackedList } from '@/utils/listTable'
import { i18n } from '@/locales'
import { fetchBackendObject } from '@/utils/backend'
import HttpUtils from '@/plugins/httputil'

type TrafficItem = {
  id: number
  tag: string
  type: string
  core_type: string
  listen: string
  listen_network?:string
  hop_ports?:number
  hop_interval_seconds?:number
  obfs_type?:string
  port: number
  online: boolean
  listening?: boolean
  supported: boolean
  upload_bps: number
  download_bps: number
  upload_bytes: number
  download_bytes: number
  upload_limit: number
  download_limit: number
  traffic_limit: number
  traffic_used: number
  traffic_reset_day: number
  next_reset: number
  exhausted: boolean
  ip_limit: number
  active_ips: number
}

const props = defineProps<{ agentId?: number; embedded?: boolean }>()
const smAndDown = useStackedList()
const items = ref<TrafficItem[]>([])
const sampled = ref(0)
const loading = ref(true)
const refreshing = ref(false)
const errorMessage = ref('')
const resetting = ref(0)
let timer: number | undefined

const activity = (item:TrafficItem) => {
  const t = i18n.global.t
  if (item.listening === false) return t('net.stopped')
  if (!item.supported) return t('portTraffic.unsupported')
  const flow = t(item.online || item.upload_bps || item.download_bps ? 'net.traffic':'net.idle')
  return item.listening ? t('net.listening')+' · '+flow : flow
}
const endpoint = computed(() => props.agentId ? `api/agents/${props.agentId}/port-traffic` : 'api/port-traffic')
const sampledAt = computed(() => {
  if (!sampled.value) return ''
  const milliseconds = sampled.value > 1e12 ? sampled.value : sampled.value * 1000
  return new Date(milliseconds).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })
})

let reading:AbortController|undefined
const load = async (force=false) => {
  if (reading && !force) return
  reading?.abort()
  const request=reading=new AbortController()
  refreshing.value = true
  try {
    const result = await fetchBackendObject<{ sampled_at: number; items: TrafficItem[] }>(endpoint.value,{signal:request.signal})
    if(request.signal.aborted)return
    sampled.value = Number(result?.sampled_at || 0)
    items.value = result?.items || []
    errorMessage.value = ''
  } catch (error: any) {
    if(!request.signal.aborted)errorMessage.value = error?.message || i18n.global.t('portTraffic.loadFailed')
  } finally {
    if(reading===request){
      reading=undefined
      loading.value=refreshing.value=false
    }
  }
}

const portCount = (item: TrafficItem) => {
  const count = item.hop_ports || 1
  return Number.isInteger(count) && count > 1 && count <= 1024 && item.port + count <= 65536 ? count : 1
}
const address = (item: TrafficItem) => {
  const host = item.listen?.includes(':') && !item.listen.startsWith('[') ? `[${item.listen}]` : item.listen || '*'
  return `${host}:${item.port}` + (portCount(item) > 1 ? `–${item.port + portCount(item) - 1}` : "")
}
const wireInfo = (item:TrafficItem) => [item.listen_network?.toUpperCase().replace(',','/'),item.obfs_type,
  portCount(item) > 1 && item.hop_interval_seconds && item.hop_interval_seconds+'s'].filter(Boolean).join(' · ')
const query=ref(''), filter=ref('allRows'), sortBy=ref('portNumber')
const choices=(keys:string[])=>keys.map(value=>({value,title:i18n.global.t('topo.'+value)}))
const states = [
  {key:'allRows',icon:'mdi-format-list-bulleted',matches:()=>true},
  {key:'flowing',icon:'mdi-pulse',matches:(i:TrafficItem)=> i.supported && i.listening!==false && !!(i.online || i.upload_bps || i.download_bps)},
  {key:'idlePort',icon:'mdi-lan-disconnect',matches:(i:TrafficItem)=>i.listening===false},
  {key:'highUsage',icon:'mdi-gauge',matches:(i:TrafficItem)=>i.exhausted || quotaPercent(i)>=80},
  {key:'missingStats',icon:'mdi-chart-line-variant',matches:(i:TrafficItem)=>!i.supported},
]
const statusOptions=computed(()=>states.map(state=>({
  ...state, count:items.value.reduce((n,i)=>n+Number(state.matches(i)),0),
})))
const sortOptions=computed(()=>choices(['portNumber','upRate','downRate','totalTraffic','quotaRate']))
const score=(item:TrafficItem)=>{
  switch(sortBy.value){
    case 'upRate': return item.supported ? item.upload_bps : -1
    case 'downRate': return item.supported ? item.download_bps : -1
    case 'totalTraffic': return item.upload_bytes + item.download_bytes
    case 'quotaRate': return item.traffic_limit ? item.traffic_used / item.traffic_limit : -1
    default: return 0
  }
}
const rows=computed(()=>{
  const q=query.value?.trim().toLowerCase() || ''
  const port=/^\d+$/.test(q) ? Number(q) : -1
  const status = states.find(s=>s.key===filter.value) ?? states[0]
  return items.value.filter(item=>{
    if (!status.matches(item)) return false
    return !q || (port>=item.port && port<item.port+portCount(item)) ||
      [item.tag,item.type,item.core_type,address(item),wireInfo(item)].join(' ').toLowerCase().includes(q)
  }).sort((a,b)=>score(b)-score(a)||a.port-b.port||a.id-b.id)
})
const snapshot=computed(()=>{
  let down=0,up=0,count=0
  for(const item of rows.value){
    if(!item.supported)continue
    count++
    down+=item.download_bps||0
    up+=item.upload_bps||0
  }
  const time=sampled.value>1e12?sampled.value/1000:sampled.value
  return {time,count,down,up}
})
const samples=ref<(typeof snapshot.value)[]>([])
// Keep only 60 aggregate readings. Never join two different filters or long polling gaps.
watch([snapshot,query,filter],([point,q,f],[,oldQ,oldF])=>{
  const last=samples.value.at(-1)
  if(!point.time||!point.count){samples.value=[];return}
  if(!last || q!==oldQ || f!==oldF || point.time<last.time || point.time-last.time>10)samples.value=[point]
  else if(point.time!==last.time)samples.value=[...samples.value.slice(-59),point]
})
const timeFormat=new Intl.DateTimeFormat([],{hour:'2-digit',minute:'2-digit',second:'2-digit',hourCycle:'h23'})
const plot=computed(()=>({
  labels:samples.value.map(p=>timeFormat.format(p.time*1000)),
  datasets:(['down','up'] as const).map(k=>({
    label:i18n.global.t(k==='down'?'stats.download':'stats.upload'),data:samples.value.map(p=>p[k]),
    borderColor:k==='down'?'var(--ui-link)':'var(--mint)',fill:true,fade:true,tension:.22,
  })),
}))
const plotOptions={plugins:{legend:{display:false}},scales:{y:{ticks:{callback:(n:number)=>rate(n)}},x:{ticks:{maxTicksLimit:5}}}}
const rate = (value = 0) => value < 1024
  ? `${Math.round(value)} B/s`
  : value < 1024 ** 2 ? `${(value / 1024).toFixed(1)} KiB/s` : `${(value / 1024 ** 2).toFixed(2)} MiB/s`
const bytes = (value = 0) => value < 1024
  ? `${Math.round(value)} B`
  : value < 1024 ** 2 ? `${(value / 1024).toFixed(1)} KiB`
    : value < 1024 ** 3 ? `${(value / 1024 ** 2).toFixed(1)} MiB` : `${(value / 1024 ** 3).toFixed(2)} GiB`
const limit = (value = 0) => value > 0 ? rate(value) : i18n.global.t('portTraffic.unlimited')
const limits = (item: TrafficItem) => item.supported
  ? `↑ ${limit(item.upload_limit)} · ↓ ${limit(item.download_limit)}`
  : i18n.global.t('portTraffic.unsupported')

const total = (item: TrafficItem, value: number) =>
  item.supported || value > 0 ? bytes(value) : i18n.global.t('topo.missingStats')
const quota = (item: TrafficItem) => item.traffic_limit > 0
  ? `${total(item, item.traffic_used)} / ${bytes(item.traffic_limit)}`
  : total(item, item.traffic_used)
const quotaPercent = (item: TrafficItem) => item.traffic_limit > 0
  ? Math.min(100, (item.traffic_used / item.traffic_limit) * 100)
  : 0
const quotaColor = (item: TrafficItem) => {
  const percent = quotaPercent(item)
  return percent >= 100 ? 'error' : percent >= 80 ? 'warning' : 'primary'
}
const resetDate = (item: TrafficItem) => item.next_reset
  ? new Date(item.next_reset * 1000).toLocaleDateString()
  : ''
const ipText = (item: TrafficItem) => `${i18n.global.t('portTraffic.activeIps')} ${item.active_ips || 0} / ${item.ip_limit}`
// Resetting goes to this panel's own inbounds only.
const canReset = (item: TrafficItem) => !props.agentId && item.supported && item.traffic_used > 0
const resetUsage = async (item: TrafficItem) => {
  if (resetting.value || !canReset(item) || !confirm(i18n.global.t('fleet.signals.confirmReset',{name:item.tag}))) return
  resetting.value = item.id
  try {
    const msg = await HttpUtils.post(`api/port-traffic/${item.id}/reset`, {})
    if (msg.success) await load(true)
  } finally {
    resetting.value = 0
  }
}

const handleVisibility = () => { if (!document.hidden) void load() }

onMounted(() => {
  void load()
  timer = window.setInterval(() => { if (!document.hidden) void load() }, 3000)
  document.addEventListener('visibilitychange', handleVisibility)
})
onBeforeUnmount(() => {
  reading?.abort()
  if (timer) window.clearInterval(timer)
  document.removeEventListener('visibilitychange', handleVisibility)
})
</script>

<style scoped>
.port-live { display:grid; grid-template-columns:auto minmax(0,1fr); padding:16px 20px; gap:18px; align-items:center; }
.port-live.unavailable { opacity:.7; }
.traffic-total span,.port-spark small {font-size:.8rem;color:var(--ui-secondary)}
.traffic-total div {display:flex;flex-wrap:wrap;gap:6px 16px;font-size:clamp(1rem,1.46vw,1.38rem);font-weight:600;margin-top:6px;font-variant-numeric:tabular-nums}
.traffic-total .v-icon { color:var(--ui-link); margin-inline-end:4px; }
.traffic-total bdi+bdi .v-icon { color:var(--mint); }
.port-spark { min-width:0; height:98px; }
.traffic-table a,.traffic-card a {color:var(--ui-link);margin-inline-start:5px;text-decoration:none}
.traffic-table a:hover,.traffic-card a:hover{text-decoration:underline}
.port-traffic .telemetry-filters [data-state=flowing] {--tone:var(--mint)}
.port-traffic .telemetry-filters :is([data-state=idlePort],[data-state=highUsage]) {--tone:rgb(var(--v-theme-warning))}
.traffic-tools { display:flex; gap:10px; flex-wrap:wrap; align-items:center; }
.traffic-tools > :deep(.v-input) { flex:1 1 130px; }
.traffic-tools > :deep(.traffic-search) { flex:3 1 240px; }
.port-traffic { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; }
.traffic-header { align-items:flex-start; flex-wrap:wrap; }
.traffic-header h2 { margin:0; line-height:1.3; font-size:1.05rem; }
.traffic-actions { display: flex; align-items: center; justify-content: flex-end; flex:none; gap: 10px; }
.traffic-table { border:1px solid var(--ui-separator); border-radius:var(--ui-radius-card); }
.traffic-table thead { background:var(--ui-control); }
.traffic-table td { font-size:.84rem; }
.traffic-table td strong { font-weight:600; overflow-wrap:anywhere; }
.traffic-table tbody tr:hover { background:rgba(var(--v-theme-primary),.042); }
.traffic-table :deep(tbody td:nth-child(5)) { color:var(--ui-link); }
.traffic-table th { white-space: nowrap; }
.traffic-table td { padding-block: 10px !important; }
.traffic-table td strong, .traffic-table td small { display: block; }
.traffic-table td small { margin-top: 2px; color: rgba(var(--v-theme-on-surface), .58); }
.traffic-quota { min-width: 150px; }
.traffic-quota__line { display: flex; align-items: center; gap: 4px; }
.traffic-cards { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(330px,100%),1fr)); gap: 10px; }
.traffic-card { padding: 14px; border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); border-radius: 8px; background: rgb(var(--v-theme-surface)); }
.traffic-card > header { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: 12px; overflow-wrap:anywhere; }
.traffic-card header strong, .traffic-card header small { display: block; }
.traffic-card header small { margin-top: 3px; color: rgba(var(--v-theme-on-surface), .62); }
.traffic-card__meta { display: flex; gap: 8px; margin: 10px 0; color: rgba(var(--v-theme-on-surface), .62); font-size: .78rem; }
.traffic-card dl { display: grid; gap: 8px; margin: 0; }
.traffic-card dl > div { display: grid; grid-template-columns: 78px minmax(0, 1fr); gap: 8px; }
.traffic-card dt { color: rgba(var(--v-theme-on-surface), .58); }
.traffic-card dd { min-width: 0; margin: 0; text-align: end; overflow-wrap: anywhere; }
@media(max-width:800px){
  .port-live {grid-template-columns:minmax(0,1fr); padding:14px; gap:8px}
  .traffic-total div {gap:4px 12px}
  .traffic-card__meta {flex-wrap:wrap}
  .port-traffic .telemetry-filters button { padding:5px; gap:5px; flex:auto; }
}
@media (max-width: 600px) {
  .traffic-header { align-items: stretch; flex-direction: column; }
  .traffic-actions { justify-content: space-between; }
}
</style>
