<template>
  <v-dialog :model-value="true" max-width="1190" scrollable :aria-label="t('routes.title')" @update:model-value="!$event && emit('close')">
    <v-card class="fleet-routes">
      <header>
        <div>
          <h2>{{ t('routes.title') }}</h2>
          <small>{{ t('routes.relays',{n:relays.length}) }} · {{t('routes.exits',{n:exits})}} · {{t('routes.countries',{n:destinations.length})}}</small>
        </div>
        <v-btn icon="mdi-close" variant="text" size="small" :aria-label="t('actions.close')" @click="emit('close')"/>
      </header>
      <v-card-text>
        <div class="filters">
          <label>
            <v-icon icon="mdi-server-outline" size="17"/>
            <select :aria-label="t('routes.source')" v-model="server" @change="region=''">
              <option :value="0">{{ t('routes.allRelays') }}</option>
              <option v-for="n in relays" :key="n.id" :value="n.id">{{n.name}}</option>
            </select>
          </label>
          <label>
            <v-icon icon="mdi-map-marker-outline" size="17"/>
            <select :aria-label="t('routes.target')" v-model="destination">
              <option value="">{{t('routes.allExits')}}</option>
              <option v-for="code in destinations" :key="code" :value="code">{{place(code)}} · {{code}}</option>
            </select>
          </label>
          <label>
            <v-icon icon="mdi-lan" size="17"/>
            <select :aria-label="t('flow.protocol')" v-model="protocol">
              <option value="">{{t('routes.allProtocols')}}</option>
              <option v-for="type in protocols" :value="type" :key="type">{{protocolLabel(type)}}</option>
            </select>
          </label>
          <button type="button" class="reset" @click="reset" :disabled="!filtered"><v-icon icon="mdi-filter-remove-outline" size="16"/>{{t('routes.clear')}}</button>
        </div>
        <div class="workspace">
          <section class="visual">
            <div class="caption">
              <button v-if="focused" type="button" @click="selected=''" :title="t('routes.unfocus')">
                {{place(focused.from)}} <v-icon icon="mdi-arrow-right" size="16"/> {{place(focused.to)}} <v-icon icon="mdi-close" size="16"/>
              </button>
              <button v-else-if="region" type="button" @click="region=''">{{t('routes.source')}} · {{place(region)}} <v-icon icon="mdi-close" size="16"/></button>
              <span v-else>{{t('routes.paths',{n:rows.length})}} <i/> {{t('routes.flows',{n:sessions})}}</span>
            </div>
            <FleetGlobe v-model:region="region" :regions="regions" :paths="rows" :focus="focused" expanded @routes="pick"/>
            <div class="key" :aria-label="t('routes.legend')">
              <span><i class="relay"/>{{ t('routes.source') }}</span>
              <span><i class="exit"/>{{ t('routes.target') }}</span>
              <span><i class="live"/>{{ t('routes.active') }}</span>
              <span><i class="config"/>{{ t('routes.configured') }}</span>
              <span v-if="hasChecks"><i class="probe"/>{{ t('routes.probe') }}</span>
            </div>
          </section>
          <section class="results">
            <nav :aria-label="t('atlas.filter')">
              <button v-for="tab in tabs" :key="tab" type="button" :aria-pressed="mode===tab" @click="mode=tab">
                {{t('routes.'+tab)}} <b>{{counts[tab]}}</b>
              </button>
            </nav>
            <div ref="list" class="list" tabindex="0" role="region" :aria-label="t('routes.paths',{n:rows.length})">
              <article v-for="p in rows.slice(0,limit)" :key="p.key" :class="{chosen:p.key===selected}">
                <button class="row" type="button" @click="selected=selected===p.key?'':p.key" :aria-pressed="p.key===selected">
                  <span class="pair">
                    <strong><RegionFlag :region="p.from" decorative/> <bdi>{{ names.get(p.server)?.name }}</bdi></strong>
                    <v-icon icon="mdi-arrow-right" size="16"/>
                    <strong><RegionFlag :region="p.to" decorative/> <bdi>{{p.name || place(p.to)}}</bdi></strong>
                  </span>
                  <span class="details">
                    <bdi dir="ltr">{{protocolLabel(p.protocol)}} #{{p.id}}</bdi>
                    <bdi dir="ltr">{{engine(p)}}</bdi>
                    <span v-if="p.group">{{t('routes.group')}}</span>
                    <b :class="p.state">{{p.active?t('routes.flows',{n:p.active}):p.ms!=null?p.ms+' ms':t('routes.'+p.state)}}</b>
                  </span>
                </button>
                <div v-if="selected===p.key" class="detail">
                  <div>{{place(p.from)}} → {{place(p.to)}} <span v-if="p.to && !p.probe">· {{t(p.manual?'routes.manual':'routes.geo')}}</span></div>
                  <span v-if="p.time">{{t('routes.last')}} {{new Date(p.time*1000).toLocaleString()}}</span>
                  <span v-if="p.probe">{{t('routes.monitorHint')}}</span>
                </div>
                <button v-if="!p.from && editable" class="edit-source" type="button" @click="editServer(p.server)">{{t('routes.sourceMissing')}} ↗</button>
                <button v-if="editable && !p.probe" class="edit" type="button" :aria-label="t('routes.edit')+' #'+p.id" :title="t('routes.edit')" @click="edit(p)">
                  <v-icon :icon="p.to?'mdi-pencil-outline':'mdi-map-marker-plus-outline'" size="17"/>
                </button>
              </article>
              <button v-if="rows.length>limit" class="more" type="button" @click="limit+=60">{{t('routes.more')}}</button>
              <div v-if="!rows.length" class="empty">
                <v-icon icon="mdi-map-marker-path" size="30"/>
                <strong>{{t(paths.length?'routes.empty':'routes.noData')}}</strong>
                <button v-if="filtered" type="button" @click="reset">{{t('routes.clear')}}</button>
                <span v-else>{{t('routes.setup')}}</span>
              </div>
            </div>
          </section>
        </div>
        <footer>
          <span>{{t('routes.basis')}} <a href="https://db-ip.com" target="_blank" rel="noreferrer noopener">IP Geolocation by DB-IP</a></span>
          <span v-if="omitted">{{ t('routes.hidden',{n:omitted}) }}</span>
          <span v-if="clipped">{{ t('routes.limit') }}</span>
          <span v-if="legacy">{{ t('routes.old',{n:legacy}) }}</span>
        </footer>
      </v-card-text>
    </v-card>

    <v-dialog v-if="editing" :model-value="true" max-width="420" :persistent="saving" @update:model-value="!$event && (editing=undefined)" :aria-label="t('routes.assign')">
      <v-card>
        <v-card-title>{{t('routes.assign')}} · {{protocolLabel(editing.protocol)}} #{{editing.id}}</v-card-title>
        <v-card-text class="annotation">
          <v-text-field :label="t('routes.alias')" v-model="alias" maxlength="40" hide-details/>
          <v-autocomplete :label="t('routes.country')" v-model="country" :items="countries" :placeholder="t('routes.auto')" clearable hide-details/>
          <small>{{t('routes.hint')}}</small>
          <v-alert v-if="error" type="error" density="compact" variant="tonal" role="alert">{{error}}</v-alert>
        </v-card-text>
        <v-card-actions>
          <v-spacer/>
          <v-btn variant="text" :disabled="saving" @click="editing=undefined">{{t('actions.close')}}</v-btn>
          <v-btn color="primary" variant="flat" :loading="saving" @click="save">{{t('routes.save')}}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AgentNode } from '@/types/agents'
