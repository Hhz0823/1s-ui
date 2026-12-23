<template>
 <section class="domain-panel" :aria-label="t('dnsSteer.title')">
  <header class="domain-head">
   <div class="domain-title"><span v-if="summary" class="domain-symbol" aria-hidden="true"><v-icon icon="mdi-routes" size="22"/></span><div><h2>{{ summary ? t('dnsSteer.title') : t('panelUX.published') }}</h2><p v-if="summary">{{ t('panelUX.flow') }}</p></div></div>
   <v-btn v-if="summary" to="/sdwan/domains" color="primary" variant="tonal" append-icon="mdi-chevron-right">{{ t(configured.length?'panelUX.manageDomains':'dnsSteer.add') }}</v-btn>
  </header>
  <v-alert v-if="snapshot.error" density="compact" type="error" variant="tonal" role="alert">{{ snapshot.error }}</v-alert>
  <v-alert v-if="!summary && dirty && form.revision!==snapshot.config.revision" type="warning" variant="tonal" role="alert">
   {{t('topo.autoChanged')}} <v-btn variant="text" @click="canLeave() && reset(snapshot)">{{ t('topo.refresh') }}</v-btn>
  </v-alert>
  <dl v-if="summary && configured.length" class="domain-metrics">
   <div><dt>{{ t('dnsSteer.domain') }}</dt><dd>{{ configured.length }}</dd></div>
   <div><dt>{{ t('panelUX.withAnswer') }}</dt><dd>{{ unconfirmed || !snapshot.answers ? '—' : configured.filter(r=>answers(r.domain).length).length }}</dd></div>
   <div><dt>{{ t('net.relays') }}</dt><dd>{{ assignedRelays }}</dd></div>
  </dl>
  <p v-if="!configured.length" class="domain-empty">{{ t('panelUX.noDomains') }}</p>
  <ul v-else class="published">
   <li v-for="r in configured" :key="r.domain">
    <div><strong><bdi>{{ r.domain }}<span class="domain-port">:{{ r.port }}</span></bdi></strong><small>{{ t('fixedExit.exit') }} · <bdi>{{ exits.find(e=>e.id===r.landing)?.tag || '#'+r.landing }}</bdi></small></div>
    <div class="answers">
     <span v-for="a in answers(r.domain)" :key="a.family" class="answer"><i aria-hidden="true"/><bdi>{{ nodeName(a.path.node) }}</bdi> · {{ a.path.rtt_ms }} ms<small><b>{{ a.family }}</b> <bdi>{{ a.path.ip }}</bdi></small></span>
     <small v-if="!answers(r.domain).length">{{ t(!snapshot.config.enabled?'net.disabled':unconfirmed||!snapshot.answers?'panelUX.unknown':'panelUX.noAnswer') }}</small>
    </div>
    <v-btn v-if="!summary && canControl && snapshot.config.enabled" variant="text" prepend-icon="mdi-content-copy" :aria-label="t('dnsSteer.link')+' · '+r.domain" @click="copyLink(r.domain)">{{ t('dnsSteer.link') }}</v-btn>
    <details v-if="!summary && snapshot.paths?.[r.domain]?.length" class="domain-paths"><summary>{{ t('net.rank') }}</summary>
     <div v-for="p in snapshot.paths[r.domain]" :key="p.node"><bdi>{{ nodeName(p.node) }} · {{ p.ip }}</bdi>
      <span>{{ p.error ? t('dnsSteer.errors.'+p.error) : (now-p.at>=60||unconfirmed ? t('dnsSteer.stale') : p.rtt_ms+' ms') }}</span>
      <small v-if="!p.error">{{ t('dnsSteer.hops',{a:p.entry_rtt_ms,b:p.exit_rtt_ms}) }} · {{ t('fixedExit.active') }} {{ p.active }}/{{ snapshot.config.limit }}</small>
     </div></details>
   </li>
  </ul>
  <template v-if="!summary">
  <v-alert v-if="error" type="error" density="compact" variant="tonal" role="alert">{{ error }}</v-alert>
  <v-form class="domain-form" :disabled="!canControl || saving" @submit.prevent="save">
   <h2>{{ t('pages.settings') }}</h2>
   <v-switch v-model="form.enabled" color="primary" :label="t('dnsSteer.enable')" hide-details/>
   <v-row dense><v-col cols="12" sm="8"><v-text-field v-model.trim="form.ns" :label="t('dnsSteer.ns')" placeholder="ns1.example.net" dir="ltr" :hint="t('dnsSteer.delegate')" persistent-hint/></v-col>
    <v-col cols="12" sm="4"><v-text-field v-model.number="form.limit" type="number" min="1" max="100000" :label="t('dnsSteer.limit')"/></v-col></v-row>
   <p v-if="!availableExits.length || !nodes.length" class="prereqs">
    <router-link v-if="!availableExits.length" to="/outbounds">{{ t('net.addExit') }}</router-link>
    <router-link v-if="!nodes.length" to="/agents">{{ t('net.join') }}</router-link>
   </p>
   <fieldset v-for="(r,i) in form.routes" :key="i" class="entry-form"><legend>{{ t('dnsSteer.domain') }} {{ i+1 }}</legend>
    <v-row dense><v-col cols="12" sm="8"><v-text-field v-model.trim="r.domain" :label="t('dnsSteer.domain')" placeholder="exit1.example.com" dir="ltr" hide-details/></v-col>
     <v-col cols="12" sm="4"><v-text-field v-model.number="r.port" type="number" min="1024" max="65535" :label="t('dnsSteer.port')" hide-details/></v-col>
     <v-col cols="12" sm="6"><v-select v-model="r.landing" :items="availableExits" item-title="tag" item-value="id" :label="t('fixedExit.exit')" hide-details/></v-col>
     <v-col cols="12" sm="6"><v-select v-model="r.relays" multiple chips :items="relayOptions(r)" item-title="title" item-value="node_id" :label="t('net.relays')" hide-details/></v-col></v-row>
    <v-btn v-if="canControl" :disabled="saving" variant="text" size="small" prepend-icon="mdi-delete-outline" :aria-label="t('actions.del')+' · '+(r.domain||i+1)" @click="form.routes.splice(i,1)">{{ t('actions.del') }}</v-btn>
   </fieldset>
   <v-btn v-if="canControl" variant="tonal" size="small" prepend-icon="mdi-plus" :disabled="saving||form.routes.length>=16" @click="add">{{ t('dnsSteer.add') }}</v-btn>
   <p class="domain-footnote">{{ t('dnsSteer.cache') }}</p>
   <footer v-if="canControl"><span role="status">{{ dirty ? (issue?t('panelUX.validation.'+issue.key,{row:issue.row}):t('net.unsaved')) : '' }}</span>
    <v-btn type="submit" color="primary" variant="flat" :loading="saving" :disabled="!dirty||!!issue||saving">{{ t('actions.save') }}</v-btn></footer>
  </v-form></template>
 </section>
