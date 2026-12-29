<script setup lang="ts">
import {computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {useRoute, useRouter} from 'vue-router'
import RegionFlag from '@/components/RegionFlag.vue'
import ProxyChecks from '@/components/monitor/ProxyChecks.vue'
import { useProxyChecks } from '@/utils/inboundChecks'
import {regionName} from '@/utils/monitor'
import {fetchBackendObject} from '@/utils/backend'
import Data from '@/store/modules/data'
import TopologyLane from '@/components/TopologyLane.vue'
import {groupRows, inTab, issue, related, topologyRows, topologyServer, type Annotation, type Edge, type Graph,
  type Overlay, type Row, type Snapshot, type Tab} from '@/utils/topology'

const {t,locale}=useI18n()
const { byServer, refreshChecks } = useProxyChecks()
const route=useRoute()
const router=useRouter()
const tr=(key:string)=>t('topo.'+key)
const time=(at?:number)=>at?new Date(at*1000).toLocaleTimeString():'—'
const mode=computed(()=>Data().controllerMode)
const monitor=computed(()=>mode.value.monitor_only)
const snapshot=shallowRef<Snapshot>()
const remotes=ref<Record<string,Graph>>({})
const refreshing=ref(false), saving=ref(false), error=ref(''), remoteError=ref(''), loadingServer=ref('')
const selected=ref(''), tab=ref<Tab>('all'), query=ref(''), reveal=ref(false), focus=ref(false), page=ref(1)
const details=ref<HTMLElement>(), board=ref<HTMLElement>()
const now=ref(0)
const dialog=ref(false)
let timer:number, received=0, lastAttempt=0
const abort=new AbortController()

async function refresh(){
  if (document.hidden || refreshing.value || saving.value || dialog.value) return
  lastAttempt=Date.now()
  refreshing.value=true
  try {
    void refreshChecks()
    const data=await fetchBackendObject<Snapshot>('api/topology',{signal:abort.signal})
    if(snapshot.value?.overlay.profile!==data.overlay.profile) {
      selected.value=topologyServer(data.nodes, route.query.server)
      focus.value=!!selected.value
      remotes.value={}
      tab.value='all'
    }
    if(selected.value.startsWith('server:') && !data.nodes[selected.value]) {
      selected.value=''
      focus.value=false
    }
    snapshot.value=data
    received=Date.now()
    now.value=data.sampled_at
    error.value=''
    for(const id of Object.keys(remotes.value)) if(!data.nodes[id]?.managed) delete remotes.value[id]
  }catch(e){error.value=String(e)}
  finally{refreshing.value=false}
}
async function loadServer(id:string, background=false){
  const n=graph.value.nodes[id]
  if(!n?.managed || !n.server_id || loadingServer.value) return
  loadingServer.value=id
  remoteError.value=''
  try {
    const data=await fetchBackendObject<Graph>('api/agents/'+n.server_id+'/topology',{signal:abort.signal})
    if(!snapshot.value?.nodes[id]?.managed) return
    remotes.value[id]=data
    if(!background && id===selected.value && data.paths.length){tab.value='pool';focus.value=true;query.value=''}
  }catch(e){remoteError.value=String(e)}
  finally{loadingServer.value=''}
}
onMounted(()=>{
  void refresh()
  document.addEventListener('visibilitychange',refresh)
  timer=window.setInterval(()=>{
    if(!document.hidden && snapshot.value) now.value=snapshot.value.sampled_at+Math.floor((Date.now()-received)/1000)
    if(!document.hidden && Date.now()-lastAttempt>=15000) {
      void refresh()
      if(remotes.value[selected.value] && snapshot.value?.nodes[selected.value]?.online) void loadServer(selected.value,true)
    }
  },5000)
})
onBeforeUnmount(()=>{
  abort.abort()
  window.clearInterval(timer)
  document.removeEventListener('visibilitychange',refresh)
})

const graph=computed(()=>snapshot.value?topologyRows(snapshot.value,remotes.value,now.value):{nodes:{},rows:[]} as ReturnType<typeof topologyRows>)
const rows=computed(()=>graph.value.rows)
function location(id:string){
  const n=graph.value.nodes[id]
  return n?.kind==='server'?[regionName(n.region,locale.value),n.group].filter(Boolean).join(' · '):''
}
watch(()=>route.query.server, value=>{
  if(value==null || !snapshot.value)return
  selected.value=topologyServer(snapshot.value.nodes,value)
  focus.value=!!selected.value
  query.value=''
  tab.value='all'
})
function clearServerLink(){
  if(route.query.server!=null)void router.replace({path:'/topology'})
}
const label=(id:string)=>id==='local'?tr('local'):graph.value.nodes[id]?.label||id
const servers=computed(()=>Object.values(graph.value.nodes).filter(n=>n.kind==='server'))
const metrics=computed(()=>[
  {key:'fleet',icon:'mdi-server-network',value:servers.value.filter(n=>n.online).length+' / '+servers.value.length,tab:'control'},
  {key:'paths',icon:'mdi-routes',value:rows.value.filter(p=>p.kind!=='control'&&p.kind!=='manual').length,tab:'all'},
  {key:'exits',icon:'mdi-map-marker-outline',value:Object.values(graph.value.nodes).filter(n=>n.kind==='exit').length,tab:'all'},
  {key:'warning',icon:'mdi-alert-circle-outline',value:rows.value.filter(issue).length,tab:'issues'},
].filter(m=>!monitor.value || ['fleet','warning'].includes(m.key)))
const tabs=computed<Tab[]>(()=>monitor.value?['all','control','relations','issues']:['all','routes','pool','control','relations','issues'])
const activeNode=computed(()=>graph.value.nodes[selected.value])
const linked=computed(()=>related(rows.value,selected.value))
const hidden=computed(()=>snapshot.value?.overlay.items.filter(a=>a.hidden).length||0)
const orphaned=computed(()=>{
  const ids=new Set(rows.value.flatMap(p=>p.legs.map(l=>l.id)))
  return snapshot.value?.overlay.items.filter(a=>!ids.has(a.id))||[]
})
const poolNames=computed(()=>Array.from(new Set(rows.value.filter(p=>p.kind==='pool'&&p.group).map(p=>p.group!))))
const poolFilter=ref('')
watch(tab,()=>{poolFilter.value=''})
const groups=computed(()=>{
  const q=query.value.trim().toLowerCase()
  const visible=rows.value.filter(p=>{
    if((poolFilter.value && p.group!==poolFilter.value) || !inTab(p,tab.value) || (focus.value && selected.value && !p.nodes.includes(selected.value)))return false
    if(!reveal.value && tab.value!=='relations' && p.legs.every(l=>l.meta?.hidden))return false
    return !q || [...p.nodes.map(label),...p.nodes.map(location),p.group,...p.legs.map(l=>l.meta?.note)].some(v=>v?.toLowerCase().includes(q))
  })
  return groupRows([...visible.filter(p=>p.kind!=='control'),...visible.filter(p=>p.kind==='control')])
})
const pageCount=computed(()=>Math.max(1,Math.ceil(groups.value.length/12)))
const visibleGroups=computed(()=>groups.value.slice((page.value-1)*12,page.value*12))
watch([tab,query,focus,reveal,poolFilter],()=>{page.value=1})
watch(pageCount,n=>{page.value=Math.min(n,page.value)})
const changeTab=(to:string)=>{clearServerLink();tab.value=to as Tab;focus.value=false;selected.value='';query.value='';page.value=1}
const scroll=(el?:HTMLElement)=>el?.scrollIntoView({block:'start'})
async function selectNode(id:string){
  clearServerLink()
  selected.value=selected.value===id?'':id
  focus.value=false
  remoteError.value=''
  await nextTick()
  if(selected.value && window.innerWidth<980)scroll(details.value)
}
const emptyMessage=computed(()=>query.value||focus.value?'noMatch':tab.value==='issues'?'noIssues':tab.value==='relations'?'noNotes':'noData')
function reason(p:Row){
  if(!p.reason)return ''
  if(p.reason==='dns')return tr('noDns')
  if(p.kind==='binding')return tr('noRelay')
  return t('dnsSteer.errors.'+p.reason)
}

type Choice={value:string;title:string}
const choices=computed(()=>Object.keys(graph.value.nodes).map(id=>({value:id,title:label(id)})))
const endpoint=(v:Choice|string|null)=>typeof v==='string'?(v.trim()?'external:'+v.trim():''):v?.value||''
const from=ref<Choice|string|null>(null),to=ref<Choice|string|null>(null)
const draft=ref<Annotation>({id:''}), editError=ref(''), editing=ref<Edge>()
const levels=computed(()=>['strong','weak','backup','management','custom'].map(value=>({value,title:tr(value)})))
const manualID=computed(()=>'manual:'+endpoint(from.value)+'→'+endpoint(to.value))
const exists=(id:string)=>snapshot.value?.overlay.items.some(a=>a.id===id)
const canSave=computed(()=>!!draft.value.id || (!!endpoint(from.value) && !!endpoint(to.value) && endpoint(from.value)!==endpoint(to.value) && !exists(manualID.value)))
let baseline:Overlay
function openEditor(meta?:Annotation,edge?:Edge){
  if(!snapshot.value || saving.value)return
  baseline=snapshot.value.overlay
  draft.value=meta?{...meta}:{id:edge?.id||'',level:'weak'}
  editing.value=edge
  from.value=choices.value.find(c=>c.value===(meta?.from||selected.value))??null
  to.value=choices.value.find(c=>c.value===meta?.to)??null
  editError.value=''
  dialog.value=true
}
function editLeg(p:Row,i:number){
  const e=p.legs[i]
  openEditor(e.meta,e)
}
async function save(remove=false){
  if(saving.value || (!remove && !canSave.value) || !snapshot.value)return
  const a={...draft.value}
  if(!a.id){a.from=endpoint(from.value);a.to=endpoint(to.value);a.id=manualID.value}
  const items=baseline.items.filter(x=>x.id!==a.id)
  if(!remove)items.push(a)
  saving.value=true
  try{
    const overlay=await fetchBackendObject<Overlay>('api/topology/overlay',{method:'POST',body:JSON.stringify({...baseline,items}),signal:abort.signal})
    snapshot.value={...snapshot.value,overlay}
    dialog.value=false
    if(!draft.value.id)changeTab('relations')
    if(remove && selected.value.startsWith('external:'))selected.value=''
  }catch(e){editError.value=String(e)}
  finally{saving.value=false}
}
</script>

<template>
  <section class="topology">
    <header class="page-heading bar">
      <div><h1><v-icon icon="mdi-lan" class="heading-icon"/>{{tr('title')}}</h1><p>{{tr(monitor?'monitorHint':'hint')}}</p></div>
      <div class="actions">
        <small v-if="snapshot">{{tr('updated')}} {{time(snapshot.sampled_at)}}</small>
        <v-btn variant="outlined" icon="mdi-refresh" size="small" :aria-label="tr('refresh')" :loading="refreshing" @click="refresh"/>
        <v-btn color="primary" prepend-icon="mdi-plus" :disabled="!snapshot || refreshing" @click="openEditor()">{{tr('add')}}</v-btn>
      </div>
    </header>
    <v-alert v-if="error" type="error" variant="tonal" role="alert">{{snapshot?tr('failedLoad'):''}} {{error}}</v-alert>
    <v-progress-linear v-if="!snapshot && refreshing" indeterminate color="primary"/>
    <template v-if="snapshot">
      <section class="metrics">
        <button v-for="m in metrics" :key="m.key" type="button" :data-status="m.key" @click="changeTab(m.tab)">
          <span><v-icon :icon="m.icon" size="17"/> {{tr(m.key)}}</span>
          <strong :class="{warn:m.key==='warning'&&m.value}">{{m.value}}</strong>
        </button>
      </section>
      <div ref="board" class="bar tools">
        <div class="segments">
          <button v-for="k in tabs" :key="k" :aria-pressed="k===tab" @click="changeTab(k)">{{tr(k)}}</button>
        </div>
        <div class="actions">
          <select v-if="tab==='pool' && poolNames.length>1" v-model="poolFilter" class="poolSelect" :aria-label="tr('pool')">
            <option value="">{{tr('all')}}</option>
            <option v-for="name in poolNames" :key="name" :value="name">{{name}}</option>
          </select>
          <label v-if="hidden" class="check"><input type="checkbox" v-model="reveal">{{tr('showHidden')}} ({{hidden}})</label>
          <label class="search"><v-icon icon="mdi-magnify" size="19"/><input type="search" v-model="query" :placeholder="tr('search')" :aria-label="tr('search')"></label>
        </div>
      </div>
      <div class="layout" :class="{split:selected}">
        <section class="surface canvas">
          <div v-if="visibleGroups.some(g=>g[0].kind==='dns')" class="legend">
            <span><i/>{{tr('selected')}}</span><span><i class="standby"/>{{tr('backup')}}</span>
            <span><i class="live"/>{{tr('active')}}</span><span><i class="failed"/>{{tr('failed')}}</span>
          </div>
          <p class="snapshot-note" v-if="Object.keys(remotes).length && (tab==='pool'||tab==='all')">{{tr('remoteHint')}} <span v-for="(data,id) in remotes" :key="id">{{label(String(id))}} · {{time(data.sampled_at)}} </span></p>
          <TopologyLane v-for="group in visibleGroups" :key="group[0].id" :rows="group" :nodes="graph.nodes"
            :selected="selected" :reveal="reveal||tab==='relations'" @select="selectNode" @edit="editLeg"/>
          <div v-if="tab==='relations'" class="orphans">
            <button v-for="a in orphaned" :key="a.id" @click="openEditor(a)">{{a.note || a.id}} · {{tr('unavailable')}} <v-icon icon="mdi-pencil-outline" size="16"/></button>
          </div>
          <div v-if="!groups.length && !(tab==='relations'&&orphaned.length)" class="empty">
            <v-icon :icon="tab==='issues'?'mdi-check-circle-outline':'mdi-lan'" size="38"/>
            <h2>{{tr(emptyMessage)}}</h2>
            <v-btn v-if="query || focus" variant="text" @click="query='';focus=false">{{tr('clear')}}</v-btn>
            <v-btn v-else-if="tab==='relations'" variant="text" @click="openEditor()">{{tr('add')}}</v-btn>
            <div v-else-if="tab!=='issues'" class="actions">
              <v-btn v-if="mode.profile==='full'" variant="text" to="/sdwan/domains">{{t('dnsSteer.title')}}</v-btn>
              <v-btn variant="text" to="/agents">{{t('pages.agents')}}</v-btn>
              <v-btn v-if="!monitor" variant="text" to="/inbounds">{{t('net.entries')}}</v-btn>
            </div>
          </div>
          <div class="pager" v-if="pageCount>1">
            <v-btn icon="mdi-chevron-left" variant="text" size="small" :aria-label="tr('previous')" :disabled="page===1" @click="page--;scroll(board)"/>
            <span>{{page}} / {{pageCount}}</span>
            <v-btn icon="mdi-chevron-right" variant="text" size="small" :aria-label="tr('next')" :disabled="page===pageCount" @click="page++;scroll(board)"/>
          </div>
        </section>
        <aside v-if="selected" ref="details" class="surface detail">
          <header class="bar"><h2>{{tr('link')}}</h2><v-btn size="small" variant="text" icon="mdi-close" :aria-label="tr('close')" @click="selectNode('')"/></header>
          <h3 dir="auto">{{label(selected)}}</h3>
          <div v-if="activeNode?.kind==='server'" class="serverInfo">
            <p v-if="location(selected)" class="location"><RegionFlag v-if="activeNode.region" :region="activeNode.region" decorative/>{{location(selected)}}</p>
            <p>{{tr(activeNode.online?'online':'offline')}}<template v-if="activeNode.online"> · CPU {{(activeNode.cpu||0).toFixed(1)}}% · RAM {{(activeNode.memory||0).toFixed(1)}}%</template></p>
            <router-link :to="'/agents/'+activeNode.server_id">{{tr('inspect')}} <v-icon icon="mdi-chevron-right" size="15"/></router-link>
            <ProxyChecks :checks="byServer.get(activeNode.server_id || 0)" :online="!!activeNode.online" />
            <v-btn v-if="activeNode.managed" size="small" variant="tonal" color="primary" prepend-icon="mdi-cloud-download-outline"
              :loading="loadingServer===selected" :disabled="!!loadingServer" @click="loadServer(selected)">{{tr('load')}}</v-btn>
            <p v-if="remotes[selected]">{{tr('remote')}} · {{time(remotes[selected].sampled_at)}} <strong v-if="now-remotes[selected].sampled_at>=60">{{tr('stale')}}</strong> · {{remotes[selected].paths.length}} {{tr('count')}}</p>
            <p v-if="remoteError" role="alert" class="warn">{{remoteError}}</p>
          </div>
          <div class="bar">
            <label class="check"><input type="checkbox" v-model="focus" @change="tab='all';query=''">{{tr('focus')}}</label>
            <v-btn variant="text" color="primary" size="small" @click="openEditor()">{{tr('add')}}</v-btn>
          </div>
          <small>{{tr('editHint')}}</small>
          <div v-for="p in linked" :key="p.id" class="pathDetail">
            <b :class="{warn:issue(p)}">{{tr(p.kind==='manual'?p.legs[0].meta?.level||'manual':p.kind)}} · {{tr(p.state)}} {{p.family}} <template v-if="p.rtt_ms">· {{p.rtt_ms}} ms</template></b>
            <p v-if="p.reason">{{reason(p)}}</p>
            <p v-if="p.entry_rtt_ms">{{tr('upstream')}} · {{p.entry_rtt_ms}} ms</p>
            <p v-if="p.exit_rtt_ms">{{tr('downstream')}} · {{p.exit_rtt_ms}} ms</p>
            <p v-if="p.connect_ms!=null">{{tr('to')}} TCP · {{p.connect_ms ? p.connect_ms+' ms' : tr('failed')}}</p>
            <p v-if="p.active!=null">{{tr('capacity')}} · {{p.active}} / {{p.limit}}</p>
            <p v-if="p.entry_active!=null">{{tr('traffic')}} {{p.entry_active}}<template v-if="p.kind==='dns'"> · {{tr('probes')}} {{p.probes||0}}</template></p>
            <p v-else-if="p.kind==='dns' && p.active!=null">{{tr('legacy')}}</p>
            <p v-if="p.at">{{tr('sample')}} · {{time(p.at)}}</p>
            <button v-for="(leg,i) in p.legs" :key="leg.id" class="editLink" @click="editLeg(p,i)">
              <span><bdi>{{label(leg.from)}}</bdi> → <bdi>{{label(leg.to)}}</bdi> <v-icon icon="mdi-pencil-outline" size="14"/></span>
              <small v-if="leg.meta">{{leg.meta.hidden?tr('hidden'):''}} {{leg.meta.level?tr(leg.meta.level):''}} {{leg.meta.note}}</small>
            </button>
          </div>
        </aside>
      </div>
    </template>
    <v-dialog v-model="dialog" max-width="500" :persistent="saving">
      <v-card class="editor">
        <h2>{{tr(draft.id?'edit':'add')}}</h2>
        <p>{{tr('manualHint')}}</p>
        <template v-if="!draft.id">
          <v-combobox v-model="from" :items="choices" :label="tr('from')" hide-details clearable maxlength="100"/>
          <v-combobox v-model="to" :items="choices" :label="tr('to')" hide-details clearable maxlength="100"/>
          <p v-if="exists(manualID)" class="warn">{{tr('duplicate')}}</p>
        </template>
        <b v-else-if="editing">{{label(editing.from)}} → {{label(editing.to)}}</b>
        <v-select v-model="draft.level" :items="levels" :label="tr('level')" hide-details/>
        <v-textarea v-model="draft.note" rows="2" maxlength="500" :label="tr('note')" hide-details/>
        <v-switch v-model="draft.hidden" :label="tr('hide')" hide-details/>
        <v-alert v-if="editError" type="error" variant="tonal" role="alert">{{editError}}</v-alert>
        <footer class="actions">
          <v-btn v-if="exists(draft.id)" variant="text" color="error" :disabled="saving" @click="save(true)">{{tr(draft.from?'remove':'reset')}}</v-btn>
          <v-spacer/>
          <v-btn variant="text" :disabled="saving" @click="dialog=false">{{tr('cancel')}}</v-btn>
          <v-btn color="primary" :disabled="!canSave || refreshing" :loading="saving" @click="save()">{{tr('save')}}</v-btn>
        </footer>
      </v-card>
    </v-dialog>
  </section>
</template>

<style scoped>
.topology{
 --tp-ok:color-mix(in srgb,rgb(var(--v-theme-success)) 75%,var(--ui-label));
 --tp-warn:color-mix(in srgb,rgb(var(--v-theme-warning)) 70%,var(--ui-label));
 --tp-fail:color-mix(in srgb,rgb(var(--v-theme-error)) 80%,var(--ui-label));
 --tp-manual:color-mix(in srgb,#af52de 75%,var(--ui-label));
 display:grid;gap:20px;min-width:0;color:var(--ui-label);line-height:1.45;font-variant-numeric:tabular-nums
}
.bar,.actions,.metrics,.segments,.legend,.legend span,.check,.pager,.search{display:flex;align-items:center;gap:10px}
.bar{justify-content:space-between;flex-wrap:wrap}
.actions,.legend,.metrics{flex-wrap:wrap}
.topology :is(h1,h2,h3,p),.editor :is(h2,p){margin:0}
.topology button:not(.v-btn){appearance:none;cursor:pointer;font-family:inherit}
.metrics button::before,.segments button::before,.editLink::before,.orphans button::before{background:none}
.metrics button,.segments button,.editLink,.orphans button,.search input{border:0;background:transparent;color:inherit;appearance:none;font-family:inherit}
h2,h3{font-weight:600;font-size:17px}
.topology p,.editor p,.topology small,.metrics span,.legend,.check,.pager{color:var(--ui-secondary);font-size:13px}
.surface{background:var(--ui-surface);border-radius:var(--ui-radius-card,14px);border:1px solid var(--ui-separator)}
.metrics{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(170px,100%),1fr));gap:12px}
.metrics button{display:grid;gap:7px;text-align:start;padding:15px 18px;min-width:0;--tone:var(--ui-link);
 background:linear-gradient(120deg,color-mix(in srgb,var(--tone) 8%,transparent),transparent 78%),var(--ui-surface);
 border:1px solid var(--ui-separator);border-radius:var(--ui-radius-card)}
