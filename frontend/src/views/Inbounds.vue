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
  <v-dialog v-model="quickAdd.visible" transition="dialog-bottom-transition" width="min(760px, calc(100vw - 24px))" scrollable>
    <v-card class="rounded-lg">
      <v-card-title class="justify-center text-center">{{ $t('pages.quickAddNode') }}</v-card-title>
      <v-divider></v-divider>
      <v-card-text>
        <v-row>
          <v-col v-if="quickAddPartial.error || quickAddPartial.created.length" cols="12">
            <v-alert type="warning" variant="tonal" density="compact">
              <div v-if="quickAddPartial.created.length" class="font-weight-medium">
                {{ $t('quickAdd.created', { count: quickAddPartial.created.length }) }}
              </div>
              <div v-if="quickAddPartial.error" class="mt-1">{{ quickAddPartial.error }}</div>
              <div v-if="quickAddPartial.created.length" class="d-flex flex-wrap ga-1 mt-2">
                <v-chip v-for="item in quickAddPartial.created" :key="item.id || item.tag" size="x-small" label variant="tonal">
                  {{ item.tag }}:{{ item.port }}
                </v-chip>
              </div>
              <div v-if="toLocalQrItems(quickAddPartial.created).length" class="mt-2">
                <v-btn size="x-small" variant="tonal" color="primary" prepend-icon="mdi-qrcode" @click="qr = toLocalQrItems(quickAddPartial.created)">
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
          <v-col v-if="unavailableDefault" cols="12">
            <v-alert type="warning" variant="tonal" density="compact">{{ $t('nodeCore.fallback') }}</v-alert>
          </v-col>
          <v-col v-if="quickAdd.core_type===CoreTypes.Hysteria" cols="12"><v-alert variant="tonal" type="info" density="compact">{{ $t('topo.hyHint') }}</v-alert></v-col>
          <v-col cols="12" sm="6">
            <v-text-field
              v-model="quickAdd.tag"
              :label="$t('objects.tag')"
              hide-details
              @update:model-value="quickAdd.tagCustomized = true"
            >
              <template v-slot:append-inner>
                <v-icon icon="mdi-refresh" @click="regenerateQuickAdd" style="cursor: pointer;" />
              </template>
            </v-text-field>
          </v-col>
          <v-col cols="6" sm="3">
            <v-text-field
              v-model.number="quickAdd.count" :readonly="quickAddPartial.remaining > 0"
              :label="$t('pages.quickAddCount')"
              type="number"
              min="1"
              :max="maxQuickAddCount"
              hide-details
            ></v-text-field>
          </v-col>
          <v-col cols="6" sm="3">
            <v-text-field
              v-model.number="quickAdd.port"
              :label="$t('in.port')"
              type="number"
              hide-details
            >
              <template v-slot:append-inner>
                <v-icon icon="mdi-refresh" @click="quickAdd.port = RandomUtil.randomIntRange(10000, 60000)" style="cursor: pointer;" />
              </template>
            </v-text-field>
          </v-col>
          <v-col v-if="Number(quickAdd.count)>1" cols="12" class="pt-0 text-body-small text-medium-emphasis">{{ $t('pages.quickAddCountHint') }}</v-col>
          <v-col cols="12" v-if="quickAdd.hasPassword">
            <v-text-field
              v-model="quickAdd.password"
              :type="revealPassword?'text':'password'" autocomplete="new-password"
              :label="$t('types.pw')"
              hide-details
              readonly
            >
              <template v-slot:append-inner>
                <v-btn :icon="revealPassword?'mdi-eye-off':'mdi-eye'" :aria-label="$t('networkCenter.reveal')" size="x-small" variant="text" @click="revealPassword=!revealPassword" />
                <v-btn icon="mdi-refresh" :aria-label="$t('actions.generate')" size="x-small" variant="text" @click="quickAdd.password=randomPasswordForMethod(quickAdd.method)" />
              </template>
            </v-text-field>
          </v-col>
          <v-col cols="12" v-if="quickAdd.hasMethod">
            <v-select
              v-model="quickAdd.method"
              :label="$t('in.ssMethod')"
              :items="shadowsocksMethods"
              @update:model-value="quickAdd.password = randomPasswordForMethod($event)"
              hide-details
            ></v-select>
          </v-col>
          <v-col cols="12" v-if="quickAdd.protocol === 'hysteria2'">
            <Hy2Transport :data="quickAdd.hy2" :listen="quickAdd.advanced.listen" @valid="hyValid=$event" :port="Number(quickAdd.port)" :count="Number(quickAdd.count)" />
          </v-col>
          <NaiveQuickAdd
            v-if="quickAdd.protocol === 'naive'"
            :data="quickAdd.naive"
            :tls-configs="tlsConfigs"
          />
          <VlessQuickAdd
            v-if="quickAdd.protocol === 'vless'"
            v-model:core-type="quickAdd.core_type"
            :data="quickAdd.vless"
            :xray-available="xrayAvailable"
            :port="Number(quickAdd.port)"
          />
          <v-col cols="12">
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
      <v-divider></v-divider>
      <v-card-actions class="quick-add-dialog-actions">
        <v-btn class="quick-add-relay-action" :aria-label="$t('relay.batchCreate')" :title="$t('relay.batchCreate')" color="secondary" variant="tonal" prepend-icon="mdi-ip-network" @click="quickAdd.visible = false; relayModal.visible = true">
          {{ $t('relay.batchCreate') }}
        </v-btn>
        <v-btn color="primary" variant="outlined" @click="quickAdd.visible = false">{{ $t('actions.close') }}</v-btn>
        <v-btn color="primary" variant="tonal" :loading="quickAdd.loading" :disabled="!canSubmitQuick" @click="createQuickNode">{{ quickAddPartial.remaining ? $t('topo.retryNodes', { count: quickAddPartial.remaining }) : $t('actions.save') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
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
  <ListToolbar v-model="inboundQuery" class="resource-tools inbounds-tools" :search-label="$t('inboundList.search')">
    <v-btn color="primary" prepend-icon="mdi-plus" @click="showModal(0)">{{ $t('actions.add') }}</v-btn>
    <v-btn variant="outlined" prepend-icon="mdi-lightning-bolt" @click="openQuickAdd">{{ $t('flow.quick') }}</v-btn>
    <v-btn v-if="Data().controllerMode.can_control" variant="outlined" prepend-icon="mdi-playlist-plus" @click="batchImport=true; autoExit=0">{{ $t('flow.batch') }}</v-btn>
    <v-menu>
      <template #activator="{ props }">
        <v-btn v-bind="props" variant="outlined" append-icon="mdi-chevron-down">{{ $t('ops.more') }}</v-btn>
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
  <FlowFilters v-model="entryFilter" :items="entryFilters"/>
  <v-data-table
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
        @clear="inboundQuery = '';entryFilter=''" @create="openQuickAdd"/>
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
        <v-btn size="small" variant="text" color="primary" prepend-icon="mdi-tune-variant" :aria-label="$t('nodeOptions.forNode', {tag:item.tag})" @click="showModal(item.id,true)">{{ $t('nodeOptions.node') }}</v-btn>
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
import ResourceName from '@/components/ResourceName.vue'
import { defineAsyncComponent } from 'vue'
import FlowLinks from '@/components/routing/FlowLinks.vue'
import FlowFilters from '@/components/routing/FlowFilters.vue'
import {ruleLinks} from '@/utils/routing'
import ListEmpty from '@/components/ListEmpty.vue'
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
import NaiveQuickAdd from '@/components/NaiveQuickAdd.vue'
import { protocolCores, quickProtocols, manualProtocols, compatibleCores, preferredCore, useQuickAddDraft, quickAddPartialInfo, type QuickAddCreatedItem, type QuickAddResponse } from '@/utils/quickAddDraft'
import { useInboundChecks } from '@/utils/inboundChecks'
import Hy2Transport from '@/components/Hy2Transport.vue'
import { hyDraft, hyPayload } from '@/utils/quickAddDraft'
import ProtocolAdvanced from '@/components/ProtocolAdvanced.vue'
import VlessQuickAdd from '@/components/VlessQuickAdd.vue'
import { createNaiveQuickAddOptions, normalizeNaiveServer, parseNaiveExtraHeaders } from '@/types/naive'
import { createVlessQuickAddOptions, normalizeCdnDomain, normalizeRealityServer, vlessCdnVariants } from '@/types/vless'

const AutoVless = defineAsyncComponent(() => import('@/components/AutoVless.vue'))
const EntryQr = defineAsyncComponent(() => import('@/components/EntryQr.vue'))
const InboundVue = defineAsyncComponent(() => import('@/layouts/modals/Inbound.vue'))
const Stats = defineAsyncComponent(() => import('@/layouts/modals/Stats.vue'))
const RelayPool = defineAsyncComponent(() => import('@/layouts/modals/RelayPool.vue'))


const isOpenWrtLite = import.meta.env.VITE_OPENWRT_LITE === 'true'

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
  if (initialType && !manualProtocols.some(p=>p.value===initialType && availableCores.value.includes(p.core))) {
    push.error({message:i18n.global.t('networkCenter.unavailable')})
    return
  }
  openSettings.value=settings
  modal.value.initialType = initialType
  modal.value.id = id
  modal.value.visible = true
}
const quickAdd = ref({
  visible: false,
  core_type: CoreTypes.SingBox,
  protocol: 'mixed',
  tag: '',
  tagCustomized: false,
  count: 1,
  port: RandomUtil.randomIntRange(10000, 60000),
  password: '',
  method: '2022-blake3-aes-256-gcm',
  hy2: hyDraft(RandomUtil.randomSeq(32)),
  hasPassword: false,
  hasMethod: false,
  naive: createNaiveQuickAddOptions(location.hostname),
  advanced: {} as Record<string, any>,
  vless: createVlessQuickAddOptions(),
  loading: false,
})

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
const xrayAvailable = computed(() => availableCores.value.includes(CoreTypes.Xray))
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
const usableCores=computed(()=>protocolCores(availableCores.value,xrayMissing.value,quickAdd.value.protocol))
const protocolOptions = computed(() => quickProtocols.filter(item => item.cores.some(c => protocolCores(availableCores.value,xrayMissing.value,item.value).includes(c.value))))
const coreOptions = computed(() => compatibleCores(quickAdd.value.protocol, usableCores.value))
const defaultCore = computed(() => preferredCore(quickAdd.value.protocol, Data().nodeCores, usableCores.value))
const unavailableDefault = computed(() => Boolean(defaultCore.value) && preferredCore(quickAdd.value.protocol, Data().nodeCores) !== defaultCore.value)
const revealPassword = ref(false)
const quickValid = ref(true), hyValid = ref(true)
const canSubmitQuick = computed(()=>quickValid.value && (quickAdd.value.protocol!=='hysteria2' || hyValid.value))
const quickVariant = computed(()=>quickAdd.value.protocol==='vless'?quickAdd.value.vless.variant:quickAdd.value.protocol==='naive'?quickAdd.value.naive.mode:'')
const clearQuickDrafts = useQuickAddDraft(() => quickAdd.value)
watch([availableCores,xrayMissing], () => {
  if (!protocolOptions.value.some(item => item.value === quickAdd.value.protocol)) {
    quickAdd.value.protocol = protocolOptions.value[0]?.value || 'mixed'
  }
  if (!coreOptions.value.some(item => item.value === quickAdd.value.core_type)) {
    quickAdd.value.core_type = defaultCore.value || coreOptions.value[0]?.value || CoreTypes.SingBox
  }
})
watch(() => quickAdd.value.port, port => {
  if (!quickAdd.value.tagCustomized && port) quickAdd.value.tag = quickAdd.value.protocol + '-' + port
})
watch(() => quickAdd.value.protocol, () => {
  if (defaultCore.value) quickAdd.value.core_type = defaultCore.value
  regenerateQuickAdd(false)
})
watch(() => [quickAdd.value.protocol, quickAdd.value.core_type], ([protocol, core]) => {
  const q = quickAdd.value
  revealPassword.value=false
  q.hasPassword = protocol === 'shadowsocks'
  q.hasMethod = q.hasPassword && core !== CoreTypes.Xray
  if (q.hasPassword && core === CoreTypes.Xray && q.method !== '2022-blake3-aes-256-gcm') {
    q.method = '2022-blake3-aes-256-gcm'
    q.password = randomPasswordForMethod(q.method)
  }
})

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



const shadowsocksMethods = [
  'aes-128-gcm',
  'aes-192-gcm',
  'aes-256-gcm',
  'chacha20-ietf-poly1305',
  'xchacha20-ietf-poly1305',
  '2022-blake3-aes-128-gcm',
  '2022-blake3-aes-256-gcm',
  '2022-blake3-chacha20-poly1305',
]

const maxQuickAddCount = 100

const randomPasswordForMethod = (method: string): string => {
  if (method === '2022-blake3-aes-128-gcm') return RandomUtil.randomShadowsocksPassword(16)
  if (method.startsWith('2022')) return RandomUtil.randomShadowsocksPassword(32)
  return RandomUtil.randomSeq(16)
}

const regenerateQuickAdd = (resetTag = true) => {
  const port = RandomUtil.randomIntRange(10000, 60000)
  if (resetTag || !quickAdd.value.tagCustomized) {
    quickAdd.value.tag = quickAdd.value.protocol + '-' + port
    quickAdd.value.tagCustomized = false
  }
  quickAdd.value.port = port
  quickAdd.value.password = randomPasswordForMethod(quickAdd.value.method)
  if (quickAdd.value.protocol === 'naive') {
    quickAdd.value.naive.username = 'naive-' + RandomUtil.randomSeq(6)
    quickAdd.value.naive.password = RandomUtil.randomShadowsocksPassword(32)
    if (!quickAdd.value.naive.server) quickAdd.value.naive.server = location.hostname
  }
}

const quickAddPartial = ref<{
  error: string
  created: QuickAddCreatedItem[]
  remaining: number
}>({
  error: '',
  created: [],
  remaining: 0,
})

const resetQuickAddPartial = () => {
  quickAddPartial.value = { error: '', created: [], remaining: 0 }
}

watch(() => quickAdd.value.visible, (visible) => {
  if (!visible) resetQuickAddPartial()
})

const toLocalQrItems = (items: QuickAddCreatedItem[]) =>
  items.filter(c => c.client_id || c.link).map(c => ({ user: c.client_id, entry: c.id, tag: c.tag, link: c.link }))

const openQuickAdd = async () => {
  if (Data().revision === null) await Data().loadData()
  await loadLocalCores()
  if (!protocolOptions.value.some(item => item.value === quickAdd.value.protocol)) {
    quickAdd.value.protocol = protocolOptions.value[0]?.value || 'mixed'
  }
  if (defaultCore.value) quickAdd.value.core_type = defaultCore.value
  revealPassword.value = false
  quickValid.value = true
  clearQuickDrafts()
  resetQuickAddPartial()
  quickAdd.value.count = 1
  quickAdd.value.hy2 = hyDraft(RandomUtil.randomSeq(32))
  quickAdd.value.tagCustomized = false
  regenerateQuickAdd()
  quickAdd.value.visible = true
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
    const selected = String(quickRoute.query.protocol??'')
    if (action==='hy2') quickAdd.value.protocol='hysteria2'
    else if(quickProtocols.some(p=>p.value===selected))quickAdd.value.protocol=selected
    const engine=String(quickRoute.query.engine??'')
    void openQuickAdd().then(()=>{
      if(selected===quickAdd.value.protocol && coreOptions.value.some(c=>c.value===engine)) quickAdd.value.core_type=engine
    })
  } else if ((action==='auto' || action==='batch') && Data().controllerMode.can_control) {
    batchImport.value = action==='batch'
    autoExit.value = Number(quickRoute.query.exit) || 0
  } else return
  const {create,exit,engine,protocol,...query} = quickRoute.query
  void router.replace({query})
}, {immediate:true})


