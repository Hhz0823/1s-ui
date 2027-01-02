<script setup lang="ts">
import { defineAsyncComponent } from 'vue'
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute,useRouter } from 'vue-router'
import CoreAudit, { type Audit } from '@/components/network/CoreAudit.vue'
import {remoteTuner} from '@/utils/tuning'
import type {CFEntry} from '@/utils/cloudflare'
import { useI18n } from 'vue-i18n'
import Data from '@/store/modules/data'
import type { AgentNode } from '@/types/agents'
import { fetchBackendObject } from '@/utils/backend'

const CloudflareProxy = defineAsyncComponent(() => import('@/components/network/CloudflareProxy.vue'))
const OneCore = defineAsyncComponent(() => import('@/components/network/OneCore.vue'))
const Tsubasa = defineAsyncComponent(() => import('@/components/network/Tsubasa.vue'))
const HostTuning = defineAsyncComponent(() => import('@/components/network/HostTuning.vue'))


type Policy = { web_rps:number, udp_ports:number[] | null, per_source:number, total:number }
type Guard = { policy:Policy, revision:number, blocked:number, nft:boolean, udp_error?:string, preview?:string }
type EdgeProbe={id:number,state:string,samples?:{ip:string,ms:number,hits:number,colo?:string}[]}
type Result = {target:string, ip:string, ms:number, at:number, candidates:number,reason?:string,probes?:EdgeProbe[]}
type Edge = {
  options:{lan:boolean,targets:string[]|null,mainland?:boolean,probes?:number[]}, lan_error?:string, listening:number,
  peers:{address:string,seen:number}[] | null, results:Result[] | null, testing:boolean
}
type Listener = {address:string, port:number, protocol:string, tag?:string, process?:string, evidence:string}
type Server = {id:number,name:string,available:boolean}
type Reply = {server:Server, guard?:Guard, rows?:Listener[], error?:string}
type Operation = 'inventory' | 'status' | 'preview' | 'apply'
const { t } = useI18n()
const tr = (key:string) => t('networkCenter.'+key)
const mode = computed(()=>Data().controllerMode)
const route=useRoute(),router=useRouter()
const entries=ref<CFEntry[]>([])
const extended=computed(()=>entries.value.length>0)
const writable=computed(()=>mode.value.profile!=='monitor')
const audit=ref<Audit>()
const checking=ref(false)
const hasXray=ref(false),onecore=ref(false)
const showCore=computed(()=>onecore.value && writable.value)
const tabs = computed(()=>[
  ...(extended.value?[{key:'cores',icon:'mdi-chip'}]:[]),
  ...(showCore.value?[{key:'onecore',icon:'mdi-vector-polyline'}]:[]),
  ...(extended.value?[{key:'cloudflare',icon:'mdi-cloud-outline'}]:[]),
  {key:'edge',icon:'mdi-access-point-network'},
  ...(writable.value?[{key:'tsubasa',icon:'mdi-send'}]:[]),
  {key:'tuning',icon:'mdi-tune-variant'},
  {key:'protection',icon:'mdi-shield-outline'},{key:'discovery',icon:'mdi-lan'},{key:'inventory',icon:'mdi-magnify'},
])
const tab=computed(()=>tabs.value.find(b=>b.key===route.query.tab)?.key??tabs.value[0].key)
function selectTab(key:string){void router.replace({query:{tab:key}})}
const mainland=ref(false),probes=ref<number[]>([])
const tick=ref(0)
const loading = ref(false), busy = ref(false), error = ref(''), note = ref('')
const edge = ref<Edge>(), local = ref<Guard>()
const lan = ref(false), domains = ref<string[]>([]), configured = ref<string[]>([])
const focusedTarget = computed(()=>{
  const entry=entries.value.find(e=>e.id && String(e.id)===route.query.entry)
  return entry ? entry.domain+':'+entry.port : ''
})
const targets = computed(()=>{
  const all=new Set([...configured.value,...domains.value])
  return all.has(focusedTarget.value)?[focusedTarget.value,...[...all].filter(t=>t!==focusedTarget.value)]:[...all]
})
const domainsChanged = computed(()=> {
  const saved=edge.value?.options.targets??[]
  const oldProbes=edge.value?.options.probes??[]
  return (domains.value.length>0 && (Boolean(edge.value?.options.mainland)!==mainland.value || (mainland.value&&(oldProbes.length!==probes.value.length||oldProbes.some(p=>!probes.value.includes(p)))))) ||
    saved.length!==domains.value.length || saved.some(key=>!domains.value.includes(key))
})
const results = computed(()=>new Map(edge.value?.results?.map(r=>[r.target,r]) ?? []))
const now = ref(Date.now())
const fresh = (r?:Result) => r && now.value/1000 - r.at < 300
const time = (at?:number) => at ? new Date(at*1000).toLocaleTimeString() : '—'
const controller = new AbortController()
const api = <T,>(path:string, data?:unknown) => fetchBackendObject<T>('api/network-center'+path,{
  signal:controller.signal, ...(data ? {method:'POST',body:JSON.stringify(data)}:{})
})
const agents = ref<AgentNode[]>([])
const capable=(feature:string):Server[]=>[
  {id:0,name:tr('local'),available:true},
  ...agents.value.map(a=>({id:a.id,name:a.name,available:!!(a.online && a.managed && a.ws_secure!==false && a.report.panel?.capabilities?.includes(feature))})),
]
const servers=computed(()=>capable('network.guard.v1'))
const tuners=computed(()=>[{id:0,name:tr('local'),available:true},...agents.value.map(remoteTuner)])
const locations=computed(()=>capable('network.edge.v1'))
const showUnavailable=ref(false)
const unavailableCount=computed(()=>locations.value.filter(s=>!s.available&&!probes.value.includes(s.id)).length)
const visibleProbes=computed(()=>locations.value.filter(s=>s.available||showUnavailable.value||probes.value.includes(s.id)))
const probeTitle=(id:number)=>locations.value.find(s=>s.id===id)?.name??'#'+id
const invalidProbe=computed(()=>mainland.value&&domains.value.length>0&&(!probes.value.length ||probes.value.some(id=>!locations.value.some(s=>s.id===id&&s.available))))
const selected = ref([0])
const chosen = computed(()=>servers.value.filter(s=>s.available && selected.value.includes(s.id)))
const form = reactive({cc:false, udp:false, rps:30, ports:'', perIP:1000, total:10000})
const portList = computed(()=>form.ports.trim() ? form.ports.trim().split(/[\s,，]+/).map(Number) : [])
const proposal = computed<Policy>(()=>({
  web_rps:form.cc?form.rps:0, udp_ports:form.udp?portList.value:[],
  per_source:form.udp?form.perIP:0,total:form.udp?form.total:0,
}))
const valid = computed(()=>
  (!form.cc || (Number.isInteger(form.rps) && form.rps>=1 && form.rps<=10000)) &&
  (!form.udp || (portList.value.length>0 && portList.value.length<=64 &&
   portList.value.every(p=>Number.isInteger(p)&&p>0&&p<=65535) &&
   Number.isInteger(form.perIP) && Number.isInteger(form.total) && form.perIP>=1 && form.total>=form.perIP && form.total<=10000000)))
