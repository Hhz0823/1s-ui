<template>
  <div class="range-bar">
    <v-btn-toggle v-model="range" mandatory density="compact" variant="outlined" divided color="primary">
      <v-btn v-for="item in ranges" :key="item.key" :value="item.key" size="small">{{ $t(`monitor.range.${item.key}`) }}</v-btn>
    </v-btn-toggle>
    <v-switch v-model="smooth" :label="$t('monitor.smooth')" color="primary" density="compact" hide-details inset class="smooth-switch" @update:model-value="saveSmooth" />
    <v-progress-circular v-if="metricsLoading" indeterminate size="18" width="2" />
    <v-btn v-else variant="tonal" prepend-icon="mdi-download-outline" size="small" :disabled="!(tab==='ping'?hasPing:hasLoad)" @click="downloadMetrics">{{ t('fleet.signals.export') }}</v-btn>
  </div>
  <div v-if="tab==='load'">
    <div v-if="!hasLoad" class="empty-state">{{ range === 'live' ? $t('noData') : $t('monitor.noHistory') }}</div>
    <div v-else class="chart-grid">
      <section class="chart-panel">
        <header><span>CPU · {{ $t('monitor.load') }}</span><strong>{{ percent(node.report.cpu_percent) }}</strong></header>
        <div class="chart-body"><Line :data="cpuChart" :options="cpuOptions as any" /></div>
      </section>
      <section class="chart-panel">
        <header><span>{{ $t('monitor.ram') }} · {{ $t('monitor.swap') }}</span><strong>{{ percent(usagePercent(node.report.memory)) }}</strong></header>
        <div class="chart-body"><Line :data="memoryChart" :options="percentOptions as any" /></div>
      </section>
      <section class="chart-panel">
        <header><span>{{ $t('agent.disk') }}</span><strong>{{ percent(usagePercent(node.report.disk)) }}</strong></header>
        <div class="chart-body"><Line :data="diskChart" :options="percentOptions as any" /></div>
      </section>
      <section class="chart-panel chart-panel--large">
        <header><span>{{ $t('monitor.network') }}</span><strong dir="ltr">↑ {{ rate(node.report.net_rate?.sent) }} · ↓ {{ rate(node.report.net_rate?.recv) }}</strong></header>
        <div class="chart-body"><Line :data="networkChart" :options="rateOptions as any" /></div>
      </section>
      <section v-if="rows.some(row=>row.tcp!=null||row.udp!=null)" class="chart-panel">
        <header><span>{{ $t('monitor.connections') }}</span><strong dir="ltr">TCP {{ node.report.tcp_conns ?? '-' }} · UDP {{ node.report.udp_conns ?? '-' }}</strong></header>
        <div class="chart-body"><Line :data="connChart" :options="countOptions as any" /></div>
      </section>
      <section v-if="rows.some(row=>row.processes!=null)" class="chart-panel">
        <header><span>{{ $t('monitor.processes') }}</span><strong>{{ node.report.process_count ?? '-' }}</strong></header>
        <div class="chart-body"><Line :data="processChart" :options="countOptions as any" /></div>
      </section>
      <section v-if="range !== 'live' && rows.some(row=>row.sent!=null||row.recv!=null)" class="chart-panel">
        <header><span>{{ $t('monitor.trafficPerPoint') }}</span><strong dir="ltr">↑ {{ bytes(rangeTraffic.sent) }} · ↓ {{ bytes(rangeTraffic.recv) }}</strong></header>
        <div class="chart-body"><Line :data="trafficChart" :options="bytesOptions as any" /></div>
      </section>
    </div>
  </div>

  <div v-else>
    <div class="ping-stats">
      <div><span>{{ $t('agent.latency') }}</span><strong dir="ltr" :class="latencyClass">{{ latencyValue }}</strong></div>
      <div><span>{{ $t('agent.average') }}</span><strong dir="ltr">{{ pingStats.avg }}</strong></div>
      <div><span>P95</span><strong dir="ltr">{{ pingStats.p95 }}</strong></div>
      <div><span>{{ $t('monitor.loss') }}</span><strong dir="ltr">{{ pingStats.loss }}</strong></div>
    </div>
    <div v-if="!hasPing" class="empty-state">{{ range === 'live' ? $t('noData') : $t('monitor.noHistory') }}</div>
    <section v-else class="chart-panel chart-panel--large mt-3">
      <header><span>{{ $t('monitor.latency') }} · {{ $t('monitor.loss') }}</span><small class="detail-muted">{{ hint || $t('monitor.pingHint') }}</small></header>
      <div class="chart-body chart-body--tall"><Line :data="pingChart" :options="pingOptions as any" /></div>
    </section>
  </div>
