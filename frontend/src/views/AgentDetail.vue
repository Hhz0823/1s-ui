<template>
  <v-dialog v-model="term.visible" width="min(960px, calc(100vw - 16px))" persistent scrim="true">
    <v-card class="term-card">
      <v-card-title class="term-title">
        <span>{{ $t('agent.terminal') }} · {{ node?.name }}</span>
        <div class="d-flex align-center ga-2">
          <v-chip size="small" :color="term.connected ? 'success' : 'error'" variant="tonal">{{ term.connected ? $t('online') : $t('agent.offline') }}</v-chip>
          <v-btn icon="mdi-close" size="small" variant="text" :aria-label="$t('actions.close')" @click="closeTerminal" />
        </div>
      </v-card-title>
      <v-divider />
      <div ref="termEl" class="term-screen" tabindex="0" @keydown="onTermKey" @paste="onTermPaste" @click="focusTerm">{{ term.buffer }}</div>
      <v-card-text class="py-2"><div class="detail-muted">{{ $t('agent.terminalHint') }}</div></v-card-text>
    </v-card>
  </v-dialog>

    <section class="agent-detail-page">
      <header class="detail-header">
        <v-btn icon="mdi-arrow-left" variant="text" :title="$t('agent.backServers')" :aria-label="$t('agent.backServers')" @click="router.push('/agents')" />
        <div class="detail-identity">
          <div class="identity-title">
            <h1>{{ node?.name || ('#' + nodeId) }}</h1>
            <v-menu location="bottom start" @update:model-value="open => open && loadList()">
              <template #activator="{props}">
                <v-btn v-bind="props" icon="mdi-chevron-down" size="small" variant="text" :title="$t('monitor.serverList')" :aria-label="$t('monitor.serverList')" />
              </template>
              <v-list nav density="compact" min-width="240" max-width="min(360px,90vw)" :aria-label="$t('monitor.serverList')">
                <v-progress-linear v-if="loadingList" indeterminate />
                <v-list-item v-if="!loadingList && !allNodes.length" :title="$t('agent.noNodes')" />
                <template v-for="group in serverGroups" :key="group.name">
                  <v-list-subheader v-if="group.name">{{ group.name }}</v-list-subheader>
                  <v-list-item v-for="item in group.nodes" :key="item.id" :to="'/agents/'+item.id" :title="item.name"
                    :subtitle="item.online ? $t('online') : $t('agent.offline')" color="primary">
                    <template #prepend><RegionFlag :region="item.region" class="me-2" decorative /></template>
                  </v-list-item>
                </template>
              </v-list>
            </v-menu>
            <span v-if="node" class="status-badge" :class="node.online ? 'status-badge--on' : 'status-badge--off'">{{ node.online ? $t('online') : $t('agent.offline') }}</span>
          </div>
          <div class="identity-sub">
            <ServerLocation v-if="node" :node="node" />
            <span v-if="node?.report.hostname && !maskedAddress(node.report.hostname)" dir="ltr">{{ node.report.hostname }}</span>
            <span v-if="node">{{ $t('review.heartbeat') }} · {{ node.last_seen ? new Date(node.last_seen * 1000).toLocaleString() : '—' }}</span>
          </div>
          <nav v-if="node" class="detail-links">
            <router-link :to="{ path: '/proxy-monitors', query: { server: node.id } }">{{ $t('review.checks') }}</router-link>
            <router-link v-if="proxyClientAvailable && canControl && supportsClient(node)" :to="{path:'/proxy-client',query:{server:node.id}}">{{ $t('proxyClient.title') }}</router-link>
            <router-link :to="{path:'/topology',query:{server:node.id}}">{{ $t('topo.link') }}</router-link>
            <router-link :to="{path:'/agents',query:{billing:node.id}}">{{ $t('fleet.modify') }}</router-link>
            <PriceTags :node="node" />
          </nav>
        </div>
        <div class="detail-actions">
          <v-btn v-if="canControl&&node&&remoteTuner(node).available" variant="outlined" prepend-icon="mdi-tune-variant" :to="{path:'/settings',query:{tab:'t5',target:node.id}}">{{ $t('networkCenter.tune.quick') }}</v-btn>
          <v-btn v-if="canControl" color="primary" prepend-icon="mdi-tune-vertical" :disabled="!node?.managed" @click="manageInbounds">{{ $t('agent.manageInbounds') }}</v-btn>
          <v-btn v-if="canControl" variant="outlined" prepend-icon="mdi-console" :disabled="!node?.controllable" @click="openTerminal">{{ $t('agent.terminal') }}</v-btn>
          <v-btn v-else variant="outlined" prepend-icon="mdi-speedometer" :disabled="!node?.online" @click="speedtestOpen = true">{{ $t('relaySpeedtest.button') }}</v-btn>
          <v-menu v-if="canControl">
            <template #activator="{ props }">
              <v-btn v-bind="props" icon="mdi-dots-horizontal" size="small" variant="outlined" :loading="openingPanel" :aria-label="$t('ops.more')" />
            </template>
            <v-list density="compact">
              <v-list-item prepend-icon="mdi-open-in-new" :disabled="!canOpenPanel" :title="$t('agent.openPanel')"
                :subtitle="canOpenPanel ? undefined : $t('agent.openPanelUnavailable')" @click="openManagedPanel" />
              <v-list-item prepend-icon="mdi-speedometer" :disabled="!node?.online" :title="$t('relaySpeedtest.button')" @click="speedtestOpen = true" />
            </v-list>
          </v-menu>
          <v-btn icon="mdi-refresh" size="small" variant="text" :loading="loading" :aria-label="$t('actions.update')" :title="$t('actions.update')" @click="refreshAll" />
        </div>
      </header>
      <RelaySpeedtest v-model="speedtestOpen" :server-id="nodeId" :server-name="node?.name || ('#' + nodeId)" />

      <v-progress-linear v-if="loading && !node" indeterminate />
      <v-alert v-else-if="errorMessage" type="error" variant="tonal">{{ errorMessage }}</v-alert>

      <template v-if="node">
        <v-alert v-if="checksUnavailable" type="warning" variant="tonal" density="compact">{{ t('fleet.signals.unavailable') }}</v-alert>
        <ProxyChecks class="detail-checks" :checks="byServer.get(node.id)" :online="node.online" />
        <div class="live-strip">
          <UsageBar label="CPU" :value="node.online ? node.report.cpu_percent : undefined" />
          <UsageBar metric="memory" :label="$t('monitor.ram')" :value="node.online ? usagePercent(node.report.memory) : undefined" :detail="usageText(node.report.memory)" />
          <UsageBar metric="disk" :label="$t('agent.disk')" :value="node.online ? usagePercent(node.report.disk) : undefined" :detail="usageText(node.report.disk)" />
          <div class="live-fact">
            <span>{{ $t('monitor.pingProxy') }}</span>
            <strong dir="ltr" :class="latencyClass">{{ latencyValue }}</strong>
            <small class="core-line">
              <span :class="{ on: node.online && node.report.cores?.singbox_running }">sing-box</span>
              <span :class="{ on: node.online && node.report.cores?.xray_running }">Xray</span>
            </small>
          </div>
        </div>

          <div v-if="node.traffic_limit" class="details-item">
            <UsageBar :label="`${$t('monitor.periodTraffic')} · ${limitTypeLabel(node.traffic_limit_type)}`" :value="trafficPercent(node)" :text="`${bytes(trafficUsed(node))} / ${bytes(node.traffic_limit)}`" />
          </div>
        <details class="details-card">
          <summary>{{ $t('pages.basics') }}</summary>
          <div class="specs">
          <div v-for="item in details" :key="item.label" class="details-item" :class="{ 'details-item--wide': item.wide }">
            <span>{{ item.label }}</span>
            <strong dir="auto">{{ item.value }}</strong>
            <small v-if="item.sub">{{ item.sub }}</small>
          </div>
          </div>
        </details>

        <v-tabs v-model="tab" color="primary" class="detail-tabs" density="comfortable">
          <v-tab value="load">{{ $t('monitor.loadTab') }}</v-tab>
          <v-tab value="ping">{{ $t('monitor.pingTab') }}</v-tab>
          <v-tab value="traffic">{{ $t('pages.portTraffic') }}</v-tab>
          <v-tab v-if="canControl" value="control">{{ $t('agent.control') }}</v-tab>
        </v-tabs>

        <v-window v-model="tab">
          <v-window-item v-for="metric in ['load','ping']" :key="metric" :value="metric">
            <MetricCharts v-if="tab===metric" v-model:range="range" :node="node" :metrics="metrics" :metrics-loading="metricsLoading" :tab="metric"/>
          </v-window-item>
          <v-window-item value="traffic">
            <PortTraffic v-if="tab === 'traffic'" :key="nodeId" :agent-id="nodeId" embedded class="mt-4" />
          </v-window-item>

          <v-window-item v-if="canControl" value="control">
            <section class="control-panel">
              <v-alert v-if="!node.controllable" type="warning" variant="tonal" density="compact" class="mb-3">{{ $t('agent.controlNeedWs') }}</v-alert>
              <div class="control-actions">
                <v-btn variant="tonal" :disabled="!node.controllable || control.loading" @click="sendCmd('report_now')">{{ $t('agent.cmdReportNow') }}</v-btn>
                <v-btn variant="tonal" :disabled="!node.controllable || control.loading" @click="sendCmd('ping')">{{ $t('agent.cmdPing') }}</v-btn>
                <v-btn color="warning" variant="tonal" :disabled="!node.controllable || control.loading" @click="sendCmd('restart_singbox')">{{ $t('agent.cmdRestartSingBox') }}</v-btn>
                <v-btn color="warning" variant="tonal" :disabled="!node.controllable || control.loading" @click="sendCmd('restart_xray')">{{ $t('agent.cmdRestartXray') }}</v-btn>
                <v-btn color="error" variant="tonal" :disabled="!node.controllable || control.loading" @click="sendCmd('restart_agent')">{{ $t('agent.cmdRestartAgent') }}</v-btn>
              </div>
              <div class="control-form">
                <v-text-field v-model.number="control.interval" type="number" min="5" max="300" :label="$t('agent.intervalSeconds')" density="compact" hide-details />
                <v-btn variant="tonal" :disabled="!node.controllable || control.loading" @click="sendCmd('set_interval', { seconds: control.interval })">{{ $t('agent.cmdSetInterval') }}</v-btn>
              </div>
              <div class="control-form control-shell">
                <v-text-field v-model="control.shell" :label="$t('agent.execCommand')" :placeholder="$t('agent.execPlaceholder')" density="compact" hide-details dir="ltr" @keyup.enter="runShell" />
                <v-btn color="primary" variant="tonal" :loading="control.loading" :disabled="!node.controllable || !control.shell.trim()" @click="runShell">{{ $t('agent.sendCommand') }}</v-btn>
              </div>
              <v-textarea v-if="control.lastOutput" class="mt-3" :model-value="control.lastOutput" :label="$t('agent.output')" readonly auto-grow rows="4" dir="ltr" hide-details />
              <div class="command-title">{{ $t('agent.commandLog') }}</div>
              <div v-if="!node.commands?.length" class="empty-state">{{ $t('noData') }}</div>
              <v-list v-else density="compact" bg-color="transparent" class="command-log">
                <v-list-item v-for="item in node.commands.slice().reverse().slice(0, 12)" :key="item.id">
                  <v-list-item-title>
                    <v-chip size="x-small" :color="item.ok ? 'success' : 'error'" variant="tonal" class="me-2">{{ item.ok ? 'OK' : 'ERR' }}</v-chip>
                    {{ item.type }} <span class="detail-muted ms-2">{{ item.elapsed_ms }}ms</span>
                  </v-list-item-title>
                  <v-list-item-subtitle class="text-truncate" dir="ltr">{{ item.error || item.output || '-' }}</v-list-item-subtitle>
                </v-list-item>
              </v-list>
            </section>
          </v-window-item>
        </v-window>
      </template>
    </section>