const normalizeQuickAddCount = (): number => {
  const value = Number(quickAdd.value.count)
  const count = Number.isFinite(value) ? Math.floor(value) : 1
  quickAdd.value.count = Math.min(maxQuickAddCount, Math.max(1, count))
  return quickAdd.value.count
}

// The panel builds the nodes (certificates, REALITY keys, users and share
// links) exactly as it does for managed servers.
const createQuickNode = async () => {
  if (quickAdd.value.loading || !canSubmitQuick.value) return
  const count = normalizeQuickAddCount()
  const proto = quickAdd.value.protocol
  const port = Math.floor(Number(quickAdd.value.port))
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    push.error({ message: `${i18n.global.t('in.port')}: 1-65535` })
    return
  }

  let naiveServer = ''
  let naiveExtraHeaders: Record<string, string> = {}
  if (proto === 'naive') {
    try {
      naiveServer = normalizeNaiveServer(quickAdd.value.naive.server || location.hostname)
      naiveExtraHeaders = parseNaiveExtraHeaders(quickAdd.value.naive.extra_headers_text)
    } catch {
      push.error({ message: i18n.global.t('types.naive.invalidOptions') })
      return
    }
    if (!quickAdd.value.naive.username.trim() || !quickAdd.value.naive.password) {
      push.error({ message: i18n.global.t('types.naive.identityRequired') })
      return
    }
  }
  let realityServer = ''
  let cdnDomain = ''
  if (proto === 'vless') {
    try {
      realityServer = normalizeRealityServer(quickAdd.value.vless.reality_server)
    } catch {
      push.error({ message: i18n.global.t('quickAdd.invalidRealityServer') })
      return
    }
    if (quickAdd.value.vless.cdn_enabled && vlessCdnVariants.includes(quickAdd.value.vless.variant)) {
      try {
        cdnDomain = normalizeCdnDomain(quickAdd.value.vless.cdn_domain)
      } catch {
        push.error({ message: i18n.global.t('quickAdd.invalidCdnDomain') })
        return
      }
    }
  }

  let password: string | undefined
  if (proto === 'naive') password = quickAdd.value.naive.password
  else if (proto === 'shadowsocks') password = quickAdd.value.password

  quickAdd.value.loading = true
  try {
    const result = await fetchBackendObject<QuickAddResponse>('api/inbounds/quick-add', {
      method: 'POST',
      body: JSON.stringify({
        core_type: quickAdd.value.core_type,
        protocol: proto,
        tag: quickAdd.value.tag.trim(),
        count,
        port,
        password,
        advanced: quickAdd.value.advanced,
        method: quickAdd.value.method,
        ...(proto === 'hysteria2' && hyPayload(quickAdd.value.hy2)),
        naive_username: quickAdd.value.naive.username.trim(),
        naive_server: naiveServer,
        naive_mode: quickAdd.value.naive.mode,
        naive_tls_id: Number(quickAdd.value.naive.tls_id) || 0,
        naive_extra_headers: naiveExtraHeaders,
        naive_udp_over_tcp: quickAdd.value.naive.udp_over_tcp,
        naive_insecure_concurrency: quickAdd.value.naive.mode === 'https'
          ? Math.min(4, Math.max(0, Number(quickAdd.value.naive.insecure_concurrency) || 0))
          : 0,
        naive_quic_congestion_control: quickAdd.value.naive.quic_congestion_control,
        vless_variant: proto === 'vless' ? quickAdd.value.vless.variant : undefined,
        reality_server: proto === 'vless' ? realityServer : undefined,
        cdn_domain: cdnDomain || undefined,
        cdn_port: cdnDomain ? Number(quickAdd.value.vless.cdn_port) || 0 : undefined,
        public_host: location.hostname.replace(/^\[|\]$/g, ''),
      }),
    })
    const info = quickAddPartialInfo(result, count, port)
    if (info.isPartial) {
      if (info.created.length) {
        quickAddPartial.value.created = [...quickAddPartial.value.created, ...info.created]
      }
      quickAddPartial.value.error = info.partialError || i18n.global.t('failed')
      quickAddPartial.value.remaining = info.remaining
      if (info.remaining > 0) {
        quickAdd.value.count = info.remaining
      }
      quickAdd.value.port = info.retryPort
      if (proto === 'shadowsocks') {
        quickAdd.value.password = randomPasswordForMethod(quickAdd.value.method)
      } else if (proto === 'naive') {
        quickAdd.value.naive.password = RandomUtil.randomShadowsocksPassword(32)
      }
    } else {
      const allCreated = [...quickAddPartial.value.created, ...info.created]
      const newQr = toLocalQrItems(allCreated)
      quickAdd.value.visible = false
      resetQuickAddPartial()
      qr.value = newQr
      if (info.partialError) push.warning({ message: info.partialError })
      else push.success({ message: i18n.global.t('quickAdd.created', { count: allCreated.length || count }) })
    }
  } catch (error: any) {
    const message = error?.message || i18n.global.t('failed')
    if (quickAddPartial.value.created.length) {
      quickAddPartial.value.error = message
    } else {
      push.error({ message })
    }
  } finally {
    await Data().loadData()
    quickAdd.value.loading = false
  }
}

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
</style>
<style scoped>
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
