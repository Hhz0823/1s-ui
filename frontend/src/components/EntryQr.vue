<template>
  <v-dialog v-if="current" :model-value="true" width="470" scrollable :aria-label="t('topo.nodeQr')"
    @update:model-value="open => { if (!open) emit('close') }">
    <v-card>
      <v-card-title class="d-flex align-center ga-2">
        <v-icon icon="mdi-qrcode" size="21" color="primary" />
        {{ t('topo.nodeQr') }}
      </v-card-title>
      <v-card-text class="text-center">
        <div class="d-flex align-center ga-1 mb-3" v-if="items.length>1">
          <v-btn icon="mdi-chevron-left" variant="text" size="small" :aria-label="t('topo.prevQr')" :disabled="index===0" @click="index--" />
          <v-select v-model="index" :items="items.map((i,value)=>({title:i.name||i.tag,value}))" :label="(index+1)+' / '+items.length" hide-details density="compact" />
          <v-btn icon="mdi-chevron-right" size="small" variant="text" :aria-label="t('topo.nextQr')" :disabled="index+1>=items.length" @click="index++" />
        </div>
        <div class="font-weight-bold text-wrap text-break" dir="auto">{{ current.tag }}</div>
        <v-progress-circular v-if="loading" indeterminate color="primary" class="my-6" />
        <v-alert v-else-if="!link" type="warning" variant="tonal" class="mt-4">
          {{ t('topo.qrMissing') }}
          <v-btn v-if="current.user" size="small" variant="text" @click="retry++">{{ t('topo.retryLinks') }}</v-btn>
        </v-alert>
        <template v-else>
          <div class="text-medium-emphasis text-body-2 text-break mb-3" dir="ltr">{{ address }}</div>
          <button v-if="fits" ref="qr" class="entry-qr" type="button" :aria-label="t('topo.autoCopy')+' · '+current.tag" @click="copy">
            <QrcodeVue :key="index" render-as="canvas" :value="link" :margin="4" level="M" :size="480" />
          </button>
          <div class="mt-2 text-body-2" aria-live="polite">
            {{ t(message || (fits ? 'topo.qrHint' : 'topo.qrTooLong')) }}
          </div>
          <template v-if="manual">
            <v-textarea class="mt-3" :model-value="link" :label="t('proxyMonitor.nodeLink')" readonly rows="3" dir="ltr" hide-details />
            <div class="text-body-2">{{ t('topo.autoManual') }}</div>
          </template>
        </template>
      </v-card-text>
      <v-card-actions class="flex-wrap">
        <v-btn @click="emit('close')">{{ t('actions.close') }}</v-btn>
        <QrCards v-if="inlineLinks.length>1" :items="inlineLinks" />
        <v-btn v-if="link && fits" variant="tonal" prepend-icon="mdi-download" @click="saveImage">PNG</v-btn>
        <v-btn v-if="link && fits && canCopyImage" variant="tonal" prepend-icon="mdi-image-outline" @click="copyImage">{{ t('topo.copyImage') }}</v-btn>
        <v-btn v-if="link" color="primary" variant="flat" :prepend-icon="copied ? 'mdi-check' : 'mdi-content-copy'" @click="copy">
          {{ t(copied ? 'topo.autoCopied' : 'topo.autoCopy') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import {computed, ref, watch} from 'vue'
import {useI18n} from 'vue-i18n'
import QrCards from './QrCards.vue'
import QrcodeVue from 'qrcode.vue'
import Data from '@/store/modules/data'
import {copyText} from '@/utils/clipboard'
import {downloadBlob} from '@/utils/backend'

const props = defineProps<{start?:number,items:{user?:number,entry?:number,tag:string,name?:string,link?:string}[]}>()
const inlineLinks=computed(()=>props.items.every(i=>!!i.link)
  ? props.items.map(i=>({tag:i.tag,link:i.link!})) : [])
const index=ref(Math.min(props.start ?? 0, Math.max(0, props.items.length-1))), retry=ref(0)
const current=computed(()=>props.items[index.value])
const emit = defineEmits<{close: []}>()
const {t} = useI18n()
const loading = ref(true), manual = ref(false)
const message = ref(''), qr = ref<HTMLButtonElement>()
const copied = computed(() => message.value === 'topo.qrCopied')
const canCopyImage = ref(window.isSecureContext && !!navigator.clipboard?.write && typeof ClipboardItem !== 'undefined')
const link = ref('')
const address = computed(() => {
  try {
    const url = new URL(link.value)
    const protocol=url.protocol.slice(0,-1).toUpperCase()
    return protocol==='VMESS' ? protocol : protocol+' · '+url.host
  } catch { return '' }
})
// QR version 40 at level M fits up to 2331 bytes in byte mode.
const fits = computed(() => new TextEncoder().encode(link.value).length <= 2331)

watch([current,retry],async ([item],_,cleanup)=>{
  let active=true
  cleanup(()=>{active=false})
  manual.value=false
  message.value=''
  link.value=item?.link || ''
  loading.value=false
  if (link.value || !item?.user || !item.entry) return
  loading.value=true
  try {
    const client=await Data().loadClients(item.user)
    if(active && client.id===item.user && client.enable && client.inbounds?.includes(item.entry))
      link.value=client.links?.find(l=>l.type==='local' && l.remark===item.tag)?.uri || ''
  } catch { if(active) link.value='' }
  finally { if(active) loading.value=false }
},{immediate:true})

function png(): Promise<Blob> {
  const canvas = qr.value?.querySelector('canvas')
  if (!canvas) throw Error('QR not ready')
  return new Promise((resolve, reject) => canvas.toBlob(b => b ? resolve(b) : reject(), 'image/png'))
}
async function saveImage() {
  const name = current.value.tag.replace(/[\\/:*?"<>|\x00-\x1f]/g,'_').slice(0,64)
  try { downloadBlob(await png(), (name || 'node')+'.png') }
  catch { message.value = 'topo.qrTryLink' }
}
async function copyImage() {
  const value = link.value
  try {
    await navigator.clipboard.write([new ClipboardItem({'image/png': png()})])
    if (value===link.value) message.value = 'topo.qrImageCopied'
  } catch {
    canCopyImage.value = false
    if (value===link.value) message.value = 'topo.qrSaveHint'
  }
}
async function copy() {
  const value = link.value
  try {
    await copyText(value)
    if (value===link.value) { message.value='topo.qrCopied'; manual.value=false }
  } catch {
    if (value===link.value) { message.value=''; manual.value=true }
  }
}
</script>

<style scoped>
.entry-qr { appearance: none; border: 0; padding: 0; display: block; width: min(100%, 288px); margin: auto; background: white; cursor: copy; border-radius: 10px; box-shadow: 0 0 0 1px rgba(var(--v-theme-on-surface), .12); }
.entry-qr :deep(canvas) { display: block; width: 100% !important; height: auto !important; border-radius: inherit; }
.entry-qr:hover, .entry-qr:focus-visible { outline: 2px solid rgb(var(--v-theme-primary)); outline-offset: 3px; }
</style>