const describe = (p:Policy) => 'CC '+(p.web_rps ? p.web_rps+' req/s' : tr('off'))+'  ·  UDP '+
  (p.udp_ports?.length ? p.udp_ports.join(', ')+' · '+p.per_source+' / '+p.total+' pps' : tr('off'))
const replies = ref<Reply[]>([])
const operation = ref<Operation>()
const canApply = computed(()=>operation.value==='preview' && replies.value.length===chosen.value.length &&
  replies.value.every(r=>r.guard && !r.error))
function reset() {replies.value=[];operation.value=undefined;note.value=''}
watch([form,selected,tab],reset,{deep:true})
function fill(p:Policy) {
  form.cc=!!p.web_rps; form.rps=p.web_rps||30
  form.udp=!!p.udp_ports?.length;form.ports=p.udp_ports?.join(', ')??''
  form.perIP=p.per_source||1000;form.total=p.total||10000
}
async function checkCores(){
  if(checking.value)return
  checking.value=true
  try{audit.value=await api<Audit>('/cores');hasXray.value=audit.value.xray.available}
  catch(e){error.value=String(e)}
  finally{checking.value=false}
}
async function originCreated(){
  try{
    const data=await api<{configured:string[],cloudflare:CFEntry[]}>('')
    entries.value=data.cloudflare
    configured.value=data.configured??[]
    audit.value=undefined
    await Data().loadData()
  }catch(e){error.value=String(e)}
}
watch(tab, value=>{
  if(value==='cores'&&!audit.value&&!loading.value) void checkCores()
  error.value=''
})
async function load(){
  loading.value=true;error.value='';reset()
  try{
    const data=await api<{guard:Guard,edge:Edge,configured:string[],cloudflare?:CFEntry[],onecore?:boolean}>('')
    entries.value=data.cloudflare??[]
    onecore.value=data.onecore===true
    audit.value=undefined
    tick.value++
    agents.value=[]
    if(tab.value==='cores')void checkCores()
    if(extended.value) {
      const status=await fetchBackendObject<any>('api/status?r=xry',{signal:controller.signal}).catch(()=>null)
      hasXray.value=!!(status?.xry?.binary_available&&!status.xry.disabled)
    }
    local.value=data.guard;edge.value=data.edge
    configured.value=data.configured??[]
    lan.value=data.edge.options.lan
    domains.value=[...(data.edge.options.targets??[])]
    mainland.value=!!data.edge.options.mainland
    probes.value=[...(data.edge.options.probes??[])]
    fill(data.guard.policy)
    if(mode.value.can_control) agents.value=await fetchBackendObject<AgentNode[]>('api/agents',{signal:controller.signal})??[]
    selected.value=[0]
  } catch(e){error.value=String(e)}
  finally{loading.value=false}
}
let polling=false
async function poll(){
  if(document.hidden || polling || busy.value || loading.value || !edge.value)return
  now.value=Date.now()
  if(!edge.value.options.lan && !edge.value.options.targets?.length)return
  polling=true
  const before=edge.value
  try{
    const data=await api<Edge>('/live')
    if(before===edge.value && !busy.value)edge.value=data
  }catch(e){error.value=String(e)}
  finally{polling=false}
}
async function updateEdge(action:'save'|'test'){
  if(!edge.value)return
  busy.value=true;error.value='';note.value=''
  try{
    const options=tab.value==='discovery'?{...edge.value.options,lan:lan.value}:{...edge.value.options,targets:domains.value,
      ...(extended.value?{mainland:mainland.value,probes:mainland.value?probes.value:[]}: {})}
    edge.value=await api<Edge>('/edge',{action,options})
    if(action==='save'){
      note.value=tr('applied')
      if(tab.value==='edge'){
        mainland.value=!!edge.value.options.mainland
        probes.value=[...(edge.value.options.probes??[])]
      }
    }
  }catch(e){error.value=String(e)}
  finally{busy.value=false}
}
async function run(action:Operation){
  if(busy.value || !chosen.value.length || action==='apply' && !canApply.value)return
  const prev=new Map(replies.value.map(r=>[r.server.id,r.guard?.revision]))
  const policy=proposal.value
  busy.value=true;error.value='';replies.value=[];operation.value=action
  try{
    for(const server of chosen.value) {
      if(controller.signal.aborted)break
      const target=server.id
      try{
        if(action==='inventory'){
          const rows=await api<Listener[]>('/node',{target,action})
          replies.value.push({server,rows})
        }else{
          const guard=await api<Guard>('/node',{target,action,policy,revision:prev.get(target)})
          if(target===0)local.value=guard
          replies.value.push({server,guard})
        }
      }catch(e){replies.value.push({server,error:String(e)})}
    }
  }finally{busy.value=false}
}
let timer:number
onMounted(()=>{void load();timer=window.setInterval(poll,5000)})
onBeforeUnmount(()=>{controller.abort();window.clearInterval(timer)})
</script>

