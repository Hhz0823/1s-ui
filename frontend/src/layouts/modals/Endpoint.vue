<template>
  <v-dialog transition="dialog-bottom-transition" width="min(800px, calc(100vw - 24px))" scrollable>
    <v-card class="rounded-lg endpoint-editor">
      <v-card-title class="d-flex align-center ga-2">
        <v-icon icon="mdi-tune-variant" color="primary" size="20" />
        {{ $t('actions.' + title) + " " + $t('objects.endpoint') }}
      </v-card-title>
      <v-divider></v-divider>
      <v-card-text>
        <v-row>
          <v-col cols="12" sm="6">
            <v-select
            hide-details
            :disabled="endpoint.id > 0 || loading"
            :label="$t('type')"
            :items="endpointTypeItems"
            :model-value="endpoint.type"
            @update:modelValue="changeType">
            </v-select>
          </v-col>
          <v-col cols="12" sm="6">
            <v-text-field v-model="endpoint.tag" :label="$t('objects.tag')" hide-details></v-text-field>
          </v-col>
        </v-row>
        <Wireguard v-if="endpoint.type == epTypes.Wireguard"
          :data="endpoint"
          :endpoint="true"
          @newWgKey="newWgKey"
          @addPeer="addWgPeer"
          @delPeer="delWgPeer" />
        <v-row v-if="endpoint.type===epTypes.Tailscale" class="mt-1">
          <v-col cols="12" sm="6">
            <v-text-field :label="$t('types.ts.hostname')" :model-value="endpoint.hostname" hide-details
              @update:model-value="endpoint.hostname=$event||undefined"/>
          </v-col>
          <v-col cols="12" sm="6">
            <v-text-field :label="$t('types.ts.authKey')" type="password" autocomplete="new-password" :model-value="endpoint.auth_key" hide-details
              @update:model-value="endpoint.auth_key=$event||undefined"/>
          </v-col>
        </v-row>
        <p v-if="endpoint.type===epTypes.Warp && !endpoint.id" class="text-body-small mt-3">{{ $t('networkCenter.warpRegister') }}</p>
        <p v-if="endpoint.advertise_exit_node || endpoint.advertise_routes?.length || endpoint.accept_routes" class="text-warning text-body-small mt-3">
          {{ $t('networkCenter.routeNotice') }}
        </p>
        <AdvancedOptions v-model="advanced" :hint="$t('networkCenter.moreEndpoint')" :invalid="!optionsValid || !!peerError">
          <TailscaleVue v-if="endpoint.type===epTypes.Tailscale" :data="endpoint" />
          <template v-else>
            <Warp v-if="endpoint.type===epTypes.Warp" :data="endpoint" />
            <Wireguard v-else :data="endpoint" endpoint details-only/>
            <p v-if="peerError" role="alert" class="text-error text-body-small mb-2">{{ $t('networkCenter.'+peerError) }}</p>
            <ProtocolFields :key="endpoint.type+revision" :model-value="endpoint" mode="endpoint" :protocol="endpoint.type"
              @valid="optionsValid=$event" @update:model-value="endpoint=$event as Endpoint" />
          </template>
          <Dial :dial="endpoint" />
          <ProtocolAdvanced class="mt-3" :model-value="endpoint" mode="endpoint" :protocol="endpoint.type"
            :disabled="loading" @update:model-value="applyAdvanced" />
        </AdvancedOptions>
      </v-card-text>
      <v-divider />
      <v-card-actions class="flex-wrap">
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
          :disabled="!canSave" @click="saveChanges"
        >
          {{ $t('actions.save') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script lang="ts">
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import ProtocolAdvanced from '@/components/ProtocolAdvanced.vue'
import ProtocolFields from '@/components/ProtocolFields.vue'
import { peerTuningError } from '@/utils/protocolFields'
import { EpTypes, createEndpoint, type Endpoint } from '@/types/endpoints'
import RandomUtil from '@/plugins/randomUtil'
import Dial from '@/components/Dial.vue'
import Wireguard from '@/components/protocols/Wireguard.vue'
import Warp from '@/components/protocols/Warp.vue'
import TailscaleVue from '@/components/protocols/Tailscale.vue'
import HttpUtils from '@/plugins/httputil'
import { push } from 'notivue'
import { i18n } from '@/locales'
import Data from '@/store/modules/data'

const isOpenWrtLite = import.meta.env.VITE_OPENWRT_LITE === 'true'

export default {
  props: ['openSettings', 'visible', 'data', 'id', 'tags'],
  emits: ['close'],
  data() {
    return {
      advanced:Boolean(this.openSettings),
      draftRevision: null as number | null,
      endpoint: createEndpoint("wireguard",{ "tag": "" }),
      title: "add",
      drafts:new Map<string,Endpoint>(),
      generatedTag:'',
      optionsValid:true,
      revision:0,
      loading: false,
      epTypes: EpTypes,
    }
  },
  computed: {
    peerError():string {
      return this.endpoint.type===EpTypes.Wireguard ? peerTuningError(this.endpoint.peers??[]) : ''
    },
    canSave():boolean {
      return !this.loading && !!this.endpoint.tag?.trim() && this.optionsValid && !this.peerError &&
        (this.endpoint.type!==EpTypes.Wireguard || !!this.endpoint.private_key)
    },
    endpointTypeItems() {
      return Object.keys(this.epTypes)
        .map((key, index) => ({ title: key, value: Object.values(this.epTypes)[index] }))
        .filter(item => !isOpenWrtLite || item.value !== EpTypes.Tailscale)
    },
  },
  methods: {
    applyAdvanced(options: Record<string, any>) {
      this.endpoint = createEndpoint(this.endpoint.type, options)
      this.revision++
    },
    async updateData(id: number) {
      if (id > 0) {
        const newData = JSON.parse(this.$props.data)
        this.endpoint = createEndpoint(newData.type, newData)
        this.title = "edit"
      }
      else {
        this.generatedTag='wireguard-'+RandomUtil.randomSeq(3)
        const octet=RandomUtil.randomIntRange(1,255)
        this.endpoint=createEndpoint(EpTypes.Wireguard,{
          tag:this.generatedTag,listen_port:RandomUtil.randomIntRange(10000,60000),
          address:[`10.0.0.${octet}/32`,`fe80::${octet.toString(16)}/128`],peers:[],
        })
        this.title = "add"
        await this.newWgKey()
      }
    },
    changeType(type:string) {
      if(!type || this.loading || this.id || type===this.endpoint.type)return
      this.drafts.set(this.endpoint.type,this.endpoint)
      let tag=this.endpoint.tag
      if(tag===this.generatedTag){
        this.generatedTag=type+'-'+RandomUtil.randomSeq(3)
        tag=this.generatedTag
      }
      this.optionsValid=true
      this.endpoint=this.drafts.get(type)??createEndpoint(type)
      this.endpoint.tag=tag
    },
    closeModal() {
      this.$emit('close')
    },
    async saveChanges() {
      if (!this.$props.visible || !this.canSave) return
      
      // check duplicate tag
      const isDuplicatedTag = Data().checkTag("endpoint",this.endpoint.id, this.endpoint.tag)
      if (isDuplicatedTag) return

      // save data
      this.loading = true
      const success = await Data().save("endpoints", this.$props.id == 0 ? "new" : "edit", this.endpoint, undefined, this.draftRevision)
      if (success) this.closeModal()
      this.loading = false
    },
    async genWgKey(){
      this.loading = true
      const msg = await HttpUtils.get('api/keypairs', { k: "wireguard" }).finally(()=>{this.loading=false})
      let result = { private_key: "", public_key: "" }
      if (msg.success) {
        msg.obj.forEach((line:string) => {
          if (line.startsWith("PrivateKey")){
            result.private_key = line.substring(12)
          }
          if (line.startsWith("PublicKey")){
            result.public_key = line.substring(11)
          }
        })
      } else {
        push.error({
          message: i18n.global.t('error') + ": " + msg.obj
        })
      }
      return result
    },
    async newWgKey(){
      if(this.loading)return
      const draft = this.endpoint
      const newKeys = await this.genWgKey()
      if(this.endpoint!==draft || !newKeys.private_key || !newKeys.public_key)return
      this.endpoint.private_key = newKeys.private_key
      if (!this.endpoint.ext) this.endpoint.ext = {keys: []}
      this.endpoint.ext.public_key = newKeys.public_key
      this.loading = false
    },
    async addWgPeer(){
      if (this.endpoint.type != EpTypes.Wireguard || this.loading) return
      const address=this.findFreeIP()
      if(!address){
        push.error({message:i18n.global.t('networkCenter.peerLimit')})
        return
      }
      const draft = this.endpoint
      const newKeys = await this.genWgKey()
      if(this.endpoint!==draft || !newKeys.private_key || !newKeys.public_key)return
      if (!this.endpoint.ext) this.endpoint.ext = {keys: []}
      this.endpoint.ext.keys ??= []
      this.endpoint.peers ??= []
      this.endpoint.ext.keys.push(newKeys)
      this.endpoint.peers.push({
        public_key: newKeys.public_key,
        allowed_ips: [address]
      })
      this.loading = false
    },
    findFreeIP(): string{
      const peerAllowedIPs = (this.endpoint.peers??[]).flatMap((peer:any)=>peer.allowed_ips??[])
      for (let i = 2; i < 255; i++) {
        const newIP = '10.0.1.'+ i.toString() +'/32'
        if (!peerAllowedIPs.includes(newIP)) return newIP
      }
      return ''
    },
    delWgPeer(index: number){
      if (this.endpoint.type != EpTypes.Wireguard) return
      if(this.endpoint.ext?.keys) this.endpoint.ext.keys = this.endpoint.ext.keys.filter((key: any) => key.public_key != this.endpoint.peers[index].public_key)
      this.endpoint.peers.splice(index, 1)
    },
  },
  watch: {
    visible: {
      immediate: true,
      handler(v) {
        if (v) {
          this.draftRevision = Data().revision
          this.updateData(this.$props.id)
        }
      },
    },
  },
  components: { AdvancedOptions, ProtocolFields, ProtocolAdvanced, Dial, Wireguard, Warp, TailscaleVue }
}
</script>

<style scoped>
.endpoint-editor>.v-card-text>:deep(.v-card),.endpoint-editor :deep(.advanced-content>.v-card){margin-top:14px;padding:14px}
.endpoint-editor :deep(.v-card-subtitle){padding:0 0 10px}
</style>
