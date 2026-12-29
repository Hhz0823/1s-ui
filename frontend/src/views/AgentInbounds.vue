<template>
  <EntryQr v-if="createdLinks.length" :items="createdLinks" @close="createdLinks=[]" />
  <v-dialog v-model="quickAdd.visible" width="min(760px, calc(100vw - 24px))" scrollable>
    <v-card class="remote-quick-dialog">
      <v-card-title class="justify-center text-center">{{ $t('pages.quickAddNode') }}</v-card-title>
      <v-divider />
      <v-card-text>
        <v-row>
          <v-col v-if="quickAddPartial.error || quickAddPartial.created.length" cols="12">
            <v-alert type="warning" variant="tonal" density="compact">
              <div v-if="quickAddPartial.created.length" class="font-weight-medium">
                {{ $t('agent.remoteQuickAddCreated', { count: quickAddPartial.created.length }) }}
              </div>
              <div v-if="quickAddPartial.error" class="mt-1">{{ quickAddPartial.error }}</div>
              <div v-if="quickAddPartial.created.length" class="d-flex flex-wrap ga-1 mt-2">
                <v-chip v-for="item in quickAddPartial.created" :key="item.id || item.tag" size="x-small" label variant="tonal">
                  {{ item.tag }}:{{ item.port }}
                </v-chip>
              </div>
              <div v-if="toRemoteQrItems(quickAddPartial.created).length" class="mt-2">
                <v-btn size="x-small" variant="tonal" color="primary" prepend-icon="mdi-qrcode" @click="createdLinks = toRemoteQrItems(quickAddPartial.created)">
                  {{ $t('topo.nodeQr') }}
                </v-btn>
              </div>
            </v-alert>
          </v-col>
          <v-col cols="6" class="inbound-selector">
            <v-select v-model="quickAdd.protocol" :label="$t('pages.selectProtocol')" :items="protocolOptions" hide-details />
          </v-col>
          <v-col cols="6" class="inbound-selector">
            <v-select v-model="quickAdd.core_type" :label="$t('nodeCore.core')" :items="coreOptions" :disabled="coreOptions.length < 2" hide-details />
          </v-col>
          <v-col v-if="unavailableDefault" cols="12"><v-alert type="warning" variant="tonal" density="compact">{{ $t('nodeCore.fallback') }}</v-alert></v-col>
          <v-col cols="12" sm="6">
            <v-text-field v-model="quickAdd.tag" :label="$t('objects.tag')" hide-details>
              <template #append-inner>
                <v-btn icon="mdi-refresh" size="x-small" variant="text" :title="$t('actions.update')" @click="regenerateQuickAdd" />
              </template>
            </v-text-field>
          </v-col>
          <v-col cols="6" sm="3">
            <v-text-field v-model.number="quickAdd.count" :readonly="quickAddPartial.remaining > 0" :label="$t('pages.quickAddCount')"  type="number" min="1" max="100"  hide-details />
          </v-col>
          <v-col cols="6" sm="3">
            <v-text-field v-model.number="quickAdd.port" :label="$t('in.port')" type="number" min="1" max="65535" hide-details>
              <template #append-inner>
                <v-btn icon="mdi-refresh" size="x-small" variant="text" :title="$t('actions.update')" @click="quickAdd.port = RandomUtil.randomIntRange(10000, 60000)" />
              </template>
            </v-text-field>
          </v-col>
          <v-col v-if="Number(quickAdd.count)>1" cols="12" class="pt-0 text-body-small text-medium-emphasis">{{ $t('pages.quickAddCountHint') }}</v-col>
          <v-col v-if="quickAdd.protocol === 'shadowsocks'" cols="12">
            <v-select v-model="quickAdd.method" :label="$t('in.ssMethod')" :items="shadowsocksMethods" hide-details />
          </v-col>
          <v-col v-if="quickAdd.protocol === 'hysteria2'" cols="12">
            <v-alert v-if="quickAdd.core_type===CoreTypes.Hysteria" type="info" variant="tonal" density="compact">{{ $t('topo.hyHint') }}</v-alert>
            <Hy2Transport v-if="supportsHyTransport" :data="quickAdd.hy2" :listen="quickAdd.advanced.listen" @valid="hyValid=$event" :port="Number(quickAdd.port)" :count="Number(quickAdd.count)" />
            <v-text-field v-else-if="quickAdd.core_type !== CoreTypes.Xray" v-model="quickAdd.obfs_password" :label="$t('types.hy.obfs')" hide-details>
              <template #append-inner>
                <v-btn icon="mdi-refresh" size="x-small" variant="text" :title="$t('actions.update')" @click="quickAdd.obfs_password = RandomUtil.randomShadowsocksPassword(16)" />
              </template>
            </v-text-field>
          </v-col>
          <NaiveQuickAdd
            v-if="quickAdd.protocol === 'naive'"
            :data="quickAdd.naive"
            :tls-configs="tlsConfigs"
          />
          <VlessQuickAdd
            v-if="quickAdd.protocol === 'vless' && supportsVlessVariants"
            v-model:core-type="quickAdd.core_type"
            :data="quickAdd.vless"
            :xray-available="xrayAvailable"
            :sing-box-reality="singBoxReality"
            :unsupported-variants="unsupportedVless"
            :cdn-supported="supportsCdnDownlink"
            :port="Number(quickAdd.port)"
          />
          <v-col v-else-if="quickAdd.protocol === 'vless'" cols="12">
            <v-alert type="warning" variant="tonal" density="compact">{{ $t('quickAdd.vlessUpgradeRequired') }}</v-alert>
          </v-col>
          <v-col v-if="supportsAdvanced" cols="12">
            <ProtocolAdvanced
              v-model="quickAdd.advanced"
              :key="quickAdd.protocol+'/'+quickAdd.core_type+'/'+quickVariant"
              :variant="quickVariant" mode="quick" @valid="quickValid=$event"
              :protocol="quickAdd.protocol"
              :xray="quickAdd.core_type === CoreTypes.Xray" :official-hy="quickAdd.core_type === CoreTypes.Hysteria"
              :disabled="quickAdd.loading"
            />
          </v-col>
        </v-row>
      </v-card-text>
      <v-divider />
      <v-card-actions class="quick-add-dialog-actions justify-center">
        <v-btn class="quick-add-relay-action" :aria-label="$t('relay.batchCreate')" :title="$t('relay.batchCreate')" color="secondary" variant="tonal" prepend-icon="mdi-ip-network" @click="quickAdd.visible = false; openRelay()">{{ $t('relay.batchCreate') }}</v-btn>
        <v-btn variant="outlined" @click="quickAdd.visible = false">{{ $t('actions.close') }}</v-btn>
        <v-btn color="primary" variant="tonal" :loading="quickAdd.loading" :disabled="!canSubmitQuick" @click="createQuickNodes">{{ quickAddPartial.remaining ? $t('topo.retryNodes', { count: quickAddPartial.remaining }) : $t('actions.save') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <RelayPool v-if="relayModal.visible"
    :key="String(relayModal.socksImport)"
    :socks-import="relayModal.socksImport"
    :visible="relayModal.visible"
    :agent-id="nodeId"
    :connection-host="connectionHost"
    :tls-configs="tlsConfigs"
    @close="relayModal.visible = false"
    @changed="loadAll"
  />

  <InboundVue v-if="modal.visible"
    v-model="modal.visible"
    :xray-missing="xrayMissing"
    :visible="modal.visible"
    :open-settings="openSettings"
    :id="modal.id"
    :inTags="inTags"
    :tlsConfigs="tlsConfigs"
    :dataSource="dataSource"
    :advanced-available="supportsAdvanced"
    :legacy-hy="!supportsHyTransport"
    :legacy-masque="!capabilities.has('inbounds.masque.v1')"
    :connectionHost="connectionHost"
    @close="closeModal"
  />

  <v-dialog v-model="remove.visible" width="min(420px, calc(100vw - 24px))">
    <v-card>
      <v-card-title class="text-center">{{ $t('actions.del') }}</v-card-title>
      <v-card-text class="text-center"><strong dir="ltr">{{ remove.item?.tag }}</strong></v-card-text>
      <v-card-actions class="justify-center">
        <v-btn variant="outlined" @click="remove.visible = false">{{ $t('no') }}</v-btn>
        <v-btn color="error" variant="tonal" :loading="remove.loading" @click="deleteInbound">{{ $t('yes') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <header class="remote-header">
    <v-btn icon="mdi-arrow-left" variant="text" :title="$t('agent.backDetail')" @click="router.push(`/agents/${nodeId}`)" />
    <div class="remote-title">
      <h1>{{ $t('agent.remoteInbounds') }}</h1>
      <div><RegionFlag :region="node?.region" decorative /> {{ node?.name || ('#' + nodeId) }} {{ regionName(node?.region, $i18n.locale) }} · <bdi dir="ltr">{{ connectionHost || '—' }}</bdi></div>
    </div>
    <div class="remote-actions">
      <v-btn color="primary" prepend-icon="mdi-plus" :disabled="!node?.managed || !connectionHost" @click="openModal(0)">{{ $t('actions.add') }}</v-btn>
      <v-btn variant="outlined" prepend-icon="mdi-playlist-plus" :disabled="!supportsRelay || !connectionHost" @click="openRelay(true)">{{ $t('relay.importVless') }}</v-btn>
      <v-menu>
        <template #activator="{ props }">
          <v-btn v-bind="props" icon="mdi-dots-horizontal" size="small" variant="outlined" :aria-label="$t('ops.more')" />
        </template>
        <v-list density="compact">
          <v-list-item prepend-icon="mdi-flash" :disabled="!supportsQuickAdd || !connectionHost" :title="$t('pages.quickAddNode')" @click="openQuickAdd" />
          <v-list-item prepend-icon="mdi-shuffle-variant" :disabled="!supportsRelay || !connectionHost" :title="$t('pages.relay')" @click="openRelay()" />
        </v-list>
      </v-menu>
      <v-btn variant="text" icon="mdi-refresh" size="small" :loading="loading" :aria-label="$t('actions.update')" @click="loadAll" />
    </div>
  </header>

  <v-alert v-if="node && !node.managed" type="warning" variant="tonal" class="mb-4">{{ $t('agent.notManaged') }}</v-alert>
  <v-alert v-else-if="node && !connectionHost" type="warning" variant="tonal" class="mb-4">{{ $t('agent.publicHostRequired') }}</v-alert>
  <v-alert v-else-if="node && (!supportsQuickAdd || !supportsRelay || !supportsAdvanced)" type="warning" variant="tonal" class="mb-4">{{ $t('agent.remoteUpgradeRequired') }}</v-alert>
  <v-alert v-else type="info" variant="tonal" density="compact" class="mb-4">{{ $t('agent.remoteInboundHint') }}</v-alert>

  <SocksChecks v-if="!downstream.size && !loading" class="mb-3" :checks="socks.get(nodeId)" :online="!!node?.online" />
  <div class="list-controls">
    <v-text-field v-model="query" prepend-inner-icon="mdi-magnify" :label="$t('inboundList.search')" density="compact" hide-details clearable />
    <span>{{ filtered.length }} {{ $t('objects.inbound') }}</span>
  </div>

  <v-progress-linear v-if="loading" indeterminate class="mb-3" />
  <v-alert v-if="loadError" type="error" variant="tonal" class="mb-3">
    {{ loadError }} <v-btn size="small" variant="text" @click="loadAll">{{ $t('actions.update') }}</v-btn>
  </v-alert>
  <v-alert v-if="!loading && !loadError && filtered.length === 0" type="info" variant="tonal">{{ $t('inboundList.noMatch') }}</v-alert>
  <div v-else class="remote-grid">
    <article v-for="item in visible" :key="item.id || item.tag" class="remote-item">
      <header>
        <div>
          <strong>{{ item.tag }}</strong>
          <small>{{ item.core_type || 'sing-box' }} / {{ item.type }}</small>
        </div>
        <v-chip size="x-small" variant="tonal">{{ item.listen_port }}</v-chip>
      </header>
      <dl>
        <div><dt>{{ $t('in.addr') }}</dt><dd dir="ltr">{{ item.listen || '::' }}</dd></div>
        <div><dt>{{ $t('review.lastProbe') }}</dt><dd><router-link :to="checksLink(item.id)">{{ lastCheck(item.id) === '—' ? $t('topo.pending') : lastCheck(item.id) }}</router-link></dd></div>
        <div><dt>TLS</dt><dd>{{ item.tls_id ? $t('enable') : $t('disable') }}</dd></div>
      </dl>
      <SocksChecks class="mx-3 mb-2" :checks="downstream.get(item.id)" :online="!!node?.online" />
      <footer>
        <v-btn v-if="supportsAdvanced" icon="mdi-tune-variant" size="small" variant="text" :aria-label="$t('nodeOptions.forNode',{tag:item.tag})" :title="$t('nodeOptions.node')" @click="openModal(item.id,true)" />
        <v-btn icon="mdi-pencil-outline" size="small" variant="text" :title="$t('actions.edit')" @click="openModal(item.id)" />
        <v-btn icon="mdi-delete-outline" size="small" variant="text" color="error" :title="$t('actions.del')" @click="askDelete(item)" />
      </footer>
    </article>
  </div>

  <v-pagination v-if="pages > 1" v-model="page" :length="pages" :total-visible="7" class="mt-4" />
</template>

<script lang="ts" setup>
import { defineAsyncComponent } from 'vue'
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { push } from 'notivue'
import { i18n } from '@/locales'
import RandomUtil from '@/plugins/randomUtil'
import { CoreTypes } from '@/types/inbounds'
import { fetchBackendObject as api } from '@/utils/backend'
import NaiveQuickAdd from '@/components/NaiveQuickAdd.vue'
import Data from '@/store/modules/data'
import { protocolCores, quickProtocols, preferredCore, compatibleCores, useQuickAddDraft, quickAddPartialInfo, type QuickAddCreatedItem, type QuickAddResponse } from '@/utils/quickAddDraft'
import { useInboundChecks } from '@/utils/inboundChecks'
import { inboundSocks, regionName } from '@/utils/monitor'
import type { Graph } from '@/utils/topology'
import RegionFlag from '@/components/RegionFlag.vue'
import SocksChecks from '@/components/monitor/SocksChecks.vue'
import Hy2Transport from '@/components/Hy2Transport.vue'
import { hyDraft, hyPayload } from '@/utils/quickAddDraft'
import ProtocolAdvanced from '@/components/ProtocolAdvanced.vue'
import VlessQuickAdd from '@/components/VlessQuickAdd.vue'
import { createNaiveQuickAddOptions, normalizeNaiveServer, parseNaiveExtraHeaders } from '@/types/naive'
import { createVlessQuickAddOptions, normalizeCdnDomain, normalizeRealityServer, vlessCdnVariants } from '@/types/vless'

const InboundVue = defineAsyncComponent(() => import('@/layouts/modals/Inbound.vue'))
const RelayPool = defineAsyncComponent(() => import('@/layouts/modals/RelayPool.vue'))
const EntryQr = defineAsyncComponent(() => import('@/components/EntryQr.vue'))


const route = useRoute()
const router = useRouter()
const nodeId = Number(route.params.id)
const { lastCheck, checksLink, socks } = useInboundChecks(nodeId)
const topology = ref<Graph>()
const downstream = computed(() => inboundSocks(topology.value, nodeId, socks.value.get(nodeId)))
const loading = ref(false)
const loadError = ref('')
const node = ref<any>(null)
const inbounds = ref<any[]>([])
const tlsConfigs = ref<any[]>([])
const createdLinks=ref<{tag:string,link:string}[]>([])
const revision = ref(0)
const editorInbound = ref<any>(null)
const query = ref<string | null>('')
const page = ref(1)
const pageSize = 20
const modal = reactive({ visible: false, id: 0 })
const remove = reactive<{ visible: boolean, loading: boolean, item?: any }>({ visible: false, loading: false })
const relayModal = reactive({ visible: false, socksImport: false })
const openRelay = (socksImport = false) => {
  relayModal.socksImport = socksImport
  relayModal.visible = true
}
const quickAdd = reactive({
  visible: false,
  loading: false,
  core_type: CoreTypes.SingBox,
  protocol: 'mixed',
  tag: '',
  count: 1,
  port: RandomUtil.randomIntRange(10000, 60000),
  method: '2022-blake3-aes-256-gcm',
  obfs_password: '',
  hy2: hyDraft(RandomUtil.randomSeq(32)),
  naive: createNaiveQuickAddOptions(''),
  advanced: {} as Record<string, any>,
  vless: createVlessQuickAddOptions(),
})

const connectionHost = computed(() => {
  if (node.value?.public_host) return node.value.public_host
  const remote = String(node.value?.remote_ip || '').replace(/^\[|\]$/g, '')
  if (remote) return remote
  return node.value?.report?.ipv4?.[0] || node.value?.report?.ipv6?.[0] || ''
})
const capabilities = computed(() => new Set<string>(node.value?.report?.panel?.capabilities || []))
const supportsHyTransport = computed(() => capabilities.value.has('inbounds.hy2.transport.v1'))
const supportsAdvanced = computed(() => capabilities.value.has('inbounds.advanced.v1'))
const supportsQuickAdd = computed(() => Boolean(node.value?.managed) && capabilities.value.has('inbounds.quick_add.v1'))
const supportsNaiveQuickAdd = computed(() => capabilities.value.has('inbounds.quick_add.naive.v1'))
// Servers without it build the self-signed TLS node whatever the dialog asks.
const supportsVlessVariants = computed(() => capabilities.value.has('inbounds.quick_add.vless.v2'))
const unsupportedVless = computed(() => [
  ...(!supportsXhttpVision.value ? ['reality-xhttp-vision' as const] : []),
  ...(!capabilities.value.has('inbounds.quick_add.vless.h3') ? ['tls-xhttp-h3' as const] : []),
])
const supportsXhttpVision = computed(() => capabilities.value.has('inbounds.quick_add.vless.xhttp_vision'))
const supportsCdnDownlink = computed(() => capabilities.value.has('inbounds.quick_add.vless.cdn'))
const singBoxReality = computed(() => capabilities.value.has('sdwan.reality'))
const supportsRelay = computed(() => Boolean(node.value?.managed) && capabilities.value.has('relay.v1'))
const xrayAvailable = computed(() => {
  const cores = node.value?.report?.cores
  if (cores?.xray_disabled || cores?.xray_available === false) return false
  if (capabilities.value.has('inbounds.cores.v1')) return capabilities.value.has('inbounds.xray.v1')
  return Boolean(cores?.xray_available ?? cores?.xray_version)
})
const officialHy = computed(() => capabilities.value.has('inbounds.hysteria2.official.v1'))
const availableCores = computed(() => [
  CoreTypes.SingBox, ...(xrayAvailable.value ? [CoreTypes.Xray] : []), ...(officialHy.value ? [CoreTypes.Hysteria] : []),
])
const xrayMissing=computed(()=>quickProtocols.filter(p=>capabilities.value.has('inbounds.xray.missing.'+p.value)).map(p=>p.value))
const usableCores=computed(()=>protocolCores(availableCores.value,xrayMissing.value,quickAdd.protocol))
const protocolOptions = computed(() => quickProtocols.filter(item =>
  (item.value !== 'masque' || capabilities.value.has('inbounds.masque.v1')) && (item.value !== 'naive' || supportsNaiveQuickAdd.value) && item.cores.some(c => protocolCores(availableCores.value,xrayMissing.value,item.value).includes(c.value))))
const coreOptions = computed(() => compatibleCores(quickAdd.protocol, usableCores.value))
const defaultCore = computed(() => preferredCore(quickAdd.protocol, Data().nodeCores, usableCores.value))
const unavailableDefault = computed(() => Boolean(defaultCore.value) && preferredCore(quickAdd.protocol, Data().nodeCores) !== defaultCore.value)
const shadowsocksMethods = [
  'aes-128-gcm', 'aes-192-gcm', 'aes-256-gcm', 'chacha20-ietf-poly1305', 'xchacha20-ietf-poly1305',
  '2022-blake3-aes-128-gcm', '2022-blake3-aes-256-gcm', '2022-blake3-chacha20-poly1305',
]
const inTags = computed(() => inbounds.value.map(item => item.tag))
const filtered = computed(() => {
  const value = (query.value || '').trim().toLocaleLowerCase()
  if (!value) return inbounds.value
  return inbounds.value.filter(item => [item.tag, item.type, item.core_type, item.listen, item.listen_port]
    .some(field => String(field ?? '').toLocaleLowerCase().includes(value)))
})
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)))
const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize))
watch(query, () => { page.value = 1 })
watch(pages, value => { if (page.value > value) page.value = value })
const quickValid = ref(true), hyValid = ref(true)
const canSubmitQuick = computed(()=>quickValid.value && (!supportsHyTransport.value || quickAdd.protocol!=='hysteria2' || hyValid.value))
const quickVariant = computed(()=>quickAdd.protocol==='vless'?quickAdd.vless.variant:quickAdd.protocol==='naive'?quickAdd.naive.mode:'')
const clearQuickDrafts = useQuickAddDraft(() => quickAdd)
const quickAddPartial = reactive<{
  error: string
  created: QuickAddCreatedItem[]
  remaining: number
}>({
  error: '',
  created: [],
  remaining: 0,
})
const resetQuickAddPartial = () => {
  quickAddPartial.error = ''
  quickAddPartial.created = []
  quickAddPartial.remaining = 0
}
watch(() => quickAdd.visible, (visible) => {
  if (!visible) resetQuickAddPartial()
})
const toRemoteQrItems = (items: QuickAddCreatedItem[]) =>
  items.filter(item => item.link).map(item => ({ tag: item.tag, link: item.link! }))