</template>

<script lang="ts" setup>
import { proxyClientAvailable } from '@/utils/panelRoles'
import RegionFlag from '@/components/RegionFlag.vue'
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { push } from 'notivue'
import MetricCharts from '@/components/monitor/MetricCharts.vue'
import {metricRanges as ranges} from '@/utils/monitor'
import { i18n } from '@/locales'
import {remoteTuner} from '@/utils/tuning'
import type { AgentMetricPoint, AgentNode } from '@/types/agents'
import { fetchBackendObject as api, resolveBackendWebSocketUrl } from '@/utils/backend'
import Data from '@/store/modules/data'
import RelaySpeedtest from '@/components/RelaySpeedtest.vue'
import UsageBar from '@/components/monitor/UsageBar.vue'
import ServerLocation from '@/components/monitor/ServerLocation.vue'
import ProxyChecks from '@/components/monitor/ProxyChecks.vue'
import { useProxyChecks } from '@/utils/inboundChecks'
import PriceTags from '@/components/monitor/PriceTags.vue'
import {
  bytes, supportsClient, currentLatency, latencyClass as sampleColor, maskedAddress, monitorAddresses, osName, percent, rate, trafficPercent, trafficUsed, uptimeText, usagePercent, usageText,
} from '@/utils/monitor'