</template>
<script setup lang="ts">
import { computed,onMounted,onBeforeUnmount,ref,watch } from 'vue'
import {onBeforeRouteLeave,onBeforeRouteUpdate} from 'vue-router'
import {useI18n} from 'vue-i18n'
import {push} from 'notivue'
import {fetchBackendObject as api} from '@/utils/backend'
import {copyText} from '@/utils/clipboard'
import {currentAnswers,domainIssue,type DomainState,type DomainConfig,type DomainEntry} from '@/utils/domainRouting'
type NodeOption={node_id:number;name:string;online:boolean;dns_relay?:boolean}
const props=defineProps<{summary?:boolean;unconfirmed?:boolean;canControl:boolean;snapshot:DomainState;nodes:NodeOption[];exits:{id:number;tag:string;dns_protocol?:boolean}[]}>()
const emit=defineEmits<{saved:[s:DomainState]}>()
const {t}=useI18n(),form=ref<DomainConfig & {routes:DomainEntry[]}>({enabled:false,ns:'',limit:100,routes:[]}),baseline=ref(''),error=ref(''),saving=ref(false)
const wall=ref(Date.now()), received=ref(Date.now()), configured=computed(()=>props.snapshot.config.routes??[])
const now=computed(()=>(props.snapshot.sampled_at??Math.floor(received.value/1000))+Math.max(0,Math.floor((wall.value-received.value)/1000)))
const assignedRelays=computed(()=>new Set(configured.value.flatMap(r=>r.relays)).size)
const answers=(name:string)=>props.unconfirmed?[]:currentAnswers(props.snapshot,name,now.value)
const availableExits=computed(()=>props.exits.filter(e=>e.dns_protocol!==false))
const nodeName=(id:number)=>props.nodes.find(n=>n.node_id===id)?.name??'#'+id
const relayOptions=(r:DomainEntry)=>props.nodes.map(n=>({...n,title:n.name+(n.online?(n.dns_relay===false?' · '+t('dnsSteer.errors.upgrade'):''):' · '+t('agent.offline')),props:{disabled:n.online&&n.dns_relay===false&&!r.relays.includes(n.node_id)}}))
const dirty=computed(()=>!!baseline.value&&JSON.stringify(form.value)!==baseline.value)
const issue=computed(()=>domainIssue(form.value))
function reset(s:DomainState){form.value={...s.config,ns:s.config.ns??'',routes:(s.config.routes??[]).map(r=>({...r,relays:[...r.relays]}))};baseline.value=JSON.stringify(form.value)}
watch(()=>props.snapshot,s=>{received.value=wall.value=Date.now();if(!dirty.value&&!saving.value)reset(s)},{immediate:true})
const canLeave=()=>!dirty.value||window.confirm(t('net.discard'))
onBeforeRouteLeave(canLeave);onBeforeRouteUpdate((to,from)=>to.path===from.path||canLeave())
const add=()=>{let port=20000;while(form.value.routes.some(r=>r.port===port))port++;form.value.routes.push({domain:'',port,landing:null,relays:[]})}
async function save(){if(saving.value||!props.canControl||!dirty.value||issue.value)return;saving.value=true;try{const s=await api<DomainState>('api/sdwan/dns',{method:'POST',body:JSON.stringify(form.value)});reset(s);emit('saved',s);error.value='';push.success({message:t('success')})}catch(e){error.value=String(e)}finally{saving.value=false}}
async function copyLink(domain:string){try{await copyText(await api<string>('api/sdwan/dns/link?domain='+encodeURIComponent(domain)));push.success({message:t('dnsSteer.copied')})}catch(e){push.error({message:String(e)})}}
let clock:ReturnType<typeof setInterval>
onMounted(()=>{clock=setInterval(()=>{if(!document.hidden)wall.value=Date.now()},1000)});onBeforeUnmount(()=>clearInterval(clock))
</script>
<style scoped>
.domain-title{display:flex;align-items:center;gap:12px;min-width:0}
.domain-symbol{display:grid;place-items:center;flex:none;width:44px;height:44px;border-radius:12px;background:rgba(var(--v-theme-primary),.09);color:var(--ui-link)}
.domain-port{font-size:.875em;font-weight:400;color:var(--ui-secondary)}
.answer small b{display:inline-block;margin-inline-end:3px;padding:0 4px;border-radius:4px;background:var(--ui-control);font-size:.74rem}
.published li>div:first-child strong{font-weight:600}