watch([availableCores,xrayMissing], () => {
  if (!protocolOptions.value.some(item => item.value === quickAdd.protocol)) {
    quickAdd.protocol = protocolOptions.value[0]?.value || 'mixed'
  }
  if (!coreOptions.value.some(item => item.value === quickAdd.core_type)) {
    quickAdd.core_type = defaultCore.value || coreOptions.value[0]?.value || CoreTypes.SingBox
  }
})
watch(() => quickAdd.port, (port, old) => {
  if (quickAdd.tag === quickAdd.protocol + '-' + old) quickAdd.tag = quickAdd.protocol + '-' + port
})
watch(() => quickAdd.protocol, (protocol,old) => {
  if (defaultCore.value) quickAdd.core_type = defaultCore.value
  if (quickAdd.tag === old + '-' + quickAdd.port) quickAdd.tag = protocol + '-' + quickAdd.port
})
watch(() => [quickAdd.core_type, quickAdd.protocol], ([core, protocol]) => {
  if (core === CoreTypes.Xray && protocol === 'shadowsocks') quickAdd.method = '2022-blake3-aes-256-gcm'
})

const loadAll = async () => {
  if (!Number.isInteger(nodeId) || nodeId <= 0 || loading.value) return
  loading.value = true
  loadError.value = ''
  try {
    node.value = await api(`api/agents/${nodeId}`)
    if (node.value?.managed) {
      const result = await api(`api/agents/${nodeId}/inbounds`)
      inbounds.value = result?.inbounds || []
      topology.value = undefined
      if (supportsRelay.value) {
        void api<Graph>(`api/agents/${nodeId}/topology`).then(graph => { topology.value = graph }).catch(() => { /* Keep the server summary. */ })
      }
      tlsConfigs.value = result?.tls || []
      revision.value = Number(result?.revision || 0)
    } else {
      inbounds.value = []
    }
  } catch (error: any) {
    loadError.value = error?.message || i18n.global.t('agent.loadFailed')
  } finally { loading.value = false }
}

