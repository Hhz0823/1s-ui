<template>
  <LogVue v-if="logModal.visible" v-model="logModal.visible" :control="logModal" />
  <Backup v-if="backupModal.visible" v-model="backupModal.visible" :control="backupModal" />
  <UsageStats v-if="usageStatsModal.visible" v-model:visible="usageStatsModal.visible" />
  <div class="dash">
    <header class="page-heading dash-heading">
      <h1><v-icon icon="mdi-view-dashboard-outline" class="heading-icon"/>{{ $t('net.systemHealth') }}</h1>
      <div class="dash-card__tools">
        <v-btn id="dashboard-logs" @click="logModal.visible = true" size="small" variant="outlined" prepend-icon="mdi-text-box-outline">{{ $t('basic.log.title') }}</v-btn>
        <v-btn id="dashboard-usage" @click="usageStatsModal.visible = true" size="small" variant="outlined" prepend-icon="mdi-chart-box-outline">{{ $t('main.stats.title') }}</v-btn>
        <v-btn id="dashboard-backup" @click="backupModal.visible = true" size="small" variant="outlined" prepend-icon="mdi-backup-restore">{{ $t('main.backup.title') }}</v-btn>
      </div>
    </header>

    <v-alert v-if="fetchFailed" type="warning" variant="tonal" density="compact" role="status">
      {{ $t('fleet.pulse.paused') }} <v-btn variant="text" size="small" @click="loadStatus">{{ $t('actions.update') }}</v-btn>
    </v-alert>
    <v-alert v-if="status.sub?.last_error" type="warning" variant="tonal" class="service-warning"
      :title="$t('topo.subscriptionRetry')" role="status">
      {{ status.sub.last_error }}
      <v-btn v-if="canManage" variant="text" size="small" to="/settings?tab=t2">{{ $t('setting.sub') }}</v-btn>
    </v-alert>
    <NetworkPulse :up="rates.up ?? undefined" :down="rates.down ?? undefined"
      :sent="status.net?.sent" :recv="status.net?.recv" :paused="interrupted" :has-history="rows.length>1" :interval="$t('fleet.pulse.sample')">
      <MonitorChart :labels="sampleLabels" :series="networkSeries" :format="rate" :suggested-max="1024" />
    </NetworkPulse>

    <nav v-if="overview.length" class="dash-overview" :aria-label="$t('ops.proxyOverview')">
        <router-link v-for="item in overview" :key="item.key" :to="item.to" class="dash-card dash-stat" :data-stat="item.key">
          <span class="dash-stat__label"><v-icon :icon="item.icon" size="16" />{{ item.label }}<v-icon icon="mdi-chevron-right" size="15" class="quick-arrow"/></span>
          <span class="dash-stat__value">{{ item.value }}</span>
        </router-link>
    </nav>

    <div class="dash-panels">
      <section class="dash-card core-panel" :class="{lite:isOpenWrtLite}">
        <header class="dash-card__head">
          <h2 class="dash-card__title">{{ $t('dash.cores') }}</h2>
          <v-btn v-if="canManage" size="small" variant="text" color="primary" prepend-icon="mdi-chip" to="/network-center?tab=cores">{{ $t('networkCenter.matrix') }}</v-btn>
        </header>
        <div class="engine-pair">
        <div class="dash-core engine sing">
          <div class="dash-core__head">
            <span class="dash-core__name"><v-icon icon="mdi-cube-outline" size="20"/>sing-box</span>
            <v-chip size="small" variant="tonal" :color="status.sbd == null ? 'default' : status.sbd.running ? 'success' : 'error'">
              {{ status.sbd == null ? '—' : status.sbd.running ? $t('main.info.runningYes') : $t('main.info.runningNo') }}
            </v-chip>
            <v-spacer />
            <v-btn v-if="canManage && status.sbd" size="small" variant="text" color="warning" prepend-icon="mdi-restart" :loading="loading" @click="restartSingbox">
              {{ $t('actions.restartSb') }}
            </v-btn>
          </div>
          <div class="dash-core__stats">
            <span>{{ $t('main.info.uptime') }} <b>{{ uptime(status.sbd) }}</b></span>
            <span v-if="canManage">{{ $t('fleet.pulse.assigned') }} <b>{{ assigned.sing }}</b></span>
          </div>
        </div>
        <div v-if="!isOpenWrtLite" class="dash-core engine xray">
          <div class="dash-core__head">
            <span class="dash-core__name"><v-icon icon="mdi-lightning-bolt" size="20"/>Xray-core</span>
            <v-chip size="small" variant="tonal" :color="xrayState.color">{{ xrayState.text }}</v-chip>
            <v-spacer />
            <v-btn v-if="canManage && status.xry?.disabled" size="small" variant="text" color="primary" prepend-icon="mdi-cog-outline" @click="goXraySettings">
              {{ $t('setting.xrayEnable') }}
            </v-btn>
            <v-btn v-else-if="canManage && status.xry?.has_inbounds === false && !status.xry.running" size="small" variant="text" color="primary" prepend-icon="mdi-plus-circle-outline" @click="goXrayInbound">
              {{ $t('setting.xrayAddInbound') }}
            </v-btn>
            <template v-else-if="canManage && status.xry">
              <v-btn size="small" variant="text" :color="status.xry?.running ? 'warning' : 'success'" :prepend-icon="status.xry?.running ? 'mdi-restart' : 'mdi-play-circle-outline'" :loading="loading" @click="restartXray">
                {{ status.xry?.running ? $t('actions.restartXray') : $t('setting.xrayStart') }}
              </v-btn>
              <v-btn v-if="status.xry?.running" size="small" variant="text" color="error" prepend-icon="mdi-stop-circle-outline" :loading="loading" @click="stopXray">
                {{ $t('setting.xrayStop') }}
              </v-btn>
            </template>
          </div>
          <div class="dash-core__stats">
            <span>{{ $t('main.info.uptime') }} <b>{{ uptime(status.xry) }}</b></span>
            <span v-if="canManage">{{ $t('fleet.pulse.assigned') }} <b>{{ assigned.xray }}</b></span>
            <span v-if="status.xry?.path" :title="status.xry?.path">{{ $t('fleet.pulse.runtime') }} <b dir="ltr">{{ shortPath(status.xry?.path) }}</b></span>
            <span v-if="status.xry?.last_error" class="text-error" :title="status.xry?.last_error">{{ shortText(status.xry?.last_error) }}</span>
          </div>
        </div>
        </div>
        <div v-if="!isOpenWrtLite && status.hy2" class="dash-core hy2">
          <div class="dash-core__head">
            <span class="dash-core__name">Hysteria 2</span>
            <v-chip size="small" variant="tonal" :color="status.hy2.total && (!status.hy2.available || status.hy2.active!==status.hy2.total)?'warning':status.hy2.active?'success':'default'">
              {{ !status.hy2.available ? $t('topo.hyMissing') : status.hy2.total ? status.hy2.active + ' / ' + status.hy2.total : $t('topo.hyIdle') }}
            </v-chip>
            <v-spacer/>
            <v-btn v-if="canManage && status.hy2.available" size="small" variant="text" color="primary" prepend-icon="mdi-plus" to="/inbounds?create=hy2">HY2</v-btn>
          </div>
          <v-alert v-if="status.hy2.last_error" type="warning" variant="tonal" density="compact"
            class="service-warning mt-2" role="status">
            {{ status.hy2.last_error }}
            <v-btn v-if="canManage" variant="text" size="small" to="/inbounds">{{ $t('pages.inbounds') }}</v-btn>
          </v-alert>
        </div>
        <div class="kernel-meta">
          <span>{{ $t('fleet.pulse.heap') }} <bdi>{{ HumanReadable.sizeFormat(status.sbd?.stats?.Alloc) }}</bdi></span>
          <span>{{ $t('fleet.pulse.routines') }} <bdi>{{ status.sbd?.stats?.NumGoroutine ?? '—' }}</bdi></span>
        </div>
      </section>

      <section class="dash-card resource-panel">
        <header class="dash-card__head">
          <h2 class="dash-card__title">{{ $t('ops.localResources') }}</h2>
          <v-btn size="small" variant="tonal" color="primary" prepend-icon="mdi-tune-variant" to="/settings?tab=t5">{{ $t('networkCenter.tune.quick') }}</v-btn>
        </header>
        <div class="dash-gauges">
          <div v-for="gauge in gauges" :key="gauge.key" :title="gauge.tooltip" class="gauge" :data-key="gauge.key"
            :class="{dial:gauge.dial, warm:gauge.percent >= 75, hot:gauge.percent >= 90}">
            <span>{{ gauge.title }}</span>
            <svg v-if="gauge.dial" viewBox="0 0 80 80" aria-hidden="true" fill="none" stroke-width="5" stroke-linecap="round">
              <circle cx="40" cy="40" r="35" pathLength="100" stroke="currentColor" opacity=".14" stroke-dasharray="82 100"/>
              <circle v-if="gauge.percent > 0" cx="40" cy="40" r="35" pathLength="100" stroke="currentColor"
                :stroke-dasharray="Math.min(100,gauge.percent)*.82+' 100'"/>
            </svg>
            <div v-else class="meter" aria-hidden="true"><i :style="{transform:'scaleX('+Math.min(1,Math.max(0,gauge.percent/100))+')'}"/></div>
            <strong>{{ gauge.percent == null ? '—' : percent(gauge.percent) }}</strong>
            <small :class="gauge.captionTone && 'text-'+gauge.captionTone">{{ gauge.caption || '—' }}</small>
          </div>
        </div>
        <div class="kernel-meta" v-if="sys||tuning">
          <span v-if="sys?.kernel">{{ $t('dash.kernel') }} <bdi>{{ sys.kernel }}</bdi></span>
          <span v-if="tuning?.congestion">TCP <bdi>{{tuning.congestion}}</bdi></span>
          <span v-if="tuning?.qdisc">{{ $t('networkCenter.sysctl.default_qdisc') }} <bdi>{{tuning.qdisc}}</bdi></span>
          <span v-if="tuning?.supported">{{ $t('networkCenter.tuning') }} <bdi>{{ $t('networkCenter.tune.'+tuning.mode) }}</bdi></span>
        </div>
      </section>
    </div>

    <div class="dash-grid">
      <section class="dash-card dash-grid__main">
        <header class="dash-card__head">
          <h2 class="dash-card__title">{{ $t('ops.localMonitor') }}</h2>
          <div class="dash-tabs" role="group" :aria-label="$t('ops.localMonitor')">
            <button
              v-for="tab in monitorTabs"
              :key="tab.value"
              type="button"
              class="dash-tab"
              :class="{ 'dash-tab--active': monitorTab === tab.value }"
              :aria-pressed="monitorTab === tab.value"
              @click="monitorTab = tab.value"
            >{{ tab.title }}</button>
          </div>
        </header>
        <div class="dash-card__body">
          <div class="readouts">
            <div v-for="line in monitor.series" :key="line.key" class="readout">
              <span><i :style="{background:line.color}"/>{{ line.label }}</span>
              <bdi>{{ monitor.format(line.data.at(-1)) }}</bdi>
              <small :title="line.peakTime">{{ $t('fleet.units.peak') }} <bdi>{{ monitor.format(line.peak) }}</bdi></small>
            </div>
          </div>
          <MonitorChart
            :labels="sampleLabels"
            :series="monitor.series"
            :format="monitor.format"
            :max="monitor.max"
            :suggested-max="monitor.max ? undefined : 1024"
          />
          <footer class="sample-tools">
            <div class="dash-tabs" role="group" :aria-label="$t('fleet.units.range')">
              <button v-for="n in windows" :key="n" type="button" class="dash-tab"
                :class="{ 'dash-tab--active':minutes===n }" :aria-pressed="minutes===n" @click="minutes=n">
                {{ $t('fleet.units.minutes',{n}) }}
              </button>
            </div>
            <small>{{ $t('fleet.units.samples',{n:rows.length}) }}</small>
            <v-btn class="sample-export" icon="mdi-download-outline" size="small" variant="text" :disabled="!rows.length"
              :title="$t('fleet.units.csv')" :aria-label="$t('fleet.units.csv')" @click="exportSamples"/>
          </footer>
        </div>
      </section>

      <div class="dash-grid__side">
        <section class="dash-card">
          <header class="dash-card__head">
            <h2 class="dash-card__title">{{ $t('dash.system') }}</h2>
            <v-btn icon="mdi-refresh" size="small" variant="text" :aria-label="$t('actions.update')" :title="$t('actions.update')" @click="loadSystem" />
          </header>
          <dl class="dash-info">
            <template v-for="row in systemRows" :key="row.label">
              <dt>{{ row.label }}</dt>
              <dd :title="row.title || row.value">
                <v-chip v-if="row.chip" size="small" variant="tonal" :color="row.chip">{{ row.value }}</v-chip>
                <template v-else>{{ row.value }}</template>
              </dd>
            </template>
          </dl>
        </section>


      </div>
    </div>
  </div>
