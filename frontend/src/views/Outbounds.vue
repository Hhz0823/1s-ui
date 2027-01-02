<template>
  <OutboundVue v-if="modal.visible"
    v-model="modal.visible"
    :visible="modal.visible"
    :open-settings="openSettings"
    :id="modal.id"
    :data="modal.data"
    :tags="outboundTags"
    :initial-type="modal.initialType"
    @close="closeModal"
  />
  <OutboundBulk v-if="bulkModal.visible"
    v-model="bulkModal.visible"
    :visible="bulkModal.visible"
    :outboundTags="outboundTags"
    @close="closeBulkModal"
  />
  <RelayPool v-if="showSocksImport" :visible="showSocksImport" socks-import @close="showSocksImport = false" />
  <EndpointVue v-if="endpointModal.visible"
    v-model="endpointModal.visible"
    :visible="endpointModal.visible"
    :open-settings="openSettings"
    :id="endpointModal.id"
    :data="endpointModal.data"
    :tags="endpointTags"
    @close="closeEndpointModal"
  />
  <Stats v-if="stats.visible"
    v-model="stats.visible"
    :visible="stats.visible"
    :resource="stats.resource"
    :tag="stats.tag"
    @close="closeStats"
  />
  <DeleteConfirm v-model="deleteDialog.visible" :target="deleteDialog.tag" :loading="deleteDialog.loading" @confirm="confirmDelete" />
  <v-dialog :model-value="!!group" max-width="580" scrollable @update:model-value="!$event && (group=null)">
    <v-card v-if="group">
      <v-card-title class="d-flex align-center justify-space-between">
        <span class="text-truncate">{{group.tag}}</span>
        <v-btn icon="mdi-refresh" variant="text" size="small" :loading="group.busy" :aria-label="t('flow.refresh')" @click="readGroup(group)"/>
      </v-card-title>
      <v-card-text>
        <p class="text-body-2 text-medium-emphasis mb-3">{{t('flow.groupHint')}}</p>
        <v-alert v-if="group.error" type="warning" variant="tonal" density="compact">{{group.error}}</v-alert>
        <template v-if="group.live">
          <div v-for="member in group.live.Members" :key="member" class="live-member">
            <div><strong>{{member}}</strong>
              <div class="member-tags mt-1">
                <v-chip v-if="member===group.selected" size="small">{{t('types.lb.defaultOut')}}</v-chip>
                <v-chip v-if="member===group.live.TCP" size="small" color="primary">{{t('flow.current')}} TCP</v-chip>
                <v-chip v-if="member===group.live.UDP" size="small" color="success">{{t('flow.current')}} UDP</v-chip>
              </div>
            </div>
            <small v-if="group.live.Delays[member]?.Time" :title="new Date(group.live.Delays[member].Time).toLocaleString()">{{group.live.Delays[member].Delay}} ms</small>
            <small v-else>{{t('flow.noRecord')}}</small>
            <v-btn v-if="group.type==='selector' && member!==group.selected" color="primary" size="small" variant="text" @click="asDefault(member)">{{t('flow.setDefault')}}</v-btn>
          </div>
        </template>
      </v-card-text>
      <v-card-actions><v-spacer/><v-btn @click="group=null">{{t('flow.close')}}</v-btn></v-card-actions>
    </v-card>
  </v-dialog>
  <ListToolbar v-model="query" class="resource-tools outbounds-tools" :search-label="t('flow.searchGroup')">
    <Button @click="showModal(0)"><Icons.Plus/>{{ $t('actions.add') }}</Button>
    <v-menu location="bottom start">
      <template #activator="{props}"><Button v-bind="props" variant="outline"><Icons.Network/>{{t('flow.newGroup')}}<Icons.ChevronDown/></Button></template>
      <v-list density="compact" nav>
        <v-list-item prepend-icon="mdi-tune" :title="t('flow.newManual')" @click="showModal(0,false,'selector')"/>
        <v-list-item prepend-icon="mdi-speedometer" :title="t('flow.newAuto')" @click="showModal(0,false,'urltest')"/>
      </v-list>
    </v-menu>
    <Button variant="outline" @click="showBulkModal"><Icons.ListPlus/>{{t('list.import')}}</Button>
    <v-menu>
      <template #activator="{props}"><Button v-bind="props" :aria-busy="creatingWarp" :disabled="creatingWarp" variant="outline"><Icons.LoaderCircle v-if="creatingWarp" class="cn:motion-safe:animate-spin"/>{{ t('ops.more') }}<Icons.ChevronDown/></Button></template>
      <v-list density="compact">
        <v-list-item v-if="Data().controllerMode.can_control" prepend-icon="mdi-lan-connect" :title="t('topo.batchTitle')" to="/inbounds?create=batch"/>
        <v-list-item prepend-icon="mdi-cloud-sync" :title="$t('actions.addWarp')" :subtitle="$t('out.warpSafeTip')" :disabled="creatingWarp" @click="createWarpOutbound" />
        <v-list-item prepend-icon="mdi-shuffle-variant" :title="$t('relay.importVless')" @click="showSocksImport = true" />
      </v-list>
    </v-menu>
    <Button v-if="testingAll" variant="outline" class="cn:text-destructive" :disabled="stopping" @click="stopping=true"><Icons.Square/>{{t('flow.stop')}} · {{completed}}/{{total}}</Button>
    <Button v-else variant="outline" :disabled="!filteredRows.length || checking" @click="checkAllOutbounds"><Icons.Gauge/>{{t('fleet.signals.test',{n:filteredRows.length})}}</Button>
  </ListToolbar>
  <div class="exit-tools">
    <FlowFilters v-model="exitFilter" :items="exitFilters" />
    <IpCheckTarget v-model="ipTarget" compact latency :disabled="testingAll || checking" @update:model-value="clearChecks"/>
  </div>
  <div v-if="hasResults" class="test-results">
    <div class="telemetry-filters">
      <button v-for="key in testFilters" :key="key" type="button" :data-state="key" :aria-pressed="testFilter===key"
        @click="testFilter=testFilter===key?'all':key">
        {{t('fleet.signals.'+key)}} <b>{{testCounts[key]}}</b>
      </button>
    </div>
    <v-spacer/>
    <v-btn prepend-icon="mdi-sort-clock-ascending-outline" :aria-pressed="lowDelay" :color="lowDelay?'primary':undefined" size="small" variant="tonal"
      @click="sortBy=[];lowDelay=!lowDelay">{{ t('fleet.signals.delay') }}</v-btn>
    <v-btn variant="text" size="small" :disabled="checking || testingAll" @click="clearChecks">{{ t('fleet.signals.clearTests') }}</v-btn>
  </div>
  <v-data-table
    v-model:page="page" v-model:sort-by="sortBy"
    class="list-table resource-table outbounds-table"
    :headers="headers"
    :hide-default-footer="!filteredRows.length"
    :items="filteredRows"
    item-value="key"
    v-model:items-per-page="itemsPerPage"
    :items-per-page-options="pageSizeItems"
    :mobile="stackedList"
    :hide-default-header="stackedList"
    :no-data-text="$t('noData')"
    hover
  >
    <template #no-data>
      <ListEmpty kind="exit" icon="mdi-logout" action="list.import" :filtered="!!(exitFilter || testFilter!=='all' || (query || '').trim())"
        @clear="query='';exitFilter='';testFilter='all'" @create="showBulkModal"/>
    </template>
    <template #item.tag="{ item }">
      <ResourceName :name="item.tag" icon="mdi-arrow-top-right" @click="item.kind === 'warp' ? showEndpointModal(item.id) : showModal(item.id)" />
      <span v-if="item.isDefault" class="list-sub d-block">{{t('flow.fallback')}}</span>
      <span v-if="item.detour" class="list-sub d-block">{{t('flow.via')}} {{item.detour}}</span>
    </template>
    <template #item.type="{ item }">
      <v-chip size="small" label variant="tonal" :color="item.kind === 'warp' ? 'info' : 'primary'">{{ item.kind === 'warp' ? 'WARP' : item.type==='xray' ? 'Xray · '+item.native : item.type }}</v-chip>
      <span v-if="item.tls==='on'" class="list-sub ms-1 text-success"><v-icon icon="mdi-lock-outline" size="14"/>TLS</span>
    </template>
    <template #item.address="{ item }">
      <div v-if="item.members" class="member-tags list-mono" :title="item.members.join(', ')">
        <v-chip v-for="member in item.members.slice(0,3)" :key="member" size="small" label :color="member===item.selected?'primary':undefined"
          :prepend-icon="member===item.selected?'mdi-star-outline':undefined">{{member}}</v-chip>
        <small v-if="item.members.length>3">+{{item.members.length-3}}</small>
        <v-btn size="small" variant="text" color="primary" prepend-icon="mdi-pulse" @click="readGroup(item)">{{t('flow.groupState')}}</v-btn>
      </div>
      <div v-else class="list-mono">{{ item.type==='direct'?t('flow.direct'):item.address }}</div>
      <div v-if="item.kind === 'warp'" class="list-sub">{{ $t('types.wg.localIp') }}: {{ item.local }}</div>
      <div v-if="formatWarpTrace(item.tag) !== '-'" class="list-sub">{{ $t(item.kind==='warp'?'out.warpExit':'proxyMonitor.exit') }}: {{ formatWarpTrace(item.tag) }}</div>
    </template>
    <template #item.flow="{ item }">
      <FlowLinks :id="item.id" :tag="item.tag" :endpoint="item.kind==='warp'" :sing="exitLinks.get(item.tag)||[]"
        :xray="item.xray?xrayLinks.get(item.tag)||[]:undefined"/>
    </template>
    <template #item.online="{ item }">
      <span class="list-status" :class="{ 'list-status--on': item.online }">{{ item.online ? $t('online') : $t('list.idle') }}</span>
    </template>
    <template #item.delay="{ item }">
      <div class="list-delay" :title="checkTitle(item.tag)">
        <v-progress-circular v-if="checkResults[item.tag]?.loading" indeterminate size="16" width="2" />
        <template v-else-if="checkResults[item.tag]">
          <span v-if="checkResults[item.tag].success" class="text-success">{{ checkResults[item.tag].data?.Delay }} {{ $t('date.ms') }}</span>
          <span v-else class="text-error" :title="checkResults[item.tag].errorMessage || $t('failed')">{{ $t('failed') }}</span>
        </template>
        <v-btn
          size="small"
          variant="text"
          icon="mdi-speedometer"
          :title="item.kind === 'warp' ? $t('out.warpTrace') : $t('actions.test')"
          :aria-label="$t('actions.test')+' · '+item.tag" :disabled="testingAll||checkResults[item.tag]?.loading"
          @click="checkExit(item)"
        />
      </div>
    </template>
    <template #item.actions="{ item }">
      <div class="list-ops">
        <v-btn v-if="Data().controllerMode.can_control && item.type==='socks' && String(item.version || '5')==='5'" size="small" color="primary" variant="tonal"
          :to="{path:'/inbounds',query:{create:'auto',exit:item.id}}" :aria-label="$t('topo.autoVless')+' · '+item.tag">{{ $t('topo.autoVless') }}</v-btn>
        <v-btn v-if="item.type!=='tsubasa'" size="small" variant="text" color="primary" prepend-icon="mdi-tune-variant" :aria-label="$t('networkCenter.advancedFor', {tag:item.tag})" @click="item.kind === 'warp' ? showEndpointModal(item.id,true) : showModal(item.id,true)">{{ $t('advancedConfig.title') }}</v-btn>
        <v-btn size="small" variant="text" color="primary" @click="item.kind === 'warp' ? showEndpointModal(item.id) : showModal(item.id)">{{ $t('actions.edit') }}</v-btn>
        <v-menu>
          <template #activator="{props}"><v-btn v-bind="props" icon="mdi-dots-vertical" variant="text" size="small" :aria-label="t('ops.more')+' · '+item.tag"/></template>
          <v-list density="compact">
            <v-list-item v-if="Data().enableTraffic" prepend-icon="mdi-chart-timeline-variant" :title="t('list.traffic')" @click="showStats(item.tag, item.kind==='warp'?'endpoint':'outbound')"/>
            <v-list-item prepend-icon="mdi-delete-outline" base-color="error" :title="t('actions.del')" @click="requestDelete(item)"/>
          </v-list>
        </v-menu>
      </div>
    </template>
  </v-data-table>
