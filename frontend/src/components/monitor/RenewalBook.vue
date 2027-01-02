<template>
  <section v-if="show && rows.length" class="renewals" :aria-label="t('fleet.book')">
    <button type="button" class="open" @click="open()"><v-icon icon="mdi-calendar-clock-outline" size="19"/>{{t('fleet.book')}}<v-icon icon="mdi-chevron-right" size="16"/></button>
    <button type="button" class="due" :class="{warn:soon}" @click="open(undefined,'soon')">{{t('fleet.due',{n:lead})}} <b>{{soon}}</b></button>
    <button v-if="late" class="danger" type="button" @click="open(undefined,'late')">{{t('fleet.late')}} <b>{{late}}</b></button>
    <button type="button" @click="open(undefined,'sites')">{{t('fleet.sites')}} <b>{{bound}} / {{rows.length}}</b></button>
    <span v-if="totals.length" class="totals"><span>{{t('fleet.total')}}</span><bdi v-for="amount in totals" :key="amount">{{amount}}</bdi></span>
  </section>
  <v-dialog v-if="visible" v-model="visible" max-width="890" scrollable :aria-label="t('fleet.book')">
    <v-card class="renewal-book">
      <v-card-title class="d-flex align-center justify-space-between">{{t('fleet.book')}} <v-btn icon="mdi-close" variant="text" :aria-label="t('actions.close')" @click="visible=false"/></v-card-title>
      <div class="book-tools">
        <v-text-field v-model="query" :label="t('fleet.search')" prepend-inner-icon="mdi-magnify" density="compact" hide-details clearable/>
        <v-select v-model="filter" :items="filters" :label="t('agent.status')" density="compact" hide-details/>
      </div>
      <v-card-text class="ledger">
        <div class="headings">
          <span>{{t('agent.name')}} · {{filtered.length}}</span>
          <span>{{t('fleet.next')}}</span>
          <span>{{t('fleet.payment')}}</span>
          <span>{{t('topo.renewSite')}}</span>
        </div>
        <div class="ledger-row" v-for="{node,days,status,due,url,host} in filtered" :key="node.id">
          <div class="server"><strong>{{node.name}}</strong><small>{{node.group || regionName(regionCode(node),locale) || '—'}}</small></div>
          <div :class="status">
            <bdi>{{days===null?t('fleet.noDate'):new Date(due*1000).toLocaleDateString()}}</bdi>
            <small>{{days===null?'—':days<=0?t('fleet.late'):t('monitor.expiresIn',{n:days})}}</small>
          </div>
          <div><bdi>{{price(node)}}</bdi><small>{{node.price && node.price>0?cycle(node.billing_cycle):'—'}}</small></div>
          <div v-if="url" class="site"><a :href="url" rel="noreferrer noopener" target="_blank" @click="visitSite($event,url)">{{t('fleet.visit')}} ↗</a><small dir="ltr">{{host}}</small></div>
          <button v-else type="button" class="bind" @click="edit(node)">{{ t('fleet.website') }}</button>
          <v-btn variant="text" color="primary" size="small" prepend-icon="mdi-pencil-outline" :aria-label="t('fleet.modify')+' · '+node.name" @click="edit(node)">{{t('actions.edit')}}</v-btn>
        </div>
        <p v-if="!filtered.length" class="py-6 text-center">{{t('fleet.noneFound')}}</p>
      </v-card-text>
      <footer><strong>{{t('fleet.due',{n:lead})}} · {{totals.join('  /  ') || '—'}}</strong><small>{{t('fleet.billingTip')}}</small></footer>
    </v-card>
  </v-dialog>
  <v-dialog v-if="editing" :model-value="true" max-width="570" scrollable :persistent="saving" :aria-label="t('fleet.modify')" @update:model-value="!$event && (editing=undefined)">
    <v-card class="billing-form">
      <v-card-title class="text-truncate">{{t('fleet.modify')}} · {{editing.node.name}}</v-card-title>
      <v-card-text>
        <p v-if="local" class="text-body-small mb-3">{{t('fleet.localOnly')}}</p>
        <MonthlyFields :meta="editing.next" :local="local" billing-only/>
        <div v-if="sites.length" class="site-list">
          <button v-for="origin in sites" :key="origin" type="button" @click="editing.next.renewal_url=origin">{{origin.slice(8)}}</button>
        </div>
        <div class="prices">
          <v-text-field v-model.number="editing.next.price" type="number" step="0.01" min="-1" :label="t('monitor.price')" hide-details density="comfortable"/>
          <v-text-field v-model.trim="editing.next.currency" maxlength="8" :label="t('monitor.currency')" placeholder="USD" density="comfortable" hide-details/>
          <v-select v-model="editing.next.billing_cycle" :label="t('monitor.billingCycle')" :items="cycles" density="comfortable" hide-details/>
        </div>
        <small>{{t('monitor.priceHint')}}</small>
        <v-text-field v-model="editing.date" class="mt-4" :label="t('fleet.once')" type="date" clearable hide-details density="comfortable"/>
        <v-alert v-if="error" class="mt-3" type="error" density="compact" variant="tonal">{{error}}</v-alert>
      </v-card-text>
      <v-card-actions>
        <v-btn v-if="editing.next.renewal_url" color="warning" :disabled="saving" @click="editing.next.renewal_url=''">{{t('fleet.clearSite')}}</v-btn>
        <v-spacer/>
        <v-btn :disabled="saving" @click="editing=undefined">{{t('actions.close')}}</v-btn>
        <v-btn :loading="saving" :disabled="invalid" variant="flat" color="primary" @click="submit">{{t('actions.save')}}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