</template>

<script lang="ts" setup>
import HttpUtils from '@/plugins/httputil'
import { HumanReadable } from '@/plugins/utils'
import Data from '@/store/modules/data'
import {downloadBlob,fetchBackendObject} from '@/utils/backend'
import { rate } from '@/utils/monitor'
import type {TunePlan} from '@/utils/tuning'
import NetworkPulse from '@/components/dashboard/NetworkPulse.vue'
import MonitorChart from '@/components/dashboard/MonitorChart.vue'
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { i18n, locale } from '@/locales'
const LogVue = defineAsyncComponent(() => import('@/layouts/modals/Logs.vue'))
const Backup = defineAsyncComponent(() => import('@/layouts/modals/Backup.vue'))
const UsageStats = defineAsyncComponent(() => import('@/layouts/modals/UsageStats.vue'))
import router from '@/router'

const t = i18n.global.t
const isOpenWrtLite = import.meta.env.VITE_OPENWRT_LITE === 'true'
const loading = ref(false)
const status = ref<any>({})
const sys = ref<any>(null)
const tuning = ref<TunePlan>()

const fetchFailed = ref(false)
const interrupted = ref(false)
const pollInterval = 3000
const windows = [2,5,15]
const minutes = ref(windows[0])
const historyPoints = windows[windows.length - 1]*60_000/pollInterval
const statusKeys = ['cpu', 'lod', 'mem', 'dsk', 'swp', 'net', 'dio', 'sbd', ...(isOpenWrtLite ? [] : ['xry'])]
type Reading = number|null
type Sample = { time:number, up:Reading, down:Reading, read:Reading, write:Reading, cpu:Reading, mem:Reading }
const samples = shallowRef<Sample[]>([])
const rows = computed(() => {
  const end = samples.value.at(-1)?.time ?? 0
  return samples.value.filter(v => v.time > end - minutes.value * 60_000)
})
const clock = computed(() => new Intl.DateTimeFormat(locale.value,{hour:'2-digit',minute:'2-digit',second:'2-digit',hourCycle:'h23'}))
const sampleLabels = computed(() => rows.value.map(row => clock.value.format(row.time)))
const rates = computed(() => rows.value.at(-1) ?? { up:null, down:null })