</template>

<script lang="ts" setup>
import { Button } from '@/components/ui/button'
import { Icons } from '@/components/ui/icons'
import ResourceName from '@/components/ResourceName.vue'
import { defineAsyncComponent } from 'vue'
import ListEmpty from '@/components/ListEmpty.vue'
import ListToolbar from '@/components/ListToolbar.vue'
import DeleteConfirm from '@/components/DeleteConfirm.vue'
import Data from '@/store/modules/data'
import IpCheckTarget from '@/components/IpCheckTarget.vue'
import HttpUtils from '@/plugins/httputil'
import RandomUtil from '@/plugins/randomUtil'
import { Outbound } from '@/types/outbounds'
import { Endpoint, EpTypes, createEndpoint } from '@/types/endpoints'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import {useRoute,useRouter} from 'vue-router'
import FlowLinks from '@/components/routing/FlowLinks.vue'
import FlowFilters from '@/components/routing/FlowFilters.vue'
import {fetchBackendObject} from '@/utils/backend'
import {compareMetric,testFilters} from '@/utils/proxyPanel'
import {ruleLinks,values} from '@/utils/routing'
import { hostPort, matchesQuery, useStackedList, useListTable, useListFocus } from '@/utils/listTable'
import { i18n } from '@/locales'

const OutboundVue = defineAsyncComponent(() => import('@/layouts/modals/Outbound.vue'))
const RelayPool = defineAsyncComponent(() => import('@/layouts/modals/RelayPool.vue'))
const OutboundBulk = defineAsyncComponent(() => import('@/layouts/modals/OutboundBulk.vue'))
const EndpointVue = defineAsyncComponent(() => import('@/layouts/modals/Endpoint.vue'))
const Stats = defineAsyncComponent(() => import('@/layouts/modals/Stats.vue'))


