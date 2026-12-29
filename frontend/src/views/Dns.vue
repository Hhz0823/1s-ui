<template>
  <DnsVue v-if="dnsModal.visible"
    v-model="dnsModal.visible"
    :index="dnsModal.index"
    :data="dnsModal.data"
    :tsTags="tsTags"
    :rslvdTags="rslvdTags"
    @close="closeDnsModal"
    @save="saveDnsModal"
  />
  <DnsRuleVue v-if="dnsRuleModal.visible"
    v-model="dnsRuleModal.visible"
    :index="dnsRuleModal.index"
    :data="dnsRuleModal.data"
    :clients="clients"
    :inTags="inboundTags"
    :serverTags="dnsServerTags"
    :ruleSets="ruleSets"
    @close="closeDnsRuleModal"
    @save="saveDnsRuleModal"
  />
  <DeleteConfirm v-model="deleteDialog.visible" :target="deleteDialog.target" @confirm="confirmDelete" />
  <ListToolbar v-model="query">
    <v-btn color="primary" prepend-icon="mdi-plus" @click="showDnsModal(-1)">{{ $t('dns.add') }}</v-btn>
    <v-btn color="primary" variant="outlined" prepend-icon="mdi-plus" @click="showDnsRuleModal(-1)">{{ $t('dns.rule.add') }}</v-btn>
    <v-btn color="primary" :variant="!dirty ? 'outlined' : 'flat'" prepend-icon="mdi-content-save-outline" :loading="loading" :disabled="!dirty || badCache" @click="saveConfig">
      {{ $t('actions.save') }}
    </v-btn>
    <span v-if="dirty" class="list-unsaved">{{ $t('list.unsaved') }}</span>
  </ListToolbar>
  <section class="list-panel">
    <header class="list-panel__head"><v-icon icon="mdi-tune-variant" size="18"/> {{ $t('pages.basics') }}</header>
    <div class="list-panel__body">
      <v-row dense>
        <v-col cols="12" sm="6">
          <v-select
            hide-details
            :label="$t('dns.final')"
            :items="[ {title: $t('dns.firstServer'), value: ''}, ...dnsServerTags]"
            v-model="finalDns">
          </v-select>
        </v-col>
        <v-col cols="12" sm="6">
          <v-select
            hide-details
            :label="$t('dns.domainStrategy')"
            clearable
            @click:clear="delete dns.strategy"
            :items="['prefer_ipv4','prefer_ipv6','ipv4_only','ipv6_only']"
            v-model="dns.strategy">
          </v-select>
        </v-col>
      </v-row>
      <AdvancedOptions :hint="t('networkCenter.dnsMore')" :invalid="badCache">
        <v-row dense>
          <v-col cols="12" sm="6">
            <v-text-field :model-value="dns.client_subnet" hide-details clearable
              @update:model-value="dns.client_subnet=$event||undefined" :label="$t('dns.rule.action.clientSubnet')"/>
          </v-col>
          <v-col cols="12" sm="6">
            <v-text-field :model-value="dns.cache_capacity" type="number" min="0" max="4294967295" clearable
              @update:model-value="dns.cache_capacity=$event==null || $event==='' ? undefined : Number($event)"
              :error-messages="badCache?t('networkCenter.dnsCache'):''" hide-details="auto" :label="$t('dns.cacheCapacity')"/>
          </v-col>
        </v-row>
        <div class="list-panel__checks">
          <v-checkbox v-model="dns.disable_cache" hide-details :label="$t('dns.disableCache')" />
          <v-checkbox v-model="dns.disable_expire" hide-details :label="$t('dns.disableExpire')" />
          <v-checkbox v-model="dns.independent_cache" hide-details :label="$t('dns.independentCache')" />
          <v-checkbox v-model="dns.reverse_mapping" hide-details :label="$t('dns.reverseMapping')" />
        </div>
      </AdvancedOptions>
    </div>
  </section>
  <div class="list-section-title">
    <v-icon icon="mdi-dns-outline" size="19"/> {{ $t('dns.title') }}
    <span class="list-count">{{ dns.servers.length }}</span>
  </div>
  <v-data-table
    class="list-table"
    :headers="serverHeaders"
    :hide-default-footer="!serverRows.length"
    :items="serverRows"
    item-value="index"
    v-model:items-per-page="itemsPerPage"
    :items-per-page-options="pageSizeItems"
    :mobile="smAndDown"
    :hide-default-header="smAndDown"
    :no-data-text="$t('noData')"
    hover
  >
    <template #no-data>
      <ListEmpty kind="dns" icon="mdi-dns-outline" action="dns.add" :filtered="!!((query || '').trim())"
        @clear="query = ''" @create="showDnsModal(-1)"/>
    </template>
    <template #item.tag="{ item }">
      <ResourceName :name="item.server.tag || '#'+(item.index+1)" icon="mdi-dns-outline" @click="showDnsModal(item.index)"/>
      <v-chip v-if="item.server.tag && item.server.tag == dns.final" size="x-small" label variant="tonal" color="primary" class="ms-2">{{ $t('dns.final') }}</v-chip>
    </template>
    <template #item.type="{ item }">
      <v-chip size="small" label variant="tonal" color="primary">{{ item.server.type }}</v-chip>
    </template>
    <template #item.address="{ item }">
      <span class="list-mono">{{ hostPort(item.server.server, item.server.server_port) }}</span>
    </template>
    <template #item.tls="{ item }">
      <v-chip v-if="dnsUsesTls(item.server.type)" size="small" label variant="tonal" :color="item.server.tls?.insecure?'warning':'success'">
        {{ $t(item.server.tls?.insecure?'tls.insecure':'enable') }}
      </v-chip>
      <span v-else>—</span>
    </template>
    <template #item.actions="{ item }">
      <div class="list-ops">
        <v-btn size="small" variant="text" color="primary" @click="showDnsModal(item.index)">{{ $t('actions.edit') }}</v-btn>
        <v-btn size="small" variant="text" color="error" @click="requestDelete('server', item.index)">{{ $t('actions.del') }}</v-btn>
      </div>
    </template>
  </v-data-table>
  <div class="list-section-title">
    <v-icon icon="mdi-source-branch" size="19"/> {{ $t('dns.rule.title') }}
    <span class="list-count">{{ dnsRules.length }}</span>
    <span class="list-hint">{{ $t('list.orderHint') }}</span>
  </div>
  <v-data-table
    class="list-table list-table--ordered"
    :headers="ruleHeaders"
    :items="ruleRows"
    item-value="index"
    :items-per-page="-1"
    :row-props="ruleRowProps"
    :mobile="smAndDown"
    :hide-default-header="smAndDown"
    :no-data-text="$t('noData')"
    hide-default-footer
    hover
  >
    <template #no-data>
      <ListEmpty kind="dnsRule" icon="mdi-source-branch" action="dns.rule.add" :filtered="!!((query || '').trim())"
        @clear="query = ''" @create="showDnsRuleModal(-1)"/>
    </template>
    <template #item.order="{ item }">
      <div class="list-order">
        <v-icon v-if="!smAndDown" class="list-order__handle" icon="mdi-drag-vertical" size="18" />
        <span class="list-order__number">{{ item.index + 1 }}</span>
        <v-btn icon="mdi-arrow-up" size="x-small" variant="text" :disabled="item.index == 0" :title="$t('list.moveUp')" @click="moveRule(item.index, item.index - 1)" />
        <v-btn icon="mdi-arrow-down" size="x-small" variant="text" :disabled="item.index == dnsRules.length - 1" :title="$t('list.moveDown')" @click="moveRule(item.index, item.index + 1)" />
      </div>
    </template>
    <template #item.type="{ item }">
      {{ item.rule.type != undefined ? $t('rule.logical') + ' (' + item.rule.mode + ')' : $t('rule.simple') }}
    </template>
    <template #item.conditions="{ item }">
      <span class="list-mono list-clip" :title="summary(item.rule) || undefined">{{ conditions(item.rule).join(', ') || '-' }}</span>
    </template>
    <template #item.action="{ item }">
      <v-chip size="small" label variant="tonal" :color="item.rule.action == 'reject' ? 'error' : 'primary'">{{ item.rule.action ?? '-' }}</v-chip>
    </template>
    <template #item.server="{ item }">
      <span class="list-main">{{ item.rule.server ?? '-' }}</span>
    </template>
    <template #item.invert="{ item }">
      <v-chip v-if="item.rule.invert" size="small" label variant="tonal" color="warning">{{ $t('yes') }}</v-chip>
      <span v-else>-</span>
    </template>
    <template #item.actions="{ item }">
      <div class="list-ops">
        <v-btn size="small" variant="text" color="primary" @click="showDnsRuleModal(item.index)">{{ $t('actions.edit') }}</v-btn>
        <v-btn size="small" variant="text" color="error" @click="requestDelete('rule', item.index)">{{ $t('actions.del') }}</v-btn>
      </div>
    </template>
  </v-data-table>
