<script setup lang="ts">
import { computed,ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { quickProtocols, manualProtocols, coreLabel } from '@/utils/quickAddDraft'
import Data from '@/store/modules/data'

type Report={available:boolean,running:boolean,checked:string,version?:string,missing?:string[],protocols:Record<string,number>}
export type Audit={integrated?:boolean,sing_box:Report,xray:Report,exclusive:boolean,on_demand:boolean,official_hy:boolean}
const props=defineProps<{audit:Audit}>()
const {t}=useI18n()
const tr=(k:string)=>t('networkCenter.'+k)
const selected=ref('all'),query=ref('')
const engines=computed(()=>[
  {id:'sing-box',icon:'mdi-cube-outline',info:props.audit.sing_box},
  {id:'xray',icon:'mdi-lightning-bolt-outline',info:props.audit.xray},
])
const matrix=[
  ...quickProtocols.map(p=>({value:p.value,title:p.title,quick:true,cores:p.cores.map(c=>String(c.value))})),
  ...manualProtocols.map(p=>({title:p.title,value:p.value,quick:false,cores:[p.core]})),
]
const matches=computed(()=>matrix.filter(row=>{
  const filter=selected.value
  return (filter==='all'||(filter==='common'?row.cores.length>1:row.cores.includes(filter))) &&
    [row.title,row.value,tr('protocols.'+row.value)].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())
}))
const total=(r:Report)=>Object.values(r.protocols).reduce((a,b)=>a+b,0)
const canCreate=computed(()=>Data().controllerMode.profile!=='monitor')
const status=(r:Report)=>!r.available?tr(r.checked):r.running?tr('running'):tr('stopped')
function compatible(r:Report,protocol:string){return r.available&&!r.missing?.includes(protocol)}
</script>

<template>
  <div v-if="audit.integrated" class="integrated-core"><v-icon icon="mdi-layers-triple-outline" size="18"/>
    <strong>{{tr('integrated')}}</strong><span>sing-box &nbsp;+&nbsp; Xray</span>
    <v-btn v-if="Data().controllerMode.profile!=='monitor'" size="small" variant="text" color="primary" append-icon="mdi-arrow-right" to="/network-center?tab=onecore">1S-Link</v-btn>
  </div>
  <div class="core-pair">
    <article v-for="engine in engines" :key="engine.id" class="engine-card" :class="engine.id">
      <header>
        <span class="engine-logo"><v-icon :icon="engine.icon" size="24"/></span>
        <div><h2>{{coreLabel(engine.id)}}</h2><small dir="ltr">{{engine.info.version?.split(' (')[0] || '—'}}</small></div>
        <span class="life" :class="{live:engine.info.running}">{{status(engine.info)}}</span>
      </header>
      <div class="core-metrics">
        <div><small>{{tr('configuredEntries')}}</small><strong>{{total(engine.info)}}</strong></div>
        <div><small>{{tr('typeCount')}}</small><strong>{{Object.keys(engine.info.protocols).length}}</strong></div>
        <div><small>{{tr('configCheck')}}</small>
          <b :class="{fail:engine.info.available && engine.info.checked!=='valid'}">
            <v-icon size="16" :icon="engine.info.checked==='valid'?'mdi-check-circle-outline':'mdi-information-outline'"/>
            {{tr(engine.info.checked)}}
          </b>
        </div>
      </div>
    </article>
  </div>
  <v-alert v-if="audit.on_demand||audit.exclusive||audit.xray.missing?.length" type="warning" density="compact" variant="tonal">
    {{ audit.exclusive ? tr('exclusive') : audit.on_demand ? tr('onDemand') : '' }}
    {{ audit.xray.missing?.length ? tr('upgradeXray')+' '+audit.xray.missing.join(', ') : '' }}
  </v-alert>
  <section class="nc-card compatibility">
    <div class="nc-line">
      <div><h2>{{tr('matrix')}} <small>{{matches.length}} / {{matrix.length}}</small></h2><p>{{tr('matrixHint')}}</p></div>
      <v-text-field v-model="query" class="lookup" variant="outlined" density="compact" hide-details :placeholder="tr('searchProtocol')" :aria-label="tr('searchProtocol')" prepend-inner-icon="mdi-magnify"/>
    </div>
    <div class="nc-line">
      <div class="nc-options">
        <button v-for="key in ['all','common','sing-box','xray']" :key="key" type="button" :aria-pressed="selected===key" @click="selected=key">
          {{key==='all'?t('monitor.all'):key==='common'?tr('common'):coreLabel(key)}}
        </button>
      </div>
      <router-link v-if="canCreate" class="nc-link" to="/network-center?tab=cloudflare&amp;entry=new"><v-icon icon="mdi-cloud-outline" size="17" /> {{tr('createOrigin')}} ↗</router-link>
    </div>
    <table>
      <thead><tr><th>{{tr('protocol')}}</th><th v-for="engine in engines" :key="engine.id">{{coreLabel(engine.id)}}</th><th>{{tr('usage')}}</th></tr></thead>
      <tbody>
        <tr v-for="row in matches" :key="row.value">
          <th scope="row">{{row.title}}
            <template v-if="row.value==='hysteria2' && audit.official_hy">
              <router-link v-if="canCreate" class="create" :to="{path:'/inbounds',query:{create:'quick',protocol:row.value,engine:'hysteria2'}}">
                <v-icon icon="mdi-plus" size="15"/>{{tr('officialEngine')}}
              </router-link>
              <small v-else> · {{tr('alsoOfficial')}}</small>
            </template>
          </th>
          <td v-for="engine in engines" :key="engine.id">
            <span v-if="!row.cores.includes(engine.id)" class="muted">—</span>
            <span v-else-if="!compatible(engine.info,row.value)" class="muted">{{tr('unavailable')}}</span>
            <router-link v-else-if="canCreate" class="create" :to="{path:'/inbounds',query:{create:row.quick?'quick':'manual',protocol:row.value,engine:engine.id}}" :aria-label="t('actions.add')+' '+row.title+' · '+coreLabel(engine.id)">
              <v-icon :icon="row.quick?'mdi-plus':'mdi-tune-variant'" size="15"/> {{row.quick?t('actions.add'):tr('manual')}}<small v-if="engine.info.protocols[row.value]"> · {{engine.info.protocols[row.value]}}</small>
            </router-link>
            <span v-else class="manual">{{tr(row.quick?'compatible':'manual')}}</span>
          </td>
          <td>{{tr('protocols.'+row.value)}}</td>
        </tr>
      </tbody>
    </table>
    <p v-if="!matches.length" role="status">{{tr('noData')}}</p>
    <p class="nc-foot">{{tr('validatedHint')}}</p>
  </section>