interface CheckResult {
  loading?: boolean
  time?:number
  success: boolean
  data?: { OK?: boolean; Delay?: number; Error?: string; IP?: string; Colo?: string; Loc?: string; Warp?: string } | null
  errorMessage?: string
}

const showSocksImport = ref(false)
const checkResults = ref<Record<string, CheckResult>>(Object.create(null))
const ipTarget=ref('')
const checking=computed(()=>Object.values(checkResults.value).some(r=>r.loading))
const hasResults=computed(()=>Object.keys(checkResults.value).length>0)
const lowDelay=ref(false)
const testFilter=ref<typeof testFilters[number]>('all')
const page=ref(1)
const sortBy=ref<{key:string,order?:boolean|'asc'|'desc'}[]>([])
function clearChecks(){
  stopping.value=true
  checkResults.value=Object.create(null)
  testFilter.value='all'
  lowDelay.value=false
}
function checkTitle(tag:string) {
  const check=checkResults.value[tag]
  return check?.time?t('fleet.signals.tested',{time:new Date(check.time).toLocaleString()}):''
}
watch(()=>Data().revision,clearChecks)
watch(sortBy,sort=>{if(sort.length)lowDelay.value=false})
const testingAll=ref(false), stopping=ref(false), completed=ref(0), total=ref(0)
let disposed=false
onBeforeUnmount(()=>{disposed=true;stopping.value=true})
async function checkExit({tag,kind}:{tag:string,kind:string}){
  if(checkResults.value[tag]?.loading) return
  const results=checkResults.value
  results[tag]={...results[tag],loading:true,success:results[tag]?.success||false}
  try {
    const msg=await HttpUtils.get(kind==='warp' || ipTarget.value?'api/checkWarp':'api/checkOutbound',{tag,link:ipTarget.value || undefined})
    if (!disposed && results===checkResults.value) results[tag]={time:Date.now(),success:!!(msg.success && msg.obj?.OK),data:msg.obj,errorMessage:msg.obj?.Error || msg.msg}
  } catch (err) {
    if (!disposed && results===checkResults.value) results[tag]={time:Date.now(),success:false,errorMessage:String(err)}
  }
}
async function checkAllOutbounds(){
  if(testingAll.value || checking.value || !filteredRows.value.length) return
  const queue=filteredRows.value
  total.value=queue.length
  completed.value=0
  stopping.value=false
  testingAll.value=true
  let next=0
  async function worker(){
    while(!stopping.value && next<queue.length){
      await checkExit(queue[next++])
      if(!disposed) completed.value++
    }
  }
  try {await Promise.all(Array.from({length:Math.min(4,queue.length)},worker))}
  finally {if(!disposed) testingAll.value=false}
}

