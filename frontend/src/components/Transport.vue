<template>
  <v-card :subtitle="inbound?undefined:$t('objects.transport')" :class="{'mb-3 pa-3':inbound}" :flat="inbound">
    <v-row dense>
      <v-col v-if="!inbound" cols="12" sm="6" md="4">
        <v-switch color="primary" :label="$t('transport.enable')" v-model="tpEnable" hide-details/>
      </v-col>
      <v-col v-if="inbound || tpEnable" cols="12" sm="6">
        <v-select hide-details :label="inbound?$t('objects.transport'):$t('type')" :items="items" v-model="transportType"/>
      </v-col>
    </v-row>
    <Http v-if="Transport.type == trspTypes.HTTP" :inbound="inbound" :transport="Transport" />
    <WebSocket v-if="Transport.type == trspTypes.WebSocket" :transport="Transport" />
    <GRPC v-if="Transport.type == trspTypes.gRPC" :inbound="inbound" :transport="Transport" />
    <HttpUpgrade v-if="Transport.type == trspTypes.HTTPUpgrade" :transport="Transport" />
  </v-card>
</template>

<script lang="ts">
import { TrspTypes, Transport } from '@/types/transport'
import Http from './transports/Http.vue'
import WebSocket from './transports/WebSocket.vue'
import GRPC from './transports/gRPC.vue'
import HttpUpgrade from './transports/HttpUpgrade.vue'
export default {
  props: ['data','inbound'],
  data() {
    return {
      drafts:new Map<string,Transport>(),
      lastType:'http',
      trspTypes: TrspTypes
    }
  },
  computed: {
    Transport() {
      return (this.$props.data.transport??{}) as Transport
    },
    items(){
      const items=Object.entries(TrspTypes).map(([title,value])=>({title,value}))
      return this.inbound?[{title:'TCP',value:''},...items]:items
    },
    tpEnable: {
      get() { return Object.hasOwn(this.$props.data.transport, 'type') },
      set(enabled:boolean) {
        if(!enabled)this.lastType=this.Transport.type||'http'
        this.transportType=enabled?this.lastType:''
      }
    },
    transportType: {
      get() { return this.Transport.type??'' },
      set(value: string) {
        this.drafts.set(this.Transport.type??'',this.Transport)
        this.data.transport=this.drafts.get(value) ?? (value?{type:value}:{})
      }
    }
  },
  components: { Http, WebSocket, GRPC, HttpUpgrade }
}
</script>