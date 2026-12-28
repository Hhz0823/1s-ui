<template>
  <v-dialog :model-value="true" max-width="640" scrollable :aria-label="t('fleet.prefs')" @update:model-value="!$event&&emit('close')">
    <v-card class="fleet-prefs">
      <v-card-title>{{t('fleet.prefs')}}</v-card-title>
      <v-card-text>
        <div class="fields">
          <v-select v-model="draft.limits.refresh" :label="t('fleet.refresh')" :items="rates" density="comfortable" hide-details/>
          <v-select v-if="grid" v-model="draft.columns" :label="t('monitor.cardsPerRow')" :items="columns" density="comfortable" hide-details/>
          <v-select v-model="draft.limits.lead" :label="t('fleet.lead')" :items="days" density="comfortable" hide-details/>
        </div>
        <p>{{ t('fleet.localPrefs') }}</p>
        <h3>{{t('fleet.thresholds')}}</h3>
        <div class="fields">
          <v-select v-for="(label,key) in limits" :key="key" v-model="draft.limits[key]" :label="t(label)"
            :items="optionsForFleet[key]" density="compact" hide-details :suffix="key==='latency'?'ms':'%'"/>
        </div>
        <p>{{ t('fleet.thresholdText') }}</p>
        <h3>{{t('fleet.layout')}}</h3>
        <div class="flags">
          <v-switch v-for="(title,key) in stats" :key="key" :model-value="draft.visible[key]!==false"
            color="primary" inset density="compact" hide-details :label="t(title)"
            @update:model-value="draft.visible[key]=!!$event"/>
        </div>
      </v-card-text>
      <v-card-actions>
        <v-btn variant="text" @click="draft={columns:0,visible:{},limits:fleetOptions()}">{{t('fleet.restore')}}</v-btn>
        <v-spacer/>
        <v-btn @click="emit('close')">{{t('actions.close')}}</v-btn>
        <v-btn color="primary" variant="flat" @click="prefs=draft;emit('close')">{{t('actions.save')}}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
<script setup lang="ts">
import {computed,ref} from 'vue'
import {useI18n} from 'vue-i18n'
import {fleetOptions,maxGridColumns,optionsForFleet} from '@/utils/monitor'
import type {FleetPreferences} from '@/utils/fleetPreferences'
const props=defineProps<{grid?:boolean,desktop?:boolean}>()
const prefs=defineModel<FleetPreferences>({required:true})
const emit=defineEmits<{close:[]}>()
const draft=ref({limits:{...prefs.value.limits},columns:prefs.value.columns,visible:{...prefs.value.visible}})
const {t}=useI18n()
const rates=computed(()=>optionsForFleet.refresh.map(value=>({value,title:value?t('fleet.seconds',{n:value}):t('fleet.manual')})))
const days=computed(()=>optionsForFleet.lead.map(value=>({value,title:t('fleet.days',{n:value})})))
const columns=computed(()=>Array.from({length:maxGridColumns+1},(_,value)=>({value,title:value?String(value):t('monitor.autoGrid')})))
const limits={cpu:'atlas.cpu',memory:'monitor.ram',disk:'agent.disk',quota:'topo.monthUse',latency:'agent.latency',loss:'monitor.loss'}
const stats:Record<string,string>={
  online:'monitor.currentOnline', regions:'monitor.regionOverview', cores:'monitor.proxyCores', alerts:'monitor.attention',
  speed:'monitor.networkSpeed', traffic:'monitor.trafficOverview',period:'monitor.periodTraffic',upkeep:'fleet.upkeep',
  address:'fleet.address',charges:'fleet.charges',
}
if(!props.desktop)stats.time='atlas.updated'
</script>
<style scoped>
.fields,.flags{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:14px}
.fields :deep(.v-input){min-width:0}
.flags{column-gap:16px;row-gap:0;grid-template-columns:repeat(2,minmax(0,1fr))}
.fleet-prefs h3{font-size:.96rem;margin:20px 0 10px}
.fleet-prefs p{font-size:.79rem;line-height:1.55;margin-top:10px;color:rgba(var(--v-theme-on-surface),.7)}
@media(max-width:610px){.fields{grid-template-columns:repeat(2,minmax(0,1fr))}.flags{gap:2px}.flags :deep(.v-label){font-size:.76rem;white-space:normal}}
</style>