const outbounds = computed((): Outbound[] => {
  return <Outbound[]> Data().outbounds
})

const endpoints = computed((): Endpoint[] => {
  return <Endpoint[]> Data().endpoints
})

const warpEndpoints = computed((): Endpoint[] => {
  return endpoints.value.filter((e: any) => e.type === EpTypes.Warp)
})

const endpointTags = computed((): string[] => {
  return endpoints.value?.map((e: any) => e.tag) ?? []
})

const outboundTags = computed((): string[] => {
  return [...outbounds.value?.map((o: Outbound) => o.tag), ...endpointTags.value]
})

const onlines = computed(() => {
  return Data().onlines.outbound?? []
})

const endpointOnlines = computed(() => {
  return [...(Data().onlines.inbound ?? []), ...(Data().onlines.outbound ?? [])]
})

const modal = ref({
  initialType:'',
  visible: false,
  id: 0,
  data: "",
})

const t = i18n.global.t
const stackedList = useStackedList()
const query = ref('')
const {itemsPerPage,pageSizeItems}=useListTable('outboundsPageSize')
const headers = computed(() => [
  { title: t('objects.tag'), key: 'tag' },
  { title: t('list.type'), key: 'type' },
  { title: t('list.server'), key: 'address', sortable: false },
  { title: t('flow.rule'), key: 'flow', sortable: false },
  { title: t('list.status'), key: 'online', sortable: false },
  { title: t('out.delay'), key: 'delay', sortable: false },
  { title: t('list.actions'), key: 'actions', sortable: false },
])

