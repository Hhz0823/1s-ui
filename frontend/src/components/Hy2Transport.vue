<template>
  <section class="hy2-options" aria-label="Hysteria 2">
    <div class="d-flex flex-wrap align-center ga-2 mb-3">
      <strong>{{ zh ? '流量混淆和端口跳跃' : 'Obfuscation and port hopping' }}</strong>
      <v-spacer />
      <v-btn v-for="kind in ['salamander','gecko']" :key="kind" size="small" color="primary"
        :variant="data.obfs?.type===kind && hopping ? 'tonal' : 'outlined'" @click="preset(kind)">
        {{ kind === 'gecko' ? 'Gecko' : 'Salamander' }} + {{ zh ? '跳端口' : 'hopping' }}
      </v-btn>
    </div>
    <v-row dense>
      <v-col cols="12" :sm="data.obfs ? 5 : 12">
        <v-select :model-value="data.obfs?.type || 'none'" :label="zh ? '混淆方式' : 'Obfuscation'"
          :items="[{title: $t('disable'), value:'none'}, {title:'Salamander',value:'salamander'}, {title:'Gecko',value:'gecko'}]"
          @update:model-value="choose" hide-details />
      </v-col>
      <v-col v-if="data.obfs" cols="12" sm="7">
        <v-text-field v-model="data.obfs.password" :label="zh ? '混淆密码' : 'Obfuscation password'"
          autocomplete="new-password" :type="reveal ? 'text' : 'password'" hide-details="auto"
          :error-messages="!validPassword ? (zh ? '请填写至少 4 字节的混淆密码' : 'Enter at least 4 bytes') : ''">
          <template #append-inner>
            <v-btn :icon="reveal?'mdi-eye-off':'mdi-eye'" size="x-small" variant="text" :aria-label="zh?'显示或隐藏密码':'Toggle password'" @click="reveal=!reveal" />
            <v-btn icon="mdi-refresh" variant="text" size="x-small" :aria-label="zh?'重新生成密码':'Generate password'" @click="data.obfs.password=RandomUtil.randomSeq(32)" />
          </template>
        </v-text-field>
      </v-col>
      <template v-if="data.obfs?.type==='gecko'">
        <v-col cols="12"><v-alert type="info" variant="tonal" density="compact">{{ zh ? 'Gecko 需要客户端和服务端都支持。旧版客户端请选 Salamander。' : 'Gecko requires support on both sides. Use Salamander on older clients.' }}</v-alert></v-col>
        <v-col cols="6"><v-text-field v-model.number="data.obfs.min_packet_size" :label="zh?'最小包长':'Min packet size'" type="number" min="1" :max="data.obfs.max_packet_size" suffix="B" hide-details /></v-col>
        <v-col cols="6"><v-text-field v-model.number="data.obfs.max_packet_size" :label="zh?'最大包长':'Max packet size'" type="number" :min="data.obfs.min_packet_size" max="2048" suffix="B" hide-details /></v-col>
      </template>
    </v-row>
    <v-switch v-model="hopping" :label="zh ? '自动配置 UDP 端口跳跃' : 'Manage UDP port hopping'" density="compact" color="primary" hide-details class="mt-2" />
    <template v-if="hopping">
      <v-row dense>
        <v-col cols="6"><v-text-field v-model.number="data.hop_ports" :label="zh?'每条节点端口数':'Ports per node'" type="number" min="2" max="1024" hide-details /></v-col>
        <v-col cols="6"><v-text-field v-model.number="data.hop_interval_seconds" :label="zh?'跳跃间隔':'Hop interval'" type="number" min="5" max="86400" suffix="s" hide-details /></v-col>
      </v-row>
      <v-alert :type="validRange?'info':'error'" variant="tonal" density="compact" class="mt-2" role="status">
        <strong v-if="validRange">UDP {{ port }}–{{ lastPort }}</strong>
        {{ validRange ? (zh?'在目标 Linux 服务器上配置 nftables 转发。请在云防火墙放行整个范围。':'Requires nftables on Linux. Allow this range in the cloud firewall.') :
          (zh?'请使用 1024–65535 内的连续端口，每条 2–1024 个，间隔 5–86400 秒。':'Check the port range, count (2–1024) and interval (5–86400s).') }}
      </v-alert>
    </template>
    <small v-else-if="data.out_json?.server_ports?.length">{{ zh?'原有跳端口由外部转发，面板不会修改外部规则。':'Existing port forwarding is managed outside the panel.' }}</small>
  </section>
</template>

<script setup lang="ts">
import { computed,ref } from 'vue'
import { useI18n } from 'vue-i18n'
import RandomUtil from '@/plugins/randomUtil'
const props=defineProps<{data:Record<string,any>,port:number,count?:number}>()
const {locale}=useI18n()
const zh=computed(()=>locale.value.startsWith('zh'))
const reveal=ref(false)
const hopping=computed({
  get:()=>props.data.hop_ports != null,
  set:(on:boolean)=>{
    if(on) {
      props.data.hop_ports ??= 20
      props.data.hop_interval_seconds ??= 15
    } else {
      delete props.data.hop_ports
      delete props.data.hop_interval_seconds
      if(props.data.out_json) {
        delete props.data.out_json.server_ports
        delete props.data.out_json.hop_interval
      }
    }
  }
})
const lastPort=computed(()=>Number(props.port)+props.data.hop_ports*(props.count??1)-1)
const validPassword=computed(()=>!props.data.obfs || new TextEncoder().encode(props.data.obfs.password?.trim()??'').length>=4)
const validRange=computed(()=>{
  const {hop_ports:n,hop_interval_seconds:t}=props.data
  return Number.isInteger(n)&&n>=2&&n<=1024&&Number.isInteger(t)&&t>=5&&t<=86400&&props.port>=1024&&lastPort.value<=65535
})
function choose(type:string) {
  const password=props.data.obfs?.password || RandomUtil.randomSeq(32)
  if(type==='none') delete props.data.obfs
  else if(type!==props.data.obfs?.type) props.data.obfs={type,password,...(type==='gecko'?{min_packet_size:512,max_packet_size:1200}:{})}
}
function preset(kind:string) {
  choose(kind)
  hopping.value=true
}
</script>
<style scoped>
.hy2-options { border:1px solid rgba(var(--v-theme-on-surface),.14);border-radius:14px;padding:14px;margin:8px 0; }
.hy2-options strong { font-size:.93rem; }
</style>