.metrics [data-status=exits]{--tone:var(--violet)}
.metrics [data-status=fleet]{--tone:var(--mint)}
.metrics [data-status=warning]{--tone:rgb(var(--v-theme-warning))}
.metrics button .v-icon,.metrics button:hover span,.metrics button:focus-visible span{color:var(--tone)}
.metrics button:hover{border-color:var(--tone)}
.detail a{color:var(--ui-link)}
.metrics strong{font-size:1.58rem;font-weight:610}
.warn{color:var(--tp-fail,#df3830)!important}
.segments{padding:4px;background:color-mix(in srgb,var(--ui-label) 6%,var(--ui-bg));border-radius:12px;gap:2px;max-width:100%;overflow:auto}
.segments button{padding:7px 15px;color:var(--ui-label);font-size:13px;font-weight:500;border-radius:9px;white-space:nowrap;transition:background-color .22s ease-out,transform .2s ease-out}
.segments button[aria-pressed=true]{background:var(--ui-segment-fill);box-shadow:var(--ui-segment-shadow)}
.segments button:active{transform:scale(.97)}
.segments button:focus-visible{outline-offset:-2px}
.search{padding:0 12px;background:var(--ui-surface);border:1px solid var(--ui-separator);border-radius:var(--ui-radius-control);color:var(--ui-secondary);gap:6px}
.poolSelect{color:var(--ui-label);background:var(--ui-surface);border:1px solid var(--ui-separator);border-radius:10px;padding:10px;max-width:200px}
.search:focus-within{outline:2px solid var(--ui-accent)}
.search input{width:228px;min-width:0;height:40px;font-size:13px;color:var(--ui-label);outline:none}
.tools,.detail{scroll-margin-top:86px}
.layout{display:grid;gap:16px;align-items:start;grid-template-columns:minmax(0,1fr)}
.split{grid-template-columns:minmax(0,1fr) 320px}
.canvas{container-type:inline-size;min-width:0}
.snapshot-note{padding:14px 20px}
.legend{gap:16px;border-bottom:1px solid var(--ui-separator);padding:14px 22px}
.legend span{gap:6px;font-size:12px}
.legend i{display:inline-block;width:20px;border-top:2px solid var(--ui-accent)}
.legend .standby{border-top:dashed 2px var(--ui-tertiary)}
.legend .live{border-color:var(--tp-ok)}
.legend .failed{border-top:dashed 2px var(--tp-fail)}
.detail{position:sticky;top:86px;max-height:calc(100dvh - 115px);overflow:auto;padding:16px;display:grid;gap:10px;overflow-wrap:anywhere}
.detail h3{color:var(--ui-link)}
.location{display:flex;align-items:center;gap:6px}
.serverInfo,.pathDetail,.empty,.orphans button{display:grid;gap:6px;font-size:13px}
.pathDetail{border-top:1px solid var(--ui-separator);padding-top:14px}
.editLink,.orphans button{text-align:start;color:var(--ui-link);padding:9px 10px;border-radius:10px;background:var(--ui-control);overflow-wrap:anywhere}
.editLink small{display:block;white-space:pre-wrap}
.orphans button{margin:12px}
.pager{justify-content:center;padding:8px;border-top:1px solid var(--ui-separator)}
.empty{justify-items:center;padding:56px 12px;color:var(--ui-secondary);gap:12px}
.editor{display:grid;gap:14px;padding:22px;overflow-wrap:anywhere}
.check{cursor:pointer;gap:5px;min-height:36px}
.check input{width:16px;height:16px;accent-color:var(--ui-accent)}
@media(max-width:979px){
 .split{grid-template-columns:minmax(0,1fr)}
 .detail{position:static;grid-row:1;max-height:48dvh}
}
@media(max-width:640px){
 .topology{gap:12px}
 .topology>header p{display:none}
 .topology h1{margin-bottom:4px}
 .bar{gap:8px}
 .metrics{grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}
 .metrics button{padding:10px 13px}
.metrics strong{font-size:22px}
 .segments{width:100%;display:grid;grid-template-columns:repeat(3,1fr)}
 .segments button{padding:8px 4px;white-space:normal}
 .bar .actions,.search{width:100%}
 .bar .actions small{margin-inline-end:auto}
 .search input{flex:1;font-size:16px}.search input::placeholder{font-size:13px}
 .legend{padding:12px;gap:10px}
}
@media(prefers-reduced-motion:reduce){.segments button{transition:none}.segments button:active{transform:none}}
</style>
