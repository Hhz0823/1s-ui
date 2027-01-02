<template>
  <v-dialog :model-value="true" :persistent="loading" :aria-label="t('pages.quickAddNode')" width="min(720px, calc(100vw - 24px))" scrollable
    transition="dialog-bottom-transition" @update:model-value="!$event && emit('close')">
    <v-card class="quick-editor rounded-lg">
      <v-card-title class="quick-heading">
        <Icons.Zap :size="19" aria-hidden="true"/>
        {{ t('pages.quickAddNode') }}
        <v-spacer />
        <Button variant="ghost" size="icon-sm" :disabled="loading" :aria-label="t('actions.close')" @click="emit('close')"><Icons.X/></Button>
      </v-card-title>
      <v-divider />
      <v-card-text>
        <v-alert v-if="partialError || created.length" type="warning" variant="tonal" density="compact" class="mb-3">
          <div v-if="created.length">{{ t('quickAdd.created',{count:created.length}) }}</div>
          <div v-if="partialError">{{ partialError }}</div>
          <div v-if="created.length" class="d-flex flex-wrap ga-1 mt-2">
            <v-chip v-for="item in created" :key="item.id || item.tag" size="x-small" label>{{ item.tag }}:{{ item.port }}</v-chip>
          </div>
          <v-btn v-if="created.some(hasQr)" class="mt-2" size="small" variant="tonal" prepend-icon="mdi-qrcode"
            @click="emit('qr',created.filter(hasQr))">{{ t('topo.nodeQr') }}</v-btn>
        </v-alert>
        <v-alert v-if="!protocols.length" type="warning" variant="tonal">{{ t('networkCenter.noQuickCore') }}</v-alert>
        <fieldset v-else :disabled="loading">
          <div class="quick-protocol">
            <div class="protocol-choice"><span>{{ t('pages.selectProtocol') }}</span>
              <v-autocomplete v-model:search="protocolSearch" :model-value="form.protocol" :aria-label="t('pages.selectProtocol')"
                :items="protocols" :disabled="!!remaining || loading" auto-select-first hide-details
                @update:model-value="value => { if (value) form.protocol=value }">
                <template #selection="{ item }"><span v-if="!protocolSearch" class="text-truncate">{{ item.title }}</span></template>
              </v-autocomplete>
            </div>
            <fieldset class="quick-cores" :disabled="!!remaining">
              <legend>{{ t('nodeCore.core') }}</legend>
              <div v-if="cores.length === 1" class="fixed-core">
                <v-icon icon="mdi-chip" size="18" />{{ cores[0].title }}
              </div>
              <div v-else class="core-choices">
                <label v-for="core in cores" :key="core.value">
                  <input type="radio" name="quick-core" v-model="form.core_type" :value="core.value"/>
                  <span>{{ core.title }}</span>
                </label>
              </div>
            </fieldset>
            <p class="protocol-tip ma-0" role="status">{{ t('networkCenter.protocols.'+form.protocol) }}</p>
          </div>
          <div class="quick-basics">
            <div>
              <label :for="fieldId+'-tag'">{{ t('networkCenter.nodeName') }}</label>
              <Input :id="fieldId+'-tag'" v-model="tag" :placeholder="autoTag" autocomplete="off"
                :aria-invalid="inputError==='networkCenter.checkName'" :aria-errormessage="fieldId+'-error'"/>
            </div>
            <div class="port-count">
              <div>
                <label :for="fieldId+'-port'">{{ t(count>1?'networkCenter.startPort':'in.port') }} · <bdi>{{ listenNetwork(form.protocol, form.advanced, variant) }}</bdi></label>
                <div class="random-port">
                  <Input :id="fieldId+'-port'" v-model="port" type="number" inputmode="numeric" min="1" max="65535" dir="ltr"
                    :aria-invalid="inputError==='networkCenter.checkPort'" :aria-errormessage="fieldId+'-error'" />
                  <Button variant="ghost" size="icon-sm" :aria-label="t('networkCenter.newPort')"
                    :title="t('networkCenter.newPort')" @click="port=randomPort()"><Icons.RefreshCw/></Button>
                </div>
              </div>
              <div>
                <label :for="fieldId+'-count'">{{ t('networkCenter.nodeCount') }}</label>
                <Input :id="fieldId+'-count'" v-model="count" :readonly="!!remaining" type="number" inputmode="numeric"
                  min="1" max="100" dir="ltr" :aria-invalid="inputError==='networkCenter.checkCount'" :aria-errormessage="fieldId+'-error'"/>
              </div>
            </div>
            <p v-if="inputError" :id="fieldId+'-error'" class="cn:col-span-full cn:text-sm cn:text-destructive" role="alert">{{ t(inputError) }}</p>
            <template v-if="form.protocol==='naive'">
              <v-text-field v-model="form.naive.server" :label="t('types.naive.server')" :placeholder="host"
                :error-messages="options.basic && options.error?t(options.error):''" hide-details="auto" />
              <v-select v-model="form.naive.tls_id" :label="t('types.naive.tlsConfig')" :items="tlsOptions" hide-details />
            </template>
          </div>
          <ProtocolFields v-if="supportsAdvanced" v-model="form.advanced" :key="draftKey+version" tier="basic" mode="quick"
            :protocol="form.protocol" :xray="xray" :official-hy="official" :variant="variant" @valid="baseValid=$event"/>
          <p v-if="note" class="quick-note">
            <v-icon icon="mdi-information-outline" size="16" />
            <span>{{ t(note) }}</span>
          </p>
          <v-alert v-if="unavailable" type="warning" variant="tonal" density="compact" class="mt-3">{{ t('nodeCore.fallback') }}</v-alert>
          <v-alert v-if="form.protocol==='vless' && !vlessSupported" type="warning" variant="tonal" density="compact" class="mt-3">{{ t('quickAdd.vlessUpgradeRequired') }}</v-alert>
          <v-alert v-if="form.protocol==='naive' && !form.naive.tls_id" type="info" variant="tonal" density="compact" class="mt-3">{{ t('types.naive.autoTlsHint') }}</v-alert>
          <AdvancedOptions v-if="hasOptions" v-model="advanced" :hint="t(hint)" :invalid="!!advancedIssue">
            <v-row v-if="form.protocol==='shadowsocks'" dense class="mb-3">
              <v-col cols="12" sm="6">
                <v-select :model-value="method" :label="t('in.ssMethod')" :items="methods" :disabled="xray" hide-details @update:model-value="setMethod" />
              </v-col>
              <v-col v-if="!capabilities" cols="12" sm="6">
                <v-text-field :model-value="password" :label="t('types.pw')" :type="reveal?'text':'password'" readonly autocomplete="new-password" hide-details>
                  <template #append-inner>
                    <v-btn :icon="reveal?'mdi-eye-off':'mdi-eye'" :aria-label="t('networkCenter.reveal')" size="x-small" variant="text" @click="reveal=!reveal" />
                    <v-btn icon="mdi-refresh" :aria-label="t('actions.generate')" size="x-small" variant="text" @click="resetPassword" />
                  </template>
                </v-text-field>
              </v-col>
            </v-row>
            <template v-if="form.protocol==='hysteria2'">
              <v-alert v-if="official" type="info" variant="tonal" density="compact" class="mb-3">{{ t('topo.hyHint') }}</v-alert>
              <Hy2Transport v-if="hySupported" :data="hy" :listen="form.advanced.listen" :port="Number(port)" :count="Number(count)" @valid="hyValid=$event"/>
              <v-text-field v-else-if="!xray" v-model="obfsPassword" :label="t('types.hy.obfs')" type="password" autocomplete="new-password" hide-details class="mb-3">
                <template #append-inner>
                  <v-btn icon="mdi-refresh" size="x-small" variant="text" :aria-label="t('actions.generate')" @click="obfsPassword=RandomUtil.randomShadowsocksPassword(16)" />
                </template>
              </v-text-field>
            </template>
            <v-row v-if="form.protocol==='naive' || form.protocol==='vless' && vlessSupported" class="mb-3" dense>
              <NaiveQuickAdd v-if="form.protocol==='naive'" :data="form.naive" />
              <VlessQuickAdd v-else v-model:core-type="form.core_type" :data="form.vless" :port="Number(port)"
                :xray-available="cores.some(c=>c.value==='xray')" :sing-box-reality="supports('sdwan.reality')"
                :unsupported-variants="unsupportedVless" :cdn-supported="cdnSupported" />
            </v-row>
            <p v-if="options.error && !options.basic" class="text-error text-body-small mb-2" role="alert">{{ t(options.error) }}</p>
            <ProtocolAdvanced v-if="supportsAdvanced" :key="draftKey" :model-value="form.advanced"
              :protocol="form.protocol" :xray="xray" :official-hy="official" :variant="variant" mode="quick"
              :disabled="loading" @valid="optionsValid=$event" @update:model-value="applyOptions"/>
          </AdvancedOptions>
        </fieldset>
      </v-card-text>
      <v-divider />
      <v-card-actions class="quick-add-dialog-actions">
        <Button v-if="supports('relay.v1')" class="quick-add-relay-action" :aria-label="t('relay.batchCreate')" :title="t('relay.batchCreate')"
          variant="ghost" :disabled="loading" @click="emit('close');emit('relay')"><Icons.Network/><span>{{ t('relay.batchCreate') }}</span></Button>
        <v-spacer />
        <Button variant="outline" :disabled="loading" @click="emit('close')">{{ t('actions.close') }}</Button>
        <Button :aria-busy="loading" :disabled="!canSave" @click="save">
          <Icons.LoaderCircle v-if="loading" class="cn:motion-safe:animate-spin"/>
          {{ remaining ? t('topo.retryNodes',{count:remaining}) : count>1 && count<=100 && Number.isInteger(count) ? t('networkCenter.createBatch',{n:count}) : t('networkCenter.createNodes') }}
        </Button>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Icons } from '@/components/ui/icons'