</template>

<script setup lang="ts">
import {computed,ref,toRefs} from 'vue'
import {useTheme} from 'vuetify'
import {useI18n} from 'vue-i18n'
import Line from '@/components/dashboard/SvgLineChart.vue'
import type {AgentNode,MetricPoint} from '@/types/agents'
import {downloadBlob} from '@/utils/backend'
import {bytes,currentLatency,ewma,latencyClass as sampleColor,metricRanges,percent,rate,usagePercent} from '@/utils/monitor'

const props=defineProps<{node:AgentNode,tab:string,metrics:MetricPoint[],metricsLoading:boolean,liveOnly?:boolean,hint?:string,saveCSV?:(csv:string)=>void}>()
const ranges=computed(()=>props.liveOnly?metricRanges.slice(0,1):metricRanges)
const {node,tab,metrics}=toRefs(props)
const range=defineModel<string>('range',{required:true})
const {t}=useI18n()
const theme=useTheme()
const hasLoad=computed(()=>rows.value.some(p=>p.cpu!=null||p.down!=null||p.mem!=null))
const hasPing=computed(()=>pingRows.value.some(p=>p.ms!=null||p.loss!=null))
const readSmooth = () => { try { return localStorage.getItem('monitorSmooth') === '1' } catch { return false } }
const smooth = ref(readSmooth())
const saveSmooth = () => { try { localStorage.setItem('monitorSmooth', smooth.value ? '1' : '0') } catch { /* private mode */ } }

const latencyValue = computed(() => {
  const ms = node.value && currentLatency(node.value)?.last_ms
  return ms != null ? ms + ' ms' : '—'
})
const latencyClass = computed(() => node.value ? sampleColor(node.value) : 'text-medium-emphasis')

// rows normalizes live samples and stored points into one shape.
const rows = computed(() => {
  if (range.value !== 'live') {
    return metrics.value.map(point => ({
      time: point.time, cpu: point.cpu, mem: point.mem, swap: point.swap, disk: point.disk, load1: point.load1,
      processes: point.processes, tcp: point.tcp, udp: point.udp, up: point.net_sent_rate, down: point.net_recv_rate,
      sent: point.net_sent, recv: point.net_recv,
    }))
  }
  return (node.value?.history || []).map(sample => ({
    time: sample.time, cpu: sample.cpu_percent, mem: sample.mem_percent, swap: sample.swap_percent ?? null, disk: sample.disk_percent ?? null,
    load1: sample.load1 ?? null, processes: sample.process_count ?? null, tcp: sample.tcp_conns ?? null, udp: sample.udp_conns ?? null,
    up: sample.net_sent_rate ?? null, down: sample.net_recv_rate ?? null, sent: null, recv: null,
  }))
})
type Row = typeof rows.value[number]
const longRange = computed(() => ['7d', '30d'].includes(range.value))
const labelFormat=computed(()=>new Intl.DateTimeFormat([],{
  ...(longRange.value?{month:'2-digit',day:'2-digit'} as const:{}),
  hour:'2-digit',minute:'2-digit',second:range.value==='live'?'2-digit':undefined,hourCycle:'h23',
}))
const timeLabel=(time:number)=>labelFormat.value.format(time*1000)
const labels = computed(() => rows.value.map(row => timeLabel(row.time)))
const series = (pick: (row: Row) => number | null | undefined, list: Row[] = rows.value) => {
  const values = list.map(row => { const value = pick(row); return value == null ? null : Number(value) })
  return smooth.value ? ewma(values) : values
}
const palette = { blue:'var(--ui-link)',green:'var(--mint)',amber:'rgb(var(--v-theme-warning))',violet:'var(--violet)',cyan:'var(--ui-link)',ruby:'rgb(var(--v-theme-error))' }
const line = (label: string, data: (number | null)[], color: string, extra: Record<string, unknown> = {}) => ({
  label, data, borderColor: color, backgroundColor: color, borderWidth: 2, pointRadius: data.length <= 30 ? 2 : 0, pointHitRadius: 8,
  tension:.24, fill:!extra.yAxisID, fade:true, ...extra,
})
const cpuChart = computed(() => ({ labels: labels.value, datasets: [
  line('CPU', series(row => row.cpu), palette.blue),
  line(t('monitor.load'), series(row => row.load1), palette.amber, { yAxisID: 'y1', borderDash: [4, 3] }),
] }))
const memoryChart = computed(() => ({ labels: labels.value, datasets: [
  line(t('monitor.ram'), series(row => row.mem), palette.green),
  line(t('monitor.swap'), series(row => row.swap), palette.amber),
] }))
const diskChart = computed(() => ({ labels: labels.value, datasets: [line(t('agent.disk'), series(row => row.disk), palette.violet)] }))
const networkChart = computed(() => ({ labels: labels.value, datasets: [
  line(t('monitor.upSpeed'), series(row => row.up), palette.violet),
  line(t('monitor.downSpeed'), series(row => row.down), palette.cyan),
] }))
const connChart = computed(() => ({ labels: labels.value, datasets: [
  line('TCP', series(row => row.tcp), palette.blue),
  line('UDP', series(row => row.udp), palette.ruby),
] }))
const processChart = computed(() => ({ labels: labels.value, datasets: [line(t('monitor.processes'), series(row => row.processes), palette.ruby)] }))
const trafficChart = computed(() => ({ labels: labels.value, datasets: [
  line('↑', rows.value.map(row => row.sent), palette.violet),
  line('↓', rows.value.map(row => row.recv), palette.cyan),
] }))
const rangeTraffic = computed(() => rows.value.reduce((total, row) => ({ sent: total.sent + Number(row.sent || 0), recv: total.recv + Number(row.recv || 0) }), { sent: 0, recv: 0 }))