<template>
  <section class="network-center" :class="{extended,withCore:showCore,withTsubasa:writable}">
    <header class="page-heading heading">
      <h1><v-icon icon="mdi-shield-check-outline" class="heading-icon"/>{{ tr('title') }}</h1>
      <v-btn variant="outlined" prepend-icon="mdi-refresh" :loading="loading" :disabled="busy||checking" @click="load">{{ tr('refresh') }}</v-btn>
    </header>
    <v-alert v-if="error" type="error" variant="tonal" role="alert">{{ error }}</v-alert>
    <v-progress-linear v-if="loading" indeterminate />
    <template v-if="local && edge">
      <nav class="summary" :aria-label="tr('overview')">
        <button v-for="item in tabs" :key="item.key" :disabled="busy || loading" type="button" :aria-pressed="tab===item.key" @click="selectTab(item.key)">
          <v-icon :icon="item.icon" size="18"/> {{item.key==='tsubasa'?'Tsubasa':tr(item.key)}}
        </button>
      </nav>
      <v-progress-linear v-if="checking&&tab==='cores'" indeterminate/>
      <CoreAudit v-if="tab==='cores'&&audit" :audit="audit"/>
      <OneCore v-else-if="tab==='onecore'" :refresh="tick" @busy="busy=$event"/>
      <Tsubasa v-else-if="tab==='tsubasa'" :refresh="tick" @busy="busy=$event"/>
      <CloudflareProxy v-else-if="tab==='cloudflare'" :entries="entries" :can-create="writable" :xray="hasXray" :key="tick" @busy="busy=$event" @created="originCreated"/>
      <HostTuning v-else-if="tab==='tuning'" :servers="tuners" batch :can-write="writable" :key="tick" @busy="busy=$event"/>
      <section v-else-if="tab==='discovery'" class="box">
        <h2>{{ tr('discovery') }}</h2>
        <p>{{ tr('lanHint') }}</p>
        <div class="line">
          <v-switch v-model="lan" :label="tr('lanToggle')" :disabled="busy" hide-details />
          <v-btn color="primary" :loading="busy" :disabled="lan===edge.options.lan" @click="updateEdge('save')">{{ tr('save') }}</v-btn>
        </div>
        <template v-if="edge.options.lan">
          <p v-if="edge.lan_error" class="bad">{{ edge.lan_error }}</p>
          <p>{{ tr('interfaces') }} · {{edge.listening}}</p>
          <div v-if="!edge.peers?.length" class="empty"><v-icon icon="mdi-lan" size="32"/>{{ tr('lanEmpty') }}</div>
          <div v-for="peer in edge.peers" :key="peer.address" class="line peer">
            <bdi>{{ peer.address }}</bdi>
            <span>{{ tr('seen') }} {{ time(peer.seen) }}</span>
            <v-btn v-if="mode.enabled" color="primary" variant="tonal" :to="{path:'/agents',query:{join:'server',lan:peer.address}}">{{ tr('pair') }}</v-btn>
          </div>
        </template>
        <p class="foot">{{ tr('lanTrust') }}</p>
      </section>

      <section v-else-if="tab==='edge'" class="box edge-panel">
        <div class="nc-line">
          <div><h2>{{tr('cfTitle')}}</h2><p>{{tr('cfMax')}}</p></div>
          <div v-if="extended" class="nc-options">
            <button type="button" :disabled="busy" :aria-pressed="!mainland" @click="mainland=false">{{tr('panelProbe')}}</button>
            <button type="button" :disabled="busy" :aria-pressed="mainland" @click="mainland=true">{{tr('mainland')}}</button>
          </div>
        </div>
        <p>{{tr(mainland?'mainlandHint':'cfHint')}}</p>
        <div v-if="mainland" class="targets">
          <label v-for="s in visibleProbes" :key="s.id" :class="{unavailable:!s.available}">
            <input v-model="probes" :value="s.id" type="checkbox" :disabled="busy||(!probes.includes(s.id)&&(!s.available||probes.length>=3))"/>
            {{ s.name }} <small v-if="!s.available">{{tr('unavailable')}}</small>
          </label>
          <button v-if="unavailableCount" type="button" class="link" :aria-expanded="showUnavailable" @click="showUnavailable=!showUnavailable">{{tr('unavailable')}} · {{unavailableCount}} <v-icon :icon="showUnavailable?'mdi-chevron-up':'mdi-chevron-down'" size="17"/></button>
          <button v-for="id in probes.filter(id=>!locations.some(s=>s.id===id))" :key="'remove'+id" class="link" @click="probes=probes.filter(x=>x!==id)">#{{id}} ×</button>
        </div>
        <p v-if="invalidProbe" role="alert" class="warn">{{tr('chooseProbes')}}</p>
        <div v-if="!targets.length" class="empty">
          <v-icon icon="mdi-cloud-outline" size="36"/>{{tr('cfEmpty')}}
          <v-btn v-if="extended&&writable" variant="tonal" color="primary" to="/network-center?tab=cloudflare&amp;entry=new">{{tr('createOrigin')}}</v-btn>
        </div>
        <div v-if="domainsChanged" class="nc-warning">{{tr('unsaved')}}</div>
        <div v-for="target in targets" :key="target" class="edge-entry" :class="{focused:target===focusedTarget}">
          <div class="domain">
            <v-checkbox v-model="domains" :value="target" :label="target" :disabled="busy || (!domains.includes(target) && domains.length>=8)" hide-details />
            <span v-if="!configured.includes(target)" class="bad">{{ tr('cfExpired') }}</span>
            <template v-else-if="results.has(target)">
              <bdi :class="results.get(target)?.ip && fresh(results.get(target)) ? 'ok':'warn'">{{ !fresh(results.get(target)) ? tr('stale') : results.get(target)?.ip || tr('cfFallback') }}</bdi>
              <span>{{tr('cfCount')}} {{results.get(target)?.candidates}} · {{results.get(target)?.ms || '—'}} ms · {{time(results.get(target)?.at)}}</span>
            </template>
            <span v-else>{{tr(!domains.includes(target)?'edgeOff':edge.testing?'cfBusy':'cfWaiting')}}</span>
          </div>
          <p class="warn" v-if="results.get(target)?.reason">{{tr('probe.'+results.get(target)?.reason)}}</p>
          <div v-for="probe in results.get(target)?.probes" :key="probe.id" class="probe-row">
            <strong>{{probeTitle(probe.id)}}</strong>
            <span v-if="probe.state!=='ok'" class="warn">{{tr('probe.'+probe.state)}}</span>
            <template v-else>
              <span v-for="sample in probe.samples" :key="sample.ip" :class="{winner:results.get(target)?.ip===sample.ip&&sample.ms>0&&fresh(results.get(target))}">
                <bdi>{{sample.ip}}</bdi> · {{sample.colo||'—'}} · {{sample.hits}}/3 · {{sample.ms||'—'}} ms
              </span>
            </template>
          </div>
        </div>
        <div class="actions">
          <v-btn variant="outlined" :loading="edge.testing" :disabled="busy || domainsChanged || !edge.options.targets?.length" @click="updateEdge('test')">{{tr('cfTest')}}</v-btn>
          <v-btn color="primary" :loading="busy" :disabled="!domainsChanged||invalidProbe" @click="updateEdge('save')">{{ tr('save') }}</v-btn>
        </div>
        <p class="nc-foot">{{tr('cfResultHint')}}</p>
      </section>

      <template v-else-if="tab==='protection'||tab==='inventory'">
        <section class="box">
          <h2>{{tr('targets')}}</h2>
          <div class="targets">
            <label v-for="s in servers" :key="s.id" :title="s.available?s.name:tr('unsupported')" :class="{unavailable:!s.available}">
              <input v-model="selected" type="checkbox" :value="s.id" :disabled="busy||!s.available">{{s.name}}
            </label>
            <button v-if="servers.length>1" class="link" :disabled="busy" @click="selected=servers.filter(s=>s.available).map(s=>s.id)">{{tr('all')}}</button>
          </div>
          <p v-if="servers.length>1">{{ tr('secure') }}</p>
        </section>
        <template v-if="tab==='protection'">
          <div class="split">
            <section class="box">
              <div class="line"><h2>{{tr('ccTitle')}}</h2><v-switch v-model="form.cc" :disabled="busy" hide-details :aria-label="tr('ccTitle')"/></div>
              <p>{{tr('ccHint')}}</p>
              <v-text-field v-if="form.cc" v-model.number="form.rps" type="number" :label="tr('ccRate')" :disabled="busy" min="1" max="10000" hide-details />
              <p class="foot">{{tr('blocked')}} · {{ local.blocked }}</p>
            </section>
            <section class="box">
              <div class="line"><h2>{{tr('udpTitle')}}</h2><v-switch v-model="form.udp" :disabled="busy" hide-details :aria-label="tr('udpTitle')"/></div>
              <p>{{tr('udpHint')}}</p>
              <template v-if="form.udp">
                <v-text-field v-model="form.ports" :disabled="busy" :label="tr('ports')" placeholder="443, 8443" hide-details />
                <div class="split">
                  <v-text-field v-model.number="form.perIP" type="number" min="1" :label="tr('perIP')" :disabled="busy" hide-details />
                  <v-text-field v-model.number="form.total" type="number" min="1" :label="tr('total')" :disabled="busy" hide-details />
                </div>
              </template>
              <p v-if="selected.includes(0) && (local.udp_error || (form.udp && !local.nft))" class="warn">{{local.udp_error || tr('missing')}}</p>
            </section>
          </div>
          <section class="box">
            <h2>{{tr('proposed')}}</h2>
            <p>{{tr('guardHint')}}</p>
            <bdi v-if="valid">{{describe(proposal)}}</bdi>
            <p v-else class="bad">{{tr('invalid')}}</p>
            <div class="actions">
              <v-btn variant="text" :disabled="!chosen.length||busy" @click="run('status')">{{tr('read')}}</v-btn>
              <v-btn variant="outlined" :disabled="!chosen.length||!valid||busy" @click="run('preview')">{{tr('preview')}}</v-btn>
              <v-btn color="primary" :disabled="!canApply||busy" @click="run('apply')">{{tr('apply')}}</v-btn>
            </div>
          </section>
        </template>
        <section v-else class="box">
          <h2>SOCKS5 · {{tr('inventory')}}</h2>
          <p>{{tr('scanHint')}}</p>
          <div class="actions"><v-btn color="primary" prepend-icon="mdi-magnify" :disabled="busy || !chosen.length" @click="run('inventory')">{{tr('scan')}}</v-btn></div>
        </section>
        <v-progress-linear v-if="busy" indeterminate />
        <section v-for="row in replies" :key="row.server.id" class="box">
          <div class="line">
            <h2>{{row.server.name}}</h2>
            <span v-if="!row.error && operation==='preview'" class="ok">{{tr('verified')}}</span>
            <span v-if="!row.error && operation==='apply'" class="ok">{{tr('applied')}}</span>
          </div>
          <p v-if="row.error" class="bad">{{row.error}}</p>
          <template v-else-if="row.guard">
            <p>{{tr(operation==='preview'?'before':'current')}} · {{describe(row.guard.policy)}}</p>
            <p v-if="row.guard.udp_error" class="warn">{{row.guard.udp_error}}</p>
            <details v-if="row.guard.preview"><summary>{{tr('rules')}}</summary><pre>{{row.guard.preview}}</pre></details>
          </template>
          <div v-else-if="row.rows?.length" class="scroll">
            <table>
              <thead><tr><th v-for="key in ['listener','protocol','process','evidence']" :key="key">{{tr(key)}}</th></tr></thead>
              <tbody><tr v-for="(r,i) in row.rows" :key="i">
                <td><bdi>{{r.address?.includes(':')?'['+r.address+']':r.address||'*'}}:{{r.port}}</bdi></td>
                <td>{{r.protocol==='proxy'?tr('proxy'):r.protocol.toUpperCase()}}</td>
                <td>{{[r.process,r.tag].filter(Boolean).join(' · ') || '—'}}</td>
                <td :class="{warn:r.evidence==='possible'}">{{tr(r.evidence)}}</td>
              </tr></tbody>
            </table>
          </div>
          <p v-else>{{ tr('empty') }}</p>
        </section>
      </template>
      <p v-if="note" class="ok" role="status">{{note}}</p>
    </template>
  </section>