let editRevision = 0
const loadEditor = async (id: number) => {
  const result = await api(`api/agents/${nodeId}/inbounds/editor?id=${id || ''}`)
  editRevision = Number(result.revision)
  editorInbound.value = result?.inbound || null
  tlsConfigs.value = result?.tls || []
  dataSource.clients = result?.clients || []
  if (result?.inbounds) inbounds.value = result.inbounds
}

const dataSource = reactive<any>({
  availableCores,
  clients: [],
  loadInbounds: async (ids: number[]) => {
    const id = Number(ids?.[0] || 0)
    if (!editorInbound.value || Number(editorInbound.value.id) !== id) await loadEditor(id)
    return editorInbound.value ? [JSON.parse(JSON.stringify(editorInbound.value))] : []
  },
  checkTag: (id: number, tag: string) => {
    const duplicate = inbounds.value.some(item => Number(item.id) !== Number(id) && item.tag === tag)
    if (duplicate) push.error({ message: `${i18n.global.t('error.dplData')}: ${i18n.global.t('objects.tag')}` })
    return duplicate
  },
  save: async (action: string, data: any, initUsers: number[], expected = editRevision) => {
    try {
      const result = await api(`api/agents/${nodeId}/inbounds/save`, {
        method: 'POST',
        body: JSON.stringify({ action, data, init_users: initUsers, expected_revision: expected }),
      })
      revision.value = Number(result?.revision || revision.value)
      if (result?.apply_error) push.warning({ message: i18n.global.t('review.applyFailed') + ' · ' + result.apply_error })
      await loadAll()
      return true
    } catch (error: any) {
      const message = error?.message || i18n.global.t('failed')
      push.error({ message })
      if (message.includes('reload before saving')) await loadAll()
      return false
    }
  },
})

