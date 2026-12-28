<template>
  <section class="proxy-monitors">
    <header class="page-heading pm-header">
      <div>
        <h1>{{ $t('proxyMonitor.title') }}</h1>
        <v-menu :close-on-content-click="false" max-width="360">
          <template #activator="{ props }">
            <v-btn v-bind="props" variant="text" icon="mdi-information-outline" size="small" :aria-label="$t('proxyMonitor.title') + ' · ' + $t('ops.more')" />
          </template>
          <v-card class="pa-4 text-body-2">{{ $t('proxyMonitor.hint') }}</v-card>
        </v-menu>
      </div>
      <div class="pm-actions">
        <v-btn icon="mdi-refresh" :aria-label="$t('actions.update')" variant="tonal" :loading="refreshing" :title="$t('actions.update')" @click="load" />
        <v-btn color="primary" prepend-icon="mdi-plus" @click="openEditor()">{{ $t('proxyMonitor.add') }}</v-btn>
      </div>
    </header>

    <router-link v-if="server || inbound" to="/proxy-monitors">{{ $t('review.allChecks') }}</router-link>
    <div v-if="items.length" class="pm-summary" role="group" :aria-label="$t('agent.status')">
      <button v-for="status in statuses" :key="status" type="button" :aria-pressed="statusFilter === status"
        @click="statusFilter = statusFilter === status ? 'all' : status">
        <span>{{ $t(status === 'all' ? 'proxyMonitor.total' : 'proxyMonitor.status.' + status) }}</span>
        <strong :class="status === 'all' ? '' : 'text-' + statusColor(status)">{{ status === 'all' ? items.length : count(status) }}</strong>
      </button>
    </div>

    <v-alert v-if="errorMessage" type="error" variant="tonal" density="compact">{{ errorMessage }}</v-alert>
    <v-progress-linear v-if="loading" indeterminate />
    <div v-else-if="!items.length && !errorMessage" class="pm-empty">
      <p>{{ $t('proxyMonitor.empty') }}</p>
      <div class="setup-actions" v-if="!inbound">
        <button v-for="choice in startKinds" :key="choice.type" type="button" @click="openEditor(undefined,choice.type)">
          <v-icon :icon="choice.icon"/><span><strong>{{ $t('proxyMonitor.kind.'+choice.type) }}</strong>{{choice.desc}}</span>
          <v-icon icon="mdi-plus" size="18"/>
        </button>
      </div>
    </div>

    <v-btn v-if="items.length && !filteredItems.length" variant="text" @click="statusFilter = 'all'">
      {{ $t('panelUX.noMatch') }} · {{ $t('panelUX.clear') }}
    </v-btn>
    <div class="pm-grid">
      <article v-for="item in filteredItems" :key="item.id" class="pm-card" @click="openDetail(item)">
        <header>
          <span class="pm-dot" :class="'pm-dot--' + item.status" />
          <button type="button" class="pm-name" :title="item.name" @click.stop="openDetail(item)">{{ item.name }}</button>
          <v-chip size="x-small" variant="tonal" label>{{ protocol(item) }}</v-chip>
          <span class="pm-latency" :class="'text-' + statusColor(item.status)">
            {{ item.status === 'up' && item.last?.ok ? item.last.latency_ms + ' ms' : $t('proxyMonitor.status.' + item.status) }}
          </span>
        </header>
        <div class="pm-meta pm-endpoint"><bdi dir="ltr">{{ item.host }}:{{ item.port }}</bdi><span>{{ every(item.interval) }}</span></div>
        <div class="pm-meta pm-source">
          <span v-if="item.node_inbound_id">{{ nodeSource(item) }}</span>
          <span v-if="item.type === 'socks5' && item.last?.connect_ms != null">{{ $t('topo.tcp') }} {{ item.last.connect_ms }} ms</span>
          <router-link v-if="item.server_id" @click.stop :to="'/agents/' + item.server_id">{{ checkedBy(item) }}</router-link>
          <span v-else>{{ checkedBy(item) }}</span>
        </div>
        <div class="pm-meta">{{ $t('routes.ipPoint') }} · <bdi>{{ ipCheckHost(item.target) || $t('routes.custom') }}</bdi></div>
        <div class="pm-strip">
          <span v-for="(point, index) in strip(item)" :key="index" :class="point ? (point.stage === 'server' ? 'missed' : point.ok ? 'ok' : 'fail') : ''"
            :style="point && point.ok ? { height: barHeight(item, point.latency_ms) } : undefined" :title="pointTitle(point)" />
        </div>
        <footer>
          <span v-if="item.checks">{{ $t('proxyMonitor.uptime24h') }} {{ item.uptime.toFixed(1) }}%</span>
          <span v-if="item.avg_latency > 0">{{ $t('proxyMonitor.avg') }} {{ Math.round(item.avg_latency) }} ms</span>
          <span v-if="item.last?.exit_ip" class="pm-exit" dir="ltr"><RegionFlag :region="item.last.country" decorative /> {{ regionName(item.last.country, $i18n.locale) }} {{ item.last.exit_ip }}</span>
        </footer>
        <div v-if="item.last && !item.last.ok && item.status !== 'paused'" class="pm-reason" :class="'text-' + statusColor(item.status)">
          {{ reason(item.last) }}
        </div>
        <div class="pm-card-actions" @click.stop>
          <time class="pm-last" :title="item.last?.time ? dateTime(item.last.time) : ''">
            {{ $t('review.lastProbe') }} · {{ item.last?.time ? shortTime(item.last.time) : '—' }}
          </time>
          <v-btn size="small" variant="text" icon="mdi-play-circle-outline" :loading="checking === item.id" :title="$t('proxyMonitor.checkNow')" @click="checkNow(item)" />
          <v-btn size="small" variant="text" icon="mdi-pencil-outline" :title="$t('actions.edit')" @click="openEditor(item)" />
          <v-btn size="small" variant="text" icon="mdi-delete-outline" color="error" :title="$t('actions.del')" @click="remove(item)" />
        </div>
      </article>
    </div>

    <v-dialog v-model="editor.visible" max-width="600" scrollable>
      <v-card>
        <v-card-title>{{ editor.form.id ? $t('proxyMonitor.edit') : $t('proxyMonitor.add') }}</v-card-title>
        <v-card-text class="pm-editor">
          <v-btn-toggle v-model="editor.kind" mandatory density="compact" color="primary" variant="outlined" class="mb-4 pm-kind">
            <v-btn value="proxy" prepend-icon="mdi-swap-horizontal">{{ $t('proxyMonitor.kind.proxy') }}</v-btn>
            <v-btn value="link" prepend-icon="mdi-link-variant">{{ $t('proxyMonitor.kind.link') }}</v-btn>
            <v-btn value="inbound" prepend-icon="mdi-server-network">{{ $t('proxyMonitor.kind.inbound') }}</v-btn>
          </v-btn-toggle>
          <template v-if="editor.kind === 'link'">
            <v-textarea v-model="editor.form.link" :label="$t('proxyMonitor.nodeLink')" :hint="$t('proxyMonitor.nodeLinkHint')" persistent-hint
              :placeholder="editor.form.id ? $t('proxyMonitor.keepLink') : 'vless://… / vmess://… / hy2://…'" persistent-placeholder
              rows="2" auto-grow dir="ltr" class="mb-3" />
          </template>
          <template v-else-if="editor.kind === 'inbound'">
            <v-row dense>
              <v-col cols="12" sm="5">
                <v-select v-model="editor.form.node_server_id" :items="serverOptions" item-title="title" item-value="value"
                  :label="$t('proxyMonitor.nodeServer')" @update:model-value="loadInbounds(true)" />
              </v-col>
              <v-col cols="12" sm="7">
                <v-select v-model="editor.form.node_inbound_id" :items="inboundOptions" item-title="title" item-value="value"
                  :label="$t('proxyMonitor.nodeInbound')" :loading="editor.loadingInbounds" :no-data-text="editor.inboundError || $t('noData')" />
              </v-col>
            </v-row>
            <div class="text-caption text-medium-emphasis mb-3">{{ $t('proxyMonitor.nodeInboundHint') }}</div>
          </template>
          <template v-else>
            <v-text-field v-model="editor.form.link" :label="$t('proxyMonitor.link')" :hint="$t('proxyMonitor.linkHint')" persistent-hint
              placeholder="socks5://user:pass@203.0.113.5:1080" class="mb-3" />
          </template>
          <v-text-field v-model="editor.form.name" :label="$t('proxyMonitor.name')" />
          <template v-if="editor.kind === 'proxy' && !editor.form.link.trim()">
            <v-btn-toggle v-model="editor.form.type" mandatory density="compact" color="primary" variant="outlined" class="mb-4">
              <v-btn value="socks5">SOCKS5</v-btn>
              <v-btn value="http">HTTP</v-btn>
            </v-btn-toggle>
            <v-row dense>
              <v-col cols="8"><v-text-field v-model="editor.form.host" :label="$t('proxyMonitor.host')" dir="ltr" /></v-col>
              <v-col cols="4"><v-text-field v-model.number="editor.form.port" type="number" :label="$t('proxyMonitor.port')" dir="ltr" /></v-col>
            </v-row>
            <v-row dense>
              <v-col cols="6"><v-text-field v-model="editor.form.username" :label="$t('proxyMonitor.username')" autocomplete="off" /></v-col>
              <v-col cols="6">
                <v-text-field v-model="editor.password" type="password" :label="$t('proxyMonitor.password')" autocomplete="new-password"
                  :placeholder="editor.hadPassword ? $t('proxyMonitor.keepPassword') : ''" persistent-placeholder />
              </v-col>
            </v-row>
          </template>
          <v-select v-model="editor.form.server_id" :items="serverOptions" item-title="title" item-value="value"
            :label="$t('proxyMonitor.checkedBy')" :hint="$t('proxyMonitor.checkedByHint')" persistent-hint class="mb-3" />
          <v-select v-model="editor.form.interval" :items="intervalOptions" item-title="title" item-value="value" :label="$t('proxyMonitor.interval')" />
          <IpCheckTarget v-model="editor.form.target" custom :disabled="editor.testing || editor.saving" @update:model-value="editor.result=null;editor.error=''" />
          <v-switch v-model="editor.form.enabled" :label="$t('proxyMonitor.enabled')" color="primary" hide-details />
          <v-alert v-if="editor.error" type="error" variant="tonal" density="compact" class="mt-3">{{ editor.error }}</v-alert>
          <v-alert v-if="editor.result" :type="editor.result.ok ? 'success' : 'error'" variant="tonal" density="compact" class="mt-3">
            <div v-if="!editor.result.ok">{{ reason(editor.result) }}</div>
            <div v-if="editor.result.ok || editor.result.connect_ms">{{ resultLine(editor.result) }}</div>
          </v-alert>
        </v-card-text>
        <v-card-actions>
          <v-btn variant="tonal" :loading="editor.testing" @click="test">{{ $t('proxyMonitor.test') }}</v-btn>
          <v-spacer />
          <v-btn variant="text" @click="editor.visible = false">{{ $t('actions.close') }}</v-btn>
          <v-btn color="primary" variant="tonal" :loading="editor.saving" @click="save">{{ $t('actions.save') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="detail.visible" max-width="760" scrollable>
      <v-card v-if="detail.item">
        <v-card-title class="d-flex align-center ga-2">
          <span class="pm-dot" :class="'pm-dot--' + detail.item.status" />
          <span class="text-truncate">{{ detail.item.name }}</span>
        </v-card-title>
        <v-card-subtitle dir="auto">{{ detail.item.host }}:{{ detail.item.port }} · {{ checkedBy(detail.item) }}</v-card-subtitle>
        <v-card-text>
          <div class="pm-meta">{{ $t('routes.ipPoint') }} · <bdi>{{ ipCheckHost(detail.item.target) || $t('routes.custom') }}</bdi></div>
          <v-chip-group v-model="detail.range" mandatory selected-class="text-primary" @update:model-value="loadDetail">
            <v-chip v-for="range in ranges" :key="range.value" :value="range.value" size="small" variant="outlined">{{ range.title }}</v-chip>
          </v-chip-group>
          <v-progress-linear v-if="detail.loading" indeterminate class="my-2" />
          <template v-if="detail.data">
            <div class="pm-summary pm-summary--detail">
              <div><span>{{ $t('proxyMonitor.availability') }}</span><strong>{{ availability }}</strong></div>
              <div><span>{{ $t('proxyMonitor.checks') }}</span><strong>{{ totalChecks }}</strong></div>
              <div><span>{{ $t('proxyMonitor.failures') }}</span><strong>{{ totalFailures }}</strong></div>
              <div v-if="detail.item.last?.ok"><span>{{ $t('proxyMonitor.latency') }}</span><strong>{{ detail.item.last.latency_ms }} ms</strong></div>
            </div>
            <div v-if="detail.item.last?.ok || detail.item.last?.connect_ms" class="text-caption text-medium-emphasis mb-2">{{ resultLine(detail.item.last) }}</div>
            <svg v-if="chart" class="pm-chart" viewBox="0 0 600 120" preserveAspectRatio="none">
              <path :d="chart.area" class="pm-chart__area" />
              <path :d="chart.line" class="pm-chart__line" />
              <rect v-for="(fail, index) in chart.failures" :key="index" :x="fail.x" y="0" :width="fail.width" height="120" class="pm-chart__fail" />
            </svg>
            <div v-if="chart" class="pm-chart__axis"><span>{{ chart.start }}</span><span>{{ $t('proxyMonitor.peak') }} {{ chart.peak }} ms</span><span>{{ chart.end }}</span></div>
            <h3 v-if="detail.data.exit_ips.length">{{ $t('proxyMonitor.exitIps') }}</h3>
            <div v-for="exit in detail.data.exit_ips" :key="exit.ip" class="pm-row">
              <span dir="ltr"><RegionFlag :region="exit.country" /> {{ exit.ip }}</span>
              <small>{{ exit.checks }} · {{ dateTime(exit.last_seen) }}</small>
            </div>
            <details v-if="detail.data.missed_checks" class="my-3 pm-missed">
              <summary class="text-warning">{{ $t('proxyMonitor.missed', { count: detail.data.missed_checks }) }}</summary>
              <div v-for="(failure, index) in detail.data.server_failures" :key="index" class="pm-row">
                <span>{{ reason(failure) }}</span>
                <small>{{ dateTime(failure.time) }}</small>
              </div>
            </details>
            <h3 v-if="detail.data.failures.length">{{ $t('proxyMonitor.recentFailures') }}</h3>
            <div v-for="(failure, index) in detail.data.failures" :key="'f' + index" class="pm-row">
              <span>{{ reason(failure) }}</span>
              <small>{{ dateTime(failure.time) }}</small>
            </div>
          </template>
        </v-card-text>
        <v-card-actions>
          <v-btn variant="tonal" :loading="checking === detail.item.id" @click="checkNow(detail.item)">{{ $t('proxyMonitor.checkNow') }}</v-btn>
          <v-spacer />
          <v-btn variant="text" @click="detail.visible = false">{{ $t('actions.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </section>
</template>

<script lang="ts" setup>
import IpCheckTarget from '@/components/IpCheckTarget.vue'
import RegionFlag from '@/components/RegionFlag.vue'
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import Data from '@/store/modules/data'
import { i18n } from '@/locales'
import { fetchBackendObject } from '@/utils/backend'

import { ipCheckHost, ipCheckTargets, regionName, type Monitor, type Probe } from '@/utils/monitor'

type Detail = Monitor & {
  points: { time: number, checks: number, failures: number, latency_ms: number, max_ms: number }[]
  failures: Probe[]
  server_failures?: Probe[]
  missed_checks?: number
  exit_ips: { ip: string, country: string, first_seen: number, last_seen: number, checks: number }[]
}

const t = (key: string, values?: Record<string, unknown>) => i18n.global.t(key, values ?? {})

const route = useRoute()
const server = computed(() => Number(route.query.server) || 0)
const inbound = computed(() => Number(route.query.inbound) || 0)
const source = computed(() => Number(route.query.source) || 0)
const allItems = ref<Monitor[]>([])
const items = computed(() => inbound.value ? allItems.value.filter(item => item.node_inbound_id === inbound.value && (item.node_server_id ?? 0) === source.value) : server.value ? allItems.value.filter(item => item.server_id === server.value || item.node_server_id === server.value) : allItems.value)
const servers = ref<{ id: number, name: string, online: boolean }[]>([])
const loading = ref(true)
const refreshing = ref(false)
const errorMessage = ref('')
const checking = ref(0)
let timer: number | undefined

const emptyForm = () => ({
  id: 0, name: '', link: '', type: 'socks5', host: '', port: 1080, username: '',
  target: ipCheckTargets[0], server_id: 0, interval: 60, enabled: true, node_server_id: 0, node_inbound_id: null as number | null,
})
const editor = reactive({
  visible: false, kind: 'proxy' as 'proxy' | 'link' | 'inbound', form: emptyForm(), password: '', hadPassword: false,
  testing: false, saving: false, error: '', result: null as Probe | null,
  inbounds: [] as { id: number, tag: string, type: string, port: number }[], loadingInbounds: false, inboundError: '',
})
const detail = reactive({ visible: false, item: null as Monitor | null, data: null as Detail | null, range: 86400, loading: false })

const ranges = computed(() => [
  { value: 3600, title: t('proxyMonitor.range.hour') },
  { value: 21600, title: t('proxyMonitor.range.sixHours') },
  { value: 86400, title: t('proxyMonitor.range.day') },
  { value: 259200, title: t('proxyMonitor.range.threeDays') },
])
const intervalOptions = computed(() => [30, 60, 300, 600, 1800, 3600].map(value => ({ value, title: every(value) })))
const inboundOptions = computed(() => editor.inbounds.map(inbound => ({
  value: inbound.id, title: `${inbound.tag} · ${protocolName(inbound.type)} · ${inbound.port}`,
})))
const serverOptions = computed(() => [
  { value: 0, title: t('proxyMonitor.panelHost') },
  ...servers.value.map(server => ({ value: server.id, title: server.name + (server.online ? '' : ` (${t('agent.offline')})`) })),
])

const load = async () => {
  if (refreshing.value) return
  refreshing.value = true
  try {
    allItems.value = await fetchBackendObject<Monitor[]>('api/proxy-monitors') || []
    errorMessage.value = ''
  } catch (error: any) {
    errorMessage.value = error?.message || t('failed')
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

const loadServers = async () => {
  try {
    const nodes = await fetchBackendObject<any[]>('api/agents') || []
    servers.value = nodes.map(node => ({ id: node.id, name: node.name, online: !!node.online }))
  } catch {
    servers.value = []
  }
}

const statuses = ['all', 'up', 'down', 'unknown', 'paused'] as const
const statusFilter = ref<typeof statuses[number]>('all')
const filteredItems = computed(() => statusFilter.value === 'all' ? items.value : items.value.filter(item => item.status === statusFilter.value))
watch([server, inbound, source], () => { statusFilter.value = 'all' })
const count = (status: string) => items.value.filter(item => item.status === status).length
const statusColor = (status: string) => ({ up: 'success', down: 'error', unknown: 'warning' } as Record<string, string>)[status] || 'medium-emphasis'
const protocolNames: Record<string, string> = {
  vless: 'VLESS', vmess: 'VMess', trojan: 'Trojan', shadowsocks: 'SS', hysteria: 'Hysteria', hysteria2: 'Hysteria2',
  tuic: 'TUIC', anytls: 'AnyTLS', naive: 'Naive', socks: 'SOCKS5', socks5: 'SOCKS5', http: 'HTTP', shadowtls: 'ShadowTLS',
}
const protocolName = (type: string) => protocolNames[type] || type.toUpperCase()
const protocol = (item: Monitor) => protocolName(item.type === 'node' ? item.protocol || 'node' : item.type)
const nodeSource = (item: Monitor) => t('proxyMonitor.nodeFrom', {
  name: item.node_server_id ? (item.node_server_name || '#' + item.node_server_id) : t('proxyMonitor.panelHost'),
})
const every = (seconds: number) => seconds >= 3600 && seconds % 3600 === 0
  ? t('proxyMonitor.everyHours', { n: seconds / 3600 })
  : seconds >= 60 && seconds % 60 === 0 ? t('proxyMonitor.everyMinutes', { n: seconds / 60 }) : t('proxyMonitor.everySeconds', { n: seconds })
const checkedBy = (item: Monitor) => item.server_id
  ? t('proxyMonitor.viaServer', { name: item.server_name || '#' + item.server_id })
  : t('proxyMonitor.viaPanel')
const flag = (country?: string) => country && /^[A-Z]{2}$/.test(country)
  ? String.fromCodePoint(...[...country].map(c => 0x1F1E6 + c.charCodeAt(0) - 65))
  : ''
const dateTime = (seconds: number) => seconds ? new Date(seconds * 1000).toLocaleString() : ''

const shortTime = (seconds:number) => {
  const time = new Date(seconds * 1000)
  return time.toDateString() === new Date().toDateString() ? time.toLocaleTimeString() : dateTime(seconds)
}
const strip = (item: Monitor) => {
  const slots = Math.max(30, item.recent.length)
  return [...Array(slots - item.recent.length).fill(null), ...item.recent]
}
const barHeight = (item: Monitor, latency: number) => {
  const max = Math.max(1, ...item.recent.filter(point => point.ok).map(point => point.latency_ms))
  return `${25 + 75 * latency / max}%`
}
const pointTitle = (point: Monitor['recent'][number] | null) => point
  ? `${dateTime(point.time)} · ${point.stage === 'server' ? t('proxyMonitor.stage.server') : point.ok ? point.latency_ms + ' ms' : t('proxyMonitor.status.down')}`
  : ''

// One line for a failed check: the step that failed, then the detail.
const reason = (probe: Probe) => {
  const stage = probe.stage || ''
  const known = ['server', 'config', 'connect', 'handshake', 'auth', 'tunnel', 'tls', 'http'].includes(stage)
  const title = known ? t('proxyMonitor.stage.' + stage) : t('failed')
  return probe.error ? `${title}: ${probe.error}` : title
}
const resultLine = (probe: Probe) => [
  probe.ok ? `${t('proxyMonitor.latency')} ${probe.latency_ms} ms` : '',
  probe.connect_ms ? `TCP ${t('proxyMonitor.connect')} ${probe.connect_ms} ms` : '',
  probe.handshake_ms ? `${t('proxyMonitor.handshake')} ${probe.handshake_ms} ms` : '',
  probe.tls_ms ? `TLS ${probe.tls_ms} ms` : '',
  probe.exit_ip ? `${t('proxyMonitor.exit')} ${probe.country||''} ${probe.exit_ip}` : '',
].filter(Boolean).join(' · ')

const startKinds = computed(()=>[
  {type:'proxy',icon:'mdi-swap-horizontal',desc:'SOCKS5 · HTTP'},
  {type:'link',icon:'mdi-link-variant',desc:'VLESS · VMess · Trojan · HY2'},
  {type:'inbound',icon:'mdi-server-network',desc:t('proxyMonitor.nodeServer')+' · '+t('proxyMonitor.nodeInbound')},
] as const)
const openEditor = (item?: Monitor, kind:typeof editor.kind='proxy') => {
  cancelInbounds()
  editor.form = item
    ? { id: item.id, name: item.name, link: '', type: item.type, host: item.host, port: item.port, username: item.username,
      target: item.target || ipCheckTargets[0], server_id: item.server_id, interval: item.interval, enabled: item.enabled,
      node_server_id: item.node_server_id || 0, node_inbound_id: item.node_inbound_id || null }
    : emptyForm()
  editor.kind = item?.type === 'node' ? (item.node_inbound_id ? 'inbound' : 'link') : kind
  if (!item && inbound.value > 0) {
    editor.kind = 'inbound'
    editor.form.node_server_id = source.value
    editor.form.node_inbound_id = inbound.value
  }
  editor.password = ''
  editor.hadPassword = !!item?.has_password
  editor.error = ''
  editor.result = null
  editor.inbounds = []
  editor.inboundError = ''
  const alreadyOpenInbound = editor.visible && editor.kind === 'inbound'
  editor.visible = true
  void loadServers()
  if (alreadyOpenInbound) void loadInbounds()
}

let inboundRequest = 0
let inboundAbort: AbortController | null = null
const cancelInbounds = () => {
  inboundRequest++
  inboundAbort?.abort()
  inboundAbort = null
  editor.loadingInbounds = false
}

// The inbounds of the server picked as the node's source.
const loadInbounds = async (clearSelection = false) => {
  const request = ++inboundRequest
  inboundAbort?.abort()
  const controller = new AbortController()
  inboundAbort = controller
  const server = editor.form.node_server_id
  if (clearSelection) editor.form.node_inbound_id = null
  editor.inbounds = []
  editor.loadingInbounds = true
  editor.inboundError = ''
  try {
    const result = await fetchBackendObject<{ items: { id: number, tag: string, type: string, port: number, supported: boolean }[] }>(
      server ? `api/agents/${server}/port-traffic` : 'api/port-traffic',
      { signal: controller.signal },
    )
    if (request !== inboundRequest || !editor.visible || editor.kind !== 'inbound' || editor.form.node_server_id !== server) return
    editor.inbounds = (result?.items || []).filter(item => item.id > 0 && item.port > 0)
    if (!editor.inbounds.some(item => item.id === editor.form.node_inbound_id)) editor.form.node_inbound_id = null
  } catch (error: any) {
    if (controller.signal.aborted || request !== inboundRequest || !editor.visible || editor.kind !== 'inbound' || editor.form.node_server_id !== server) return
    editor.inbounds = []
    editor.inboundError = error?.message || t('failed')
  } finally {
    if (request === inboundRequest) {
      if (inboundAbort === controller) inboundAbort = null
      editor.loadingInbounds = false
    }
  }
}

watch(() => [editor.visible, editor.kind] as const, ([visible, kind]) => {
  if (visible && kind === 'inbound') void loadInbounds()
  else cancelInbounds()
})

// An empty password field keeps the stored password of an edited monitor;
// an empty link keeps the stored node.
const payload = () => {
  const common = {
    id: editor.form.id, name: editor.form.name, target: editor.form.target, server_id: editor.form.server_id,
    interval: editor.form.interval, enabled: editor.form.enabled,
  }
  if (editor.kind === 'inbound') {
    return { ...common, type: 'node', node_server_id: editor.form.node_server_id, node_inbound_id: editor.form.node_inbound_id || 0 }
  }
  if (editor.kind === 'link') return { ...common, type: 'node', link: editor.form.link.trim() }
  return {
    ...common, link: editor.form.link, type: editor.form.type === 'node' ? 'socks5' : editor.form.type,
    host: editor.form.host, port: Number(editor.form.port) || 0, username: editor.form.username,
    password: editor.password || (editor.hadPassword ? null : ''),
  }
}

const test = async () => {
  editor.testing = true
  editor.error = ''
  editor.result = null
  try {
    editor.result = await fetchBackendObject<Probe>('api/proxy-monitors/test', { method: 'POST', body: JSON.stringify(payload()) })
  } catch (error: any) {
    editor.error = error?.message || t('failed')
  } finally {
    editor.testing = false
  }
}

const save = async () => {
  editor.saving = true
  editor.error = ''
  try {
    await fetchBackendObject('api/proxy-monitors', { method: 'POST', body: JSON.stringify(payload()) })
    editor.visible = false
    await load()
  } catch (error: any) {
    editor.error = error?.message || t('failed')
  } finally {
    editor.saving = false
  }
}

const checkNow = async (item: Monitor) => {
  checking.value = item.id
  try {
    await fetchBackendObject(`api/proxy-monitors/${item.id}/check`, { method: 'POST', body: '{}' })
    await load()
    if (detail.visible && detail.item?.id === item.id) await loadDetail()
  } catch (error: any) {
    errorMessage.value = error?.message || t('failed')
  } finally {
    checking.value = 0
  }
}

const remove = async (item: Monitor) => {
  if (!confirm(t('proxyMonitor.deleteConfirm', { name: item.name }))) return
  try {
    await fetchBackendObject(`api/proxy-monitors/${item.id}/delete`, { method: 'POST', body: '{}' })
    await load()
  } catch (error: any) {
    errorMessage.value = error?.message || t('failed')
  }
}

const openDetail = (item: Monitor) => {
  detail.item = item
  detail.data = null
  detail.visible = true
  void loadDetail()
}

let detailRequest = 0
const loadDetail = async () => {
  if (!detail.item) return
  const request = ++detailRequest
  detail.loading = true
  detail.data = null
  try {
    const data = await fetchBackendObject<Detail>(`api/proxy-monitors/${detail.item.id}?range=${detail.range}`)
    if (request !== detailRequest) return
    detail.data = data
    detail.item = data
  } catch (error: any) {
    if (request !== detailRequest) return
    errorMessage.value = error?.message || t('failed')
  } finally {
    if (request === detailRequest) detail.loading = false
  }
}

const totalChecks = computed(() => detail.data?.points.reduce((sum, point) => sum + point.checks, 0) || 0)
const totalFailures = computed(() => detail.data?.points.reduce((sum, point) => sum + point.failures, 0) || 0)
const availability = computed(() => totalChecks.value
  ? `${((totalChecks.value - totalFailures.value) * 100 / totalChecks.value).toFixed(2)}%`
  : '-')

// Latency line over the range; failed slices are shaded.
const chart = computed(() => {
  const points = detail.data?.points || []
  if (points.length < 2) return null
  const first = points[0].time
  const span = Math.max(1, points[points.length - 1].time - first)
  const good = points.filter(point => point.latency_ms > 0)
  const peak = Math.max(1, ...good.map(point => point.latency_ms))
  const x = (time: number) => (time - first) / span * 600
  const y = (value: number) => 120 - value / (peak * 1.15) * 120
  const line = good.map((point, index) => `${index ? 'L' : 'M'}${x(point.time).toFixed(1)},${y(point.latency_ms).toFixed(1)}`).join(' ')
  const area = good.length ? `${line} L${x(good[good.length - 1].time).toFixed(1)},120 L${x(good[0].time).toFixed(1)},120 Z` : ''
  const width = Math.max(2, 600 / points.length)
  const failures = points.filter(point => point.failures > 0).map(point => ({ x: Math.max(0, x(point.time) - width / 2), width }))
  const time = (seconds: number) => new Date(seconds * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  return { line, area, failures, peak: Math.round(peak), start: time(first), end: time(points[points.length - 1].time) }
})

const handleVisibility = () => { if (!document.hidden) void load() }

onMounted(() => {
  void load()
  void loadServers()
  timer = window.setInterval(() => { if (!document.hidden) void load() }, 15000)
  document.addEventListener('visibilitychange', handleVisibility)
})
onBeforeUnmount(() => {
  cancelInbounds()
  if (timer) window.clearInterval(timer)
  document.removeEventListener('visibilitychange', handleVisibility)
})
</script>

<style scoped>
.proxy-monitors { display:grid; grid-template-columns:minmax(0,1fr); gap:16px; font-variant-numeric:tabular-nums; }
.pm-header > div:first-child { display:flex; gap:4px; align-items:center; }
.pm-actions { display: flex; align-items: center; gap: 10px; }
.pm-summary { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; }
.pm-summary > div { padding: 12px 14px; border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); border-radius: 8px; background: rgb(var(--v-theme-surface)); }
.pm-summary span { display: block; font-size: .78rem; color: rgba(var(--v-theme-on-surface), .6); }
.pm-summary strong { font-size: 1.3rem; }
.pm-summary--detail { margin: 8px 0 12px; }
.pm-summary--detail > div { padding: 8px 10px; }
.pm-summary--detail strong { font-size: 1.05rem; }
.pm-empty p{margin:0 0 14px;font-size:.91rem;color:var(--ui-secondary);line-height:1.6}
.pm-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(320px, 1fr)); gap: 12px; }
.pm-card { position:relative; display:flex; flex-direction:column; min-width:0; padding:16px 17px 8px; border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); border-radius: 8px; background: rgb(var(--v-theme-surface)); cursor: pointer; }
.pm-card:hover { border-color: rgba(var(--v-theme-primary), .5); }
.pm-card > header { display: flex; align-items: center; gap: 8px; }
.pm-name { text-align:start; font-weight:600; flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pm-latency { font-weight: 600; font-size: .9rem; white-space: nowrap; }
.pm-dot { width: 10px; height: 10px; border-radius: 50%; flex: none; background: rgba(var(--v-theme-on-surface), .3); }
.pm-dot--up { background: rgb(var(--v-theme-success)); }
.pm-dot--down { background: rgb(var(--v-theme-error)); }
.pm-dot--unknown { background: rgb(var(--v-theme-warning)); }
.pm-meta { margin-top: 4px; font-size: .78rem; color: rgba(var(--v-theme-on-surface), .6); overflow-wrap: anywhere; }
.pm-meta a { display: inline-block; }
.pm-strip { display: flex; align-items: flex-end; gap: 2px; height: 28px; margin: 10px 0 8px; }
.pm-strip span { flex: 1; height: 100%; border-radius: 2px; background: rgba(var(--v-theme-on-surface), .08); }
.pm-strip span.ok { background: rgb(var(--v-theme-success)); }
.pm-strip span.missed { background: rgb(var(--v-theme-warning)); }
.pm-strip span.fail { background: rgb(var(--v-theme-error)); }
.pm-card footer { display: flex; flex-wrap: wrap; gap: 4px 12px; font-size: .78rem; color: rgba(var(--v-theme-on-surface), .62); }
.pm-reason { margin-top: 4px; font-size: .78rem; overflow-wrap: anywhere; }
.pm-card-actions { display:flex; align-items:center; gap:3px; margin-top:10px; padding-top:5px; border-top:1px solid var(--ui-separator); }
.pm-last { margin-inline-end:auto; font-size:.75rem; color:rgba(var(--v-theme-on-surface),.68); }
.pm-endpoint, .pm-source { display:flex; flex-wrap:wrap; justify-content:space-between; gap:2px 6px; }
.pm-endpoint { margin-top:7px; }
.pm-source { margin-bottom:auto; }
.pm-source a { color:var(--ui-link); }
.pm-card .pm-strip { height:21px; margin:13px 0 9px; }
.pm-card footer { justify-content:space-between; }
.pm-card footer span { overflow-wrap:anywhere; }
.pm-card footer .pm-exit { color:var(--ui-label); }
.proxy-monitors > .pm-summary { grid-template-columns:repeat(5,minmax(0,1fr)); background:var(--ui-surface); border-radius:var(--app-surface-radius); box-shadow:var(--ui-shadow); border:1px solid var(--ui-separator); padding:14px 0; gap:0; }
.proxy-monitors > .pm-summary > button:is(:hover,[aria-pressed=true]) { color:var(--ui-link); }
.proxy-monitors > .pm-summary > button[aria-pressed=true] span { color:var(--ui-link); font-weight:600; }
.proxy-monitors > .pm-summary > button { display:flex; min-height:44px; justify-content:center; flex-wrap:wrap; align-items:center; gap:12px; padding:0 20px; border:0; border-radius:0; background:transparent; }
.proxy-monitors > .pm-summary > button+button { border-inline-start:1px solid var(--ui-separator); }
.proxy-monitors > .pm-summary > button strong { font-size:1.42rem; font-weight:600; }
.proxy-monitors > .pm-summary > button span { font-size:.86rem; }
.pm-editor :deep(.v-messages__message) { line-height: 1.5; overflow-wrap: anywhere; }
.pm-kind { display:flex; flex-wrap:wrap; height:auto !important; gap:4px; }
.pm-kind .v-btn { min-height:36px; flex:1 1 auto; }
.pm-chart { width: 100%; height: 120px; display: block; }
.pm-chart__line { fill: none; stroke: rgb(var(--v-theme-primary)); stroke-width: 2; vector-effect: non-scaling-stroke; }
.pm-chart__area { fill: rgba(var(--v-theme-primary), .14); stroke: none; }
.pm-chart__fail { fill: rgba(var(--v-theme-error), .22); }
.pm-chart__axis { display: flex; justify-content: space-between; font-size: .75rem; color: rgba(var(--v-theme-on-surface), .6); margin-bottom: 12px; }
.pm-missed summary { cursor: pointer; }
.pm-row span { min-width: 0; overflow-wrap: anywhere; }
.pm-row { display: flex; justify-content: space-between; gap: 12px; padding: 6px 0; border-bottom: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); }
.pm-row small { color: rgba(var(--v-theme-on-surface), .6); white-space: nowrap; }
h3 { margin: 14px 0 4px; font-size: .95rem; }
@media (max-width: 600px) {
  .proxy-monitors { gap:12px; }
  .pm-header { gap:4px; flex-wrap:wrap; }
  .pm-actions { gap:4px; margin-inline-start:auto; }
  .pm-actions .v-btn:not(.v-btn--icon) { padding-inline:9px !important; }
  .pm-actions :deep(.v-btn__prepend) { display:none; }
  .proxy-monitors > .pm-summary { padding:10px 0; }
  .proxy-monitors > .pm-summary > button { flex-direction:column; padding:0 2px; gap:0; }
  .proxy-monitors > .pm-summary > button span { font-size:.75rem; }
  .pm-grid { grid-template-columns:minmax(0,1fr); }
  .pm-card { padding-inline:13px; }
  .pm-exit { flex-basis:100%; }
  .pm-summary { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
