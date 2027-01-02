<template>
  <v-dialog transition="dialog-bottom-transition" width="400">
    <v-card class="rounded-lg" id="qrcode-modal">
      <v-card-title class="d-flex align-center">
        WireGuard
        <v-spacer />
        <v-btn icon="mdi-close" size="small" variant="text" :aria-label="t('actions.close')" @click="emit('close')" />
      </v-card-title>
      <v-divider />
      <v-card-text class="text-center">
        <template v-if="current">
          <v-select v-if="items.length>1" v-model="index" :items="items" :label="t('types.wg.peer')" density="compact" hide-details class="mb-4" />
          <button v-if="level" type="button" :aria-label="t('copyToClipboard')" @click="copy">
            <QrcodeVue render-as="svg" :value="current.config" :level="level" :size="size" :margin="4" />
          </button>
          <p v-else>{{ t('topo.qrTooLong') }}</p>
          <div class="d-flex justify-center flex-wrap ga-2 mt-2">
            <v-btn prepend-icon="mdi-download" variant="tonal" @click="download">.conf</v-btn>
            <v-btn prepend-icon="mdi-content-copy" color="primary" @click="copy">{{ t('copyToClipboard') }}</v-btn>
          </div>
        </template>
        <p v-else>{{ t('noData') }}</p>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import QrcodeVue from 'qrcode.vue'
import { push } from 'notivue'
import type { WireGuard } from '@/types/endpoints'
import { copyText } from '@/utils/clipboard'
import { downloadBlob } from '@/utils/backend'
import { qrLevel } from '@/utils/shareLinks'

const props=defineProps<{data: WireGuard, visible:boolean}>()
const emit=defineEmits<{close:[]}>()
const { t }=useI18n()
const index=ref(0)
const size=Math.min(300, Math.max(180,window.innerWidth-88))
const items=computed(()=>{
  const wg=props.data
  if (!wg?.ext?.public_key || !wg.listen_port) return []
  const keys=new Map<string,string>()
  for (const key of wg.ext.keys ?? []) keys.set(key.public_key,key.private_key)
  return wg.peers.flatMap((peer,i)=>{
    const key=keys.get(peer.public_key)
    if (!key || !peer.allowed_ips?.length) return []
    const lines=[
      '[Interface]', 'PrivateKey = '+key, 'Address = '+[peer.allowed_ips].flat().join(', '),
      'DNS = '+(wg.ext.dns?.length ? wg.ext.dns : '1.1.1.1, 9.9.9.9'),
      ...(wg.mtu ? ['MTU = '+wg.mtu] : []),
      '', '[Peer]', 'PublicKey = '+wg.ext.public_key, 'AllowedIPs = 0.0.0.0/0, ::/0',
      'Endpoint = '+location.hostname+':'+wg.listen_port,
    ]
    if(peer.pre_shared_key) lines.push('PresharedKey = '+peer.pre_shared_key)
    if(peer.persistent_keepalive_interval) lines.push('PersistentKeepalive = '+peer.persistent_keepalive_interval)
    if(lines.some(line=>/[\r\n]/.test(line)))return []
    return [{peer:i+1,config:lines.join('\n')+'\n'}]
  }).map((item,value)=>({...item,value,title:t('types.wg.peer')+' '+item.peer}))
})
const current=computed(()=>items.value[index.value])
const level=computed(()=>qrLevel(current.value?.config))
async function copy(){
  try {
    await copyText(current.value.config)
    push.success({message:t('success')+' · '+t('copyToClipboard')})
  } catch {
    push.error({message:t('failed')+' · '+t('copyToClipboard')})
  }
}
function download(){
  const tag=props.data.tag.replace(/[\\/:*?"<>|\x00-\x1f]/g,'_')
  downloadBlob(new Blob([current.value.config],{type:'text/plain;charset=utf-8'}),tag+'_peer_'+current.value.peer+'.conf')
}
</script>
