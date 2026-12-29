<template>
  <div class="server-basics">
    <v-text-field v-model="data.server" :label="$t('out.addr')" hide-details dir="ltr" />
    <v-text-field v-model.number="data.server_port" type="number" min="1" max="65535"
      :placeholder="data.type==='ssh'?'22':undefined" :label="$t('out.port')" hide-details dir="ltr"/>
    <v-text-field v-for="field in fields" :key="field" :model-value="data[field]" :data-login="field"
      :label="field==='uuid'?'UUID':$t(optionalLogin?'proxyMonitor.'+field:labels[field])" :type="hidden(field)?'password':'text'"
      :autocomplete="secret(field)?'new-password':'off'" :spellcheck="false" dir="ltr" hide-details
      :class="{'full-line':fields.length===1}"
      @update:model-value="data[field]=$event||undefined">
      <template v-if="secret(field)" #append-inner>
        <v-btn :icon="hidden(field)?'mdi-eye':'mdi-eye-off'" :aria-label="$t('networkCenter.reveal')" size="x-small"
          variant="text" @click="revealed=hidden(field)?field:''" />
      </template>
    </v-text-field>
    <v-switch v-if="data.tls && !required" v-model="data.tls.enabled" :label="$t('tls.enable')" color="primary" hide-details />
    <v-text-field v-if="data.tls?.enabled && !data.tls.disable_sni" label="SNI" :placeholder="data.server" dir="ltr"
      :model-value="data.tls.server_name" hide-details @update:model-value="data.tls.server_name=$event||undefined" />
    <p v-if="data.tls?.enabled && data.tls.insecure" class="full-line text-warning text-body-small" role="status">
      {{ $t('networkCenter.insecureTls') }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
const props=defineProps<{data:Record<string,any>}>()
const revealed=ref('')
const optionalLogin=computed(()=>['http','socks'].includes(props.data.type))
const labels:Record<string,string>={username:'types.un',user:'types.un',password:'types.pw',auth_str:'types.hy.auth'}
const secret=(field:string)=>!['username','user'].includes(field)
const hidden=(field:string)=>secret(field) && field!==revealed.value
const fields=computed(()=>{
  const d=props.data
  switch(d.type){
    case 'socks':case 'http':case 'naive':return ['username','password']
    case 'vless':case 'vmess':return ['uuid']
    case 'tuic':return ['uuid','password']
    case 'hysteria':return d.auth?[]:['auth_str']
    case 'trojan':case 'anytls':case 'hysteria2':return ['password']
    case 'ssh':return d.private_key!=null||d.private_key_path!=null?['user']:['user','password']
    default:return []
  }
})
const required=computed(()=>['hysteria','hysteria2','tuic','shadowtls','anytls','naive'].includes(props.data.type))
</script>

<style scoped>
.server-basics{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px;align-items:center;margin-top:12px}
.full-line{grid-column:1/-1}
@media(max-width:540px){.server-basics{grid-template-columns:minmax(0,1fr)}}
</style>