const { t } = useI18n()
const { byServer, refreshChecks, unavailable:checksUnavailable } = useProxyChecks()
const route = useRoute()
const router = useRouter()
const PortTraffic = defineAsyncComponent(()=>import('@/components/PortTraffic.vue'))
const nodeId = computed(() => Number(route.params.id))
const node = ref<AgentNode | null>(null)
const allNodes = ref<AgentNode[]>([])
const loading = ref(false)
const openingPanel = ref(false)
const errorMessage = ref('')
const tab = ref(route.query.tab === 'ping' ? 'ping' : 'load')
const speedtestOpen = ref(false)
const control = reactive({ loading: false, shell: '', interval: 15, lastOutput: '' })
const term = reactive({ visible: false, connected: false, buffer: '' })
const termEl = ref<HTMLElement | null>(null)
const canControl = computed(() => Data().controllerMode.can_control === true)
const canOpenPanel = computed(() => Boolean(
  canControl.value && node.value?.managed && node.value?.controllable && node.value?.report.panel?.public_url,
))
let termWs: WebSocket | null = null
let refreshTimer: number | undefined

const range = ref('live')
const metrics = shallowRef<AgentMetricPoint[]>([])
const metricsLoading = ref(false)
let nodeRead: AbortController | undefined, metricsRead: AbortController | undefined
const loadNode = async (silent = true) => {
  if (silent && loading.value) return
  nodeRead?.abort()
  const request = nodeRead = new AbortController()
  loading.value = true
  try {
    void refreshChecks(!silent)
    const result = await api<AgentNode>(`api/agents/${nodeId.value}`,{signal:request.signal})
    if (request.signal.aborted) return
    node.value = result
    errorMessage.value = ''
  } catch (error: any) {
    if (request.signal.aborted) return
    errorMessage.value = error?.message || i18n.global.t('agent.loadFailed')
    if (!silent) push.error({ message: errorMessage.value })
  } finally { if (!request.signal.aborted) loading.value = false }
}
const loadingList = ref(false)
const loadList = async () => {
  if (loadingList.value) return
  loadingList.value = true
  try { allNodes.value = await api('api/agents') || [] }
  catch { push.error({ message: t('agent.loadFailed') }) }
  finally { loadingList.value = false }
}
let nextMetricRead=0
const loadMetrics = async () => {
  metricsRead?.abort()
  nextMetricRead=Date.now()+60000
  const selected = ranges.find(item => item.key === range.value)
  if (!selected?.seconds) { metrics.value = []; metricsLoading.value = false; return }
  const request = metricsRead = new AbortController()
  metricsLoading.value = true
  try {
    const result = await api<AgentMetricPoint[]>(`api/agents/${nodeId.value}/metrics?range=${selected.seconds}`,{signal:request.signal})
    if (!request.signal.aborted) metrics.value = result || []
  } catch (error: any) {
    if (!request.signal.aborted) push.error({ message: error?.message || i18n.global.t('agent.loadFailed') })
  } finally { if (!request.signal.aborted) metricsLoading.value = false }
}
const refreshAll = () => { void loadNode(false); void loadMetrics() }