function exportSamples() {
  const data = ['time_utc,upload_Bps,download_Bps,disk_read_Bps,disk_write_Bps,cpu_pct,memory_pct']
  for (const {time,up,down,read,write,cpu,mem} of rows.value) {
    data.push([new Date(time).toISOString(),up,down,read,write,cpu,mem].join(','))
  }
  downloadBlob(new Blob([data.join('\r\n')],{type:'text/csv;charset=utf-8'}),`system-${Date.now()}.csv`)
}

let lastSample:{time:number,net:any,dio:any}|undefined
const usagePercent=(value:any)=>value?.total>0 && Number.isFinite(value.current)?(value.current*100)/value.total:null

// A missing counter or counter reset is not a zero-rate reading.
function recordSample(sample?:any) {
  const now=performance.now()
  const elapsed=lastSample?(now-lastSample.time)/1000:0
  const delta=(next:number,previous:number)=>elapsed>.25 && elapsed<12 && Number.isFinite(next) && Number.isFinite(previous) && next>=previous?(next-previous)/elapsed:null
  const point:Sample = {
    time:Date.now(),
    up:delta(sample?.net?.sent,lastSample?.net?.sent),
    down:delta(sample?.net?.recv,lastSample?.net?.recv),
    read:delta(sample?.dio?.read,lastSample?.dio?.read),
    write:delta(sample?.dio?.write,lastSample?.dio?.write),
    cpu:Number.isFinite(sample?.cpu)?sample.cpu:null,
    mem:usagePercent(sample?.mem),
  }
  interrupted.value=!Number.isFinite(sample?.net?.sent) && !Number.isFinite(sample?.net?.recv)
  lastSample=sample?{time:now,net:sample.net,dio:sample.dio}:undefined
  samples.value=[...samples.value.slice(1-historyPoints),point]
}

