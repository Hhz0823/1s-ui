<template>
  <section v-if="fields.length" class="protocol-fields" :aria-label="title">
    <header><v-icon icon="mdi-tune-variant" size="19" /><strong>{{ title }}</strong><small>{{ coreLabel }}</small></header>
    <div class="protocol-fields__grid">
      <div v-for="f in fields" :key="f.path">
        <v-select v-if="f.kind==='switch' || f.kind==='choice'" :label="label(f)" :model-value="read(f)"
          :items="f.kind==='switch'?[{title:$t('enable'),value:true},{title:$t('disable'),value:false}]:f.choices"
          clearable density="compact" :hint="f.path" persistent-hint :error-messages="errors[f.path]" @update:model-value="set(f,$event)" />
        <v-textarea v-else-if="f.kind==='list'" :label="label(f)" :model-value="display(f)" rows="2" auto-grow
          density="compact" :hint="f.path" persistent-hint :error-messages="errors[f.path]" @blur="delete raw[f.path]" @update:model-value="set(f,$event)" />
        <v-text-field v-else :label="label(f)" :model-value="display(f)" :type="f.kind==='integer'?'number':f.kind==='password'?'password':'text'" :autocomplete="f.kind==='password'?'off':undefined"
          :min="f.min" :max="f.max" :step="f.kind==='integer'?1:undefined" :placeholder="f.hint" density="compact" dir="ltr"
          :hint="f.path" persistent-hint :error-messages="errors[f.path]" @update:model-value="set(f,$event)" />
      </div>
    </div>
  </section>
</template>
<script setup lang="ts">
import { computed, reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { protocolFields,readOption,writeOption,type Field,type Scope } from '@/utils/protocolFields'
const props=defineProps<{modelValue:Record<string,any>;mode:Scope;protocol:string;xray?:boolean;officialHy?:boolean}>()
const emit=defineEmits<{'update:modelValue':[Record<string,any>];valid:[boolean]}>()
const { t,locale }=useI18n()
const fields=computed(()=>protocolFields(props.mode,props.protocol,props.xray,props.officialHy))
const coreLabel=computed(()=>props.protocol==='tsubasa'?'Yamabiko':props.officialHy?'Hysteria 2':props.xray?'Xray-core':'sing-box')
const title=computed(()=>t('nodeOptions.protocol',{protocol:props.protocol}))
const label=(f:Field)=>String(locale.value).startsWith('zh')?f.zh:f.en
const errors=reactive<Record<string,string>>({}),raw=reactive<Record<string,string>>({})
const read=(f:Field)=>readOption(props.modelValue,f.path) as any
function display(f:Field){const v=read(f);return raw[f.path]??(Array.isArray(v)?v.join('\n'):String(v??''))}
function set(f:Field,input:any){
  try{
    const next=writeOption(props.modelValue,f,input)
    if(f.kind==='list')raw[f.path]=String(input??'');else delete raw[f.path];delete errors[f.path];emit('update:modelValue',next)
  }catch(e){
    raw[f.path]=String(input??'')
    errors[f.path]=e instanceof Error && e.message==='shape'?t('nodeOptions.native'):f.kind==='integer'?`${f.min} – ${f.max}`:t('advancedConfig.invalid')
  }
  emit('valid',!Object.keys(errors).length)
}
</script>
<style scoped>
.protocol-fields{border:1px solid rgba(var(--v-theme-on-surface),.15);background:rgb(var(--v-theme-surface));border-radius:14px;padding:14px;margin:8px 0 16px}.protocol-fields header{display:flex;align-items:center;gap:8px;margin-bottom:14px}.protocol-fields header strong{font-size:.95rem}.protocol-fields header small{margin-inline-start:auto;color:rgb(var(--v-theme-primary))}.protocol-fields__grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(210px,100%),1fr));gap:8px 12px}.protocol-fields__grid>div{min-width:0}.protocol-fields :deep(.v-messages__message){overflow-wrap:anywhere}
</style>