</template>

<script lang="ts" setup>
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import ListEmpty from '@/components/ListEmpty.vue'
import ListToolbar from '@/components/ListToolbar.vue'
import Data from '@/store/modules/data'
import { computed, defineAsyncComponent, ref } from 'vue'
import DeleteConfirm from '@/components/DeleteConfirm.vue'
import { useConfigDraft } from '@/utils/configDraft'
import { actionDnsRuleKeys, dnsReference, dnsUsesTls, type dnsRule } from '@/types/dns'
import ResourceName from '@/components/ResourceName.vue'
import { push } from 'notivue'
import { i18n } from '@/locales'
import { hostPort, matchesQuery, useListTable, useRowReorder } from '@/utils/listTable'
import { conditionKeys, ruleSummary } from '@/utils/ruleSummary'

const DnsVue = defineAsyncComponent(() => import('@/layouts/modals/Dns.vue'))
const DnsRuleVue = defineAsyncComponent(() => import('@/layouts/modals/DnsRule.vue'))

const { appConfig, dirty, loading, saveConfig } = useConfigDraft()

const tsTags = computed((): string[] => {
  return Data().endpoints?.filter((e:any) => e.type == "tailscale").map((e:any) => e.tag)
})

const rslvdTags = computed((): string[] => {
  return Data().services?.filter((e:any) => e.type == "resolved").map((e:any) => e.tag)
})

