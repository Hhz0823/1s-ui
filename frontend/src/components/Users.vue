<template>
  <v-row dense class="user-picker align-center">
    <v-col cols="12" sm="6">
      <v-select v-model="data.model" :label="$t('networkCenter.userChoice')" :items="initUsersModels"
        @update:model-value="data.values=[]" hide-details/>
    </v-col>
    <v-col v-if="data.model==='auto'" cols="12" sm="6" class="text-body-small text-medium-emphasis">
      {{ $t('networkCenter.newUserHint') }}
    </v-col>
    <v-col v-if="data.model==='group'" cols="12" sm="6">
      <v-select v-model="data.values" multiple chips closable-chips :items="groupNames" :label="$t('client.group')" hide-details/>
    </v-col>
    <v-col v-if="data.model==='client'" cols="12" sm="6">
      <v-autocomplete v-model="data.values" multiple chips closable-chips :items="clientNames" :label="$t('pages.clients')" hide-details/>
    </v-col>
    <v-col v-if="!['auto','none'].includes(data.model)" cols="12" class="text-body-small text-medium-emphasis">
      {{ $t('networkCenter.existingUserHint') }}
    </v-col>
  </v-row>
</template>

<script lang="ts">
import { i18n } from '@/locales'


export default {
  props: ['data', 'clients','allowCreate'],
  computed: {
    initUsersModels(){
      const t=i18n.global.t
      return [
        ...(this.allowCreate?[{title:t('networkCenter.newUser'),value:'auto'}]:[]),
        {title:t('none'),value:'none'},
        {title:t('all'),value:'all'},
        {title:t('client.group'),value:'group'},
        {title:t('pages.clients'),value:'client'},
      ]
    },
    clientNames() {
      return this.$props.clients.map((c:any) => { return { title: c.name, value: c.id } } )
    },
    groupNames() {
      return Array.from(new Set(this.$props.clients.map((c:any) => c.group)))
    },
  }
}
</script>