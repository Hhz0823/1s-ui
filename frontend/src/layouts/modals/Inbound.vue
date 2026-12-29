<template>
  <v-dialog transition="dialog-bottom-transition" width="800">
    <v-card class="rounded-lg" :loading="loading">
      <v-card-title>
        {{ $t('actions.' + title) + " " + $t('objects.inbound') }}
      </v-card-title>
      <v-divider></v-divider>
      <v-skeleton-loader
          class="mx-auto border"
          width="95%"
          type="card, text, divider, list-item-two-line"
          v-if="loading"
        ></v-skeleton-loader>
      <v-card-text style="padding: 0 16px; overflow-y: scroll;">
        <v-container style="padding: 0;" :hidden="loading">
          <v-row>
            <v-col cols="12" sm="6" md="4">
              <v-select :model-value="inbound.type" :label="$t('type')" :items="inboundTypeItems"
                hide-details @update:modelValue="chooseType" />
            </v-col>
            <v-col cols="12" sm="6" md="4">
              <v-select :model-value="inbound.core_type" :label="$t('nodeCore.core')" :items="coreItems"
                :disabled="coreItems.length < 2" hide-details @update:modelValue="switchEngine" />
            </v-col>
            <v-col cols="12" sm="6" md="4">
              <v-text-field v-model="inbound.tag" :label="$t('objects.tag')" hide-details></v-text-field>
            </v-col>
          </v-row>
          <p v-if="!id && initialType" class="text-body-small text-medium-emphasis my-2">{{ $t('networkCenter.protocols.'+inbound.type) }}</p>
          <v-alert v-if="coreBlock" type="warning" variant="tonal" density="compact" class="my-2" closable @click:close="coreBlock=''">{{ $t('networkCenter.blockSwitch') }} {{ coreBlock }}</v-alert>
          <v-alert v-else-if="id && originalCore && originalCore!==inbound.core_type && originalType===inbound.type" class="my-2" type="info" variant="tonal" density="compact">{{ $t('networkCenter.switchHint') }}</v-alert>
          <v-alert v-if="coreFallback" type="warning" variant="tonal" density="compact" class="my-2">
            {{ $t('nodeCore.fallback') }}
          </v-alert>
          <v-row v-if="!isHy && inbound.listen_port && inbound.type !== inTypes.Tun">
            <v-col cols="12" sm="6">
              <v-text-field
                v-model.number="uploadLimitMbps"
                type="number"
                min="0"
                step="0.1"
                suffix="Mbps"
                :label="$t('in.uploadLimit')"
                :hint="$t('in.speedLimitHint')"
                persistent-hint
                :disabled="isXray"
              />
            </v-col>
            <v-col cols="12" sm="6">
              <v-text-field
                v-model.number="downloadLimitMbps"
                type="number"
                min="0"
                step="0.1"
                suffix="Mbps"
                :label="$t('in.downloadLimit')"
                :hint="$t('in.speedLimitHint')"
                persistent-hint
                :disabled="isXray"
              />
            </v-col>
          </v-row>
          <v-row v-if="!isHy && inbound.listen_port && inbound.type !== inTypes.Tun">
            <v-col cols="12" sm="4">
              <v-text-field
                v-model.number="trafficLimitGB"
                type="number"
                min="0"
                step="1"
                suffix="GB"
                :label="$t('in.trafficLimit')"
                :hint="$t('in.trafficLimitHint')"
                persistent-hint
                :disabled="isXray"
              />
            </v-col>
            <v-col cols="12" sm="4">
              <v-select
                v-model="inbound.traffic_reset_day"
                :items="resetDayItems"
                :label="$t('in.trafficResetDay')"
                :hint="$t('in.trafficResetDayHint')"
                persistent-hint
                :disabled="isXray || !inbound.traffic_limit"
              />
            </v-col>
            <v-col cols="12" sm="4">
              <v-text-field
                v-model.number="ipLimit"
                type="number"
                min="0"
                step="1"
                :label="$t('in.ipLimit')"
                :hint="$t('in.ipLimitHint')"
                persistent-hint
                :disabled="isXray"
              />
            </v-col>
          </v-row>
          <v-alert v-if="isXray && inbound.listen_port && inbound.type !== inTypes.Tun" type="info" variant="tonal" density="compact" class="mb-3">
            {{ $t('in.speedLimitUnsupported') }}
          </v-alert>
          <v-tabs
            v-if="HasInData.includes(inbound.type)"
            v-model="side"
            density="compact"
            fixed-tabs
            align-tabs="center"
          >
            <v-tab value="s">{{ $t('in.sSide') }}</v-tab>
            <v-tab value="c">{{ $t('in.cSide') }}</v-tab>
          </v-tabs>
          <v-window v-model="side" style="margin-top: 10px;">
            <v-window-item value="s">
              <Listen :data="inbound" :inTags="inTags" v-if="inbound.type != inTypes.Tun" />
              <Direct v-if="inbound.type == inTypes.Direct" :data="inbound" />
              <Shadowsocks v-if="inbound.type == inTypes.Shadowsocks" direction="in" :data="inbound" />
              <Hysteria v-if="inbound.type == inTypes.Hysteria" direction="in" :data="inbound" />
              <v-alert v-if="isHy" type="info" variant="tonal" density="compact">{{ $t('topo.hyHint') }}</v-alert>
              <Hy2Transport v-if="inbound.type === inTypes.Hysteria2 && !legacyHy" :data="inbound" :port="Number(inbound.listen_port)" />
              <Hysteria2 :legacy-hy="legacyHy" v-if="inbound.type == inTypes.Hysteria2 && !isXray" :official="isHy" direction="in" :data="inbound" />
              <XrayHysteria2 v-if="inbound.type == inTypes.Hysteria2 && isXray" :data="inbound" />
              <Naive v-if="inbound.type == inTypes.Naive" direction="in" :data="inbound" />
              <ShadowTls v-if="inbound.type == inTypes.ShadowTLS" direction="in" :data="inbound" />
              <Tuic v-if="inbound.type == inTypes.TUIC" direction="in" :data="inbound" />
              <Tun v-if="inbound.type == inTypes.Tun" :data="inbound" />
              <AnyTls v-if="inbound.type == inTypes.AnyTls" :data="inbound" direction="in" />
              <TProxy v-if="inbound.type == inTypes.TProxy" :inbound="inbound" />
              <DokodemoDoor v-if="inbound.type == inTypes.DokodemoDoor" :data="inbound" />
              <Wireguard v-if="inbound.type == inTypes.WireGuard" :data="inbound" />
              <XrayTransport v-if="isXray && inbound.type != inTypes.Hysteria2 && inbound.type != inTypes.WireGuard && inbound.type != inTypes.DokodemoDoor && Object.hasOwn(inbound,'transport')" :data="inbound" />
              <Transport v-else-if="!isXray && Object.hasOwn(inbound,'transport')" :data="inbound" />
              <v-alert
                v-if="isXray && inboundCdn"
                type="info"
                variant="tonal"
                density="compact"
                class="mb-3"
                icon="mdi-cloud-download-outline"
              >
                <div class="d-flex align-center flex-wrap ga-2">
                  <span>{{ $t('quickAdd.cdnDownlink') }}: {{ inboundCdn.domain }}:{{ inboundCdn.port }}</span>
                  <v-spacer />
                  <v-btn size="small" variant="text" color="error" @click="removeCdn">{{ $t('in.cdnRemove') }}</v-btn>
                </div>
              </v-alert>
              <Users v-if="hasUser" :clients="clients" :data="initUsers" />
              <InTls v-if="hasTlsPanel"  :inbound="inbound" :tlsConfigs="tlsConfigs" :tls_id="inbound.tls_id" />
              <Multiplex v-if="!isXray && MuxAvailable.includes(inbound.type)" direction="in" :data="inbound" />
            </v-window-item>
            <v-window-item value="c">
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
        </v-container>
      </v-card-text>
      <v-card-actions class="flex-wrap">
        <ProtocolAdvanced
          v-if="advancedAvailable !== false"
          ref="nodeOptions" @close-node="closeModal"
          :direct="openSettings"
          :model-value="inbound"
          mode="inbound"
          :protocol="inbound.type"
          :xray="isXray" :official-hy="isHy"
          :disabled="loading"
          @update:model-value="acceptOptions"
        />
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
import ProtocolAdvanced from '@/components/ProtocolAdvanced.vue'
import { CoreTypes, InTypes, createInbound, Addr, ShadowTLS, type Inbound } from '@/types/inbounds'
import RandomUtil from '@/plugins/randomUtil'
import Dial from '@/components/Dial.vue'
import Listen from '@/components/Listen.vue'
import Direct from '@/components/protocols/Direct.vue'
import Users from '@/components/Users.vue'
import Shadowsocks from '@/components/protocols/Shadowsocks.vue'
import Hysteria from '@/components/protocols/Hysteria.vue'
import Hy2Transport from '@/components/Hy2Transport.vue'
import Hysteria2 from '@/components/protocols/Hysteria2.vue'
import Naive from '@/components/protocols/Naive.vue'
import ShadowTls from '@/components/protocols/ShadowTls.vue'
import Tuic from '@/components/protocols/Tuic.vue'
import Tun from '@/components/protocols/Tun.vue'
import AnyTls from '@/components/protocols/AnyTls.vue'
import InTls from '@/components/tls/InTLS.vue'
import TProxy from '@/components/protocols/TProxy.vue'
import DokodemoDoor from '@/components/protocols/DokodemoDoor.vue'
import Wireguard from '@/components/protocols/Wireguard.vue'
import XrayHysteria2 from '@/components/protocols/XrayHysteria2.vue'
import Multiplex from '@/components/Multiplex.vue'
import Transport from '@/components/Transport.vue'
import XrayTransport from '@/components/XrayTransport.vue'
import AddrVue from '@/components/Addr.vue'
import OutJsonVue from '@/components/OutJson.vue'
import Data from '@/store/modules/data'
import { protocolCores, switchInboundCore, compatibleCores, coreLabel, fullCores, preferredCore } from '@/utils/quickAddDraft'

