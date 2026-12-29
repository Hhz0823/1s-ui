<template>
  <p v-if="inbound && basic && modelValue.set_system_proxy" class="text-warning text-body-small mt-3" role="status">{{ $t('networkCenter.systemProxyHint') }}</p>
  <section v-if="fields.length || $slots.default || inlineProblem" :class="basic ? 'protocol-basics' : ['protocol-fields',{'inbound-options':inbound}]"
    :aria-label="title" :data-protocol="protocol" :data-core="coreLabel">
    <header v-if="!basic"><v-icon icon="mdi-tune-variant" size="19" /><strong>{{ title }}</strong><small>{{ coreLabel }}</small></header>
    <p v-if="inbound && !basic && mode!=='listen' && protocol!=='shadowtls'" class="protocol-note">{{ $t('networkCenter.protocols.'+protocol) }}</p>
    <slot />
    <div class="protocol-fields__grid">
      <template v-for="f in fields" :key="f.path">
      <button v-if="f===quicFields[0]" type="button" class="quic-link" :aria-expanded="quicExpanded" @click="quicExpanded=!quicExpanded">
        <v-icon :icon="quicExpanded?'mdi-chevron-down':'mdi-chevron-right'" size="18"/>
        {{ $t('networkCenter.quicMore') }} <small>({{ quicFields.length }})</small>
      </button>
      <div v-if="!quicFields.includes(f) || quicExpanded" :data-option="f.path" :title="f.path" :class="{'protocol-lines':f.kind==='list'}">
        <v-select v-if="f.kind==='switch' || f.kind==='choice' || f.kind==='multi'" :label="label(f)" :model-value="read(f)"
          :items="f.kind==='switch'?[{title:$t('enable'),value:true},{title:$t('disable'),value:false}]:f.choices"
          :multiple="f.kind==='multi'" :chips="f.kind==='multi'" :closable-chips="f.kind==='multi'"
          clearable :density="inbound||basic?'comfortable':'compact'" v-bind="details(f)" @update:model-value="set(f,$event)" />
        <v-textarea v-else-if="f.kind==='list'" :label="label(f)" :model-value="display(f)" rows="2" auto-grow max-rows="7"
          :density="inbound||basic?'comfortable':'compact'" v-bind="details(f)" dir="ltr" @blur="blur(f)" @update:model-value="set(f,$event)" />
        <v-text-field v-else :label="label(f)" :model-value="display(f)" :type="f.kind==='integer'?'number':f.kind==='password'?'password':'text'"
          :autocomplete="f.kind==='password'?'new-password':undefined" :min="f.min" :max="f.max" :step="f.kind==='integer'?1:undefined"
          :density="inbound||basic?'comfortable':'compact'" dir="ltr" v-bind="details(f)" @update:model-value="set(f,$event)" />
      </div>
      </template>
    </div>
    <template v-if="canFallback">
      <div v-for="(rule,index) in fallbacks" :key="index" class="fallback-rule">
        <v-text-field :model-value="rule.dest" :label="$t('networkCenter.dest')" dir="ltr" density="compact" placeholder="127.0.0.1:8080" hide-details @update:model-value="editFallback(index,{dest:$event})"/>
        <v-text-field :model-value="rule.path" :label="$t('transport.path')" dir="ltr" density="compact" placeholder="/" hide-details @update:model-value="editFallback(index,{path:$event})"/>
        <v-text-field :model-value="rule.alpn" label="ALPN" density="compact" dir="ltr" hide-details @update:model-value="editFallback(index,{alpn:$event})"/>
        <v-btn icon="mdi-delete-outline" size="small" variant="text" :aria-label="$t('actions.del')" @click="editFallback(index)"/>
      </div>
      <v-btn class="mt-3" variant="tonal" size="small" color="primary" prepend-icon="mdi-plus" @click="editFallback(fallbacks.length,{dest:''})">{{ $t('networkCenter.addFallback') }}</v-btn>
    </template>
    <p v-if="inlineProblem" role="alert" class="text-error text-body-small mt-2">{{ $t('networkCenter.'+problem) }}</p>
  </section>
