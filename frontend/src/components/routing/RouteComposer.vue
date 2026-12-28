<template>
  <v-dialog :model-value="true" max-width="700" scrollable @update:model-value="!$event && emit('close')">
    <v-card class="route-editor">
      <v-card-title class="d-flex align-center justify-space-between">
        <span>{{index<0?t('flow.newRule'):t('flow.ruleLabel',{n:index+1})}} <v-chip size="small" color="primary" class="ms-2">{{engine}}</v-chip></span>
        <v-btn icon="mdi-close" :aria-label="t('flow.close')" size="small" variant="text" @click="emit('close')"/>
      </v-card-title>
      <v-divider/>
      <v-card-text>
        <p v-if="isXray" class="xr-note">{{t(shared?'flow.xrShared':'flow.xrHint')}}</p>
        <div class="block">
          <h3><b>1</b>{{t('flow.scope')}}</h3>
          <v-autocomplete v-model="draft.inbound" multiple chips closable-chips :items="entries" :label="t('flow.from')"
            :placeholder="isXray?t('flow.needEntry'):t('flow.allIn')" :no-data-text="t('flow.noEntry')" hide-details/>
          <small v-if="!isXray">{{t('flow.scopeHint')}}</small>
        </div>
        <div class="block">
          <h3><b>2</b>{{t('flow.criteria')}}</h3>
          <div class="pair">
            <v-select v-model="draft.match" :label="t('flow.match')" :items="matches" hide-details/>
            <v-select :model-value="requiredNet || draft.network" @update:model-value="draft.network=$event"
              :label="t('network')" :items="networks" :disabled="!!requiredNet" hide-details/>
          </div>
          <v-textarea v-if="draft.match" v-model="draft.targets" rows="2" auto-grow max-rows="6" hide-details
            :label="t('flow.targets')+' · '+t('flow.split')" :placeholder="draft.match==='ip_cidr'?'192.0.2.0/24, 2001:db8::/32':'example.org, example.net'"/>
          <v-text-field v-model="draft.ports" :label="t('flow.ports')" placeholder="80, 443, 8000-8100" hide-details/>
          <small>{{t('flow.portHint')}}</small>
        </div>
        <div class="block">
          <h3><b>3</b>{{t('flow.dispatch')}}</h3>
          <div class="pair">
            <v-select v-model="draft.action" :items="actions" :label="t('flow.action')" hide-details/>
            <v-autocomplete v-if="draft.action==='route'" v-model="draft.outbound" :items="exitItems" :label="t('flow.to')" :no-data-text="t('flow.noExit')" hide-details/>
            <v-select v-if="index<0" v-model="at" :items="positions" :label="t('flow.position')" hide-details :class="{'span-row':draft.action==='route'}"/>
          </div>
          <small v-if="requiredNet">{{t('flow.networkOnly',{network:requiredNet.toUpperCase()})}}</small>
          <v-checkbox v-if="catchAll" v-model="confirmed" hide-details color="warning" :label="t('flow.catchAll')"/>
        </div>
        <v-alert v-if="attempted && result.issue" type="error" density="compact" variant="tonal" class="mt-3" role="alert">{{t('flow.'+result.issue)}}</v-alert>
      </v-card-text>
      <v-divider/>
      <v-card-actions>
        <v-btn variant="text" @click="emit('close')">{{t('flow.close')}}</v-btn><v-spacer/>
        <v-btn variant="flat" color="primary" :disabled="catchAll && !confirmed" @click="apply">{{t(index<0?'flow.addDraft':'flow.updateDraft')}}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {composeRule,draftFromRule,type Engine,type FlowRule} from '@/utils/routing'
const props=defineProps<{engine:Engine, shared?:boolean, index:number, initial:FlowRule, rules:FlowRule[], entries:string[], exits:FlowRule[]}>()
const emit=defineEmits<{close:[],apply:[rule:FlowRule,position:number]}>()
const {t}=useI18n()
const isXray=props.engine==='xray'
const draft=ref(draftFromRule(props.initial))
const attempted=ref(false),confirmed=ref(false)
const choices=(keys:string[])=>keys.map(value=>({value,title:t('flow.'+value)}))
const matches=[{value:'',title:t('flow.any')},...choices(['domain_suffix','domain','ip_cidr'])]
const networks=[{value:'',title:t('flow.allNets')},{value:'tcp',title:'TCP'},{value:'udp',title:'UDP'}]
const actions=choices(isXray?['route','direct','reject']:['route','reject'])
const exitItems=computed(()=>props.exits.map(o=>({value:o.tag,title:o.tag+' · '+o.type+(o.bridge?' · sing-box':'')})))
const requiredNet=computed(()=>{
  if(!isXray || draft.value.action!=='route') return ''
  const exit=props.exits.find(o=>o.tag===draft.value.outbound)
  return exit?.requiredNet || (exit?.type==='http'?'tcp':'')
})
const first=props.rules.findIndex(r=>!['sniff','hijack-dns','resolve','route-options'].includes(r.action))
const at=ref(props.index>=0 ? props.index : first<0 ? props.rules.length : first)
const positions=computed(()=>[...props.rules.map((r,i)=>({value:i,title:t('flow.before',{n:i+1})+' · '+(r.outbound || r.action || 'route')})),{value:props.rules.length,title:t('flow.last')}])
const result=computed(()=>composeRule({...draft.value,network:requiredNet.value || draft.value.network},props.engine,props.entries,props.exits.map(o=>o.tag)))
const catchAll=computed(()=>!!result.value.rule && !['inbound','network','port','port_range','domain','domain_suffix','ip_cidr'].some(k=>result.value.rule?.[k]))
watch(catchAll,()=>confirmed.value=false)
function apply(){
  attempted.value=true
  if (result.value.rule && (!catchAll.value || confirmed.value)) emit('apply',result.value.rule,at.value)
}
</script>
<style scoped>
.route-editor .v-card-text{padding:18px 24px 22px!important}
.xr-note,.block small{font-size:.8rem;color:var(--ui-secondary);line-height:1.6}
.xr-note{margin-bottom:14px}
.block{display:grid;gap:10px}
.block+.block{margin-top:18px}
.block h3{display:flex;align-items:center;gap:9px;font-size:.95rem;font-weight:600}
.block h3 b{display:grid;place-items:center;background:rgba(var(--v-theme-primary),.10);color:var(--ui-link);width:23px;height:23px;font-size:.8rem;border-radius:8px}
.block small{margin-top:-5px}
.pair{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:10px}
.span-row{grid-column:1/-1}
@media(max-width:599px){.route-editor .v-card-text{padding:14px!important}.pair{grid-template-columns:minmax(0,1fr)}}
</style>