let pending:AbortController | undefined
const loadStatus=async()=>{
  if(pending || document.hidden)return
  const request = pending = new AbortController()
  try{
    const msg=await HttpUtils.get('api/status',{r:statusKeys.join(',')},{silent:true,signal:request.signal,timeout:10000})
    if(request.signal.aborted || document.hidden)return
    fetchFailed.value=!msg.success || !msg.obj
    if(!fetchFailed.value)status.value=msg.obj
    recordSample(fetchFailed.value?undefined:msg.obj)
  }finally{if(pending===request)pending=undefined}
}

const cancelStatus = () => {
  pending?.abort()
  pending = undefined
}

const loadSystem = async () => {
  const msg = await HttpUtils.get('api/status', { r: 'sys' })
  if (msg.success) sys.value = msg.obj.sys
}

let timer: ReturnType<typeof setInterval> | null = null
const handleVisibility = () => {
  if (document.hidden) {
    cancelStatus()
    if(lastSample)recordSample()
  } else void loadStatus()
}

onMounted(() => {
  void fetchBackendObject<TunePlan>('api/network-center/tuning',{method:'POST',body:JSON.stringify({target:0,action:'status'})})
    .then(plan=>tuning.value=plan).catch(()=>{ /* Older panels still show system information. */ })
  void loadSystem()
  void loadStatus()
  timer = setInterval(() => { if (!document.hidden) void loadStatus() }, pollInterval)
  document.addEventListener('visibilitychange', handleVisibility)
})

onBeforeUnmount(() => {
  cancelStatus()
  if (timer) clearInterval(timer)
  document.removeEventListener('visibilitychange', handleVisibility)
})

