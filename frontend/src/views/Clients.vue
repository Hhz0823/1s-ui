
<template>
  <ClientModal v-if="modal.visible"
    v-model="modal.visible"
    :visible="modal.visible"
    :id="modal.id"
    :groups="groups"
    :inboundTags="inboundTags"
    @close="closeModal"
  />
  <ClientAddBulk v-if="addBulkModal"
    v-model="addBulkModal"
    :visible="addBulkModal"
    :groups="groups"
    :inboundTags="inboundTags"
    @close="closeAddBulk"
  />
  <ClientEditBulk v-if="editBulkModal"
    v-model="editBulkModal"
    :visible="editBulkModal"
    :inboundTags="inboundTags"
    :clients="clients"
    @close="closeEditBulk"
  />
  <QrCode v-if="qrcode.visible"
    v-model="qrcode.visible"
    :visible="qrcode.visible"
    :id="qrcode.id"
    @close="closeQrCode"
  />
  <Stats v-if="stats.visible"
    v-model="stats.visible"
    :visible="stats.visible"
    :resource="stats.resource"
    :tag="stats.tag"
    @close="closeStats"
  />
  <v-dialog v-model="resetTrafficModal" width="min(420px, calc(100vw - 24px))">
    <v-card rounded="lg" :title="$t('actions.resetTraffic')">
      <v-divider></v-divider>
      <v-card-text>{{ $t('confirm') }}</v-card-text>
      <v-card-actions class="justify-end">
        <v-btn color="secondary" variant="outlined" :disabled="resetTrafficLoading" @click="resetTrafficModal = false">{{ $t('no') }}</v-btn>
        <v-btn color="error" variant="tonal" :loading="resetTrafficLoading" @click="resetTraffic">{{ $t('yes') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
  <DeleteConfirm v-model="deleteDialog.visible" :target="deleteDialog.name" :loading="deleteDialog.loading" @confirm="confirmDelete" />
  <div class="status-filters account-filters" role="group" :aria-label="$t('list.status')">
    <button v-for="item in filterItems" :key="item.value" type="button" :data-state="item.value"
      :aria-pressed="stateFilter === item.value" @click="stateFilter = stateFilter === item.value ? '' : item.value">
      <v-icon :icon="item.icon" size="19"/>
      <span>{{ item.title }}</span>
      <strong>{{ item.count }}</strong>
    </button>
  </div>
  <ListToolbar v-model="query" class="resource-tools clients-tools">
    <Button @click="showModal(0)"><Icons.Plus/>{{ $t('actions.add') }}</Button>
    <Button variant="outline" @click="addBulk"><Icons.UserRoundPlus/>{{ $t('actions.addbulk') }}</Button>
    <v-menu>
      <template #activator="{props}">
        <Button v-bind="props" variant="outline">{{ $t('ops.more') }}<Icons.ChevronDown/></Button>
      </template>
      <v-list density="compact">
        <v-list-item prepend-icon="mdi-account-multiple-check" :title="$t('actions.editbulk')" @click="editBulk" />
        <v-list-item prepend-icon="mdi-link-variant-plus" :title="$t('client.refreshAllLinks')" :disabled="refreshLinksLoading" @click="refreshAllLinks" />
        <v-list-item prepend-icon="mdi-restore" :title="$t('actions.resetTraffic')" class="text-warning" @click="confirmResetTraffic" />
      </v-list>
    </v-menu>
    <template v-if="groups.length > 1" #filters>
      <v-select
        v-model="groupFilter" :aria-label="$t('client.group')"
        class="list-toolbar__select"
        :items="groupItems"
        prepend-inner-icon="mdi-folder-account-outline"
        density="compact"
        hide-details
      />
    </template>
  </ListToolbar>
  <v-data-table
    class="list-table resource-table clients-table"
    :headers="headers"
    :hide-default-footer="!filteredClients.length"
    :items="filteredClients"
    item-value="id"
    v-model:items-per-page="itemsPerPage"
    :items-per-page-options="pageSizeItems"
    :mobile="stackedList"
    :hide-default-header="stackedList"
    :no-data-text="$t('noData')"
    hover
  >
    <template #no-data>
      <ListEmpty kind="client" icon="mdi-account-multiple-outline" action="actions.add" :filtered="!!((query || '').trim() || stateFilter || groupFilter !== '-')"
        @clear="() => { query = ''; stateFilter = ''; groupFilter = '-' }" @create="showModal(0)"/>
    </template>
    <template v-slot:item.name="{ item }">
      <ResourceName :name="item.name" :class="{ 'text-disabled':!item.enable }" @click="showModal(item.id)" />
      <div v-if="item.desc" class="list-sub">{{ item.desc }}</div>
    </template>
    <template v-slot:item.group="{ item }">
      {{ item.group || '-' }}
    </template>
    <template v-slot:item.inbounds="{ item }">
      <span :title="inboundNames(item.inbounds) || undefined">{{ item.inbounds?.length ?? 0 }}</span>
    </template>
    <template v-slot:item.volume="{ item }">
      <div class="list-usage" :title="'↓' + HumanReadable.sizeFormat(item.down) + ' - ' + HumanReadable.sizeFormat(item.up) + '↑'">
        <span :class="item.volume > 0 && item.volume <= (item.up + item.down) ? 'text-error' : ''">
          {{ HumanReadable.sizeFormat(item.up + item.down) + ' / ' + (item.volume == 0 ? $t('unlimited') : HumanReadable.sizeFormat(item.volume)) }}
        </span>
        <v-progress-linear
          v-if="item.volume > 0"
          :model-value="percent(item)"
          :color="percentColor(item)"
          height="4"
          rounded
        />
      </div>
    </template>
    <template v-slot:item.expiry="{ item }">
      <span :class="item.expiry > 0 && item.expiry <= Date.now() / 1000 ? 'text-error' : ''"
        :title="item.expiry > 0 ? new Date(item.expiry * 1000).toLocaleString(locale) : undefined">{{ HumanReadable.remainedDays(item.expiry) }}</span>
    </template>
    <template v-slot:item.online="{ item }">
      <span class="list-status" :class="{ 'list-status--on': isOnline(item.name), 'list-status--off': !item.enable }">
        {{ !item.enable ? $t('disable') : isOnline(item.name) ? $t('online') : $t('list.idle') }}
      </span>
    </template>
    <template v-slot:item.createdAt="{ item }">
      <span v-if="item.createdAt > 0" :title="new Date(item.createdAt * 1000).toLocaleString(locale)">{{ new Date(item.createdAt * 1000).toLocaleDateString(locale) }}</span>
      <span v-else>-</span>
    </template>
    <template v-slot:item.onlineAt="{ item }">
      <span v-if="item.onlineAt > 0">{{ new Date(item.onlineAt * 1000).toLocaleString(locale) }}</span>
      <span v-else>-</span>
    </template>
    <template v-slot:item.actions="{ item }">
      <div class="list-ops">
        <v-btn size="small" variant="text" color="primary" @click="showModal(item.id)">{{ $t('actions.edit') }}</v-btn>
        <v-btn size="small" variant="text" color="primary" @click="showQrCode(item.id)">{{ $t('list.qrcode') }}</v-btn>
        <v-btn v-if="Data().enableTraffic" size="small" variant="text" color="primary" @click="showStats(item.name)">{{ $t('list.traffic') }}</v-btn>
        <v-btn size="small" variant="text" color="error" @click="requestDelete(item)">{{ $t('actions.del') }}</v-btn>
      </div>
    </template>
  </v-data-table>
</template>
<script lang="ts" setup>
import { Button } from '@/components/ui/button'
import { Icons } from '@/components/ui/icons'
import ResourceName from '@/components/ResourceName.vue'
import { useRoute } from 'vue-router'
import { defineAsyncComponent } from 'vue'
import ListEmpty from '@/components/ListEmpty.vue'
import ListToolbar from '@/components/ListToolbar.vue'
import Data from '@/store/modules/data'
import { Client } from '@/types/clients'
import { computed, ref } from 'vue'
import { HumanReadable } from '@/plugins/utils'
import { i18n, locale } from '@/locales'
import HttpUtils from '@/plugins/httputil'
import DeleteConfirm from '@/components/DeleteConfirm.vue'
import { matchesQuery, useListFocus, useListTable, useStackedList } from '@/utils/listTable'

const ClientModal = defineAsyncComponent(() => import('@/layouts/modals/Client.vue'))
const ClientAddBulk = defineAsyncComponent(() => import('@/layouts/modals/ClientAddBulk.vue'))
const ClientEditBulk = defineAsyncComponent(() => import('@/layouts/modals/ClientEditBulk.vue'))
const QrCode = defineAsyncComponent(() => import('@/layouts/modals/QrCode.vue'))
const Stats = defineAsyncComponent(() => import('@/layouts/modals/Stats.vue'))


const stackedList = useStackedList()
const { itemsPerPage, pageSizeItems } = useListTable('items-per-page')

const clients = computed((): any[] => {
  return Data().clients
})

const online = computed(() => new Set(Data().onlines.user ?? []))
const isOnline = (name: string) => online.value.has(name)

const inbounds = computed((): any[] => {
  return Data().inbounds?? []
})

const inboundTags = computed((): any[] => {
  if (!inbounds.value) return []
  return inbounds.value?.filter(i => i.tag != "" && i.users).map(i => { return { title: i.tag, value: i.id } })
})

const inboundById = computed(() => new Map(inbounds.value.map(i => [i.id, i.tag])))
const inboundNames = (ids: number[] | undefined) => {
  return (ids ?? []).map(id => inboundById.value.get(Number(id))).filter(Boolean).join('\n')
}

const groups = computed((): string[] => {
  if (!clients.value) return []
  return Array.from(new Set(clients.value?.map(c => c.group)))
})

const query = ref('')
const stateFilter = ref(useRoute().query.state === 'online' ? 'online' : '')
const groupFilter = ref('-')
const focused = useListFocus(query, () => { stateFilter.value = ''; groupFilter.value = '-' })
const groupItems = computed(() => [
  { title: i18n.global.t('all'), value: '-' },
  ...groups.value.map(g => ({ title: g?.length > 0 ? g : i18n.global.t('none'), value: g })),
])

const matching = computed(() => clients.value.filter(c =>
  (groupFilter.value === '-' || c.group === groupFilter.value) &&
  (focused.value ? c.id === focused.value : matchesQuery(query.value, c.name, c.desc, c.group))
))
// The summary and the filtered table use exactly the same criteria. Recheck
// expiry on a successful panel sync even when the inventory did not change.
const filterItems = computed(() => {
  const now = Math.floor((Data().lastSync || Date.now()) / 1000)
  const row = (value:string, title:string, icon:string, test:(c:Client)=>boolean) =>
    ({value, title:i18n.global.t(title), icon, test, count:matching.value.reduce((n,c) => n + Number(test(c)), 0)})
  return [
    row('', 'all', 'mdi-account-multiple-outline', () => true),
    row('online', 'online', 'mdi-pulse', c => c.enable && isOnline(c.name)),
    row('disable', 'disable', 'mdi-account-off-outline', c => !c.enable),
    row('expired', 'date.expired', 'mdi-clock-alert-outline', c => c.expiry > 0 && c.expiry <= now),
  ]
})
const filteredClients = computed(() => {
  const item = stateFilter.value && filterItems.value.find(i => i.value === stateFilter.value)
  return item ? matching.value.filter(item.test) : matching.value
})

const headers = computed(() => [
  { title: i18n.global.t('client.name'), key: 'name' },
  { title: i18n.global.t('client.group'), key: 'group' },
  { title: i18n.global.t('pages.inbounds'), key: 'inbounds', value: (item: any) => item.inbounds?.length ?? 0 },
  { title: i18n.global.t('stats.volume'), key: 'volume', value: (item: any) => item.up + item.down },
  { title: i18n.global.t('date.expiry'), key: 'expiry' },
  { title: i18n.global.t('list.status'), key: 'online', value: (item: any) => item.enable ? (isOnline(item.name) ? 2 : 1) : 0 },
  { title: i18n.global.t('date.created'), key: 'createdAt' },
  { title: i18n.global.t('date.lastOnline'), key: 'onlineAt' },
  { title: i18n.global.t('list.actions'), key: 'actions', sortable: false },
])

const modal = ref({
  visible: false,
  id: 0,
})


const showModal = async (id: number) => {
  modal.value.id = id
  modal.value.visible = true
}
const closeModal = () => {
  modal.value.visible = false
}

const deleteDialog = ref({ visible: false, loading: false, id: 0, name: '' })
let deleteRevision: number | null = null
const requestDelete = (client: any) => {
  deleteRevision = Data().revision
  deleteDialog.value = { visible: true, loading: false, id: client.id, name: client.name }
}
const confirmDelete = async () => {
  deleteDialog.value.loading = true
  try {
    if (await Data().save("clients", "del", deleteDialog.value.id, undefined, deleteRevision)) deleteDialog.value.visible = false
  } finally {
    deleteDialog.value.loading = false
  }
}

const qrcode = ref({
  visible: false,
  id: 0,
})

const showQrCode = (id: number) => {
  qrcode.value.id = id
  qrcode.value.visible = true
}
const closeQrCode = () => {
  qrcode.value.visible = false
}

const stats = ref({
  visible: false,
  resource: "user",
  tag: "",
})

const showStats = (tag: string) => {
  stats.value.tag = tag
  stats.value.visible = true
}
const closeStats = () => {
  stats.value.visible = false
}

const addBulkModal = ref(false)

const addBulk = () => {
  addBulkModal.value = true
}

const closeAddBulk = () => {
  addBulkModal.value = false
}

const editBulkModal = ref(false)

const editBulk = () => {
  editBulkModal.value = true
}

const closeEditBulk = () => {
  editBulkModal.value = false
}

const resetTrafficModal = ref(false)
const resetTrafficLoading = ref(false)
const refreshLinksLoading = ref(false)

const refreshAllLinks = async () => {
  if (refreshLinksLoading.value || !window.confirm(i18n.global.t('client.confirmRefreshAll'))) return
  refreshLinksLoading.value = true
  try {
    await Data().refreshClientLinks('all')
  } finally {
    refreshLinksLoading.value = false
  }
}

const confirmResetTraffic = () => {
  resetTrafficModal.value = true
}

const resetTraffic = async () => {
  resetTrafficLoading.value = true
  const msg = await HttpUtils.post('api/resetTraffic', {})
  resetTrafficLoading.value = false
  if (msg.success) {
    resetTrafficModal.value = false
    await Data().loadData()
  }
}

const percent = (c: Client) => { return c.volume>0 ? Math.round((c.up+c.down) *100 / c.volume) : 0 }
const percentColor = (c: Client) => { return (c.up+c.down) >= c.volume ? 'error' : percent(c)>90 ? 'warning' : 'success' }

</script>