import { useI18n } from 'vue-i18n'
import { push } from 'notivue'
import Data from '@/store/modules/data'
import RandomUtil from '@/plugins/randomUtil'
import { basicField, listenNetwork } from '@/utils/protocolFields'
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import Hy2Transport from '@/components/Hy2Transport.vue'
import NaiveQuickAdd from '@/components/NaiveQuickAdd.vue'
import VlessQuickAdd from '@/components/VlessQuickAdd.vue'
import ProtocolAdvanced from '@/components/ProtocolAdvanced.vue'
import ProtocolFields from '@/components/ProtocolFields.vue'
import { createNaiveQuickAddOptions } from '@/types/naive'
import { createVlessQuickAddOptions } from '@/types/vless'
import {
  compatibleCores, preferredCore, protocolCores, quickProtocols, useQuickAddDraft, quickAddPartialInfo,
  hyDraft, hyPayload, quickInputError, quickNaiveOptions, quickVlessOptions,
  type QuickAddCreatedItem, type QuickAddResponse,
} from '@/utils/quickAddDraft'

const props=defineProps<{
  host:string
  tlsConfigs:any[]
  availableCores:string[]
  missing:string[]
  initial?:{protocol?:string,engine?:string}
  capabilities?:Set<string>
  submit:(data:Record<string,unknown>)=>Promise<QuickAddResponse>
}>()
const emit=defineEmits<{close:[]; relay:[]; qr:[items:QuickAddCreatedItem[]]}>()
const { t }=useI18n()
const fieldId=useId()
const supports=(feature:string)=>!props.capabilities || props.capabilities.has(feature)
const supportsAdvanced=computed(()=>supports('inbounds.advanced.v1'))
const hySupported=computed(()=>supports('inbounds.hy2.transport.v1'))
const vlessSupported=computed(()=>supports('inbounds.quick_add.vless.v2'))
const cdnSupported=computed(()=>supports('inbounds.quick_add.vless.cdn'))
const unsupportedVless=computed(()=>[
  ...(!supports('inbounds.quick_add.vless.xhttp_vision')?['reality-xhttp-vision' as const]:[]),
  ...(!supports('inbounds.quick_add.vless.h3')?['tls-xhttp-h3' as const]:[]),
])
const available=(type:string)=>protocolCores(props.availableCores,props.missing,type)
const protocolSearch=ref('')
const protocols=computed(()=>quickProtocols.filter(p=>
  (p.value!=='masque'||supports('inbounds.masque.v1')) && (p.value!=='naive'||supports('inbounds.quick_add.naive.v1')) &&
  p.cores.some(c=>available(p.value).includes(c.value))))
