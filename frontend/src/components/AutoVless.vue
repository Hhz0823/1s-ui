<template>
  <v-dialog :model-value="true" :persistent="busy" :width="batch ? 700 : 520" scrollable
    @update:model-value="v => { if (!v && !busy) emit('close') }">
    <v-card class="auto-vless">
      <v-card-title>{{ t(batch ? 'topo.batchTitle' : 'topo.autoVless') }}</v-card-title>
      <v-card-text>
        <v-progress-linear v-if="loading" indeterminate />
        <template v-else-if="created">
          <v-alert type="success" variant="tonal">{{ batch ? t('topo.batchDone',{count:ready.length}) : t('topo.autoDone') }}</v-alert>
          <strong v-if="!batch" dir="auto">{{ tag }}</strong>
          <div v-if="!batch" class="route"><bdi>{{ host }}:{{ port }}</bdi> → {{ t('topo.autoRelay') }} → <bdi>{{ selected?.label }}</bdi></div>
          <v-textarea v-if="link" :label="t('proxyMonitor.nodeLink')" :model-value="link" readonly :rows="batch ? 6 : 3" dir="ltr" hide-details />
        </template>
        <template v-else-if="!blocked && !loading">
          <template v-if="batch">
            <div class="text-body-2">{{ t('topo.batchHost',{host,count:free}) }}</div>
            <template v-if="!preview.length">
              <v-text-field v-model="label" :label="t('topo.batchLabel')" maxlength="100" :disabled="probing" hide-details />
              <div class="text-body-2">{{ t('topo.batchExample') }}　<bdi>🇰🇷-韩国-001-{{ label }}</bdi></div>
              <v-textarea v-model="raw" :label="t('topo.batchInput')" :hint="t('topo.batchFormat')" persistent-hint
                autocomplete="off" spellcheck="false" :disabled="probing" dir="ltr" rows="5" />
              <div class="d-flex align-center ga-3 flex-wrap">
                <input ref="file" type="file" accept=".txt,text/plain" hidden @change="readFile">
                <v-btn variant="outlined" size="small" :disabled="probing" @click="file?.click()">{{ t('topo.batchFile') }}</v-btn>
                <span class="text-body-2">{{ t('topo.batchHint') }}</span>
              </div>
            </template>
            <template v-else>
              <strong>{{ t('topo.batchResult',{ready:ready.length,skip:preview.length-ready.length}) }}</strong>
              <v-alert v-if="ready.length>free" type="warning" variant="tonal">{{ t('topo.batchLimit') }}</v-alert>
              <div class="batch-rows">
                <div v-for="item of preview" :key="item.line" class="batch-row">
                  <span class="text-medium-emphasis">#{{ item.line }}</span>
                  <div>
                    <strong v-if="item.row" dir="auto">{{ item.row.tag }}</strong>
                    <strong v-else class="text-medium-emphasis">{{ t('topo.'+item.reason) }}</strong>
                    <div dir="ltr">{{ item.address }}<template v-if="item.ip"> → {{ item.ip }} · <template v-if="!item.country">{{ t('topo.batchUnknown') }} · </template><template v-else-if="item.reason">{{ flagEmoji(item.country) }} {{ regionName(item.country,locale) }} · </template>{{ item.ms }} ms</template></div>
                  </div>
                  <span v-if="item.row" class="text-primary">:{{ item.row.port }}</span>
                  <v-btn v-else-if="['batchError','batchBusy','batchOffline','batchTimeout'].includes(item.reason||'')" :disabled="busy || probing" size="small" variant="text" @click="check(item.line)">{{ t('topo.checkAgain') }}</v-btn>
                </div>
              </div>
            </template>
          </template>
          <template v-else>
          <v-select :model-value="exitId" :label="t('topo.exit') + ' · SOCKS5'" :items="choices" item-value="id" item-title="title"
            :disabled="busy" hide-details @update:model-value="select" />
          <v-text-field v-model="tag" :label="t('topo.autoName')" maxlength="80" :disabled="busy" hide-details />
          <div class="address">
            <v-text-field :model-value="host" :label="t('topo.autoHost')" readonly dir="ltr" hide-details />
            <v-text-field v-model.number="port" type="number" :label="t('in.port')" min="1024" max="65535" :disabled="busy" hide-details />
          </div>
          </template>
          <div v-if="!batch || preview.length" class="route">
            <div><v-icon icon="mdi-lan-connect" size="17" /> VLESS · WebSocket · TLS</div>
            <div v-if="split">{{ t('sdwan.modeSplit') }}</div>
            <div>{{ t('topo.autoHelp', { count: online }) }}</div>
          </div>
          <v-alert v-if="!batch && conflict" type="warning" variant="tonal" density="compact">{{ t('topo.autoInvalid') }}</v-alert>
        </template>
        <v-alert v-if="blocked || error" type="warning" variant="tonal" density="compact">{{ blocked ? t('topo.' + blocked) : error }}</v-alert>
      </v-card-text>
      <v-card-actions class="flex-wrap">
        <v-btn :disabled="busy" @click="emit('close')">{{ t('actions.close') }}</v-btn>
        <v-btn v-if="remedy" color="primary" variant="flat" :to="remedy.path">{{ t(remedy.title) }}</v-btn>
        <v-btn v-if="created && !link" color="primary" variant="flat" :loading="busy" @click="readLinks">{{t('topo.retryLinks')}}</v-btn>
        <v-btn v-if="created && link && batch"  variant="tonal" @click="download">{{ t('topo.batchDownload') }}</v-btn>
        <v-btn v-if="created && link" color="primary" variant="flat" prepend-icon="mdi-content-copy" @click="copy">
          {{ t(copied ? 'topo.autoCopied' : batch ? 'topo.batchCopy' : 'topo.autoCopy') }}
        </v-btn>
        <template v-else-if="batch && !created && !blocked">
          <v-btn v-if="!preview.length" color="primary" variant="flat" :loading="probing" :disabled="loading || !raw.trim() || !label.trim()" @click="check()">{{ t('topo.batchPreview') }}</v-btn>
          <template v-else>
            <v-btn :disabled="busy || probing" @click="preview=[]; error=''">{{ t('topo.batchBack') }}</v-btn>
            <v-btn :loading="probing" :disabled="busy" @click="check()">{{ t('topo.checkAgain') }}</v-btn>
            <v-btn variant="flat" color="primary" :loading="busy" :disabled="probing || !!error || !ready.length || ready.length>free" @click="submit">{{ t('topo.batchMake',{count:ready.length}) }}</v-btn>
          </template>
        </template>
        <v-btn v-else-if="!created && !blocked" color="primary" variant="flat" :loading="busy"
          :disabled="loading || !selected || conflict || !!error" @click="submit">{{ t('topo.autoCreate') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import {computed, ref, onMounted, onBeforeUnmount} from 'vue'
import {useI18n} from 'vue-i18n'
import {onBeforeRouteLeave} from 'vue-router'
import Data from '@/store/modules/data'
import RandomUtil from '@/plugins/randomUtil'
import {fetchBackendObject as api} from '@/utils/backend'
import {copyText} from '@/utils/clipboard'
import {flagEmoji, regionName, type Monitor} from '@/utils/monitor'
import {previewSocks, type Preview} from '@/utils/socksBatch'
import type {Client} from '@/types/clients'
import {autoBlock, availablePort, createEntries, onlineRelays, slots, entryLink, socksChoices, type Wan} from '@/utils/autoVless'

const props = defineProps<{exit: number, batch?: boolean}>()
const emit = defineEmits<{close:[], saved:[]}>()
const {t,locale} = useI18n()
const store = Data()
const busy = ref(false), loading = ref(true), created = ref(false), copied = ref(false)
const blocked = ref(''), error = ref(''), link = ref(''), tag = ref(''), host = ref('')
const remedy = computed(() => {
  switch (blocked.value) {
    case 'autoTLS': return { path: '/tls', title: 'pages.tls' }
    case 'autoMissing': return { path: '/outbounds', title: 'net.exits' }
    case 'autoRelayMissing': return { path: '/sdwan/relays', title: 'net.relays' }
    case 'autoEnable':
    case 'autoFull': return { path: '/sdwan/landings', title: 'net.routingDesk' }
  }
})
const split = ref(false)
const exitId = ref(0), port = ref<number|null>(null), online = ref(0)
const choices = ref<(ReturnType<typeof socksChoices>[number] & { label:string, title:string })[]>([])
const label=ref(''), raw=ref(''), free=ref(0), probing=ref(false), file=ref<HTMLInputElement>()
const preview=ref<Preview[]>([])
const ready=computed(()=>preview.value.flatMap(item=>item.row ? [item.row] : []))
const abort = new AbortController()
onBeforeUnmount(()=>abort.abort())
async function readFile() {
  const input = file.value
  const f = input?.files?.[0]
  if (!input || !f) return
  input.value = ''
  error.value = ''
  if (f.size > 65536) { error.value=t('topo.batchSize'); return }
  try { raw.value=await f.text() } catch { error.value=t('topo.autoRead') }
}
async function check(retryLine?:number) {
  if (probing.value) return
  error.value = ''
  probing.value = true
  try {
    const [db,wan]=await Promise.all([api<{revision:number}>('api/load'),api<Wan>('api/sdwan')])
    revision=db.revision
    free.value=slots(wan)
    preview.value=await previewSocks(api,raw.value,label.value,revision,abort.signal,preview.value,retryLine) }
  catch (err) {
    const code = err instanceof Error ? err.message : ''
    error.value=t('topo.'+(/^(auto|batch)[A-Z][A-Za-z]+$/.test(code) ? code : 'autoRead'))
  } finally { probing.value=false }
}
function download() {
  const a=document.createElement('a')
  a.href=URL.createObjectURL(new Blob([link.value+'\n'],{type:'text/plain;charset=utf-8'}))
  a.download='VLESS-'+host.value+'.txt'
  a.click()
  setTimeout(()=>URL.revokeObjectURL(a.href),1000)
}
const selected = computed(() => choices.value.find(x => x.id === exitId.value))
const conflict = computed(() => !tag.value.trim() || !Number.isInteger(port.value) || !port.value ||
  port.value < 1024 || port.value > 65535 || store.inbounds.some(i => i.tag === tag.value.trim() || i.listen_port === port.value))
let revision = -1, tlsId = 0
function select(id: number) {
  exitId.value = id
  const base = selected.value ? 'SOCKS5 ' + selected.value.label : ''
  const used = new Set(store.inbounds.map(i => i.tag))
  tag.value = base
  for (let n = 2; used.has(tag.value); n++) tag.value = base + ' ' + n
}
onBeforeRouteLeave(() => !busy.value)
onMounted(async () => {
  try {
    const [wan, monitors] = await Promise.all([api<Wan>('api/sdwan'), props.batch ? [] : api<Monitor[]>('api/proxy-monitors').catch(() => []), store.loadData()])
    blocked.value = autoBlock(wan)
    if (blocked.value) return
    revision = store.revision ?? -1
    split.value = wan.settings.mode==='split'
    online.value = onlineRelays(wan).length
    free.value = slots(wan)
    choices.value = props.batch ? [] : socksChoices(wan,store.outbounds,monitors ?? []).map(x => {
      const country = regionName(x.region,locale.value)
      const label = country && !x.tag.includes(country) ? country + ' ' + x.tag : x.tag
      return {...x,label,title:label + '  ·  ' + x.server + ':' + x.server_port}
    })
    if (!props.batch && !choices.value.length) { blocked.value = 'autoMissing'; return }
    if (props.exit && !choices.value.some(x => x.id === props.exit)) { blocked.value = 'autoChanged'; return }
    const certs = store.tlsConfigs.filter(c => c.server?.enabled && c.server.server_name &&
      !c.server.reality?.enabled && !c.server.server_name.includes('*') && (c.server.certificate_path || c.server.certificate?.length))
    const cert = certs.find(c => c.server.server_name === location.hostname) ??
      certs.find(c => store.inbounds.some(i => i.tls_id === c.id && wan.settings.landings?.some(b => b.inbound_id === i.id)))
    if (!cert) { blocked.value = 'autoTLS'; return }
    host.value = cert.server.server_name
    tlsId = cert.id
    if (props.batch) { label.value=host.value; return }
    port.value = availablePort([...store.inbounds,...store.endpoints,...store.services])
    select(props.exit || choices.value[0].id)
  } catch { blocked.value = 'autoRead' }
  finally { loading.value = false }
})
let saved:{id:number,tag:string,port:number}[]=[]
async function readLinks(){
  if (!saved.length) return
  busy.value=true
  error.value=''
  try {
    const {clients} = await api<{clients:Client[]}>('api/clients?id='+saved.map(c=>c.id).join(','))
    link.value = saved.map(({id,...row})=>{
      const client = clients.find(c=>c.id===id)
      const uri = client && entryLink(client,row.tag)
      if (!uri || new URL(uri).host !== host.value + ':' + row.port || new URL(uri).searchParams.get('security') !== 'tls') throw new Error('autoReview')
      return uri
    }).join('\n')
  } catch { error.value=t('topo.linksFailed') }
  finally {busy.value=false}
}
async function submit() {
  if (busy.value || error.value || probing.value || created.value) return
  const rows = props.batch ? ready.value : selected.value && port.value && !conflict.value
    ? [{tag:tag.value.trim(),port:port.value,exit:selected.value}] : []
  if (!rows.length || rows.length > free.value) return
  busy.value = true
  try {
    const made = await createEntries(api,{host:host.value,tlsId,revision},rows,()=>RandomUtil.randomUUID())
    created.value = true
    raw.value = ''
    saved=made.map(({id},i)=>({id,tag:rows[i].tag,port:rows[i].port}))
    await readLinks()
  } catch (err) {
    const code = err instanceof Error ? err.message : ''
    error.value = t('topo.' + (/^(auto|batch)[A-Z][A-Za-z]+$/.test(code) ? code : 'autoReview'))
  } finally {
    try { await store.loadData() } catch { error.value = t('topo.autoRead') }
    busy.value = false
    emit('saved')
  }
}
async function copy() {
  try { await copyText(link.value); copied.value = true }
  catch { error.value = t('topo.autoManual') }
}
</script>

<style scoped>
.auto-vless .v-card-text { display: grid; gap: 16px; }
.batch-row { display:grid; grid-template-columns:auto minmax(0,1fr) auto; gap:12px; font-size:.875rem; overflow-wrap:anywhere; padding:10px 0; border-bottom:1px solid rgba(var(--v-theme-on-surface),.12); }
.batch-row div[dir] { font-size:.8rem; color:rgba(var(--v-theme-on-surface),.72); }
.address { display: grid; grid-template-columns: minmax(0, 1fr) 118px; gap: 12px; }
.route { padding: 12px 14px; border-radius: 10px; background: rgba(var(--v-theme-primary),.065); font-size: .875rem; line-height: 1.65; overflow-wrap: anywhere; }
.route div:first-child { font-weight: 600; margin-bottom: 4px; }
@media (max-width: 480px) { .address { grid-template-columns: minmax(0, 1fr); } }
</style>
