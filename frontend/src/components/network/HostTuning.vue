<script setup lang="ts">
import {computed,onBeforeUnmount,ref,watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {fetchBackendObject} from '@/utils/backend'
import {acceptsTune,bufferLimit,profiles,type TunePlan,type TuneServer,type TuneRequest,type TuneMode} from '@/utils/tuning'

type Result={server:TuneServer,plan?:TunePlan,error?:string}
const props=defineProps<{
  servers:TuneServer[],canWrite:boolean,batch?:boolean,locked?:boolean,
  request?:(target:number,req:TuneRequest)=>Promise<TunePlan>
}>()
const emit=defineEmits<{busy:[value:boolean],status:[value?:TunePlan],applied:[]}>()
const {t}=useI18n()
const tr=(key:string)=>t('networkCenter.'+key)
const tn=(key:string)=>tr('tune.'+key)
const selected=ref<number[]>([0])
const showUnavailable=ref(false)
const missing=computed(()=>props.servers.filter(s=>!s.available).length)
const chosen=computed(()=>props.servers.filter(s=>s.available&&(!props.batch||selected.value.includes(s.id))))
const profile=ref('adaptive')
const automatic=ref(false)
const mode=ref<TuneMode>('once')
const running=ref(false)
const busy=computed(()=>running.value||props.locked)
const results=ref<Result[]>([])
const phase=ref<TuneRequest['action']>('status')
const stamp=(v?:number)=>v?new Date(v*1000).toLocaleString():'—'
const pending=computed(()=>results.value.reduce((n,r)=>n+(r.plan?.rows.filter(i=>i.status==='change').length??0),0))
const state=computed(()=>results.value.length&&results.value.every(r=>r.plan?.mode===results.value[0].plan?.mode)
  ?results.value[0].plan?.mode:'mixed')
const eligible=(action:TuneMode)=>chosen.value.length>0&&results.value.length===chosen.value.length&&
  results.value.every(r=>acceptsTune(r.plan,action))
const confirming=computed(()=>phase.value==='preview'&&props.canWrite&&eligible(mode.value)&&results.value.every(r=>!!r.plan?.token))
const expires=computed(()=>Math.min(...results.value.map(r=>r.plan?.expires||Infinity)))
const expired=ref(false)
let timer:number|undefined
const ctrl=new AbortController()
function bbr(p:TunePlan) {
  if(p.congestion?.startsWith('bbr'))return tn('active')
  return p.bbr_module||p.algorithms?.some(a=>a.startsWith('bbr'))?tn('available'):tr('unavailable')
}
async function run(action:TuneRequest['action'],op:TuneMode=mode.value){
  if(running.value||ctrl.signal.aborted)return
  if(action!=='status'&&(props.locked||!props.canWrite||!eligible(op)))return
  if(action==='apply'&&(!confirming.value||expired.value))return
  const tokens=new Map(results.value.map(r=>[r.server.id,r.plan?.token]))
  const targets=chosen.value
  const next:Result[]=[]
  const strategy=profile.value
  clearTimeout(timer)
  expired.value=false
  running.value=true
  emit('busy',true)
  mode.value=op
  phase.value=action
  try{
    for (const server of targets) {
      if(ctrl.signal.aborted)break
      const req:TuneRequest={action,profile:strategy}
      if(action!=='status')req.mode=op
      if(action==='apply')req.token=tokens.get(server.id)
      try{
        const plan=props.request?await props.request(server.id,req):
          await fetchBackendObject<TunePlan>('api/network-center/tuning',{signal:ctrl.signal,method:'POST',
            body:JSON.stringify({target:server.id,...req})})
        if(!plan||!Array.isArray(plan.rows)||!plan.mode||action==='preview'&&!plan.token)throw Error(tr('unavailable'))
        next.push({server,plan})
      }catch(e){next.push({server,error:e instanceof Error?e.message:String(e)})}
    }
    if(ctrl.signal.aborted)return
    results.value=next
    if(action==='preview'){
      const ms=Number.isFinite(expires.value)?expires.value*1000-Date.now():300000
      timer=window.setTimeout(()=>expired.value=true,Math.max(0,Math.min(ms,300000)))
    }else{
      emit('status',next[0]?.plan)
      if(action==='apply'&&next.some(r=>r.plan))emit('applied')
    }
  }finally{running.value=false;emit('busy',false)}
}
watch([()=>chosen.value.map(s=>s.id).join(','),profile],()=>{
  results.value=[]
  void run('status')
},{immediate:true})
watch(()=>props.canWrite,()=>{if(phase.value==='preview')void run('status')})
onBeforeUnmount(()=>{ctrl.abort();clearTimeout(timer)})
defineExpose({refresh:()=>run('status'), invalidate:()=>{if(phase.value==='preview')void run('status')}})
</script>

<template>
  <div class="host-tune" :aria-busy="running">
    <div class="tune-header">
      <div><h2>{{tr('tuning')}}</h2><p>{{tr('tuningHint')}}</p></div>
      <v-btn variant="tonal" prepend-icon="mdi-refresh" :disabled="!chosen.length||busy" :loading="running&&phase==='status'" @click="run('status')">{{tr(confirming?'cancelPreview':'refresh')}}</v-btn>
    </div>
    <fieldset v-if="batch" :disabled="busy||confirming">
      <legend>{{tr('targets')}}</legend>
      <div class="target-grid">
        <label v-for="server in servers.filter(s=>s.available||showUnavailable)" :key="server.id" :class="{unavailable:!server.available,selected:selected.includes(server.id)}">
          <input v-model="selected" type="checkbox" :value="server.id" :disabled="!server.available">{{server.name}}
        </label>
        <button v-if="missing" type="button" :aria-expanded="showUnavailable" @click="showUnavailable=!showUnavailable">{{tr('unavailable')}} · {{missing}} <v-icon :icon="showUnavailable?'mdi-chevron-up':'mdi-chevron-down'" size="17"/></button>
      </div>
      <p v-if="servers.length>1">{{tr('secure')}}</p>
    </fieldset>
    <p v-if="!chosen.length">{{tr('selectServer')}}</p>
    <template v-else>
      <div v-if="!state||state==='off'||!results.length" class="strategy">
        <div class="strategy-list" role="group" :aria-label="tr('profile')">
          <button v-for="option in profiles" :key="option" type="button" :disabled="busy||confirming"
            :aria-pressed="profile===option" @click="profile=option">{{tn(option)}}</button>
        </div>
        <p v-if="profile==='bbr'">{{tn('bbrHint')}}</p>
      </div>
      <div class="progress"><v-progress-linear v-if="running" color="primary" indeterminate height="2"/></div>
      <p v-if="state==='mixed'&&results.length>1" role="status">{{tn('multiple')}}</p>
      <section class="plan" v-for="({server,plan,error}) in results" :key="server.id">
        <div class="tune-header">
          <h3><v-icon icon="mdi-server-outline" size="18"/> {{server.name}}</h3>
          <span v-if="plan" class="tune-badge" :class="{active:plan.mode!=='off'}">{{plan.mode==='once'?tn('saved'):tn(plan.mode)}}</span>
        </div>
        <p v-if="error" role="alert" class="notice">{{error}}</p>
        <template v-else-if="plan">
          <p v-if="phase==='apply'&&!running" role="status" class="success">{{tr('applied')}} · {{tn(mode)}}</p>
          <div class="host-stats">
            <div>TCP<b dir="ltr">{{plan.congestion||'—'}}</b></div>
            <div>BBR<b :class="{success:plan.congestion?.startsWith('bbr')}">{{bbr(plan)}}</b></div>
            <div>{{tr('sysctl.default_qdisc')}}<b dir="ltr">{{plan.qdisc||'—'}}</b></div>
            <div>{{tr('memory')}}<b dir="ltr">{{plan.memory?Math.round(plan.memory/1048576)+' MiB':'—'}}</b></div>
          </div>
          <div class="context"><span>{{tr('profile')}} · <strong>{{tn(plan.profile)}}</strong></span><span dir="ltr">TCP {{plan.tcp}} · UDP {{plan.udp}}</span></div>
          <p v-if="!plan.supported" class="notice">{{tn(plan.reason||'unavailable')}}</p>
          <p v-if="plan.last_error&&plan.reason!=='invalid_snapshot'" class="notice">{{plan.last_error}}</p>
          <p v-if="plan.bbr_module&&plan.rows.some(row=>row.key.endsWith('congestion_control')&&row.status==='change')" class="notice">{{tn('load')}}</p>
          <details v-if="plan.rows.length" :open="phase==='preview'||plan.rows.length<=2" class="parameter-list">
            <summary>{{tn('details')}} · {{plan.rows.length}} <span v-if="plan.rows.some(r=>r.status==='change')">{{tn('change')}} {{plan.rows.filter(r=>r.status==='change').length}}</span></summary>
            <div class="diff">
            <div class="tune-label"><span>sysctl</span><span>{{tn('current')}}</span><span>{{tn('new')}}</span></div>
            <div v-for="row in plan.rows" :key="row.key" :class="{changed:row.status==='change'}">
              <span><bdi>{{row.key}}</bdi><small>{{tr('sysctl.'+row.key.split('.').pop())}} · {{tn(row.status)}}</small></span>
              <bdi>{{row.current||'—'}}<small>{{bufferLimit(row.key,row.current)}}</small></bdi>
              <bdi>{{row.target||'—'}}<small>{{bufferLimit(row.key,row.target)}}</small></bdi>
            </div>
            </div>
          </details>
          <p v-if="plan.last_check">{{tr('lastCheck')}} {{stamp(plan.last_check)}} <span v-if="plan.next_check"> · {{tr('nextCheck')}} {{stamp(plan.next_check)}}</span></p>
          <p v-if="plan.mode!=='off'">{{tr('safeRestore')}}</p>
        </template>
      </section>
      <div v-if="confirming" class="confirm" role="status">
        <div v-if="expired">{{tn('expired')}}</div>
        <template v-else>
          <b>{{tn('beforeApply')}} · {{tn(mode)}}</b>
          <p>{{t('networkCenter.confirmTune',{servers:chosen.length,count:pending})}}</p>
          <p v-if="Number.isFinite(expires)">{{tn('expires')}} {{stamp(expires)}}</p>
          <p>{{tn(mode+'Hint')}}</p>
        </template>
        <div class="actions">
          <v-btn variant="outlined" :disabled="busy" @click="run('status')">{{tr('cancelPreview')}}</v-btn>
          <v-btn v-if="!expired" color="primary" prepend-icon="mdi-check" :loading="running" :disabled="busy" @click="run('apply')">{{tr('confirmApply')}}</v-btn>
        </div>
      </div>
      <p v-else-if="!canWrite">{{request?tn('noPermission'):tr('readOnly')}}</p>
      <div v-else-if="state==='off'&&results.some(r=>r.plan?.supported)" class="tune-header controls">
        <template v-if="eligible('once')">
          <div>
            <label><input type="checkbox" v-model="automatic" :disabled="busy">{{tn('auto')}}</label>
            <p>{{tn(automatic?'autoHint':'onceHint')}}</p>
          </div>
          <v-btn color="primary" prepend-icon="mdi-tune-variant" :disabled="busy" :loading="running&&phase==='preview'" @click="run('preview',automatic?'auto':'once')">{{profile==='bbr'?tn('enable'):tn('start')}} · {{pending}}</v-btn>
        </template>
        <p v-else>{{results.every(r=>r.plan?.rows.every(row=>row.status==='keep'))?tn('ready'):tr('noEligible')}}</p>
      </div>
      <div v-else-if="state==='auto'||state==='once'" class="actions">
        <v-btn v-if="eligible('restore')" color="warning" variant="tonal" :disabled="busy" @click="run('preview','restore')">{{tn('restore')}}</v-btn>
        <v-btn v-if="eligible('pause')" color="primary" variant="tonal" :disabled="busy" @click="run('preview','pause')">{{tn('pause')}}</v-btn>
        <v-btn v-if="eligible('resume')" color="primary" variant="tonal" :disabled="busy" @click="run('preview','resume')">{{tn('resume')}}</v-btn>
      </div>
    </template>
  </div>
</template>

<style scoped>
.host-tune{container-type:inline-size;display:grid;grid-template-columns:minmax(0,1fr);min-width:0;gap:14px;padding:clamp(14px,2vw,22px);background:var(--ui-surface);border:1px solid var(--ui-separator);border-radius:16px;color:var(--ui-label);line-height:1.5}
.host-tune h2,.host-tune h3,.host-tune p{margin:0;line-height:1.55}
.host-tune h2{font-weight:630;font-size:1.08rem}
.host-tune h3{display:flex;align-items:center;gap:7px;font-size:.94rem;font-weight:610;overflow-wrap:anywhere}
.host-tune p,.context,.diff .tune-label,.diff small{font-size:.79rem;color:var(--ui-secondary);overflow-wrap:anywhere}
.tune-header,.actions,.context,.target-grid{display:flex;align-items:center;gap:9px;flex-wrap:wrap}
.tune-header,.context{justify-content:space-between}
.tune-header>div{flex:1 1 225px}
.actions{justify-content:flex-end}
fieldset{min-width:0;border:0;padding:0}
legend{font-size:.86rem;font-weight:560;margin-bottom:8px}
.target-grid{max-height:186px;overflow:auto;margin-bottom:5px}
.target-grid label,.target-grid button,.controls label{display:inline-flex;align-items:center;gap:7px;font-size:.85rem;cursor:pointer;overflow-wrap:anywhere}
.target-grid label,.tune-badge{padding:5px 10px;border-radius:8px;background:var(--ui-control);border:1px solid transparent}
.target-grid .selected{color:var(--ui-link);border-color:currentColor}
.target-grid .unavailable{opacity:.65;cursor:default}
.host-tune input{width:16px;height:16px;accent-color:var(--ui-accent);flex:none}
.strategy-list{display:flex;flex-wrap:wrap;padding:4px;border-radius:12px;background:var(--ui-control);gap:4px}
.strategy-list button{flex:1 1 85px;padding:8px 7px;border-radius:9px;font-weight:560;font-size:.85rem;color:var(--ui-secondary);line-height:1.35}
.strategy-list button[aria-pressed=true]{background:var(--ui-surface);box-shadow:0 1px 5px #152d4814;color:var(--ui-link)}
.strategy-list button:focus-visible,.host-tune input:focus-visible{outline:2px solid var(--ui-link);outline-offset:1px}
@media(hover:hover){.strategy-list button:enabled:hover{color:var(--ui-link)}}
.strategy p,.confirm .actions{margin-top:10px}
.progress{height:2px;margin-block:-8px}
.plan{display:grid;grid-template-columns:minmax(0,1fr);gap:11px}
.plan+.plan{border-top:1px solid var(--ui-separator);padding-top:14px}
.tune-badge{font-size:.75rem;padding:3px 9px}
.active,.host-tune .success{color:rgb(var(--v-theme-success))}
.host-tune .notice,.confirm{padding:10px 13px;border-radius:10px;background:rgba(var(--v-theme-primary),.065);color:var(--ui-label)}
.host-stats{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:1px;border-radius:12px;background:var(--ui-separator);overflow:hidden}
.host-stats>div{background:var(--ui-control);padding:11px 14px;color:var(--ui-secondary);font-size:.76rem;overflow-wrap:anywhere}
.host-stats b{display:block;color:var(--ui-label);font-weight:610;font-size:1rem;margin-top:3px}
.context strong{color:var(--ui-label)}
.parameter-list>summary{cursor:pointer;font-size:.85rem;font-weight:560;padding-block:7px;line-height:1.55;min-height:36px;list-style-position:inside}
.parameter-list>summary span{margin-inline-start:9px;color:var(--ui-link);font-size:.8rem}
.parameter-list>summary:focus-visible{outline:2px solid var(--ui-link);outline-offset:1px}
.diff>div{display:grid;grid-template-columns:minmax(0,1.55fr) repeat(2,minmax(0,1fr));align-items:center;gap:10px;border-bottom:1px solid var(--ui-separator);padding:9px 6px;line-height:1.5}
.diff .tune-label{padding-block:5px}
.diff small{display:block;font-family:var(--ui-font)}
.diff small:empty{display:none}
.diff bdi{direction:ltr;font:12px/1.6 ui-monospace,monospace;overflow-wrap:anywhere}
.changed>bdi:last-child,.changed small{color:var(--ui-link);font-weight:560}
@container(max-width:560px){
 .host-stats{grid-template-columns:1fr 1fr}
 .diff>div{grid-template-columns:1fr 1fr;padding:9px 0;gap:4px}
 .diff>div>span:first-child{grid-column:1/-1;display:flex;flex-wrap:wrap;justify-content:space-between;gap:2px 6px}
 .diff bdi{font-size:11px}.strategy-list button{flex-basis:28%;font-size:.8rem}
}
</style>