watch(range, () => { metrics.value = []; void loadMetrics() })
watch(nodeId, () => {
  speedtestOpen.value = false
  closeTerminal()
  node.value = null
  metrics.value = []
  control.lastOutput = ''
  void loadNode(false)
  void loadMetrics()
})

const serverGroups = computed(() => {
  const groups = new Map<string, AgentNode[]>()
  const sorted = allNodes.value.slice().sort((a, b) => Number(a.sort_weight || 0) - Number(b.sort_weight || 0) || a.name.localeCompare(b.name))
  for (const item of sorted) {
    const key = item.group || ''
    groups.set(key, [...(groups.get(key) || []), item])
  }
  // Ungrouped servers come last.
  return [...groups.entries()]
    .sort(([a], [b]) => (a ? 0 : 1) - (b ? 0 : 1) || a.localeCompare(b))
    .map(([name, nodes]) => ({ name, nodes }))
})

const details = computed(() => {
  const value = node.value
  if (!value) return []
  const report = value.report
  const traffic = value.traffic
  return [
    { label: t('monitor.cpuModel'), value: report.cpu_model ? `${report.cpu_model} (x${report.cpu_cores || '?'})` : `${report.cpu_cores || '-'} ${t('agent.cpuCores')}` },
    { label: t('monitor.arch'), value: report.arch || '-' },
    { label: t('monitor.virtualization'), value: report.virtualization || '-' },
    { label: t('monitor.os'), value: osName(value) || '-', sub: report.kernel ? `${t('monitor.kernel')}: ${report.kernel}` : '' },
    { label: t('monitor.networkSpeed'), value: `↑ ${rate(report.net_rate?.sent)} / ↓ ${rate(report.net_rate?.recv)}` },
    { label: t('monitor.totalTraffic'), value: `↑ ${bytes(report.network?.sent)} / ↓ ${bytes(report.network?.recv)}` },
    {
      label: t('monitor.periodTraffic'),
      value: `↑ ${bytes(traffic?.sent)} / ↓ ${bytes(traffic?.recv)}`,
      sub: traffic?.next_reset ? t('monitor.nextReset', { date: new Date(traffic.next_reset * 1000).toLocaleDateString() }) : '',
    },
    { label: t('monitor.ram'), value: bytes(report.memory?.total) },
    { label: t('monitor.swap'), value: bytes(report.swap?.total) },
    { label: t('agent.disk'), value: bytes(report.disk?.total) },
    { label: t('agent.uptime'), value: value.online ? uptimeText(report.uptime, t) : '-' },
    { label: t('monitor.lastUpdated'), value: value.last_seen ? new Date(value.last_seen * 1000).toLocaleString() : '-' },
    { label: t('agent.addresses'), value: monitorAddresses(value).join(', '), wide: true },
    { label: t('agent.connection'), value: connectionLabel(value), sub: `${t('monitor.agentVersion')}: ${value.version || '-'}` },
    ...(value.remark ? [{ label: t('monitor.remark'), value: value.remark, wide: true }] : []),
  ]
})

