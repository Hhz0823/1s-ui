<template>
  <FleetSummary v-model:region="region" :nodes="nodes" :regions="regions" :ready="!!updatedAt" />

  <section class="fleet-section">
    <header class="fleet-heading">
      <h2>{{ $t('ops.fleet') }}</h2>
      <span v-if="failed" class="fleet-time fleet-time--failed">
        <v-icon icon="mdi-alert-circle-outline" size="15" />{{ $t('ops.readError') }}
      </span>
      <span v-else-if="updatedAt" class="fleet-time">
        <i class="state-dot state-dot--online" />{{ $t('ops.updatedAt', { time: updatedAt }) }}
      </span>
      <v-spacer />
      <v-btn
        icon="mdi-refresh" variant="text" size="small" :disabled="loading"
        :aria-label="$t('actions.update')" :title="$t('actions.update')" @click="load"
      />
      <v-btn variant="text" color="primary" to="/agents" size="small" append-icon="mdi-arrow-top-right">
        {{ $t('ops.manageServers') }}
      </v-btn>
    </header>

    <div v-if="nodes.length" class="fleet-controls">
      <div class="status-filter" role="group" :aria-label="$t('agent.status')">
        <button
          v-for="option in statuses" :key="option.value" type="button"
          :aria-pressed="filter === option.value" @click="filter = option.value"
        >{{ $t(option.title) }}</button>
      </div>
      <label class="fleet-search">
        <v-icon icon="mdi-magnify" size="17" />
        <input v-model="query" type="search" :aria-label="$t('ops.searchServers')" :placeholder="$t('ops.searchServers')">
      </label>
      <select v-if="regions.length" v-model="region" class="fleet-select" :aria-label="$t('monitor.region')">
        <option value="">{{ $t('monitor.region') }} · {{ $t('monitor.all') }}</option>
        <option v-for="entry in regions" :key="entry.code" :value="entry.code">{{ entry.code }} ({{ entry.count }})</option>
      </select>
      <select v-model="sort" class="fleet-select" :aria-label="$t('ops.sortServers')">
        <option value="default">{{ $t('agent.sortDefault') }}</option>
        <option value="name">{{ $t('agent.name') }}</option>
        <option value="cpu">CPU</option>
        <option value="latency">{{ $t('agent.latency') }}</option>
      </select>
      <div class="status-filter view-switch" role="group" :aria-label="$t('monitor.viewMode')">
        <button
          v-for="mode in modes" :key="mode.value" type="button" :aria-pressed="view === mode.value"
          :aria-label="$t(mode.title)" :title="$t(mode.title)" @click="setView(mode.value)"
        ><v-icon :icon="mode.icon" size="17" /></button>
      </div>
    </div>

    <ul v-if="filtered.length" class="fleet-list" :class="{ 'fleet-list--rows': view === 'list' }">
      <li v-for="item in filtered.slice(0, maxPreview)" :key="item.id">
        <router-link :to="`/agents/${item.id}`" class="fleet-node">
          <div class="fleet-node__head">
            <span class="node-symbol" :title="osName(item)">
              <v-icon :icon="osName(item) ? osIcon(item) : 'mdi-server-outline'" size="20" />
            </span>
            <div class="node-identity">
              <strong>{{ item.name }}</strong>
              <small v-if="osName(item)">{{ osName(item) }}</small>
            </div>
            <span class="node-state" :class="{ 'node-state--offline': !item.online }">
              <i class="state-dot" :class="item.online ? 'state-dot--online' : 'state-dot--offline'" />
              {{ $t(item.online ? 'online' : 'agent.offline') }}
            </span>
          </div>
          <ServerLocation :node="item" />
          <div class="fleet-node__meters">
            <UsageBar label="CPU" :value="item.online ? item.report.cpu_percent : undefined" />
            <UsageBar metric="memory" :label="$t('monitor.ram')" :value="item.online ? usagePercent(item.report.memory) : undefined" />
            <UsageBar metric="disk" :label="$t('agent.disk')" :value="item.online ? usagePercent(item.report.disk) : undefined" />
          </div>
          <div class="fleet-node__network">
            <span :title="$t('dash.download')"><v-icon icon="mdi-arrow-down" color="primary" size="15" /><bdi>{{ displayRate(item.online ? item.report.net_rate?.recv : undefined) }}</bdi></span>
            <span :title="$t('dash.upload')"><v-icon icon="mdi-arrow-up" color="success" size="15" /><bdi>{{ displayRate(item.online ? item.report.net_rate?.sent : undefined) }}</bdi></span>
            <span :title="$t('agent.latency')" :class="latencyClass(item)"><v-icon icon="mdi-timer-outline" size="15" /><bdi>{{ item.online && item.latency?.last_ms != null ? `${item.latency.last_ms} ms` : '—' }}</bdi></span>
          </div>
        </router-link>
      </li>
    </ul>

    <div v-else class="fleet-empty">
      <v-progress-circular v-if="loading && !updatedAt" indeterminate color="primary" size="24" :aria-label="$t('ops.loadingServers')" />
      <template v-else>
        <span class="node-symbol">
          <v-icon :icon="nodes.length ? 'mdi-magnify' : 'mdi-server-outline'" size="23" />
        </span>
        <strong>{{ $t(failed && !updatedAt ? 'ops.readError' : nodes.length ? 'agent.noMatch' : 'agent.noNodes') }}</strong>
        <span v-if="!failed">{{ $t(nodes.length ? 'monitor.tryDifferent' : 'ops.emptyHint') }}</span>
      </template>
    </div>

    <footer v-if="filtered.length > maxPreview" class="fleet-footer">
      <span>{{ $t('ops.serverPreview', { shown: maxPreview, total: filtered.length }) }}</span>
      <router-link to="/agents">{{ $t('ops.manageServers') }} <v-icon icon="mdi-arrow-top-right" size="15" /></router-link>
    </footer>
  </section>