import { fetchBackendObject } from '@/utils/backend'
import { monitorRegions, regionCode, regionName } from '@/utils/monitor'
import { groupPaths, protocolLabel, regionCodes, type FleetPath, type MapFilter } from '@/utils/fleetRoutes'
import RegionFlag from '@/components/RegionFlag.vue'
import FleetGlobe from './FleetGlobe.vue'

const props=defineProps<{nodes:AgentNode[],paths:FleetPath[],editable:boolean,initial:MapFilter}>()
const emit=defineEmits<{close:[],edit:[node:AgentNode],saved:[node:AgentNode]}>()
const {t,locale}=useI18n()
function engine(p:FleetPath){
  if(p.probe)return t('routes.probe')
  if(p.engine==='both')return t('routes.both')
  const xr=p.engine==='xray'
  return (xr?'Xray':'sing-box')+(p.bridge?(xr?' → sing-box':' → Xray'):'')
}
const place=(code:string)=>regionName(code,locale.value) || t('routes.unknown')
const server=ref(props.initial.server || 0),region=ref(props.initial.from || ''),destination=ref(props.initial.to || '')
const tabs=['all','active','probe','unknown'] as const
type Tab=typeof tabs[number]
const mode=ref<Tab>(props.initial.unknown?'unknown':'all')
const protocol=ref(''),selected=ref(''),limit=ref(60),list=ref<HTMLElement>()
const names=computed(()=>new Map(props.nodes.map(n=>[n.id,n])))
const relays=computed(()=>{
  const ids=new Set(props.paths.map(p=>p.server))
  return props.nodes.filter(n=>ids.has(n.id))
})
const destinations=computed(()=>[...new Set(props.paths.map(p=>p.to).filter(Boolean))].sort())
const protocols=computed(()=>[...new Set(props.paths.map(p=>p.protocol))].sort())
const exits=computed(()=>props.paths.filter(p=>!p.probe).length)
const omitted=computed(()=>props.nodes.reduce((n,x)=>n+(x.report.panel?.landings?.omitted || 0),0))
const legacy=computed(()=>props.nodes.filter(n=>!n.report.panel?.landings).length)
const hasChecks=computed(()=>props.paths.some(p=>p.probe))
const base=computed(()=>props.paths.filter(p=>
  (!server.value || p.server===server.value) && (!region.value || region.value===p.from) &&
  (!destination.value || p.to===destination.value) && (!protocol.value || p.protocol===protocol.value)))
