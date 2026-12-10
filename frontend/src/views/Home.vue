<template>
  <section v-if="commerce || mode.monitor_only" class="workspace-home">
    <header class="workspace-header">
      <h1>{{ $t(commerce ? 'workspace.commerce' : 'workspace.fleet') }}</h1>
      <div class="workspace-actions">
        <v-btn v-if="commerce" color="primary" prepend-icon="mdi-shuffle-variant" @click="importing = true">{{ $t('relay.importVless') }}</v-btn>
        <v-btn :color="commerce ? undefined : 'primary'" :variant="commerce ? 'tonal' : 'flat'" prepend-icon="mdi-server-plus" :to="{path:'/agents', query:{join:'server'}}">{{ $t('agent.enroll') }}</v-btn>
      </div>
    </header>
    <FleetOverview full-list />
    <RelayPool v-if="commerce && importing" :visible="true" socks-import @close="importing = false" />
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
const importing = ref(false)
</script>
<style scoped>
.workspace-home { display:grid; gap:var(--ops-gap,16px); }
.workspace-header,.workspace-actions { display:flex; align-items:center; flex-wrap:wrap; gap:10px; }
.workspace-header { justify-content:space-between; }
h1 { font-size:clamp(24px,3vw,34px); font-weight:600; letter-spacing:-.025em; }
</style>
