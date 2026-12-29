<template>
  <ProtocolFields v-if="mode==='quick'" :key="fieldsKey" :model-value="modelValue" mode="quick" tier="advanced"
    :protocol="protocol" :xray="xray" :official-hy="officialHy" :variant="variant"
    @update:model-value="emit('update:modelValue',$event)" @valid="emit('valid',$event)" />
  <v-btn
    variant="outlined"
    class="json-trigger"
    prepend-icon="mdi-code-json"
    :disabled="disabled"
    @click="open"
  >
    {{ $t('networkCenter.editJson') }}
    <span v-if="mode === 'quick' && Object.keys(modelValue).length" class="ms-1">({{ Object.keys(modelValue).length }})</span>
  </v-btn>
  <v-dialog v-model="visible" max-width="720" scrollable persistent>
    <v-card>
      <v-card-title>{{ $t('networkCenter.editJson') }} · {{ modelValue.tag || protocol }}</v-card-title>
      <v-card-text>
        <p class="mb-3">{{ $t(native?'flow.nativeHint':mode === 'quick' ? 'advancedConfig.quickHint' : 'advancedConfig.editHint') }}</p>
        <p v-if="xray" class="mb-3">{{ $t('advancedConfig.xrayHint') }}</p>
        <ProtocolFields v-if="draftObject && !native && mode!=='inbound' && mode!=='quick'" :key="fieldsKey" :model-value="draftObject" :mode="mode" :protocol="protocol" :xray="xray" :official-hy="officialHy" @update:model-value="writeDraft" @valid="fieldsValid=$event" />
        <v-row v-if="mode === 'quick'" dense class="mb-2">
          <v-col cols="12" sm="6"><v-text-field v-model="listen" :disabled="!draftObject" :label="$t('review.listen')" placeholder="127.0.0.1" dir="ltr" hide-details="auto" /></v-col>
          <v-col v-if="listensTCP(protocol,draftObject??{},variant)" cols="12" sm="6"><v-text-field v-model="keepAlive" :disabled="!draftObject" :label="$t('review.keepAlive')" :placeholder="xray ? '45' : '45s'" :suffix="xray ? 's' : undefined" dir="ltr" hide-details="auto" /></v-col>
        </v-row>
        <v-textarea
          v-model="draft"
          :label="$t('advancedConfig.json')"
          :error-messages="error"
          class="advanced-json"
          variant="outlined"
          rows="12"
          dir="ltr"
          spellcheck="false"
          autocapitalize="off"
          autocomplete="off"
          @update:model-value="resetFields"
        />
        <div class="d-flex flex-wrap ga-2 align-center">
          <v-btn variant="text" prepend-icon="mdi-code-json" @click="insertExample">{{ $t('advancedConfig.example') }}</v-btn>
          <v-btn variant="text" prepend-icon="mdi-open-in-new" :href="docs" target="_blank" rel="noopener noreferrer">{{ $t('advancedConfig.docs') }}</v-btn>
          <v-btn v-if="mode === 'quick'" variant="text" @click="draft = '{}'; resetFields()">{{ $t('advancedConfig.clear') }}</v-btn>
        </div>
      </v-card-text>
      <v-card-actions>
        <v-spacer />
        <v-btn variant="text" @click="close">{{ $t('actions.close') }}</v-btn>
        <v-btn color="primary" variant="tonal" :disabled="!fieldsValid" @click="apply">{{ $t('advancedConfig.apply') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import ProtocolFields from './ProtocolFields.vue'
import { validIP } from '@/utils/routing'
import { nativeProtocols, badOverride, listensTCP, protocolFields } from '@/utils/protocolFields'
import { useI18n } from 'vue-i18n'

const props = defineProps<{
  modelValue: Record<string, any>
  mode: 'inbound' | 'outbound' | 'endpoint' | 'quick'
  protocol: string
  xray?: boolean
  officialHy?: boolean
  variant?: string
  disabled?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: Record<string, any>]; valid:[boolean] }>()
const { t } = useI18n()
const native=computed(()=>props.mode==='outbound' && props.protocol==='xray')
const visible = ref(false)
const draft = ref('{}')
const error = ref('')
const fieldsValid=ref(true), fieldsKey=ref(0)
function resetFields(){if(props.mode!=='quick')fieldsKey.value++;fieldsValid.value=true;error.value=''}

const metadataKeys = ['id', 'type', 'tag', 'core_type', 'tls_id', 'users', 'traffic_used', 'traffic_period_start']
const reserved = computed(() => new Set([
  '__proto__', 'prototype', 'constructor',
  ...metadataKeys.filter(key => key !== 'users' || props.mode === 'inbound' || props.mode === 'quick'),
  ...(props.mode === 'inbound' ? ['tls', 'out_json', 'addrs', 'cdn'] : []),
  ...(props.mode === 'quick' ? ['tls', 'listen_port', 'obfs', 'hop_ports', 'hop_interval_seconds', 'password', 'method', 'out_json', 'addrs', 'cdn', 'encryption', 'decryption'] : []),
]))
const docs = computed(() => {
  if (props.officialHy) return 'https://v2.hysteria.network/docs/advanced/Full-Server-Config/'
  if (props.xray) return 'https://xtls.github.io/en/config/inbound.html'
  if (props.mode==='outbound' && props.protocol==='xray')return 'https://xtls.github.io/en/config/outbound.html'
  const section = props.mode === 'quick' ? 'inbound' : props.mode
  const protocol = props.protocol === 'warp' ? 'wireguard' : props.protocol
  return `https://sing-box.sagernet.org/configuration/${section}/${protocol}/`
})

// The form and the JSON editor share one draft. Invalid JSON stays editable.
const draftObject = computed<Record<string, any> | null>(() => {
  try { const v = JSON.parse(draft.value); return v && typeof v === 'object' && !Array.isArray(v) ? v : null }
  catch { return null }
})
const listen = computed({
  get: () => String(draftObject.value?.listen ?? ''),
  set: (value: string) => {
    const v = draftObject.value
    if (!v) return
    if (value?.trim()) v.listen = value.trim()
    else delete v.listen
    writeDraft(v)
  },
})
const keepAlive = computed({
  get: () => String((props.xray ? draftObject.value?.streamSettings?.sockopt?.tcpKeepAliveIdle : draftObject.value?.tcp_keep_alive) ?? ''),
  set: (value: string) => {
    const v = draftObject.value
    if (!v) return
    const text = value?.trim()
    if (props.xray) {
      if (text) {
        v.streamSettings ??= {}
        if (!plainObject(v.streamSettings) || (v.streamSettings.sockopt !== undefined && !plainObject(v.streamSettings.sockopt))) {
          error.value = t('advancedConfig.invalid'); return
        }
        v.streamSettings.sockopt ??= {}
        v.streamSettings.sockopt.tcpKeepAliveIdle = /^-?\d+$/.test(text) ? Number(text) : text
      } else if (plainObject(v.streamSettings?.sockopt)) {
        delete v.streamSettings.sockopt.tcpKeepAliveIdle
        if (!Object.keys(v.streamSettings.sockopt).length) delete v.streamSettings.sockopt
        if (!Object.keys(v.streamSettings).length) delete v.streamSettings
      }
    } else if (text) v.tcp_keep_alive = text
    else delete v.tcp_keep_alive
    writeDraft(v)
  },
})
function plainObject(v: unknown): v is Record<string, any> {
  return !!v && typeof v === 'object' && !Array.isArray(v)
}
function writeDraft(v: Record<string, any>) { draft.value = JSON.stringify(v, null, 2); error.value = '' }
function close() {
  visible.value = false
}
function open() {
  fieldsValid.value=true
  draft.value = JSON.stringify(native.value?props.modelValue.config??{}:Object.fromEntries(Object.entries(props.modelValue).filter(([key]) => !reserved.value.has(key))), null, 2)
  error.value = ''
  visible.value = true
}

function parse(): Record<string, any> | undefined {
  try {
    const parsed = JSON.parse(draft.value)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      error.value = t('advancedConfig.invalid')
      return
    }
    const blocked = Object.keys(parsed).find(key => reserved.value.has(key) && !(native.value && key==='tag'))
    if (blocked) {
      error.value = t('advancedConfig.reserved', { key: blocked })
      return
    }
    if (props.mode === 'quick' && new TextEncoder().encode(draft.value).length > 64 * 1024) {
      error.value = t('advancedConfig.tooLarge')
      return
    }
    return parsed
  } catch {
    error.value = t('advancedConfig.invalid')
  }
}

