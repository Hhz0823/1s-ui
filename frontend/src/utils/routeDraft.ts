import {computed,onBeforeUnmount,ref,watch,type Ref} from 'vue'
import {onBeforeRouteLeave} from 'vue-router'
import {useI18n} from 'vue-i18n'
import Data from '@/store/modules/data'
import type {Engine,FlowRule} from './routing'

type Draft=FlowRule & {rules:FlowRule[], rule_set:FlowRule[]}

// Store only the selected core's routing section. A change to DNS or another
// core can be rebased without replacing someone else's edits.
export function useRouteDraft(engine:Ref<Engine>, editing:Ref<boolean>){
  const d=Data(), {t}=useI18n()
  const revision=ref<number|null>(null), busy=ref(false)
  const source=()=>{
    const section=engine.value==='xray'?{rules:d.routing?.xray || []}:d.config.route || {}
    return JSON.stringify({rules:[], rule_set:[], ...section, ...(!Array.isArray(section.rules)?{rules:[]}:{}),...(!Array.isArray(section.rule_set)?{rule_set:[]}:{})})
  }
  const base=ref(source())
  const draft=ref<Draft>(JSON.parse(base.value))
  const serialized=computed(()=>JSON.stringify(draft.value))
  const dirty=computed(()=>serialized.value!==base.value)
  const stale=computed(()=>revision.value!==d.revision && revision.value!==null)
  const history=ref<string[]>([base.value]), cursor=ref(0)
  const canUndo=computed(()=>cursor.value>0), canRedo=computed(()=>cursor.value+1<history.value.length)
  function reset(){
    revision.value=d.revision
    base.value=source()
    draft.value=JSON.parse(base.value)
    history.value=[base.value]
    cursor.value=0
  }
  watch(serialized,next=>{
    if(next===history.value[cursor.value]) return
    const versions=history.value.slice(0,cursor.value+1)
    versions.push(next)
    let total=0
    for(let i=versions.length-1;i>=0;i--){
      total+=versions[i].length
      if(i<versions.length-1 && (total>4_000_000 || versions.length-i>30)){
        versions.splice(0,i+1)
        break
      }
    }
    history.value=versions
    cursor.value=versions.length-1
  })
  function step(n:number){
    if (!history.value[cursor.value+n]) return
    cursor.value+=n
    draft.value=JSON.parse(history.value[cursor.value])
  }
  const leave=()=>!busy.value && (!(dirty.value || editing.value) || window.confirm(t('net.discard')))
  onBeforeRouteLeave(leave)
  function unload(event:BeforeUnloadEvent){
    if (dirty.value || editing.value || busy.value) {
      event.preventDefault()
      event.returnValue=true
    }
  }
  window.addEventListener('beforeunload',unload)
  onBeforeUnmount(()=>window.removeEventListener('beforeunload',unload))
  watch(()=>d.revision,()=>{
    if (revision.value===null || (!dirty.value && !editing.value)) reset()
    else if (source()===base.value) revision.value=d.revision
  },{immediate:true})
  async function save(){
    if (busy.value || revision.value===null || stale.value || !dirty.value) return false
    busy.value=true
    try {
      const xr=engine.value==='xray'
      const data=xr ? draft.value.rules : {...d.config,route:draft.value}
      const ok=await d.save(xr?'xrayRoutes':'config','set',data,undefined,revision.value)
      if(ok) reset()
      return ok
    } finally {busy.value=false}
  }
  return {revision, draft, base, dirty, stale, busy, canUndo, canRedo, step, leave, reset, save}
}