</template>

<style scoped>
.network-center { display:grid;grid-template-columns:minmax(0,1fr);gap:18px;color:var(--ui-label);font-variant-numeric:tabular-nums }
h1,h2,p {margin:0}
h2 {font-size:1.06rem;font-weight:600}
.line,.actions,.targets,.domain {display:flex;align-items:center;gap:12px;flex-wrap:wrap}
.heading {flex-wrap:wrap}
.line,.domain {justify-content:space-between}
.actions {justify-content:flex-end}
.line .v-switch {flex:0 1 auto}
.box,.summary {background:var(--ui-surface);border-radius:var(--app-surface-radius,14px);border:1px solid var(--ui-separator);min-width:0}
.box {padding:clamp(16px,2vw,26px);display:flex;flex-direction:column;gap:16px;overflow-wrap:anywhere}
.split {display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px}
.summary {display:grid;grid-template-columns:repeat(4,minmax(0,1fr));padding:5px;gap:4px}
.summary button,.link {appearance:none;background:transparent;color:inherit;border:0;font:inherit}
.extended .summary{grid-template-columns:repeat(7,minmax(0,1fr))}
.withTsubasa .summary{grid-template-columns:repeat(5,minmax(0,1fr))}
.extended.withTsubasa .summary{grid-template-columns:repeat(8,minmax(0,1fr))}
.extended.withCore .summary{grid-template-columns:repeat(9,minmax(0,1fr))}
@media(max-width:1280px){.extended.withTsubasa .summary{grid-template-columns:repeat(4,minmax(0,1fr))}.extended.withCore .summary{grid-template-columns:repeat(3,minmax(0,1fr))}}
.summary button {display:flex;align-items:center;justify-content:center;gap:7px;font-size:.88rem;font-weight:530;color:var(--ui-secondary);padding:12px 7px;min-width:0;border-radius:10px;cursor:pointer;line-height:1.4;transition:background-color var(--ui-duration) var(--ui-ease);overflow-wrap:anywhere}
.summary button::before,.link::before {content:none}
.summary button[aria-pressed=true] {background:rgba(var(--v-theme-primary),.105);color:var(--ui-link);font-weight:620}
.summary button:focus-visible,.link:focus-visible {outline:2px solid var(--ui-link);outline-offset:-2px}
.summary button:not([aria-pressed=true]):hover {background:var(--ui-control)}
.probe-row,.probe-row span{display:flex;align-items:center;gap:7px;flex-wrap:wrap}
.probe-row{padding-block:6px;color:var(--ui-secondary);font-size:.8rem}
.probe-row span{font-variant-numeric:tabular-nums;background:var(--ui-control);padding:7px 10px;border-radius:8px;overflow-wrap:anywhere}
.probe-row .winner{background:rgba(var(--v-theme-success),.09);color:rgb(var(--v-theme-success))}
.edge-entry{min-width:0}
.edge-entry.focused{border-inline-start:3px solid var(--ui-link);padding-inline-start:12px}
.domain :deep(.v-label){overflow-wrap:anywhere;white-space:normal}
.domain :deep(.v-input__control){min-width:0}
@media(max-width:1240px){.summary button{flex-direction:column;padding:10px 4px;font-size:.81rem}}
@media(max-width:880px){.extended .summary{grid-template-columns:repeat(12,minmax(0,1fr))}.extended .summary button{grid-column:span 3}.extended .summary button:nth-child(n+5){grid-column:span 4}}
p,.domain span,.peer span {color:var(--ui-secondary);font-size:.9rem;line-height:1.65}
.peer,.domain,.foot {border-top:1px solid var(--ui-separator);padding-top:12px}
.domain .v-checkbox {min-width:0;flex:1 1 220px}
.targets label {max-width:100%;min-width:0;overflow-wrap:anywhere;display:flex;align-items:center;gap:8px;padding:8px 12px;background:var(--ui-control);border-radius:10px;cursor:pointer;font-size:.9rem}
.targets input {flex-shrink:0;accent-color:var(--ui-accent);width:16px;height:16px}
.link,summary {color:var(--ui-link);cursor:pointer}
.unavailable {opacity:.55}
bdi,pre {direction:ltr;font-family:ui-monospace,monospace;font-size:.88rem}
pre {padding:12px;margin:10px 0;background:var(--ui-control);border-radius:10px;overflow:auto}
.scroll {overflow:auto}
table {width:100%;border-collapse:collapse;text-align:start;font-size:.875rem}
th,td {text-align:start;border-bottom:1px solid var(--ui-separator);padding:10px 12px;white-space:nowrap}
th {color:var(--ui-secondary);font-weight:500}
.empty {display:grid;justify-items:center;gap:10px;padding:32px 0;color:var(--ui-secondary)}
.ok {color:rgb(var(--v-theme-success))}
.bad {color:rgb(var(--v-theme-error))}
.warn {color:rgb(var(--v-theme-warning))}
@media(max-width:880px){.network-center.withTsubasa .summary button:nth-child(n){grid-column:auto;flex-direction:column;gap:4px}
.network-center.withTsubasa:not(.extended) .summary{grid-template-columns:repeat(3,minmax(0,1fr))}}
@media(max-width:760px) {
 .network-center {gap:12px}
 .split {grid-template-columns:minmax(0,1fr)}
 .network-center .summary,
 .network-center.extended .summary,
 .network-center.withTsubasa .summary,
 .network-center.withTsubasa:not(.extended) .summary,
 .network-center.extended.withTsubasa .summary,
 .network-center.extended.withCore .summary {grid-template-columns:repeat(2,minmax(0,1fr))}
 .network-center.extended .summary button,
 .network-center.extended .summary button:nth-child(n+5) {grid-column:auto}
 .summary button {padding:12px;gap:4px}
 .extended .summary button{font-size:.76rem;padding:8px 2px}
 .domain{gap:5px}.domain .v-checkbox{flex-basis:100%}
 .actions {gap:6px}
 .actions .v-btn {flex-grow:1;max-width:100%;min-height:38px;height:auto}
 .actions :deep(.v-btn__content){white-space:normal;overflow-wrap:anywhere}
 .domain .v-checkbox,.line .v-switch{max-width:100%;min-width:0}
 .line :deep(.v-label){white-space:normal;overflow-wrap:anywhere}
}
</style>
<style>
.network-center .nc-card{display:flex;flex-direction:column;min-width:0;gap:16px;padding:var(--ui-inset);background:var(--ui-surface);border:1px solid var(--ui-separator);border-radius:var(--ui-radius-card);box-shadow:var(--ui-shadow);overflow-wrap:anywhere}
.network-center .nc-card h2{font-size:1.06rem;font-weight:610;line-height:1.45;margin:0}
.network-center .nc-card p{font-size:.865rem;line-height:1.65;color:var(--ui-secondary);margin:0}
.network-center h2+p{margin-top:5px}
.network-center .nc-line{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
.network-center .nc-options{display:flex;align-items:stretch;gap:4px;flex-wrap:wrap;background:var(--ui-control);border-radius:11px;border:0;padding:4px;min-width:0}
.network-center .nc-options button{padding:8px 13px;border-radius:8px;color:var(--ui-secondary);font-size:.84rem;font-weight:550;min-width:0;overflow-wrap:anywhere}
.network-center .nc-options button[aria-pressed=true]{color:var(--ui-link);background:var(--ui-segment-fill);box-shadow:var(--ui-segment-shadow)}
.network-center .nc-options button:disabled{opacity:.54}
.network-center .nc-options button:focus-visible{outline:2px solid var(--ui-link)}
.network-center .nc-foot{border-top:1px solid var(--ui-separator);padding-top:12px}
.network-center .nc-badge{font-size:.8rem;background:var(--ui-control);color:var(--ui-secondary);padding:5px 10px;border-radius:18px}
.network-center .nc-card .nc-good{color:rgb(var(--v-theme-success));font-weight:560}
.network-center .nc-warning,.network-center .nc-card .nc-warning{color:color-mix(in srgb, rgb(var(--v-theme-warning)) 73%,var(--ui-label));font-size:.85rem;line-height:1.65}
.network-center .nc-link{font-size:.85rem;color:var(--ui-link);text-decoration:none}
.network-center .nc-card .v-btn{max-width:100%;white-space:normal;min-height:38px;height:auto}
.network-center .nc-card .v-btn__content{white-space:normal;overflow-wrap:anywhere}
@media(max-width:570px){
  .network-center .nc-options{width:100%}
  .network-center .nc-options button{flex:auto;padding:7px 6px;font-size:.78rem}
  .network-center .nc-card,.network-center .box{padding:14px}
  .network-center .nc-card .v-btn{padding-inline:9px}
  .network-center .nc-card .v-btn__content{min-width:0}
}
</style>