const sendCmd = async (type: string, args?: Record<string, any>) => {
  if (!canControl.value || !node.value) return
  control.loading = true
  try {
    const result = await api(`api/agents/${nodeId.value}/command`, { method: 'POST', body: JSON.stringify({ type, args: args || {} }) })
    control.lastOutput = [result?.output, result?.error].filter(Boolean).join('\n') || JSON.stringify(result)
    if (result?.ok) push.success({ message: i18n.global.t('agent.controlSuccess') })
    else push.error({ message: result?.error || i18n.global.t('agent.controlFailed') })
    await loadNode(false)
  } catch (error: any) {
    control.lastOutput = error?.message || i18n.global.t('agent.controlFailed')
    push.error({ message: control.lastOutput })
  } finally { control.loading = false }
}
const runShell = () => { if (control.shell.trim()) void sendCmd('exec', { command: control.shell.trim() }) }
const manageInbounds = () => { if (canControl.value && node.value?.managed) void router.push(`/agents/${nodeId.value}/inbounds`) }

const openManagedPanel = async () => {
  if (!canOpenPanel.value || openingPanel.value) return
  const targetName = `sui-managed-${Date.now()}`
  const popup = window.open('about:blank', targetName)
  if (!popup) return push.error({ message: i18n.global.t('agent.popupBlocked') })
  popup.opener = null
  openingPanel.value = true
  try {
    const grant = await api(`api/agents/${nodeId.value}/panel-access`, { method: 'POST', body: '{}' })
    const form = document.createElement('form')
    const token = document.createElement('input')
    form.method = 'POST'
    form.action = new URL('api/managed-login', grant.panel_url).toString()
    form.target = targetName
    form.hidden = true
    token.type = 'hidden'
    token.name = 'token'
    token.value = grant.token
    form.appendChild(token)
    document.body.appendChild(form)
    form.submit()
    form.remove()
  } catch (error: any) {
    popup.close()
    push.error({ message: error?.message || i18n.global.t('agent.openPanelFailed') })
  } finally {
    openingPanel.value = false
  }
}