</template>

<script setup lang="ts">
import ServerLocation from '@/components/monitor/ServerLocation.vue'
import FleetSummary from '@/components/monitor/FleetSummary.vue'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import UsageBar from '@/components/monitor/UsageBar.vue'
import { locale } from '@/locales'
import type { AgentNode } from '@/types/agents'
import { fetchBackendObject } from '@/utils/backend'
import { latencyClass, monitorRegions, osIcon, osName, rate, regionCode, usagePercent } from '@/utils/monitor'

const props = defineProps<{fullList?: boolean}>()
const maxPreview = computed(() => props.fullList ? Infinity : 9)
const nodes = ref<AgentNode[]>([])
const loading = ref(false)
const failed = ref(false)
const updatedAt = ref('')
const filter = ref<'all' | 'online' | 'offline'>('all')
const query = ref('')
const region = ref('')
const sort = ref('default')
const view = ref<'grid' | 'list'>(localStorage.getItem('fleetOverviewView') === 'list' ? 'list' : 'grid')
const statuses = [
  { value: 'all', title: 'monitor.all' },
  { value: 'online', title: 'online' },
  { value: 'offline', title: 'agent.offline' },
] as const
const modes = [
  { value: 'grid', title: 'monitor.viewGrid', icon: 'mdi-view-grid-outline' },
  { value: 'list', title: 'ops.viewList', icon: 'mdi-view-list-outline' },
] as const
const setView = (mode: 'grid' | 'list') => {
  view.value = mode
  localStorage.setItem('fleetOverviewView', mode)
}

const regions = computed(() => monitorRegions(nodes.value))
const displayRate = (value?: number) => value == null ? '—' : rate(value)

const filtered = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase()
  return nodes.value.filter(node => {
    if (filter.value !== 'all' && node.online !== (filter.value === 'online')) return false
    if (region.value && region.value !== regionCode(node)) return false
    return !needle || [node.name, node.group, node.region, osName(node), node.tags]
      .some(value => value?.toLocaleLowerCase().includes(needle))
  }).sort((a, b) => {
    switch (sort.value) {
      case 'name': return a.name.localeCompare(b.name)
      case 'cpu': return (b.online ? b.report.cpu_percent ?? -1 : -1) - (a.online ? a.report.cpu_percent ?? -1 : -1)
      case 'latency': {
        const latency = (node: AgentNode) => (node.online ? node.latency?.last_ms : undefined) ?? Number.MAX_SAFE_INTEGER
        return latency(a) - latency(b)
      }
      default: return Number(b.online) - Number(a.online) || (a.sort_weight ?? 0) - (b.sort_weight ?? 0) || a.id - b.id
    }
  })
})