const sharedExits=computed(()=>new Set(Data().controllerMode.singbox_only?[]:Data().routing?.exits||[]))
const defaultExit=computed(()=>Data().config.route?.final||outbounds.value[0]?.tag)
const exitLinks=computed(()=>ruleLinks(Data().config.route?.rules||[],'outbound'))
const xrayLinks=computed(()=>ruleLinks(Data().routing?.xray||[],'outbound'))

function nativeAddress(c?:Record<string,any>){
  const peer=c?.settings?.vnext?.[0] || c?.settings?.servers?.[0] || c?.settings
  return peer?.address ? hostPort(peer.address,peer.port) : '—'
}
// Outbounds and WARP endpoints share one table.
const rows = computed(() => [
  ...outbounds.value.map((item: any) => ({
    key: 'out-' + item.tag,
    kind: 'outbound',
    version: item.version,
    id: item.id,
    tag: item.tag,
    type: item.type,
    native: item.config?.protocol,
    address: item.type==='xray'? nativeAddress(item.config):hostPort(item.server, item.server_port),
    members:['selector','urltest'].includes(item.type)?values(item.outbounds):undefined,
    selected:item.type==='selector'?item.default || values(item.outbounds)[0]:undefined,
    detour:item.detour,xray:sharedExits.value.has(item.id),isDefault:defaultExit.value===item.tag,
    local: '',
    tls: Object.hasOwn(item, 'tls') ? (item.tls?.enabled ? 'on' : 'off') : '',
    online: onlines.value.includes(item.tag),
  })),
  ...warpEndpoints.value.map((item: any) => ({
    key: 'warp-' + item.tag,
    kind: 'warp',native:'',
    version: '',
    id: item.id,
    tag: item.tag,
    type: 'warp',
    address: formatEndpointPeer(item),
    members:undefined,selected:undefined,detour:(item as any).detour,xray:false,isDefault:defaultExit.value===item.tag,
    local: formatEndpointAddress(item),
    tls: '',
    online: endpointOnlines.value.includes(item.tag),
  })),
])

