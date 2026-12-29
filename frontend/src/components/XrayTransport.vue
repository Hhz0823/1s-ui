<template>
  <v-card v-if="!native || transportTypes.some(item=>item.value===kind)" flat class="mb-3 pa-3">
    <v-row dense>
      <v-col cols="12" sm="6" md="4">
        <v-select
          hide-details
          :label="$t('objects.transport')"
          :items="available"
          :model-value="kind"
          @update:model-value="choose"
        ></v-select>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="native && ['none','tls',''].includes(data.streamSettings?.security||'')">
        <v-switch color="primary" v-model="tls" :label="$t('tls.enable')" hide-details />
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="kind == 'xhttp'">
        <v-select
          hide-details
          :label="$t('networkCenter.xhttpMode')"
          :items="xhttpModes"
          :model-value="transport.mode" @update:model-value="set('mode',$event)"
        ></v-select>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="!native && data.type === 'vless' && kind === 'xhttp'">
        <v-switch hide-details color="primary" label="HTTP/3 (TLS · UDP)" true-value="h3" false-value="auto" v-model="transport.http_version" />
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="hasHost">
        <v-text-field hide-details :label="$t('transport.host')" :model-value="transport.host" @update:model-value="set('host',$event)"></v-text-field>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="hasPath">
        <v-text-field hide-details :label="$t('transport.path')" :model-value="transport.path" @update:model-value="set('path',$event)"></v-text-field>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="kind == 'grpc'">
        <v-text-field hide-details :label="$t('transport.grpcServiceName')" :model-value="(native?transport.serviceName:transport.service_name)" @update:model-value="set(native?'serviceName':'service_name',$event)"></v-text-field>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="kind == 'grpc'">
        <v-text-field hide-details label="Authority" :model-value="transport.authority" @update:model-value="set('authority',$event)"></v-text-field>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="kind == 'grpc'">
        <v-switch hide-details color="primary" :label="$t('networkCenter.multiMode')" :model-value="(native?transport.multiMode:transport.multi_mode)" @update:model-value="set(native?'multiMode':'multi_mode',$event)"></v-switch>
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
  props: {data:{type:Object,required:true},native:Boolean},
  data() {
    return {
      drafts:new Map<string,Record<string,any>>(),
      cachedTls:undefined as Record<string,any>|undefined,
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
    kind():string {
      const kind=this.native ? this.data.streamSettings?.network||'raw' : this.data.transport?.type
      return kind==='tcp'?'raw':kind
    },
    available(){
      return this.native && this.data.streamSettings?.security==='reality'
        ? this.transportTypes.filter(item=>['raw','xhttp','grpc'].includes(item.value)) : this.transportTypes
    },
    transport():Record<string,any> {
      return this.native ? this.data.streamSettings?.[this.kind+'Settings']??{} : this.data.transport??{}
    },
    tls:{
      get():boolean {return this.data.streamSettings?.security==='tls'},
      set(enabled:boolean) {
        const stream=this.data.streamSettings??={}
        if(!enabled){
          this.cachedTls=stream.tlsSettings
          delete stream.tlsSettings
        }else if(this.cachedTls)stream.tlsSettings=this.cachedTls
        stream.security=enabled?'tls':'none'
      }
    },
    hasHost(): boolean {
      return ['xhttp', 'ws', 'httpupgrade'].includes(this.kind)
    },
    hasPath(): boolean {
      return ['xhttp', 'ws', 'httpupgrade'].includes(this.kind)
    },
    supportsProxyProtocol(): boolean {
      return !this.native && ['raw','ws','httpupgrade'].includes(this.kind)
    },
    supportsTrustedXff(): boolean {
      return !this.native && ['xhttp','ws','grpc','httpupgrade'].includes(this.kind)
    },
  },
  methods: {
    set(field:string,value:unknown){
      if(!this.native){
        this.data.transport??={type:this.kind}
        this.data.transport[field]=value
        return
      }
      const stream=this.data.streamSettings??={}
      stream[this.kind+'Settings']??={}
      stream[this.kind+'Settings'][field]=value
    },
    choose(type:string) {
      if(!type || type===this.kind)return
      const current=this.kind
      const defaults:Record<string,any>={
        xhttp:{path:'/xhttp',mode:'auto'},ws:{path:'/'},httpupgrade:{path:'/'}
      }
      if(this.native){
        const stream=this.data.streamSettings??={}
        const key=current==='raw' && stream.tcpSettings?'tcpSettings':current+'Settings'
        this.drafts.set(current,stream[key]??{})
        delete stream[key]
        stream.network=type
        const settings=this.drafts.get(type)??stream[type+'Settings']??defaults[type]
        if(settings && Object.keys(settings).length)stream[type+'Settings']=settings
      }else{
        this.drafts.set(current,this.transport)
        this.data.transport=this.drafts.get(type)??{type,...defaults[type]}
      }
    }
  },
}
</script>
