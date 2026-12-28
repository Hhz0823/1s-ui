<template>
  <v-dialog transition="dialog-bottom-transition" width="800" @after-enter="openNodeSettings">
    <v-card class="rounded-lg">
      <v-card-title>
        {{ $t('actions.' + title) + " " + $t('objects.outbound') }}
      </v-card-title>
      <v-divider></v-divider>
      <v-card-text style="padding: 0 16px; overflow-y: scroll;">
        <v-container style="padding: 0;">
          <v-tabs
            v-model="tab"
            align-tabs="center"
          >
            <v-tab value="t1">{{ $t('client.basics') }}</v-tab>
            <v-tab value="t2">{{ $t('client.external') }}</v-tab>
          </v-tabs>
          <v-window v-model="tab">
            <v-window-item value="t1">
              <v-row>
                <v-col cols="12" sm="6" md="4">
                  <v-select
                  hide-details
                  :label="$t('type')"
                  :items="outboundTypeItems"
                  :model-value="outbound.type"
                  @update:modelValue="changeType">
                  </v-select>
                </v-col>
                <v-col cols="12" sm="6" md="8">
                  <v-text-field v-model="outbound.tag" :label="$t('objects.tag')" hide-details></v-text-field>
                </v-col>
              </v-row>
              <p class="text-caption text-medium-emphasis mt-2">{{ $t('flow.draftTip') }}</p>
              <v-alert v-if="issue" variant="tonal" density="compact" type="warning" class="my-2">{{ issue }}</v-alert>
              <div v-if="outbound.type===outTypes.Xray" class="native-exit">
                <p>{{ $t('flow.nativeHint') }}</p>
                <v-btn v-if="!nativeOpen" variant="tonal" size="small" prepend-icon="mdi-eye-outline" @click="nativeOpen=true">{{ $t('flow.nativeEdit') }}</v-btn>
                <template v-else>
                  <div v-if="!nativeText.trim()" class="d-flex align-center flex-wrap ga-2">
                    <span>{{ $t('flow.nativeExample') }}</span>
                    <v-btn v-for="kind in ['VLESS · XHTTP','Trojan','SOCKS5']" :key="kind" size="small" variant="tonal" @click="example(kind)">{{kind}}</v-btn>
                  </div>
                  <v-textarea v-model="nativeText" class="native-json" dir="ltr" autocomplete="off" autocapitalize="off" spellcheck="false"
                    :label="$t('flow.native')+' · JSON'" rows="10" max-rows="18" auto-grow hide-details/>
                </template>
                <v-select @update:model-value="outbound.network=$event" :label="$t('network')" :items="[{title:$t('flow.allNets'),value:''},{title:'TCP',value:'tcp'},{title:'UDP',value:'udp'}]"
                  :disabled="nativeConfig?.protocol==='http'" :model-value="nativeConfig?.protocol==='http'?'tcp':outbound.network||''" hide-details/>
              </div>
              <div v-else-if="outbound.type===outTypes.Tsubasa">
                <ProtocolFields mode="outbound" :protocol="outbound.type" :model-value="outbound"
                  @update:model-value="outbound.link=$event.link?.trim()||''"/>
                <p v-if="!issue" class="text-caption">{{ $t(keepLink&&!outbound.link?'flow.tsubasaKeep':'flow.tsubasaHint') }}</p>
              </div>
              <v-row v-else-if="!NoServer.includes(outbound.type)">
                <v-col cols="12" sm="6" md="4">
                  <v-text-field
                  :label="$t('out.addr')"
                  hide-details
                  v-model="outbound.server">
                  </v-text-field>
                </v-col>
                <v-col cols="12" sm="6" md="4">
                  <v-text-field
                  :label="$t('out.port')"
                  type="number"
                  min="1" max="65535"
                  hide-details
                  v-model.number="outbound.server_port">
                  </v-text-field>
                </v-col>
              </v-row>
              <Socks v-if="outbound.type == outTypes.SOCKS" :data="outbound" />
              <Http v-if="outbound.type == outTypes.HTTP" :data="outbound" />
              <Shadowsocks v-if="outbound.type == outTypes.Shadowsocks" direction="out" :data="outbound" />
              <Vmess v-if="outbound.type == outTypes.VMess" :data="outbound" />
              <Trojan v-if="outbound.type == outTypes.Trojan" :data="outbound" />
              <Hysteria v-if="outbound.type == outTypes.Hysteria" direction="out" :data="outbound" />
              <Naive v-if="outbound.type == outTypes.Naive" direction="out" :data="outbound" />
              <ShadowTls v-if="outbound.type == outTypes.ShadowTLS" :data="outbound" />
              <Vless v-if="outbound.type == outTypes.VLESS" :data="outbound" />
              <Tuic v-if="outbound.type == outTypes.TUIC" direction="out" :data="outbound" />
              <Hysteria2 v-if="outbound.type == outTypes.Hysteria2" direction="out" :data="outbound" />
              <AnyTls v-if="outbound.type == outTypes.AnyTls" :data="outbound" direction="out" />
              <Tor v-if="outbound.type == outTypes.Tor" :data="outbound" />
              <Ssh v-if="outbound.type == outTypes.SSH" :data="outbound" />
              <Selector v-if="outbound.type == outTypes.Selector" :data="outbound" :tags="choices" />
              <UrlTest v-if="outbound.type == outTypes.URLTest" :data="outbound" :tags="choices" />

              <Transport v-if="Object.hasOwn(outbound,'transport')" :data="outbound" />
              <OutTLS v-if="Object.hasOwn(outbound,'tls')" :outbound="outbound" />
              <Multiplex v-if="Object.hasOwn(outbound,'multiplex')" direction="out" :data="outbound" />
              <Dial v-if="![outTypes.Xray,outTypes.Tsubasa].includes(outbound.type) && !NoDial.includes(outbound.type)" :dial="outbound" :available-tags="choices" />
            </v-window-item>
            <v-window-item value="t2">
              <v-row>
                <v-col cols="12">
                  <v-text-field v-model="link" :type="/^\s*tsubasa:/i.test(link)?'password':'text'" autocomplete="off" :label="$t('client.external')" hide-details />
                </v-col>
                <v-col cols="12" align="center">
                  <v-btn hide-details variant="tonal" :loading="loading" @click="linkConvert">{{ $t('submit') }}</v-btn>
                </v-col>
              </v-row>
            </v-window-item>
          </v-window>
        </v-container>
      </v-card-text>
      <v-card-actions class="flex-wrap">
        <ProtocolAdvanced v-if="outbound.type!==outTypes.Tsubasa"
          ref="nodeOptions" :direct="openSettings" @close-node="closeModal"
          :model-value="outbound.type===outTypes.Xray ? {...outbound,config:nativeConfig} : outbound"
          mode="outbound"
          :protocol="outbound.type"
          :disabled="loading || (outbound.type===outTypes.Xray && !nativeConfig)"
          @update:model-value="applyAdvanced"
        />
        <v-spacer></v-spacer>
        <v-btn
          color="primary"
          variant="outlined"
          @click="closeModal"
        >
          {{ $t('actions.close') }}
        </v-btn>
        <v-btn
          color="primary"
          variant="tonal"
          :loading="loading"
          :disabled="!!issue || (outbound.type===outTypes.Xray && !nativeConfig)" @click="saveChanges"
        >
          {{ $t('actions.save') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script lang="ts">
import {blockedExits} from '@/utils/routing'
import ProtocolFields from '@/components/ProtocolFields.vue'
import ProtocolAdvanced from '@/components/ProtocolAdvanced.vue'
import { OutTypes, createOutbound } from '@/types/outbounds'
import RandomUtil from '@/plugins/randomUtil'
import Dial from '@/components/Dial.vue'
import Multiplex from '@/components/Multiplex.vue'
import Transport from '@/components/Transport.vue'
import OutTLS from '@/components/tls/OutTLS.vue'
import Direct from '@/components/protocols/Direct.vue'
import Socks from '@/components/protocols/Socks.vue'
import Http from '@/components/protocols/Http.vue'
import Shadowsocks from '@/components/protocols/Shadowsocks.vue'
import Vmess from '@/components/protocols/Vmess.vue'
import Trojan from '@/components/protocols/Trojan.vue'
import Wireguard from '@/components/protocols/Wireguard.vue'
import Hysteria from '@/components/protocols/Hysteria.vue'
import Naive from '@/components/protocols/Naive.vue'
import ShadowTls from '@/components/protocols/OutShadowTls.vue'
import Vless from '@/components/protocols/Vless.vue'
import Tuic from '@/components/protocols/Tuic.vue'
import Hysteria2 from '@/components/protocols/Hysteria2.vue'
import Tor from '@/components/protocols/Tor.vue'
import Ssh from '@/components/protocols/Ssh.vue'
import Selector from '@/components/protocols/Selector.vue'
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
      nativeText:'',
      nativeOpen:false,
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
    nativeConfig():Record<string,any>|null {
      if(this.outbound.type!==OutTypes.Xray)return null
      try{
        const c=JSON.parse(this.nativeText)
        if(!c || !['vless','vmess','socks','http','trojan','shadowsocks','hysteria','masque','wireguard'].includes(c.protocol) ||
          !c.settings || typeof c.settings!=='object' || Array.isArray(c.settings))return null
        delete c.tag
        return c
      }catch{return null}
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
        return !this.nativeConfig && this.nativeText.trim()?this.$t('flow.nativeBad'):''
      }
      if(this.NoDial.includes(o.type)){
        if(!o.outbounds?.length || o.outbounds.some((tag:string)=>!this.choices.includes(tag)) ||
          (o.default && !o.outbounds.includes(o.default))) return this.$t('flow.needGroup')
      } else if(o.detour!=null && !this.choices.includes(o.detour)) return this.$t('flow.needExit')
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
    example(kind:string) {
      if(this.nativeText.trim())return
      const settings={address:'exit.example.org',port:443}
      const tls={security:'tls',tlsSettings:{serverName:settings.address}}
      const config=kind==='SOCKS5'?{protocol:'socks',settings:{...settings,port:1080}}:
        kind==='Trojan'?{protocol:'trojan',settings:{...settings,password:''},streamSettings:tls}:
        {protocol:'vless',settings:{...settings,id:'',encryption:'none'},streamSettings:{...tls,network:'xhttp',xhttpSettings:{path:'/'}}}
      this.nativeText=JSON.stringify(config,null,2)
    },
    openNodeSettings() {
      if (this.openSettings && this.visible && this.id > 0) {
        const editor = this.$refs.nodeOptions as { open: () => void } | undefined
        editor?.open()
      }
    },
    async applyAdvanced(options: Record<string, any>) {
      this.outbound = createOutbound(this.outbound.type, options)
      if(this.outbound.type===OutTypes.Xray){
        this.nativeText=JSON.stringify(options.config || {},null,2)
        this.nativeOpen=true
      }
      if (this.openSettings) await this.saveChanges()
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
      this.nativeText=this.outbound.type===OutTypes.Xray && this.outbound.config?JSON.stringify(this.outbound.config,null,2):''
      this.nativeOpen=!this.nativeText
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
    },
    closeModal() {
      this.updateData(0) // reset
      this.$emit('close')
    },
    async saveChanges() {
      if (!this.$props.visible || this.issue || this.loading) return
      if(this.outbound.type===OutTypes.Xray){
        if(!this.nativeConfig)return
        this.outbound.config=this.nativeConfig
        if(this.nativeConfig.protocol==='http')this.outbound.network='tcp'
      }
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
          if (this.$props.id > 0) this.outbound.id = this.$props.id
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
          this.nativeText=''
          this.nativeOpen=false
          this.link=""
          this.outbound=createOutbound("direct",{tag:""})
        }
      },
    },
  },
  components: { ProtocolFields, ProtocolAdvanced, Dial, Multiplex, Transport, OutTLS,
    Direct, Socks, Http, Shadowsocks, Vmess, Trojan,
    Wireguard, Hysteria, Naive, ShadowTls, Vless, Tuic,
    Hysteria2, AnyTls, Tor, Ssh, Selector, UrlTest }
}
</script>
<style scoped>
.native-exit {display:grid;gap:13px;margin-block:13px 19px}
.native-exit p,.native-exit span {font-size:.82rem;color:rgba(var(--v-theme-on-surface),.72);line-height:1.66}
.native-json :deep(textarea){font:13px/1.56 ui-monospace,SFMono-Regular,Consolas,monospace}
</style>
