<template>
  <v-dialog transition="dialog-bottom-transition" width="min(800px, calc(100vw - 24px))" :persistent="busy" scrollable>
    <v-card class="rounded-lg tls-editor">
      <v-card-title class="d-flex align-center ga-2">
        <v-icon icon="mdi-shield-lock-outline" size="21" color="primary"/>
        {{ $t('actions.' + title) + " " + $t('objects.tls') }}
      </v-card-title>
      <v-divider></v-divider>
      <v-card-text>
        <div class="tls-basics">
          <v-text-field :label="$t('client.name')" v-model="tls.name" hide-details />
          <v-btn-toggle :model-value="tlsType" :disabled="busy" mandatory divided density="comfortable" color="primary"
            @update:model-value="changeTlsType">
            <v-btn>TLS</v-btn>
            <v-btn>REALITY</v-btn>
          </v-btn-toggle>
        </div>
        <v-text-field label="SNI" dir="ltr" class="mb-3" :model-value="inTls.server_name" hide-details
          @update:model-value="inTls.server_name=$event?.trim()||undefined"/>
        <template v-if="tlsType===0">
          <div class="cert-picker">
            <v-btn-toggle :model-value="usePath" :disabled="busy" @update:model-value="changeSource"
              density="compact" variant="tonal" color="primary" mandatory>
              <v-btn>{{ $t('tls.usePath') }}</v-btn>
              <v-btn>{{ $t('tls.useText') }}</v-btn>
            </v-btn-toggle>
            <v-btn variant="text" color="primary" prepend-icon="mdi-key-star" :disabled="pinnedLoading"
              :loading="loading" @click="genSelfSigned">{{ $t('networkCenter.selfSigned') }}</v-btn>
          </div>
          <v-row v-if="usePath == 0">
            <v-col cols="12" sm="6">
              <v-text-field
                :label="$t('tls.certPath')"
                hide-details
                v-model="inTls.certificate_path">
              </v-text-field>
            </v-col>
            <v-col cols="12" sm="6">
              <v-text-field
                :label="$t('tls.keyPath')"
                hide-details
                v-model="inTls.key_path">
              </v-text-field>
            </v-col>
          </v-row>
          <v-row v-else>
            <v-col cols="12">
              <v-textarea
                :label="$t('tls.cert')"
                hide-details
                v-model="certText">
              </v-textarea>
            </v-col>
            <v-col cols="12">
              <v-btn v-if="keyText && !showKey" variant="tonal" prepend-icon="mdi-eye-outline" @click="showKey=true">
                {{ $t('networkCenter.showKey') }}
              </v-btn>
              <v-textarea v-else
                :label="$t('tls.key')" dir="ltr" autocomplete="off" spellcheck="false" @update:model-value="showKey=true"
                hide-details
                v-model="keyText">
              </v-textarea>
            </v-col>
          </v-row>
        </template>
        <template v-if="outTls.reality && inTls.reality">
          <v-row>
            <v-col cols="12" sm="6" md="4">
              <v-text-field
              :label="$t('types.shdwTls.hs')"
              hide-details
              v-model="inTls.reality.handshake.server">
              </v-text-field>
            </v-col>
            <v-col cols="12" sm="6" md="4">
              <v-text-field
              :label="$t('out.port')"
              type="number"
              min="1" max="65535"
              :error-messages="portInvalid ? [$t('networkCenter.checkPort')] : []"
              hide-details="auto"
              v-model.number="inTls.reality.handshake.server_port">
              </v-text-field>
            </v-col>
            <v-spacer></v-spacer>
            <v-col cols="auto">
              <v-btn
                variant="tonal"
                density="compact"
                icon="mdi-key-star"
                :aria-label="$t('actions.generate')" @click="genRealityKey" :disabled="pinnedLoading"
                :loading="loading">
                <v-icon />
                <v-tooltip activator="parent" location="top">
                  {{ $t('actions.generate') }}
                </v-tooltip>
              </v-btn>
            </v-col>
          </v-row>
          <v-row>
            <v-col cols="12">
              <v-text-field
                :label="$t('tls.privKey')" :type="showKey?'text':'password'" autocomplete="new-password"
                :append-inner-icon="showKey?'mdi-eye-off':'mdi-eye'" @click:append-inner="showKey=!showKey"
                hide-details
                v-model="inTls.reality.private_key">
              </v-text-field>
            </v-col>
            <v-col cols="12">
              <v-text-field
                :label="$t('tls.pubKey')"
                hide-details
                v-model="outTls.reality.public_key">
              </v-text-field>
            </v-col>
            <v-col cols="12">
              <v-text-field
                label="Short IDs"
                hide-details
                append-icon="mdi-refresh"
                @click:append="randomSID"
                v-model="short_id">
              </v-text-field>
            </v-col>
          </v-row>
        </template>
        <p v-if="insecure" role="status" class="mt-3 text-warning text-body-small">{{ $t('networkCenter.tlsUnchecked') }}</p>
        <p v-if="id" class="mt-3 text-body-small text-medium-emphasis">{{ $t('networkCenter.tlsRestart') }}</p>
        <p v-if="tlsType===0 && !certText && !inTls.certificate_path && !inTls.acme" class="mt-3 text-medium-emphasis text-body-small">{{ $t('networkCenter.provideCert') }}</p>
        <p v-if="certificateIncomplete" role="alert" class="mt-3 text-error text-body-small">{{ $t('networkCenter.certPair') }}</p>
        <p v-if="realityIncomplete" role="status" class="mt-3 text-medium-emphasis text-body-small">{{ $t('networkCenter.realitySetup') }}</p>
        <AdvancedOptions :hint="tlsType===0 ? $t('networkCenter.tlsMore') : $t('networkCenter.realityMore')" :invalid="versionsInvalid">
          <div class="tls-switches">
            <template v-if="tlsType===0">
              <v-switch v-model="optionALPN" color="primary" label="ALPN" hide-details density="compact" />
              <v-switch v-model="optionMinV" color="primary" :label="$t('tls.minVer')" hide-details density="compact" />
              <v-switch v-model="optionMaxV" color="primary" :label="$t('tls.maxVer')" hide-details density="compact" />
              <v-switch v-model="optionCS" color="primary" :label="$t('tls.cs')" hide-details density="compact" />
              <v-switch v-model="optionFP" color="primary" label="UTLS" hide-details density="compact" />
              <v-switch v-model="optionStore" color="primary" :label="$t('tls.store')" hide-details density="compact" />
              <v-switch v-model="optionKtls" color="primary" :label="$t('tls.ktls')" hide-details density="compact" />
              <v-switch v-model="optionPinned" color="primary" label="Pinned SHA256" hide-details density="compact" />
              <v-switch color="primary" :label="$t('tls.disableSni')" v-model="disableSni" density="compact" hide-details />
              <v-switch color="primary" :label="$t('tls.insecure')" v-model="insecure" density="compact" hide-details />
            </template>
            <v-switch v-else v-model="optionTime" color="primary" :label="$t('networkCenter.timeTolerance')"  hide-details density="compact" />
          </div>
          <v-row v-if="optionMinV || optionMaxV || optionALPN || optionCS || optionTime" dense>
            <template v-if="tlsType == 0">
              <v-col cols="12" sm="6" md="4" v-if="inTls.min_version">
                <v-select
                  hide-details
                  :label="$t('tls.minVer')"
                  :items="tlsVersions"
                  v-model="inTls.min_version">
                </v-select>
              </v-col>
              <v-col cols="12" sm="6" md="4" v-if="inTls.max_version">
                <v-select
                  hide-details
                  :label="$t('tls.maxVer')"
                  :items="tlsVersions"
                  v-model="inTls.max_version">
                </v-select>
              </v-col>
              <v-col cols="12" sm="6" md="4" v-if="inTls.alpn">
                <v-select
                  hide-details
                  label="ALPN"
                  multiple
                  :items="alpn"
                  v-model="inTls.alpn">
                </v-select>
              </v-col>
              <v-col cols="12" md="8" v-if="inTls.cipher_suites != undefined">
                <v-select
                  hide-details
                  :label="$t('tls.cs')"
                  multiple
                  :items="cipher_suites"
                  v-model="inTls.cipher_suites">
                </v-select>
              </v-col>
            </template>
            <v-col v-else-if="optionTime" cols="12" sm="6">
              <v-text-field :label="$t('networkCenter.timeTolerance')" type="number" min="1"
                :suffix="$t('date.m')" hide-details v-model="max_time" />
            </v-col>
          </v-row>
          <p v-if="versionsInvalid" class="mt-2 text-error text-body-small" role="alert">{{ $t('networkCenter.tlsVersionOrder') }}</p>
          <v-row v-if="optionStore || optionKtls">
            <v-col cols="12" sm="6" md="4" v-if="optionStore">
              <v-select
                hide-details
                :label="$t('tls.store')"
                :items="storeItems"
                v-model="inTls.store">
              </v-select>
            </v-col>
            <template v-if="optionKtls">
              <v-col cols="12" sm="6" md="4">
                <v-switch color="primary" :label="$t('tls.kernelTx')" v-model="inTls.kernel_tx" hide-details></v-switch>
              </v-col>
              <v-col cols="12" sm="6" md="4">
                <v-switch color="primary" :label="$t('tls.kernelRx')" v-model="inTls.kernel_rx" hide-details></v-switch>
              </v-col>
            </template>
          </v-row>
          <v-row v-if="outTls.utls != undefined">
            <v-col cols="12" sm="6" md="4">
              <v-select
                hide-details
                label="Fingerprint"
                :items="fingerprints"
                v-model="outTls.utls.fingerprint">
              </v-select>
            </v-col>
          </v-row>
          <AcmeVue v-if="!isOpenWrtLite" :tls="inTls" />
          <EchVue :key="tlsType" :iTls="inTls" :oTls="outTls" />
          <template v-if="outTls.pinned_peer_certificate_sha256 != undefined">
            <v-card class="rounded-lg" style="margin-top: 12px;">
              <v-card-subtitle>Pinned Peer Certificate SHA256</v-card-subtitle>
              <v-card-text>
                <v-row>
                  <v-col cols="12" sm="8">
                    <v-text-field
                      v-model="pinnedServerAddr"
                      label="Server address (domain:port)"
                      :placeholder="inTls.server_name ? inTls.server_name + ':443' : 'example.com:443'"
                      hide-details
                      density="compact"
                    ></v-text-field>
                  </v-col>
                  <v-col cols="12" sm="4" class="d-flex align-center">
                    <v-btn
                      variant="tonal"
                      color="primary"
                      density="compact"
                      :loading="pinnedLoading"
                      :disabled="busy" @click="genPinnedSha256"
                      block
                    >
                      <v-icon start size="small">mdi-key-star</v-icon>
                      {{ $t('actions.generate') }}
                    </v-btn>
                  </v-col>
                </v-row>
                <v-textarea
                  style="margin-top: 12px;"
                  label="SHA256 Fingerprint (one per line)"
                  hide-details
                  :model-value="pinnedSha256Text"
                  @update:model-value="pinnedSha256Text = $event"
                ></v-textarea>
              </v-card-text>
            </v-card>
          </template>
        </AdvancedOptions>
      </v-card-text>
      <v-card-actions>
        <v-spacer></v-spacer>
        <v-btn
          color="primary"
          variant="outlined"
          :disabled="busy" @click="closeModal"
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
import { isOpenWrtLite } from '@/utils/panelRoles'
import { tls, iTls, defaultInTls, oTls, defaultOutTls } from '@/types/tls'
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import AcmeVue from '@/components/tls/Acme.vue'
import EchVue from '@/components/tls/Ech.vue'
import HttpUtils from '@/plugins/httputil'
import { push } from 'notivue'
import { i18n } from '@/locales'
import RandomUtil from '@/plugins/randomUtil'
import { backendFetch } from '@/utils/backend'
export default {
  props: ['visible', 'data', 'id'],
  emits: ['close', 'save'],
  data() {
    return {
      tls: <tls>{ id: 0, name: '', server: <iTls>{ enabled: true }, client: <oTls>{} },
      title: "add",
      pinnedServerAddr: "",
      pinnedLoading: false,
      loading: false,
      otherMode: null as Pick<tls,'server'|'client'> | null,
      otherSource: {} as Pick<iTls,'certificate'|'key'|'certificate_path'|'key_path'>,
      otherPins: undefined as string[] | undefined,
      showKey: false,
      tlsType: 0,
      usePath: 0,
      isOpenWrtLite,
      alpn: [
        { title: "H3", value: 'h3' },
        { title: "H2", value: 'h2' },
        { title: "Http/1.1", value: 'http/1.1' },
      ],
      tlsVersions: [ '1.0', '1.1', '1.2', '1.3' ],
      cipher_suites: [
        { title: "RSA-AES128-CBC-SHA", value: "TLS_RSA_WITH_AES_128_CBC_SHA" },
        { title: "RSA-AES256-CBC-SHA", value: "TLS_RSA_WITH_AES_256_CBC_SHA" },
        { title: "RSA-AES128-GCM-SHA256", value: "TLS_RSA_WITH_AES_128_GCM_SHA256" },
        { title: "RSA-AES256-GCM-SHA384", value: "TLS_RSA_WITH_AES_256_GCM_SHA384" },
        { title: "AES128-GCM-SHA256", value: "TLS_AES_128_GCM_SHA256" },
        { title: "AES256-GCM-SHA384", value: "TLS_AES_256_GCM_SHA384" },
        { title: "CHACHA20-POLY1305-SHA256", value: "TLS_CHACHA20_POLY1305_SHA256" },
        { title: "ECDHE-ECDSA-AES128-CBC-SHA", value: "TLS_ECDHE_ECDSA_WITH_AES_128_CBC_SHA" },
        { title: "ECDHE-ECDSA-AES256-CBC-SHA", value: "TLS_ECDHE_ECDSA_WITH_AES_256_CBC_SHA" },
        { title: "ECDHE-RSA-AES128-CBC-SHA", value: "TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA" },
        { title: "ECDHE-RSA-AES256-CBC-SHA", value: "TLS_ECDHE_RSA_WITH_AES_256_CBC_SHA" },
        { title: "ECDHE-ECDSA-AES128-GCM-SHA256", value: "TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256" },
        { title: "ECDHE-ECDSA-AES256-GCM-SHA384", value: "TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384" },
        { title: "ECDHE-RSA-AES128-GCM-SHA256", value: "TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256" },
        { title: "ECDHE-RSA-AES256-GCM-SHA384", value: "TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384" },
        { title: "ECDHE-ECDSA-CHACHA20-POLY1305-SHA256", value: "TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256" },
        { title: "ECDHE-RSA-CHACHA20-POLY1305-SHA256", value: "TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256" }
      ],
      storeItems: [
        { title: "Mozilla", value: "mozilla" },
        { title: "Chrome", value: "chrome" },
      ],
      fingerprints: [
        { title: "Chrome", value: "chrome" },
        { title: "Firefox", value: "firefox" },
        { title: "Microsoft Edge", value: "edge" },
        { title: "Apple Safari", value: "safari" },
        { title: "360", value: "360" },
        { title: "QQ", value: "qq" },
        { title: "Apple IOS", value: "ios" },
        { title: "Android", value: "android" },
        { title: "Random", value: "random" },
        { title: "Randomized", value: "randomized" },
      ]
    }
  },
  methods: {
    updateData(id: number) {
      this.otherMode=null
      this.otherSource={}
      this.otherPins=undefined
      this.showKey=false
      this.pinnedServerAddr=''
      if (id > 0) {
        const newData = <tls>JSON.parse(this.$props.data)
        this.tls = newData
        if (this.tls.server == null) this.tls.server = { enabled: true }
        if (this.tls.client == null) this.tls.client = {}
        this.tlsType = newData.server?.reality == undefined ? 0 : 1
        if (this.tls.server.reality) {
          this.tls.server.reality.handshake ??= {server:'',server_port:443}
          this.tls.server.reality.handshake.server_port ??= 443
          this.tls.client.reality ??= structuredClone(defaultOutTls.reality)
        }
        this.usePath = newData.server?.key == undefined ? 0 : 1
        this.title = "edit"
      }
      else {
        this.tls = <tls>{ id: 0, name: '', server: {enabled: true}, client: {} }
        this.tlsType = 0
        this.usePath = 0
        this.title = "add"
      }
    },
    changeTlsType(next:number) {
      if(this.busy || next===this.tlsType)return
      const saved=this.otherMode
      this.otherMode={server:this.inTls,client:this.outTls}
      this.tlsType=next
      this.showKey=false
      if(saved){
        Object.assign(this.tls,saved)
      }else if(next===1){
        this.tls.server = <iTls>{
          enabled: true,
          reality: { enabled: true, handshake: { server_port: 443 }, short_id: RandomUtil.randomShortId() },
          server_name: ""
        }
        this.tls.client = <oTls>{ reality: { public_key: "" }, utls: structuredClone(defaultOutTls.utls) }
      } else {
        this.tls.server = <iTls>{ enabled: true }
        this.tls.client = <oTls>{}
      }
    },
    changeSource(next:number) {
      if(next===this.usePath)return
      const {key,certificate,key_path,certificate_path}=this.inTls
      const saved=this.otherSource
      this.otherSource=this.usePath===0?{key_path,certificate_path}:{key,certificate}
      const pins=this.otherPins
      this.otherPins=this.outTls.pinned_peer_certificate_sha256
      this.outTls.pinned_peer_certificate_sha256=pins
      this.showKey=false
      if(next===1){
        delete this.inTls.key_path
        delete this.inTls.certificate_path
      }else{
        delete this.inTls.key
        delete this.inTls.certificate
      }
      Object.assign(this.inTls,saved)
      this.usePath=next
    },
    pinnedSha256Payload(): Record<string, string> | null {
      const cert = this.inTls.certificate
        ?.map((line: string) => line.trim())
        .filter((line: string) => line.length > 0)
        .join('\n')
      if (cert) return { cert }
      const certPath = this.inTls.certificate_path?.trim()
      if (certPath) return { certPath }
      const addr = (this.pinnedServerAddr || this.inTls.server_name || '').trim()
      if (!addr) return null
      return { serverName: addr.includes(':') ? addr : addr + ':443' }
    },
    async fetchPinnedSha256(payload: Record<string, string>): Promise<string[]> {
      const resp = await backendFetch('api/pinnedSha256', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      })
      const msg = await resp.json()
      if (msg.success && msg.obj && msg.obj.length > 0) return msg.obj
      throw new Error(msg.msg || 'Failed to get certificate')
    },
    mergePinnedSha256(fingerprints: string[]) {
      const existing = this.tls.client.pinned_peer_certificate_sha256 || []
      this.tls.client.pinned_peer_certificate_sha256 = [...new Set([...existing, ...fingerprints])]
    },
    async genPinnedSha256() {
      const payload = this.pinnedSha256Payload()
      if (!payload) {
        push.error({ message: 'Please generate a certificate or enter a server address' })
        return
      }
      this.pinnedLoading = true
      try {
        const fingerprints = await this.fetchPinnedSha256(payload)
        this.mergePinnedSha256(fingerprints)
        push.success({ message: 'Generated ' + fingerprints.length + ' fingerprint(s)' })
      } catch (e: any) {
        push.error({ message: e?.message || 'Network error' })
      } finally {
        this.pinnedLoading = false
      }
    },
    closeModal() {
      this.updateData(0) // reset
      this.$emit('close')
    },
    saveChanges() {
      if (!this.canSave) return
      this.loading = true
      this.$emit('save', this.tls)
      this.loading = false
    },
    async genSelfSigned(){
      this.loading = true
      try {
        const requestedName = (this.inTls.server_name || this.tls.name || 'localhost').trim()
        const certificateName = requestedName.replace(/[^a-zA-Z0-9.-]/g, '-') || 'localhost'
        const msg = await HttpUtils.get('api/keypairs', { k: "tls", o: certificateName })
        if (!msg.success) {
          push.error({
            message: i18n.global.t('error') + ": " + msg.obj
          })
          return
        }
        if (msg.obj.length>0){
          let privateKey = <string[]>[]
          let publicKey = <string[]>[]
          let isPrivateKey = false
          let isPublicKey = false

          msg.obj.forEach((line:string) => {
              if (line === "-----BEGIN PRIVATE KEY-----") {
                  isPrivateKey = true
                  isPublicKey = false
                  privateKey.push(line)
              } else if (line === "-----END PRIVATE KEY-----") {
                  isPrivateKey = false
                  privateKey.push(line)
              } else if (line === "-----BEGIN CERTIFICATE-----") {
                  isPublicKey = true
                  isPrivateKey = false
                  publicKey.push(line)
              } else if (line === "-----END CERTIFICATE-----") {
                  isPublicKey = false
                  publicKey.push(line)
              } else if (isPrivateKey) {
                  privateKey.push(line)
              } else if (isPublicKey) {
                  publicKey.push(line)
              }
          })
          if(!privateKey.length || !publicKey.length){
            push.error({message: i18n.global.t('networkCenter.certPair')})
            return
          }
          this.changeSource(1)
          this.showKey=false
          this.inTls.key=privateKey
          this.inTls.certificate=publicKey
          if (publicKey.length > 0) {
            try {
              const fingerprints = await this.fetchPinnedSha256({ cert: publicKey.join('\n') })
              this.mergePinnedSha256(fingerprints)
            } catch (e: any) {
              push.error({ message: e?.message || 'Failed to generate pinned SHA256' })
            }
          }

        } else {
          push.error({
            message: i18n.global.t('error') + ": " + msg.obj
          })
        }
      } finally {
        this.loading = false
      }
    },
    async genRealityKey(){
      this.loading = true
      const msg = await HttpUtils.get('api/keypairs', { k: "reality" }).finally(()=>{this.loading=false})
      if (msg.success) {
        msg.obj.forEach((line:string) => {
          if (this.inTls.reality && this.outTls.reality){
            if (line.startsWith("PrivateKey")){
              this.inTls.reality.private_key = line.substring(12)
            }
            if (line.startsWith("PublicKey")){
              this.outTls.reality.public_key = line.substring(11)
            }
          }
        })
      } else {
        push.error({
          message: i18n.global.t('error') + ": " + msg.obj
        })
      }
    },
    randomSID(){
      this.short_id = RandomUtil.randomShortId().join(',')
    }
  },
  computed: {
    busy(): boolean { return this.loading || this.pinnedLoading },
    versionsInvalid(): boolean {
      const {min_version,max_version}=this.inTls
      return !this.tlsType && !!min_version && !!max_version && Number(min_version)>Number(max_version)
    },
    certificateIncomplete(): boolean {
      if(this.tlsType)return false
      return this.usePath===0
        ? !!this.inTls.certificate_path?.trim() !== !!this.inTls.key_path?.trim()
        : !!this.certText.trim() !== !!this.keyText.trim()
    },
    portInvalid(): boolean {
      const port=this.inTls.reality?.handshake?.server_port
      return !!this.tlsType && (!Number.isInteger(port) || !port || port<1 || port>65535)
    },
    realityIncomplete(): boolean {
      const r=this.inTls.reality
      return !!this.tlsType && (!r?.handshake?.server?.trim() || !r.private_key?.trim() || !this.outTls.reality?.public_key?.trim())
    },
    canSave(): boolean {
      if(!this.id && !this.tlsType && !this.inTls.acme && !this.inTls.certificate_path?.trim() && !this.certText.trim())return false
      return !this.busy && !!this.tls.name?.trim() && !this.versionsInvalid && !this.certificateIncomplete && !this.portInvalid && !this.realityIncomplete
    },
    inTls(): iTls {
      return this.tls.server
    },
    outTls(): oTls {
      return this.tls.client
    },
    certText: {
      get(): string { return this.inTls.certificate ? this.inTls.certificate.join('\n') : '' },
      set(v:string) { this.inTls.certificate = v.split('\n') }
    },
    keyText: {
      get(): string { return this.inTls.key ? this.inTls.key.join('\n') : '' },
      set(v:string) { this.inTls.key = v.split('\n') }
    },
    disableSni: {
      get() { return this.outTls.disable_sni ?? false },
      set(v: boolean) { this.tls.client.disable_sni = v ? true : undefined }
    },
    insecure: {
      get() { return this.outTls.insecure ?? false },
      set(v: boolean) { this.tls.client.insecure = v ? true : undefined }
    },
    short_id: {
      get() { return this.inTls.reality?.short_id ? this.inTls.reality.short_id.join(',') : undefined },
      set(v: string) {
        if (this.inTls.reality){
          this.inTls.reality.short_id = v.length > 0 ? v.split(',') : []
        }
      }
    },
    max_time: {
      get() { return this.inTls?.reality?.max_time_difference ? this.inTls.reality.max_time_difference.replace('m','') : 1 },
      set(v: number) {
        if (this.inTls.reality){
          this.inTls.reality.max_time_difference = v > 0 ? v + 'm' : '1m'
        }
      }
    },
    optionALPN: {
      get(): boolean { return this.inTls.alpn != undefined },
      set(v:boolean) { this.inTls.alpn = v ? structuredClone(defaultInTls.alpn) : undefined }
    },
    optionMinV: {
      get(): boolean { return this.inTls.min_version != undefined },
      set(v:boolean) { this.inTls.min_version = v ? defaultInTls.min_version : undefined }
    },
    optionMaxV: {
      get(): boolean { return this.inTls.max_version != undefined },
      set(v:boolean) { this.inTls.max_version = v ? defaultInTls.max_version : undefined }
    },
    optionCS: {
      get(): boolean { return this.inTls.cipher_suites != undefined },
      set(v:boolean) { this.inTls.cipher_suites = v ? structuredClone(defaultInTls.cipher_suites) : undefined }
    },
    optionFP: {
      get(): boolean { return this.outTls.utls != undefined },
      set(v:boolean) { this.outTls.utls = v ? structuredClone(defaultOutTls.utls) : undefined }
    },
    optionStore: {
      get(): boolean { return this.inTls.store != undefined },
      set(v:boolean) { this.inTls.store = v ? 'mozilla' : undefined }
    },
    optionKtls: {
      get(): boolean { return this.inTls.kernel_tx != undefined || this.inTls.kernel_rx != undefined },
      set(v:boolean) {
        if (v) {
          this.inTls.kernel_tx = false
          this.inTls.kernel_rx = false
        } else {
          delete this.inTls.kernel_tx
          delete this.inTls.kernel_rx
        }
      }
    },
    optionPinned: {
      get(): boolean { return this.outTls.pinned_peer_certificate_sha256 != undefined },
      set(v:boolean) { this.tls.client.pinned_peer_certificate_sha256 = v ? [] : undefined }
    },
    pinnedSha256Text: {
      get(): string { return this.outTls.pinned_peer_certificate_sha256 ? this.outTls.pinned_peer_certificate_sha256.join('\n') : '' },
      set(v:string) { this.tls.client.pinned_peer_certificate_sha256 = v.split('\n').map((s:string)=>s.trim()).filter((s:string)=>s.length>0) }
    },
    optionTime: {
      get(): boolean { return this.inTls?.reality?.max_time_difference != undefined },
      set(v:boolean) { if (this.inTls.reality) this.inTls.reality.max_time_difference = v ? "1m" : undefined }
    }
  },
  watch: {
    visible: {
      immediate: true,
      handler(v) {
        if (v) {
          this.updateData(this.$props.id)
        }
      },
    },
  },
  components: { AdvancedOptions, AcmeVue, EchVue }
}
</script>

<style scoped>
.tls-basics,.cert-picker{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:12px;margin-bottom:14px}
.tls-basics>.v-text-field{flex:1 1 220px}
.tls-switches{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,205px),1fr));gap:6px 12px;margin-bottom:12px}
.tls-editor>.v-card-text{padding:18px 22px}
@media(max-width:540px){
  .tls-editor>.v-card-text{padding:14px}
  .tls-editor :deep(.v-btn-toggle){width:100%;height:auto}
  .tls-editor :deep(.v-btn-toggle .v-btn){flex:1 1 0;min-height:40px;height:auto;padding:6px;white-space:normal}
}
</style>