const openTerminal = async () => {
  if (!canControl.value || !node.value?.controllable) return push.error({ message: i18n.global.t('agent.controlNeedWs') })
  closeTerminal()
  term.visible = true
  term.buffer = ''
  await nextTick()
  focusTerm()
  termWs = new WebSocket(resolveBackendWebSocketUrl(`api/agents/${nodeId.value}/terminal?cols=100&rows=30`))
  termWs.onopen = () => { term.connected = true }
  termWs.onclose = () => { term.connected = false }
  termWs.onerror = () => { term.connected = false; term.buffer += '\r\n[connection error]\r\n' }
  termWs.onmessage = (event) => {
    try {
      const message = JSON.parse(event.data)
      if (message.type === 'terminal_output' && message.data) {
        term.buffer += atob(message.data)
        if (term.buffer.length > 200000) term.buffer = term.buffer.slice(-150000)
        void nextTick(() => { if (termEl.value) termEl.value.scrollTop = termEl.value.scrollHeight })
      } else if (message.type === 'terminal_closed') {
        term.connected = false
        term.buffer += `\r\n[${message.error || 'closed'}]\r\n`
      } else if (message.type === 'terminal_opened') term.connected = true
    } catch { /* ignore malformed terminal frames */ }
  }
}
const closeTerminal = () => {
  if (termWs) {
    try { termWs.send(JSON.stringify({ type: 'close' })) } catch { /* connection may already be closed */ }
    termWs.close()
    termWs = null
  }
  term.visible = false
  term.connected = false
}
const focusTerm = () => termEl.value?.focus()
const sendTermRaw = (value: string) => { if (termWs?.readyState === WebSocket.OPEN) termWs.send(JSON.stringify({ type: 'input', data: value })) }
const onTermKey = (event: KeyboardEvent) => {
  if (!term.connected) return
  event.preventDefault()
  const keys: Record<string, string> = { Enter: '\r', Backspace: '\x7f', Tab: '\t', Escape: '\x1b', ArrowUp: '\x1b[A', ArrowDown: '\x1b[B', ArrowRight: '\x1b[C', ArrowLeft: '\x1b[D', Home: '\x1b[H', End: '\x1b[F', Delete: '\x1b[3~' }
  if (keys[event.key]) return sendTermRaw(keys[event.key])
  if (event.ctrlKey && event.key.length === 1) {
    const code = event.key.toLowerCase().charCodeAt(0) - 96
    if (code >= 1 && code <= 26) return sendTermRaw(String.fromCharCode(code))
  }
  if (event.key.length === 1) sendTermRaw(event.key)
}
const onTermPaste = (event: ClipboardEvent) => { event.preventDefault(); sendTermRaw(event.clipboardData?.getData('text') || '') }

