<template>
  <v-card flat class="mb-3 pa-3">
    <v-row dense>
      <v-col cols="12" sm="6" md="4">
        <v-select
          hide-details
          :label="$t('objects.transport')"
          :items="transportTypes"
          :model-value="transport.type==='tcp'?'raw':transport.type"
          @update:model-value="choose"
        ></v-select>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="transport.type == 'xhttp'">
        <v-select
          hide-details
          :label="$t('networkCenter.xhttpMode')"
          :items="xhttpModes"
          v-model="transport.mode"
        ></v-select>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="data.type === 'vless' && transport.type === 'xhttp'">
        <v-switch hide-details color="primary" label="HTTP/3 (TLS · UDP)" true-value="h3" false-value="auto" v-model="transport.http_version" />
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="hasHost">
        <v-text-field hide-details :label="$t('transport.host')" v-model="transport.host"></v-text-field>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="hasPath">
        <v-text-field hide-details :label="$t('transport.path')" v-model="transport.path"></v-text-field>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="transport.type == 'grpc'">
        <v-text-field hide-details :label="$t('transport.grpcServiceName')" v-model="transport.service_name"></v-text-field>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="transport.type == 'grpc'">
        <v-text-field hide-details label="Authority" v-model="transport.authority"></v-text-field>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="transport.type == 'grpc'">
        <v-switch hide-details color="primary" :label="$t('networkCenter.multiMode')" v-model="transport.multi_mode"></v-switch>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="supportsProxyProtocol">
        <v-switch hide-details color="primary" :label="$t('networkCenter.proxyProtocol')" v-model="transport.accept_proxy_protocol"></v-switch>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="supportsTrustedXff">
        <v-combobox
          hide-details
          chips
          closable-chips
          multiple
          :label="$t('networkCenter.trustedXff')"
          v-model="transport.trusted_x_forwarded_for"
        ></v-combobox>
      </v-col>
    </v-row>
  </v-card>
</template>

<script lang="ts">
export default {
  props: ['data'],
  data() {
    return {
      drafts:new Map<string,Record<string,any>>(),
      transportTypes: [
        { title: 'XHTTP', value: 'xhttp' },
        { title: 'RAW', value: 'raw' },
        { title: 'mKCP', value: 'kcp' },
        { title: 'WebSocket', value: 'ws' },
        { title: 'gRPC', value: 'grpc' },
        { title: 'HTTPUpgrade', value: 'httpupgrade' },
      ],
      xhttpModes: ['auto', 'packet-up', 'stream-up', 'stream-one'],
    }
  },
  computed: {
    transport() { return this.data.transport??{} },
    hasHost(): boolean {
      return ['xhttp', 'ws', 'httpupgrade'].includes(this.transport.type)
    },
    hasPath(): boolean {
      return ['xhttp', 'ws', 'httpupgrade'].includes(this.transport.type)
    },
    supportsProxyProtocol(): boolean {
      return ['raw', 'tcp', 'ws', 'httpupgrade'].includes(this.transport.type)
    },
    supportsTrustedXff(): boolean {
      return ['xhttp', 'ws', 'grpc', 'httpupgrade'].includes(this.transport.type)
    },
  },
  methods: {
    choose(type:string) {
      const current=this.transport
      this.drafts.set(current.type==='tcp'?'raw':current.type,current)
      const defaults:Record<string,any>={
        xhttp:{path:'/xhttp',mode:'auto'},ws:{path:'/'},httpupgrade:{path:'/'}
      }
      this.data.transport=this.drafts.get(type)??{type,...defaults[type]}
    }
  },
}
</script>