// ---- Overview ----
const profile = computed(() => Data().controllerMode.profile)
const canManage = computed(() => profile.value !== 'monitor')
const assigned = computed(() => {
  if (Data().overview) return Data().overview!
  const counts = { sing: 0, xray: 0 }
  for (const node of Data().inbounds || []) {
    if (node.core_type === 'xray') counts.xray++
    else if (!node.core_type || node.core_type === 'sing-box') counts.sing++
  }
  return counts
})
const overview = computed(() => {
  const data = Data()
  if (data.controllerMode?.profile === 'monitor') return []
  const totals = data.overview
  const clients: any[] = data.clients || []
  const traffic = totals?.traffic ?? clients.reduce((sum, client) => sum + Number(client.up || 0) + Number(client.down || 0), 0)
  return [
    { key: 'inbounds', icon: 'mdi-arrow-down-bold-circle-outline', label: t('pages.inbounds'), value: totals?.inbounds ?? data.inbounds.length, to: '/inbounds' },
    { key: 'clients', icon: 'mdi-account-group-outline', label: t('pages.clients'), value: totals?.clients ?? clients.length, to: '/clients' },
    { key: 'online', icon: 'mdi-account-check-outline', label: t('dash.onlineUsers'), value: totals?.online ?? data.onlines?.user?.length ?? 0, to: '/clients?state=online' },
    { key: 'outbounds', icon: 'mdi-arrow-up-bold-circle-outline', label: t('pages.outbounds'), value: totals?.outbounds ?? data.outbounds.length, to: '/outbounds' },
    { key: 'traffic', icon: 'mdi-swap-vertical-bold', label: t('dash.userTraffic'), value: traffic > 0 ? HumanReadable.sizeFormat(traffic) : '0 ' + t('stats.B'), to: '/user-traffic' },
  ]
})

// ---- Status gauges ----
const sizePair = (value: any) => {
  if (!value?.total) return '—'
  return `${value.current === 0 ? '0 ' + t('stats.B') : HumanReadable.sizeFormat(value.current, 1)} / ${HumanReadable.sizeFormat(value.total, 1)}`
}

const gauges = computed(() => {
  const s = status.value
  const cpus = Number(s.lod?.cpus || sys.value?.cpuCount || 1)
  // 100% load corresponds to two runnable tasks per core.
  const loadPercent = typeof s.lod?.load1 === 'number' ? Math.min(100, (s.lod.load1 / (cpus * 2)) * 100) : null
  let loadCaption = ''
  let loadTone = ''
  if (loadPercent != null) {
    if (loadPercent <= 30) [loadCaption, loadTone] = [t('dash.loadSmooth'), 'success']
    else if (loadPercent <= 70) [loadCaption, loadTone] = [t('dash.loadNormal'), 'success']
    else if (loadPercent <= 90) [loadCaption, loadTone] = [t('dash.loadSlow'), 'warning']
    else [loadCaption, loadTone] = [t('dash.loadBlocked'), 'error']
  }
  const loads = ['load1', 'load5', 'load15'].map(key => typeof s.lod?.[key] === 'number' ? s.lod[key].toFixed(2) : '-').join(' / ')
  const items: any[] = [
    { key: 'load', title: t('dash.load'), percent: loadPercent, caption: loadCaption, captionTone: loadTone, tooltip: t('dash.loadAverages', { values: loads }) },
    { key: 'cpu', dial:true, title: t('dash.cpu'), percent: typeof s.cpu === 'number' ? s.cpu : null, caption: `${cpus} ${t('main.info.core')}`, tooltip: sys.value?.cpuType || '' },
    { key: 'mem', dial:true, title: t('dash.memory'), percent: usagePercent(s.mem), caption: sizePair(s.mem) },
    { key: 'disk', dial:true, title: t('dash.disk'), percent: usagePercent(s.dsk), caption: sizePair(s.dsk) },
  ]
  if (s.swp?.total > 0) items.push({ key: 'swap', title: t('dash.swap'), percent: usagePercent(s.swp), caption: sizePair(s.swp) })
  return items
})

// ---- Monitor chart ----
const monitorTab = ref<'net' | 'dio' | 'cpu' | 'mem'>('net')
const monitorTabs = computed(() => [
  { value: 'net' as const, title: t('dash.tabTraffic') },
  { value: 'dio' as const, title: t('dash.tabDisk') },
  { value: 'cpu' as const, title: 'CPU' },
  { value: 'mem' as const, title: t('dash.tabMemory') },
])
const percent = (value?: Reading) => value == null ? '—' : `${Math.round(value)}%`

function series(key:Exclude<keyof Sample,'time'>, label:string, color:string) {
  const data = rows.value.map(r => r[key])
  let peak:Reading = null, peakTime = ''
  data.forEach((v,i) => {
    if(v != null && (peak == null || peak < v)) {
      peak = v
      peakTime = sampleLabels.value[i]
    }
  })
  return {key,label,color,data,peak,peakTime}
}
const networkSeries = computed(() => [
  series('up',t('dash.upload'),'var(--signal-teal)'),
  series('down',t('dash.download'),'var(--signal-purple)'),
])

const monitor = computed(() => {
  const first = 'var(--signal-blue)'
  switch (monitorTab.value) {
    case 'dio':
      return {
        series:[series('read',t('dash.read'),first),series('write',t('dash.write'),'var(--signal-purple)')],
        format:(n?:Reading)=>rate(n,false),
      }
    case 'cpu':
      return {series:[series('cpu','CPU',first)],format:percent,max:100}
    case 'mem':
      return {series:[series('mem',t('dash.tabMemory'),first)],format:percent,max:100}
    default:
      return {series:networkSeries.value,format:rate}
  }
})