const clients = computed((): string[] => {
  return Data().clients.map((c:any) => c.name)
})

const inboundTags = computed((): string[] => {
  return [...Data().inbounds?.map((o:any) => o.tag), ...Data().endpoints?.filter((e:any) => e.listen_port > 0).map((e:any) => e.tag)]
})

// Old configs may lack the DNS block or its lists, also when the config
// arrives after the page is shown.
const dns = computed((): any => {
  const config = <any>appConfig.value
  if (!config.dns) config.dns = { servers: [], rules: [] }
  if (!Array.isArray(config.dns.servers)) config.dns.servers = []
  if (!Array.isArray(config.dns.rules)) config.dns.rules = []
  return config.dns
})

const badCache = computed(() => {
  const size=dns.value.cache_capacity
  return size!=null && (!Number.isInteger(size) || size<0 || size>4294967295)
})

const dnsServerTags = computed((): string[] => {
  return dns.value?.servers?.filter((s:any) => s.tag && s.tag != "")?.map((s:any) => s.tag) ?? []
})

const finalDns = computed({
  get() { return dns.value?.final?? '' },
  set(v:string) { dns.value.final = v.length>0 ? v : undefined }
})


const dnsRules = computed((): dnsRule[] => {
  return <dnsRule[]>dns.value.rules
})

const ruleSets = computed((): string[] => {
  return appConfig.value?.route?.rule_set?.map((r:any) => r.tag) ?? []
})

const t = i18n.global.t
const query = ref('')
const { smAndDown, itemsPerPage, pageSizeItems } = useListTable()