const openSettings = ref(false)
const openModal = async (id: number, settings=false) => {
  openSettings.value=settings
  try {
    if (!id && Data().revision === null) await Data().loadData()
    await loadEditor(id)
    modal.id = id
    modal.visible = true
  } catch (error: any) {
    push.error({ message: error?.message || i18n.global.t('agent.loadFailed') })
  }
}
const regenerateQuickAdd = () => {
  quickAdd.port = RandomUtil.randomIntRange(10000, 60000)
  quickAdd.tag = `${quickAdd.protocol}-${quickAdd.port}`
  quickAdd.obfs_password = RandomUtil.randomShadowsocksPassword(16)
  if (quickAdd.protocol === 'naive') {
    quickAdd.naive.username = 'naive-' + RandomUtil.randomSeq(6)
    quickAdd.naive.password = RandomUtil.randomShadowsocksPassword(32)
    quickAdd.naive.server = connectionHost.value
  }
}
const openQuickAdd = async () => {
  if (!supportsQuickAdd.value) return
  if (Data().revision === null) await Data().loadData()
  if (!protocolOptions.value.some(item => item.value === quickAdd.protocol)) {
    quickAdd.protocol = protocolOptions.value[0]?.value || 'mixed'
  }
  if (defaultCore.value) quickAdd.core_type = defaultCore.value
  quickAdd.count = 1
  quickAdd.hy2 = hyDraft(RandomUtil.randomSeq(32))
  quickValid.value = true
  clearQuickDrafts()
  resetQuickAddPartial()
  regenerateQuickAdd()
  quickAdd.visible = true
}
const createQuickNodes = async () => {
  if (quickAdd.loading || !canSubmitQuick.value) return
  quickAdd.count = Math.min(100, Math.max(1, Math.floor(Number(quickAdd.count) || 1)))
  const port = Math.floor(Number(quickAdd.port))
  if (port < 1 || port > 65535) {
    push.error({ message: `${i18n.global.t('in.port')}: 1-65535` })
    return
  }
  let naiveExtraHeaders: Record<string, string> = {}
  if (quickAdd.protocol === 'naive') {
    try {
      quickAdd.naive.server = normalizeNaiveServer(quickAdd.naive.server || connectionHost.value)
      naiveExtraHeaders = parseNaiveExtraHeaders(quickAdd.naive.extra_headers_text)
    } catch {
      push.error({ message: i18n.global.t('types.naive.invalidOptions') })
      return
    }
    if (!quickAdd.naive.username.trim() || !quickAdd.naive.password) {
      push.error({ message: i18n.global.t('types.naive.identityRequired') })
      return
    }
  }
  let realityServer = ''
  let cdnDomain = ''
  if (quickAdd.protocol === 'vless' && supportsVlessVariants.value) {
    try {
      realityServer = normalizeRealityServer(quickAdd.vless.reality_server)
    } catch {
      push.error({ message: i18n.global.t('quickAdd.invalidRealityServer') })
      return
    }
    if (supportsCdnDownlink.value && quickAdd.vless.cdn_enabled && vlessCdnVariants.includes(quickAdd.vless.variant)) {
      try {
        cdnDomain = normalizeCdnDomain(quickAdd.vless.cdn_domain)
      } catch {
        push.error({ message: i18n.global.t('quickAdd.invalidCdnDomain') })
        return
      }
    }
  }
  const requestedCount = quickAdd.count
  const vlessVariants = quickAdd.protocol === 'vless' && supportsVlessVariants.value
  quickAdd.loading = true
  try {
    const result = await api<QuickAddResponse>(`api/agents/${nodeId}/inbounds/quick-add`, {
      method: 'POST',
      body: JSON.stringify({
        core_type: quickAdd.core_type,
        protocol: quickAdd.protocol,
        tag: quickAdd.tag,
        count: requestedCount,
        port,
        advanced: supportsAdvanced.value ? quickAdd.advanced : undefined,
        method: quickAdd.method,
        ...(quickAdd.protocol === 'hysteria2' && (supportsHyTransport ? hyPayload(quickAdd.hy2)
          : {obfs_password: quickAdd.core_type !== CoreTypes.Xray ? quickAdd.obfs_password : undefined})),
        password: quickAdd.protocol === 'naive' ? quickAdd.naive.password : undefined,
        naive_username: quickAdd.naive.username,
        naive_server: quickAdd.naive.server,
        naive_mode: quickAdd.naive.mode,
        naive_tls_id: quickAdd.naive.tls_id,
        naive_extra_headers: naiveExtraHeaders,
        naive_udp_over_tcp: quickAdd.naive.udp_over_tcp,
        naive_insecure_concurrency: quickAdd.naive.insecure_concurrency,
        naive_quic_congestion_control: quickAdd.naive.quic_congestion_control,
        vless_variant: vlessVariants ? quickAdd.vless.variant : undefined,
        reality_server: vlessVariants ? realityServer : undefined,
        cdn_domain: cdnDomain || undefined,
        cdn_port: cdnDomain ? Number(quickAdd.vless.cdn_port) || 0 : undefined,
        expected_revision: revision.value,
      }),
    })
    revision.value = Number(result?.revision || revision.value)
    const info = quickAddPartialInfo(result, requestedCount, port)
    if (info.isPartial) {
      if (info.created.length) {
        quickAddPartial.created = [...quickAddPartial.created, ...info.created]
      }
      quickAddPartial.error = info.partialError || i18n.global.t('failed')
      quickAddPartial.remaining = info.remaining
      if (info.remaining > 0) {
        quickAdd.count = info.remaining
      }
      quickAdd.port = info.retryPort
      if (quickAdd.protocol === 'naive') {
        quickAdd.naive.password = RandomUtil.randomShadowsocksPassword(32)
      }
      await loadAll()
    } else {
      const allCreated = [...quickAddPartial.created, ...info.created]
      const newLinks = toRemoteQrItems(allCreated)
      quickAdd.visible = false
      resetQuickAddPartial()
      createdLinks.value = newLinks
      if (info.partialError) push.warning({ message: info.partialError })
      else push.success({ message: i18n.global.t('agent.remoteQuickAddCreated', { count: allCreated.length || requestedCount }) })
      await loadAll()
    }
  } catch (error: any) {
    const message = error?.message || i18n.global.t('failed')
    if (quickAddPartial.created.length) {
      quickAddPartial.error = message
    } else {
      push.error({ message })
    }
    await loadAll()
  } finally {
    quickAdd.loading = false
  }
}
const closeModal = () => { modal.visible = false; editorInbound.value = null }
let deleteRevision = 0
const askDelete = (item: any) => { deleteRevision = revision.value; Object.assign(remove, { visible: true, loading: false, item }) }
const deleteInbound = async () => {
  if (!remove.item) return
  remove.loading = true
  const ok = await dataSource.save('del', remove.item.tag, [], deleteRevision)
  if (ok) remove.visible = false
  remove.loading = false
}

