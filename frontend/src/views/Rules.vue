<template>
  <RouteComposer v-if="composer" :shared="store.routing?.shared" :engine="engine" :rules="rules" :entries="inboundTags" :exits="exits"
    :initial="composer.initial" :index="composer.index" @close="composer=null" @apply="applyQuick"/>
  <RuleVue v-if="ruleModal.visible" v-model="ruleModal.visible" :index="ruleModal.index" :data="ruleModal.data"
    :clients="clients" :inTags="inboundTags" :outTags="outboundTags" :rsTags="rulesetTags" @close="closeRuleModal" @save="saveRuleModal"/>
  <RulesetVue v-if="rulesetModal.visible" v-model="rulesetModal.visible" :index="rulesetModal.index" :data="rulesetModal.data"
    :outTags="outboundTags" @close="closeRulesetModal" @save="saveRulesetModal"/>
  <RuleImport v-if="importRulesModal.visible" :engine="engine" v-model="importRulesModal.visible" :existingRulesCount="rules.length"
    :existingRulesetsCount="rulesets.length" :existingRulesetTags="rulesetTags" @save="saveImportRule" @close="closeImportRule"/>
  <RulesetImport v-if="importRulesetsModal.visible" v-model="importRulesetsModal.visible" :outTags="outboundTags"
    :rsTags="rulesetTags" @save="saveImportRulesets" @close="closeImportRulesets"/>
  <DeleteConfirm v-model="deleteDialog.visible" :target="deleteDialog.target" @confirm="confirmDelete"/>
  <v-dialog v-model="review" max-width="530" :persistent="busy">
    <v-card>
      <v-card-title>{{t('flow.confirm')}}</v-card-title>
      <v-card-text>
        <div class="review-row"><b>{{engine}}</b><span>r{{revision}}</span></div>
        <div v-for="change in changes" :key="change.key" class="review-row">
          <span>{{change.key}}</span><strong>{{change.value}}</strong>
        </div>
        <v-alert v-if="warnings" type="warning" density="compact" variant="tonal" class="mt-3">{{t('flow.warnings',{n:warnings})}}</v-alert>
        <p class="mt-4">{{stale?t('flow.changed'):t('flow.reviewHint')}}</p>
      </v-card-text>
      <v-card-actions>
        <v-btn :disabled="busy" @click="review=false">{{t('flow.close')}}</v-btn><v-spacer/>
        <v-btn color="primary" variant="flat" :loading="busy" :disabled="stale||!!errors||!dirty" @click="applySave">{{t('flow.verify')}}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
  <v-dialog v-model="jsonEditor.visible" max-width="680">
    <v-card>
      <v-card-title>{{t('flow.raw')}} · #{{jsonEditor.index+1}}</v-card-title>
      <v-card-text>
        <v-textarea v-model="jsonEditor.text" rows="14" :error-messages="jsonEditor.issue" @update:model-value="jsonEditor.issue=''" spellcheck="false" class="mono-json"/>
      </v-card-text>
      <v-card-actions><v-btn @click="jsonEditor.visible=false">{{t('flow.close')}}</v-btn><v-spacer/>
        <v-btn color="primary" variant="flat" @click="applyJSON">{{t('flow.updateDraft')}}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <div class="route-desk">
    <div class="draft-bar" :class="{dirty}">
      <div class="core-picker" role="group" :aria-label="t('flow.chooseCore')">
        <button v-for="core in engines" :key="core" type="button" :aria-pressed="engine===core" @click="selectEngine(core)">
          <span class="core-dot"/>{{core==='xray'?'Xray':core}} <span>{{(core===engine?rules.length:core==='xray'?store.routing?.xray.length:store.config.route?.rules?.length)||0}}</span>
        </button>
      </div>
      <div class="draft-tools">
        <span class="draft-state" :class="{alert:dirty||stale}"><v-icon :icon="dirty||stale?'mdi-pencil-outline':'mdi-check-circle-outline'" size="16"/>
          {{t(dirty||stale?'flow.changes':'flow.saved')}} <small>r{{revision}}</small></span>
        <Button size="icon-sm" variant="ghost" :disabled="!canUndo||busy" :title="t('flow.undo')" :aria-label="t('flow.undo')" @click="step(-1)"><Icons.Undo2/></Button>
        <Button size="icon-sm" variant="ghost" :disabled="!canRedo||busy" :title="t('flow.redo')" :aria-label="t('flow.redo')" @click="step(1)"><Icons.Redo2/></Button>
        <Button v-if="dirty" size="icon-sm" variant="ghost" :title="t('flow.reset')" :aria-label="t('flow.reset')" @click="reload"><Icons.RotateCcw/></Button>
        <Button :variant="dirty?'default':'outline'" :disabled="busy||!dirty||stale||!!errors" :aria-busy="busy" @click="review=true">
          <Icons.LoaderCircle v-if="busy" class="cn:motion-safe:animate-spin"/><Icons.Save v-else/>{{t('actions.save')}}
        </Button>
      </div>
    </div>
    <v-alert v-if="stale" type="warning" variant="tonal" class="my-3">{{t('flow.changed')}}
      <v-btn size="small" variant="text" @click="reload">{{t('flow.refresh')}}</v-btn>
    </v-alert>
    <v-alert v-if="message" type="warning" variant="tonal" class="my-3" closable @click:close="message=''">{{message}}</v-alert>
    <div class="subnav">
      <div class="route-tabs">
        <button type="button" :aria-pressed="pane==='rules'" @click="pane='rules'">{{t('flow.rules')}}</button>
        <button v-if="!xr" type="button" :aria-pressed="pane==='sets'" @click="pane='sets'">{{t('rule.ruleset')}} <small>{{rulesets.length}}</small></button>
        <button v-if="!xr" type="button" :aria-pressed="pane==='defaults'" @click="pane='defaults'">{{t('flow.defaults')}}</button>
      </div>
      <v-btn v-if="store.routing" color="primary" :variant="probe?'tonal':'text'" size="small" prepend-icon="mdi-vector-polyline"
        :aria-expanded="probe" @click="probe=!probe; highlighted=0">{{t('flow.preview')}}</v-btn>
    </div>
    <RouteProbe v-if="probe" :key="engine" :engine="engine" :route="route" :entries="sampleEntries" :revision="revision"
      :disabled="stale||!!errors" @result="highlighted=$event" @locate="locate"/>
    <p v-if="xr" class="engine-tip">{{t(store.routing?.shared?'flow.xrShared':'flow.xrHint')}}</p>
    <template v-if="pane==='rules'">
      <ListToolbar v-model="query" :search-label="t('flow.search')" class="route-tools">
        <Button @click="openQuick()"><Icons.Plus/>{{t('flow.newRule')}}</Button>
        <Button v-if="!xr" variant="outline" @click="showRuleModal(-1)"><Icons.SlidersHorizontal/>{{t('flow.advanced')}}</Button>
        <Button variant="outline" @click="showImportRule"><Icons.Upload/>{{t('list.import')}}</Button>
        <Button variant="outline" :title="t('flow.exportHint')" :disabled="!rules.length&&!rulesets.length" @click="exportRules"><Icons.Download/>{{t('flow.export')}}</Button>
      </ListToolbar>
      <div class="rule-info">
        <span v-if="!xr">{{t('flow.routingHint')}}</span>
        <v-chip v-if="scope" size="small" color="primary" closable @click:close="scope=null">{{scope.tag}}</v-chip>
        <v-chip v-if="warnings||errors" size="small" :variant="issuesOnly?'flat':'tonal'" :color="errors?'error':'warning'" @click="issuesOnly=!issuesOnly">
          {{errors?t('flow.errors',{n:errors}):t('flow.warnings',{n:warnings})}}
          <v-icon :icon="issuesOnly?'mdi-close':'mdi-filter-outline'" end/>
        </v-chip>
        <span v-else class="ref-ok"><v-icon size="15" icon="mdi-check-decagram-outline"/> {{t('flow.noIssue')}}</span>
      </div>
      <section class="route-table" :aria-label="t('flow.rules')">
        <div class="r-grid table-labels">
          <span>{{t('flow.priority')}}</span><span>{{t('flow.from')}}</span><span>{{t('list.conditions')}}</span>
          <span>{{t('flow.action')}} / {{t('flow.to')}}</span><span>{{t('list.actions')}}</span>
        </div>
        <div v-if="!ruleRows.length" class="no-rules">
          <v-icon icon="mdi-vector-polyline" size="29"/> {{t('flow.noResults')}}
          <v-btn v-if="rules.length" size="small" variant="text" color="primary" @click="clearFilters">{{t('flow.clear')}}</v-btn>
          <v-btn v-else size="small" variant="text" color="primary" @click="openQuick()">{{t('flow.newRule')}}</v-btn>
        </div>
        <article v-for="row in ruleRows" :key="row.index" v-bind="ruleRowProps({item:row})"
          :id="'rule-'+(row.index+1)" class="r-grid r-item" :class="{marked:highlighted===row.index+1}">
          <div class="r-order">
            <v-icon v-if="!noDrag" class="drag" icon="mdi-drag-vertical" size="17"/>
            <b>{{String(row.index+1).padStart(2,'0')}}</b>
            <v-btn variant="text" size="x-small" icon="mdi-arrow-up" :disabled="!row.index" :title="t('list.moveUp')" :aria-label="t('list.moveUp')" @click="moveRule(row.index,row.index-1)"/>
            <v-btn variant="text" size="x-small" icon="mdi-arrow-down" :disabled="row.index===rules.length-1" :title="t('list.moveDown')" :aria-label="t('list.moveDown')" @click="moveRule(row.index,row.index+1)"/>
          </div>
          <div class="r-entries">
            <span class="r-primary" :title="row.entries.join(', ')">{{row.entries[0] || (row.rule.type==='logical'?t('rule.logical'):t('flow.allIn'))}}</span>
            <span v-if="row.entries.length>1" class="more-values">+{{row.entries.length-1}}</span>
            <small v-if="row.rule.invert" class="r-warning">{{t('rule.invert')}}</small>
          </div>
          <div class="r-match" :title="row.summary">
            <div v-if="row.rule.type==='logical'" class="logical"><b>{{row.rule.mode?.toUpperCase()}}</b> {{row.summary}}</div>
            <span v-else-if="!row.parts.length" class="muted">{{t('flow.always')}}</span>
            <template v-else>
              <span v-for="part in row.parts.slice(0,3)" :key="part.id" class="condition" :title="part.full">
                <small>{{part.key}}</small><span>{{part.text}}</span><em v-if="part.count>1">+{{part.count-1}}</em>
              </span>
              <small v-if="row.parts.length>3" :title="row.summary">+{{row.parts.length-3}}</small>
            </template>
            <div v-if="row.issue || row.covered" :class="row.issue?'r-error':'r-warning'">
              <v-icon icon="mdi-alert-circle-outline" size="14"/> {{row.issue?t('flow.'+row.issue):t('flow.covered',{n:row.covered})}}
            </div>
          </div>
          <div class="r-to">
            <span class="act" :class="actionClass(row.rule.action)">{{actionText(row.rule.action)}}</span>
            <b v-if="row.rule.outbound" :title="row.rule.outbound">{{row.rule.outbound}}</b>
          </div>
          <div class="r-controls">
            <v-btn variant="text" size="small" color="primary" @click="editRule(row.index)">{{t('actions.edit')}}</v-btn>
            <v-menu location="bottom end">
              <template #activator="{props}"><v-btn v-bind="props" icon="mdi-dots-horizontal" size="small" variant="text" :aria-label="t('ops.more')"/></template>
              <v-list density="compact" nav>
                <v-list-item prepend-icon="mdi-content-copy" :title="t('flow.clone')" @click="duplicate(row.index)"/>
                <v-list-item v-if="!xr" prepend-icon="mdi-tune" :title="t('flow.advanced')" @click="showRuleModal(row.index)"/>
                <v-list-item prepend-icon="mdi-code-json" :title="t('flow.raw')" @click="openJSON(row.index)"/>
                <v-list-item prepend-icon="mdi-arrow-collapse-up" :title="t('flow.top')" :disabled="!row.index" @click="moveRule(row.index,0)"/>
                <v-list-item prepend-icon="mdi-arrow-collapse-down" :title="t('flow.bottom')" :disabled="row.index===rules.length-1" @click="moveRule(row.index,rules.length-1)"/>
                <v-list-item prepend-icon="mdi-delete-outline" class="text-error" :title="t('actions.del')" @click="requestDelete('rule',row.index)"/>
              </v-list>
            </v-menu>
          </div>
        </article>
        <footer class="fallback-row">
          <v-icon icon="mdi-subdirectory-arrow-right" size="18"/>{{t('flow.fallback')}}
          <b>{{fallback}}</b><small v-if="!xr && !route.final">{{t('flow.implied')}}</small>
          <span v-if="badFinal" class="r-error">{{t('flow.needExit')}}</span>
          <v-btn v-if="!xr" size="small" color="primary" variant="text" @click="pane='defaults'">{{t('actions.edit')}}</v-btn>
        </footer>
      </section>
    </template>
    <template v-else-if="pane==='sets'">
      <ListToolbar v-model="setSearch">
        <v-btn color="primary" prepend-icon="mdi-plus" @click="showRulesetModal(-1)">{{t('ruleset.add')}}</v-btn>
        <v-btn variant="outlined" prepend-icon="mdi-download-multiple" @click="showImportRulesets">{{t('rule.import.title')}}</v-btn>
      </ListToolbar>
      <v-alert v-if="badSets" type="error" variant="tonal" class="mb-3">{{t('flow.duplicate')}}</v-alert>
  <v-data-table
    class="list-table"
    :headers="rulesetHeaders"
    :hide-default-footer="!rulesetRows.length"
    :items="rulesetRows"
    item-value="index"
    v-model:items-per-page="itemsPerPage"
    :items-per-page-options="pageSizeItems"
    :mobile="smAndDown"
    :hide-default-header="smAndDown"
    :no-data-text="$t('noData')"
    hover
  >
    <template #no-data>
      <ListEmpty kind="set" icon="mdi-source-branch" action="ruleset.add" :filtered="!!((setSearch || '').trim())"
        @clear="setSearch = ''" @create="showRulesetModal(-1)"/>
    </template>
    <template #item.tag="{ item }">
      <span class="list-main">{{ item.ruleset.tag }}</span>
    </template>
    <template #item.type="{ item }">
      <v-chip size="small" label variant="tonal" :color="item.ruleset.type == 'remote' ? 'primary' : undefined">{{ rulesetType(item.ruleset.type) }}</v-chip>
    </template>
    <template #item.format="{ item }">
      <span class="list-mono">{{ item.ruleset.format ?? '-' }}</span>
    </template>
    <template #item.source="{ item }">
      <span class="list-mono list-clip" :title="item.ruleset.url ?? item.ruleset.path ?? undefined">{{ item.ruleset.url ?? item.ruleset.path ?? '-' }}</span>
    </template>
    <template #item.download_detour="{ item }">
      {{ item.ruleset.download_detour ?? '-' }}
    </template>
    <template #item.update_interval="{ item }">
      {{ item.ruleset.update_interval ?? '-' }}
    </template>
    <template #item.actions="{ item }">
      <div class="list-ops">
        <v-btn size="small" variant="text" color="primary" @click="showRulesetModal(item.index)">{{ $t('actions.edit') }}</v-btn>
        <v-btn size="small" variant="text" color="error" @click="requestDelete('ruleset', item.index)">{{ $t('actions.del') }}</v-btn>
      </div>
    </template>
  </v-data-table>
    </template>
    <section v-else class="list-panel">
      <div class="list-panel__body">
        <v-row dense>
          <v-col cols="12" sm="6"><v-autocomplete clearable :label="t('basic.routing.defaultOut')" :placeholder="fallback"
            :items="outboundTags" :model-value="route.final" @update:model-value="setDefault('final',$event)" :error="badFinal" hide-details/></v-col>
          <v-col cols="12" sm="6"><v-text-field :model-value="route.default_interface" @update:model-value="setDefault('default_interface',$event)" clearable hide-details :label="t('basic.routing.defaultIf')"/></v-col>
          <v-col cols="12" sm="6"><v-text-field v-model.number="routeMark" hide-details type="number" min="0" :label="t('basic.routing.defaultRm')"/></v-col>
          <v-col cols="12" sm="6"><v-switch v-model="route.auto_detect_interface" color="primary" :label="t('basic.routing.autoBind')" hide-details/></v-col>
        </v-row>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { Icons } from '@/components/ui/icons'