const limitTypeLabel = (value?: string) => t(`monitor.limit.${value || 'sum'}`)
const connectionLabel = (value: AgentNode) => value.ws_connected || value.conn_mode === 'ws' || value.report.conn_mode === 'ws' ? i18n.global.t('agent.connWs') : value.online ? i18n.global.t('agent.connHttp') : '-'
const latencyValue = computed(() => {
  const ms = node.value && currentLatency(node.value)?.last_ms
  return ms != null ? ms + ' ms' : '—'
})
const latencyClass = computed(() => node.value ? sampleColor(node.value) : 'text-medium-emphasis')

function refreshVisible(){
  if(document.hidden)return
  void loadNode(true)
  // Stored history changes by the minute. Keep the live heartbeat independent.
  if((tab.value==='load'||tab.value==='ping') && !metricsLoading.value && Date.now()>=nextMetricRead &&
    (range.value==='1h'||range.value==='6h'))void loadMetrics()
}
onMounted(()=>{
  void loadNode(false)
  refreshTimer=window.setInterval(refreshVisible,5000)
  document.addEventListener('visibilitychange',refreshVisible)
})
onBeforeUnmount(()=>{
  document.removeEventListener('visibilitychange',refreshVisible)
  nodeRead?.abort()
  metricsRead?.abort()
  if (refreshTimer) window.clearInterval(refreshTimer)
  closeTerminal()
})
</script>