const serverHeaders = computed(() => [
  { title: t('objects.tag'), key: 'tag', sortable: false },
  { title: t('list.type'), key: 'type', sortable: false },
  { title: t('dns.server'), key: 'address', sortable: false },
  { title: 'TLS', key: 'tls', sortable: false },
  { title: t('list.actions'), key: 'actions', sortable: false },
])
// DNS rules match top-down, so the table keeps their order instead of sorting.
const ruleHeaders = computed(() => [
  { title: '#', key: 'order', sortable: false, width: 132 },
  { title: t('list.type'), key: 'type', sortable: false },
  { title: t('list.conditions'), key: 'conditions', sortable: false },
  { title: t('list.ruleAction'), key: 'action', sortable: false },
  { title: t('dns.server'), key: 'server', sortable: false },
  { title: t('rule.invert'), key: 'invert', sortable: false },
  { title: t('list.actions'), key: 'actions', sortable: false },
])

const serverRows = computed((): { server: any, index: number }[] => dns.value.servers
  .map((server: any, index: number) => ({ server, index }))
  .filter((row: { server: any }) => matchesQuery(query.value, row.server.tag, row.server.type, row.server.server, row.server.server_port)))

const conditions = (rule: any) => conditionKeys(rule, actionDnsRuleKeys)
const summary = (rule: any) => ruleSummary(rule, actionDnsRuleKeys)

const ruleRows = computed(() => dnsRules.value
  .map((rule: any, index: number) => ({ rule, index }))
  .filter(row => matchesQuery(query.value, row.rule.action, row.rule.server, row.rule.mode, summary(row.rule))))

const linkedServer = (index:number) => {
  const tag = dns.value.servers[index]?.tag
  const store = Data()
  const source = dnsReference(tag, dns.value, appConfig.value.route, {
    'pages.basics':[appConfig.value.ntp],
    'pages.outbounds':store.outbounds, 'pages.inbounds':store.inbounds,
    'pages.endpoints':store.endpoints, 'pages.services':store.services,
  })
  if (source) push.warning({message:t('fleet.dnsLinked', {tag, source:t(source)})})
  return !!source
}
const deleteDialog = ref({ visible: false, kind: 'rule', index: -1, target: '' })
const requestDelete = (kind: 'server' | 'rule', index: number) => {
  if (kind === 'server' && linkedServer(index)) return
  const target = kind == 'server'
    ? dns.value.servers[index]?.tag ?? ''
    : `#${index + 1} ${dnsRules.value[index]?.server ?? dnsRules.value[index]?.action ?? ''}`.trim()
  deleteDialog.value = { visible: true, kind, index, target }
}
const confirmDelete = () => {
  const { kind, index } = deleteDialog.value
  if (kind == 'server') dns.value.servers.splice(index, 1)
  else dnsRules.value.splice(index, 1)
  deleteDialog.value.visible = false
}

const dnsModal = ref({
  visible: false,
  index: -1,
  data: "",
})

const showDnsModal = (index: number) => {
  dnsModal.value.index = index
  dnsModal.value.data = index == -1 ? '' : JSON.stringify(dns.value.servers[index])
  dnsModal.value.visible = true
}

const closeDnsModal = () => {
  dnsModal.value.visible = false
}

const saveDnsModal = (data:any) => {
  const index = dnsModal.value.index
  if (data.tag && dns.value.servers.some((server:any,i:number) => i !== index && server.tag === data.tag)) {
    push.error({message:t('fleet.dnsDuplicate')})
    return
  }
  if (index >= 0 && dns.value.servers[index]?.tag !== data.tag && linkedServer(index)) return
  if (index == -1) {
    dns.value.servers.push(data)
  } else {
    dns.value.servers[index] = data
  }
  dnsModal.value.visible = false
}

const dnsRuleModal = ref({
  visible: false,
  index: -1,
  data: "",
})

const showDnsRuleModal = (index: number) => {
  dnsRuleModal.value.index = index
  dnsRuleModal.value.data = index == -1 ? '' : JSON.stringify(dnsRules.value[index])
  dnsRuleModal.value.visible = true
}

const closeDnsRuleModal = () => {
  dnsRuleModal.value.visible = false
}

const saveDnsRuleModal = (data:dnsRule) => {
  // New or Edit
  if (dnsRuleModal.value.index == -1) {
    dnsRules.value.push(data)
  } else {
    dnsRules.value[dnsRuleModal.value.index] = data
  }
  dnsRuleModal.value.visible = false
}

const { move: moveRule, rowProps: ruleRowProps } = useRowReorder(() => dnsRules.value, smAndDown)
</script>