</template>
<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { basicField, basicProblem, applicable, isQuicField, optionDefault, inboundProblem, protocolFields, readOption, writeOption, type Field, type Scope } from '@/utils/protocolFields'
import { manualProtocols, quickProtocols } from '@/utils/quickAddDraft'
const props=defineProps<{modelValue:Record<string,any>;mode:Scope;protocol:string;xray?:boolean;officialHy?:boolean;variant?:string;tier?:"basic"|"advanced"}>()
const emit=defineEmits<{'update:modelValue':[Record<string,any>];valid:[boolean]}>()
const { t,locale }=useI18n()
const inbound=computed(()=>['inbound','quick','listen'].includes(props.mode))
const basic=computed(()=>props.tier==='basic')
const fields=computed(()=>{
  const all=protocolFields(props.mode,props.protocol,props.xray,props.officialHy,props.variant)
  return inbound.value ? all.filter(f=>(!props.tier || basicField(props.protocol,f.path)===basic.value)
    && applicable(f,props.modelValue,props.mode==='quick' && props.protocol==='dokodemo-door')) : all
})
const quicFields=computed(()=>inbound.value ? fields.value.filter(isQuicField) : [])
const quicExpanded=ref(quicFields.value.some(f=>readOption(props.modelValue,f.path)!=null))
const fallbacks=computed<Record<string,any>[]>(()=>Array.isArray(props.modelValue.fallbacks)?props.modelValue.fallbacks:[])
const canFallback=computed(()=>!basic.value && ['inbound','quick'].includes(props.mode) && props.xray && ['vless','trojan'].includes(props.protocol)
  && (!props.modelValue.fallback||fallbacks.value.length) && !props.variant?.startsWith('enc-') && (!props.modelValue.decryption || props.modelValue.decryption==='none' || fallbacks.value.length)
  && (props.modelValue.fallbacks==null || Array.isArray(props.modelValue.fallbacks) && fallbacks.value.every(f=>f && typeof f==='object')))