const isOpenWrtLite = import.meta.env.VITE_OPENWRT_LITE === 'true'

export default {
  props: ['initialType','xrayMissing','legacyMasque','legacyHy', 'openSettings', 'visible', 'id', 'inTags', 'tlsConfigs', 'dataSource', 'connectionHost', 'advancedAvailable', 'availableCores'],
  emits: ['close'],
  data() {
    return {
      drafts:new Map<string,string>(),
      generatedTag:'',
      originalType: '',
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
      MuxAvailable: [
        InTypes.VLESS,
        InTypes.VMess,
        InTypes.Trojan,
        InTypes.Shadowsocks,
      ],
      OnlyTLS: [InTypes.MASQUE, InTypes.Hysteria, InTypes.Hysteria2, InTypes.TUIC, InTypes.Naive, InTypes.AnyTls ],
    }
  },
  methods: {
    async acceptOptions(options: Record<string, any>) {
      this.applyAdvanced(options)
      if (this.openSettings) await this.saveChanges()
    },
    applyAdvanced(options: Record<string, any>) {
      this.inbound = createInbound(this.inbound.type, options, this.effectiveHost)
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
      this.originalType = this.inbound.type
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
      if (this.openSettings) {
        await this.$nextTick()
        const editor = this.$refs.nodeOptions as { open: () => void } | undefined
        editor?.open()
      }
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
        model: 'none',
        values: [],
      }
    },
    switchEngine(target:string) {
      this.coreBlock=''
      if(target===this.inbound.core_type) return
      if(!this.id){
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
      this.drafts.set(this.inbound.type,JSON.stringify(this.inbound))
      const cached=this.drafts.get(type)
      if(cached){
        const prev=JSON.parse(cached)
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
      const keepHy = !!selectedCore && this.inbound.type === InTypes.Hysteria2
      const addresses = keepHy ? this.inbound.addrs : undefined
      const previousOut = keepHy ? this.inbound.out_json : undefined
      const prevConfig = {
        ...(keepHy && { tls_id: this.inbound.tls_id, hop_ports: this.inbound.hop_ports, hop_interval_seconds: this.inbound.hop_interval_seconds }),
        ...(keepHy && 'obfs' in this.inbound && this.inbound.obfs && { obfs: this.inbound.obfs }),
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
        this.inbound.out_json = previousOut ?? {}
      } else {
        delete this.inbound.addrs
        delete this.inbound.out_json
      }
      this.side = "s"
    },
    add_addr() {
      this.inbound.addrs?.push(<Addr>{ server: this.effectiveHost, server_port: this.inbound.listen_port })
    },
    closeModal() {
      this.updateData(0) // reset
      this.$emit('close')
    },
    async saveChanges() {
      if (!this.$props.visible || this.issue) return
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
      let clientIds = []
      if (this.hasUser) {
        switch (this.initUsers.model) {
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
    issue():string {
      const node=this.inbound
      const port=Number(node.listen_port)
      if (!node.tag?.trim() || (node.type!==InTypes.Tun && (!Number.isInteger(port)||port<1||port>65535))) return 'invalidListen'
      if (this.OnlyTLS.includes(node.type) && !Number(node.tls_id)) return 'requireTls'
      if (!this.id && node.type===InTypes.ShadowTLS && (node as ShadowTLS).version===3) {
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
        .filter(([,type]) => this.targetCores.includes(CoreTypes.Xray) ||
          (this.id > 0 && type === this.inbound.type) ||
          (type !== InTypes.MASQUE && type !== InTypes.DokodemoDoor && type !== InTypes.WireGuard))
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
    hasUser() {
      if (this.$props.id > 0) return false
      if (!this.inboundWithUsers.includes(this.inbound.type)) return false
      if (this.inbound.type == InTypes.ShadowTLS && (<ShadowTLS>this.inbound).version < 3 ) return false
      if ((<any>this.inbound).managed) return false
      return true
    },
  },
  watch: {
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
  components: { Hy2Transport, ProtocolAdvanced,
    Listen, InTls, Hysteria2, Naive, Direct, Shadowsocks,
    Users, Hysteria, ShadowTls, TProxy, Multiplex, Tuic, Tun,
    AnyTls, Transport, XrayTransport, AddrVue, OutJsonVue, Dial, DokodemoDoor, Wireguard, XrayHysteria2
  }
}
</script>
