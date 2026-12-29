<template>
  <EntryQr v-if="createdLinks.length" :items="createdLinks" @close="createdLinks=[]" />
  <QuickAdd v-if="quickOpen" :host="connectionHost" :tls-configs="tlsConfigs" :available-cores="availableCores"
    :missing="xrayMissing" :capabilities="capabilities" :submit="submitQuick"
    @qr="showCreated" @close="quickOpen=false" @relay="openRelay()" />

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
      <v-btn v-if="supportsQuickAdd" color="primary" prepend-icon="mdi-lightning-bolt" :disabled="!connectionHost" @click="openQuickAdd">{{ $t('flow.quick') }}</v-btn>
      <v-btn :color="supportsQuickAdd?undefined:'primary'" :variant="supportsQuickAdd?'outlined':'flat'" prepend-icon="mdi-plus" :disabled="!node?.managed || !connectionHost" @click="openModal(0)">{{ $t('networkCenter.manualAdd') }}</v-btn>
      <v-menu>
        <template #activator="{ props }">
          <v-btn v-bind="props" icon="mdi-dots-horizontal" size="small" variant="outlined" :aria-label="$t('ops.more')" />
        </template>
        <v-list density="compact">
          <v-list-item prepend-icon="mdi-playlist-plus" :disabled="!supportsRelay || !connectionHost" :title="$t('relay.importVless')" @click="openRelay(true)" />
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

  <ProxyChecks v-if="!loading" class="mb-3" compact :checks="otherProbes" :online="!!node?.online" />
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
      <ProxyChecks class="mx-3 mb-2" :checks="downstream.get(item.id)" :online="!!node?.online" />
      <footer>
        <v-btn v-if="supportsAdvanced" icon="mdi-tune-variant" size="small" variant="text" :aria-label="$t('networkCenter.advancedFor',{tag:item.tag})" :title="$t('advancedConfig.title')" @click="openModal(item.id,true)" />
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
import { CoreTypes } from '@/types/inbounds'
import { fetchBackendObject as api } from '@/utils/backend'
import Data from '@/store/modules/data'
import type { QuickAddCreatedItem, QuickAddResponse } from '@/utils/quickAddDraft'
import { useInboundChecks } from '@/utils/inboundChecks'
import { inboundSocks, regionName } from '@/utils/monitor'
import type { Graph } from '@/utils/topology'
import RegionFlag from '@/components/RegionFlag.vue'
import ProxyChecks from '@/components/monitor/ProxyChecks.vue'
const QuickAdd = defineAsyncComponent(() => import('@/layouts/modals/QuickAdd.vue'))
const InboundVue = defineAsyncComponent(() => import('@/layouts/modals/Inbound.vue'))
const RelayPool = defineAsyncComponent(() => import('@/layouts/modals/RelayPool.vue'))
const EntryQr = defineAsyncComponent(() => import('@/components/EntryQr.vue'))


const route = useRoute()
const router = useRouter()
const nodeId = Number(route.params.id)
const { lastCheck, checksLink, probes } = useInboundChecks(nodeId)
const topology = ref<Graph>()
const downstream = computed(() => inboundSocks(topology.value, nodeId, probes.value))
const otherProbes = computed(() => {
  const assigned = new Set([...downstream.value.values()].flat())
  return probes.value.filter(item => !assigned.has(item))
})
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
const quickOpen=ref(false)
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
const missingPrefix='inbounds.xray.missing.'
const xrayMissing=computed(()=>[...capabilities.value].filter(c=>c.startsWith(missingPrefix)).map(c=>c.slice(missingPrefix.length)))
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
  inboundNewUser: computed(()=>Data().inboundNewUser && capabilities.value.has('inbounds.new_user.v1')),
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
  save: async (action: string, data: any, initUsers: number[] | 'auto', expected = editRevision) => {
    try {
      const result = await api(`api/agents/${nodeId}/inbounds/save`, {
        method: 'POST',
        body: JSON.stringify({ action, data, ...(initUsers==='auto'?{create_user:true}:{init_users:initUsers}), expected_revision: expected }),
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
const openQuickAdd = async () => {
  if (!supportsQuickAdd.value || !connectionHost.value) return
  if (Data().revision === null) await Data().loadData()
  quickOpen.value=true
}
const showCreated=(items:QuickAddCreatedItem[])=>{
  createdLinks.value=items.filter(c=>c.link).map(c=>({tag:c.tag,link:c.link!}))
}
async function submitQuick(data:Record<string,unknown>) {
  try {
    const result=await api<QuickAddResponse>(`api/agents/${nodeId}/inbounds/quick-add`,{
      method:'POST',body:JSON.stringify({...data,expected_revision:revision.value}),
    })
    revision.value=Number(result?.revision||revision.value)
    return result
  } finally {
    await loadAll()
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