<script setup lang="ts">
import {computed,ref} from 'vue'
import {useI18n} from 'vue-i18n'
import MonthlyFields from './MonthlyFields.vue'
import type {AgentNode} from '@/types/agents'
import {billingCycles,billingFields,cycleKey,dateInput,regionCode,regionName,renewalLink,renewalRows,renewalTotals,type Billing} from '@/utils/monitor'

const props=defineProps<{nodes:AgentNode[],now:number,lead:number,show:boolean,local?:boolean,visit?:(url:string)=>void,
  save:(id:number,before:Billing,next:Billing)=>Promise<void>}>()
const {t,locale}=useI18n()
const rows=computed(()=>renewalRows(props.nodes,props.now||Date.now(),props.lead))
const totals=computed(()=>renewalTotals(rows.value))
const late=computed(()=>rows.value.filter(r=>r.status==='late').length)
const soon=computed(()=>rows.value.filter(r=>r.status==='soon').length)
const bound=computed(()=>rows.value.filter(r=>r.url).length)
const visible=ref(false),filter=ref('all'),query=ref(''),saving=ref(false),error=ref('')
const filters=computed(()=>['all','late','soon','later','none','missing','sites'].map(value=>({value,title:t('fleet.'+value)})))
const filtered=computed(()=>{
 const text=query.value?.trim().toLowerCase()
 return rows.value.filter(r=>(filter.value==='all'||filter.value===r.status||(filter.value==='missing'&&!r.url)||(filter.value==='sites'&&r.url))
   && (!text||[r.node.name,r.node.group,r.host].some(s=>s?.toLowerCase().includes(text))))
})
const editing=ref<{node:AgentNode,before:Billing,next:Billing,date:string|null}>()
const sites=computed(()=>Array.from(new Set(rows.value.filter(r=>r.url.startsWith('https:')).map(r=>new URL(r.url).origin))).slice(0,8))
const cycle=(n=30)=>cycleKey(n)?t('monitor.cycle.'+cycleKey(n)):t('monitor.cycleDays',{n})
const cycles=computed(()=>billingCycles.map(value=>({value,title:cycle(value)})))
const price=(n:AgentNode)=>n.price===-1?t('monitor.free'):n.price?(n.currency||'￥')+' '+n.price.toFixed(2):'—'
function open(node?:AgentNode,mode='all'){
  if(node){edit(node);return}
  filter.value=mode
  query.value=''
  visible.value=true
}
defineExpose({open})
function visitSite(event:MouseEvent,url:string){
 if(props.visit){event.preventDefault();props.visit(url)}
}
function edit(node:AgentNode){
 const before=billingFields(node)
 editing.value={node,before,next:{...before,monthly_due_time:before.monthly_due_time||'23:59'},date:dateInput(before.expire_at)}
 error.value=''
}
const invalid=computed(()=>{
 const form=editing.value?.next
 if(!form)return true
 return (form.renewal_url!=='' && !renewalLink(form.renewal_url)) || !Number.isFinite(form.price) || (form.price<0 && form.price!==-1) ||
   (form.monthly_due_day>0&&!/^([01]\d|2[0-3]):[0-5]\d$/.test(form.monthly_due_time))
})
async function submit(){
 if(invalid.value || saving.value || !editing.value)return
 const {node,before,next,date}=editing.value
 const expiry=(date||'')===dateInput(before.expire_at)?before.expire_at:date?Math.floor(new Date(date+'T23:59:59').getTime()/1000):0
 saving.value=true
 try{
   await props.save(node.id,before,{...next,expire_at:expiry,monthly_due_time:next.monthly_due_day?next.monthly_due_time:''})
   editing.value=undefined
 }catch(e:any){error.value=e?.message||String(e)}finally{saving.value=false}
}
</script>
<style scoped>
.renewals,.renewals button,.totals,.site-list{display:flex;align-items:center;flex-wrap:wrap}
.renewals {
  background:linear-gradient(95deg,color-mix(in srgb,var(--signal-blue) 4.5%,var(--card-glass,var(--ui-surface))),var(--card-glass,var(--ui-surface)) 48%);
  border:1px solid var(--card-glass-border,var(--ui-separator));border-radius:var(--app-surface-radius,var(--ui-radius-card,13px));
  backdrop-filter:var(--card-blur,none);-webkit-backdrop-filter:var(--card-blur,none);
  box-shadow:var(--ui-shadow);font-size:.84rem;padding:8px 14px;gap:0 10px
}
.renewals button,.bind,.site-list button {gap:7px;min-height:36px;padding:5px 9px;color:inherit;border-radius:9px}
.renewals .open,.bind,.site a,.site-list button {color:rgb(var(--v-theme-primary));font-weight:600;text-decoration:none}
.renewals button:hover,.bind:hover,.site-list button:hover {background:rgba(var(--v-theme-primary),.07)}
.renewals b,.totals bdi{font-variant-numeric:tabular-nums;font-weight:650}
.renewals .warn,.soon{color:#b66704}
.renewals .danger,.late{color:rgb(var(--v-theme-error))}
.totals{gap:5px 12px;margin-inline-start:auto;padding-inline-end:9px}
.totals span,.ledger-row small,footer small,.billing-form small {color:rgba(var(--v-theme-on-surface),.68)}
.book-tools,.prices,.headings,.ledger-row {display:grid;grid-template-columns:minmax(0,1fr) minmax(160px,.4fr);align-items:center;gap:14px}
.book-tools{padding:0 22px 12px}
.ledger.v-card-text{padding-top:0}
.headings,.ledger-row{grid-template-columns:1.4fr 1fr .85fr 1.2fr 76px;font-variant-numeric:tabular-nums}
.headings{position:sticky;top:0;z-index:1;color:rgba(var(--v-theme-on-surface),.69);background:rgb(var(--v-theme-surface));border-bottom:1px solid var(--ui-separator);padding-block:12px;font-size:.78rem;font-weight:600}
.ledger-row{min-height:73px;font-size:.88rem;padding:9px 0}
.ledger-row>*{min-width:0}
.ledger-row+.ledger-row{border-top:1px solid var(--ui-separator)}
.ledger-row bdi,.ledger-row strong,.ledger-row small,footer small{display:block;text-overflow:ellipsis;overflow:hidden;white-space:nowrap}
.ledger-row small,footer small,.billing-form small{font-size:.78rem;line-height:1.6;margin-top:4px}
.ledger-row .bind{text-align:start;padding-inline-start:0}
footer{padding:14px 22px;border-top:1px solid var(--ui-separator);font-size:.86rem}
footer small{white-space:normal}
.prices{grid-template-columns:1.05fr .85fr 1.2fr;margin:18px 0 7px;gap:9px}
.site-list{gap:5px;margin-top:9px}
.site-list button{font-size:.78rem;min-height:30px;overflow-wrap:anywhere;background:rgba(var(--v-theme-primary),.06)}
@media(max-width:690px){
 .headings{display:none}
 .ledger-row{grid-template-columns:1.1fr 1fr auto;gap:8px}
 .site,.bind{grid-column:1/3}
 .totals{margin:0;padding:4px 9px}
 .renewals{gap:0 2px;padding:6px}
 .renewals button{font-size:.79rem}
 .book-tools{grid-template-columns:minmax(0,1fr) 110px;gap:6px;padding-inline:14px}
 .prices{grid-template-columns:repeat(2,minmax(0,1fr))}
 .prices>:last-child{grid-column:1/-1}
}
</style>
