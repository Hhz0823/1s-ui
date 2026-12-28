<template>
  <v-dialog :model-value="true" :persistent="busy" :width="batch ? 800 : 540" scrollable
    @update:model-value="v => { if (!v && !busy) emit('close') }">
    <v-card class="auto-vless">
      <v-card-title>{{ t(batch ? 'topo.batchTitle' : 'topo.autoVless') }}</v-card-title>
      <v-card-text>
        <v-progress-linear v-if="loading" indeterminate />
        <template v-else-if="created">
          <v-progress-linear v-if="!links.length && busy" indeterminate />
          <v-alert type="success" density="compact" variant="tonal">{{ batch ? t('topo.batchDone',{count:saved.length}) : t('topo.autoDone') }}</v-alert>
          <div v-if="links.length">
            <div v-for="(node,i) in links" :key="node.port" class="result-row">
              <div class="row-data">
                <strong dir="auto">{{ node.tag }}</strong>
                <div class="text-medium-emphasis"><bdi>{{ host }}:{{ node.port }}</bdi><template v-if="!batch"> → {{ t('topo.autoRelay') }} → <bdi>{{ selected?.label }}</bdi></template></div>
              </div>
              <div class="d-flex flex-wrap ga-2">
                <v-btn variant="tonal" prepend-icon="mdi-qrcode" aria-haspopup="dialog" @click="qrIndex=i">{{ t('topo.nodeQr') }}</v-btn>
                <v-btn color="primary" variant="tonal" :prepend-icon="copied===node.link ? 'mdi-check' : 'mdi-content-copy'" @click="copy(node.link)">
                  {{ t(copied===node.link ? 'topo.autoCopied' : 'topo.autoCopy') }}
                </v-btn>
              </div>
            </div>
          </div>
          <v-textarea v-if="manual" :label="t('proxyMonitor.nodeLink')" :model-value="manual" readonly rows="3" dir="ltr" hide-details />
          <EntryQr v-if="qrIndex!==null" :start="qrIndex" :items="links" @close="qrIndex=null" />
        </template>
        <template v-else-if="!blocked && !loading">
          <template v-if="batch">
            <div class="text-body-2">{{ t('topo.batchHost',{host,count:free}) }}</div>
            <template v-if="!preview.length">
              <div class="address">
                <v-text-field v-model="label" :label="t('topo.batchLabel')" maxlength="100" :disabled="probing" hide-details />
                <v-text-field v-model.number="startPort" type="number" min="1024" max="65535" :label="t('topo.startPort')" :disabled="probing" hide-details />
              </div>
              <div class="text-body-2">{{ t('topo.batchExample') }}　<bdi>🇰🇷-韩国-001-{{ label }}</bdi></div>
              <IpCheckTarget v-model="ipTarget" :disabled="probing || busy"/>
              <v-textarea v-model="raw" :label="t('topo.batchInput')" :hint="t('topo.batchFormat')" persistent-hint
                autocomplete="off" spellcheck="false" :disabled="probing" dir="ltr" rows="5" @input="onInput" />
              <div class="d-flex align-center ga-3 flex-wrap">
                <input ref="file" type="file" accept=".txt,text/plain" hidden :disabled="probing" @change="readFile">
                <v-btn variant="outlined" size="small" :disabled="probing" @click="file?.click()">{{ t('topo.batchFile') }}</v-btn>
                <v-switch v-model="automatic" :label="t('topo.autoProbe')" density="compact" hide-details color="primary" :disabled="probing" />
              </div>
              <span class="text-body-2 text-medium-emphasis">{{ t('topo.batchHint') }}</span>
            </template>
            <template v-else>
              <div class="batch-summary" aria-live="polite">
                <div v-for="s in stats" :key="s.key">
                  <strong>{{ s.value }}</strong><span>{{ t('topo.'+s.key) }}</span>
                </div>
              </div>
              <div class="d-flex align-center flex-wrap ga-2">
                <v-text-field v-model="search" class="batch-search" variant="outlined" prepend-inner-icon="mdi-magnify" :label="t('topo.findRow')" hide-details density="compact" clearable />
                <v-select v-model="filter" class="batch-filter" variant="outlined" :items="filters" :label="t('topo.filterRows')" hide-details density="compact" />
              </div>
              <fieldset class="batch-actions" :disabled="busy || probing">
                <v-btn size="small" variant="tonal" @click="selectRows(true)">{{ t('topo.checkVisible') }}</v-btn>
                <v-btn size="small" variant="text" @click="selectRows(false)">{{ t('topo.uncheckVisible') }}</v-btn>
                <v-btn size="small" variant="tonal" color="primary" :disabled="!duplicates" @click="selectDistinct">{{ t('topo.bestPerIp') }}</v-btn>
                <v-btn size="small" variant="tonal" :disabled="!ready.length" @click="renaming=!renaming">{{ t('topo.nameBatch') }}</v-btn>
              </fieldset>
              <div v-if="renaming" class="d-flex flex-wrap ga-2 align-center">
                <v-text-field v-model="prefix" class="batch-search" :label="t('topo.prefix')" placeholder="Live" maxlength="80" hide-details density="compact" />
                <v-text-field v-model.number="startIndex" class="batch-filter" :label="t('topo.startIndex')" min="1" max="999999" type="number" hide-details density="compact" />
                <v-btn :disabled="busy || probing || !canNumber" size="small" variant="tonal" color="primary" @click="numberSelected(preview,prefix,startIndex)">{{ t('topo.applySelected',{count:ready.length}) }}</v-btn>
                <v-btn size="small" variant="text" :disabled="busy || probing" @click="resetNames">{{ t('topo.resetNames') }}</v-btn>
              </div>
              <v-alert v-if="duplicates" density="compact" variant="tonal" type="info">{{ t('topo.dupExitHelp') }}</v-alert>
              <v-alert v-if="ready.length>free || invalid.size" type="warning" variant="tonal" density="compact">{{ t(ready.length>free ? 'topo.batchLimit' : 'topo.remarkInvalid') }}</v-alert>
              <div>
                <div v-for="item of filtered" :key="item.line" class="batch-row" :class="{muted:item.row && !item.selected}">
                  <div class="d-flex align-center">
                    <v-checkbox-btn v-if="item.row" v-model="item.selected" density="compact" color="primary" :aria-label="t('topo.chooseRow',{line:item.line})" :disabled="busy || probing" />
                    <span class="text-medium-emphasis">#{{ item.line }}</span>
                  </div>
                  <div class="row-data">
                    <v-text-field v-if="item.row" v-model="item.remark" :label="t('topo.nodeRemark')" :placeholder="item.row.tag" persistent-placeholder clearable
                      autocomplete="off" density="compact" variant="outlined" hide-details="auto" class="mb-1" :disabled="busy || probing || !item.selected"
                      :error-messages="item.selected && invalid.has(item.remark?.trim() || item.row.tag) ? t('topo.remarkInvalid') : ''" />
                    <strong v-else class="text-warning">{{ t('topo.'+item.reason) }}</strong>
                    <div class="batch-detail" dir="ltr">
                      {{ item.address }}<template v-if="item.ip"> → {{ item.ip }} · {{ item.country ? flagEmoji(item.country)+' '+regionName(item.country,locale) : t('topo.batchUnknown') }}<template v-if="item.ms!=null"> · <span class="text-no-wrap">{{ item.ms }} ms</span></template></template>
                    </div>
                  </div>
                  <span v-if="item.row" class="text-primary">:{{ item.row.port }}</span>
                  <v-btn v-else-if="retryable(item)" :disabled="busy || probing" size="small" variant="text" @click="check(item.line)">{{ t('topo.checkAgain') }}</v-btn>
                </div>
                <div v-if="!filtered.length" class="text-center text-medium-emphasis py-6">{{ t('topo.noMatches') }}</div>
              </div>
            </template>
            <div v-if="probing" role="status">
              <v-progress-linear :indeterminate="!progress.total" :model-value="progress.done" :max="progress.total||1" rounded />
              <small>{{ t('topo.probeCount',progress) }}</small>
            </div>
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
        <v-btn v-if="probing" color="warning" @click="checkController?.abort()">{{ t('topo.cancelProbe') }}</v-btn>
        <v-btn v-else :disabled="busy" @click="emit('close')">{{ t('actions.close') }}</v-btn>
        <v-btn v-if="remedy" color="primary" variant="flat" :to="remedy.path">{{ t(remedy.title) }}</v-btn>
        <v-btn v-if="created && !link" color="primary" variant="flat" :loading="busy" @click="readLinks">{{t('topo.retryLinks')}}</v-btn>
        <QrCards v-if="created && link && batch" :items="links" />
        <v-btn v-if="created && link && batch" variant="tonal" @click="download">{{ t('topo.batchDownload') }}</v-btn>
        <v-btn v-if="created && link && batch" color="primary" variant="flat" prepend-icon="mdi-content-copy" @click="copy(link)">
          {{ t(copied===link ? 'topo.autoCopied' : batch ? 'topo.batchCopy' : 'topo.autoCopy') }}
        </v-btn>
        <template v-else-if="batch && !created && !blocked">
          <v-btn v-if="!preview.length" color="primary" variant="flat" :loading="probing" :disabled="loading || !raw.trim() || !label.trim()" @click="check()">{{ t('topo.batchPreview') }}</v-btn>
          <template v-else>
            <v-btn :disabled="busy || probing" @click="back">{{ t('topo.batchBack') }}</v-btn>
            <v-btn v-if="retryCount" variant="tonal" :disabled="busy || probing" @click="check('failed')">{{t('topo.retryFailed',{count:retryCount})}}</v-btn>
            <v-btn :loading="probing" :disabled="busy" @click="check()">{{ t('topo.checkAgain') }}</v-btn>
            <v-btn variant="flat" color="primary" :loading="busy" :disabled="probing || !!error || !ready.length || ready.length>free || !!invalid.size" @click="submit">{{ t('topo.batchMake',{count:ready.length}) }}</v-btn>
          </template>
        </template>
        <v-btn v-else-if="!created && !blocked" color="primary" variant="flat" :loading="busy"
          :disabled="loading || !selected || conflict || !!error" @click="submit">{{ t('topo.autoCreate') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import {computed, ref, nextTick, onMounted, onBeforeUnmount} from 'vue'
import {useI18n} from 'vue-i18n'
import {onBeforeRouteLeave} from 'vue-router'
import Data from '@/store/modules/data'
import RandomUtil from '@/plugins/randomUtil'
import IpCheckTarget from './IpCheckTarget.vue'
import EntryQr from './EntryQr.vue'
import QrCards from './QrCards.vue'
import {downloadBlob, fetchBackendObject as api} from '@/utils/backend'
import {copyText} from '@/utils/clipboard'
import {flagEmoji, regionName, type Monitor} from '@/utils/monitor'
import {previewSocks, previewRows, numberSelected, retryable, uniqueExits, type Preview} from '@/utils/socksBatch'
import type {Client} from '@/types/clients'
import {autoBlock, invalidNames, availablePort, type Panel, createEntries, onlineRelays, slots, entryLink, socksChoices, type Wan} from '@/utils/autoVless'

const props = defineProps<{exit: number, batch?: boolean}>()
const emit = defineEmits<{close:[], saved:[]}>()
const {t,locale} = useI18n()
const store = Data()
const busy = ref(false), loading = ref(true), created = ref(false), copied = ref('')
const blocked = ref(''), error = ref(''), tag = ref(''), host = ref('')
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
const automatic=ref(true), startPort=ref(31000),ipTarget=ref('')
const progress=ref({done:0,total:0})
const preview=ref<Preview[]>([]), names=ref<{tag:string}[]>([])
const ready=computed(()=>previewRows(preview.value))
const invalid=computed(()=>invalidNames(ready.value,names.value))
const countOK=computed(()=>preview.value.filter(v=>v.row).length)
const distinct=computed(()=>uniqueExits(preview.value))
const duplicates=computed(()=>countOK.value-distinct.value.size)
const retryCount=computed(()=>preview.value.filter(retryable).length)
const stats=computed(()=>[
  {key:'checkedNodes',value:ready.value.length},
  {key:'readyNodes',value:countOK.value},
  {key:'skippedNodes',value:preview.value.length-countOK.value},
  {key:'distinctIp',value:distinct.value.size},
])
const filters=computed(()=>['allRows','selectedRows','canCreate','notReady','sharedIp'].map(value=>({value,title:t('topo.'+value)})))
const search=ref(''), filter=ref('allRows')
const filtered=computed(()=> {
  const q=search.value?.trim().toLowerCase()||''
  return preview.value.filter(item=>{
    if (filter.value==='selectedRows' && !(item.row && item.selected) ||
        filter.value==='canCreate' && !item.row || filter.value==='notReady' && item.row) return false
    if (filter.value==='sharedIp' && (!item.ip || !preview.value.some(p=>p!==item && p.ip===item.ip))) return false
    return !q || [item.address,item.ip,item.remark,item.row?.tag,item.row?.port,item.country,
      item.country && regionName(item.country,locale.value)].some(v=>String(v??'').toLowerCase().includes(q))
  })
})
const renaming=ref(false), prefix=ref(''), startIndex=ref(1)
const canNumber=computed(()=>!!ready.value.length && !!prefix.value.trim() && Number.isInteger(startIndex.value) && startIndex.value>=1 && startIndex.value<=999999)
function selectRows(on:boolean) {
  for (const item of filtered.value) if (item.row) item.selected=on
}
function selectDistinct() {
  const chosen=distinct.value
  for (const item of preview.value) if (item.row) item.selected=chosen.has(item.line)
  filter.value='allRows'
  search.value=''
}
function resetNames() {
  for (const item of preview.value) if (item.row && item.selected) item.remark=''
}
const qrIndex=ref<number|null>(null), manual=ref('')
const links=ref<{tag:string,port:number,link:string}[]>([])
const link=computed(()=>links.value.map(item=>item.link).join('\n'))
let checkController:AbortController|undefined
onBeforeUnmount(()=>checkController?.abort())
function back() {
  error.value=''
  preview.value=[]
  search.value=''
  filter.value='allRows'
  renaming.value=false
}
async function onInput(event: InputEvent) {
  if (event.inputType!=='insertFromPaste' || !automatic.value) return
  await nextTick()
  if (raw.value.trim() && label.value.trim()) await check()
}
async function readFile() {
  const input = file.value
  const f = input?.files?.[0]
  if (!input || !f) return
  input.value = ''
  error.value = ''
  if (f.size > 65536) { error.value=t('topo.batchSize'); return }
  try { raw.value=await f.text() } catch { error.value=t('topo.autoRead'); return }
  if (automatic.value && label.value.trim()) await check()
}
async function check(retryLine?:number|'failed') {
  if (probing.value || busy.value) return
  error.value=''
  if (!Number.isInteger(startPort.value) || startPort.value<1024 || startPort.value>65535) {
    error.value=t('topo.autoInvalid')
    return
  }
  probing.value=true
  progress.value={done:0,total:0}
  checkController=new AbortController()
  const {signal}=checkController
  try {
    const [db,wan]=await Promise.all([api<Panel>('api/load',{signal}),api<Wan>('api/sdwan',{signal})])
    const rows=await previewSocks(api,raw.value,label.value,db.revision,signal,preview.value,retryLine,{
      snapshot:{db,wan},target:ipTarget.value,startPort:startPort.value,progress:(done,total)=>{progress.value={done,total}},
    })
    signal.throwIfAborted()
    revision=db.revision
    free.value=slots(wan)
    online.value=onlineRelays(wan).length
    split.value=wan.settings.mode==='split'
    names.value=[...db.inbounds??[],...db.outbounds??[],...db.endpoints??[],...db.services??[]]
    for (const item of rows) if (item.row) item.selected??=true
    preview.value=rows
  } catch (err) {
    if (signal.aborted) return
    const code=err instanceof Error ? err.message : ''
    error.value=t('topo.'+(/^(auto|batch)[A-Z][A-Za-z]+$/.test(code) ? code : 'autoRead'))
  } finally { probing.value=false }
}
function download() {
  downloadBlob(new Blob([link.value+'\n'],{type:'text/plain;charset=utf-8'}),'VLESS-'+host.value+'.txt')
}
const selected = computed(() => choices.value.find(x => x.id === exitId.value))
const conflict = computed(() => !tag.value.trim() || !Number.isInteger(port.value) || !port.value ||
  availablePort([...store.inbounds, ...store.endpoints, ...store.services], port.value) !== port.value ||
  !selected.value || invalidNames([{tag:tag.value.trim(), port:port.value, exit:selected.value}],
    [...store.inbounds, ...store.endpoints, ...store.services, ...store.outbounds]).size > 0)
let revision = -1, tlsId = 0
function select(id: number) {
  exitId.value = id
  const base = selected.value ? 'SOCKS5 ' + selected.value.label : ''
  const used = new Set([...store.inbounds,...store.endpoints,...store.services,...store.outbounds].map(i => i.tag))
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
let saved:{id:number,entry:number,tag:string,port:number}[]=[]
async function readLinks(){
  if (!saved.length) return
  busy.value=true
  error.value=''
  try {
    const {clients} = await api<{clients:Client[]}>('api/clients?id='+saved.map(c=>c.id).join(','))
    links.value=saved.map(({id,entry,tag,port})=>{
      const client=clients.find(c=>c.id===id && c.enable && c.inbounds?.includes(entry))
      const uri=client && entryLink(client,tag)
      if (!uri || new URL(uri).host !== host.value + ':' + port || new URL(uri).searchParams.get('security') !== 'tls') throw new Error('autoReview')
      return {tag,port,link:uri}
    })
  } catch { error.value=t('topo.linksFailed') }
  finally {busy.value=false}
}
async function submit() {
  if (busy.value || error.value || probing.value || created.value || invalid.value.size) return
  const rows = props.batch ? ready.value : selected.value && port.value && !conflict.value
    ? [{tag:tag.value.trim(),port:port.value,exit:selected.value}] : []
  if (!rows.length || rows.length>free.value) return
  busy.value=true
  try {
    const made=await createEntries(api,{host:host.value,tlsId,revision},rows,()=>RandomUtil.randomUUID())
    saved=made.map(({id,entry},i)=>({id,entry,tag:rows[i].tag,port:rows[i].port}))
    created.value=true
    raw.value=''
    preview.value=[]
    await readLinks()
  } catch (err) {
    const code=err instanceof Error ? err.message : ''
    error.value=t('topo.'+(/^(auto|batch)[A-Z][A-Za-z]+$/.test(code) ? code : 'autoReview'))
  } finally {
    try { await store.loadData() } catch { error.value=t('topo.autoRead') }
    busy.value = false
    emit('saved')
  }
}
async function copy(value:string) {
  manual.value=error.value=''
  try { await copyText(value); copied.value=value }
  catch { manual.value=value; error.value=t('topo.autoManual') }
}
</script>

<style scoped>
.auto-vless .v-card-text {
  display:grid;
  grid-template-columns:minmax(0,1fr);
  grid-auto-rows:max-content;
  align-content:start;
  gap:14px;
}
.batch-row :deep(input::placeholder) { opacity:1; color:rgba(var(--v-theme-on-surface),.65); }
.batch-summary { display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:8px; }
.batch-summary div { border-radius:12px; background:rgba(var(--v-theme-on-surface),.045); display:grid; padding:10px 14px; }
.batch-summary div:first-child { background:rgba(var(--v-theme-primary),.1); color:rgb(var(--v-theme-primary)); }
.batch-summary strong { font-size:1.4rem; font-variant-numeric:tabular-nums; }
.batch-summary span { font-size:.79rem; }
.batch-search { flex:1 1 220px; }
.batch-filter { flex:1 0 126px; max-width:174px; }
.batch-actions { display:flex; flex-wrap:wrap; gap:6px; border:0; min-inline-size:0; padding:0; margin:0; }
.batch-row,.result-row { display:flex; align-items:center; gap:12px; font-size:.875rem; padding:12px 0; border-bottom:1px solid rgba(var(--v-theme-on-surface),.12); }
.row-data { min-width:0; flex:1 1 185px; overflow-wrap:anywhere; }
.result-row { justify-content:space-between; flex-wrap:wrap; }
.batch-detail { font-size:.8rem; color:rgba(var(--v-theme-on-surface),.72); font-variant-numeric:tabular-nums; }
.batch-row.muted .batch-detail { opacity:.7; }
.address { display:grid; grid-template-columns:minmax(0,1fr) 135px; gap:12px; }
.route { padding:12px 14px; border-radius:10px; background:rgba(var(--v-theme-primary),.065); font-size:.875rem; line-height:1.65; overflow-wrap:anywhere; }
.route div:first-child { font-weight:600; margin-bottom:4px; }
@media (max-width:540px) {
  .address { grid-template-columns:minmax(0,1fr); }
  .batch-summary { grid-template-columns:repeat(2,minmax(0,1fr)); }
  .batch-summary div { display:flex; align-items:center; gap:8px; padding:6px 10px; }
  .batch-filter { max-width:none; }
  .batch-row { gap:6px; flex-wrap:wrap; }
  .batch-row .row-data { flex-basis:100%; order:3; }
  .batch-row > :last-child { margin-inline-start:auto; }
}
</style>