import {computed,defineAsyncComponent,nextTick,ref,watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {useRoute,useRouter} from 'vue-router'
import Data from '@/store/modules/data'
import ListEmpty from '@/components/ListEmpty.vue'
import ListToolbar from '@/components/ListToolbar.vue'
import DeleteConfirm from '@/components/DeleteConfirm.vue'
import {actionKeys,type ruleset} from '@/types/rules'
import {matchesQuery,useListTable,useRowReorder} from '@/utils/listTable'
import {conditionKeys,ruleSummary} from '@/utils/ruleSummary'
import {downloadBlob} from '@/utils/backend'
import {validRule,simpleRule,inspectRules,refs,values,type Engine,type FlowRule} from '@/utils/routing'
import {useRouteDraft} from '@/utils/routeDraft'

const RuleVue = defineAsyncComponent(() => import('@/layouts/modals/Rule.vue'))
const RulesetVue = defineAsyncComponent(() => import('@/layouts/modals/Ruleset.vue'))
const RuleImport = defineAsyncComponent(() => import('@/layouts/modals/RuleImport.vue'))
const RulesetImport = defineAsyncComponent(() => import('@/layouts/modals/RulesetImport.vue'))
const RouteComposer = defineAsyncComponent(() => import('@/components/routing/RouteComposer.vue'))
const RouteProbe = defineAsyncComponent(() => import('@/components/routing/RouteProbe.vue'))

const store=Data(), {t,te}=useI18n(), location=useRoute(), router=useRouter()
const engine=ref<Engine>('sing-box')
const xr=computed(()=>engine.value==='xray')
const engines=computed<Engine[]>(()=>store.routing && !store.controllerMode.singbox_only ? ['sing-box','xray'] : ['sing-box'])
const pane=ref('rules'), query=ref(''), setSearch=ref(''), probe=ref(false),review=ref(false)
const highlighted=ref(0),issuesOnly=ref(false),message=ref('')
const scope=ref<{key:'inbound'|'outbound',tag:string}|null>(null)
const composer=ref<{initial:FlowRule,index:number}|null>(null)
const jsonEditor=ref({visible:false,text:'',issue:'',index:-1})
const editing=computed(()=>!!composer.value || jsonEditor.value.visible || review.value || ruleModal.value.visible ||
  rulesetModal.value.visible || importRulesModal.value.visible || importRulesetsModal.value.visible || deleteDialog.value.visible)
const {draft:route,base,revision,dirty,stale,busy,step,canUndo,canRedo,leave,reset,save}=useRouteDraft(engine,editing)
const {smAndDown,itemsPerPage,pageSizeItems}=useListTable()
const rules=computed(()=>route.value.rules)
const rulesets=computed(()=>route.value.rule_set)
const rulesetTags=computed(()=>rulesets.value.map(rs=>String(rs.tag ?? '')))
const clients=computed(():string[]=>store.clients.map((c:any)=>c.name))
const sampleEntries=computed(()=>store.inbounds.filter(o=>(o.core_type || 'sing-box')===engine.value).map(o=>o.tag))
const inboundTags=computed(()=>xr.value?sampleEntries.value:[...sampleEntries.value,...store.endpoints.filter(e=>e.listen_port>0).map(e=>e.tag)])
const exits=computed(()=>xr.value?store.outbounds.filter(o=>store.routing?.exits.includes(o.id))
  .map(o=>({...o,bridge:store.routing?.bridges?.includes(o.id),requiredNet:store.routing?.networks?.[o.id]})):[...store.outbounds,...store.endpoints])
const outboundTags=computed(()=>exits.value.map(o=>o.tag))
const fallback=computed(()=>xr.value?t('flow.direct'):route.value.final || store.outbounds[0]?.tag || 'direct')
const badFinal=computed(()=>!!route.value.final && !outboundTags.value.includes(route.value.final))
const badSets=computed(()=>rulesetTags.value.some(v=>!v.trim()) || new Set(rulesetTags.value).size!==rulesets.value.length)
const checks=computed(()=>inspectRules(rules.value,inboundTags.value,outboundTags.value,rulesetTags.value,actionKeys))
const errors=computed(()=>checks.value.filter(c=>c.issue).length + Number(badFinal.value) + Number(badSets.value))
const warnings=computed(()=>checks.value.filter(c=>c.covered).length)
const changes=computed(()=>{
  const prev=JSON.parse(base.value)
  const rows=[]
  const before=prev.rules as FlowRule[]
  const first=before.findIndex((r,i)=>JSON.stringify(r)!==JSON.stringify(rules.value[i]))
  if(first>=0 || before.length!==rules.value.length){
    rows.push({key:t('flow.rules'),value:before.length+' → '+rules.value.length})
    rows.push({key:t('flow.priority'),value:t('flow.changeCount',{n:first>=0?first+1:before.length+1})})
  }
  if(JSON.stringify(prev.rule_set)!==JSON.stringify(rulesets.value)) rows.push({key:t('rule.ruleset'),value:prev.rule_set.length+' → '+rulesets.value.length})
  for(const k of new Set([...Object.keys(prev),...Object.keys(route.value)])){
    if(!['rules','rule_set'].includes(k) && JSON.stringify(prev[k])!==JSON.stringify(route.value[k]))
      rows.push({key:k==='final'?t('flow.fallback'):k,value:(prev[k]??'–')+' → '+(route.value[k]??'–')})
  }
  return rows
})
function setDefault(key:string,value:string|null){if(value) route.value[key]=value;else delete route.value[key]}
const routeMark=computed({get:()=>route.value.default_mark??0,set:(v:number)=>{if(v>0)route.value.default_mark=v;else delete route.value.default_mark}})
function clearFilters(){query.value='';scope.value=null;issuesOnly.value=false}
function reload(){
  if(!leave()) return
  reset();clearFilters();highlighted.value=0;message.value=''
}
function selectEngine(value:Engine){
  if (engine.value===value) return true
  if(!engines.value.includes(value) || !leave()) return false
  engine.value=value
  clearFilters();pane.value='rules';highlighted.value=0;message.value='';reset()
  return true
}
async function applySave(){
  const ok=await save()
  if (ok || stale.value) review.value=false
}
const noDrag=computed(()=>smAndDown.value || !!scope.value || issuesOnly.value || !!query.value)
const {move:moveRule,rowProps:ruleRowProps}=useRowReorder(()=>rules.value,noDrag)
const actionText=(a='route')=>te('flow.'+a)?t('flow.'+a):a
const actionClass=(a='route')=>a==='reject'?'deny':['route','direct'].includes(a)?'forward':a==='hijack-dns'?'dns':'pass'
const ruleRows=computed(()=>rules.value.map((rule,index)=>{
  const entries=[...new Set(refs(rule,'inbound'))]
  const summary=ruleSummary(rule,actionKeys)
  const parts=conditionKeys(rule,actionKeys).filter(k=>k!=='inbound').map(k=>{
    const data=values(rule[k])
    const key=te('flow.'+k)?t('flow.'+k):k==='port'||k==='port_range'?t('flow.ports'):k
    const text=k==='network'?data[0]?.toUpperCase():k==='port_range'?data[0]?.replace(':','–'):data[0]
    return {key,full:data.join(', '),text:text||'–',count:data.length,id:k}
  })
  return {rule,index,entries,summary,parts,...checks.value[index]}
}).filter(row=>{
  const s=scope.value
  if (s && !(s.key==='inbound'?row.entries.includes(s.tag):row.rule.outbound===s.tag)) return false
  if (issuesOnly.value && !(row.issue || row.covered)) return false
  return matchesQuery(query.value,'#'+(row.index+1),row.rule.action,actionText(row.rule.action),row.rule.outbound,row.rule.mode,row.summary,JSON.stringify(row.rule))
}))
watch([errors,warnings],()=>{if(!errors.value && !warnings.value) issuesOnly.value=false})
async function locate(number:number){
  clearFilters();pane.value='rules'
  await nextTick()
  highlighted.value=number
  document.getElementById('rule-'+number)?.scrollIntoView({block:'nearest'})
}
watch(()=>JSON.stringify(route.value),()=>highlighted.value=0)
function openQuick(initial?:FlowRule,index=-1){
  const s=scope.value
  composer.value={initial:initial || {...(s?{[s.key]:s.key==='inbound'?[s.tag]:s.tag}:{}),action:xr.value&&s?.key!=='outbound'?'direct':'route'},index}
}
function applyQuick(data:FlowRule,position:number){
  if (!composer.value) return
  rules.value.splice(position,composer.value.index<0?0:1,data)
  composer.value=null
  void locate(position+1)
}
function duplicate(i:number){
  rules.value.splice(i+1,0,JSON.parse(JSON.stringify(rules.value[i])))
  void locate(i+2)
}
function editRule(i:number){
  if(simpleRule(rules.value[i])) openQuick(rules.value[i],i)
  else if (xr.value) openJSON(i)
  else showRuleModal(i)
}
function exportRules(){
  const body=xr.value?{rules:rules.value}:{rules:rules.value,rule_set:rulesets.value,final:route.value.final}
  const text=JSON.stringify({core:engine.value,route:body},null,2)
  downloadBlob(new Blob([text],{type:'application/json'}),'1s-ui-'+engine.value+'-rules-r'+revision.value+'.json')
}
function openJSON(index:number){jsonEditor.value={visible:true,index,text:JSON.stringify(rules.value[index],null,2),issue:''}}
function applyJSON(){
  const e=jsonEditor.value
  try{
    const data=JSON.parse(e.text)
    if(!validRule(data,engine.value)) throw Error()
    rules.value[e.index]=data
    e.visible=false
  }catch{e.issue=t('flow.badRule')}
}
const rulesetHeaders = computed(() => [
  { title: t('objects.tag'), key: 'tag', sortable: false },
  { title: t('list.type'), key: 'type', sortable: false },
  { title: t('ruleset.format'), key: 'format', sortable: false },
  { title: t('list.source'), key: 'source', sortable: false },
  { title: t('objects.outbound'), key: 'download_detour', sortable: false },
  { title: t('ruleset.interval'), key: 'update_interval', sortable: false },
  { title: t('list.actions'), key: 'actions', sortable: false },
])
const rulesetType = (type: string) => {
  const key = 'ruleset.' + type
  return te(key) ? t(key) : type
}

const rulesetRows = computed(() => rulesets.value
  .map((ruleset: any, index: number) => ({ ruleset, index }))
  .filter(row => matchesQuery(setSearch.value, row.ruleset.tag, row.ruleset.type, row.ruleset.format,
    row.ruleset.url, row.ruleset.path, row.ruleset.download_detour)))

const deleteDialog = ref({ visible: false, kind: 'rule', index: -1, target: '' })
const requestDelete = (kind: 'rule' | 'ruleset', index: number) => {
  if (kind==='ruleset' && rules.value.some(r=>refs(r,'rule_set').includes(rulesets.value[index].tag))) {
    message.value=t('flow.setUsed')
    return
  }
  const target = kind == 'ruleset'
    ? rulesets.value[index]?.tag ?? ''
    : `#${index + 1} ${rules.value[index]?.outbound ?? rules.value[index]?.action ?? ''}`.trim()
  deleteDialog.value = { visible: true, kind, index, target }
}
const confirmDelete = () => {
  const { kind, index } = deleteDialog.value
  if (kind == 'ruleset') rulesets.value.splice(index, 1)
  else rules.value.splice(index, 1)
  deleteDialog.value.visible = false
}

const ruleModal = ref({ visible: false, index: -1, data: "" })
const showRuleModal = (index: number) => {
  ruleModal.value.index = index
  ruleModal.value.data = index == -1 ? '' : JSON.stringify(rules.value[index])
  ruleModal.value.visible = true
}
const closeRuleModal = () => { ruleModal.value.visible = false }
const saveRuleModal = (data:any) => {
  if (ruleModal.value.index == -1) rules.value.push(data)
  else rules.value[ruleModal.value.index] = data
  void locate(ruleModal.value.index < 0 ? rules.value.length : ruleModal.value.index+1)
  ruleModal.value.visible = false
}

const rulesetModal = ref({ visible: false, index: -1, data: "" })
const showRulesetModal = (index: number) => {
  rulesetModal.value.index = index
  rulesetModal.value.data = index == -1 ? '' : JSON.stringify(rulesets.value[index])
  rulesetModal.value.visible = true
}
const closeRulesetModal = () => { rulesetModal.value.visible = false }
const saveRulesetModal = (data:ruleset) => {
  const old=rulesets.value[rulesetModal.value.index]?.tag
  if (old && old!==data.tag && rules.value.some(r=>refs(r,'rule_set').includes(old))) {
    message.value=t('flow.setUsed')
    rulesetModal.value.visible=false
    return
  }
  if (rulesetModal.value.index == -1) rulesets.value.push(data)
  else rulesets.value[rulesetModal.value.index] = data
  rulesetModal.value.visible = false
}

const importRulesModal = ref({ visible: false })

function showImportRule() {
  importRulesModal.value.visible = true
}

function closeImportRule() {
  importRulesModal.value.visible = false
}

function saveImportRule(block: any, mode: 'merge' | 'replace', applyFinal: boolean) {
  if (mode === 'replace') {
    route.value.rules = block.rules ?? []
    route.value.rule_set = block.rule_set ?? []
  } else {
    const existingTags = new Set(rulesetTags.value)
    if (block.rules) rules.value.push(...block.rules)
    if (block.rule_set) {
      for (const rs of block.rule_set) {
        if (!existingTags.has(rs.tag)) rulesets.value.push(rs)
      }
    }
  }
  if (applyFinal && block.final) route.value.final = block.final
  importRulesModal.value.visible = false
}

const importRulesetsModal = ref({ visible: false })

function showImportRulesets() {
  importRulesetsModal.value.visible = true
}

function closeImportRulesets() {
  importRulesetsModal.value.visible = false
}

function saveImportRulesets(items: any[]) {
  rulesets.value.push(...items)
  importRulesetsModal.value.visible = false
}

// Numeric IDs in links avoid putting tags, addresses and credentials in history.
watch([()=>location.query,()=>store.revision],([q,revision])=>{
  if(revision===null || !(q.entry || q.exit || q.engine || q.add || q.preview)) return
  const entry=store.inbounds.find(o=>o.id===Number(q.entry))
  const exit=(q.kind==='endpoint'?store.endpoints:store.outbounds).find(o=>o.id===Number(q.exit))
  const core=entry?.core_type || q.engine || (q.preview ? engine.value : 'sing-box')
  void router.replace({path:'/rules',query:{}})
  if ((q.entry && !entry) || (q.exit && !exit) || !engines.value.includes(core)) {
    message.value=t('flow.unknownEntry')
    return
  }
  if (!selectEngine(core)) return
  pane.value='rules'; clearFilters()
  if (entry) scope.value={key:'inbound',tag:entry.tag}
  if (exit) scope.value={key:'outbound',tag:exit.tag}
  if (q.add==='1') openQuick()
  if (q.preview==='1') probe.value=true
},{immediate:true})
</script>

<style scoped>
.route-desk{container-type:inline-size;--faint:rgba(var(--v-theme-on-surface),.035);--line:1px solid var(--ui-separator)}
.draft-bar,.draft-tools,.core-picker,.core-picker button,.draft-state,.subnav,.route-tabs,.rule-info,
.r-order,.r-controls,.r-match,.r-to,.r-entries,.condition,.fallback-row,.review-row,.no-rules{
  display:flex;align-items:center;gap:8px;min-width:0
}
.draft-bar,.subnav,.review-row{justify-content:space-between;flex-wrap:wrap}
.draft-bar.dirty{position:sticky;top:calc(var(--v-layout-top,64px) + 4px);z-index:4;border-radius:var(--ui-radius-card);
  background:var(--ui-surface);padding:7px;box-shadow:0 2px 14px rgba(15,35,62,.09);border:var(--line)}
.core-picker{padding:4px;background:var(--ui-control);border-radius:12px;gap:3px;border:var(--line)}
.core-picker button{border-radius:9px;font-size:.9rem;font-weight:600;line-height:32px;padding:0 16px;color:var(--ui-secondary)}
.core-picker button[aria-pressed=true]{color:var(--ui-label);background:var(--ui-segment-fill);box-shadow:var(--ui-segment-shadow)}
.core-picker button span:last-child,.route-tabs small{font-size:.75rem;opacity:.8;font-weight:500;font-variant-numeric:tabular-nums}
.core-dot{width:8px;height:8px;background:#0da690;border-radius:50%}
.core-picker button+button .core-dot{background:#7782e5}
.draft-tools{gap:2px}
.draft-tools>button:last-child{margin-inline-start:6px}
.draft-state{font-size:.83rem;gap:5px;color:var(--ui-secondary);margin-inline-end:10px}
.draft-state.alert,.r-warning{color:color-mix(in srgb,rgb(var(--v-theme-warning)) 75%,var(--ui-label))}
.subnav{margin:10px 0 16px;border-bottom:var(--line);gap:6px}
.route-tabs{gap:24px;flex-wrap:wrap}
.route-tabs button{min-height:46px;font-size:.9rem;color:var(--ui-secondary);font-weight:500;border-bottom:2px solid transparent}
.route-tabs button[aria-pressed=true]{color:var(--ui-link);border-bottom-color:var(--ui-accent);font-weight:650}
.engine-tip,.rule-info,.muted,.fallback-row,.no-rules{font-size:.835rem;color:var(--ui-secondary)}
.engine-tip{margin-bottom:14px;line-height:1.6}
.rule-info{flex-wrap:wrap;margin-bottom:10px}
.rule-info>:last-child{margin-inline-start:auto}
.ref-ok{color:var(--ui-secondary);font-size:.78rem}
.ref-ok .v-icon{color:rgb(var(--v-theme-success))}
.route-table{border:var(--line);border-radius:var(--ui-radius-card);background:var(--ui-surface);overflow:hidden;box-shadow:var(--ui-shadow)}
.r-grid{display:grid;align-items:center;column-gap:14px;grid-template-columns:118px minmax(0,1fr) minmax(0,2.25fr) minmax(0,1.3fr) 96px;padding:12px 18px}
.r-grid>*{min-width:0}
.table-labels{background:var(--faint);font-size:.77rem;color:var(--ui-secondary);font-weight:600}
.table-labels>:last-child{text-align:center}
.r-item{min-height:66px;border-top:var(--line);font-size:.875rem;position:relative;scroll-margin-top:154px}
.r-item:hover{background-color:var(--faint)}
.r-item.marked,.r-item:focus-within{background:rgba(var(--v-theme-primary),.05)}
.r-item.marked{box-shadow:inset 3px 0 var(--ui-accent)}
.r-item.list-row--drop-before{box-shadow:inset 0 2px var(--ui-accent)}
.r-item.list-row--drop-after{box-shadow:inset 0 -2px var(--ui-accent)}
.r-item.list-row--dragging{opacity:.5}
.r-order,.r-controls{gap:1px;color:var(--ui-secondary)}
.r-order b{font-variant-numeric:tabular-nums;font-size:.83rem;margin-inline-end:5px}
.drag{cursor:grab;opacity:.6}
.r-entries,.r-match,.r-to,.fallback-row{flex-wrap:wrap;gap:5px 7px}
.r-primary,.r-to b,.condition span,.logical{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:100%;min-width:0}
.r-primary,.r-to b,.fallback-row b{font-weight:600;color:var(--ui-label)}
.r-to b{font-size:.86rem}
.more-values,.condition em,.logical b{font-size:.75rem;font-weight:500;font-style:normal;color:var(--ui-secondary)}
.condition{max-width:100%;font-size:.82rem;gap:5px}
.condition span,.fallback-row b{font-family:ui-monospace,SFMono-Regular,Consolas,monospace}
.condition small,.logical b{padding:2px 5px;border:var(--line);border-radius:5px;line-height:1.2;color:var(--ui-secondary);flex:none;max-width:140px;overflow-wrap:anywhere}
.condition+.condition{margin-inline-start:2px}
.act{border-radius:6px;font-size:.76rem;line-height:1.5;font-weight:550;padding:3px 8px;overflow-wrap:anywhere}
.act.pass{color:var(--ui-secondary);background:var(--ui-control)}
.act.forward{color:var(--ui-link);background:rgba(var(--v-theme-primary),.09)}
.act.deny,.r-error{color:rgb(var(--v-theme-error))}
.act.deny{background:rgba(var(--v-theme-error),.085)}
.act.dns{color:color-mix(in srgb,#10af93 75%,var(--ui-label));background:rgba(12,174,146,.11)}
.r-warning,.r-error{font-size:.79rem;flex-basis:100%}
.r-controls{justify-content:flex-end}
.r-controls>.v-btn:first-child{min-width:0;padding-inline:8px}
.fallback-row{padding:12px 20px;border-top:var(--line);background:var(--faint)}
.fallback-row b{overflow-wrap:anywhere}
.fallback-row .v-btn{margin-inline-start:auto}
.no-rules{flex-direction:column;justify-content:center;padding:38px}
.review-row{gap:12px;padding:11px 0;border-bottom:1px solid var(--ui-separator);font-size:.9rem;overflow-wrap:anywhere}
.mono-json :deep(textarea){font: .9rem/1.6 ui-monospace,monospace}
@container(max-width:910px){
  .r-grid{padding:12px;column-gap:9px;grid-template-columns:106px minmax(0,1fr) minmax(0,1.9fr) minmax(0,1fr) 87px}
  .draft-state small{display:none}
}
@container(max-width:760px){
  .r-grid{grid-template-columns:minmax(0,1fr) minmax(0,1fr);grid-template-areas:"order buttons" "entries action" "conditions conditions";row-gap:10px;padding:12px 15px 17px}
  .table-labels{display:none}
  .r-order{grid-area:order}.r-controls{grid-area:buttons}.r-match{grid-area:conditions}.r-entries{grid-area:entries}.r-to{grid-area:action;justify-content:end}
  .r-primary,.r-to b,.condition span,.logical{white-space:normal;overflow-wrap:anywhere}
  .r-match{font-size:.81rem}.r-entries{font-size:.93rem}.r-item:first-of-type{border-top:none}
  .draft-tools{flex-wrap:wrap}.draft-state{font-size:.78rem;margin-inline-end:2px}
  .route-tabs{gap:15px}
}
@container(max-width:570px){
  .core-picker,.draft-tools,.subnav{width:100%}
  .core-picker button{flex:1;justify-content:center;padding-inline:6px}
  .draft-state{margin-inline-end:auto}
  .draft-bar.dirty{position:sticky;top:auto;bottom:calc(8px + env(safe-area-inset-bottom));z-index:6}
  .route-tabs{gap:11px}.route-tabs button{font-size:.83rem;min-height:37px}
  .subnav{align-items:center;border:0;margin-block:7px 12px}
  .subnav>.v-btn{padding-inline:5px;font-size:.79rem}
  .route-tools :deep(.list-toolbar__actions){gap:6px;display:grid;grid-template-columns:repeat(2,minmax(0,1fr));flex:1 1 100%}.route-tools :deep(.list-toolbar__actions>button) {padding-inline:8px;min-height:40px;height:auto;font-size:.84rem;overflow-wrap:anywhere;white-space:normal}
  .draft-tools [data-slot=button] {min-height:40px;min-width:40px}
  .route-tools :deep(.list-toolbar__search){flex-basis:100%}
  .fallback-row{padding:12px}
}
</style>
