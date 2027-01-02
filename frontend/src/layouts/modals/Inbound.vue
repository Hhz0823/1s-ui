<template>
  <v-dialog transition="dialog-bottom-transition" width="min(850px, calc(100vw - 24px))" scrollable>
    <v-card class="rounded-lg inbound-editor" :loading="loading">
      <v-card-title class="d-flex align-center ga-2">
        <v-icon icon="mdi-arrow-bottom-left" color="primary" size="21" />
        <span class="text-truncate">{{ $t('actions.'+title)+' '+$t('objects.inbound') }}</span>
      </v-card-title>
      <v-divider/>
      <v-card-text>
        <v-skeleton-loader type="card, text, list-item-two-line" v-if="loading"/>
        <div v-else>
          <div class="inbound-basics">
            <v-select :model-value="inbound.type" :label="$t('type')" :items="inboundTypeItems"
              hide-details @update:modelValue="chooseType" />
            <v-select :model-value="inbound.core_type" :label="$t('nodeCore.core')" :items="coreItems"
              :disabled="coreItems.length < 2" hide-details @update:modelValue="switchEngine" />
            <v-text-field v-model="inbound.tag" class="entry-tag" :label="$t('networkCenter.nodeName')" hide-details />
          </div>
          <div v-if="inbound.type!==inTypes.Tun" class="inbound-basics listen-row" :class="{'no-tls':!hasTlsPanel}">
            <v-text-field v-model="inbound.listen" :label="$t('in.addr')" dir="ltr" hide-details />
            <v-text-field v-model.number="inbound.listen_port" type="number" min="1" max="65535" :label="$t('in.port')" :suffix="portNetwork" hide-details />
            <v-select v-if="hasTlsPanel" class="entry-tag" :model-value="inbound.tls_id||0"
              :label="$t('objects.tls')+(requiresTLS?' *':'')" :items="tlsItems"
              hide-details @update:model-value="inbound.tls_id=$event" />
          </div>
          <v-alert v-if="coreBlock" type="warning" variant="tonal" density="compact" class="my-2" closable @click:close="coreBlock=''">{{ $t('networkCenter.blockSwitch') }} {{ coreBlock }}</v-alert>
          <v-alert v-else-if="id && originalCore && originalCore!==inbound.core_type && originalType===inbound.type" class="my-2" type="info" variant="tonal" density="compact">{{ $t('networkCenter.switchHint') }}</v-alert>
          <v-alert v-if="coreFallback" type="warning" variant="tonal" density="compact" class="my-2">{{ $t('nodeCore.fallback') }}</v-alert>
          <div :key="formKey" class="required-fields">
            <Shadowsocks v-if="inbound.type===inTypes.Shadowsocks" direction="in" :data="inbound" />
            <template v-if="inbound.type===inTypes.ShadowTLS">
              <ShadowTls :data="inbound" />
              <v-select :model-value="inbound.detour" :items="otherTags" :label="$t('listen.detourText')" clearable
                :hint="inbound.detour ? undefined : $t('networkCenter.protocols.shadowtls')" persistent-hint hide-details="auto" class="mb-3"
                @update:model-value="inbound.detour=$event||undefined"/>
            </template>
            <Wireguard v-if="inbound.type===inTypes.WireGuard" :data="inbound" />
            <ProtocolFields :model-value="inbound" tier="basic" mode="inbound" :protocol="inbound.type" :xray="isXray" :official-hy="isHy"
              @update:model-value="inbound=$event as Inbound" @valid="baseValid=$event"/>
            <Users v-if="hasUser" :clients="clients" :data="initUsers" :allow-create="allowCreateUser" />
            <p v-if="hasUser && initUsers.model==='none' && ['mixed','http','socks'].includes(inbound.type)" class="text-warning text-body-small mt-2">
              {{ $t('networkCenter.manualUsers') }}
            </p>
          </div>
          <AdvancedOptions v-model="advanced" :invalid="badOptions" :hint="$t(hasTransport?'networkCenter.moreTransport':HasInData.includes(inbound.type)?'networkCenter.moreInbound':'networkCenter.quickOptions')">
            <v-tabs v-if="hasConnection || HasInData.includes(inbound.type)" v-model="side" color="primary" density="compact" class="mb-3">
              <v-tab value="s" :class="{'text-error':!optionsValid||hyIssue}">{{ $t('networkCenter.optionsTab') }}</v-tab>
              <v-tab value="l" v-if="hasConnection" :class="{'text-error':!listenValid}">{{ $t(hasLimits?'networkCenter.connectionTab':'networkCenter.tcpTab') }}</v-tab>
              <v-tab value="c" v-if="HasInData.includes(inbound.type)">{{ $t('in.cSide') }}</v-tab>
            </v-tabs>
            <v-window v-model="side" :touch="false" :key="formKey">
              <v-window-item value="s" eager>
                <ProtocolFields :model-value="inbound" tier="advanced" mode="inbound" :protocol="inbound.type" :xray="isXray" :official-hy="isHy"
                  @update:model-value="inbound=$event as Inbound" @valid="optionsValid=$event">
                  <Wireguard v-if="inbound.type===inTypes.WireGuard" :data="inbound" details-only/>
                  <XrayTransport v-if="isXray && hasTransport" :data="inbound" />
                  <Transport v-else-if="!isXray && hasTransport" :data="inbound" :inbound="true" />
                  <v-switch v-if="inbound.type===inTypes.Shadowsocks && !isXray" v-model="(inbound as SSInbound).managed"
                    color="primary" :label="$t('in.ssManageable')" class="mb-2" hide-details />
                </ProtocolFields>
                <v-alert v-if="isHy" type="info" variant="tonal" density="compact" class="mb-3">{{ $t('topo.hyHint') }}</v-alert>
                <Hy2Transport @valid="hyValid=$event" v-if="inbound.type === inTypes.Hysteria2 && !legacyHy" :data="inbound" :port="Number(inbound.listen_port)" />
                <Hysteria2 :legacy-hy="legacyHy" v-if="inbound.type == inTypes.Hysteria2" :official="isHy" direction="in" :data="inbound" />
                <ShadowTls v-if="inbound.type===inTypes.ShadowTLS" :data="inbound" advanced />
                <v-alert v-if="isXray && inboundCdn" type="info" variant="tonal" density="compact" class="mb-3" icon="mdi-cloud-download-outline">
                  <div class="d-flex align-center flex-wrap ga-2">
                    <span>{{ $t('quickAdd.cdnDownlink') }}: {{ inboundCdn.domain }}:{{ inboundCdn.port }}</span>
                    <v-spacer/>
                    <v-btn size="small" variant="text" color="error" @click="removeCdn">{{ $t('in.cdnRemove') }}</v-btn>
                  </div>
                </v-alert>
              </v-window-item>
              <v-window-item v-if="hasConnection" value="l">
                <ProtocolFields :model-value="inbound" mode="listen" :xray="isXray" :protocol="inbound.type"
                  @update:model-value="inbound=$event as Inbound" @valid="listenValid=$event">
                  <v-select v-if="!isXray && inbound.type!==inTypes.ShadowTLS" :model-value="inbound.detour" :items="otherTags"
                    :label="$t('listen.detourText')" clearable density="compact" hide-details class="mb-3"
                    @update:model-value="inbound.detour=$event||undefined" />
                </ProtocolFields>
                <v-row dense v-if="hasLimits">
                  <v-col cols="12" sm="6">
                    <v-text-field v-model.number="uploadLimitMbps" type="number" min="0" step="0.1" suffix="Mbps"
                      :label="$t('in.uploadLimit')" :hint="$t('in.speedLimitHint')" persistent-hint/>
                  </v-col>
                  <v-col cols="12" sm="6">
                    <v-text-field v-model.number="downloadLimitMbps" type="number" min="0" step="0.1" suffix="Mbps"
                      :label="$t('in.downloadLimit')" :hint="$t('in.speedLimitHint')" persistent-hint/>
                  </v-col>
                  <v-col cols="12" sm="4">
                    <v-text-field v-model.number="trafficLimitGB" type="number" min="0" step="1" suffix="GB"
                      :label="$t('in.trafficLimit')" :hint="$t('in.trafficLimitHint')" persistent-hint/>
                  </v-col>
                  <v-col cols="12" sm="4">
                    <v-select v-model="inbound.traffic_reset_day" :items="resetDayItems" :label="$t('in.trafficResetDay')"
                      :hint="$t('in.trafficResetDayHint')" persistent-hint :disabled="!inbound.traffic_limit"/>
                  </v-col>
                  <v-col cols="12" sm="4">
                    <v-text-field v-model.number="ipLimit" type="number" min="0" step="1" :label="$t('in.ipLimit')" :hint="$t('in.ipLimitHint')" persistent-hint/>
                  </v-col>
                </v-row>
              </v-window-item>
              <v-window-item v-if="HasInData.includes(inbound.type)" value="c">
                <OutJsonVue v-if="!isXray" :inData="inbound" :type="inbound.type" />
                <Multiplex v-if="!isXray && Object.hasOwn(inbound,'multiplex')" direction="out" :data="inbound.out_json" />
                <Dial v-if="!isXray && inbound.out_json" :dial="inbound.out_json" mode="client" />
                <v-card>
                  <v-card-text>
                    <v-card-subtitle>{{ $t('in.multiDomain') }}
                      <v-chip color="primary" density="compact" variant="elevated" @click="add_addr"><v-icon icon="mdi-plus" /></v-chip>
                    </v-card-subtitle>
                    <template v-for="addr,index in inbound.addrs">
                      {{ $t('in.addr') }} #{{ (index+1) }} <v-icon icon="mdi-delete" color="error" @click="inbound.addrs?.splice(index,1)" />
                      <v-divider></v-divider>
                      <AddrVue :addr="addr" :hasTls="hasTlsPanel" />
                    </template>
                  </v-card-text>
                </v-card>
              </v-window-item>
            </v-window>
            <ProtocolAdvanced
              v-if="advancedAvailable !== false"
              :model-value="inbound"
              mode="inbound"
              :protocol="inbound.type"
              :xray="isXray" :official-hy="isHy"
              :disabled="loading"
              @update:model-value="applyAdvanced"
            />
          </AdvancedOptions>
        </div>
      </v-card-text>
      <v-divider/>
      <v-card-actions class="flex-wrap inbound-actions">
        <span v-if="!loading && issue" class="text-warning text-body-small" role="status">{{ $t('networkCenter.'+issue) }}</span>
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
          :disabled="!!issue"
          @click="saveChanges"
        >
          {{ $t('actions.save') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script lang="ts">
import { isOpenWrtLite } from '@/utils/panelRoles'
import { inboundProblem, listenNetwork, listensTCP } from '@/utils/protocolFields'
import ProtocolFields from '@/components/ProtocolFields.vue'
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import ProtocolAdvanced from '@/components/ProtocolAdvanced.vue'
import { CoreTypes, InTypes, createInbound, Addr, ShadowTLS, type Hysteria2 as HyInbound, type Shadowsocks as SSInbound, type Inbound } from '@/types/inbounds'
import RandomUtil from '@/plugins/randomUtil'
import Dial from '@/components/Dial.vue'
import Users from '@/components/Users.vue'
import Shadowsocks from '@/components/protocols/Shadowsocks.vue'
import Hy2Transport from '@/components/Hy2Transport.vue'
import Hysteria2 from '@/components/protocols/Hysteria2.vue'
import ShadowTls from '@/components/protocols/ShadowTls.vue'
import Wireguard from '@/components/protocols/Wireguard.vue'
import Multiplex from '@/components/Multiplex.vue'
import Transport from '@/components/Transport.vue'
import XrayTransport from '@/components/XrayTransport.vue'
import AddrVue from '@/components/Addr.vue'
import OutJsonVue from '@/components/OutJson.vue'
import Data from '@/store/modules/data'
import { xrayShadowsocksMethod, protocolCores, switchInboundCore, compatibleCores, coreLabel, fullCores, preferredCore } from '@/utils/quickAddDraft'


export default {
  props: ['initialType','xrayMissing','legacyMasque','legacyHy', 'openSettings', 'visible', 'id', 'inTags', 'tlsConfigs', 'dataSource', 'connectionHost', 'advancedAvailable', 'availableCores'],
  emits: ['close'],
  data() {
    return {
      drafts:new Map<string,string>(),
      advanced:Boolean(this.openSettings),
      baseValid:true,
      formVersion:0,
      optionsValid:true,
      hyValid:true,
      listenValid:true,
      generatedTag:'',
      originalType: '',
      originalTag: '',
      originalCore: '',
      coreBlock:'',
      draftRevision: null as number | null,
      inbound: createInbound("direct",{ id:0, "tag": "" }),
      title: "add",
      loading: false,
      side: "s",
      coreTypes: CoreTypes,
      inTypes: InTypes,
      inboundWithUsers: ['masque', 'mixed', 'socks', 'http', 'shadowsocks', 'vmess', 'trojan', 'naive', 'hysteria', 'shadowtls', 'tuic', 'hysteria2', 'vless', 'anytls'],
      initUsers: {
        model: 'none',
        values: <any>[],
      },
      HasInData: [
        InTypes.SOCKS,
        InTypes.HTTP,
        InTypes.Mixed,
        InTypes.Shadowsocks,
        InTypes.VMess,
        InTypes.ShadowTLS,
        InTypes.Trojan,
        InTypes.Hysteria,
        InTypes.VLESS,
        InTypes.AnyTls,
        InTypes.TUIC,
        InTypes.Hysteria2,
        InTypes.MASQUE,
        InTypes.Naive,
      ],
      HasTls: [
        InTypes.HTTP,
        InTypes.VMess,
        InTypes.Trojan,
        InTypes.Naive,
        InTypes.Hysteria,
        InTypes.TUIC,
        InTypes.Hysteria2,
        InTypes.MASQUE,
        InTypes.VLESS,
        InTypes.AnyTls,
      ],
      OnlyTLS: [InTypes.MASQUE, InTypes.Hysteria, InTypes.Hysteria2, InTypes.TUIC, InTypes.Naive, InTypes.AnyTls ],
    }
  },
  methods: {
    applyAdvanced(options:Record<string,any>) {
      // A JSON edit must not regenerate omitted options or credentials.
      this.inbound=options as Inbound
      this.formVersion++
      this.listenValid=true
    },
    removeCdn() {
      delete (<any>this.inbound).cdn
    },
    async loadData(id: number) {
      this.loading = true
      const inboundArray = this.dataSource?.loadInbounds
        ? await this.dataSource.loadInbounds([id])
        : await Data().loadInbounds([id])
      if (!this.visible || Number(id) !== Number(this.id)) return
      if (!inboundArray?.[0]) {
        this.closeModal()
        return
      }
      this.inbound = inboundArray[0]
      this.formVersion++
      this.originalType = this.inbound.type
      this.originalTag = this.inbound.tag
      this.originalCore = this.inbound.core_type
      if (this.inbound.core_type == CoreTypes.Xray) {
        this.inbound.upload_limit = 0
        this.inbound.download_limit = 0
        this.inbound.traffic_limit = 0
        this.inbound.ip_limit = 0
      }
      if (this.HasInData.includes(this.inbound.type) && this.inbound.out_json == null) {
        this.inbound.out_json = {}
      }
      this.loading = false
    },
    updateData(id: number) {
      this.coreBlock=""
      this.drafts.clear()
      this.generatedTag=''
      if (id > 0) {
        this.loadData(id)
        this.title = "edit"
      }
      else {
        const port = RandomUtil.randomIntRange(10000, 60000)
        this.inbound = createInbound("direct",{ id: 0, core_type: CoreTypes.SingBox, tag: "direct-"+port ,listen: "::", listen_port: port }, this.effectiveHost)
        this.generatedTag=this.inbound.tag
        if (this.HasInData.includes(this.inbound.type)){
          this.inbound.addrs = []
          this.inbound.out_json = {}
        } else {
          delete this.inbound.addrs
          delete this.inbound.out_json
        }
        if (this.initialType && this.inboundTypeItems.some(item=>item.value===this.initialType)) {
          this.chooseType(this.initialType)
        }
        this.title = "add"
        this.loading = false
      }
      this.side = "s"
      this.initUsers = {
        model: this.allowCreateUser?'auto':'none',
        values: [],
      }
    },
    switchEngine(target:string) {
      this.coreBlock=''
      if(target===this.inbound.core_type) return
      if(!this.id){
        const current=this.inbound
        this.drafts.set(current.type+'/'+current.core_type,JSON.stringify(current))
        const cached=this.drafts.get(current.type+'/'+target)
        if(cached){
          this.inbound={...JSON.parse(cached),tag:current.tag,listen:current.listen,listen_port:current.listen_port}
          this.side='s'
          return
        }
        if(target===CoreTypes.Xray && current.type===InTypes.Shadowsocks && 'method' in current && !xrayShadowsocksMethod(current.method)){
          this.coreBlock=this.$t('in.ssMethod')
          return
        }
        this.inbound.core_type=target
        this.changeCore(target)
        return
      }
      const {result,blocked}=switchInboundCore(this.inbound,target)
      if(blocked.length){this.coreBlock=blocked.join(', ');return}
      this.inbound=result as Inbound
      this.side='s'
    },
    chooseType(type:string) {
      this.coreBlock=''
      if(!type || type===this.inbound.type) return
      this.drafts.set(this.inbound.type,JSON.stringify({node:this.inbound,users:this.initUsers}))
      const cached=this.drafts.get(type)
      this.initUsers={model:this.allowCreateUser?'auto':'none',values:[]}
      if(cached){
        const {node:prev,users}=JSON.parse(cached)
        this.initUsers=users
        const custom=this.id || this.inbound.tag!==this.generatedTag
        prev.tag=custom?this.inbound.tag:(this.generatedTag=type+'-'+(prev.listen_port||'tun'))
        this.inbound=prev
        this.side='s'
        if(this.coreItems.some(item=>item.value===prev.core_type)) return
      }
      this.inbound.type=type
      if (!this.id || !this.coreItems.some(item => item.value === this.inbound.core_type)) {
        this.inbound.core_type = preferredCore(type, Data().nodeCores, this.usableCores) ?? this.coreItems[0].value
      }
      this.changeCore()
    },
    changeCore(selectedCore?: string) {
      if (this.isXray || this.isHy) {
        this.inbound.upload_limit = 0
        this.inbound.download_limit = 0
        this.inbound.traffic_limit = 0
        this.inbound.ip_limit = 0
      }
      if (!this.inbound.listen_port) this.inbound.listen_port = RandomUtil.randomIntRange(10000, 60000)
      // Tag change only in add inbound
      const tag = this.$props.id > 0 || this.inbound.tag!==this.generatedTag ? this.inbound.tag
        : (this.generatedTag=this.inbound.type + "-" + this.inbound.listen_port)
      // Use previous data
      const hy = selectedCore && this.inbound.type === InTypes.Hysteria2 ? this.inbound as HyInbound : null
      const ss=selectedCore && this.inbound.type===InTypes.Shadowsocks && 'method' in this.inbound ? this.inbound : null
      const addresses = selectedCore ? this.inbound.addrs : undefined
      const prevConfig = {
        ...(ss && { method:ss.method, password:ss.password, network:!this.isXray && String(ss.network)==='tcp,udp'?undefined:ss.network }),
        ...(hy && !this.isXray && {up_mbps:hy.up_mbps,down_mbps:hy.down_mbps,bbr_profile:hy.bbr_profile,ignore_client_bandwidth:hy.ignore_client_bandwidth}),
        ...(selectedCore && this.hasTlsPanel && {tls_id:this.inbound.tls_id}),
        ...(hy && {hop_ports:hy.hop_ports, hop_interval_seconds:hy.hop_interval_seconds,obfs:hy.obfs}),
        id: this.inbound.id,
        core_type: this.inbound.core_type,
        tag,
        listen: this.inbound.listen ?? "::",
        listen_port: this.inbound.listen_port,
        upload_limit: this.inbound.upload_limit || 0,
        download_limit: this.inbound.download_limit || 0,
        traffic_limit: this.inbound.traffic_limit || 0,
        traffic_reset_day: this.inbound.traffic_reset_day || 1,
        ip_limit: this.inbound.ip_limit || 0,
      }
      this.inbound = createInbound(this.inbound.type, this.inbound.type != this.inTypes.Tun ? prevConfig : { id:this.inbound.id, core_type:this.inbound.core_type, tag }, this.effectiveHost)
      if (this.HasInData.includes(this.inbound.type)){
        this.inbound.addrs = addresses ?? []
        this.inbound.out_json = hy?.out_json ?? {}
      } else {
        delete this.inbound.addrs
        delete this.inbound.out_json
      }
      this.side = "s"
    },
    add_addr() {
      this.inbound.addrs ??= []
      this.inbound.addrs.push(<Addr>{ server: this.effectiveHost, server_port: this.inbound.listen_port })
    },
    closeModal() {
      this.drafts.clear()
      this.$emit('close')
    },
    async saveChanges() {
      if (!this.$props.visible || this.loading || this.issue) return
      if (this.isXray || this.isHy) {
        this.inbound.upload_limit = 0
        this.inbound.download_limit = 0
        this.inbound.traffic_limit = 0
        this.inbound.ip_limit = 0
      }
      // check duplicate tag
      const isDuplicatedTag = this.dataSource?.checkTag
        ? this.dataSource.checkTag(this.inbound.id, this.inbound.tag)
        : Data().checkTag("inbound", this.inbound.id, this.inbound.tag)
      if (isDuplicatedTag) return

      // save data
      this.loading = true
      let clientIds:number[]|'auto' = []
      if (this.hasUser) {
        switch (this.initUsers.model) {
          case 'auto':
            if(!this.allowCreateUser)return
            clientIds='auto'
            break
          case 'all':
            clientIds = this.clients.map((c:any) => c.id)
            break
          case 'group':
            clientIds = this.clients.filter((c:any) => this.initUsers.values.includes(c.group)).map((c:any) => c.id)
            break
          case 'client':
            clientIds = this.initUsers.values
        }
      }
      const success = this.dataSource?.save
        ? await this.dataSource.save(this.$props.id == 0 ? "new" : "edit", this.inbound, clientIds)
        : await Data().save("inbounds", this.$props.id == 0 ? "new" : "edit", this.inbound, clientIds, this.draftRevision)
      if (success) this.closeModal()
      this.loading = false
    },
  },
  computed: {
    portNetwork() { return listenNetwork(this.inbound.type,this.inbound) },
    formKey():string {
      return [this.inbound.type,this.inbound.core_type,this.formVersion].join('/')
    },
    requiresTLS():boolean {
      return this.OnlyTLS.includes(this.inbound.type) || (this.inbound as any).transport?.http_version==='h3'
    },
    tlsItems() {
      return [{title:this.$t('none'),value:0},...(this.tlsConfigs??[]).map((tls:any)=>({title:tls.name,value:tls.id}))]
    },
    otherTags():string[] {
      return (this.inTags??[]).filter((tag:string)=>tag!==this.inbound.tag && tag!==this.originalTag)
    },
    hasTransport():boolean {
      return [InTypes.VLESS,InTypes.VMess,InTypes.Trojan].includes(this.inbound.type) ||
        (this.isXray && [InTypes.Mixed,InTypes.SOCKS,InTypes.HTTP].includes(this.inbound.type) && !!(this.inbound as any).transport)
    },
    hasConnection():boolean {
      return this.hasLimits || (this.isXray && listensTCP(this.inbound.type,this.inbound))
    },
    hasLimits():boolean {
      return !this.isHy && !this.isXray && this.inbound.type!==InTypes.Tun
    },
    targetCores(): string[] {
      const cores = this.availableCores ?? this.dataSource?.availableCores
      if (Array.isArray(cores) && cores.length) return cores
      return isOpenWrtLite ? [CoreTypes.SingBox] : fullCores
    },
    usableCores():string[] {
      return protocolCores(this.targetCores,this.xrayMissing??[],this.inbound.type)
    },
    coreItems(): {title:string, value:string}[] {
      // The full editor also handles protocols outside the quick-add catalog.
      const type = this.inbound.type
      const cores = compatibleCores(type, this.usableCores)
      let items: {title:string, value:string}[]
      if (cores.length) items = [...cores]
      else if (type === InTypes.MASQUE || type === InTypes.WireGuard || type === InTypes.DokodemoDoor) items = [{title:'Xray-core', value:CoreTypes.Xray}]
      else items = [{title:'sing-box', value:CoreTypes.SingBox}]
      if (this.id > 0 && this.originalType === type && this.inbound.core_type === this.originalCore && !items.some(item => item.value === this.inbound.core_type)) {
        items.push({ title: coreLabel(this.inbound.core_type), value: this.inbound.core_type })
      }
      return items
    },
    coreFallback(): boolean {
      if (this.id > 0) return false
      const preferred = preferredCore(this.inbound.type, Data().nodeCores)
      const selected = preferredCore(this.inbound.type, Data().nodeCores, this.usableCores)
      return Boolean(preferred && selected && preferred !== selected)
    },
    // Downloads through a CDN, set by one-click creation (see xhttp_cdn.go).
    inboundCdn(): { domain: string, port: number } | null {
      const cdn = (<any>this.inbound).cdn
      return cdn?.domain ? cdn : null
    },
    uploadLimitMbps: {
      get(): number {
        return Number(((Number(this.inbound.upload_limit) || 0) * 8 / 1_000_000).toFixed(2))
      },
      set(value: number) {
        this.inbound.upload_limit = Math.round(Math.max(0, Number(value) || 0) * 125_000)
      },
    },
    trafficLimitGB: {
      get(): number {
        return Number(((Number(this.inbound.traffic_limit) || 0) / 1024 ** 3).toFixed(2))
      },
      set(value: number) {
        this.inbound.traffic_limit = Math.round(Math.max(0, Number(value) || 0) * 1024 ** 3)
      },
    },
    ipLimit: {
      get(): number {
        return Number(this.inbound.ip_limit) || 0
      },
      set(value: number) {
        this.inbound.ip_limit = Math.max(0, Math.floor(Number(value) || 0))
      },
    },
    resetDayItems(): { title: string, value: number }[] {
      return Array.from({ length: 31 }, (_, index) => ({
        title: this.$t('in.trafficResetDayItem', { day: index + 1 }),
        value: index + 1,
      }))
    },
    downloadLimitMbps: {
      get(): number {
        return Number(((Number(this.inbound.download_limit) || 0) * 8 / 1_000_000).toFixed(2))
      },
      set(value: number) {
        this.inbound.download_limit = Math.round(Math.max(0, Number(value) || 0) * 125_000)
      },
    },
    hyIssue():boolean {
      return this.inbound.type===InTypes.Hysteria2 && !this.legacyHy && !this.hyValid
    },
    badOptions():boolean {
      return !this.optionsValid || this.hyIssue || (this.hasConnection && !this.listenValid)
    },
    issue():string {
      const node=this.inbound
      const port=Number(node.listen_port)
      if(this.badOptions && !this.advanced)return 'reviewOptions'
      if(!this.baseValid)return inboundProblem(node.type,node)||'checkOptions'
      if(!this.optionsValid || this.hyIssue)return 'invalidProtocol'
      if(this.hasConnection && !this.listenValid)return 'invalidConnection'
      if (!node.tag?.trim() || node.tag!==node.tag.trim() || (node.type!==InTypes.Tun && (!Number.isInteger(port)||port<1||port>65535))) return 'invalidListen'
      const server=this.hasTlsPanel && node.tls_id ? this.tlsConfigs?.find((t:any)=>t.id===node.tls_id)?.server : null
      if(this.requiresTLS && (!Number(node.tls_id)||server?.enabled===false))return 'requireTls'
      if(server?.reality?.enabled){
        const tr=(node as any).transport
        if(this.isHy || node.type===InTypes.MASQUE || tr?.http_version==='h3')return 'certificateRequired'
        if(this.isXray && (node.type===InTypes.Hysteria2 || tr?.type && !['tcp','raw','xhttp','grpc'].includes(tr.type)))return 'realityTransport'
      }
      if(this.hasUser && this.initUsers.model==='auto' && !this.allowCreateUser)return 'selectUsers'
      if(this.hasUser && (this.initUsers.model==='all' && !this.clients.length ||
        ['client','group'].includes(this.initUsers.model) && !this.initUsers.values.length))return 'selectUsers'
      if (!this.id && node.type===InTypes.ShadowTLS && (node as ShadowTLS).version===3 && this.initUsers.model!=='auto') {
        const {model,values}=this.initUsers
        const selected=this.clients.some((c:any)=>c.enable!==false && (model==='all'||(model==='group'&&values.includes(c.group))||(model==='client'&&values.includes(c.id))))
        if (!selected) return 'requireShadowUser'
      }
      return ''
    },
    isXray() {
      return this.inbound.core_type == CoreTypes.Xray
    },
    isHy():boolean {return this.inbound.core_type===CoreTypes.Hysteria},
    inboundTypeItems() {
      return Object.entries(InTypes)
        .filter(([,type]) => type !== InTypes.MASQUE || !this.legacyMasque || (this.id > 0 && this.originalType===type))
        .filter(([,type]) => (this.id>0 && type===this.originalType) ||
          ![InTypes.MASQUE,InTypes.DokodemoDoor,InTypes.WireGuard].includes(type) ||
          protocolCores(this.targetCores,this.xrayMissing??[],type).includes(CoreTypes.Xray))
        .map(([title, value]) => ({ title, value }))
    },
    hasTlsPanel() {
      if (this.isXray) {
        // Stream-level TLS/Reality for proxy inbounds; SOCKS/HTTP/Mixed optional.
        return [InTypes.VLESS, InTypes.VMess, InTypes.Trojan, InTypes.Hysteria2, InTypes.MASQUE, InTypes.SOCKS, InTypes.HTTP, InTypes.Mixed].includes(this.inbound.type)
      }
      return this.HasTls.includes(this.inbound.type)
    },
    clients() {
      return this.dataSource?.clients ?? Data().clients ?? []
    },
    effectiveHost() {
      return this.connectionHost || location.hostname
    },
    allowCreateUser():boolean {
      return this.dataSource ? this.dataSource.inboundNewUser===true : Data().inboundNewUser
    },
    hasUser() {
      if (this.$props.id > 0) return false
      if (!this.inboundWithUsers.includes(this.inbound.type)) return false
      if (this.inbound.type == InTypes.ShadowTLS && (<ShadowTLS>this.inbound).version < 3 ) return false
      if ((<any>this.inbound).managed || (this.inbound.type===InTypes.Shadowsocks && (this.inbound as SSInbound).method==='none')) return false
      return true
    },
  },
  watch: {
    formKey() { this.listenValid=true },
    visible: {
      immediate: true,
      handler(newValue) {
        if (newValue) {
          this.draftRevision = Data().revision
          this.loading = true
          this.updateData(this.id)
        } else this.drafts.clear()
      },
    },
    targetCores() {
      if (!this.visible || this.id > 0) return
      if (!this.coreItems.some(item => item.value === this.inbound.core_type)) {
        this.inbound.core_type = preferredCore(this.inbound.type, Data().nodeCores, this.usableCores) ?? this.coreItems[0].value
        this.changeCore()
      }
    },
  },
  components: { AdvancedOptions,Hy2Transport,ProtocolAdvanced,ProtocolFields,Hysteria2,Shadowsocks,
    Users,ShadowTls,Multiplex,Transport,XrayTransport,AddrVue,OutJsonVue,Dial,Wireguard }

}
</script>

<style scoped>
.inbound-editor>.v-card-text{padding:16px 20px;overflow-y:auto}
.inbound-basics{display:grid;grid-template-columns:1fr 1fr 1.25fr;gap:12px;margin-bottom:12px}
.inbound-basics>*{min-width:0}
.listen-row.no-tls{grid-template-columns:2fr 1fr}
.required-fields>.v-card,.inbound-editor :deep(.v-window-item>.v-card){padding:14px;margin-bottom:12px}
.inbound-editor :deep(.v-card-subtitle){padding:0 0 12px}
.inbound-editor :deep(.json-trigger){margin-top:10px}
.inbound-actions{padding:12px 16px}
.inbound-actions [role=status]{flex:1 0 160px}
@media(max-width:650px){
  .inbound-editor>.v-card-text{padding:12px}
  .inbound-basics,.listen-row.no-tls{grid-template-columns:repeat(2,minmax(0,1fr));gap:10px}
  .entry-tag{grid-column:1/-1}
  .inbound-editor :deep(.v-tab){padding-inline:10px;min-width:0;font-size:.8rem}
  .inbound-actions{padding:8px;gap:4px}
  .inbound-actions [role=status]{order:-1;flex-basis:100%}
}
@media(max-width:420px){
  .inbound-basics:not(.listen-row){grid-template-columns:minmax(0,1fr)}
}
</style>