const preferred=(type:string)=>preferredCore(type,Data().nodeCores,available(type))??''
const initial=protocols.value.find(p=>p.value===props.initial?.protocol)??protocols.value[0]??quickProtocols[0]
const engine=compatibleCores(initial.value,available(initial.value)).find(c=>c.value===props.initial?.engine)
const form=reactive({
  protocol:initial.value,core_type:engine?.value??preferred(initial.value),
  naive:{...createNaiveQuickAddOptions(props.host),username:'naive-'+RandomUtil.randomSeq(6),password:RandomUtil.randomShadowsocksPassword(32)},
  vless:createVlessQuickAddOptions(),advanced:{} as Record<string,any>,
})
const cores=computed(()=>compatibleCores(form.protocol,available(form.protocol)))
const unavailable=computed(()=>form.protocol===props.initial?.protocol && props.initial.engine
  ? !engine : preferredCore(form.protocol,Data().nodeCores)!==preferred(form.protocol))
const xray=computed(()=>form.core_type==='xray'), official=computed(()=>form.core_type==='hysteria2')
const variant=computed(()=>form.protocol==='vless'?form.vless.variant:form.protocol==='naive'?form.naive.mode:'')
const draftKey=computed(()=>[form.protocol,form.core_type,variant.value].join('/'))
useQuickAddDraft(()=>form)
const hy=reactive(hyDraft(RandomUtil.randomSeq(32)))
const obfsPassword=ref(RandomUtil.randomShadowsocksPassword(16))
const methods=['aes-128-gcm','aes-192-gcm','aes-256-gcm','chacha20-ietf-poly1305','xchacha20-ietf-poly1305','2022-blake3-aes-128-gcm','2022-blake3-aes-256-gcm','2022-blake3-chacha20-poly1305']
const fixedMethod='2022-blake3-aes-256-gcm'
const selectedMethod=ref(fixedMethod)
const method=computed(()=>xray.value?fixedMethod:selectedMethod.value)
const passwords=reactive<Record<string,string>>({})
const password=computed(()=>passwords[method.value])
function resetPassword(){
  const name=method.value
  passwords[name]=name.startsWith('2022')?RandomUtil.randomShadowsocksPassword(name.includes('aes-128')?16:32):RandomUtil.randomSeq(16)
}
function setMethod(name:string){
  selectedMethod.value=name
  if(!password.value)resetPassword()
}
resetPassword()
const reveal=ref(false), advanced=ref(false), loading=ref(false)
const baseValid=ref(true), optionsValid=ref(true), hyValid=ref(true), version=ref(0)
const randomPort=()=>RandomUtil.randomIntRange(10000,60000)
const port=ref(randomPort()), count=ref(1)
const autoTag=computed(()=>form.protocol+'-'+port.value)
const tag=ref(autoTag.value)
watch(autoTag,(next,previous)=>{if(!tag.value || tag.value===previous)tag.value=next})
const tlsOptions=computed(()=>[{title:t('types.naive.autoTls'),value:0},...props.tlsConfigs.map(c=>({title:c.name,value:Number(c.id)}))])
const partialError=ref(''),remaining=ref(0),created=ref<QuickAddCreatedItem[]>([])
const hasQr=(item:QuickAddCreatedItem)=>!!item.link || !props.capabilities && !!item.client_id
const note=computed(()=>count.value>1?'pages.quickAddCountHint':['direct','dokodemo-door'].includes(form.protocol)?'':'networkCenter.autoAccount')
const hint=computed(()=>Object.keys(form.advanced).some(key=>!basicField(form.protocol,key)) || form.protocol==='shadowsocks' && method.value!==fixedMethod ||
  form.protocol==='vless' && (form.vless.variant!=='reality-vision' || form.vless.reality_server) ||
  form.protocol==='naive' && (form.naive.mode!=='https' || form.naive.extra_headers_text || form.naive.insecure_concurrency || !form.naive.udp_over_tcp) ||
  form.protocol==='hysteria2' && (hy.hop_ports || hy.obfs?.type!=='salamander') ? 'networkCenter.moreActive':
  ['vless','vmess','trojan','naive','hysteria2'].includes(form.protocol)?'networkCenter.moreTransport':'networkCenter.quickOptions')