</template>

<style scoped>
.integrated-core{display:flex;gap:6px 10px;align-items:center;flex-wrap:wrap;color:var(--ui-link);font-size:.88rem}
.integrated-core span{color:var(--ui-secondary)}.integrated-core .v-btn{margin-inline-start:auto}
.core-pair{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px}
.engine-card{--tint:#3bd9bd;color:white;overflow:hidden;position:relative;background:radial-gradient(ellipse 80% 150% at 95% 0%,#146569,transparent),linear-gradient(107deg,#102433,#0d3440);border-radius:var(--ui-radius-card);padding:var(--ui-inset)}
.engine-card.xray{--tint:#7bbcff;background:radial-gradient(ellipse 80% 150% at 95% 0%,#255cc4,transparent),linear-gradient(108deg,#101e3d,#142e65)}
.engine-card:before{content:'';position:absolute;inset:0;pointer-events:none;background:radial-gradient(circle,#ffffff37 1px,transparent 1.35px) 0 0/10px 10px;mask-image:linear-gradient(115deg,transparent 49%,#0004 86%,#000b)}
.engine-card header,.engine-card .life,.core-metrics,.core-metrics b{display:flex;align-items:center;gap:12px;position:relative}
.engine-logo{display:grid;place-items:center;border-radius:12px;width:42px;height:42px;background:#ffffff16;box-shadow:inset 0 0 0 1px #fff2;color:var(--tint)}
.engine-card h2{font-size:1.24rem;color:inherit;line-height:1.2;margin:0 0 3px}
.engine-card header>div{min-width:0}
.engine-logo,.engine-card .life{flex-shrink:0}
.engine-card header>div,.core-metrics>div{overflow-wrap:anywhere;min-width:0}
.engine-card small{color:#d0e0ef;font-size:.78rem;overflow-wrap:anywhere}
.engine-card .life{gap:7px;color:#e1ebff;font-size:.8rem;padding:5px 10px;border-radius:20px;margin-inline-start:auto;background:#0002;line-height:1.4}
.life:before{content:'';width:7px;height:7px;border-radius:50%;background:#bbc6d3}
.life.live:before{background:#38efb3;box-shadow:0 0 0 4px #38efb324}
.core-metrics{margin-top:20px;border-top:1px solid #ffffff23;padding-top:15px;align-items:flex-start}
.core-metrics>div{flex:1;display:grid;gap:5px}
.core-metrics>div:last-child{flex:1.25}
.core-metrics strong{font-size:1.55rem;font-weight:550;line-height:1.2}
.core-metrics b{font-size:.95rem;font-weight:550;gap:5px;min-height:28px;line-height:1.2}
.core-metrics .fail{color:#ffcc85}
:root[data-surface=light] .engine-card {
  --tint:#007765; color:var(--ui-label);
  background:radial-gradient(ellipse 90% 132% at 98% 0%,#c8f5ed,transparent),linear-gradient(105deg,#fff,#effcfa);
  box-shadow:inset 0 0 0 1px #0b8b751f,var(--ui-shadow);
}
:root[data-surface=light] .engine-card.xray {
  --tint:#2058dc;
  background:radial-gradient(ellipse 90% 132% at 98% 0%,#cfdeff,transparent),linear-gradient(105deg,#fff,#f2f6ff);
  box-shadow:inset 0 0 0 1px #235af31f,var(--ui-shadow);
}
:root[data-surface=light] .engine-card::before { background:radial-gradient(circle,var(--tint) .9px,transparent 1.4px) 0 0/10px 10px; opacity:.34 }
:root[data-surface=light] .engine-card :is(.engine-logo,.life) {color:var(--tint);background:#ffffffc4;box-shadow:inset 0 0 0 1px #0b457716}
:root[data-surface=light] .engine-card .life.live::before {background:#009872}
:root[data-surface=light] .engine-card small {color:var(--ui-secondary)}
:root[data-surface=light] .core-metrics {border-color:var(--ui-separator)}
:root[data-surface=light] .core-metrics .fail {color:rgb(var(--v-theme-warning))}
.compatibility small,.muted{font-weight:450;color:var(--ui-secondary);font-size:.78rem}
.lookup{flex:0 1 236px}
.compatibility table{width:100%;border-collapse:collapse;text-align:start;table-layout:fixed;font-size:.86rem}
th,td{text-align:start;padding:10px 12px;border-bottom:1px solid var(--ui-separator);overflow-wrap:anywhere}
thead th{background:var(--ui-control);font-weight:550;color:var(--ui-secondary);font-size:.8rem}
th:first-child{width:19%}
th:nth-child(2),th:nth-child(3){width:16%}
tbody th{font-weight:590}
td:last-child{color:var(--ui-secondary);line-height:1.55}
.create,.manual{color:var(--ui-link);font-weight:550;text-decoration:none}
.create{display:inline-flex;align-items:center;gap:4px;border-radius:8px;padding:5px 9px;background:rgba(var(--v-theme-primary),.075)}
.create:hover{background:rgba(var(--v-theme-primary),.14)}
.manual{font-weight:450;font-size:.8rem}
@media(max-width:830px){
  .core-pair{grid-template-columns:minmax(0,1fr);gap:10px}
  .lookup{flex-basis:100%}
  tr{display:grid;grid-template-columns:1.35fr 1fr 1fr;align-items:center;border-bottom:1px solid var(--ui-separator);padding:7px 0}
  .compatibility :is(th,td){padding:5px 3px;width:auto;border:0;min-width:0;font-size:.8rem}
  thead th{background:none}
  thead th:last-child{display:none}
  td:last-child{grid-column:1/-1}
  .create{padding:4px}
}
@media(max-width:400px){
 .engine-card{padding:14px}
 .engine-card h2{font-size:1.04rem}
 .engine-card .life{font-size:.72rem;padding:4px 7px;max-width:40%}
 .engine-card header{gap:8px}.engine-logo{width:34px;height:34px}
 .core-metrics{gap:7px;margin-top:12px;padding-top:10px}
 .core-metrics small{font-size:.72rem}.core-metrics b{font-size:.82rem}
 .compatibility .lookup {min-width:0}
}
</style>