<style scoped>
.agent-detail-page { min-width: 0; display: grid; grid-template-columns:minmax(0,1fr); gap: var(--ops-gap); padding-bottom: 8px; }
.detail-header { display: grid; grid-template-columns: 44px minmax(0, 1fr) auto; align-items: center; gap: 10px; }
.detail-identity { min-width: 0; display: grid; gap: 4px; }
.identity-title { display: flex; align-items: center; gap: 10px; min-width: 0; }
.identity-title h1 { margin: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: clamp(22px, 2.4vw, 30px); font-weight: 700; letter-spacing: -0.025em; }
.identity-sub { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; color: rgba(var(--v-theme-on-surface), 0.62); font-size: 0.8rem; }
.detail-actions, .control-actions, .control-form { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.status-badge { padding: 1px 8px; border-radius: 4px; font-size: 0.74rem; font-weight: 500; white-space: nowrap; }
.status-badge--on { color: rgb(var(--v-theme-success)); background: rgba(var(--v-theme-success), 0.12); }
.status-badge--off { color: rgb(var(--v-theme-error)); background: rgba(var(--v-theme-error), 0.12); }

.specs { display:grid; grid-template-columns: repeat(auto-fit,minmax(min(190px,100%),1fr)); gap:14px; padding:6px 18px 18px; }
.details-card summary { padding:13px 18px; font-size:.9rem; font-weight:550; }
.details-card { border: 1px solid var(--ops-border); border-radius: var(--ops-radius); background: var(--ops-surface); }
.details-item { min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.details-item--wide { grid-column: 1 / -1; }
.details-item > span { font-size: 0.78rem; font-weight: 600; }
.details-item > strong { font-size: 0.86rem; font-weight: 400; color: rgba(var(--v-theme-on-surface), 0.78); word-break: break-word; }
.details-item > small { font-size: 0.72rem; color: rgba(var(--v-theme-on-surface), 0.55); }

.detail-checks { padding: 10px 18px; border: 1px solid var(--ops-border); border-radius: var(--ops-radius); background: var(--ops-surface); }
.live-strip { display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:12px; }
.live-strip > * {
  display:grid; align-content:center; min-width:0; padding:14px 17px; border:1px solid var(--ops-border);
  border-radius:var(--ops-radius);
  background:linear-gradient(125deg,rgba(var(--v-theme-primary),.065),transparent 80%),var(--ops-surface);
}
.live-strip > :nth-child(2) { background-image:linear-gradient(125deg,rgba(var(--v-theme-info),.09),transparent 80%); }
.live-strip > :nth-child(3) { background-image:linear-gradient(125deg,rgba(var(--v-theme-success),.06),transparent 80%); }
.live-strip :deep(.usage-bar__head strong) { font-size:1.15rem; font-weight:620; }
.live-fact { min-width: 0; display: flex; flex-direction: column; gap: 2px; font-size: 0.8rem; }
.live-fact > span { color: rgba(var(--v-theme-on-surface), 0.6); }
.live-fact > strong { font-weight: 500; }
.core-line { display: flex; gap: 6px; }
.core-line span { padding: 0 5px; border-radius: 4px; font-size: 0.68rem; color: rgba(var(--v-theme-on-surface), 0.45); background: rgba(var(--v-theme-on-surface), 0.07); }
.core-line span.on { color: rgb(var(--v-theme-success)); background: rgba(var(--v-theme-success), 0.12); }

.detail-tabs { border-bottom: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); }
.detail-links {display:flex;align-items:center;gap:4px 12px;flex-wrap:wrap;margin-top:6px}
.detail-links a {display:inline-flex;align-items:center;gap:3px;min-height:27px;color:var(--ui-link);font-size:.8rem;text-decoration:none}
.detail-links a:hover {text-decoration:underline}
.control-panel { min-width: 0; padding: 14px; border: 1px solid var(--ops-border); border-radius: var(--ops-radius); background: var(--ops-surface); }

.control-panel { margin-top: 14px; }
.control-form { margin-top: 12px; }
.control-form > :first-child { flex: 1 1 220px; }
.control-shell > :first-child { flex-basis: 480px; }
.command-title { margin: 18px 0 8px; color: rgba(var(--v-theme-on-surface), 0.65); font-size: 0.82rem; }
.command-log { max-height: 260px; overflow: auto; border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); border-radius: 8px; }
.empty-state { padding: 32px 16px; text-align: center; color: rgba(var(--v-theme-on-surface), 0.56); }
.detail-muted { color: rgba(var(--v-theme-on-surface), 0.62); font-size: 0.82rem; }
.term-card { background: #0b1020 !important; color: #d7e0ff; }
.term-title { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.term-screen { height: min(62vh, 520px); overflow: auto; padding: 12px 14px; background: #070b16; color: #c8facc; font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; font-size: 13px; line-height: 1.35; white-space: pre-wrap; word-break: break-word; outline: none; }
@media (max-width: 1024px) {
  .detail-header { grid-template-columns: 40px minmax(0, 1fr); }
  .detail-actions { grid-column: 1 / -1; justify-content: center; }
  .live-strip { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 600px) {
  .detail-actions .v-btn:not(.v-btn--icon) {flex:1 1 auto;min-height:38px;height:auto;padding:7px 10px;font-size:.83rem;white-space:normal;overflow-wrap:anywhere}
  .detail-actions .v-btn :deep(.v-btn__prepend) { display:none; }
  .detail-tabs :deep(.v-btn) { min-width: 0; padding-inline: 10px; }
}
</style>