function editFallback(index:number, patch?:Record<string,any>){
  const next={...props.modelValue}, rows=fallbacks.value.slice()
  if(patch)rows[index]={...rows[index],...patch}
  else rows.splice(index,1)
  if(rows.length)next.fallbacks=rows
  else delete next.fallbacks
  emit('update:modelValue',next)
}
const coreLabel=computed(()=>props.protocol==='tsubasa'?'Yamabiko':props.officialHy?'Hysteria 2':props.xray?'Xray-core':'sing-box')
const title=computed(()=>{
  if(props.mode==='listen')return t('listen.options')
  if(!inbound.value)return t('nodeOptions.protocol',{protocol:props.protocol})
  const item=[...quickProtocols,...manualProtocols].find(p=>p.value===props.protocol)
  const extra=props.mode==='quick' && ['naive','vless'].includes(props.protocol)
  return t(extra?'networkCenter.transportOptions':'networkCenter.specific',{protocol:item?.title??props.protocol})
})
const label=(f:Field)=>String(locale.value).startsWith('zh')?f.zh:f.en
const errors=reactive<Record<string,string>>({}),raw=reactive<Record<string,string>>({})
const problem=computed(()=>{
  if(!inbound.value || props.mode==='listen')return ''
  const issue=inboundProblem(props.protocol,props.modelValue,props.mode==='quick',props.officialHy?'hysteria2':props.xray?'xray':'sing-box')
  return !props.tier || basicProblem(props.protocol,issue)===basic.value ? issue : ''
})
// The manual editor already keeps this message next to Save.
const inlineProblem=computed(()=>problem.value && !(basic.value && props.mode==='inbound'))
watch(()=>!problem.value && !fields.value.some(f=>errors[f.path]), ok=>emit('valid',ok),{immediate:true})
const read=(f:Field)=>{
  const v=readOption(props.modelValue,f.path) as any
  if(f.kind==='multi' && typeof v==='string')return v.split(',').filter(Boolean)
  if(f.path==='sniffing.enabled' && v==null && Object.keys(props.modelValue.sniffing??{}).length)return true
  return v
}
function details(f:Field){
  const fallback=inbound.value?optionDefault(f,props.mode,props.protocol):undefined
  const value=typeof fallback==='boolean'?t(fallback?'enable':'disable'):fallback
  const placeholder=value!=null?t('networkCenter.defaultValue',{value}):!inbound.value?f.hint:
    f.hint?t('networkCenter.fieldExample',{value:f.hint}):t('networkCenter.coreDefault')
  const minimal=inbound.value||basic.value
  return {hint:minimal?undefined:f.path,persistentHint:!minimal,hideDetails:minimal?'auto' as const:false,
    errorMessages:errors[f.path],placeholder,persistentPlaceholder:inbound.value && (value!=null||!!f.hint)}
}
function display(f:Field){const v=read(f);return raw[f.path]??(Array.isArray(v)?v.join('\n'):String(v??''))}
function blur(f:Field){if(!errors[f.path])delete raw[f.path]}
function set(f:Field,input:any){
  try{
    const next=writeOption(props.modelValue,f,input)
    if(f.kind==='list')raw[f.path]=String(input??'')
    else delete raw[f.path]
    delete errors[f.path]
    emit('update:modelValue',next)
  }catch(e){
    raw[f.path]=String(input??'')
    errors[f.path]=e instanceof Error && e.message==='shape'?t('nodeOptions.native')
      :f.kind==='integer'?`${f.min} – ${f.max}`:f.kind==='duration'?t('review.invalidTime')
      :f.path==='settings.address'?t('review.invalidIP'):t('advancedConfig.invalid')
  }
}
</script>
<style scoped>
.protocol-basics{margin-block:12px;container-type:inline-size}
.protocol-basics .protocol-fields__grid{gap:12px;grid-template-columns:repeat(2,minmax(0,1fr))}
@container(max-width:470px){.protocol-basics .protocol-fields__grid{grid-template-columns:minmax(0,1fr)}}
.protocol-basics .protocol-lines{grid-column:1/-1}
.protocol-fields{border:1px solid rgba(var(--v-theme-on-surface),.15);background:rgb(var(--v-theme-surface));border-radius:14px;padding:14px;margin:8px 0 16px}
.protocol-fields header{display:flex;align-items:center;gap:8px;margin-bottom:14px}
.protocol-fields header strong{font-size:.95rem}
.protocol-fields header small{margin-inline-start:auto;color:rgb(var(--v-theme-primary))}
.protocol-fields__grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(210px,100%),1fr));gap:8px 12px}
.protocol-fields__grid>div{min-width:0}
.protocol-fields :deep(.v-messages__message){overflow-wrap:anywhere}
.inbound-options{background:linear-gradient(112deg,rgba(var(--v-theme-primary),.06),transparent 72%);border-color:rgba(var(--v-theme-primary),.25);padding:16px;margin:0 0 12px;container-type:inline-size}
.inbound-options header{margin-bottom:12px;flex-wrap:wrap}
.inbound-options header .v-icon{color:rgb(var(--v-theme-primary))}
.inbound-options header small{padding:3px 9px;border-radius:7px;background:rgba(var(--v-theme-primary),.1);font-weight:600;letter-spacing:.015em}
.inbound-options .protocol-note{margin:-4px 0 14px;color:var(--ui-secondary);font-size:.84rem;line-height:1.55}
.inbound-options :deep(.v-field--active .v-field__input::placeholder),.inbound-options :deep(.v-field--active .v-field__input input::placeholder){color:var(--ui-secondary);opacity:.86}
.inbound-options :deep(.v-field--active .v-field-label--floating){font-size:.78rem}
.inbound-options .protocol-fields__grid{grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}
.protocol-lines,.quic-link{grid-column:1/-1}
.quic-link{display:flex;align-items:center;gap:6px;text-align:start;font-size:.86rem;font-weight:550;color:var(--ui-link);border-top:1px solid rgba(var(--v-theme-primary),.2);padding-block-start:10px;min-height:34px}
.quic-link:focus-visible{outline:2px solid currentColor;outline-offset:2px}
.fallback-rule{display:grid;grid-template-columns:2fr 1fr 1fr auto;gap:8px;align-items:center;margin-block-start:12px}
.fallback-rule>*{min-width:0}
@container (max-width:500px){.fallback-rule{grid-template-columns:repeat(2,minmax(0,1fr))}}
@container (max-width:500px){.inbound-options .protocol-fields__grid{grid-template-columns:minmax(0,1fr)}}
@media(max-width:600px){.inbound-options{padding:12px}}
</style>
