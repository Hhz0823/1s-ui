<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Data from '@/store/modules/data'
import type { AgentNode } from '@/types/agents'
import { fetchBackendObject } from '@/utils/backend'

type Policy = { web_rps:number, udp_ports:number[] | null, per_source:number, total:number }
type Guard = { policy:Policy, revision:number, blocked:number, nft:boolean, udp_error?:string, preview?:string }
type Result = {target:string, ip:string, ms:number, at:number, candidates:number}
type Edge = {
  options:{lan:boolean, targets:string[] | null}, lan_error?:string, listening:number,
  peers:{address:string,seen:number}[] | null, results:Result[] | null, testing:boolean
}
type Listener = {address:string, port:number, protocol:string, tag?:string, process?:string, evidence:string}
type Server = {id:number,name:string,available:boolean}
type Reply = {server:Server, guard?:Guard, rows?:Listener[], error?:string}
type Operation = 'inventory' | 'status' | 'preview' | 'apply'
const { t } = useI18n()
const tr = (key:string) => t('networkCenter.'+key)
const mode = computed(()=>Data().controllerMode)
const tabs = [
  {key:'discovery',icon:'mdi-lan'}, {key:'edge',icon:'mdi-cloud-outline'},
  {key:'protection',icon:'mdi-shield-outline'}, {key:'inventory',icon:'mdi-magnify'},
] as const
const tab = ref<typeof tabs[number]['key']>('discovery')
const loading = ref(false), busy = ref(false), error = ref(''), note = ref('')
const edge = ref<Edge>(), local = ref<Guard>()
const lan = ref(false), domains = ref<string[]>([]), configured = ref<string[]>([])
const targets = computed(()=>Array.from(new Set([...configured.value,...domains.value])))
const domainsChanged = computed(()=> {
  const saved=edge.value?.options.targets??[]
  return saved.length!==domains.value.length || saved.some(key=>!domains.value.includes(key))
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
const servers = computed<Server[]>(()=>[
  {id:0,name:tr('local'),available:true},
  ...agents.value.map(a=>({id:a.id,name:a.name,available:!!(a.online && a.managed && a.report.panel?.capabilities?.includes('network.guard.v1'))})),
])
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
async function load(){
  loading.value=true;error.value='';reset()
  try{
    const data=await api<{guard:Guard,edge:Edge,configured:string[]}>('')
    local.value=data.guard;edge.value=data.edge
    configured.value=data.configured??[]
    lan.value=data.edge.options.lan
    domains.value=[...(data.edge.options.targets??[])]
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
    const options=tab.value==='discovery'?{...edge.value.options,lan:lan.value}:{...edge.value.options,targets:domains.value}
    edge.value=await api<Edge>('/edge',{action,options})
    if(action==='save') note.value=tr('applied')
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
  <section class="network-center">
    <header class="heading">
      <h1>{{ tr('title') }}</h1>
      <v-btn variant="outlined" prepend-icon="mdi-refresh" :loading="loading" :disabled="busy" @click="load">{{ tr('refresh') }}</v-btn>
    </header>
    <v-alert v-if="error" type="error" variant="tonal" role="alert">{{ error }}</v-alert>
    <v-progress-linear v-if="loading" indeterminate />
    <template v-if="local && edge">
      <section class="summary" :aria-label="tr('overview')">
        <button v-for="item in tabs" :key="item.key" :disabled="busy || loading" :aria-label="tr(item.key)" :aria-pressed="tab===item.key" @click="tab=item.key">
          <span><v-icon :icon="item.icon" size="18"/>{{ tr(item.key) }}</span>
          <strong v-if="item.key==='discovery'">{{ edge.options.lan ? edge.peers?.length || 0 : tr('off') }}</strong>
          <strong v-else-if="item.key==='edge'">{{ edge.results?.filter(r=>r.ip && fresh(r)).length || 0 }} / {{ edge.options.targets?.length || 0 }}</strong>
          <strong v-else-if="item.key==='protection'">{{ (local.policy.web_rps?1:0)+(local.policy.udp_ports?.length?1:0) }} / 2</strong>
          <strong v-else>{{ servers.filter(s=>s.available).length }} {{tr('servers')}}</strong>
        </button>
      </section>

      <section v-if="tab==='discovery'" class="box">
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

      <section v-else-if="tab==='edge'" class="box">
        <h2>{{ tr('edge') }}</h2>
        <p>{{ tr('cfHint') }} {{ tr('cfMax') }}</p>
        <div v-if="!targets.length" class="empty">{{ tr('cfEmpty') }}</div>
        <div v-for="target in targets" :key="target" class="domain">
          <v-checkbox v-model="domains" :value="target" :label="target" :disabled="busy || (!domains.includes(target) && domains.length>=8)" hide-details />
          <span v-if="!configured.includes(target)" class="bad">{{ tr('cfExpired') }}</span>
          <template v-else-if="results.has(target)">
            <bdi :class="results.get(target)?.ip && fresh(results.get(target)) ? 'ok':'warn'">{{ !fresh(results.get(target)) ? tr('stale') : results.get(target)?.ip || tr('cfFallback') }}</bdi>
            <span>{{tr('cfCount')}} {{results.get(target)?.candidates}} · {{results.get(target)?.ms || '—'}} ms · {{time(results.get(target)?.at)}}</span>
          </template>
          <span v-else>{{tr(edge.testing?'cfBusy':'cfWaiting')}}</span>
        </div>
        <div class="actions">
          <v-btn variant="outlined" :loading="edge.testing" :disabled="busy || domainsChanged || !edge.options.targets?.length" @click="updateEdge('test')">{{tr('cfTest')}}</v-btn>
          <v-btn color="primary" :loading="busy" :disabled="!domainsChanged" @click="updateEdge('save')">{{ tr('save') }}</v-btn>
        </div>
      </section>

      <template v-else>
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
h1 {font-size:clamp(22px,2vw,30px);font-weight:600}
h2 {font-size:1.06rem;font-weight:600}
.heading,.line,.actions,.targets,.domain {display:flex;align-items:center;gap:12px;flex-wrap:wrap}
.heading,.line,.domain {justify-content:space-between}
.actions {justify-content:flex-end}
.line .v-switch {flex:0 1 auto}
.box,.summary {background:var(--ui-surface);border-radius:var(--app-surface-radius,14px);border:1px solid var(--ui-separator);min-width:0}
.box {padding:clamp(16px,2vw,26px);display:flex;flex-direction:column;gap:16px;overflow-wrap:anywhere}
.split {display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px}
.summary {display:grid;grid-template-columns:repeat(4,minmax(0,1fr));padding:5px;gap:4px}
.summary button,.link {appearance:none;background:transparent;color:inherit;border:0;font:inherit}
.summary button {display:grid;gap:8px;text-align:start;padding:16px 20px;min-width:0;border-radius:10px;cursor:pointer;transition:background-color var(--ui-duration) var(--ui-ease)}
.summary button::before,.link::before {content:none}
.summary button[aria-pressed=true] {background:var(--ui-segment-fill);box-shadow:inset 0 0 0 1px rgba(var(--v-theme-primary),.42)}
.summary button[aria-pressed=true] span {color:var(--ui-link)}
.summary button:focus-visible,.link:focus-visible {outline:2px solid var(--ui-link);outline-offset:-2px}
.summary button:not([aria-pressed=true]):hover {background:var(--ui-control)}
.summary span {display:flex;align-items:center;gap:8px;color:var(--ui-secondary);font-size:.86rem}
.summary strong {font-size:1.3rem;font-weight:550;overflow-wrap:anywhere}
p,.domain span,.peer span {color:var(--ui-secondary);font-size:.9rem;line-height:1.65}
.peer,.domain,.foot {border-top:1px solid var(--ui-separator);padding-top:12px}
.domain .v-checkbox {min-width:0;flex:1 1 220px}
.targets label {display:flex;align-items:center;gap:8px;padding:8px 12px;background:var(--ui-control);border-radius:10px;cursor:pointer;font-size:.9rem}
.targets input {accent-color:var(--ui-accent);width:16px;height:16px}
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
@media(max-width:760px) {
 .network-center {gap:12px}
 .split,.summary {grid-template-columns:minmax(0,1fr)}
 .summary {grid-template-columns:repeat(2,minmax(0,1fr))}
 .summary button {padding:12px;gap:4px}
 .summary strong {font-size:1.04rem}
 .summary span {font-size:.78rem}
 .actions {gap:6px}
 .actions .v-btn {flex-grow:1;max-width:100%}
}
</style>