const load = async () => {
  if (loading.value) return
  loading.value = true
  try {
    nodes.value = await fetchBackendObject<AgentNode[]>('api/agents') ?? []
    if (region.value && !regions.value.some(entry => entry.code === region.value)) region.value = ''
    updatedAt.value = new Date().toLocaleTimeString(locale)
    failed.value = false
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

const refreshVisible = () => { if (!document.hidden) void load() }
let timer: number | undefined
onMounted(() => {
  void load()
  timer = window.setInterval(refreshVisible, 5000)
  document.addEventListener('visibilitychange', refreshVisible)
})
onBeforeUnmount(() => {
  window.clearInterval(timer)
  document.removeEventListener('visibilitychange', refreshVisible)
})
</script>

<style scoped>
.fleet-section {
  container-type: inline-size;
  min-width: 0;
  border: 1px solid var(--ops-border);
  border-radius: var(--ops-radius);
  background: var(--ops-surface);
  box-shadow: var(--ops-card-shadow);
}

.fleet-heading h2 {
  margin: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 1.0625rem;
  font-weight: 600;
}

.fleet-time {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.state-dot {
  display: inline-block;
  width: 7px;
  height: 7px;
  flex: 0 0 auto;
  border-radius: 50%;
  background: currentColor;
}

.state-dot--online { color: rgb(var(--v-theme-success)); }
.state-dot--offline { color: rgb(var(--v-theme-error)); }

.fleet-heading,
.fleet-controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 13px 16px;
}

.fleet-time {
  margin-inline-start: 5px;
  color: var(--ops-muted);
  font-size: 12px;
}

.fleet-time--failed { color: rgb(var(--v-theme-error)); }

.fleet-controls {
  border-block: 1px solid rgba(var(--v-theme-on-surface), 0.06);
  background: color-mix(in srgb, var(--ops-surface), rgb(var(--v-theme-background)) 48%);
}

.status-filter,
.fleet-search,
.fleet-select {
  display: inline-flex;
  align-items: center;
  min-height: 34px;
  color: var(--ops-muted);
  border: 1px solid var(--ops-border);
  border-radius: var(--app-control-radius, 7px);
  background: var(--ops-surface);
  font: inherit;
  font-size: 12px;
}

.status-filter {
  padding: 3px;
  gap: 2px;
  border-color: transparent;
  background: var(--ops-control-fill);
}

.status-filter button::before { content: none; }
.status-filter button {
  display: grid;
  min-width: 32px;
  min-height: 28px;
  padding-inline: 7px;
  place-items: center;
  appearance: none;
  border: 0;
  border-radius: max(2px, calc(var(--app-control-radius, 7px) - 3px));
  background: transparent;
  font: inherit;
  font-weight: 620;
}

.status-filter button[aria-pressed='true'] {
  color: rgb(var(--v-theme-primary));
  background: var(--ops-surface);
  box-shadow: var(--ops-control-shadow);
}

.status-filter button { touch-action: manipulation; }

.fleet-search {
  min-width: min(100%, 150px);
  flex: 1 1 185px;
  max-width: 290px;
  padding-inline: 9px;
  gap: 7px;
}

.fleet-search input {
  width: 100%;
  min-width: 0;
  padding: 0;
  appearance: none;
  border: 0;
  background: transparent;
  color: rgb(var(--v-theme-on-surface));
  font: inherit;
}

.fleet-search:focus-within {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: 1px;
}

.fleet-search input:focus { outline: 0; }

.fleet-select {
  max-width: 100%;
  padding-inline: 8px;
}

.view-switch { margin-inline-start: auto; }

.fleet-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(290px,100%),1fr));
  list-style: none;
  gap: 12px;
  margin: 0;
  padding: 12px 16px 16px;
}

.fleet-list > li {
  min-width: 0;
}

.fleet-node {
  display: grid;
  height: 100%;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
  padding: 12px;
  color: inherit;
  border: 1px solid var(--ops-border);
  border-radius: var(--app-control-radius-lg, 8px);
  background: color-mix(in srgb, var(--ops-surface), rgb(var(--v-theme-background)) 34%);
  text-decoration: none;
}

@media (hover: hover) and (pointer: fine) {
  .status-filter button:not([aria-pressed='true']):hover {
    background: rgba(var(--v-theme-primary), 0.07);
  }

  .fleet-node:hover {
    border-color: rgba(var(--v-theme-primary), 0.4);
    background: color-mix(in srgb, var(--ops-surface), rgb(var(--v-theme-primary)) 3%);
  }
}

