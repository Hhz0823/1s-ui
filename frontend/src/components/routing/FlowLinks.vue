<template>
  <span v-if="!engines.length" class="list-sub">{{t('flow.standalone')}}</span>
  <div v-else class="flow-links">
    <router-link v-for="item in engines" :key="item.core" :to="{path:'/rules',query:{[entry?'entry':'exit']:id,
      kind:endpoint?'endpoint':undefined,engine:item.core,add:item.rows.length?undefined:'1'}}"
      :title="item.rows.length?item.rows.map(n=>'#'+n).join(', '):t('flow.bind')"
      :aria-label="[tag,item.core,item.rows.length?t('flow.related'):t('flow.bind')].join(' · ')">
      <v-icon :icon="item.rows.length?'mdi-transit-connection-variant':'mdi-plus'" size="15"/>
      <template v-if="engines.length>1">{{item.core==='xray'?'Xray':'sing-box'}}{{item.rows.length?' · '+item.rows.length:''}}</template>
      <template v-else>{{item.rows.length?t('flow.byRule',{n:item.rows.length}):t('flow.bind')}}</template>
    </router-link>
  </div>
</template>
<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
const props=defineProps<{id:number,tag:string,entry?:boolean,endpoint?:boolean,sing?:number[],xray?:number[]}>()
const {t}=useI18n()
const engines=computed(()=>[
  ...(props.sing?[{core:'sing-box',rows:props.sing}]:[]),
  ...(props.xray?[{core:'xray',rows:props.xray}]:[])
])
</script>
<style scoped>
.flow-links{display:flex;flex-wrap:wrap;gap:3px 12px}
.flow-links a{font-size:.81rem;color:var(--ui-link);display:inline-flex;align-items:center;gap:4px;text-decoration:none;white-space:nowrap;min-height:26px}
.flow-links a:hover{text-decoration:underline}
</style>