function insertExample() {
  const current = parse()
  if (!current) return
  let example: Record<string, any>
  if (props.officialHy) {
    example = { up_mbps: 100, down_mbps: 100, bbr_profile: 'standard' }
  } else if (props.xray && props.protocol==='hysteria2') {
    example = { udp_idle_timeout: 60 }
  } else if (props.xray && props.protocol==='masque') {
    example = { masque_mtu: 1280 }
  } else if (props.xray && props.protocol==='wireguard') {
    example = { mtu: 1420 }
  } else if (props.xray && !listensTCP(props.protocol,current,props.variant)) {
    example = { sniffing: {enabled:true,routeOnly:true,destOverride:['http','tls']} }
  } else if (props.xray) {
    example = { streamSettings: { sockopt: { tcpKeepAliveIdle: 45 } } }
  } else if (props.mode === 'endpoint') {
    example = { udp_timeout: '5m' }
  } else if (native.value) {
    example={streamSettings:{sockopt:{tcpKeepAliveIdle:45}}}
  } else if (props.mode === 'outbound') {
    example = ['selector', 'urltest'].includes(props.protocol)
      ? { interrupt_exist_connections: false } : { connect_timeout: '10s' }
  } else if (props.protocol === 'anytls') {
    example = { padding_scheme: [] }
  } else if (props.protocol === 'tuic' || props.protocol === 'hysteria2' || props.protocol === 'hysteria') {
    example = { udp_timeout: '2m' }
  } else if (props.protocol === 'tun') {
    example = { udp_mapping: 'endpoint_independent' }
  } else {
    example = { tcp_keep_alive: '45s' }
  }
  draft.value = JSON.stringify({ ...example, ...current }, null, 2)
}