const hasOptions=computed(()=>supportsAdvanced.value || ['naive','shadowsocks'].includes(form.protocol) ||
  form.protocol==='vless' && vlessSupported.value || form.protocol==='hysteria2' && (hySupported.value||!xray.value))
const inputError=computed(()=>quickInputError(port.value,count.value,tag.value))
const options=computed<{options?:Record<string,unknown>,error?:string,basic?:boolean}>(()=>{
  switch(form.protocol){
    case 'naive': return quickNaiveOptions(form.naive,props.host)
    case 'vless': return vlessSupported.value?quickVlessOptions(form.vless,cdnSupported.value,port.value,count.value):{}
    case 'hysteria2': return {options:hySupported.value?hyPayload(hy):xray.value?{}:{obfs_password:obfsPassword.value}}
    case 'shadowsocks':return {options:{method:method.value,password:props.capabilities?undefined:password.value}}
    default:return {}
  }
})
const advancedIssue=computed(()=>!options.value.basic && !!options.value.error || supportsAdvanced.value && !optionsValid.value ||
  form.protocol==='hysteria2' && hySupported.value && !hyValid.value)
const canSave=computed(()=>!loading.value && !inputError.value && !options.value.error && !advancedIssue.value &&
  (!supportsAdvanced.value||baseValid.value) && cores.value.some(c=>c.value===form.core_type))