void loadAll()
</script>

<style scoped>
</style>
<style scoped>
.remote-quick-dialog > :deep(.v-card-title) { justify-content: center; text-align: center; }
.remote-header { display: grid; grid-template-columns: 44px minmax(208px, 1fr) minmax(0, auto); gap: 12px; align-items: center; margin-bottom: 18px; }
.remote-title { text-align: start; min-width: 0; }
.remote-title h1 { font-size: 1.25rem; line-height: 1.35; margin: 0; text-wrap: balance; }
.remote-title div { opacity: .7; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.remote-actions { min-width: 0; display: flex; gap: 8px; flex-wrap: wrap; justify-content: flex-end; }
.list-controls { display: flex; gap: 16px; align-items: center; margin-bottom: 14px; }
.list-controls .v-input { max-width: 420px; }
.remote-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 292px), 1fr)); gap: 12px; }
.remote-item { min-width: 0; display: flex; flex-direction: column; border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); border-radius: 8px; overflow: hidden; background: rgb(var(--v-theme-surface)); }
.remote-item > header { align-items: center; display: flex; justify-content: space-between; gap: 10px; padding: 13px 14px 10px; }
.remote-item header div { min-width: 0; }
.remote-item strong, .remote-item small { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.remote-item small { opacity: .65; margin-top: 3px; }
.remote-item dl { margin: 0; padding: 0 14px 10px; }
.remote-item dl div { display: flex; flex-wrap: wrap; gap: 2px 8px; justify-content: space-between; gap: 12px; padding: 5px 0; border-top: 1px solid rgba(var(--v-border-color), .08); }
.remote-item dt { opacity: .65; }
.remote-item dd { margin: 0; overflow-wrap: anywhere; }
.remote-item dd a { color: rgb(var(--v-theme-primary)); font-size: .83rem; }
.remote-item footer { margin-top: auto; display: flex; justify-content: center; border-top: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); min-height: 42px; }
@media (max-width: 1024px) {
  .remote-header { grid-template-columns: 40px minmax(0, 1fr); }
  .remote-actions { grid-column: 1 / -1; justify-content: flex-start; }
}
@media (max-width: 700px) {
  .remote-actions .v-btn:not(.v-btn--icon) { flex: 1 1 auto; padding-inline: 7px; }
  .remote-actions :deep(.v-btn__prepend) { display: none; }
  .list-controls { align-items: stretch; flex-direction: column; gap: 8px; }
  .list-controls .v-input { max-width: none; }
}
</style>
