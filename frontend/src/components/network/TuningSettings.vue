<script setup lang="ts">
import {computed, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {useRoute,useRouter} from 'vue-router'
import HostTuning from './HostTuning.vue'
import HttpUtils from '@/plugins/httputil'
import {fetchBackendObject} from '@/utils/backend'
import {copyText} from '@/utils/clipboard'
import {remoteTuner, type TunePlan, type TuneServer} from '@/utils/tuning'
import type {AgentNode} from '@/types/agents'

type Access={monitor:boolean,target:number,expires_at:number,code?:string}
const props=defineProps<{control:boolean,writable:boolean}>()
const emit=defineEmits<{bind:[]}>()
const route=useRoute(),router=useRouter()
const {t}=useI18n()
const tn=(k:string)=>t('networkCenter.tune.'+k)
const peers=ref<TuneServer[]>([])
const servers=computed(()=>[{id:0,name:t('networkCenter.local'),available:true},...peers.value])
const target=computed(()=>{
  const value=route.query.target
  if(value===undefined)return 0
  return typeof value==='string'&&/^\d+$/.test(value)?Number(value):NaN
})
const server=computed(()=>servers.value.find(s=>s.id===target.value&&s.available))
const working=ref(false),loading=ref(false),saving=ref(false),writing=ref(false)
const locked=computed(()=>working.value||loading.value||saving.value||writing.value)
const error=ref(''),accessError=ref(''),access=ref<Access>(),copied=ref(false)
const alive=new AbortController()
const safe=window.isSecureContext
const host=ref<InstanceType<typeof HostTuning>>()
const live=ref<TunePlan>()
const algo=ref(''),queue=ref(''),manualError=ref('')
const options=computed(()=>{
  const supported=new Set(live.value?.algorithms)
  if(live.value?.bbr_module)supported.add('bbr')
  return ['cubic','bbr','bbr2','bbr3','bbrplus','bbr2plus'].filter(s=>supported.has(s))
})
function pick(id:number){
  void router.replace({query:{...route.query,tab:'t5',target:id?String(id):undefined}})
}
function setLive(plan?:TunePlan){
  live.value=plan
  algo.value=queue.value=manualError.value=''
}
async function refresh(){
  if(loading.value)return
  loading.value=true
  error.value=''
  peers.value=[]
  setLive()
  try{
    if(props.control){
      const nodes=await fetchBackendObject<AgentNode[]>('api/agents',{signal:alive.signal})
      peers.value=(nodes||[]).map(remoteTuner)
    }
  }catch(e){error.value=String(e)}
  finally{loading.value=false}
}
let expiry:number|undefined
async function authorize(action:'status'|'issue'|'revoke'){
  if(saving.value)return
  const id=target.value
  if(action==='issue'&&(!server.value||!safe||!props.writable))return
  saving.value=true
  accessError.value=''
  copied.value=false
  try{
    const grant=await fetchBackendObject<Access>('api/network-center/tuning/access',{
      method:'POST',signal:alive.signal,body:JSON.stringify({target:action==='issue'?id:0,action})})
    if(alive.signal.aborted)return
    if(id!==target.value)delete grant.code
    access.value=grant
    clearTimeout(expiry)
    if(grant.expires_at)expiry=window.setTimeout(()=>{access.value={monitor:grant.monitor,target:0,expires_at:0}},Math.max(0,grant.expires_at*1000-Date.now()))
  }catch(e){accessError.value=String(e)}
  finally{saving.value=false}
}
async function copy(){
  if(!access.value?.code)return
  try{await copyText(access.value.code);copied.value=true}catch{accessError.value=t('failed')}
}
async function applyCustom(){
  if(!props.writable||target.value!==0||locked.value||!live.value?.supported||live.value.mode!=='off')return
  if(!window.confirm(tn('verify')+'\nTCP  '+(algo.value||tn('unchanged'))+'   ·   '+(queue.value||tn('unchanged'))))return
  writing.value=true
  manualError.value=''
  try{
    const msg=await HttpUtils.post('api/setSysctl',{congestionAlgo:algo.value,qdisc:queue.value})
    if(msg.success)await host.value?.refresh()
    else manualError.value=msg.msg||t('failed')
  }catch(e){manualError.value=String(e)}
  finally{writing.value=false}
}
watch(target,()=>{setLive();copied.value=false;if(access.value)delete access.value.code})
watch(()=>props.control,refresh,{immediate:true})
onMounted(()=>authorize('status'))
onBeforeUnmount(()=>{clearTimeout(expiry);alive.abort()})
</script>
<template>
  <div class="tune-settings">
    <div class="server-picker" v-if="peers.length||target!==0||error">
      <v-select :model-value="server?.id" :items="servers.map(s=>({title:s.name+(s.available?'':' · '+t('networkCenter.unavailable')),value:s.id,props:{disabled:!s.available}}))"
        :label="tn('remote')" hide-details :disabled="locked" @update:model-value="pick"/>
      <v-btn :aria-label="tn('reload')" :title="tn('reload')" icon="mdi-refresh" size="small" variant="text" :loading="loading" :disabled="locked" @click="refresh"/>
      <v-btn v-if="peers.length" variant="tonal" :disabled="locked" to="/network-center?tab=tuning">{{tn('batch')}}</v-btn>
    </div>
    <v-alert v-if="error" type="warning" variant="tonal" density="compact">{{error}}</v-alert>
    <v-progress-linear v-if="loading" indeterminate/>
    <HostTuning v-else-if="server" :key="server.id" ref="host" :servers="[server]" :can-write="writable" :locked="writing||saving"
      @busy="working=$event" @status="setLive"/>
    <v-alert v-else type="warning" variant="tonal">{{tn('notFound')}}</v-alert>
    <section v-if="writable||access?.expires_at" class="authorization">
      <h3><v-icon icon="mdi-laptop" size="20"/>{{tn('desktop')}}</h3>
      <p>{{tn('how')}}</p>
      <p v-if="access?.expires_at" role="status">{{servers.find(s=>s.id===access?.target)?.name||'#'+access.target}} · {{tn('until')}} {{new Date(access.expires_at*1000).toLocaleString()}}</p>
      <div v-if="access?.code" class="grant">
        <v-text-field dir="ltr" :model-value="access.code" :label="tn('key')" readonly type="password" autocomplete="one-time-code" hide-details/>
        <v-btn prepend-icon="mdi-content-copy" variant="tonal" color="primary" @click="copy">{{tn(copied?'copied':'copy')}}</v-btn>
      </div>
      <p v-if="access?.code">{{tn('codeHidden')}}</p>
      <p v-if="access&&!access.monitor">{{tn('needsKey')}}</p>
      <p v-else-if="!safe">{{tn('untrusted')}}</p>
      <p v-if="accessError" role="alert" class="text-error">{{accessError}}</p>
      <div class="grant">
        <v-btn v-if="access&&!access.monitor" color="primary" variant="tonal" @click="emit('bind')">{{tn('link')}}</v-btn>
        <v-btn v-else-if="!access" variant="text" :loading="saving" @click="authorize('status')">{{t('networkCenter.refresh')}}</v-btn>
        <v-btn v-else-if="writable" variant="tonal" color="primary" :disabled="locked||!safe||!server||!live?.supported" @click="authorize('issue')">{{tn(access.expires_at?'issued':'issue')}}</v-btn>
        <v-btn v-if="access?.expires_at" color="error" variant="text" :disabled="locked" @click="authorize('revoke')">{{tn('revoke')}}</v-btn>
      </div>
    </section>
    <details v-if="writable&&target===0&&live?.supported&&live.mode==='off'" class="manual">
      <summary>{{tn('custom')}} · {{t('setting.congestion')}}</summary>
      <div class="grant">
        <v-select v-model="algo" :items="[{title:tn('unchanged'),value:''},...options]" :label="t('setting.bbrVersion')" hide-details :disabled="locked"/>
        <v-select v-model="queue" :items="[{title:tn('unchanged'),value:''},'fq','cake']" :label="t('setting.qdisc')" hide-details :disabled="locked"/>
        <v-btn color="primary" variant="tonal" :loading="writing" :disabled="locked||(!algo&&!queue)" @click="applyCustom">{{t('setting.applySysctl')}}</v-btn>
      </div>
      <p v-if="manualError" class="text-error" role="alert">{{manualError}}</p>
    </details>
  </div>
</template>
<style scoped>
.tune-settings,.authorization{display:grid;grid-template-columns:minmax(0,1fr);gap:14px}
.authorization,.manual{padding:18px 20px;border:1px solid var(--ui-separator);border-radius:16px;background:var(--ui-surface);gap:9px}
.authorization h3,.server-picker,.grant{display:flex;align-items:center;gap:9px;flex-wrap:wrap}
.authorization h3,.manual summary{font-size:.97rem;font-weight:600;line-height:1.5}
.manual summary{cursor:pointer}
.grant .v-input,.server-picker .v-input{flex:1 1 180px;min-width:0}
.manual .grant{margin-top:15px}
.tune-settings p{font-size:.82rem;color:var(--ui-secondary);line-height:1.6;overflow-wrap:anywhere;margin:0}
</style>
