<template>
  <ServiceVue v-if="modal.visible"
    v-model="modal.visible"
    :visible="modal.visible"
    :id="modal.id"
    :data="modal.data"
    :inTags="inTags"
    :tsTags="tsTags"
    :ssTags="ssTags"
    :tlsConfigs="tlsConfigs"
    @close="closeModal"
  />
  <DeleteConfirm v-model="deleteDialog.visible" :target="deleteDialog.tag" :loading="deleteDialog.loading" @confirm="confirmDelete" />
  <ListToolbar v-model="query">
    <v-btn color="primary" prepend-icon="mdi-plus" @click="showModal(0)">{{ $t('actions.add') }}</v-btn>
  </ListToolbar>
  <v-data-table
    class="list-table"
    :headers="headers"
    :hide-default-footer="!filteredServices.length"
    :items="filteredServices"
    item-value="tag"
    v-model:items-per-page="itemsPerPage"
    :items-per-page-options="pageSizeItems"
    :mobile="smAndDown"
    :hide-default-header="smAndDown"
    :no-data-text="$t('noData')"
    hover
  >
    <template #no-data>
      <ListEmpty kind="service" icon="mdi-cube-outline" action="actions.add" :filtered="!!((query || '').trim())"
        @clear="query = ''" @create="showModal(0)"/>
    </template>
    <template #item.tag="{ item }">
      <ResourceName :name="item.tag" icon="mdi-cube-outline" @click="showModal(item.id)" />
    </template>
    <template #item.type="{ item }">
      <v-chip size="small" label variant="tonal" color="primary">{{ item.type }}</v-chip>
    </template>
    <template #item.listen="{ item }">
      <span class="list-mono">{{ hostPort(item.listen, item.listen_port) }}</span>
    </template>
    <template #item.tls_id="{ item }">
      <v-chip size="small" label variant="tonal" :color="item.tls_id > 0 ? 'success' : undefined">{{ item.tls_id > 0 ? $t('enable') : $t('disable') }}</v-chip>
    </template>
    <template #item.actions="{ item }">
      <div class="list-ops">
        <v-btn size="small" variant="text" color="primary" @click="showModal(item.id)">{{ $t('actions.edit') }}</v-btn>
        <v-btn size="small" variant="text" color="error" @click="requestDelete(item.tag)">{{ $t('actions.del') }}</v-btn>
      </div>
    </template>
  </v-data-table>
</template>

<script lang="ts" setup>
import ResourceName from '@/components/ResourceName.vue'
import { defineAsyncComponent } from 'vue'
import ListEmpty from '@/components/ListEmpty.vue'
import ListToolbar from '@/components/ListToolbar.vue'
import Data from '@/store/modules/data'
import { Srv } from '@/types/services'
import { computed, ref } from 'vue'
import DeleteConfirm from '@/components/DeleteConfirm.vue'
import { i18n } from '@/locales'
import { hostPort, matchesQuery, useListTable } from '@/utils/listTable'

const ServiceVue = defineAsyncComponent(() => import('@/layouts/modals/Service.vue'))


const services = computed((): Srv[] => {
  return <Srv[]> Data().services
})

const srvTags = computed((): any[] => {
  return services.value?.map((o:Srv) => o.tag)
})

const tsTags = computed((): any[] => {
  return Data().endpoints?.filter((o:any) => o.type == "tailscale")?.map((o:any) => o.tag)
})

const ssTags = computed((): any[] => {
  return Data().inbounds?.filter((o:any) => o.type == "shadowsocks" && !o.users)?.map((o:any) => o.tag)
})

const inTags = computed((): any[] => {
  return [...Data().inbounds?.map((o:any) => o.tag).filter(t => t != null), ...Data().endpoints?.filter((e:any) => e.listen_port > 0).map((e:any) => e.tag)]
})

const tlsConfigs = computed((): any[] => {
  return <any[]> Data().tlsConfigs
})

const modal = ref({
  visible: false,
  id: 0,
  data: "",
})

const t = i18n.global.t
const query = ref('')
const { smAndDown, itemsPerPage, pageSizeItems } = useListTable()
const headers = computed(() => [
  { title: t('objects.tag'), key: 'tag' },
  { title: t('list.type'), key: 'type' },
  { title: t('list.listen'), key: 'listen', sortable: false },
  { title: 'TLS', key: 'tls_id' },
  { title: t('list.actions'), key: 'actions', sortable: false },
])
const filteredServices = computed(() => services.value.filter((item: any) =>
  matchesQuery(query.value, item.tag, item.type, item.listen, item.listen_port)))

const deleteDialog = ref({ visible: false, loading: false, tag: '' })
let deleteRevision: number | null = null
const requestDelete = (tag: string) => {
  deleteRevision = Data().revision
  deleteDialog.value = { visible: true, loading: false, tag }
}
const confirmDelete = async () => {
  deleteDialog.value.loading = true
  try {
    if (await Data().save('services', 'del', deleteDialog.value.tag, undefined, deleteRevision)) deleteDialog.value.visible = false
  } finally {
    deleteDialog.value.loading = false
  }
}

const showModal = (id: number) => {
  modal.value.id = id
  modal.value.data = id == 0 ? '' : JSON.stringify(services.value.findLast(o => o.id == id))
  modal.value.visible = true
}

const closeModal = () => {
  modal.value.visible = false
}

</script>