const exitFilter=ref('')
const focus=useListFocus(query,()=>{exitFilter.value='';testFilter.value='all'})
const matchesExit=(item:typeof rows.value[number],key:string)=>{
  switch(key){
    case 'groups':return !!item.members
    case 'xray':return item.xray
    case 'online':return item.online
    case 'tls':return item.tls==='on'
    case 'linked':return exitLinks.value.has(item.tag)||xrayLinks.value.has(item.tag)
    default:return true
  }
}
const exitFilters=computed(()=>[['',t('flow.all')],['groups',t('flow.groups')],['online',t('flow.online')],['tls','TLS'],
  ...(!Data().controllerMode.singbox_only && Data().routing?[['xray',t('flow.available')]]:[]),['linked',t('flow.linked')]]
    .map(([key,title])=>({key,title,count:rows.value.filter(o=>matchesExit(o,key)).length})))
const candidates=computed(()=>rows.value.filter(o=>matchesExit(o,exitFilter.value) &&
  (focus.value?o.kind==='outbound' && o.id===focus.value:matchesQuery(query.value,o.tag,o.address,o.type,o.native,o.members,o.detour,checkResults.value[o.tag]?.data?.IP))))
const testState=(tag:string)=>{
  const row=checkResults.value[tag]
  return !row?.time?'untested':row.success?'passed':'failed'
}
const testCounts=computed(()=>{
  const counts={all:candidates.value.length,passed:0,failed:0,untested:0}
  for(const item of candidates.value)counts[testState(item.tag)]++
  return counts
})
const delay=(tag:string)=>checkResults.value[tag]?.success?checkResults.value[tag].data?.Delay:undefined
const filteredRows=computed(()=>{
  const rows=candidates.value.filter(o=>testFilter.value==='all'||testState(o.tag)===testFilter.value)
  return lowDelay.value?rows.sort((a,b)=>compareMetric(delay(a.tag),delay(b.tag))):rows
})
watch([query,exitFilter,testFilter,lowDelay],()=>{page.value=1})

type GroupView={id:number,tag:string,type:string,selected?:string,busy:boolean,error?:string,
  live?:{Members:string[],TCP:string,UDP:string,Delays:Record<string,{Delay:number,Time:string}>}}
const group=ref<GroupView|null>(null)
async function readGroup(item:Pick<GroupView,'id'|'tag'|'type'|'selected'>){
  const {id,tag,type,selected}=item
  group.value={id,tag,type,selected,busy:true}
  const view=group.value
  try {
    const result=await fetchBackendObject<NonNullable<GroupView['live']>>('api/routing/groups/'+id)
    if(view===group.value) view.live=result
  } catch(e){view.error=e instanceof Error?e.message:String(e)}
  finally{view.busy=false}
}
function asDefault(member:string){
  const saved=outbounds.value.find(o=>o.id===group.value?.id && o.type==='selector')
  if(!saved || !values(saved.outbounds).includes(member))return
  group.value=null
  showModal(saved.id)
  modal.value.data=JSON.stringify({...saved,default:member})
}

const deleteDialog = ref({ visible: false, loading: false, kind: 'outbound', tag: '' })
let deleteRevision: number | null = null
const requestDelete = (row: any) => {
  deleteRevision = Data().revision
  deleteDialog.value = { visible: true, loading: false, kind: row.kind, tag: row.tag }
}
const confirmDelete = async () => {
  deleteDialog.value.loading = true
  try {
    const object = deleteDialog.value.kind === 'warp' ? 'endpoints' : 'outbounds'
    if (await Data().save(object, 'del', deleteDialog.value.tag, undefined, deleteRevision)) deleteDialog.value.visible = false
  } finally {
    deleteDialog.value.loading = false
  }
}

const openSettings = ref(false)
const showModal = (id: number, settings=false, initialType='') => {
  modal.value.initialType=initialType
  openSettings.value=settings
  modal.value.id = id
  modal.value.data = id == 0 ? '' : JSON.stringify(outbounds.value.findLast(o => o.id == id))
  modal.value.visible = true
}