// ---- System info ----
const hostReqChipColor = computed(() => {
  const req = sys.value?.requirements ?? Data().hostRequirements
  if (!req) return 'primary'
  if (req.applies === true && req.ok === false) return 'error'
  if (req.meets_cluster_rec === false) return 'warning'
  return 'success'
})

const capitalize = (value: string) => value ? value.charAt(0).toUpperCase() + value.slice(1) : value

const systemRows = computed(() => {
  const info = sys.value
  if (!info) return []
  const rows: { label: string, value: string, title?: string, chip?: string }[] = [
    { label: t('main.info.host'), value: info.hostName || '-' },
  ]
  if (info.os) rows.push({ label: t('dash.os'), value: capitalize(info.os) + (info.arch ? ` (${info.arch})` : '') })
  if (info.kernel) rows.push({ label: t('dash.kernel'), value: info.kernel })
  rows.push({
    label: t('main.info.cpu'),
    value: `${info.cpuCount} ${t('main.info.core')}` + (info.memTotal ? ` · ${(info.memTotal / 1024 ** 3).toFixed(1)} GB` : ''),
    title: info.cpuType,
    chip: hostReqChipColor.value,
  })
  if (info.ipv4?.length) rows.push({ label: 'IPv4', value: info.ipv4[0] + (info.ipv4.length > 1 ? ` +${info.ipv4.length - 1}` : ''), title: info.ipv4.join('\n') })
  if (info.ipv6?.length) rows.push({ label: 'IPv6', value: info.ipv6[0] + (info.ipv6.length > 1 ? ` +${info.ipv6.length - 1}` : ''), title: info.ipv6.join('\n') })
  rows.push({ label: t('dash.panelVersion'), value: `v${info.appVersion}` })
  rows.push({
    label: t('main.info.uptime'),
    value: HumanReadable.formatSecond(Date.now() / 1000 - Number(info.bootTime || 0)),
    title: t('main.info.startupTime') + ': ' + new Date(Number(info.bootTime || 0) * 1000).toLocaleString(locale.value),
  })
  return rows
})

// ---- Cores ----
const uptime = (engine: any) => engine?.running && engine.stats?.Uptime != null
  ? HumanReadable.formatSecond(engine.stats.Uptime) : '—'

const xrayState = computed(() => {
  const xry = status.value.xry
  if (!xry) return { color: 'default', text: '—' }
  if (xry?.disabled) return { color: 'warning', text: t('setting.xrayDisabled') }
  if (xry?.running) return { color: 'success', text: t('main.info.runningYes') }
  if (xry?.has_inbounds === false) return { color: 'warning', text: t('setting.xrayNotConfigured') }
  return { color: 'error', text: t('main.info.runningNo') }
})

const logModal = ref({ visible: false })
const backupModal = ref({ visible: false })
const usageStatsModal = ref({ visible: false })

const restartSingbox = async () => {
  loading.value = true
  try {
    await HttpUtils.post('api/restartSb', {})
    await loadStatus()
  } finally {
    loading.value = false
  }
}

const restartXray = async () => {
  if (status.value.xry?.disabled) return goXraySettings()
  if (status.value.xry?.has_inbounds === false && !status.value.xry?.running) return goXrayInbound()
  if (!status.value.xry?.running && status.value.xry?.exclusive_run) {
    if (!window.confirm(t('setting.xrayStartExclusiveConfirm'))) return
  }
  loading.value = true
  try {
    await HttpUtils.post('api/restartXray', {})
    await loadStatus()
  } finally {
    loading.value = false
  }
}

const stopXray = async () => {
  loading.value = true
  try {
    await HttpUtils.post('api/stopXray', {})
    await loadStatus()
  } finally {
    loading.value = false
  }
}

const goXrayInbound = () => router.push('/inbounds')
const goXraySettings = () => router.push('/settings?tab=t0')

const shortPath = (path?: string) => path ? path.split(/[\\/]/).pop() || path : '-'
const shortText = (text?: string) => {
  if (!text) return '-'
  return text.length > 40 ? text.substring(0, 40) + '…' : text
}
</script>

