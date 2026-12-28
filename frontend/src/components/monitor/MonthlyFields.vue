<template>
  <fieldset class="monthly-fields">
    <legend>{{ $t('topo.billing') }}</legend>
    <div class="pair">
      <v-select v-model="meta.monthly_due_day" :items="days" :label="$t('topo.dueDay')" hide-details />
      <v-text-field v-model="meta.monthly_due_time" :disabled="!meta.monthly_due_day" type="time" :label="$t('topo.dueTime')" hide-details />
    </div>
    <small>{{ $t(local?'fleet.localTime':'topo.dueHint') }}</small>
    <v-text-field v-model.trim="meta.renewal_url" :label="$t('topo.renewSite')" type="url" maxlength="1024" placeholder="https://" dir="ltr"
      :error-messages="meta.renewal_url&&!renewalLink(meta.renewal_url)?t('topo.badSite'):''" autocomplete="off" hide-details="auto"/>
    <small>{{ t('fleet.siteTip') }}</small>
    <div v-if="!billingOnly" class="limits">
      <v-text-field v-model.number="limit" type="number" min="0" step="any" :label="$t('topo.monthLimit')" suffix="GiB" hide-details />
      <v-select v-model="meta.traffic_limit_type" :items="methods" :label="$t('monitor.limitType')" hide-details />
      <v-text-field v-model.number="meta.traffic_reset_day" type="number" min="1" max="31" :label="$t('monitor.resetDay')" hide-details />
    </div>
    <small v-if="!billingOnly">{{ $t('topo.monthHint') }}</small>
  </fieldset>
</template>
<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
import type {AgentNodeMeta} from '@/types/agents'
import {renewalLink} from '@/utils/monitor'
defineProps<{meta:Pick<AgentNodeMeta,'monthly_due_day'|'monthly_due_time'|'renewal_url'> & Partial<AgentNodeMeta>,billingOnly?:boolean,local?:boolean}>()
const limit=defineModel<number>('limit')
const {t}=useI18n()
const days=computed(()=>[{title:t('topo.noDue'),value:0},...Array.from({length:31},(_,i)=>({title:String(i+1),value:i+1}))])
const methods=computed(()=>['sum','max','min','up','down'].map(value=>({value,title:t('monitor.limit.'+value)})))
</script>
<style scoped>
.monthly-fields { min-width:0; padding:12px; display:grid; gap:10px; border:1px solid rgba(var(--v-theme-on-surface),.15); border-radius:12px }
legend { font-weight:600; font-size:.9rem; padding:0 6px }
small { font-size:.78rem; line-height:1.55; color:rgba(var(--v-theme-on-surface),.74) }
.pair,.limits { display:grid; gap:10px; grid-template-columns:repeat(2,minmax(0,1fr)) }
.limits { grid-template-columns:1.25fr 1.1fr 1fr }
@media (max-width:560px){.limits {grid-template-columns:minmax(0,1fr)}}
</style>
