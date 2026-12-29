<template>
  <button v-if="route" type="button" class="path-preview" :data-state="route.state"
    :aria-label="description" :title="description" @click.stop="$emit('open')">
    <bdi dir="ltr" class="hop">
      <span>{{ route.from || '—' }}</span>
      <svg viewBox="0 0 42 14" width="42" height="14" fill="none" stroke="currentColor" aria-hidden="true">
        <path d="M2 7H38" stroke-width="1.5"/><path d="m32 2 6 5-6 5" stroke-width="1.5"/>
        <circle cx="3" cy="7" r="2.5" fill="currentColor"/>
      </svg>
      <RegionFlag v-if="route.to" :region="route.to" decorative/>
      <span>{{ route.to || t('routes.unknown') }}</span>
    </bdi>
    <bdi class="protocol">{{ label }}</bdi>
    <span v-if="route.probe" class="probe">{{ t('routes.probe') }}</span>
    <span v-else-if="route.state !== 'active'" class="state">{{ t('routes.'+route.state) }}</span>
    <bdi v-if="rows.length > 1" class="more">+{{ rows.length - 1 }}</bdi>
    <v-icon icon="mdi-chevron-right" size="15"/>
  </button>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
import RegionFlag from '@/components/RegionFlag.vue'
import {protocolLabel,type FleetPath} from '@/utils/fleetRoutes'
import {regionName} from '@/utils/monitor'

const props=defineProps<{rows:FleetPath[]}>()
defineEmits<{open:[]}>()
const {t,locale}=useI18n()
const route=computed(()=>props.rows[0])
const label=computed(()=>route.value?.protocol ? protocolLabel(route.value.protocol) : t('routes.title'))
const description=computed(()=>{
  const p=route.value
  const region=(code:string)=>regionName(code,locale.value) || code || t('routes.unknown')
  return [t('routes.paths',{n:props.rows.length}),region(p.from)+' → '+region(p.to),label.value,
    p.active ? t('routes.flows',{n:p.active}) : t('routes.'+p.state)].join(' · ')
})
</script>

<style scoped>
.path-preview,.hop { display:flex; align-items:center; min-width:0; gap:7px; }
.path-preview {
  --path-color:var(--ui-link); width:100%; min-height:36px; padding:6px 8px;
  border:1px solid color-mix(in srgb,var(--path-color) 12%,transparent);
  background:color-mix(in srgb,var(--path-color) 6%,transparent); border-radius:var(--ui-radius-control);
  color:var(--path-color); line-height:1.35; font-size:.77rem; text-align:start; flex-wrap:wrap;
}
.path-preview:hover,.path-preview:focus-visible { border-color:currentColor; }
.path-preview[data-state=active] { --path-color:var(--mint); }
.path-preview:is([data-state=failed],[data-state=offline],[data-state=stale]) { --path-color:rgb(var(--v-theme-warning)); }
.hop { gap:5px; font-weight:640; }
.hop span { overflow-wrap:anywhere; }
.hop svg { flex-shrink:0; }
.path-preview:not([data-state=active]) path:first-child { stroke-dasharray:3 3; }
.protocol { color:var(--ui-label); margin-inline-end:auto; overflow-wrap:anywhere; }
.state,.probe { font-size:.72rem; }
.more { font-variant-numeric:tabular-nums; }
@media(prefers-reduced-motion:no-preference) {
  :root:not([data-motion=static]) [data-state=active]:is(:hover,:focus-visible) circle { animation:hop .95s ease-in-out infinite; }
}
@keyframes hop { from { transform:translateX(0); } to { transform:translateX(32px); } }
</style>