watch(()=>form.protocol,protocol=>{form.core_type=preferred(protocol)})
watch([protocols,cores],()=>{
  if(!protocols.value.length)return
  if(!protocols.value.some(p=>p.value===form.protocol))form.protocol=protocols.value[0].value
  if(!cores.value.some(c=>c.value===form.core_type))form.core_type=preferred(form.protocol)
})
watch([advanced,draftKey],()=>{reveal.value=false})
function applyOptions(value:Record<string,any>){
  form.advanced=value
  version.value++
}
async function save(){
  if(!canSave.value)return
  loading.value=true
  const requested=count.value
  const start=port.value
  try{
    const result=await props.submit({
      protocol:form.protocol,core_type:form.core_type,tag:tag.value.trim()||autoTag.value,
      count:requested,port:start,advanced:supportsAdvanced.value?form.advanced:undefined,...options.value.options,
    })
    const info=quickAddPartialInfo(result,requested,start)
    created.value.push(...info.created)
    if(info.isPartial){
      partialError.value=info.partialError||t('failed')
      remaining.value=count.value=info.remaining
      port.value=info.retryPort
      if(form.protocol==='shadowsocks')resetPassword()
      if(form.protocol==='naive')form.naive.password=RandomUtil.randomShadowsocksPassword(32)
      return
    }
    emit('close')
    emit('qr',created.value.filter(hasQr))
    if(info.partialError)push.warning({message:info.partialError})
    else push.success({message:t('quickAdd.created',{count:created.value.length||requested})})
  }catch(error:any){
    const message=error?.message||t('failed')
    if(created.value.length)partialError.value=message
    else push.error({message})
  }finally{loading.value=false}
}
</script>