function apply() {
  if (!fieldsValid.value) return
  const parsed = parse()
  if (!parsed) return
  if(native.value){
    if(typeof parsed.protocol!=='string'||!Object.hasOwn(nativeProtocols,parsed.protocol)||!plainObject(parsed.settings) ||
      (parsed.protocol==='wireguard' && (!Array.isArray(parsed.settings.peers) || !parsed.settings.peers.every(plainObject)))){
      error.value=t('flow.nativeBad')
      return
    }
    delete parsed.tag
    emit('update:modelValue',{...props.modelValue,config:parsed,network:parsed.protocol==='http'?'tcp':props.modelValue.network})
    visible.value=false
    return
  }
  if (props.mode === 'quick') {
    if ('listen' in parsed && (typeof parsed.listen!=='string' || parsed.listen.includes('/') || !validIP(parsed.listen))) { error.value = t('review.invalidIP'); return }
    const idle = parsed.streamSettings?.sockopt?.tcpKeepAliveIdle
    if (props.xray && idle != null && !Number.isSafeInteger(idle)) { error.value = t('review.invalidTime'); return }
    if (!props.xray && 'tcp_keep_alive' in parsed && !/^[+-]?(?:0|(?:(?:\d+(?:\.\d*)?|\.\d+)(?:ns|us|µs|μs|ms|s|m|h|d))+)$/.test(parsed.tcp_keep_alive)) { error.value = t('review.invalidTime'); return }
  }
  if(['wireguard','warp'].includes(props.protocol) && parsed.peers!=null && (!Array.isArray(parsed.peers) || !parsed.peers.every(plainObject))){
    error.value=t('networkCenter.wireguardPeer')
    return
  }
  if(props.mode==='quick' || props.mode==='inbound' || props.mode==='endpoint'){
    const fields=protocolFields(props.mode,props.protocol,props.xray,props.officialHy,props.variant)
    const applicableFields=props.mode==='endpoint'?fields:[...fields,...protocolFields('listen',props.protocol,props.xray,props.officialHy)]
    const invalid=badOverride(applicableFields,parsed,props.modelValue)
    if(invalid){
      error.value=t('networkCenter.badField',{field:invalid.path})+(invalid.kind==='integer'?` (${invalid.min} – ${invalid.max})`:'')
      return
    }
  }
  const metadata = Object.fromEntries(Object.entries(props.modelValue).filter(([key]) => reserved.value.has(key)))
  fieldsKey.value++
  emit('update:modelValue', { ...metadata, ...parsed })
  visible.value = false
}
</script>

<style scoped>
.advanced-json :deep(textarea) {
  font-family: ui-monospace, monospace;
  tab-size: 2;
}
</style>