.fleet-node:focus-visible,
.status-filter button:focus-visible {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: 2px;
}

.fleet-node__head,
.fleet-node__network {
  display: flex;
  align-items: center;
  gap: 9px;
}

.node-symbol {
  display: grid;
  width: 34px;
  aspect-ratio: 1;
  flex: 0 0 auto;
  place-items: center;
  border-radius: 8px;
  background: rgba(var(--v-theme-primary), 0.09);
  color: rgb(var(--v-theme-primary));
}

.node-identity {
  display: grid;
  min-width: 0;
  flex: 1;
  line-height: 1.35;
}

.node-identity strong,
.node-identity small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.node-identity strong { font-size: 14px; }
.node-identity small { color: var(--ops-muted); font-size: 11px; }

.node-state {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 6px;
  border-radius: 4px;
  background: rgba(var(--v-theme-success), 0.10);
  color: rgb(var(--v-theme-success));
  font-size: 11px;
  font-weight: 640;
  white-space: nowrap;
}

.node-state--offline {
  background: rgba(var(--v-theme-error), 0.09);
  color: rgb(var(--v-theme-error));
}

.fleet-node__meters {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 9px;
}

.fleet-node__meters :deep(.usage-bar__head) {
  gap: 2px;
  font-size: 11px;
}

.fleet-node__meters :deep(.usage-bar__track) { height: 4px; }

.fleet-node__network {
  justify-content: space-between;
  flex-wrap: wrap;
  padding-top: 8px;
  border-top: 1px solid var(--ops-border);
  color: var(--ops-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}

.fleet-node__network span {
  display: inline-flex;
  align-items: center;
  gap: 2px;
}

.fleet-list--rows { grid-template-columns: minmax(0, 1fr); gap: 6px; }

.fleet-list--rows .fleet-node {
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr) minmax(170px, 1fr);
  align-items: center;
  gap: 16px;
}

.fleet-list--rows .fleet-node__network { padding: 0; border: 0; }
@container (min-width: 661px) {
  .fleet-list--rows .fleet-node { row-gap: 5px; }
  .fleet-list--rows .fleet-node__head, .fleet-list--rows .server-location { grid-column: 1; }
  .fleet-list--rows .fleet-node__meters { grid-column: 2; grid-row: 1/3; }
  .fleet-list--rows .fleet-node__network { grid-column: 3; grid-row: 1/3; flex-wrap: wrap; }
}

.fleet-empty,
.fleet-footer {
  color: var(--ops-muted);
  font-size: 13px;
}

.fleet-empty {
  display: grid;
  min-height: 128px;
  place-content: center;
  justify-items: center;
  gap: 6px;
  padding: 16px;
  border-top: 1px solid var(--ops-border);
  text-align: center;
}

.fleet-empty strong { color: rgb(var(--v-theme-on-surface)); }

.fleet-footer {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 6px;
  padding: 13px 16px;
  border-top: 1px solid var(--ops-border);
}

.fleet-footer a { color: rgb(var(--v-theme-primary)); }

@container (max-width: 850px) {
  .fleet-list:not(.fleet-list--rows) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container (max-width: 660px) {
  .fleet-list--rows .fleet-node { grid-template-columns: minmax(0, 1fr); gap: 8px; }
  .fleet-list--rows .fleet-node__network { border-top: 1px solid var(--ops-border); padding-top: 8px; }
}
@container (max-width: 490px) {
  .fleet-list:not(.fleet-list--rows) { grid-template-columns: minmax(0, 1fr); }
  .fleet-controls, .fleet-heading { padding-inline: 10px; }
  .fleet-controls { gap: 6px; }
  .fleet-search { order: 1; flex-basis: 100%; max-width: none; }
  .fleet-select { order: 2; flex: 1 1 0; min-width: 0; }
  .view-switch { margin-inline-start: auto; }
  .fleet-time { order: 1; flex-basis: 100%; margin-inline-start: 0; }
  .fleet-list { padding-inline: 10px; }
}
@media (pointer: coarse) {
  .fleet-search, .fleet-select, .status-filter button { min-height: 44px; }
  .status-filter button,
  .fleet-heading :deep(.v-btn--icon) { min-width: 44px; }
  .fleet-heading :deep(.v-btn--icon) { min-height: 44px; }
  .fleet-search input, .fleet-select { font-size: 1rem; }
}
</style>