const tests={all:()=>true,active:(p:FleetPath)=>!!p.active,probe:(p:FleetPath)=>!!p.probe,unknown:(p:FleetPath)=>!p.from || !p.to}
const counts=computed(()=>Object.fromEntries(tabs.map(k=>[k,base.value.filter(tests[k]).length])))
const rows=computed(()=>base.value.filter(tests[mode.value]))
const sessions=computed(()=>rows.value.reduce((a,p)=>a+p.active,0))
const clipped=computed(()=>rows.value.length>128 && groupPaths(rows.value).length>128)
const regions=computed(()=>{
  const ids=new Set(rows.value.map(p=>p.server))
  return monitorRegions(props.nodes.filter(n=>ids.has(n.id) || (!props.paths.length && !!regionCode(n))))
})
const focused=computed(()=>rows.value.find(p=>p.key===selected.value))
const filtered=computed(()=>server.value || region.value || destination.value || protocol.value || mode.value!=='all' || selected.value)
watch([mode,server,region,destination,protocol],()=>{selected.value='';limit.value=60;list.value?.scrollTo(0,0)})
function pick(f:MapFilter){
  if(f.from) region.value=f.from
  if(f.to) destination.value=destination.value===f.to?'':f.to
}
function reset(){
  server.value=0
  destination.value=region.value=protocol.value=selected.value=''
  mode.value='all'
}
function editServer(id:number){
  const node=names.value.get(id)
  if(node)emit('edit',node)
}
const editing=ref<FleetPath>(),country=ref<string|null>(),alias=ref(''),error=ref(''),saving=ref(false)
const countries=computed(()=>regionCodes.map(value=>({value,title:place(value)+' · '+value})).sort((a,b)=>a.title.localeCompare(b.title)))
function edit(p:FleetPath){
  editing.value=p
  alias.value=p.name
  country.value=p.manual?p.to:null
  error.value=''
}
async function save(){
  const p=editing.value
  if(!p || saving.value)return
  saving.value=true
  try {
    const landing={id:p.id,protocol:p.protocol,name:alias.value.trim(),region:country.value || ''}
    const node=await fetchBackendObject<AgentNode>('api/agents/'+p.server,{method:'PATCH',body:JSON.stringify({landing})})
    emit('saved',node)
    if(mode.value==='unknown' || destination.value)reset()
    selected.value=p.key
    editing.value=undefined
  } catch(e:any){error.value=e?.message || t('agent.loadFailed')}
  finally{saving.value=false}
}
</script>