<style scoped>
.quick-editor .quick-heading {display:flex;align-items:center;gap:10px;white-space:normal;line-height:1.3}
.quick-basics label {display:block;margin-bottom:6px;font-size:.8rem;color:var(--ui-secondary)}
.quick-basics [data-slot=input] {height:40px}
.random-port {position:relative;direction:ltr}
.random-port input {padding-inline-end:36px}
.random-port button {position:absolute;inset-inline-end:4px;top:4px}
.port-count>div {min-width:0}
.quick-add-relay-action {color:var(--ui-secondary)}
@media(max-width:480px) {
  .quick-add-relay-action span {display:none}
  .quick-heading button,.quick-add-dialog-actions button {min-height:40px;min-width:40px}
  .quick-add-dialog-actions button {max-width:100%;height:auto;white-space:normal;overflow-wrap:anywhere}
}
.quick-editor>.v-card-text{padding:20px 22px}
.quick-protocol {display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1.2fr);gap:12px 18px;align-items:end;margin-bottom:16px}
.quick-protocol>*{min-width:0}
.quick-cores legend,.protocol-choice>span{display:block;font-size:.78rem;line-height:1.4;margin-bottom:6px;color:var(--ui-secondary)}
.core-choices,.fixed-core{display:flex;align-items:center;gap:3px;background:var(--ui-control);padding:4px;border-radius:var(--ui-radius-control);min-height:48px}
.core-choices label{position:relative;flex:1 1 auto;display:flex;min-width:0}
.core-choices input{position:absolute;inset:0;width:100%;height:100%;opacity:0;cursor:pointer}
.core-choices input:disabled{cursor:default}
.core-choices span{display:grid;place-items:center;width:100%;font-size:.855rem;font-weight:550;min-height:40px;line-height:1.3;padding:5px;border-radius:calc(var(--ui-radius-control) - 3px);color:var(--ui-secondary);text-align:center;overflow-wrap:anywhere}
.core-choices input:checked+span{color:var(--ui-link);background:var(--ui-segment-fill);box-shadow:var(--ui-segment-shadow),inset 0 0 0 1px rgba(var(--v-theme-primary),.22)}
.core-choices input:focus-visible+span{outline:2px solid var(--ui-link);outline-offset:1px}
@media(hover:hover) and (pointer:fine){.core-choices input:enabled:hover+span{color:var(--ui-link)}}
.fixed-core{font-weight:550;font-size:.95rem;gap:8px;padding:8px 13px}
.fixed-core .v-icon{color:var(--ui-link)}
.protocol-tip{grid-column:1/-1;line-height:1.55;font-size:.84rem;color:var(--ui-secondary);padding-inline-start:10px;border-inline-start:2px solid rgba(var(--v-theme-primary),.48);overflow-wrap:anywhere}
fieldset{min-width:0;border:none;padding:0}
.quick-basics,.port-count{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px}
.port-count{grid-template-columns:minmax(132px,1.35fr) minmax(88px,1fr)}
.quick-basics>*{min-width:0}
.quick-note{display:flex;gap:7px;align-items:flex-start;color:var(--ui-secondary);font-size:.85rem;line-height:1.5;margin-top:14px}
.quick-note .v-icon{color:var(--ui-link);margin-top:2px}
.quick-add-dialog-actions{padding:12px 16px;flex-wrap:wrap}
@media(max-width:620px){
  .quick-editor>.v-card-text{padding:14px}
  .quick-basics,.quick-protocol{grid-template-columns:minmax(0,1fr);gap:10px}
  .quick-cores:has(.fixed-core){display:flex;align-items:center;gap:10px}
  .quick-cores:has(.fixed-core) legend{float:inline-start;margin-bottom:0}
  .fixed-core{padding:2px 0;background:none;min-height:28px;font-size:.87rem}
  .core-choices span{font-size:.8rem}
  .quick-protocol {margin-bottom:12px}
  .port-count{gap:10px}
  .quick-add-dialog-actions{padding:10px;gap:6px}
}
</style>
