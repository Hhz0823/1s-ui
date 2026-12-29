<template>
  <button type="button" class="resource-name list-main" :aria-label="$t('actions.edit')+' · '+name" :title="name">
    <span class="resource-symbol" aria-hidden="true">
      <v-icon v-if="icon" :icon="icon" size="17"/>
      <template v-else>{{ Array.from(name || '')[0]?.toUpperCase() }}</template>
    </span>
    <bdi>{{ name }}</bdi>
  </button>
</template>
<script setup lang="ts">
defineProps<{name:string, icon?:string}>()
</script>
<style scoped>
.resource-name { --tone:var(--area-color,var(--ui-link)); display:inline-flex; align-items:center; text-align:start; gap:10px; max-width:100%; min-height:34px; line-height:1.4; color:var(--ui-label); }
.resource-name bdi { overflow-wrap:anywhere; }
.resource-symbol { display:grid; place-items:center; width:31px; height:31px; border-radius:var(--ui-radius-control); flex:none; font-weight:650; font-size:.83rem; color:var(--tone); background:color-mix(in srgb,var(--tone) 11%,transparent); border:1px solid color-mix(in srgb,var(--tone) 14%,transparent); }
.resource-name[data-engine=xray] { --tone:var(--violet); }
.resource-name[data-engine=sing-box] { --tone:var(--mint); }
.resource-name:focus-visible,.resource-name:hover { color:var(--ui-link); }
.resource-name:active .resource-symbol { background:color-mix(in srgb,var(--tone) 21%,transparent); }
@media(max-width:620px) { .resource-symbol { width:27px; height:27px; } .resource-name { gap:7px; } }
</style>