<style scoped>
.fleet-routes { --line:rgba(var(--v-theme-on-surface),.115); --muted:rgba(var(--v-theme-on-surface),.68); border-radius:20px!important; }
header,.filters,.filters label,.reset,.caption button,.pair,.pair strong,.details,.key,.key span,nav,nav button {display:flex;align-items:center}
header {justify-content:space-between;gap:16px;padding:20px 24px 15px;border-bottom:1px solid var(--line)}
header h2 {margin:0;padding:0;font-size:1.23rem;line-height:1.35;letter-spacing:-.02em;font-weight:670}
header small,footer,.details,.detail,.annotation small {font-size:.77rem;color:var(--muted);line-height:1.55}
header small {display:block;margin-top:4px}
.fleet-routes .v-card-text {padding:16px 22px!important}
.filters {display:grid;grid-template-columns:1.25fr 1fr .9fr auto;gap:10px;margin-bottom:14px}
.filters label {position:relative;min-width:0;border:1px solid var(--line);border-radius:10px;padding-inline:12px 6px;color:var(--muted);gap:8px}
.filters label:focus-within {outline:2px solid rgb(var(--v-theme-primary))}
.filters label::after {content:'';width:7px;height:7px;border:solid currentColor;border-width:0 1.5px 1.5px 0;transform:translateY(-2px) rotate(45deg);position:absolute;inset-inline-end:14px;pointer-events:none}
.filters select {outline:none;border:0;padding-inline-end:24px;background:transparent;appearance:none;cursor:pointer;width:100%;height:39px;min-width:0;font-size:.84rem;color:rgb(var(--v-theme-on-surface));text-overflow:ellipsis}
.filters option {background:rgb(var(--v-theme-surface))}
.reset,.more,.edit-source,.empty button {font-size:.8rem;color:var(--ui-link);gap:6px;justify-content:center;min-height:36px}
.reset:disabled {opacity:.5}
.workspace {display:grid;grid-template-columns:minmax(0,1.56fr) minmax(360px,1fr);gap:16px;height:clamp(355px,59vh,635px)}
.visual {position:relative;display:grid;grid-template-rows:44px minmax(0,1fr) auto;border-radius:15px;overflow:hidden;min-width:0;color:#d5e3fc;background:radial-gradient(ellipse 74% 66% at 44% 41%,#113975,#091d42 70%,#06152f)}
.caption {display:flex;align-items:center;padding:13px 18px 0;z-index:2;max-width:calc(100% - 124px);font-size:.83rem;line-height:1.5;font-weight:570;color:#eff8ff;pointer-events:none}
.visual :deep(.map-tools) {top:-31px;right:15px;}
.visual :deep(.earth) {overflow:visible}
 .caption button {pointer-events:auto;line-height:1.15;gap:7px;text-align:start;background:#102752de;padding:5px 9px;border:1px solid #9fc9ff6b;border-radius:8px}
.caption span i {display:inline-block;width:4px;height:4px;border-radius:50%;vertical-align:3px;background:#52eac6;margin-inline:6px}
.key {padding:10px 14px 17px;gap:6px 18px;flex-wrap:wrap;justify-content:center;font-size:.75rem}
.key span {gap:7px}
.key i {display:inline-block;width:17px;border-top:2px dashed #bdcafe}
.key i.live {border-top:2px solid #45ffcf}
.key i.probe {border-top:2px dotted #79ccff}
.key :is(.relay,.exit){width:9px;height:9px;border-radius:50%;background:#46f3c4;border:1px solid #fff}
.key .exit {background:#ffca70;border-radius:2px;transform:rotate(45deg)}
.results {min-height:0;min-width:0;display:grid;grid-template-rows:auto 1fr;border:1px solid var(--line);border-radius:15px;overflow:hidden}
nav {padding:10px;gap:4px;overflow:auto;border-bottom:1px solid var(--line)}
nav button {flex:1;justify-content:center;gap:6px;min-height:33px;white-space:nowrap;padding:0 7px;font-size:.8rem;color:var(--muted);border-radius:7px}
nav b {font-size:.74rem}
nav button[aria-pressed=true],nav button:hover,.edit:hover {background:rgba(var(--v-theme-primary),.09);color:var(--ui-link)}
.list {min-height:0;overflow:auto;overscroll-behavior:contain;scrollbar-width:thin}
article {position:relative}
article+article {border-top:1px solid var(--line)}
article.chosen {box-shadow:inset 3px 0 var(--ui-link);background:rgba(var(--v-theme-primary),.075)}
.row {width:100%;display:grid;gap:9px;padding:15px 15px 13px;font-size:.88rem;text-align:start}
article:has(.edit) .row {padding-inline-end:43px}
.row:hover {background:rgba(var(--v-theme-on-surface),.035)}
.pair {min-width:0;gap:10px}
.pair .v-icon {opacity:.58}
.pair strong {min-width:0;gap:6px;font-weight:590}
.pair strong:first-child {max-width:53%}
.pair bdi {overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.pair :deep(.region-flag) {flex:none;font-size:.87rem}
.details {gap:5px 10px;flex-wrap:wrap;font-size:.73rem;line-height:1.4}
.details bdi {font-weight:600;color:rgb(var(--v-theme-on-surface))}
.details b {margin-inline-start:auto;font-weight:550;font-variant-numeric:tabular-nums}
.details .active,.details .checked {color:rgb(var(--v-theme-success))}
.details .failed {color:rgb(var(--v-theme-error))}
.edit {position:absolute;top:11px;inset-inline-end:7px;display:grid;place-items:center;border-radius:7px;width:32px;height:32px;color:var(--muted)}
.edit-source {margin-inline-start:15px}
.detail {display:grid;gap:2px;padding:0 15px 13px;overflow-wrap:anywhere}
.more {display:block;width:100%}
.empty {display:grid;place-items:center;place-content:center;gap:12px;text-align:center;height:100%;padding:28px;color:var(--muted);font-size:.84rem}
footer {display:grid;gap:3px;padding-top:13px}
footer a {color:inherit;white-space:nowrap}
.annotation {display:grid;gap:15px}
@media(max-width:900px){
 .workspace {grid-template-columns:minmax(0,1fr);height:auto;gap:12px}
 .visual {height:clamp(255px,42dvh,440px)}
 .list {max-height:40dvh;min-height:120px}
 .caption {padding:8px 0 0 12px;font-size:.76rem;max-width:calc(100% - 92px)}
 .visual :deep(.map-tools){top:-35px;right:10px;}
 .visual {grid-template-rows:42px minmax(0,1fr) auto}
 .key {padding:5px 9px 11px;gap:6px 12px;font-size:.7rem}
 .filters {grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:7px}
 header {padding:15px 16px 12px}
 .fleet-routes .v-card-text {padding:12px!important}
 .filters label {gap:4px;padding-inline:6px 4px}
 .filters select {height:35px;font-size:.79rem}
}
@media(max-width:520px){
 .fleet-routes {width:calc(100vw - 16px)!important;align-self:center}
 .row {padding:13px 11px}
 nav {padding:6px}
 nav button {gap:4px;padding:0 6px;font-size:.75rem}
 .filters {margin-bottom:10px}
 .list {max-height:52dvh;min-height:130px;overflow:auto}
 .details {font-size:.7rem}
 .pair {gap:7px;font-size:.81rem}
}
@media (prefers-reduced-motion:no-preference) { .row,nav button {transition:background .16s ease} }
:root[data-surface=light] .visual { background:var(--instrument); border:1px solid var(--ui-separator); color:var(--ui-label); }
:root[data-surface=light] .visual :is(.key,.caption) { color:var(--ui-secondary); }
:root[data-surface=light] .visual .caption button { color:var(--ui-link); background:var(--ui-surface); }
:root[data-surface=light] .key i { border-top-color:var(--signal-purple); }
:root[data-surface=light] .key i.live { border-top-color:var(--signal-teal); }
:root[data-surface=light] .key i.probe { border-top-color:var(--signal-blue); }
</style>