const pingRows = computed(() => {
  if (range.value !== 'live') return metrics.value.map(point => ({
    time:point.time,ms:(point.ping_ms??0)>0?point.ping_ms:null,
    loss:(point.ping_ms??0)>0 || (point.ping_loss??0)>0 ? point.ping_loss:null,
  }))
  return (node.value?.latency_history || []).map(point => ({ time: point.time, ms: point.ok ? point.ms : null, loss: point.ok ? 0 : 100 }))
})
// Export the actual readings, not smoothed plot values, names or addresses.
function downloadMetrics(){
  const ping=tab.value==='ping'
  const header=ping?'time_utc,ping_ms,loss_pct':'time_utc,cpu_pct,memory_pct,swap_pct,disk_pct,load1,processes,tcp,udp,upload_Bps,download_Bps,sent_B,received_B'
  const iso=(time:number)=>new Date(time*1000).toISOString()
  const data=ping?pingRows.value.map(r=>[iso(r.time),r.ms,r.loss]):rows.value.map(r=>[
    iso(r.time),r.cpu,r.mem,r.swap,r.disk,r.load1,r.processes,r.tcp,r.udp,r.up,r.down,r.sent,r.recv,
  ])
  const csv=[header,...data.map(row=>row.join(','))].join('\r\n')
  if(props.saveCSV)return props.saveCSV(csv)
  downloadBlob(new Blob([csv],{type:'text/csv;charset=utf-8'}),`metrics-${tab.value}-${range.value}.csv`)
}
const pingChart = computed(() => {
  const ms = pingRows.value.map(row => row.ms)
  return {
    labels: pingRows.value.map(row => timeLabel(row.time)),
    datasets: [
      line(t('monitor.latency'), smooth.value ? ewma(ms) : ms, palette.blue),
      line(t('monitor.loss'), pingRows.value.map(row => row.loss), palette.ruby, { yAxisID: 'y1', borderWidth: 1, borderDash: [4, 3] }),
    ],
  }
})
const pingStats = computed(() => {
  const values = pingRows.value.map(row => row.ms).filter((value): value is number => value != null).sort((a, b) => a - b)
  const losses=pingRows.value.map(row=>row.loss).filter((value):value is number=>value!=null)
  const avg = values.length ? values.reduce((a, b) => a + b, 0) / values.length : undefined
  const p95 = values.length ? values[Math.ceil(values.length*.95)-1] : undefined
  const loss = losses.length ? losses.reduce((a, b) => a + b, 0) / losses.length : undefined
  return {
    avg: avg == null ? '-' : `${avg.toFixed(1)} ms`,
    p95: p95 == null ? '-' : `${Math.round(p95)} ms`,
    loss: loss == null ? '-' : `${loss.toFixed(1)}%`,
  }
})

