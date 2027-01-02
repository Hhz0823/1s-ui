<script setup lang="ts">
import { ref } from 'vue'
import { Copy } from '@lucide/vue'
import { copyText } from '@/utils/clipboard'
import { maskedAddress } from '@/utils/monitor'
import type { LocalServer } from './native'

defineProps<{server:Pick<LocalServer,'name'|'extra_ips'>,ips:string[],reveal:boolean,compact?:boolean}>()
const notice=ref('')
async function copy(ip:string){
  try{await copyText(ip);notice.value='已复制完整 IP 地址'}
  catch{notice.value='无法复制，请显示地址后手动复制'}
}
</script>

<template>
  <div class="server-ips" :class="{compact}">
    <button v-for="(ip,i) in ips" :key="ip" type="button" class="ip" title="复制完整 IP 地址"
      :aria-label="'复制 '+server.name+' 的'+(i?'第 '+(i+1)+' 个':'')+' IP 地址'" @click="copy(ip)">
      <small v-if="!compact">{{!i?'主 IP':server.extra_ips?.includes(ip)?'附加':'采集'}} · {{ip.includes(':')?'IPv6':'IPv4'}}</small>
      <bdi dir="ltr">{{reveal?ip:maskedAddress(ip)}}</bdi><Copy :size="13"/>
    </button>
  </div>
  <v-snackbar v-if="notice" :model-value="true" :timeout="2000" @update:model-value="!$event&&(notice='')">{{notice}}</v-snackbar>
</template>

<style scoped>
.server-ips{display:grid;grid-template-columns:minmax(0,1fr);gap:4px;max-height:178px;overflow:auto}
.ip{display:flex;align-items:center;gap:8px;min-width:0;padding:6px 8px;text-align:left;border-radius:6px;background:var(--ui-control);font-size:.8rem;cursor:pointer}
.ip:focus-visible{outline:2px solid var(--ui-link);outline-offset:-2px}
.ip bdi{overflow-wrap:anywhere;user-select:text}
.ip small{min-width:5.5rem;color:var(--ui-secondary);font-size:.73rem}
.ip svg{flex:none;margin-left:auto;color:var(--ui-secondary)}
.ip:hover,.ip:hover svg{color:var(--ui-link)}
.compact{max-height:104px;gap:1px}
.compact .ip{padding:2px 0;gap:5px;background:none;font-size:.78rem}
.compact .ip svg{margin-left:0}
</style>
