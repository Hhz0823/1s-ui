<template>
  <v-dialog v-model="xrayCheck.visible" width="min(720px, calc(100vw - 24px))">
    <v-card>
      <v-card-title class="text-center">{{ $t('xray.selfCheck') }}</v-card-title>
      <v-divider />
      <v-card-text>
        <v-alert
          v-if="xrayCheck.result"
          :type="xrayCheck.result.healthy ? 'success' : 'error'"
          variant="tonal"
          class="mb-4"
        >{{ xrayCheck.result.healthy ? $t('xray.checkPassed') : (xrayCheck.result.error || $t('xray.checkFailed')) }}</v-alert>
        <v-list v-if="xrayCheck.result" density="compact" bg-color="transparent">
          <v-list-item :title="$t('xray.binary')" :subtitle="xrayCheck.result.version || xrayCheck.result.path || '-'">
            <template #append><v-icon :color="xrayCheck.result.binary_available ? 'success' : 'error'" :icon="xrayCheck.result.binary_available ? 'mdi-check-circle' : 'mdi-close-circle'" /></template>
          </v-list-item>
          <v-list-item :title="$t('xray.configValidation')">
            <template #append><v-icon :color="xrayCheck.result.config_valid ? 'success' : 'error'" :icon="xrayCheck.result.config_valid ? 'mdi-check-circle' : 'mdi-close-circle'" /></template>
          </v-list-item>
          <v-list-item :title="$t('xray.runtime')">
            <template #append><v-chip size="small" :color="xrayCheck.result.running ? 'success' : 'default'">{{ xrayCheck.result.running ? $t('online') : $t('disable') }}</v-chip></template>
          </v-list-item>
        </v-list>
        <div v-if="xrayCheck.result" class="xray-capability-groups">
          <div v-if="xrayCheck.result.checks?.length" class="mb-3">
            <div class="xray-capability-title">{{ $t('xray.checks') }}</div>
            <v-list density="compact" bg-color="transparent">
              <v-list-item v-for="(line, idx) in xrayCheck.result.checks" :key="idx" :title="line" />
            </v-list>
          </div>
          <div>
            <div class="xray-capability-title">{{ $t('xray.protocols') }}</div>
            <div class="xray-capabilities">
              <v-chip
                v-for="item in xrayCheck.result.protocols.filter((item: any) => item.supported)"
                :key="item.id"
                size="small"
                variant="tonal"
                color="primary"
                :title="item.reason || ''"
              >{{ item.name }}</v-chip>
            </div>
            <div class="xray-capability-title mt-2">{{ $t('xray.unsupportedProtocols') }}</div>
            <div class="xray-capabilities">
              <v-chip
                v-for="item in xrayCheck.result.protocols.filter((item: any) => !item.supported)"
                :key="'u-'+item.id"
                size="small"
                variant="outlined"
                :title="item.reason || ''"
              >{{ item.name }}</v-chip>
            </div>
          </div>
          <div>
            <div class="xray-capability-title">{{ $t('xray.transports') }}</div>
            <div class="xray-capabilities">
              <v-chip v-for="item in xrayCheck.result.transports.filter((item: any) => item.supported)" :key="item.id" size="small" variant="tonal" color="secondary">{{ item.name }}</v-chip>
            </div>
          </div>
        </div>
      </v-card-text>
      <v-card-actions class="justify-center">
        <v-btn variant="outlined" @click="xrayCheck.visible = false">{{ $t('actions.close') }}</v-btn>
        <v-btn color="primary" variant="tonal" prepend-icon="mdi-stethoscope" :loading="xrayCheck.loading" @click="runXrayCheck">{{ $t('actions.test') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
  <QuickAdd v-if="quickLaunch" :initial="quickLaunch" :host="localHost" :tls-configs="tlsConfigs"
    :available-cores="availableCores" :missing="xrayMissing" :submit="submitQuick"
    @qr="showCreated" @close="quickLaunch=null" @relay="relayModal.visible=true" />
  <InboundVue v-if="modal.visible"
    v-model="modal.visible"
    :initial-type="modal.initialType"
    :legacy-masque="xrayMissing.includes('masque')"
    :xray-missing="xrayMissing"
    :visible="modal.visible"
    :open-settings="openSettings"
    :id="modal.id"
    :inTags="inTags"
    :tlsConfigs="tlsConfigs"
    :available-cores="availableCores"
    @close="closeModal"
  />
  <Stats v-if="stats.visible"
    v-model="stats.visible"
    :visible="stats.visible"
    :resource="stats.resource"
    :tag="stats.tag"
    @close="closeStats"
  />
  <RelayPool v-if="relayModal.visible"
    :visible="relayModal.visible"
    @close="relayModal.visible = false"
  />
  <DeleteConfirm v-model="deleteDialog.visible" :target="deleteDialog.tag" :loading="deleteDialog.loading" @confirm="confirmDelete" />
  <EntryQr v-if="qr.length" :items="qr" @close="qr=[]" />
  <AutoVless v-if="autoExit !== null && Data().controllerMode.can_control" :exit="autoExit" :batch="batchImport" @close="autoExit=null; batchImport=false" @saved="loadBindings" />
  <ListToolbar v-model="inboundQuery" :hide-search="firstEntry" class="resource-tools inbounds-tools" :search-label="$t('inboundList.search')">
    <Button @click="openQuickAdd()"><Icons.Zap/>{{ $t('flow.quick') }}</Button>
    <Button variant="outline" @click="showModal(0)"><Icons.Plus/>{{ $t('networkCenter.manualAdd') }}</Button>
    <Button v-if="Data().controllerMode.can_control" variant="outline" @click="batchImport=true; autoExit=0"><Icons.ListPlus/>{{ $t('flow.batch') }}</Button>
    <v-menu>
      <template #activator="{ props }">
        <Button v-bind="props" variant="outline">{{ $t('ops.more') }}<Icons.ChevronDown/></Button>
      </template>
      <v-list density="compact">
        <v-list-item v-if="Data().controllerMode.can_control" prepend-icon="mdi-lan-connect" :title="$t('topo.autoVless')" @click="autoExit=0" />
        <v-list-item prepend-icon="mdi-shuffle-variant" :title="$t('pages.relay')" @click="relayModal.visible = true" />
        <v-list-item prepend-icon="mdi-chip" :title="$t('networkCenter.cores')" to="/network-center?tab=cores"/>
        <v-list-item prepend-icon="mdi-cloud-outline" :title="$t('networkCenter.cloudflare')" to="/network-center?tab=cloudflare&amp;entry=new" />
        <v-list-item v-if="!isOpenWrtLite" prepend-icon="mdi-stethoscope" :title="$t('xray.selfCheck')" @click="openXrayCheck" />
      </v-list>
    </v-menu>
  </ListToolbar>
  <Card as="section" v-if="firstEntry" class="entry-start" aria-labelledby="first-entry-title">
    <CardHeader>
      <CardTitle id="first-entry-title">{{ $t('fleet.empty.entry') }}</CardTitle>
      <CardDescription>{{ $t('fleet.empty.startProtocol') }}</CardDescription>
    </CardHeader>
    <CardContent class="entry-options">
      <Button v-for="option in starters" :key="option.value" variant="outline" @click="openQuickAdd(option.value)">
        <span class="entry-glyph"><component :is="starterIcons[option.value]" aria-hidden="true" class="cn:size-5"/></span>
        <span><strong>{{ option.title }}</strong>{{ $t('networkCenter.protocols.'+option.value) }}</span>
        <Icons.ChevronRight aria-hidden="true" />
      </Button>
    </CardContent>
  </Card>
  <FlowFilters v-if="!firstEntry" v-model="entryFilter" :items="entryFilters"/>
  <v-data-table v-if="!firstEntry"
    class="list-table resource-table inbounds-table"
    :headers="inboundHeaders"
    :hide-default-footer="!filteredInbounds.length"
    :items="filteredInbounds"
    item-value="tag"
    v-model:items-per-page="itemsPerPage"
    v-model:page="currentPage"
    :items-per-page-options="pageSizeItems"
    :mobile="stackedList"
    :hide-default-header="stackedList"
    :no-data-text="inboundQuery ? $t('inboundList.noMatch') : $t('noData')"
    hover
  >
    <template #no-data>
      <ListEmpty kind="entry" icon="mdi-login" action="flow.quick" :filtered="!!(entryFilter || (inboundQuery || '').trim())"
        @clear="inboundQuery = '';entryFilter=''" @create="openQuickAdd()"/>
    </template>
    <template #item.tag="{ item }">
      <ResourceName :name="item.tag" icon="mdi-arrow-bottom-left" :data-engine="item.core_type" @click="showModal(item.id)" />
      <div v-if="bindings[item.id] || entryUsers.has(item.id)" class="list-sub list-ops binding-link">
        <router-link v-if="bindings[item.id]" :to="{path:'/sdwan/landings',query:{entry:item.id}}">{{ $t('topo.autoRelay') }} → {{ bindings[item.id] }}</router-link>
        <v-btn v-if="entryUsers.has(item.id)" size="small" variant="text" color="primary" :aria-label="$t('topo.autoCopy')+' · '+item.tag" prepend-icon="mdi-qrcode" aria-haspopup="dialog" @click="openEntryQr(item)">{{ $t('topo.autoCopy') }}</v-btn>
      </div>
    </template>
    <template #item.type="{ item }">
      <v-chip size="small" label variant="tonal" :color="item.core_type === 'xray' ? 'info' : 'primary'" class="me-2">{{ item.core_type==='xray'?'Xray':item.core_type || 'sing-box' }}</v-chip>
      <span>{{ item.type }}</span>
      <span v-if="item.tls_id>0 || item.cloudflare" class="list-sub ms-1 text-success" :title="$t('flow.withTLS')">
        <v-icon icon="mdi-lock-outline" size="14"/>{{item.cloudflare?'CF · TLS':'TLS'}}
      </span>
      <router-link v-if="item.cloudflare" class="list-sub d-block" :to="{path:'/network-center',query:{tab:'cloudflare',entry:String(item.id)}}"><v-icon icon="mdi-cloud-outline" size="15"/> {{item.cloudflare.domain}}</router-link>
      <v-chip v-if="item.cdn?.domain" size="small" label variant="tonal" color="warning" class="ms-2" prepend-icon="mdi-cloud-download-outline" :title="$t('quickAdd.cdnDownlink')">{{ item.cdn.domain }}:{{ item.cdn.port }}</v-chip>
    </template>
    <template #item.listen="{ item }">
      <bdi dir="ltr" class="list-mono listen-value">{{ listenAddress(item) }}</bdi>
    </template>
    <template #item.flow="{ item }">
      <FlowLinks :id="item.id" :tag="item.tag" entry
        :sing="(item.core_type||'sing-box')==='sing-box'?entryLinks.get(item.tag)||[]:undefined"
        :xray="item.core_type==='xray' && Data().routing && !Data().controllerMode.singbox_only?xrayLinks.get(item.tag)||[]:undefined"/>
    </template>
    <template #item.users="{ item }">
      <span :title="item.users?.length ? item.users.join('\n') : undefined">{{ item.users?.length ?? '-' }}</span>
    </template>
    <template #item.online="{ item }">
      <span class="list-status" :class="{ 'list-status--on': onlineTags.has(item.tag) }">{{ onlineTags.has(item.tag) ? $t('online') : $t('list.idle') }}</span>
      <div class="list-sub"><router-link class="check-stamp" :to="checksLink(item.id)" :aria-label="$t('review.lastProbe') + ' · ' + item.tag"><v-icon icon="mdi-pulse" size="13"/> {{ lastCheck(item.id)==='—'?$t('flow.probeLink'):lastCheck(item.id) }}</router-link></div>
    </template>
    <template #item.actions="{ item }">
      <div class="list-ops">
        <v-btn size="small" variant="text" color="primary" prepend-icon="mdi-tune-variant" :aria-label="$t('networkCenter.advancedFor', {tag:item.tag})" @click="showModal(item.id,true)">{{ $t('advancedConfig.title') }}</v-btn>
        <v-btn size="small" variant="text" color="primary" @click="showModal(item.id)">{{ $t('actions.edit') }}</v-btn>
        <v-menu>
          <template #activator="{ props }">
            <v-btn v-bind="props" icon="mdi-dots-vertical" variant="text" size="small" :title="$t('ops.more')" :aria-label="$t('ops.more')+' · '+item.tag" :loading="cloneLoadingId === item.id" />
          </template>
          <v-list density="compact">
            <v-list-item prepend-icon="mdi-content-copy" :title="$t('actions.clone')" @click="clone(item.id)" />
            <v-list-item v-if="trafficEnabled" prepend-icon="mdi-chart-timeline-variant" :title="$t('list.traffic')" @click="showStats(item.tag)" />
            <v-list-item prepend-icon="mdi-delete-outline" base-color="error" :title="$t('actions.del')" @click="requestDelete(item)" />
          </v-list>
        </v-menu>
      </div>
    </template>
  </v-data-table>
</template>

<script lang="ts" setup>
import { isOpenWrtLite } from '@/utils/panelRoles'
import ResourceName from '@/components/ResourceName.vue'
import { defineAsyncComponent } from 'vue'
import FlowLinks from '@/components/routing/FlowLinks.vue'
import FlowFilters from '@/components/routing/FlowFilters.vue'
import {ruleLinks} from '@/utils/routing'
import ListEmpty from '@/components/ListEmpty.vue'
import { Button } from '@/components/ui/button'
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from '@/components/ui/card'
import { Icons } from '@/components/ui/icons'
import ListToolbar from '@/components/ListToolbar.vue'
import DeleteConfirm from '@/components/DeleteConfirm.vue'
import {onMounted} from 'vue'
import {useRoute, useRouter} from 'vue-router'
import type { Client } from '@/types/clients'
import type {Wan} from '@/utils/autoVless'
import Data from '@/store/modules/data'
import HttpUtils from '@/plugins/httputil'
import { Config } from '@/types/config'
import { computed, ref, watch } from 'vue'
import { useListFocus, useStackedList } from '@/utils/listTable'
import { CoreTypes, createInbound, Inbound } from '@/types/inbounds'
import RandomUtil from '@/plugins/randomUtil'
import { i18n } from '@/locales'
import { push } from 'notivue'
import { fetchBackendObject } from '@/utils/backend'
import { compatibleCores, protocolCores, manualProtocols, quickProtocols, type QuickAddCreatedItem, type QuickAddResponse } from '@/utils/quickAddDraft'
import { useInboundChecks } from '@/utils/inboundChecks'
const QuickAdd = defineAsyncComponent(() => import('@/layouts/modals/QuickAdd.vue'))
const AutoVless = defineAsyncComponent(() => import('@/components/AutoVless.vue'))
const EntryQr = defineAsyncComponent(() => import('@/components/EntryQr.vue'))
const InboundVue = defineAsyncComponent(() => import('@/layouts/modals/Inbound.vue'))
const Stats = defineAsyncComponent(() => import('@/layouts/modals/Stats.vue'))
const RelayPool = defineAsyncComponent(() => import('@/layouts/modals/RelayPool.vue'))



const appConfig = computed((): Config => {
  return <Config> Data().config
})

const inbounds = computed((): Inbound[] => {
  return <Inbound[]> Data().inbounds
})

const tlsConfigs = computed((): any[] => {
  return <any[]> Data().tlsConfigs
})

const inTags = computed((): string[] => {
  return [...inbounds.value?.map(i => i.tag), ...Data().endpoints?.filter((e:any) => e.listen_port > 0).map((e:any) => e.tag)]
})

const onlineTags = computed(() => new Set<string>(Data().onlines.inbound ?? []))
const trafficEnabled = computed(() => Data().enableTraffic)

const pageSizeOptions = [20, 40, 80]
const savedPageSize = Number(localStorage.getItem('inboundsPageSize'))
const itemsPerPage = ref([...pageSizeOptions, -1].includes(savedPageSize) ? savedPageSize : 20)
const currentPage = ref(1)
const inboundQuery = ref('')
const entryFilter=ref('')
const focused = useListFocus(inboundQuery,()=>{entryFilter.value=''})
const stackedList = useStackedList()
const pageSizeItems = computed(() => [
  ...pageSizeOptions.map(value => ({ value, title: String(value) })),
  { value: -1, title: i18n.global.t('list.all') },
])
const { lastCheck, checksLink } = useInboundChecks(0)
const inboundHeaders = computed(() => [
  { title: i18n.global.t('objects.tag'), key: 'tag' },
  { title: i18n.global.t('list.protocol'), key: 'type' },
  { title: i18n.global.t('list.listen'), key: 'listen', sortable: false },
  { title: i18n.global.t('flow.users'), key: 'users', sortable: false },
  { title: i18n.global.t('list.status'), key: 'online', sortable: false },
  { title: i18n.global.t('flow.rule'), key: 'flow', sortable: false },
  { title: i18n.global.t('list.actions'), key: 'actions', sortable: false },
])
const listenAddress = (item: any) => {
  const host = String(item.listen || '')
  const port = item.listen_port ?? ''
  const range = item.hop_ports>1 ? '–'+(Number(port)+item.hop_ports-1) : ''
  return (host.includes(':') ? '['+host+']' : host)+':'+port+range
}

const entryLinks=computed(()=>ruleLinks(Data().config.route?.rules||[],'inbound'))
const xrayLinks=computed(()=>ruleLinks(Data().routing?.xray||[],'inbound'))
const matchesEntry=(item:any,key:string)=>{
  switch(key) {
    case '':return true
    case 'online':return onlineTags.value.has(item.tag)
    case 'linked':return entryLinks.value.has(item.tag)||xrayLinks.value.has(item.tag)||!!bindings.value[item.id]
    case 'tls':return item.tls_id>0 || !!item.cloudflare
    default:return (item.core_type || 'sing-box')===key
  }
}
const firstEntry = computed(() => Data().revision !== null && !inbounds.value.length && !inboundQuery.value && !entryFilter.value && !focused.value)
const starterIcons: Record<string, typeof Icons.Zap> = {
  vless:Icons.ShieldCheck, hysteria2:Icons.Gauge, shadowsocks:Icons.KeyRound, mixed:Icons.Network,
}
const starters = Object.keys(starterIcons).flatMap(key => quickProtocols.filter(p => p.value===key && p.cores.some(c=>c.value===CoreTypes.SingBox)))
const entryFilters=computed(()=>{
  const t=i18n.global.t
  const cores=[...new Set(inbounds.value.map(i=>i.core_type || 'sing-box'))]
  return [['',t('flow.all')],...cores.map(c=>[c,c==='xray'?'Xray':c]),['online',t('flow.online')],['tls','TLS'],['linked',t('flow.linked')]]
    .map(([key,title])=>({key,title,count:inbounds.value.filter(e=>matchesEntry(e,key)).length}))
})
const filteredInbounds = computed<any[]>(() => {
  if (focused.value) return inbounds.value.filter(row=>row.id === focused.value)
  const query = (inboundQuery.value || '').trim().toLocaleLowerCase()
  const port=Number(query)
  return inbounds.value.filter((item: any) => matchesEntry(item,entryFilter.value) && (!query ||
    (item.hop_ports>1 && Number.isInteger(port) && port>=item.listen_port && port<Number(item.listen_port)+item.hop_ports) ||
    [item.tag,item.core_type || 'sing-box',item.type,listenAddress(item),item.cloudflare?.domain,item.cdn?.domain,
      bindings.value[item.id],...(item.users??[])].some(value=>String(value??'').toLocaleLowerCase().includes(query))))
})

watch(entryFilter,k=>{ if(k && focused.value) inboundQuery.value='' })
watch([inboundQuery,entryFilter], () => {currentPage.value=1})
watch(itemsPerPage, (value) => {
  localStorage.setItem('inboundsPageSize', String(value))
  currentPage.value = 1
})

const modal = ref({
  initialType: '',
  visible: false,
  id: 0,
})

const relayModal = ref({ visible: false })

const deleteDialog = ref({
  visible: false,
  loading: false,
  id: 0,
  tag: '',
})

const openSettings = ref(false)
const showModal = async (id: number, settings=false, initialType='') => {
  if (!id && Data().revision === null) await Data().loadData()
  await loadLocalCores()
  if (initialType && !manualProtocols.some(p=>p.value===initialType && protocolCores(availableCores.value,xrayMissing.value,p.value).includes(p.core))) {
    push.error({message:i18n.global.t('networkCenter.unavailable')})
    return
  }
  openSettings.value=settings
  modal.value.initialType = initialType
  modal.value.id = id
  modal.value.visible = true
}
const xrayCheck = ref<{ visible: boolean, loading: boolean, result: any }>({
  visible: false,
  loading: false,
  result: null,
})

const runXrayCheck = async () => {
  xrayCheck.value.loading = true
  try {
    const msg = await HttpUtils.get('api/checkXray')
    xrayCheck.value.result = msg.success ? msg.obj : { healthy: false, error: msg.msg }
  } catch (error: any) {
    xrayCheck.value.result = { healthy: false, error: error?.message || i18n.global.t('xray.checkFailed') }
  } finally {
    xrayCheck.value.loading = false
  }
}

const openXrayCheck = () => {
  xrayCheck.value.visible = true
  runXrayCheck()
}

// Detect cores actually available on this host (OpenWrt Lite is sing-box only).
const availableCores = ref<string[]>([CoreTypes.SingBox])
const loadLocalCores = async () => {
  if (isOpenWrtLite) return
  try {
    const { xry, hy2 } = await fetchBackendObject<any>('api/status?r=xry')
    xrayMissing.value=xry?.missing_protocols??[]
    availableCores.value = [
      CoreTypes.SingBox,
      ...(!xry?.disabled && xry?.binary_available ? [CoreTypes.Xray] : []),
      ...(hy2?.available ? [CoreTypes.Hysteria] : []),
    ]
  } catch {
    // A failed status request cannot establish that optional cores are installed.
    availableCores.value = [CoreTypes.SingBox]
  }
}
const xrayMissing=ref<string[]>([])
const closeModal = () => {
  modal.value.visible = false
}

let deleteRevision: number | null = null
const requestDelete = (item: Inbound) => {
  deleteRevision = Data().revision
  deleteDialog.value.id = item.id
  deleteDialog.value.tag = item.tag
  deleteDialog.value.visible = true
}

const confirmDelete = async () => {
  if (!deleteDialog.value.id || !deleteDialog.value.tag) return
  deleteDialog.value.loading = true
  try {
    const success = await Data().save('inbounds', 'del', deleteDialog.value.tag, undefined, deleteRevision)
    if (success) deleteDialog.value.visible = false
  } finally {
    deleteDialog.value.loading = false
  }
}

const cloneLoadingId = ref(0)

const clone = async (id: number) => {
  cloneLoadingId.value = id
  try {
    const inboundArray = await Data().loadInbounds([id])
    const inbound = inboundArray[0]
    if (!inbound) return
    const newTag = inbound.type + "-" + RandomUtil.randomSeq(3)
    const newInbound = createInbound(inbound.type, { ...inbound,
      id: 0,
      tag: newTag,
      listen_port: RandomUtil.randomIntRange(10000, 60000),
    })
    await Data().save("inbounds", "new", newInbound)
  } finally {
    cloneLoadingId.value = 0
  }
}

const localHost = location.hostname.replace(/^\[|\]$/g, '')
const quickLaunch=ref<{protocol?:string,engine?:string}|null>(null)
const openQuickAdd = async (protocol?:string, engine?:string) => {
  if (Data().revision === null) await Data().loadData()
  await loadLocalCores()
  if (protocol && !compatibleCores(protocol,protocolCores(availableCores.value,xrayMissing.value,protocol)).length) {
    push.error({message:i18n.global.t('networkCenter.unavailable')})
    return
  }
  quickLaunch.value={protocol,engine}
}
const showCreated=(items:QuickAddCreatedItem[])=>{
  qr.value=items.map(c=>({user:c.client_id,entry:c.id,tag:c.tag,link:c.link}))
}
async function submitQuick(data:Record<string,unknown>) {
  try {
    return await fetchBackendObject<QuickAddResponse>('api/inbounds/quick-add',{
      method:'POST',body:JSON.stringify({...data,public_host:localHost}),
    })
  } finally {
    await Data().loadData()
  }
}
const quickRoute=useRoute()
const router = useRouter()
const autoExit = ref<number | null>(null)
const batchImport = ref(false)
const bindings = ref<Record<number,string>>({})
const entryUsers = computed(()=>{
  const byEntry=new Map<number,Client[]>()
  for(const c of Data().clients as Client[]){
    if (!c.enable || !c.id) continue
    for(const id of c.inbounds??[]){
      const users=byEntry.get(id)??[]
      users.push(c)
      byEntry.set(id,users)
    }
  }
  return byEntry
})
const qr = ref<{user?: number, entry?: number, tag: string, name?:string,link?:string}[]>([])
function openEntryQr(item: Inbound) {
  qr.value = (entryUsers.value.get(item.id)??[]).map(c=>({user:c.id,name:c.name,entry:item.id,tag:item.tag}))
}
async function loadBindings() {
  if (!Data().controllerMode.can_control) return
  try {
    const wan = await fetchBackendObject<Wan>('api/sdwan')
    const names = new Map(wan.landing_exits?.map(o => [o.id,o.tag]))
    bindings.value = wan.settings.enabled ? Object.fromEntries((wan.settings.landings ?? []).map(b => [b.inbound_id,names.get(b.outbound_id) || '—'])) : {}
  } catch { bindings.value = {} }
}
onMounted(loadBindings)
watch(() => quickRoute.query.create, action => {
  if (action==='manual' && typeof quickRoute.query.protocol==='string') {
    void showModal(0,false,quickRoute.query.protocol)
  } else if (action==='quick' || (action==='hy2' && !isOpenWrtLite)) {
    void openQuickAdd(action==='hy2'?'hysteria2':String(quickRoute.query.protocol??''),String(quickRoute.query.engine??''))
  } else if ((action==='auto' || action==='batch') && Data().controllerMode.can_control) {
    batchImport.value = action==='batch'
    autoExit.value = Number(quickRoute.query.exit) || 0
  } else return
  const {create,exit,engine,protocol,...query} = quickRoute.query
  void router.replace({query})
}, {immediate:true})


const stats = ref({
  visible: false,
  resource: "inbound",
  tag: "",
})

const showStats = (tag: string) => {
  stats.value.tag = tag
  stats.value.visible = true
}
const closeStats = () => {
  stats.value.visible = false
}
</script>

<style scoped>
.entry-start {container-type:inline-size;gap:18px;box-shadow:var(--ui-shadow)}
.entry-start h2 {margin:0;font-size:1.2rem;letter-spacing:-.025em}
.entry-start p {margin:0;line-height:1.5}
.entry-options {display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}
.entry-options button {
  min-width:0;gap:14px;height:auto;justify-content:flex-start;padding:18px;text-align:start;
  line-height:1.55;white-space:normal;color:var(--ui-secondary);font-weight:400;
}
.entry-options button:hover {border-color:var(--ui-tertiary)}
.entry-glyph {display:grid;place-items:center;width:38px;height:38px;flex:none;border:1px solid var(--ui-separator);border-radius:var(--ui-radius-control);color:var(--ui-label);background:var(--ui-surface)}
.entry-options button>svg {margin-inline-start:auto}
.entry-options span {overflow-wrap:anywhere}
.entry-options strong {display:block;color:var(--ui-label);font-size:.98rem;font-weight:600;margin-bottom:3px}
:dir(rtl) .entry-options button>svg {transform:scaleX(-1)}
@container(max-width:640px) {
  .entry-start > div {padding-inline:15px}
  .entry-options {grid-template-columns:minmax(0,1fr);gap:0}
  .entry-options button {gap:11px;padding:14px 0;background:transparent;border:0;box-shadow:none;border-radius:0}
  .entry-options button+button {border-top:1px solid var(--ui-separator)}
  .entry-glyph {width:34px;height:34px}
}
.xray-capability-groups {
  display: grid;
  gap: 12px;
}

.xray-capability-title {
  margin-bottom: 6px;
  color: rgba(var(--v-theme-on-surface), 0.65);
  font-size: 12px;
  font-weight: 600;
}

.xray-capabilities {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}


</style>
