<template>
  <v-card subtitle="HTTP">
    <v-row>
      <v-col cols="12" sm="6" md="4">
        <v-text-field
        :label="$t('transport.path')"
        hide-details
        v-model="data.path">
        </v-text-field>
      </v-col>
    </v-row>
    <Headers :data="data" />
  </v-card>
</template>

<script lang="ts">
import Headers from '@/components/Headers.vue'

export default {
  props: ['data'],
  components: { Headers }
}
</script>