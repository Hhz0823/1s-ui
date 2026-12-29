<template>
  <v-dialog transition="dialog-bottom-transition" width="min(800px, calc(100vw - 24px))" scrollable>
    <v-card class="rounded-lg outbound-editor">
      <v-card-title class="d-flex align-center ga-2">
        <v-icon icon="mdi-arrow-top-right" color="primary" size="21"/>
        {{ $t('actions.' + title) + " " + $t('objects.outbound') }}
      </v-card-title>
      <v-divider></v-divider>
      <v-card-text>
        <v-container style="padding: 0;">
          <v-tabs
            v-model="tab"
            color="primary" density="compact" class="mb-4"
          >
            <v-tab value="t1">{{ $t('client.basics') }}</v-tab>
            <v-tab value="t2">{{ $t('client.external') }}</v-tab>
          </v-tabs>
          <v-window v-model="tab" :touch="false">
            <v-window-item value="t1" eager>
              <v-row>
                <v-col cols="12" sm="6">
                  <v-select
                  hide-details
                  :label="$t('type')"
                  :items="outboundTypeItems"
                  :model-value="outbound.type"
                  @update:modelValue="changeType">
                  </v-select>
                </v-col>
                <v-col cols="12" sm="6">
                  <v-text-field v-model="outbound.tag" :label="$t('objects.tag')" hide-details></v-text-field>
                </v-col>
              </v-row>
              <div v-if="outbound.type===outTypes.Tsubasa">
                <ProtocolFields mode="outbound" :protocol="outbound.type" :model-value="outbound"
                  @update:model-value="outbound.link=$event.link?.trim()||''"/>
                <p v-if="!issue" class="text-caption">{{ $t(keepLink&&!outbound.link?'flow.tsubasaKeep':'flow.tsubasaHint') }}</p>
              </div>
              <div v-else-if="outbound.type===outTypes.Xray" class="native-exit">
                <v-select :model-value="nativeType" :items="nativeItems" :label="$t('pages.selectProtocol')" hide-details
                  @update:model-value="changeNative"/>
                <template v-if="nativeType">
                  <Wireguard v-if="nativeType==='wireguard'" :data="outbound.config.settings" native/>
                  <ProtocolFields tier="basic" mode="native" xray :key="nativeType+nativeRevision"
                    :model-value="outbound.config" :protocol="nativeType" :variant="outbound.config.streamSettings?.security"
                    @update:model-value="outbound.config={settings:{},...$event}" @valid="nativeValid=$event"/>
                  <p v-if="outbound.config.streamSettings?.tlsSettings?.allowInsecure" class="text-warning">{{ $t('networkCenter.insecureTls') }}</p>
                </template>
                <p v-else>{{ $t('networkCenter.nativeCustom') }}</p>
              </div>
              <template v-else-if="NoDial.includes(outbound.type)">
                <v-autocomplete v-model="outbound.outbounds" class="mt-3" :items="choices" :no-data-text="$t('flow.noExit')"
                  :label="$t('pages.outbounds')" multiple chips closable-chips hide-details @update:model-value="checkGroupDefault"/>
                <v-select v-if="outbound.type===outTypes.Selector" class="mt-3" v-model="outbound.default"
                  :items="outbound.outbounds" :label="$t('types.lb.defaultOut')" clearable hide-details/>
              </template>
              <OutboundServer v-else-if="!NoServer.includes(outbound.type)" :key="outbound.type" :data="outbound" />
              <Shadowsocks v-if="outbound.type===outTypes.Shadowsocks" direction="out" :data="outbound" />
              <ShadowTls v-if="outbound.type===outTypes.ShadowTLS" :data="outbound" />
              <p v-if="issue" class="text-warning text-body-small mt-3" role="status">{{ issue }}</p>
              <AdvancedOptions v-if="outbound.type!==outTypes.Tsubasa" v-model="advanced"
                :hint="advancedHint" :invalid="nativeInvalid || badDetour || badTls">
                <div :key="outbound.type+nativeRevision">
                  <div v-if="outbound.type===outTypes.Xray" class="native-controls">
                    <Wireguard v-if="nativeType==='wireguard'" :data="outbound.config.settings" native details-only/>
                    <XrayTransport v-if="['socks','http','shadowsocks','vless','vmess','trojan'].includes(nativeType)"
                      :key="'stream'+nativeType+nativeRevision" :data="outbound.config" native/>
                    <ProtocolFields mode="outbound" :variant="nativeType" :key="nativeType+nativeRevision" :protocol="outbound.type" xray
                      :model-value="outbound" @update:model-value="outbound=$event as Outbound" @valid="nativeOptionsValid=$event" />
                    <p>{{ $t('flow.nativeHint') }}</p>
                  </div>
                  <v-switch v-else-if="outbound.type===outTypes.Selector" v-model="outbound.interrupt_exist_connections"
                    :label="$t('types.lb.interruptConn')" color="primary" hide-details/>
                  <UrlTest v-else-if="outbound.type===outTypes.URLTest" :data="outbound" />
                  <template v-else>
                    <Socks v-if="outbound.type===outTypes.SOCKS" :data="outbound" />
                    <Http v-if="outbound.type===outTypes.HTTP" :data="outbound" />
                    <v-row v-if="[outTypes.Trojan,outTypes.Shadowsocks].includes(outbound.type)" dense class="mb-3">
                      <v-col cols="12" sm="6"><Network :data="outbound" /></v-col>
                      <v-col v-if="outbound.type===outTypes.Shadowsocks" cols="12" sm="6"><UoT :data="outbound" /></v-col>
                    </v-row>
                    <Vmess v-if="outbound.type===outTypes.VMess" :data="outbound" />
                    <Hysteria v-if="outbound.type===outTypes.Hysteria" direction="out" :data="outbound" />
                    <Naive v-if="outbound.type===outTypes.Naive" direction="out" :data="outbound" />
                    <Vless v-if="outbound.type===outTypes.VLESS" :data="outbound" />
                    <Tuic v-if="outbound.type===outTypes.TUIC" direction="out" :data="outbound" />
                    <Hysteria2 v-if="outbound.type===outTypes.Hysteria2" direction="out" :data="outbound" />
                    <AnyTls v-if="outbound.type===outTypes.AnyTls" :data="outbound" direction="out" />
                    <Tor v-if="outbound.type===outTypes.Tor" :data="outbound" />
                    <Ssh v-if="outbound.type===outTypes.SSH" :data="outbound" />
                    <Transport v-if="outbound.transport" :data="outbound" />
                    <OutTLS v-if="outbound.tls?.enabled" details-only :outbound="outbound" />
                    <Multiplex v-if="outbound.multiplex" direction="out" :data="outbound" />
                    <Dial :dial="outbound" :available-tags="choices" />
                  </template>
                </div>
                <ProtocolAdvanced
                  :model-value="outbound"
                  mode="outbound"
                  :protocol="outbound.type"
                  :disabled="loading"
                  @update:model-value="applyAdvanced"
                />
              </AdvancedOptions>
            </v-window-item>
            <v-window-item value="t2">
              <v-row>
                <v-col cols="12">
                  <v-text-field v-model="link" type="password" autocomplete="off" :label="$t('client.external')" hide-details />
                </v-col>
                <v-col cols="12" align="center">
                  <v-btn hide-details variant="tonal" :loading="loading" :disabled="!link.trim()" @click="linkConvert">{{ $t('submit') }}</v-btn>
                </v-col>
              </v-row>
            </v-window-item>
          </v-window>
        </v-container>
      </v-card-text>
      <v-card-actions class="flex-wrap">
        <v-spacer></v-spacer>
        <v-btn
          color="primary"
          variant="outlined"
          @click="closeModal"
        >
          {{ $t('actions.close') }}
        </v-btn>
        <v-btn v-if="tab==='t1'"
          color="primary"
          variant="tonal"
          :loading="loading"
          :disabled="!!issue" @click="saveChanges"
        >
          {{ $t('actions.save') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script lang="ts">
import {blockedExits} from '@/utils/routing'
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import OutboundServer from '@/components/OutboundServer.vue'
import Network from '@/components/Network.vue'
import UoT from '@/components/UoT.vue'
import ProtocolFields from '@/components/ProtocolFields.vue'
import ProtocolAdvanced from '@/components/ProtocolAdvanced.vue'
import { nativeForm, nativeProtocols, nativeProblem, newNativeExit } from '@/utils/protocolFields'
import XrayTransport from '@/components/XrayTransport.vue'
import Wireguard from '@/components/protocols/Wireguard.vue'
import { OutTypes, createOutbound, type Outbound } from '@/types/outbounds'
import RandomUtil from '@/plugins/randomUtil'
import Dial from '@/components/Dial.vue'
import Multiplex from '@/components/Multiplex.vue'
import Transport from '@/components/Transport.vue'
import OutTLS from '@/components/tls/OutTLS.vue'
import Socks from '@/components/protocols/Socks.vue'
import Http from '@/components/protocols/Http.vue'
import Shadowsocks from '@/components/protocols/Shadowsocks.vue'
import Vmess from '@/components/protocols/Vmess.vue'
import Hysteria from '@/components/protocols/Hysteria.vue'
import Naive from '@/components/protocols/Naive.vue'
import ShadowTls from '@/components/protocols/OutShadowTls.vue'
import Vless from '@/components/protocols/Vless.vue'
import Tuic from '@/components/protocols/Tuic.vue'
import Hysteria2 from '@/components/protocols/Hysteria2.vue'
import Tor from '@/components/protocols/Tor.vue'
import Ssh from '@/components/protocols/Ssh.vue'
import UrlTest from '@/components/protocols/UrlTest.vue'
import HttpUtils from '@/plugins/httputil'
import AnyTls from '@/components/protocols/AnyTls.vue'
import Data from '@/store/modules/data'

const isOpenWrtLite = import.meta.env.VITE_OPENWRT_LITE === 'true'

export default {
  props: ['openSettings', 'visible', 'data', 'id', 'tags', 'initialType'],
  emits: ['close'],
  data() {
    return {
      drafts: new Map<string,string>(),
      nativeValid:true,
      nativeOptionsValid:true,
      nativeRevision:0,
      advanced:Boolean(this.openSettings),
      keepLink:false,
      initialTag:'',
      generatedTag:'',
      draftRevision: null as number | null,
      outbound: createOutbound("direct",{ "tag": "" }),
      title: "add",
      tab: "t1",
      link: "",
      loading: false,
      outTypes: OutTypes,
      NoDial: [OutTypes.Selector, OutTypes.URLTest],
      NoServer: [OutTypes.Xray, OutTypes.Tsubasa, OutTypes.Direct, OutTypes.Selector, OutTypes.URLTest, OutTypes.Tor],
    }
  },
  computed: {
    choices():string[]{
      const nodes=[...Data().outbounds,...Data().endpoints]
      const blocked=blockedExits(nodes,this.initialTag)
      return (this.tags ?? []).filter((tag:string)=>!blocked.has(tag) && tag!==this.outbound.tag)
    },
    nativeType():string {
      return this.outbound.type===OutTypes.Xray?nativeForm(this.outbound.config):''
    },
    nativeItems(){
      const items=Object.entries(nativeProtocols).map(([value,title])=>({title,value}))
      if(!this.nativeType || this.drafts.has('native/'))items.push({title:this.$t('flow.native')+' · JSON',value:''})
      return items
    },
    nativeIssue():string {
      return this.outbound.type===OutTypes.Xray?nativeProblem(this.outbound.config):''
    },
    badTls():boolean {
      const tls=this.outbound.tls
      return !!tls?.enabled && Number(tls.min_version)>Number(tls.max_version)
    },
    badDetour():boolean {
      const o=this.outbound
      return o.detour!=null && !this.choices.includes(o.detour)
    },
    nativeInvalid():boolean{
      return this.outbound.type===OutTypes.Xray && (!this.nativeOptionsValid || ['wgBadPsk','wgBadInterval'].includes(this.nativeIssue))
    },
    advancedHint():string{
      if(this.outbound.type===OutTypes.Xray)return this.$t('networkCenter.moreTransport')+' · JSON'
      if(this.NoDial.includes(this.outbound.type))return this.$t('networkCenter.groupOptions')
      return this.$t(this.outbound.transport?'networkCenter.moreOutbound':'networkCenter.moreEndpoint')
    },
    issue():string{
      const o=this.outbound
      if (!o.tag?.trim() || o.tag!==o.tag.trim()) return this.$t('flow.duplicate')
      if(o.type===OutTypes.Tsubasa){
        if(this.keepLink && !o.link)return ''
        try {
          const url=new URL(o.link)
          if(url.protocol==='tsubasa:' && url.username && url.hostname && Number(url.port)>0)return ''
        } catch { /* Display the same hint for missing and malformed links. */ }
        return this.$t('flow.tsubasaHint')
      }
      if(o.type===OutTypes.Xray){
        if(!Data().routing?.shared)return this.$t('flow.nativeOnly')
        if(!this.nativeValid || !this.nativeOptionsValid)return this.$t('networkCenter.checkOptions')
        if(!this.nativeType && !this.outbound.config?.settings)return this.$t('flow.nativeBad')
        return this.nativeIssue?this.$t('networkCenter.'+this.nativeIssue):''
      }
      if(this.NoDial.includes(o.type)){
        if(!o.outbounds?.length || o.outbounds.some((tag:string)=>!this.choices.includes(tag)) ||
          (o.default && !o.outbounds.includes(o.default))) return this.$t('flow.needGroup')
      } else if(this.badDetour) return this.$t('flow.needExit')
      if(!this.NoServer.includes(o.type)){
        if(typeof o.server!=='string' || !o.server.trim())return this.$t('networkCenter.needHost')
        const range=o.type===OutTypes.Hysteria2 && o.server_ports?.length
        const defaultSSH=o.type===OutTypes.SSH && !o.server_port
        if(!range && !defaultSSH && (!Number.isInteger(o.server_port)||o.server_port<1||o.server_port>65535))return this.$t('networkCenter.checkPort')
        if([OutTypes.VMess,OutTypes.VLESS,OutTypes.TUIC].includes(o.type) && !o.uuid?.trim?.())return this.$t('networkCenter.needId')
        if(([OutTypes.Trojan,OutTypes.AnyTls].includes(o.type) ||
           o.type===OutTypes.Shadowsocks && o.method!=='none' || o.type===OutTypes.ShadowTLS && o.version>1) && !o.password)return this.$t('networkCenter.needPassword')
        if(this.badTls)return this.$t('networkCenter.tlsVersionOrder')
      }
      return ''
    },
    outboundTypeItems() {
      return Object.keys(this.outTypes)
        .map((key, index) => ({ title: key==='Xray'?this.$t('flow.native'):key, value: Object.values(this.outTypes)[index] }))
        .filter(item => !isOpenWrtLite || item.value !== OutTypes.Naive)
        .filter(item => item.value!==OutTypes.Xray || Data().routing?.shared || this.outbound.type===OutTypes.Xray)
    },
  },
  methods: {
    changeNative(protocol:string) {
      if(protocol===this.nativeType)return
      this.drafts.set('native/'+this.nativeType,JSON.stringify({config:this.outbound.config,network:this.outbound.network}))
      const saved=this.drafts.get('native/'+protocol)
      const {config,network}=saved?JSON.parse(saved):{config:newNativeExit(protocol)}
      this.outbound.config=config
      this.outbound.network=protocol==='http'?'tcp':network
      this.nativeValid=this.nativeOptionsValid=true
    },
    checkGroupDefault(){
      if(!this.outbound.outbounds?.includes(this.outbound.default))delete this.outbound.default
    },
    applyAdvanced(options: Record<string, any>) {
      this.outbound = createOutbound(this.outbound.type, options)
      this.nativeRevision++
      this.nativeValid=this.nativeOptionsValid=true
    },
    updateData(id: number) {
      this.drafts.clear()
      this.keepLink=false
      this.initialTag=this.generatedTag=this.link=''
      if (id > 0) {
        const newData = JSON.parse(this.$props.data)
        this.keepLink=newData.type===OutTypes.Tsubasa
        this.outbound = createOutbound(newData.type, this.keepLink?{id,tag:newData.tag}:newData)
        this.initialTag=this.outbound.tag
        this.title = "edit"
      }
      else {
        const type=this.initialType || 'direct'
        this.generatedTag=type+'-'+RandomUtil.randomSeq(3)
        this.outbound=createOutbound(type,{tag:this.generatedTag})
        this.title = "add"
      }
      if(this.outbound.type===OutTypes.Xray && !id)this.outbound.config=newNativeExit('socks')
      this.nativeValid=this.nativeOptionsValid=true
      this.advanced=Boolean(this.openSettings)
      this.tab = "t1"
    },
    changeType(type:string) {
      const prev=this.outbound
      if (!type || type===prev.type) return
      this.drafts.set(prev.type,JSON.stringify(prev))
      let tag=prev.tag
      if(!this.id && tag===this.generatedTag) {
        this.generatedTag=type+'-'+RandomUtil.randomSeq(3)
        tag=this.generatedTag
      }
      const cached=this.drafts.get(type)
      const shared=this.NoServer.includes(type)?{}:{server:prev.server,server_port:prev.server_port}
      this.outbound=createOutbound(type,{...(cached?JSON.parse(cached):shared),id:prev.id,tag})
      if(type===OutTypes.Xray && !cached)this.outbound.config=newNativeExit('socks')
      this.nativeValid=this.nativeOptionsValid=true
    },
    closeModal() {
      this.$emit('close')
    },
    async saveChanges() {
      if (!this.$props.visible || this.tab!=='t1' || this.issue || this.loading) return
      if(this.nativeType==='http')this.outbound.network='tcp'
      // check duplicate tag
      const isDuplicatedTag = Data().checkTag("outbound",this.$props.id, this.outbound.tag)
      if (isDuplicatedTag) return

      // save data
      this.loading = true
      const success = await Data().save("outbounds", this.$props.id == 0 ? "new" : "edit", this.outbound, undefined, this.draftRevision)
      if (success) this.closeModal()
      this.loading = false
    },
    async linkConvert() {
      this.link = this.link.trim()
      if (this.link.length>0){
        this.loading = true
        const msg = await HttpUtils.post('api/linkConvert', { link: this.link })
        this.loading = false
        if (msg.success && msg.obj?.type) {
          // Merge with the type defaults so every protocol component finds the
          // fields it binds to (tls, transport, multiplex...).
          this.drafts.set(this.outbound.type,JSON.stringify(this.outbound))
          const tag=this.id || this.outbound.tag!==this.generatedTag ? this.outbound.tag : msg.obj.tag || this.outbound.tag
          this.outbound = createOutbound(msg.obj.type, {...msg.obj,tag,id:this.id||undefined})
          this.nativeRevision++
          this.nativeValid=this.nativeOptionsValid=true
          this.tab = "t1"
          this.link = ""
        }
      }
    }
  },
  watch: {
    visible: {
      // A cross-engine shortcut can open the editor on its first render.
      immediate: true,
      handler(visible, wasVisible) {
        if (visible) {
          this.draftRevision = Data().revision
          this.updateData(this.$props.id)
        } else if (wasVisible) {
          this.drafts.clear()
          this.link=""
          this.outbound=createOutbound("direct",{tag:""})
        }
      },
    },
  },
  components: { XrayTransport, Wireguard, AdvancedOptions, OutboundServer, ProtocolFields, ProtocolAdvanced, Dial, Multiplex, Transport, OutTLS,
    Network, UoT, Socks, Http, Shadowsocks, Vmess, Hysteria, Naive, ShadowTls, Vless, Tuic,
    Hysteria2, AnyTls, Tor, Ssh, UrlTest }
}
</script>
<style scoped>
.outbound-editor>.v-card-text{padding:12px 20px 18px}
.outbound-editor :deep(.advanced-content .v-card){margin-bottom:12px;padding:14px}
.outbound-editor :deep(.advanced-content .v-card-subtitle){padding:0 0 12px}
.outbound-editor :deep(.json-trigger){margin-top:12px}
.outbound-editor>.v-card-actions{padding:12px 16px;border-top:1px solid var(--ui-separator)}
@media(max-width:600px){.outbound-editor>.v-card-text{padding:10px 12px 14px}}
.native-exit,.native-controls {display:grid;min-width:0;grid-template-columns:minmax(0,1fr);gap:12px;margin-block:12px}
.native-exit .protocol-basics{margin:0}
.native-exit>.v-card{padding:12px}
.native-exit p,.native-controls p {font-size:.82rem;color:rgba(var(--v-theme-on-surface),.72);line-height:1.66}

</style>
