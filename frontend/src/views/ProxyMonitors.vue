<template>
  <section class="proxy-monitors" :class="{'remote-monitor':remote}">
    <header class="page-heading pm-header">
      <div>
        <h1><v-icon icon="mdi-pulse" class="heading-icon"/>{{ $t('proxyMonitor.title') }}</h1>
        <v-menu :close-on-content-click="false" max-width="360">
          <template #activator="{ props }">
            <Button v-bind="props" size="icon-sm" variant="ghost" :aria-label="$t('proxyMonitor.title') + ' · ' + $t('ops.more')"><Icons.CircleHelp/></Button>
          </template>
          <v-card class="pa-4 text-body-2">{{ $t('proxyMonitor.hint') }}</v-card>
        </v-menu>
      </div>
      <div class="pm-actions">
        <slot name="navigation"/>
        <Button size="icon" variant="outline" :aria-label="$t('actions.update')" :disabled="!!checking || batch.active || refreshing"
          :aria-busy="refreshing" :title="$t('actions.update')" @click="load()">
          <Icons.RefreshCw :class="{'cn:motion-safe:animate-spin':refreshing}"/>
        </Button>
        <Button v-if="!remote" :disabled="!!checking || batch.active" @click="openEditor()"><Icons.Plus/>{{ $t('proxyMonitor.add') }}</Button>
      </div>
    </header>

    <div v-if="remote?remote.server!=null:server || inbound" class="pm-scope">
      <span v-if="inbound"> {{ $t('objects.inbound') }} #{{ inbound }}</span>
      <span v-else-if="remote?.server===0">{{ $t('proxyMonitor.panelHost') }}</span>
      <span v-else>{{ items.find(m=>m.server_id===server)?.server_name || items.find(m=>m.node_server_id===server)?.node_server_name || '#'+server }}</span>
      <button v-if="remote" type="button" class="text-primary" @click="$emit('all')">{{ $t('review.allChecks') }} ↗</button>
      <router-link v-else to="/proxy-monitors">{{ $t('review.allChecks') }} <v-icon icon="mdi-chevron-right" size="15"/></router-link>
    </div>
    <template v-if="items.length">
      <Card class="pm-overview cn:flex-row">
        <div class="pm-health" :title="$t('fleet.signals.coverage')">
          <svg viewBox="0 0 76 76" aria-hidden="true">
            <circle cx="38" cy="38" r="35" stroke-dasharray="1 3.4" opacity=".36"/>
            <circle cx="38" cy="38" r="28" stroke-width="5" opacity=".14"/>
            <circle v-if="summary.uptime!=null" cx="38" cy="38" r="28" stroke-width="5" pathLength="100"
              :stroke-dasharray="summary.uptime+' 100'" transform="rotate(-90 38 38)" stroke-linecap="round" :stroke="summary.uptime<95?'rgb(var(--v-theme-warning))':'var(--mint)'"/>
            <path d="M21 39h9l5-12 7 21 5-9h8" stroke-width="2.5" stroke-linejoin="round" stroke-linecap="round"/>
          </svg>
          <div><span>{{ $t('fleet.signals.uptime') }}</span><strong>{{ percent(summary.uptime) }}</strong></div>
        </div>
        <div><span>{{ $t('fleet.signals.median') }}</span><strong>{{ ms(summary.median) }}</strong></div>
        <div><span>{{ $t('fleet.signals.samples') }}</span><strong>{{ summary.checks.toLocaleString() }}</strong></div>
        <div v-if="canCheck" class="pm-retry">
          <template v-if="batch.active">
            <span role="status">{{ $t('fleet.signals.progress',batch) }}</span>
            <Button size="sm" variant="outline" :disabled="batch.stop" @click="batch.stop=true"><Icons.Square/>{{ $t('fleet.signals.stop') }}</Button>
          </template>
          <Button v-else class="pm-recheck" variant="outline" :disabled="!retryIds.length || !!checking || !!errorMessage" @click="recheck">
            <Icons.CirclePlay/>{{ $t('fleet.signals.recheck',{n:retryIds.length}) }}
          </Button>
        </div>
      </Card>
      <div class="pm-controls" ref="controls" tabindex="-1">
        <div class="telemetry-filters" role="group" :aria-label="$t('agent.status')">
          <button v-for="status in statuses" :key="status" :data-state="status" type="button" :aria-pressed="groupStatus===status"
            @click="statusFilter=groupStatus===status?'all':status">
            {{ status==='issues'?$t('fleet.signals.problems'):statusName(status) }} <b>{{ counts[status] }}</b>
          </button>
        </div>
        <v-spacer/>
        <PanelSearch ref="searchField" v-model="search" class="pm-search" :label="$t('fleet.signals.search')" shortcut="/"/>
        <v-select v-model="order" class="pm-order" :items="orders" :aria-label="$t('fleet.signals.order')" prepend-inner-icon="mdi-sort-variant" density="compact" hide-details/>
      </div>
      <div v-if="narrowed && filteredItems.length" class="pm-context">
        <span role="status">{{ $t('fleet.signals.subset') }} · {{ filteredItems.length }} / {{ items.length }}</span>
        <button type="button" @click="clearFilters">{{ $t('fleet.resetFilters') }} <v-icon icon="mdi-close" size="15"/></button>
      </div>
      <div v-if="groupStatus==='issues'" class="telemetry-filters pm-breakdown" role="group" :aria-label="$t('fleet.signals.problems')">
        <button type="button" :aria-pressed="statusFilter==='issues'" @click="statusFilter='issues'">{{ $t('fleet.signals.allProblems') }} <b>{{counts.issues}}</b></button>
        <button v-for="key in problemStates" :key="key" type="button" :data-state="key"
          :title="key==='stale'?$t('fleet.signals.staleHelp'):undefined"
          :aria-pressed="statusFilter===key" @click="statusFilter=statusFilter===key?'issues':key">
          {{ statusName(key) }} <b>{{ counts[key] }}</b>
        </button>
      </div>
    </template>
    <v-alert v-if="batch.result" :type="batch.errors||batch.bad?'warning':'success'" role="status" variant="tonal" density="compact" closable @click:close="batch.result=''">{{batch.result}}</v-alert>
    <v-alert v-if="errorMessage" type="error" variant="tonal" density="compact">{{ errorMessage }}</v-alert>
    <v-progress-linear v-if="loading" indeterminate />
    <div v-else-if="!items.length && !errorMessage" class="pm-empty">
      <p>{{ $t('proxyMonitor.empty') }}</p>
      <div class="setup-actions" v-if="!inbound && !remote">
        <button v-for="choice in startKinds" :key="choice.type" type="button" @click="openEditor(undefined,choice.type)">
          <v-icon :icon="choice.icon"/><span><strong>{{ $t('proxyMonitor.kind.'+choice.type) }}</strong>{{choice.desc}}</span>
          <v-icon icon="mdi-plus" size="18"/>
        </button>
      </div>
    </div>

    <div v-if="items.length && !filteredItems.length" class="pm-no-match" role="status">
      <v-icon icon="mdi-magnify" size="22"/>{{ $t('panelUX.noMatch') }}
      <v-btn variant="tonal" color="primary" size="small" @click="clearFilters">{{ $t('panelUX.clear') }}</v-btn>
    </div>
    <div v-if="pages > 1" class="monitor-pager">
      <bdi dir="ltr" role="status">{{ range }}</bdi>
      <v-pagination v-model="page" :length="pages" density="compact" :total-visible="$vuetify.display.width < 480 ? 1 : 5"/>
    </div>
    <div class="pm-grid">
      <Card as="article" v-for="item in pageItems" :key="item.id" :data-state="item.status" class="pm-card" @click="openDetail(item)">
        <header>
          <span class="pm-dot" :class="'pm-dot--' + item.status" />
          <button type="button" class="pm-name" :title="item.name" @click.stop="openDetail(item)">{{ item.name }}</button>
          <Badge variant="secondary" class="cn:rounded-md cn:px-1.5 cn:text-[11px]">{{ protocol(item) }}</Badge>
          <span class="pm-latency" :class="'text-' + statusColor(item.status)">
            {{ item.status === 'up' && item.last?.ok ? ms(item.last.latency_ms) : statusName(item.status) }}
          </span>
        </header>
        <div class="pm-meta pm-endpoint"><bdi dir="ltr" :title="endpoint(item)">{{ endpoint(item) }}</bdi><span>{{ every(item.interval) }}</span></div>
        <div class="pm-meta pm-source">
          <span v-if="item.node_inbound_id">{{ nodeSource(item) }}</span>
          <span v-if="item.type === 'socks5' && item.last?.connect_ms != null">{{ $t('topo.tcp') }} {{ item.last.connect_ms }} ms</span>
          <router-link v-if="item.server_id && !remote" @click.stop :to="'/agents/' + item.server_id">{{ checkedBy(item) }}</router-link>
          <span v-else>{{ checkedBy(item) }}</span>
        </div>
        <div class="pm-meta pm-target"><v-icon icon="mdi-crosshairs-gps" size="14" :title="$t('routes.ipPoint')"/> <bdi>{{ ipCheckHost(item.target) || $t('routes.custom') }}</bdi></div>
        <div class="pm-strip">
          <span v-for="(point, index) in strips.get(item.id)" :key="index" :class="point ? (point.stage === 'server' ? 'missed' : point.ok ? 'ok' : 'fail') : ''"
            :style="point && point.ok ? { height: point.height } : undefined" :title="pointTitle(point)" />
        </div>
        <footer>
          <span v-if="item.checks">{{ $t('proxyMonitor.uptime24h') }} {{ item.uptime.toFixed(1) }}%</span>
          <span v-if="item.avg_latency > 0">{{ $t('proxyMonitor.avg') }} {{ Math.round(item.avg_latency) }} ms</span>
          <span v-if="item.last?.exit_ip" class="pm-exit" dir="ltr"><RegionFlag :region="item.last.country" decorative /> {{ regionName(item.last.country, $i18n.locale) }} {{ item.last.exit_ip }}</span>
        </footer>
        <div v-if="item.status==='stale'" class="pm-reason text-warning">{{ $t('fleet.signals.staleHelp') }}</div>
        <div v-else-if="item.last && !item.last.ok && item.status !== 'paused'" class="pm-reason" :class="'text-' + statusColor(item.status)">
          {{ reason(item.last) }}
        </div>
        <div class="pm-card-actions" @click.stop>
          <time class="pm-last" :title="item.last?.time ? dateTime(item.last.time) : ''">
            {{ $t('review.lastProbe') }} · {{ item.last?.time ? shortTime(item.last.time) : '—' }}
          </time>
          <Button v-if="canCheck" variant="ghost" size="icon-sm" :disabled="!!checking || batch.active"
            :aria-label="$t('proxyMonitor.checkNow')+' '+item.name" :aria-busy="checking===item.id" :title="$t('proxyMonitor.checkNow')" @click="checkNow(item)">
            <Icons.RefreshCw v-if="checking===item.id" class="cn:motion-safe:animate-spin"/><Icons.CirclePlay v-else/>
          </Button>
          <Button v-if="!remote" variant="ghost" size="icon-sm" :disabled="!!checking || batch.active"
            :aria-label="$t('actions.edit')+' '+item.name" :title="$t('actions.edit')" @click="openEditor(item)"><Icons.Pencil/></Button>
          <Button v-if="!remote" variant="ghost" size="icon-sm" class="cn:hover:text-destructive cn:focus-visible:text-destructive" :disabled="!!checking || batch.active"
            :aria-label="$t('actions.del')+' '+item.name" :title="$t('actions.del')" @click="remove(item)"><Icons.Trash2/></Button>
        </div>
      </Card>
    </div>
    <v-pagination v-if="pages > 1" v-model="page" :length="pages" density="compact" :total-visible="$vuetify.display.width < 480 ? 3 : 5"
      @update:model-value="controls?.focus({preventScroll:true}); controls?.scrollIntoView({block:'start'})"/>

    <v-dialog v-if="!remote" v-model="editor.visible" :persistent="editor.saving" max-width="600" scrollable>
      <v-card tag="form" autocomplete="off" @submit.prevent>
        <v-card-title>{{ editor.form.id ? $t('proxyMonitor.edit') : $t('proxyMonitor.add') }}</v-card-title>
        <v-card-text class="pm-editor" :inert="editor.saving">
          <v-btn-toggle v-model="editor.kind" mandatory density="compact" color="primary" variant="outlined" class="mb-4 pm-kind">
            <v-btn value="proxy" prepend-icon="mdi-swap-horizontal">{{ $t('proxyMonitor.kind.proxy') }}</v-btn>
            <v-btn value="link" prepend-icon="mdi-link-variant">{{ $t('proxyMonitor.kind.link') }}</v-btn>
            <v-btn value="inbound" prepend-icon="mdi-server-network">{{ $t('proxyMonitor.kind.inbound') }}</v-btn>
          </v-btn-toggle>
          <template v-if="editor.kind === 'link'">
            <v-textarea v-model="editor.nodeLink" autocomplete="off" spellcheck="false" :label="$t('proxyMonitor.nodeLink')" :hint="$t('proxyMonitor.nodeLinkHint')" persistent-hint
              :placeholder="editor.original?.type==='node' && !editor.original.node_inbound_id ? $t('proxyMonitor.keepLink') : 'vless://… / vmess://… / hy2://…'" persistent-placeholder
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
            <v-text-field v-model="editor.form.link" autocomplete="off" :label="$t('proxyMonitor.link')" :hint="$t('proxyMonitor.linkHint')" persistent-hint
              placeholder="socks5://user:pass@203.0.113.5:1080" class="mb-3" />
          </template>
          <v-text-field v-model="editor.form.name" maxlength="80" :label="$t('proxyMonitor.name')" />
          <template v-if="editor.kind === 'proxy' && !editor.form.link.trim()">
            <v-btn-toggle v-model="editor.form.type" mandatory density="compact" color="primary" variant="outlined" class="mb-4">
              <v-btn value="socks5">SOCKS5</v-btn>
              <v-btn value="http">HTTP</v-btn>
            </v-btn-toggle>
            <v-row dense>
              <v-col cols="8"><v-text-field v-model="editor.form.host" :label="$t('proxyMonitor.host')" dir="ltr" /></v-col>
              <v-col cols="4"><v-text-field v-model.number="editor.form.port" type="number" min="1" max="65535" :label="$t('proxyMonitor.port')" dir="ltr" /></v-col>
            </v-row>
            <v-row dense>
              <v-col cols="6"><v-text-field v-model="editor.form.username" :label="$t('proxyMonitor.username')" autocomplete="off" /></v-col>
              <v-col cols="6">
                <v-text-field v-model="editor.password" type="password" :disabled="editor.forget" :label="$t('proxyMonitor.password')" autocomplete="new-password"
                  :placeholder="canKeepPassword && !editor.forget ? $t('proxyMonitor.keepPassword') : ''" persistent-placeholder />
              </v-col>
            </v-row>
            <v-checkbox v-if="editor.original?.has_password" v-model="editor.forget" color="primary" :label="$t('fleet.signals.forget')" density="compact" hide-details @update:model-value="editor.password=''"/>
          </template>
          <div v-if="inputWarning" role="status" class="text-warning text-body-2 mb-3">{{inputWarning}}</div>
          <v-select v-model="editor.form.server_id" :items="serverOptions" item-title="title" item-value="value"
            :label="$t('proxyMonitor.checkedBy')" :hint="$t('proxyMonitor.checkedByHint')" persistent-hint class="mb-3" />
          <v-switch v-model="editor.form.enabled" :label="$t('proxyMonitor.enabled')" color="primary" hide-details />
          <AdvancedOptions v-model="editor.advanced" :invalid="invalidTarget" :hint="every(editor.form.interval)+' · '+(ipCheckHost(editor.form.target)||$t('routes.custom'))">
            <v-select v-model="editor.form.interval" :items="intervalOptions" item-title="title" item-value="value" :label="$t('proxyMonitor.interval')" />
            <IpCheckTarget v-model="editor.form.target" custom />
            <div v-if="invalidTarget" class="text-error text-body-2" role="alert">{{ $t('fleet.signals.invalidTarget') }}</div>
          </AdvancedOptions>
          <v-alert v-if="editor.error" type="error" variant="tonal" density="compact" class="mt-3">{{ editor.error }}</v-alert>
          <v-alert v-if="editor.result" :type="editor.result.ok ? 'success' : 'error'" variant="tonal" density="compact" class="mt-3">
            <div v-if="!editor.result.ok">{{ reason(editor.result) }}</div>
            <div v-if="editor.result.ok || editor.result.connect_ms">{{ resultLine(editor.result) }}</div>
          </v-alert>
        </v-card-text>
        <v-card-actions>
          <v-btn variant="tonal" :disabled="!canSubmit" :loading="editor.testing" @click="test">{{ $t('proxyMonitor.test') }}</v-btn>
          <v-spacer />
          <v-btn variant="text" :disabled="editor.saving" @click="editor.visible = false">{{ $t('actions.close') }}</v-btn>
          <v-btn color="primary" variant="tonal" :disabled="!canSubmit" :loading="editor.saving" @click="save">{{ $t('actions.save') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="detail.visible" max-width="760" scrollable>
      <v-card v-if="detail.item" class="pm-detail">
        <v-card-title class="d-flex align-center ga-2">
          <span class="pm-dot" :class="'pm-dot--' + detail.item.status" />
          <span class="text-truncate">{{ detail.item.name }}</span>
        </v-card-title>
        <v-card-subtitle dir="auto">{{ endpoint(detail.item) }} · {{ checkedBy(detail.item) }}</v-card-subtitle>
        <v-card-text>
          <div class="pm-meta">{{ $t('routes.ipPoint') }} · <bdi>{{ ipCheckHost(detail.item.target) || $t('routes.custom') }}</bdi></div>
          <div class="pm-ranges">
            <v-chip-group v-model="detail.range" mandatory selected-class="text-primary" @update:model-value="loadDetail()">
            <v-chip v-for="range in ranges" :key="range.value" :value="range.value" size="small" variant="outlined">{{ range.title }}</v-chip>
            </v-chip-group>
            <v-btn :disabled="!history.checks || detail.loading" size="small" variant="text" :prepend-icon="remote?'mdi-content-copy':'mdi-download-outline'" @click="exportHistory">{{ remote ? (detail.copied?'已复制':'复制 CSV') : $t('fleet.signals.export') }}</v-btn>
          </div>
          <v-alert v-if="detail.error" type="error" variant="tonal" density="compact">
            {{detail.error}} <v-btn variant="text" size="small" @click="loadDetail()">{{ $t('actions.update') }}</v-btn>
          </v-alert>
          <v-progress-linear v-if="detail.loading" indeterminate class="my-2" />
          <template v-if="detail.data">
            <div class="pm-summary pm-summary--detail">
              <div><span>{{ $t('proxyMonitor.availability') }}</span><strong>{{ percent(history.uptime) }}</strong></div>
              <div><span>{{ $t('fleet.signals.failedChecks') }} / {{ $t('proxyMonitor.checks') }}</span><strong :class="{'text-error':history.failures}">{{ history.failures }} / {{ history.checks }}</strong></div>
              <div><span>{{ $t('fleet.signals.mean') }}</span><strong>{{ ms(history.mean) }}</strong></div>
              <div><span>{{ $t('fleet.signals.peak') }}</span><strong>{{ ms(history.peak) }}</strong></div>
            </div>
            <div v-if="history.checks" class="pm-chart">
              <SvgLineChart :data="chart" :options="chartOptions"/>
            </div>
            <div v-else class="text-medium-emphasis text-center pa-4">{{ $t('fleet.signals.noData') }}</div>
            <div class="pm-chart-notes">
              <span v-if="history.failures" class="text-error"><v-icon icon="mdi-square" size="13"/> {{ $t('proxyMonitor.failures') }}</span>
              {{ $t('fleet.signals.coverage') }}
            </div>
            <div v-if="detail.item.last" class="pm-latest">
              <time>{{ $t('review.lastProbe') }} · {{dateTime(detail.item.last.time)}}</time>
              <div v-if="!detail.item.last.ok" :class="'text-'+statusColor(detail.item.status)">{{ reason(detail.item.last) }}</div>
              {{ resultLine(detail.item.last) }}
            </div>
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
          <v-btn v-if="canCheck" variant="tonal" :disabled="!!checking || batch.active" :loading="checking === detail.item.id" @click="checkNow(detail.item)">{{ $t('proxyMonitor.checkNow') }}</v-btn>
          <v-spacer />
          <v-btn variant="text" @click="detail.visible = false">{{ $t('actions.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </section>
</template>

<script lang="ts" setup>
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { Icons } from '@/components/ui/icons'
import PanelSearch from '@/components/PanelSearch.vue'
import IpCheckTarget from '@/components/IpCheckTarget.vue'
import { useMonitorPage } from '@/utils/monitorPage'
import RegionFlag from '@/components/RegionFlag.vue'
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import SvgLineChart from '@/components/dashboard/SvgLineChart.vue'
import { checkCsv, checkHistory, checkSummary, compareMetric, monitorLatency, type CheckDetail, type RemoteChecks } from '@/utils/proxyPanel'
import { i18n } from '@/locales'
import {copyText} from '@/utils/clipboard'
import {getProxyChecks} from '@/utils/inboundChecks'
import { hostPort } from '@/utils/listTable'
import { downloadBlob, fetchBackendObject } from '@/utils/backend'

import { ipCheckHost, ipCheckTargets, monitorStatus, regionName, type Monitor, type Probe } from '@/utils/monitor'

const props=defineProps<{remote?:RemoteChecks}>()
defineEmits<{all:[]}>()
const canCheck=computed(()=>!props.remote || !!props.remote.recheck)

const t = (key: string, values?: Record<string, unknown>) => i18n.global.t(key, values ?? {})

const route = useRoute()
const server = computed(() => props.remote ? props.remote.server : Number(route.query.server) || 0)
const inbound = computed(() => Number(route.query.inbound) || 0)
const source = computed(() => Number(route.query.source) || 0)
const allItems = ref<Monitor[]>([])
const sampledAt=ref(Date.now()/1000)
const items = computed(() => {
  const rows=allItems.value.filter(item=>{
    if(props.remote)return props.remote.server==null || item.server_id===props.remote.server
    if(inbound.value)return item.node_inbound_id===inbound.value && (item.node_server_id??0)===source.value
    return !server.value || item.server_id===server.value || (route.query.scope!=='probe' && item.node_server_id===server.value)
  })
  return rows.map(item=>{
    const status=monitorStatus(item,sampledAt.value)
    return status===item.status?item:{...item,status}
  })
})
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
  visible: false, kind: 'proxy' as 'proxy' | 'link' | 'inbound', form: emptyForm(), password: '', nodeLink:'', original:null as Monitor|null, forget:false, advanced:false,
  testing: false, saving: false, error: '', result: null as Probe | null,
  inbounds: [] as { id: number, tag: string, type: string, port: number }[], loadingInbounds: false, inboundError: '',
})
const detail = reactive({ visible: false, item: null as Monitor | null, data:null as CheckDetail|null, copied:false, range: 86400, loading: false, at: 0, error:'' })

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

let reading:AbortController | undefined
let disposed=false
const load=async(force=false)=>{
  if(disposed || (reading && !force))return
  reading?.abort()
  const request=reading=new AbortController()
  refreshing.value=true
  try {
    const data=props.remote?await props.remote.list():await getProxyChecks(request.signal)
    if(request.signal.aborted)return
    allItems.value=data
    errorMessage.value=''
  }catch(error:any){
    if(!request.signal.aborted)errorMessage.value=error?.message||t('failed')
  }finally{
    if(request===reading){
      sampledAt.value=Date.now()/1000
      loading.value=refreshing.value=false
      reading=undefined
    }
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

const statusOrder=['down','unknown','stale','pending','up','paused']
const statusName=(k:string)=>t(k==='all'||k==='stale'?'fleet.signals.'+k:'proxyMonitor.status.'+k)
const statusColor = (status:string) => ({up:'success',down:'error',unknown:'warning',stale:'warning'} as Record<string,string>)[status] || 'medium-emphasis'
const percent=(value?:number)=>value==null?'—':value.toFixed(2)+'%'
const ms=(value?:number)=>value==null?'—':Math.round(value)+' ms'
const statusFilter=ref('all')
const search=ref('')
const searchField=ref<{focus:()=>void}>()
const order=ref('default')
const orders=computed(()=>['default','health','delay','recent','name'].map(value=>({value,title:t('fleet.signals.'+value)})))
const endpoint=(item:Monitor)=>hostPort(item.host,item.port)
const candidates=computed(()=>{
  const q=search.value?.trim().toLowerCase()
  return q?items.value.filter(item=>[item.name,endpoint(item),protocol(item),item.protocol,item.server_name,item.node_server_name,
    checkedBy(item),ipCheckHost(item.target),item.last?.exit_ip,item.last?.country].join(' ').toLowerCase().includes(q)):items.value
})
const problemStates=['down','stale','unknown']
const groupStatus=computed(()=>problemStates.includes(statusFilter.value)?'issues':statusFilter.value)
const narrowed=computed(()=>statusFilter.value!=='all' || !!search.value?.trim())
const counts=computed(()=>{
  const result:Record<string,number>={all:candidates.value.length,issues:0,up:0,down:0,stale:0,unknown:0,pending:0,paused:0}
  for(const item of candidates.value) {
    result[item.status]++
    if(problemStates.includes(item.status))result.issues++
  }
  return result
})
const statuses=computed(()=>['all','up','issues','pending','paused'].filter(key=>
  ['all','up','issues'].includes(key) || counts.value[key] || groupStatus.value===key))
const filteredItems=computed(()=>{
  const selected=candidates.value.filter(item=>statusFilter.value==='all'||(statusFilter.value==='issues'
    ? problemStates.includes(item.status) : item.status===statusFilter.value))
  switch(order.value){
    case 'health': return selected.sort((a,b)=>statusOrder.indexOf(a.status)-statusOrder.indexOf(b.status))
    case 'delay': return selected.sort((a,b)=>compareMetric(monitorLatency(a),monitorLatency(b)))
    case 'recent': return selected.sort((a,b)=>compareMetric(a.last?.time,b.last?.time,true))
    case 'name': return selected.sort((a,b)=>a.name.localeCompare(b.name))
    default: return selected
  }
})
const controls=ref<HTMLElement>()
const { page, pages, pageItems, range } = useMonitorPage(filteredItems,[search,statusFilter,order,server,inbound,source,()=>route.query.scope])
const summary=computed(()=>checkSummary(filteredItems.value))
function clearFilters(){statusFilter.value='all'; search.value=''}
const batch=reactive({active:false,stop:false,done:0,total:0,bad:0,errors:0,result:''})
const retryIds=computed(()=>filteredItems.value.filter(m=>m.enabled && problemStates.includes(m.status)).map(m=>m.id))
watch([server,inbound,source,()=>route.query.scope,()=>route.query.status],()=>{
  batch.stop=true
  batch.result=''
  clearFilters()
  const status=String(route.query.status)
  if(statusOrder.includes(status))statusFilter.value=status
},{immediate:true})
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
const dateTime = (seconds: number) => seconds ? new Date(seconds * 1000).toLocaleString() : ''

const shortTime = (seconds:number) => {
  const time = new Date(seconds * 1000)
  return time.toDateString() === new Date().toDateString() ? time.toLocaleTimeString() : dateTime(seconds)
}
const strips=computed(()=>new Map(pageItems.value.map(item=>{
  const all=item.recent||[]
  const peak=Math.max(1,...all.map(p=>p.ok?p.latency_ms:0))
  const points=all.map(p=>({...p,height:`${25+75*p.latency_ms/peak}%`}))
  return [item.id,[...Array<null>(Math.max(0,30-all.length)).fill(null),...points]]
})))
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
    ? { id: item.id, name: item.name, link: '', type: item.type==='node'?'socks5':item.type, host: item.type==='node'?'':item.host, port: item.type==='node'?1080:item.port, username: item.username,
      target: item.target || ipCheckTargets[0], server_id: item.server_id, interval: item.interval, enabled: item.enabled,
      node_server_id: item.node_server_id || 0, node_inbound_id: item.node_inbound_id || null }
    : { ...emptyForm(), server_id:route.query.scope==='probe'?server.value||0:0 }
  editor.kind = item?.type === 'node' ? (item.node_inbound_id ? 'inbound' : 'link') : kind
  if (!item && inbound.value > 0) {
    editor.kind = 'inbound'
    editor.form.node_server_id = source.value
    editor.form.node_inbound_id = inbound.value
  }
  editor.password = ''
  editor.forget=editor.advanced=false
  editor.nodeLink=''
  editor.original=item||null
  resetTest()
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

const canKeepPassword=computed(()=>{
  const item=editor.original, f=editor.form
  return item?.has_password && item.host===f.host.trim() && item.port===f.port && item.username===f.username &&
    item.type===f.type && item.server_id===f.server_id
})
const inputWarning=computed(()=>{
  const f=editor.form
  if(editor.kind==='inbound')return editor.inboundError
  if(editor.kind==='link')return !editor.nodeLink.trim() && editor.original && (editor.original.type!=='node' || editor.original.node_inbound_id) ? t('fleet.signals.anotherLink'):''
  if(f.link.trim())return ''
  if((f.host && /[\s/?#@]/.test(f.host.trim())) || !Number.isInteger(f.port) || f.port<1 || f.port>65535)return t('fleet.signals.invalidProxy')
  if(editor.original?.has_password && !canKeepPassword.value && !editor.password && !editor.forget)return t('fleet.signals.changedHost')
  return ''
})
const invalidTarget=computed(()=>{
  const target=editor.form.target.trim()
  if(!target)return false
  try {
    const u=new URL(target)
    return !/^https?:\/\//i.test(target)||!u.hostname||!!(u.username||u.password)||new TextEncoder().encode(target).length>2048
  }catch{return true}
})
const canSubmit=computed(()=>{
  if(editor.testing||editor.saving||invalidTarget.value||inputWarning.value)return false
  if(editor.kind==='link')return !!editor.nodeLink.trim() || (editor.original?.type==='node'&&!editor.original.node_inbound_id)
  if(editor.kind==='inbound')return !editor.loadingInbounds && !!editor.form.node_inbound_id
  return !!(editor.form.link.trim()||editor.form.host.trim())
})

// Never send stale credentials from a different input method.

const payload = () => {
  const common = {
    id: editor.form.id, name: editor.form.name, target: editor.form.target, server_id: editor.form.server_id,
    interval: editor.form.interval, enabled: editor.form.enabled,
  }
  if (editor.kind === 'inbound') {
    return { ...common, type: 'node', node_server_id: editor.form.node_server_id, node_inbound_id: editor.form.node_inbound_id || 0 }
  }
  if (editor.kind === 'link') return { ...common, type: 'node', link: editor.nodeLink.trim() }
  if (editor.form.link.trim()) return {...common, link:editor.form.link.trim(),type:editor.form.type}
  return {
    ...common, type:editor.form.type,
    host: editor.form.host, port: Number(editor.form.port) || 0, username: editor.form.username,
    password:editor.forget?'':editor.password || (canKeepPassword.value?null:''),
  }
}

let testRequest:AbortController|undefined
function resetTest(){
  testRequest?.abort()
  testRequest=undefined
  editor.testing=false
  editor.result=null
  editor.error=''
}
watch([()=>editor.visible,()=>editor.kind,()=>editor.form,()=>editor.password,()=>editor.nodeLink,()=>editor.forget],resetTest,{deep:true})
const test=async()=>{
  if(!canSubmit.value)return
  resetTest()
  const request=testRequest=new AbortController()
  editor.testing=true
  try{
    const result=await fetchBackendObject<Probe>('api/proxy-monitors/test',{method:'POST',body:JSON.stringify(payload()),signal:request.signal})
    if(!request.signal.aborted)editor.result=result
  }catch(error:any){
    if(!request.signal.aborted)editor.error=error?.message||t('failed')
  }finally{
    if(testRequest===request){editor.testing=false;testRequest=undefined}
  }
}

const save = async () => {
  if(!canSubmit.value)return
  editor.saving = true
  editor.error = ''
  try {
    await fetchBackendObject('api/proxy-monitors', { method: 'POST', body: JSON.stringify(payload()) })
    editor.visible = false
    await load(true)
  } catch (error: any) {
    editor.error = error?.message || t('failed')
  } finally {
    editor.saving = false
  }
}

function probe(id:number){
  if(!props.remote)return fetchBackendObject<Probe>(`api/proxy-monitors/${id}/check`,{method:'POST',body:'{}'})
  if(!props.remote.recheck)throw Error('主控未启用代理复测')
  return props.remote.recheck(id)
}
async function checkNow(item:Monitor) {
  if(!canCheck.value || checking.value || batch.active)return
  checking.value=item.id
  batch.result=''
  try {
    await probe(item.id)
    await load(true)
    if(detail.visible && detail.item?.id===item.id)await loadDetail()
  }catch(error:any){
    if(detail.visible && detail.item?.id===item.id)detail.error=error?.message||t('failed')
    else errorMessage.value=error?.message||t('failed')
  }finally{checking.value=0}
}

// Snapshot this selection; never queue newly failing rows or start a second probe concurrently.
async function recheck(){
  if(!canCheck.value || checking.value || batch.active || !retryIds.value.length || errorMessage.value)return
  const ids=retryIds.value
  const originalRoute=route.fullPath
  Object.assign(batch,{active:true,stop:false,done:0,total:ids.length,bad:0,errors:0,result:''})
  try{
    for(const id of ids){
      if(batch.stop || disposed)break
      checking.value=id
      try {
        if(!(await probe(id)).ok)batch.bad++
      }catch{batch.errors++}
      batch.done++
    }
    await load(true)
    if(!disposed && detail.visible && detail.item && ids.slice(0,batch.done).includes(detail.item.id))await loadDetail()
    if(!disposed && route.fullPath===originalRoute)batch.result=t('fleet.signals.progress',batch)+' · '+t('fleet.signals.summary',{ok:batch.done-batch.bad-batch.errors,bad:batch.bad,errors:batch.errors})
  }finally{checking.value=0;batch.active=false}
}

const remove = async (item: Monitor) => {
  if (!confirm(t('proxyMonitor.deleteConfirm', { name: item.name }))) return
  try {
    await fetchBackendObject(`api/proxy-monitors/${item.id}/delete`, { method: 'POST', body: '{}' })
    await load(true)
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
watch(()=>detail.visible, visible=>{ if (!visible) detailRequest++ })
const loadDetail = async () => {
  if (!detail.item) return
  const request = ++detailRequest
  detail.loading = true
  detail.error=''
  detail.data = null
  try {
    detail.copied=false
    const data=props.remote ? await props.remote.detail(detail.item.id,detail.range) :
      await fetchBackendObject<CheckDetail>(`api/proxy-monitors/${detail.item.id}?range=${detail.range}`)
    if (request !== detailRequest) return
    detail.at=data.sampled_at||Date.now()/1000
    detail.data = data
    detail.item = {...data,status:monitorStatus(data,detail.at)}
  } catch (error: any) {
    if (request !== detailRequest) return
    detail.error = error?.message || t('failed')
  } finally {
    if (request === detailRequest) detail.loading = false
  }
}

const history=computed(()=>checkHistory(detail.data?.points||[],detail.data?.range||detail.range,detail.data?.interval||60,detail.at))
const chart=computed(()=>{
  const rows=history.value.rows
  const fmt=new Intl.DateTimeFormat(undefined,{
    ...(detail.range>86400?{month:'numeric',day:'numeric'} as const:{}),hour:'2-digit',minute:'2-digit',hourCycle:'h23',
    second:detail.range===3600 && (detail.data?.interval??60)<60 ? '2-digit':undefined,
  })
  return {
    labels:rows.map(row=>fmt.format(row.time*1000)),
    failures:rows.map(row=>row.failures),
    datasets:[
      {label:t('fleet.signals.mean'),data:rows.map(r=>r.latency),borderColor:'var(--ui-link)',fill:true,fade:true},
      {label:t('fleet.signals.peak'),data:rows.map(r=>r.peak),borderColor:'var(--violet)',borderDash:[4,3],borderWidth:1.5},
    ],
  }
})
function checkHint(i:number){
  const row=history.value.rows[i]
  return row?.checks?`${t('fleet.signals.failedChecks')} ${row.failures} / ${row.checks}`:t('fleet.signals.gap')
}
const chartOptions={
  scales:{y:{ticks:{callback:ms},suggestedMax:4}},
  plugins:{tooltip:{callbacks:{empty:checkHint,footer:(items:{dataIndex:number}[])=>checkHint(items[0].dataIndex)}}},
}
async function exportHistory(){
  if(!history.value.checks || !detail.data)return
  const csv=checkCsv(history.value)
  if(props.remote){
    try{await copyText(csv);detail.copied=true}catch{detail.error='复制失败，请检查剪贴板权限'}
    return
  }
  downloadBlob(new Blob([csv],{type:'text/csv;charset=utf-8'}),`proxy-${detail.data.id}-${detail.range/3600}h.csv`)
}

const handleVisibility = () => {
  sampledAt.value=Date.now()/1000
  if (!document.hidden && !checking.value && !batch.active) void load()
}
function shortcut(e:KeyboardEvent) {
  if(e.key!=='/' || e.ctrlKey || e.metaKey || e.altKey || e.isComposing || editor.visible || detail.visible || e.defaultPrevented ||
    (e.target as HTMLElement)?.closest?.('input,textarea,select,[contenteditable=true],.v-overlay') || !searchField.value)return
  e.preventDefault()
  searchField.value.focus()
}

onMounted(() => {
  void load()
  document.addEventListener('keydown',shortcut)
  timer = window.setInterval(handleVisibility,15000)
  document.addEventListener('visibilitychange', handleVisibility)
})
onBeforeUnmount(() => {
  disposed=true
  reading?.abort()
  testRequest?.abort()
  cancelInbounds()
  detailRequest++
  document.removeEventListener('keydown',shortcut)
  if (timer) window.clearInterval(timer)
  document.removeEventListener('visibilitychange', handleVisibility)
})
</script>

<style scoped>
.proxy-monitors { display:grid; grid-template-columns:minmax(0,1fr); gap:16px; font-variant-numeric:tabular-nums; container-type:inline-size; }
.remote-monitor .pm-header {display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
.remote-monitor .pm-header h1 {display:flex;align-items:center;gap:10px;line-height:1.2;font-size:1.45rem;margin:0}
.remote-monitor .heading-icon {color:var(--ui-link);font-size:24px}
.remote-monitor .pm-actions {flex-wrap:wrap}
.pm-header > div:first-child { display:flex; gap:4px; align-items:center; }
.pm-actions { display: flex; align-items: center; gap: 10px; }
.pm-overview { display:flex; align-items:center; gap:12px clamp(18px,4vw,70px); flex-wrap:wrap; padding:19px 24px; }
.pm-context { display:flex;align-items:center;gap:12px;justify-content:space-between;color:var(--ui-secondary);margin-block:-5px;flex-wrap:wrap;font-size:.83rem }
.pm-context button{display:flex;align-items:center;gap:4px;color:var(--ui-link);min-height:30px}
.pm-controls .telemetry-filters {padding:3px;gap:2px;background:var(--ui-control);border-radius:var(--ui-radius-control)}
.pm-controls .telemetry-filters button {border-radius:calc(var(--ui-radius-control) - 2px);min-height:34px}
.pm-controls .telemetry-filters [aria-pressed=true]{background:var(--ui-surface);box-shadow:var(--ui-segment-shadow)}
.pm-controls .telemetry-filters [data-state=issues] {--tone:rgb(var(--v-theme-warning))}
.pm-breakdown {padding:5px 8px;border-inline-start:2px solid rgb(var(--v-theme-warning));background:var(--ui-surface);border-radius:var(--ui-radius-control)}
.pm-no-match {display:flex;gap:12px;flex-wrap:wrap;align-items:center;justify-content:center;background:var(--ui-surface);border-radius:var(--ui-radius-card);padding:32px 16px;color:var(--ui-secondary)}
.pm-overview .pm-health { display:flex; gap:15px; align-items:center; }
.pm-health svg { width:74px; stroke:var(--ui-link); fill:none; flex:none; }
.pm-overview span:not(.v-btn__content) { display:block; color:var(--ui-secondary); font-size:.8rem; }
.pm-overview strong { display:block; font-size:clamp(1.32rem,2vw,1.84rem); line-height:1.32; font-weight:590; letter-spacing:-.035em; }
.pm-retry { margin-inline-start:auto; }
.pm-scope {display:flex;gap:12px;align-items:center;flex-wrap:wrap;color:var(--ui-secondary);font-size:.85rem;overflow-wrap:anywhere}
.pm-controls { scroll-margin-block-start:78px; display:flex; flex-wrap:wrap; align-items:center; gap:8px; }
.pm-search,.pm-order { min-width:0; }
.pm-search { flex:3 1 206px; max-width:315px; }
.pm-order { flex:1 1 164px; max-width:190px; }
.pm-summary { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; }
.pm-summary > div { padding: 12px 14px; border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); border-radius: 8px; background: rgb(var(--v-theme-surface)); }
.pm-summary span { display: block; font-size: .78rem; color: rgba(var(--v-theme-on-surface), .6); }
.pm-summary strong { font-size: 1.3rem; }
.pm-summary--detail { margin: 8px 0 12px; }
.pm-summary--detail > div { padding: 8px 10px; }
.pm-summary--detail strong { font-size: 1.05rem; }
.pm-empty p{margin:0 0 14px;font-size:.91rem;color:var(--ui-secondary);line-height:1.6}
.pm-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(318px,100%), 1fr)); gap: 12px; }
.pm-card {position:relative;min-width:0;gap:0;padding:16px 17px 8px;box-shadow:var(--ui-shadow);cursor:pointer;transition:border-color var(--ui-duration) var(--ui-ease)}
.pm-card[data-state=down] {border-color:rgba(var(--v-theme-error),.48)}
.pm-card:is([data-state=stale],[data-state=unknown]) {border-color:rgba(var(--v-theme-warning),.35)}
.pm-card[data-state=up] .pm-dot { box-shadow:0 0 0 4px rgba(var(--v-theme-success),.085); }
.pm-card[data-state=paused] .pm-strip,.pm-card[data-state=stale] .pm-strip { opacity:.55; }
.pm-card .pm-target { display:flex; gap:4px; align-items:center; }
.pm-card:hover { border-color: rgba(var(--v-theme-primary), .5); }
.pm-card > header { display: flex; align-items: center; gap: 8px; }
.pm-card:focus-within {border-color:var(--ui-link)}
.pm-name { text-align:start; font-weight:600; flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pm-latency { font-weight: 600; font-size: .9rem; white-space: nowrap; }
.pm-dot { width: 10px; height: 10px; border-radius: 50%; flex: none; background: rgba(var(--v-theme-on-surface), .3); }
.pm-dot--up { background: rgb(var(--v-theme-success)); }
.pm-dot--down { background: rgb(var(--v-theme-error)); }
.pm-dot--unknown,.pm-dot--stale { background: rgb(var(--v-theme-warning)); }
.pm-meta { margin-top: 5px; font-size: .8rem; color:var(--ui-secondary); overflow-wrap: anywhere; }
.pm-endpoint bdi {min-width:0;max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.pm-meta bdi,.pm-meta a {max-width:100%}
.pm-card-actions .pm-last {min-width:0; overflow-wrap:anywhere}
.pm-meta a { display: inline-block; }
.pm-strip { display: flex; align-items: flex-end; gap: 2px; height: 28px; margin: 10px 0 8px; }
.pm-strip span { flex: 1; height: 100%; border-radius: 2px; background: rgba(var(--v-theme-on-surface), .08); }
.pm-strip span.ok { background:linear-gradient(var(--mint),color-mix(in srgb,var(--mint) 53%,transparent)); }
.pm-strip span.missed { background: rgb(var(--v-theme-warning)); }
.pm-strip span.fail { background: rgb(var(--v-theme-error)); }
.pm-card footer { display: flex; flex-wrap: wrap; gap: 4px 12px; font-size: .78rem; color: rgba(var(--v-theme-on-surface), .62); }
.pm-reason {margin:-5px 0 10px; font-size: .78rem; overflow-wrap: anywhere; }
.pm-card-actions { display:flex; align-items:center; gap:3px; margin-top:auto; padding-top:6px; border-top:1px solid var(--ui-separator);color:var(--ui-secondary); }
.pm-last { margin-inline-end:auto; font-size:.75rem; color:rgba(var(--v-theme-on-surface),.68); }
.pm-endpoint, .pm-source { display:flex; flex-wrap:wrap; justify-content:space-between; gap:2px 6px; }
.pm-endpoint { margin-top:7px; }
.pm-source a { color:var(--ui-link); }
.pm-card .pm-strip { height:27px; margin:13px 0 9px; }
.pm-card footer {justify-content:space-between;padding-bottom:10px}
.pm-card footer span { overflow-wrap:anywhere; }
.pm-card footer .pm-exit { color:var(--ui-label); }
.pm-editor :deep(.v-messages__message) { line-height: 1.5; overflow-wrap: anywhere; }
.pm-kind { display:flex; flex-wrap:wrap; height:auto !important; gap:4px; }
.pm-kind .v-btn { min-height:36px; flex:1 1 auto; }
.pm-chart { height:200px; margin:4px 0 8px; }
.pm-ranges { display:flex; align-items:center; flex-wrap:wrap; gap:4px; justify-content:space-between; }
.pm-ranges .v-chip-group { flex:0 1 auto; min-width:0; }
.pm-chart-notes,.pm-latest time { font-size:.77rem; color:var(--ui-secondary); }
.pm-chart-notes span { margin-inline-end:8px; }
.pm-latest { padding:10px 0; margin-top:12px; border-block:1px solid var(--ui-separator); font-size:.84rem; overflow-wrap:anywhere; }
.pm-latest time { display:block; margin-bottom:3px; }
.pm-missed summary { cursor: pointer; }
.pm-row span { min-width: 0; overflow-wrap: anywhere; }
.pm-row { display: flex; flex-wrap:wrap; justify-content: space-between; gap: 12px; padding: 6px 0; border-bottom: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); }
.pm-row small { color: rgba(var(--v-theme-on-surface), .6); white-space: nowrap; }
h3 { margin: 14px 0 4px; font-size: .95rem; }
@container(max-width:880px){
  .pm-overview {gap:14px; justify-content:space-between; padding:16px;}
  .pm-retry {margin:0}
  .pm-controls .telemetry-filters {flex:1 0 100%}
  .pm-controls .v-spacer {display:none}
  .pm-search {max-width:none}
}
@container(max-width:655px){
  .pm-overview {display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:12px 6px}
  .pm-overview .pm-health {gap:9px; min-width:0;}
  .pm-health svg {width:54px}
  .pm-retry {grid-row:1;grid-column:2;justify-self:end;}
  .pm-retry [data-slot=button] {min-width:0;max-width:100%;height:auto;min-height:38px;white-space:normal;padding-inline:8px;font-size:.8rem;}
  .pm-retry button svg {display:none}
  .pm-overview .pm-health {grid-column:1; grid-row:1;}
  .pm-search {flex-basis:140px}
  .pm-order :deep(.v-field__input){font-size:.82rem}
  .pm-order {flex-basis:130px}
  .pm-controls .telemetry-filters {gap:2px}
  .pm-controls .telemetry-filters button {padding:5px 7px;gap:5px;flex:auto;min-height:39px}
  .pm-breakdown button {flex:auto;font-size:.8rem}
  .pm-retry {min-width:0}
  .pm-retry button {overflow-wrap:anywhere}
}
@container(max-width:365px){
  .pm-overview {padding:12px}
  .pm-order :deep(.v-field__prepend-inner) {display:none}
  .pm-health svg {display:none}
  .pm-retry {max-width:100%}
}
@container(max-width:16rem){
  .pm-overview {grid-template-columns:minmax(0,1fr);overflow-wrap:anywhere}
  .pm-retry {grid-area:auto;justify-self:stretch}
  .pm-controls .pm-search,.pm-controls .pm-order {flex-basis:100%;max-width:none}
  .pm-context,.pm-card-actions {flex-wrap:wrap}
}
@media (max-width: 600px) {
  .proxy-monitors { gap:12px; }
  .pm-detail .pm-summary.pm-summary--detail strong { font-size:1.1rem; overflow-wrap:anywhere; }
  .pm-header { gap:4px; flex-wrap:wrap; }
  .pm-actions { gap:6px; margin-inline-start:auto; }
  .pm-header h1 .heading-icon { display:none }
  .pm-header h1 { font-size:1.25rem }
  .pm-header>div:first-child {gap:0}
  .pm-header [data-slot=button],.pm-card-actions [data-slot=button] {min-height:40px;min-width:40px}
  .pm-order :deep(.v-select__selection-text) { overflow:hidden; text-overflow:ellipsis; white-space:nowrap }
  .pm-actions [data-slot=button]:not([data-size=icon]) {padding-inline:10px}
  .pm-actions [data-slot=button]:not([data-size=icon]) svg {display:none}
  .pm-grid { grid-template-columns:minmax(0,1fr); }
  .pm-card { padding-inline:13px; }
  .pm-exit { flex-basis:100%; }
  .pm-summary { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