<style scoped>
.dash, .dash-panels, .dash-grid { display:grid; gap:var(--dash-gap,16px); min-width:0; }
.dash { --dash-gap:clamp(12px,1.15vw,19px); grid-template-columns:minmax(0,1fr); font-variant-numeric:tabular-nums; }
.dash-heading,.dash-card__head,.dash-card__tools,.dash-tabs,.sample-tools,.dash-core__head,.dash-core__stats,.kernel-meta {
  display:flex; align-items:center; flex-wrap:wrap; gap:7px 12px;
}
.dash-heading { margin-bottom:0; }
.dash-card__tools { gap:6px; }
.dash-card__tools :deep(.v-btn) { background:var(--ui-surface); color:var(--ui-secondary); border-color:var(--ui-separator); }
.dash-card { min-width:0; background:var(--ops-surface); border:1px solid var(--ops-border); border-radius:var(--ops-radius); box-shadow:var(--ops-card-shadow); }
:global(.ui-style--glass) .dash-card,:global(.ui-style--clear) .dash-card { background:rgba(var(--v-theme-surface),.7); backdrop-filter:blur(14px); }
.dash-card__head { min-height:55px; padding:10px var(--ui-inset); border-bottom:1px solid var(--ui-separator); }
.dash-card__title { font-size:1rem; flex:1 1 auto; min-width:0; }
.dash-overview { display:grid; grid-template-columns:repeat(5,minmax(0,1fr)); gap:var(--dash-gap); }
.dash-overview .dash-stat {
  --tone:var(--ui-link); display:grid; gap:8px; padding:14px var(--ui-inset); text-decoration:none !important;
  color:inherit; min-width:0; align-content:start;
  background-image:linear-gradient(115deg,color-mix(in srgb,var(--tone) 7%,transparent),transparent 85%);
}
.dash-overview [data-stat=clients] { --tone:var(--violet); }
.dash-overview [data-stat=online] { --tone:var(--mint); }
.dash-overview [data-stat=outbounds] { --tone:rgb(var(--v-theme-info)); }
.dash-stat__label { display:flex; align-items:center; gap:7px; color:var(--ui-secondary); font-size:.81rem; overflow-wrap:anywhere; }
.dash-stat__label .v-icon { color:var(--tone); }
.dash-stat__label .quick-arrow { margin-inline-start:auto; color:inherit; opacity:.56; }
[dir=rtl] .quick-arrow { transform:rotate(180deg); }
.dash-stat__value { font-size:clamp(1.38rem,1.8vw,1.75rem); font-weight:610; line-height:1.22; letter-spacing:-.024em; overflow-wrap:anywhere; }
.dash-panels { grid-template-columns:minmax(0,1.08fr) minmax(0,1fr); }
.dash-grid { grid-template-columns:minmax(0,1.5fr) minmax(0,1fr); }
.dash-grid__side { display:grid; min-width:0; grid-template-columns:minmax(0,1fr); }
.core-panel,.resource-panel { display:flex; flex-direction:column; }
.engine-pair,.dash-gauges { flex:1; padding-inline:var(--ui-inset); display:grid; }
.dash-core { padding-block:13px; align-content:center; }
.engine + .engine,.kernel-meta { border-top:1px solid var(--ui-separator); }
.dash-core__head { gap:5px 8px; }
.dash-core__name { display:inline-flex; align-items:center; gap:9px; font-weight:630; font-size:.97rem; }
.dash-core__name .v-icon { color:rgb(var(--v-theme-success)); }
.xray .dash-core__name .v-icon { color:rgb(var(--v-theme-info)); }
.dash-core__stats { color:var(--ui-secondary); margin-top:5px; font-size:.8rem; gap:4px 17px; }
.dash-core__stats b, .kernel-meta bdi { color:var(--ui-label); margin-inline-start:4px; font-weight:550; }
.dash-core__head :deep(.v-btn) { padding-inline:6px!important; min-height:30px!important; min-width:0!important; }
.dash-core__head :deep(.v-btn .v-btn__prepend) { margin-inline:0 4px; }
.dash-core__head :deep(.v-chip) { font-size:.72rem; height:auto; min-height:22px; padding:2px 9px; }
.dash-core.hy2 { margin-inline:var(--ui-inset); padding:8px 0; border-top:1px solid var(--ui-separator); }
.hy2 .dash-core__name { font-size:.82rem; font-weight:550; color:var(--ui-secondary); }
.kernel-meta { padding:12px var(--ui-inset); color:var(--ui-secondary); font-size:.77rem; gap:4px 19px; line-height:1.5; overflow-wrap:anywhere; }
.kernel-meta bdi { font-family:ui-monospace,monospace; }
.dash-gauges { grid-template-columns:repeat(3,minmax(0,1fr)); gap:12px 7px; align-content:space-evenly; padding-block:16px; container-type:inline-size; }
.gauge { display:grid; gap:6px 12px; align-items:center; grid-template-columns: minmax(75px,auto) minmax(36px,1fr) 3em 128px; font-size:.82rem; }
.gauge:not(.dial) { grid-column:1/-1; }
.dial {
  order:-1; grid-template-columns:1fr; gap:1px; justify-items:center; text-align:center;
  color:var(--ui-secondary); grid-template-rows:1fr auto 1fr;
}
.dial svg { grid-area:2/1; transform:rotate(122.4deg); width:clamp(68px,22cqw,94px); color:var(--start,var(--ui-link)); }
.dial strong { grid-area:2/1; font-size:clamp(1rem,4.2cqw,1.25rem); color:var(--ui-label); }
.dial small { text-align:center; align-self:start; overflow-wrap:anywhere; }
.dial span { align-self:end; }
@media(prefers-reduced-motion:no-preference) {
  :root:not([data-motion=static]) .dial circle { transition:stroke-dasharray .4s ease; }
}
.gauge strong { text-align:end; font-weight:620; }
.gauge:not(.dial) small { text-align:end; }
.gauge small { color:var(--ui-secondary); font-size:.75rem; }
.meter { height:6px; background:rgba(var(--v-theme-on-surface),.085); overflow:hidden; border-radius:5px; }
.meter i { display:block; height:100%; background:linear-gradient(90deg,var(--start,var(--ui-link)),var(--end,#37d6d2)); transform-origin:left; border-radius:5px; transition:transform .45s var(--ui-ease); }
[dir=rtl] .meter i { transform-origin:right; }
.gauge[data-key=load] { --start:#30ad97; --end:#53ddb7; }
.gauge[data-key=mem] { --start:var(--violet); --end:#bf99fc; }
.gauge[data-key=swap], .gauge[data-key=disk] { --start:var(--mint); --end:#61bcff; }
.gauge.warm { --start:#e99a5a; --end:rgb(var(--v-theme-warning)); }
.gauge.hot { --start:#ea675b; --end:rgb(var(--v-theme-error)); }
@container (max-width:370px) {
  .gauge:not(.dial) { grid-template-columns:1fr auto auto; }
  .meter { grid-column:1/-1; grid-row:2; }
}
.dash-tabs { background:var(--ui-control); border-radius:var(--ui-radius-control); padding:3px; gap:2px; }
.dash-tab { color:var(--ui-secondary); border-radius:calc(var(--ui-radius-control) - 2px); font-size:.8rem; padding:4px 11px; transition:color var(--ui-duration); }
.dash-tab--active { color:var(--ui-link); background:var(--ui-segment-fill); box-shadow:var(--ui-segment-shadow); font-weight:560; }
.dash-card__body { padding:0 var(--ui-inset) 12px; }
.readouts { display:flex; flex-wrap:wrap; gap:10px 24px; padding-block:14px; }
.readout { display:flex; gap:3px 10px; flex-wrap:wrap; align-items:baseline; font-size:.84rem; font-variant-numeric:tabular-nums; }
.readout i { display:inline-block; height:8px; width:8px; border-radius:50%; margin-inline-end:6px; }
.readout > bdi { font-size:1rem; font-weight:620; }
.readout small,.sample-tools small { color:var(--ui-secondary); font-size:.76rem; }
.sample-tools { margin-top:12px; justify-content:flex-start; }
.sample-tools .sample-export { margin-inline-start:auto; color:var(--ui-link); }
.sample-tools small { margin-inline-start:5px; }
.dash-card__body { container-type:inline-size; }
@container(max-width:425px) { .sample-tools small { display:none; } .sample-tools .dash-tab { padding-inline:5px; } }
.dash-info dt { color:var(--ui-secondary); }
.dash-info { display:grid; grid-template-columns:minmax(min-content,auto) minmax(0,1fr); gap:10px 16px; margin:0; padding:14px var(--ui-inset) 16px; font-size:.82rem; }
.dash-info dd { min-width:0; margin:0; overflow:hidden; text-align:end; text-overflow:ellipsis; white-space:nowrap; }
.service-warning { overflow-wrap:anywhere; }
@media (hover:hover) and (pointer:fine) {
  .dash-stat:hover { border-color:var(--tone); }
  .dash-stat:hover .dash-stat__value,.dash-tab:hover { color:var(--tone,var(--ui-link)); }
}
@media(max-width:1170px) and (min-width:960px), (max-width:860px) {
  .dash-panels,.dash-grid { grid-template-columns:minmax(0,1fr); }
  .dash-gauges { row-gap:16px; }
}
@media(max-width:700px) {
  .dash-overview { grid-template-columns:repeat(3,minmax(0,1fr)); gap:8px; }
  .dash-stat .quick-arrow { display:none; }
  .dash-stat:nth-child(5) { grid-column:span 2; }
  .dash-stat__label { font-size:.74rem; gap:4px; }
  .dash-overview .dash-stat { padding:10px 8px; gap:5px; }
  .dash-stat__value { font-size:1.2rem; }
  .dash-card__head { gap:7px; }
  .dash-heading .dash-card__tools { justify-content:flex-start; }
  .dash-info { font-size:.78rem; }
  .dash-core__stats { margin-top:8px; }
  .dash-tab { padding-inline:9px; }
}
@media(pointer:coarse) {
  .dash-tab,.dash-core__head :deep(.v-btn) { min-height:42px!important; }
}
</style>
