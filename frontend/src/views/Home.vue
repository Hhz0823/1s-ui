<template>
  <section v-if="commerce || mode.monitor_only" class="workspace-home">
    <header class="workspace-header">
      <h1>{{ $t(commerce ? 'workspace.commerce' : 'workspace.fleet') }}</h1>
      <div class="workspace-actions">
        <v-btn variant="outlined" prepend-icon="mdi-lan" to="/topology">{{ $t('topo.title') }}</v-btn>
        <v-btn :color="commerce ? undefined : 'primary'" :variant="commerce ? 'outlined' : 'flat'" prepend-icon="mdi-server-plus" :to="{path:'/agents', query:{join:'server'}}">{{ $t('agent.enroll') }}</v-btn>
        <template v-if="commerce">
          <v-btn variant="outlined" prepend-icon="mdi-routes" @click="relayTab = 'pools'">{{ $t('relay.mappings') }}</v-btn>
          <v-btn color="primary" prepend-icon="mdi-shuffle-variant" @click="relayTab = 'upstream'">{{ $t('relay.importVless') }}</v-btn>
        </template>
      </div>
    </header>
    <FleetOverview full-list />
    <RelayPool v-if="commerce && relayTab" :visible="true" socks-import :initial-tab="relayTab" @close="relayTab = undefined" />
  </section>
  <Main v-else-if="mode.profile !== 'full'" />
  <Sdwan v-else />
</template>
<script setup lang="ts">
import { computed, defineAsyncComponent, ref } from 'vue'
import Data from '@/store/modules/data'
import FleetOverview from '@/components/dashboard/FleetOverview.vue'
const Sdwan = defineAsyncComponent(() => import('./Sdwan.vue'))
const Main = defineAsyncComponent(() => import('@/components/Main.vue'))
const RelayPool = defineAsyncComponent(() => import('@/layouts/modals/RelayPool.vue'))
const mode = computed(() => Data().controllerMode)
const commerce = computed(() => mode.value.configured === 'commerce')
const relayTab = ref<'upstream' | 'pools'>()
</script>
<style scoped>
.workspace-home { display:grid; grid-template-columns:minmax(0,1fr); gap:16px; }
.workspace-header,.workspace-actions { display:flex; align-items:center; flex-wrap:wrap; gap:10px; }
.workspace-header { justify-content:space-between; }
h1 { margin:0; font-size:1.85rem; line-height:1.3; font-weight:600; letter-spacing:-.025em; }
.workspace-actions .v-btn--variant-outlined { background:var(--ops-surface) !important; border:1px solid var(--ops-border) !important; }
@media (max-width:740px) {
  .workspace-home { gap:12px; }
  h1 { font-size:1.45rem; }
  .workspace-actions { width:100%; gap:6px; }
  .workspace-actions .v-btn { padding-inline:8px !important; flex-grow:1; font-size:.8rem; }
}
@media (max-width:430px) {
  .workspace-actions :deep(.v-btn__prepend) { display:none; }
}
@media (max-width:600px) {
  .workspace-actions:has(:nth-child(4)) { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); }
  .workspace-actions .v-btn { min-height:42px; height:auto; white-space:normal; line-height:1.3; }
  .workspace-actions :deep(.v-btn__content) { white-space:normal; }
}
</style>
