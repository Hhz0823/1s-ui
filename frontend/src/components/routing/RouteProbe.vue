<template>
  <section class="probe">
    <div class="probe-title">
      <h3><v-icon icon="mdi-vector-polyline" size="19"/>{{t('flow.preview')}}</h3>
      <v-btn size="small" variant="text" :append-icon="more?'mdi-chevron-up':'mdi-chevron-down'" @click="more=!more">{{t('flow.moreSample')}}</v-btn>
    </div>
    <form @submit.prevent="preview">
      <div class="probe-row" :class="{'with-protocol':engine==='sing-box'}">
        <v-autocomplete v-model="entry" :items="entries" :label="t('flow.from')" :no-data-text="t('flow.noEntry')" hide-details/>
        <v-text-field v-model.trim="destination" :label="t('flow.sample')" autocomplete="off" maxlength="253" hide-details/>
        <v-text-field v-model.number="port" type="number" min="1" max="65535" :label="t('flow.ports')" hide-details/>
        <v-select v-model="network" :items="['tcp','udp']" :label="t('network')" hide-details/>
        <v-combobox v-if="engine==='sing-box'" v-model="protocol" clearable :items="['tls','dns','http','quic','ssh','stun','bittorrent','ntp']" :label="t('flow.protocol')" hide-details/>
        <v-btn type="submit" color="primary" variant="flat" :loading="busy" :disabled="!entries.length || disabled" prepend-icon="mdi-play">{{t('flow.run')}}</v-btn>
      </div>
      <div v-if="more" class="probe-more">
        <v-text-field v-model.trim="user" autocomplete="off" maxlength="256" :label="t('flow.user')" hide-details/>
        <v-text-field v-model.trim="source" autocomplete="off" :label="t('flow.source')" hide-details/>
        <v-text-field v-model.number="sourcePort" type="number" min="1" max="65535" :label="t('flow.sourcePort')" hide-details/>
      </div>
      <p>{{!entries.length?t('flow.noEntry'):t('flow.sampleHint')}}</p>
    </form>
    <v-alert v-if="error" density="compact" variant="tonal" type="error" class="mt-2">{{error}}</v-alert>
    <div v-if="result" class="verdict" aria-live="polite">
      <div class="path">
        <b>{{entry}}</b><v-icon icon="mdi-arrow-right" size="17"/>
        <v-chip label :color="result.state==='unknown'?'warning':'primary'" size="small">
          {{result.number?'#'+result.number:result.state==='final'?'':t('flow.generated')}} {{t('flow.'+result.state)}}
        </v-chip>
        <template v-if="result.state!=='unknown'"><v-icon icon="mdi-arrow-right" size="17"/><b>{{describe(result)}}</b></template>
        <v-btn v-if="result.number" color="primary" size="small" variant="text" @click="emit('locate',result.number)">{{t('flow.locate')}}</v-btn>
      </div>
      <details v-if="result.steps.length">
        <summary>{{t('flow.trace')}} · {{result.steps.length}}</summary>
        <ol><li v-for="(s,i) in result.steps" :key="i">
          <span>{{s.number?'#'+s.number:t('flow.generated')}}</span><strong>{{describe(s)}}</strong>
          <span>{{t('flow.'+s.state)}}</span>
        </li></ol>
      </details>
    </div>
  </section>
</template>

<script setup lang="ts">
import {computed,ref,onBeforeUnmount,watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {fetchBackendObject} from '@/utils/backend'
import type {Engine, FlowRule} from '@/utils/routing'
type Step = {number:number, state:string, action:string, outbound?:string}
const props=defineProps<{engine:Engine, route:FlowRule, entries:string[], revision:number|null, disabled:boolean}>()
const emit=defineEmits<{locate:[row:number],result:[row:number]}>()
const {t,te}=useI18n()
const entry=ref(props.entries[0]||''), destination=ref('example.org'), port=ref(443), network=ref('tcp')
const more=ref(false),protocol=ref('tls'),user=ref(''),source=ref(''),sourcePort=ref<number|null>(null)
const busy=ref(false),error=ref(''),result=ref<Step&{steps:Step[]}>()
const request=computed(()=>({revision:props.revision,core:props.engine,
  route:{rules:props.route.rules,final:props.route.final||undefined},
  sample:{inbound:entry.value,network:network.value,destination:destination.value,port:port.value,
    protocol:protocol.value||'',user:user.value,source:source.value,source_port:sourcePort.value||undefined}}))
let controller:AbortController | undefined
function clear(){
  controller?.abort()
  result.value=undefined
  error.value=''
  busy.value=false
  emit('result',0)
}
watch([request,()=>props.disabled],clear,{deep:true})
watch(()=>props.entries,list=>{ if (!list.includes(entry.value)) entry.value=list[0] || '' })
onBeforeUnmount(()=>controller?.abort())
const describe=(s:Step)=>s.outbound || (te('flow.'+s.action)?t('flow.'+s.action):s.action)
async function preview(){
  if (busy.value || props.disabled) return
  clear()
  if (!entry.value || !destination.value || !Number.isInteger(port.value) || port.value<1 || port.value>65535) {
    error.value=t('flow.sampleRequired')
    return
  }
  busy.value=true
  controller=new AbortController()
  const {signal}=controller
  try {
    const report=await fetchBackendObject<Step&{steps:Step[]}>('api/routing/preview',{method:'POST',body:JSON.stringify(request.value),signal})
    if (!signal.aborted) {
      result.value=report
      emit('result',report.number)
    }
  } catch(e){
    if (!signal.aborted) error.value=e instanceof Error?e.message:String(e)
  } finally { if (!signal.aborted) busy.value=false }
}
</script>

<style scoped>
.probe{border-radius:var(--ui-radius-card);border:1px solid var(--ui-separator);padding:14px 18px 16px;margin-block:12px 18px;
  background:linear-gradient(110deg,rgba(var(--v-theme-primary),.045),transparent 80%),var(--ui-surface); container-type:inline-size}
.probe-title,.probe h3,.path{display:flex;align-items:center;gap:9px;flex-wrap:wrap}
.probe-title{justify-content:space-between;margin-bottom:12px}
.probe h3{font-size:.96rem}
.probe h3 .v-icon,.path .v-icon{color:var(--ui-link)}
.probe-row,.probe-more{display:grid;gap:10px;align-items:center;grid-template-columns:minmax(160px,1.1fr) minmax(180px,1.6fr) 100px 110px auto}
.probe-row.with-protocol{grid-template-columns:minmax(150px,1.1fr) minmax(170px,1.45fr) 92px 102px 140px auto}
.probe-more{grid-template-columns:repeat(3,minmax(0,1fr));margin-top:10px}
.probe p,.verdict{font-size:.82rem;color:var(--ui-secondary);margin-top:10px}
.verdict{border-top:1px solid var(--ui-separator);padding-top:12px;overflow-wrap:anywhere}
.path b,.verdict strong{color:var(--ui-label)}
summary{margin-top:8px;cursor:pointer}
ol{list-style:none;padding:0;max-height:240px;overflow:auto}
li{display:grid;grid-template-columns:90px 1fr auto;gap:8px;padding-block:6px}
@container(max-width:865px){.probe-row,.probe-row.with-protocol,.probe-more{grid-template-columns:repeat(2,minmax(0,1fr))}.probe-row:not(.with-protocol)>*:last-child{grid-column:1/-1}}
@container(max-width:460px){.probe-row>*:nth-child(-n+2),.probe-more>*{grid-column:1/-1}}
</style>
