<template>
  <v-dialog transition="dialog-bottom-transition" scrollable max-width="800">
    <v-card class="rounded-lg">
      <v-card-title>
        {{ $t('actions.editbulk') }}
      </v-card-title>
      <v-divider></v-divider>
      <v-card-text class="px-4 py-3">
        <v-container style="padding: 0;">
          <v-card :subtitle="$t('actions.action')" class="mb-4">
            <v-card-text>
              <v-row>
                <v-col cols="12" sm="6" md="4">
                  <v-select
                    v-model="actionMode"
                    :items="actionModes"
                    :label="$t('actions.action')"
                    hide-details
                    @update:model-value="onActionChange"
                  ></v-select>
                </v-col>
              </v-row>
              <v-row v-if="actionMode === 'change_limits'">
                <v-col cols="12" sm="6" md="4">
                  <v-text-field
                    v-model.number="editData.addDays"
                    type="number"
                    :label="$t('bulk.addDays')"
                    :suffix="$t('date.d')"
                    hide-details
                  ></v-text-field>
                </v-col>
                <v-col cols="12" sm="6" md="4">
                  <v-text-field
                    v-model.number="editData.addVolume"
                    type="number"
                    :label="$t('bulk.addVolume')"
                    :suffix="$t('stats.GB')"
                    hide-details
                  ></v-text-field>
                </v-col>
                <v-col cols="12" sm="6" md="4">
                  <v-switch
                    v-model="editData.enable"
                    :label="$t('enable')"
                    color="primary"
                    hide-details
                  ></v-switch>
                </v-col>
              </v-row>
              <v-row v-if="actionMode === 'add_inbounds' || actionMode === 'remove_inbounds'">
                <v-col cols="12" sm="8">
                  <v-select
                    v-model="editData.inboundTags"
                    :items="inboundTags"
                    :label="$t('client.inboundTags')"
                    multiple
                    chips
                    hide-details
                  ></v-select>
                </v-col>
              </v-row>
            </v-card-text>
          </v-card>

          <!-- Section two: Clients (like init users in Inbound modal) -->
          <Users :clients="clients" :data="selectedClients" />
        </v-container>
      </v-card-text>
      <v-divider />
      <v-card-actions class="pa-3">
        <v-spacer></v-spacer>
        <v-btn
          color="primary"
          variant="outlined"
          @click="closeModal"
        >
          {{ $t('actions.close') }}
        </v-btn>
        <v-btn
          :color="actionMode === 'delete_bulk' ? 'error' : 'primary'"
          :variant="actionMode === 'delete_bulk' ? 'flat' : 'tonal'"
          :loading="loading"
          :disabled="!canSave || loading"
          @click="saveChanges"
        >
          {{ actionMode === 'delete_bulk' ? $t('actions.delbulk') : $t('actions.save') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script lang="ts">
import Users from '@/components/Users.vue'
import { i18n } from '@/locales'
import Data from '@/store/modules/data';
import { Client } from '@/types/clients';

export default {
  props: ['visible', 'clients', 'inboundTags'],
  emits: ['close'],
  components: { Users },
  data() {
    return {
      draftRevision: null as number | null,
      loading: false,
      actionMode: 'change_limits',
      editData: {
        enable: true,
        addDays: 0,
        addVolume: 0,
        inboundTags: [] as number[],
      },
      selectedClients: {
        model: 'none',
        values: [] as any[],
      },
    }
  },
  computed: {
    actionModes() {
      return [
        { title: i18n.global.t('bulk.changeLimits'), value: 'change_limits' },
        { title: i18n.global.t('bulk.addInbounds'), value: 'add_inbounds' },
        { title: i18n.global.t('bulk.removeInbounds'), value: 'remove_inbounds' },
        { title: i18n.global.t('actions.delbulk'), value: 'delete_bulk' },
      ]
    },
    targetClients(): Client[] {
      return this.getTargetClients()
    },
    canSave(): boolean {
      if (this.targetClients.length === 0) return false
      if ((this.actionMode === 'add_inbounds' || this.actionMode === 'remove_inbounds') && this.editData.inboundTags.length === 0) {
        return false
      }
      return true
    },
  },
  methods: {
    onActionChange() {
      this.editData.inboundTags = []
    },
    closeModal() {
      this.$emit('close')
    },
    getTargetClients(): Client[] {
      const clients = this.clients ?? []
      switch (this.selectedClients.model) {
        case 'all':
          return clients
        case 'group':
          return clients
            .filter((c: any) => this.selectedClients.values.includes(c.group))
        case 'client':
          return clients.filter((c: any) => this.selectedClients.values.includes(c.id))
        default:
          return []
      }
    },
    async saveChanges() {
      const targetClients = this.getTargetClients()
      if (targetClients.length === 0) return
      if (this.actionMode === 'delete_bulk') {
        const confirmed = window.confirm(`${i18n.global.t('actions.delbulk')} (${targetClients.length})?`)
        if (!confirmed) return
      }
      this.loading = true
      try {
        switch (this.actionMode) {
          case 'change_limits':
            targetClients.forEach((c: Client) => {
              if (this.editData.addVolume != 0 && c.volume > 0)
                c.volume += this.editData.addVolume*(1024 ** 3)
              if (this.editData.addDays != 0 && c.expiry > 0)
                c.expiry += this.editData.addDays*(24 * 60 * 60)
              if (this.editData.enable)
                c.enable = (c.volume == 0 || c.up + c.down < c.volume) && (c.expiry == 0 || c.expiry > Date.now()/1000)
            })
            break
          case 'add_inbounds':
            targetClients.forEach((c: Client) => {
              this.editData.inboundTags.forEach((t: number) => {
                if (!c.inbounds.includes(t)) {
                  c.inbounds.push(t)
                }
              })
              c.inbounds = c.inbounds.sort()
            })
            break
          case 'remove_inbounds':
            targetClients.forEach((c: Client) => {
              c.inbounds = c.inbounds.filter((i: number) => !this.editData.inboundTags.includes(i))
            })
            break
          case 'delete_bulk': {
            const success = await Data().save("clients", "delbulk", targetClients.map((c: Client) => c.id), undefined, this.draftRevision)
            if (success) this.closeModal()
            return
          }
        }
        const success = await Data().save("clients", 'editbulk', targetClients, undefined, this.draftRevision)
        if (success) this.closeModal()
      } finally {
        this.loading = false
      }
    },
  },
  watch: {
    visible: {
      immediate: true,
      handler(newVal) {
        if (newVal) {
          this.draftRevision = Data().revision
          this.actionMode = 'change_limits'
          this.editData = { enable: true, addDays: 0, addVolume: 0, inboundTags: [] }
          this.selectedClients = { model: 'none', values: [] }
        }
      },
    },
  },
}
</script>