const currentRoute=useRoute(),router=useRouter()
watch([()=>currentRoute.query.create,()=>Data().revision],([create,revision])=>{
  if(revision===null || !['xray','proxy'].includes(String(create)))return
  void router.replace({path:'/outbounds',query:{}})
  if(create==='xray' && !Data().routing?.shared)return
  showModal(0,false,create==='xray'?'xray':'socks')
},{immediate:true})
const closeModal = () => {
  modal.value.visible = false
}

const bulkModal = ref({ visible: false })

const showBulkModal = () => {
  bulkModal.value.visible = true
}

const closeBulkModal = () => {
  bulkModal.value.visible = false
}

const endpointModal = ref({
  visible: false,
  id: 0,
  data: "",
})

const showEndpointModal = (id: number, settings=false) => {
  openSettings.value=settings
  endpointModal.value.id = id
  endpointModal.value.data = id == 0 ? '' : JSON.stringify(warpEndpoints.value.findLast((e: any) => e.id == id))
  endpointModal.value.visible = true
}

const closeEndpointModal = () => {
  endpointModal.value.visible = false
}

const creatingWarp = ref(false)

const nextWarpTag = () => {
  let tag = `warp-${RandomUtil.randomSeq(4)}`
  let attempts = 0
  while (outboundTags.value.includes(tag) && attempts < 50) {
    tag = `warp-${RandomUtil.randomSeq(4)}`
    attempts++
  }
  return tag
}

const createWarpOutbound = async () => {
  creatingWarp.value = true
  try {
    const endpoint = createEndpoint(EpTypes.Warp, {
      tag: nextWarpTag(),
      listen_port: 0,
      system: false,
    })
    await Data().save("endpoints", "new", endpoint)
  } finally {
    creatingWarp.value = false
  }
}

const formatEndpointAddress = (endpoint: any) => {
  return endpoint.address?.length > 0 ? endpoint.address.join(', ') : '-'
}

const formatEndpointPeer = (endpoint: any) => {
  const peer = endpoint.peers?.[0]
  if (!peer) return '-'
  return `${peer.address ?? '-'}${peer.port ? ':' + peer.port : ''}`
}

const formatWarpTrace = (tag: string) => {
  const data = checkResults.value[tag]?.data
  if (!data?.IP) return '-'
  const region = [data.Loc, data.Colo].filter(Boolean).join(' / ')
  const warp = data.Warp ? ` · WARP ${data.Warp}` : ''
  return `${data.IP}${region ? ` · ${region}` : ''}${warp}`
}

const stats = ref({
  visible: false,
  resource: "outbound",
  tag: "",
})

const showStats = (tag: string, resource = "outbound") => {
  stats.value.resource = resource
  stats.value.tag = tag
  stats.value.visible = true
}
const closeStats = () => {
  stats.value.visible = false
}
</script>
<style scoped>
.test-results {display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin:0 0 14px}
@media(max-width:600px){
  .test-results .telemetry-filters {width:100%;gap:2px}
  .test-results .telemetry-filters button {flex:auto;padding-inline:5px;gap:4px}
}
.exit-tools {display:flex;align-items:center;gap:10px 16px;flex-wrap:wrap;margin-bottom:14px}
.exit-tools .flow-filters {flex:1 1 auto;margin:0}
.exit-tools .ip-check-target {flex:0 1 228px;max-width:100%;margin-inline-start:auto}
@media(max-width:600px){.exit-tools .ip-check-target {flex-basis:100%}}
.live-member{display:flex;align-items:center;flex-wrap:wrap;gap:9px;padding-block:12px;border-bottom:1px solid var(--ui-separator)}
.live-member>div{flex:1 1 120px;min-width:0;overflow-wrap:anywhere}.live-member small{color:var(--ui-secondary)}
.member-tags{display:flex;align-items:center;flex-wrap:wrap;gap:4px;max-width:265px}
.member-tags :deep(.v-chip__content){display:block;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
</style>
