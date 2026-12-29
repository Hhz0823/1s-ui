<template>
  <v-card :subtitle="direction==='in' ? undefined : 'Shadowsocks'" :flat="direction==='in'" :class="{'mb-3 pa-2':direction==='in'}">
    <v-row>
      <v-col cols="12" :sm="direction==='in'?8:6" :md="direction==='in'?8:4">
        <v-select
          hide-details
          :label="$t('in.ssMethod')"
          :items="methods"
          @update:model-value="direction == 'in' ? changeMethod($event) : undefined"
          v-model="data.method">
        </v-select>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="direction!=='in'">
        <Network :data="data" />
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="direction == 'out'">
        <UoT :data="data" />
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="direction == 'in' && data.core_type!=='xray'">
        <v-switch
          v-model="data.managed"
          color="primary"
          :label="$t('in.ssManageable')"
          hide-details>
        </v-switch>
      </v-col>
    </v-row>
    <v-row v-if="data.method != 'none' || direction == 'out'">
      <v-col cols="12" sm="8">
        <v-text-field
          :type="direction==='in'&&!reveal?'password':'text'"
          :prepend-inner-icon="direction==='in'?(reveal?'mdi-eye-off':'mdi-eye'):undefined"
          @click:prepend-inner="reveal=!reveal"
          autocomplete="new-password"
          v-model="data.password"
          :label="$t('types.pw')"
          hide-details
          :append-inner-icon="direction == 'in' ? 'mdi-refresh' : undefined"
          @click:append-inner="changeMethod(data.method)">
        </v-text-field>
      </v-col>
    </v-row>
  </v-card>
</template>

<script lang="ts">
import { xrayShadowsocksMethod } from '@/utils/quickAddDraft'
import Network from '@/components/Network.vue'
import UoT from '@/components/UoT.vue'
import RandomUtil from '@/plugins/randomUtil'

export default {
  props: ['direction','data'],
  data() {
    return {
      reveal:false,
      ssMethods: [
        "none",
        "aes-128-gcm",
        "aes-192-gcm",
        "aes-256-gcm",
        "chacha20-ietf-poly1305",
        "xchacha20-ietf-poly1305",
        "2022-blake3-aes-128-gcm",
        "2022-blake3-aes-256-gcm",
        "2022-blake3-chacha20-poly1305"
      ]
    }
  },
  computed: {
    methods():string[]{
      if(this.direction!=='in'||this.data.core_type!=='xray')return this.ssMethods
      return this.ssMethods.filter(xrayShadowsocksMethod)
    }
  },
  methods: {
    changeMethod(ssMethod :string) {
      if (ssMethod.startsWith('2022')) {
        this.$props.data.password = ssMethod == "2022-blake3-aes-128-gcm" ? RandomUtil.randomShadowsocksPassword(16) : RandomUtil.randomShadowsocksPassword(32)
      } else if (ssMethod == 'none') {
        delete this.$props.data.password
      } else {
        this.$props.data.password = RandomUtil.randomSeq(10)
      }
    }
  },
  components: { Network, UoT }
}
</script>