const baseOptions = computed(() => {
  const onSurface = theme.current.value.colors['on-surface']
  return {
    animation: false,
    responsive: true,
    maintainAspectRatio: false,
    interaction: { intersect: false, mode: 'index' as const },
    plugins: {
      legend: { display: true, labels: { color: onSurface, boxWidth: 8, boxHeight: 8, usePointStyle: true, pointStyle: 'rectRounded' } },
      tooltip: { enabled: true },
    },
    scales: {
      x: { grid: { display: false }, ticks: { color: onSurface, maxTicksLimit: 6, maxRotation: 0 } },
      y: { beginAtZero: true, grid: { color: `${onSurface}1a` }, ticks: { color: onSurface, maxTicksLimit: 5 } },
    },
  }
})
const withY = (y: Record<string, unknown>, y1?: Record<string, unknown>, tooltip?: (label: string, value: number) => string) => {
  const base = baseOptions.value
  const scales: Record<string, unknown> = { ...base.scales, y: { ...base.scales.y, ...y, ticks: { ...base.scales.y.ticks, ...(y.ticks as object || {}) } } }
  if (y1) scales.y1 = { position: 'right', beginAtZero: true, grid: { display: false }, ...y1, ticks: { color: base.scales.y.ticks.color, maxTicksLimit: 5, ...(y1.ticks as object || {}) } }
  const plugins = tooltip
    ? { ...base.plugins, tooltip: { enabled: true, callbacks: { label: (ctx: any) => tooltip(ctx.dataset.label, Number(ctx.parsed.y)) } } }
    : base.plugins
  return { ...base, plugins, scales }
}
const percentTick = (value: any) => `${value}%`
const percentOptions = computed(() => withY({ min: 0, max: 100, ticks: { callback: percentTick } }, undefined, (label, value) => `${label}: ${percent(value)}`))
const cpuOptions = computed(() => withY({ min: 0, max: 100, ticks: { callback: percentTick } }, {}, (label, value) => label === 'CPU' ? `CPU: ${percent(value)}` : `${label}: ${value.toFixed(2)}`))
const rateOptions = computed(() => withY({ ticks: { callback: (value: any) => rate(Number(value)) } }, undefined, (label, value) => `${label}: ${rate(value)}`))
const bytesOptions = computed(() => withY({ ticks: { callback: (value: any) => bytes(Number(value)) } }, undefined, (label, value) => `${label} ${bytes(value)}`))
const countOptions = computed(() => withY({}, undefined, (label, value) => `${label}: ${Math.round(value)}`))
const pingOptions = computed(() => withY(
  { ticks: { callback: (value: any) => `${value} ms` } },
  { min: 0, max: 100, ticks: { callback: percentTick } },
  (label, value) => label === t('monitor.loss') ? `${label}: ${percent(value)}` : `${label}: ${value.toFixed(1)} ms`,
))
</script>

<style scoped>
.range-bar { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; overflow-x: auto; }
.smooth-switch { flex: 0 0 auto; }
.chart-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }
.chart-panel { min-width: 0; padding: 14px; border: 1px solid var(--ops-border); border-radius: var(--ops-radius); background: var(--ops-surface); }
.chart-panel--large { grid-column: 1 / -1; }
.chart-panel header { display:flex; flex-wrap:wrap; justify-content:space-between; align-items:center; gap:2px 12px; margin-bottom: 8px; }
.chart-panel header span { color: rgba(var(--v-theme-on-surface), 0.65); font-size: 0.82rem; }
.chart-panel header strong { font-size: 0.86rem; font-weight: 500; white-space: nowrap; }
.chart-body { height: 200px; }
.chart-body--tall { height: 300px; }
.ping-stats { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
.ping-stats > div { padding: 12px 14px; border: 1px solid var(--ops-border); border-radius: var(--ops-radius); background: var(--ops-surface); display: flex; flex-direction: column; gap: 2px; }
.ping-stats span { font-size: 0.78rem; color: rgba(var(--v-theme-on-surface), 0.6); }
.ping-stats strong { font-weight: 500; }
.empty-state { padding: 32px 16px; text-align: center; color: rgba(var(--v-theme-on-surface), 0.56); }
.detail-muted { color: rgba(var(--v-theme-on-surface), 0.62); font-size: 0.82rem; }
@media (max-width:1100px) {
  .chart-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width:600px) {
  .ping-stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .chart-grid { grid-template-columns: minmax(0, 1fr); }
  .range-bar {gap:8px 12px;overflow:visible}
  .range-bar :deep(.v-btn-toggle) {display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:4px;flex:1 0 100%;height:auto;}
  .range-bar :deep(.v-btn-toggle .v-btn) {min-width:0;min-height:36px;font-size:.82rem;padding-inline:4px;}
  .range-bar .smooth-switch {flex:1 1 128px}
  .chart-panel header strong {white-space:normal;overflow-wrap:anywhere}
}
</style>
