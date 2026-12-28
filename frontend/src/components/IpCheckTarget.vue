<template>
  <div class="ip-check-target">
    <v-combobox v-if="custom" :model-value="target" @update:model-value="set" :items="targets" :label="label || t('routes.ipPoint')"
      :placeholder="placeholder || t('proxyMonitor.targetHint')" persistent-placeholder clearable :disabled="disabled" :return-object="false"
      no-filter auto-select-first="exact" dir="ltr" autocomplete="off" spellcheck="false" density="compact" hide-details/>
    <v-select v-else :model-value="target || (latency?'':targets[0])" @update:model-value="set" :items="items"
      :label="label || t('routes.ipPoint')" :disabled="disabled" density="compact" dir="ltr" hide-details
      :menu-props="{maxHeight:420}">
      <template #selection="{item}">
        <span dir="ltr" class="target-name" :title="item.title">{{ compact && item.value ? ipCheckHost(item.value) : item.title }}</span>
      </template>
    </v-select>
    <small v-if="custom && !compact" class="tip">{{t('routes.ipPointTip')}}</small>
    <small v-if="!compact && family" class="tip">{{t('routes.ipFamily',{family})}}</small>
  </div>
</template>
<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
import {ipCheckHost,ipCheckTargets as targets} from '@/utils/monitor'

const {t}=useI18n()
const props=defineProps<{custom?:boolean,latency?:boolean,compact?:boolean,disabled?:boolean,label?:string,placeholder?:string}>()
const target=defineModel<string>({required:true})
const family=computed(()=>ipCheckHost(target.value).match(/^api-(ipv[46])\.ip\.sb$/)?.[1]?.replace('ip','IP'))
const items=computed(()=>[
  ...(props.latency?[{title:t('routes.defaultDelay'),value:''}]:[]),
  ...targets.map(value=>({title:value,value})),
])
function set(v:string|null){target.value=typeof v==='string'?v:''}
</script>
<style scoped>
.ip-check-target {min-width:0;max-width:100%}
.target-name {white-space:nowrap;text-overflow:ellipsis;overflow:hidden;min-width:0;font-size:.84rem}
.tip {display:block;font-size:.74rem;line-height:1.55;color:rgba(var(--v-theme-on-surface),.68);margin:6px 2px 12px}
.ip-check-target :deep(.v-select__selection){max-width:100%;min-width:0}
</style>