.domain-panel{padding:clamp(16px,2.4vw,28px);border:1px solid rgba(var(--v-theme-on-surface),.14);background:rgb(var(--v-theme-surface));border-radius:18px;margin-bottom:16px;min-width:0}
.domain-metrics{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));padding:16px 0 2px;margin-top:16px;border-top:1px solid rgba(var(--v-theme-on-surface),.14)}.domain-metrics dt{font-size:.8rem;color:rgba(var(--v-theme-on-surface),.74)}.domain-metrics dd{margin:0;font-size:1.55rem;font-weight:650;font-variant-numeric:tabular-nums}.answer small{margin-inline-start:11px;font-size:.78rem}.domain-head,.domain-form footer{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}.domain-panel h2{font-size:1.2rem;line-height:1.35;font-weight:650}.domain-head p,.domain-empty,.domain-footnote,.published small{color:rgba(var(--v-theme-on-surface),.72);font-size:.86rem}.domain-empty,.domain-footnote,.prereqs{margin-top:14px}.published{list-style:none;padding:0;margin-top:14px}.published li,.domain-form{border-top:1px solid rgba(var(--v-theme-on-surface),.14);padding-top:14px;margin-top:14px}.published li{display:flex;align-items:center;gap:10px 16px;flex-wrap:wrap}.published li>div:first-child{flex:1;min-width:min(160px,100%)}.published small,.answer{display:block}.domain-panel bdi,.domain-panel strong,.answer{overflow-wrap:anywhere}.answer{font-size:.86rem;font-variant-numeric:tabular-nums}.answer i{display:inline-block;width:7px;height:7px;border-radius:50%;background:rgb(var(--v-theme-success));margin-inline-end:4px}.entry-form{margin:12px 0;padding:8px 12px;min-width:0;border:1px solid rgba(var(--v-theme-on-surface),.2);border-radius:12px}.entry-form legend{padding:0 5px;font-size:.85rem}.domain-form footer{margin-top:16px}.domain-form footer span{flex:1;font-size:.88rem}.prereqs{display:flex;gap:12px;flex-wrap:wrap}.domain-paths{flex-basis:100%;font-size:.86rem}.domain-paths summary{cursor:pointer;padding:8px 0}.domain-paths>div{padding:6px 0}.domain-paths span{margin-inline-start:7px}.domain-paths small{display:block}
</style>
