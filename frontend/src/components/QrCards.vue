<template>
  <v-btn :disabled="disabled" prepend-icon="mdi-card-account-details-outline" variant="tonal" @click="confirm=true">
    {{ t('topo.qrCards') }}
  </v-btn>
  <v-dialog v-model="confirm" :persistent="working" width="440">
    <v-card :title="t('topo.qrCards')">
      <v-card-text>
        {{ t('topo.qrCardHint',{count:items.length}) }}
        <v-alert v-if="failed" type="warning" variant="tonal" class="mt-2">{{ t('topo.qrTryLink') }}</v-alert>
      </v-card-text>
      <v-card-actions>
        <v-btn :disabled="working" @click="confirm=false">{{ t('actions.close') }}</v-btn>
        <v-btn color="primary" variant="flat" :loading="working" @click="save">{{ t('topo.qrCards') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { h, ref, render } from 'vue'
import { useI18n } from 'vue-i18n'
import QrcodeVue from 'qrcode.vue'
import { downloadBlob } from '@/utils/backend'
import { qrLevel } from '@/utils/shareLinks'

const props=defineProps<{items: {tag:string,link:string}[],disabled?:boolean}>()
const {t,locale}=useI18n()
const confirm=ref(false), working=ref(false), failed=ref(false)
async function save() {
  if (working.value || props.disabled) return
  failed.value=false
  working.value=true
  const holder=document.createElement('div')
  try {
    const doc=document.implementation.createHTMLDocument(t('topo.nodeQr'))
    doc.documentElement.lang=locale.value
    doc.head.insertAdjacentHTML('afterbegin',`<meta charset="utf-8">
      <meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">
      <meta name="viewport" content="width=device-width, initial-scale=1">
      <style>
        body{font:15px system-ui;color:#17283b;margin:24px auto;padding:0 14px;max-width:1060px}
        main{display:grid;grid-template-columns:repeat(auto-fill,minmax(min(230px,100%),1fr));gap:12px}
        article{border:1px solid #b4c6d6;border-radius:12px;break-inside:avoid;padding:14px;text-align:center;overflow-wrap:anywhere}
        img{display:block;width:100%;max-width:340px;margin:auto}small{color:#58657a}
        @media print{body{margin:0;padding:0;font-size:12px}main{grid-template-columns:repeat(3,minmax(0,1fr))}article{padding:8px}}
      </style>`)
    doc.body.appendChild(doc.createElement('p')).textContent=t('topo.qrPrivate')
    const grid=doc.body.appendChild(doc.createElement('main'))
    // Use textContent for names. Never include source proxy credentials or executable content.
    // qrcode.vue multiplies by devicePixelRatio. Keep each offline image near
    // 480 actual pixels even on high-density screens and yield between groups.
    const size = Math.ceil(480 / (window.devicePixelRatio || 1))
    for (const [i, item] of props.items.entries()) {
      if (i % 8 === 0) await new Promise(resolve => setTimeout(resolve, 0))
      const level=qrLevel(item.link)
      if (!level) throw Error('QR size')
      const code=doc.createElement('article')
      code.appendChild(doc.createElement('strong')).textContent=item.tag
      render(h(QrcodeVue,{value:item.link,renderAs:'canvas',size,margin:4,level}),holder)
      const image=code.appendChild(doc.createElement('img'))
      image.alt=item.tag
      image.src=holder.querySelector('canvas')!.toDataURL('image/png')
      render(null,holder)
      code.appendChild(doc.createElement('small')).textContent=item.link.startsWith('vless://') ? new URL(item.link).host : item.link.split(':',1)[0].toUpperCase()
      grid.appendChild(code)
    }
    downloadBlob(new Blob(['<!doctype html>',doc.documentElement.outerHTML],{type:'text/html;charset=utf-8'}),'1S-UI-QR.html')
    confirm.value=false
  } catch { failed.value=true }
  finally { render(null,holder); working.value=false }
}
</script>
