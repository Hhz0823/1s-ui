<script setup lang="ts">
import { isOpenWrtLite as lite } from '@/utils/panelRoles'
import { onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { fetchBackendObject } from '@/utils/backend'
import { bytes } from '@/utils/monitor'
import UsageBar from './UsageBar.vue'

type Storage = { current: number; total: number }
type Host = {
  cpu?: number
  mem?: Storage
  dsk?: Storage
  sbd?: {running: boolean}
  xry?: {running: boolean;disabled?: boolean}
}
const props = defineProps<{ updated: number }>()
const host = shallowRef<Host>()
const failed = ref(false)
const endpoint = 'api/status?r=cpu,mem,dsk,sbd' + (lite ? '' : ',xry')
const ctl = new AbortController()
let reading = false

// Follow the parent page's manual/automatic refresh policy, without a second timer.
watch(() => props.updated, async () => {
  if (reading || document.hidden) return
  reading = true
  try {
    host.value = await fetchBackendObject<Host>(endpoint, {signal:ctl.signal})
    failed.value = false
  } catch {
    failed.value = true
    host.value = undefined
  } finally {
    reading = false
  }
}, { immediate:true })
onBeforeUnmount(() => ctl.abort())
const pct = (v?: Storage) => v && v.total > 0 && Number.isFinite(v.current) ? v.current * 100 / v.total : undefined
const size = (v?: Storage) => v && pct(v) != null ? `${bytes(v.current)} / ${bytes(v.total)}` : undefined
</script>

<template>
  <section class="local-summary">
    <header>
      <router-link to="/system/overview">
        <v-icon icon="mdi-chip" size="20" />
        {{ $t('ops.localResources') }}
        <v-icon icon="mdi-chevron-right" size="16"/>
      </router-link>
      <router-link class="action" to="/inbounds?create=quick">
        <v-icon icon="mdi-plus" size="16"/>{{ $t('pages.quickAddNode') }}
      </router-link>
    </header>
    <div class="local-grid" v-if="host">
      <router-link class="engines" to="/network-center?tab=cores">
        <span :data-running="host.sbd?.running">sing-box <small>{{host.sbd ? $t(host.sbd.running ? 'main.info.runningYes' : 'main.info.runningNo') : '—'}}</small></span>
        <span v-if="!lite" :data-running="host.xry?.running">Xray-core <small>{{host.xry ? $t(host.xry.running ? 'main.info.runningYes' : 'main.info.runningNo') : '—'}}</small></span>
      </router-link>
      <UsageBar :value="host.cpu" :label="$t('dash.cpu')"/>
      <UsageBar metric="memory" :value="pct(host.mem)" :detail="size(host.mem)" :label="$t('dash.memory')"/>
      <UsageBar metric="disk" :value="pct(host.dsk)" :detail="size(host.dsk)" :label="$t('dash.disk')"/>
    </div>
    <p v-else role="status">{{ $t(failed?'fleet.pulse.paused':'fleet.pulse.connecting') }}</p>
  </section>
</template>

<style scoped>
.local-summary { background:var(--ui-surface); border:1px solid var(--ui-separator); border-radius:var(--ui-radius-card); box-shadow:var(--ui-shadow); }
header,.engines span,header a { display:flex; align-items:center; gap:8px; }
header { justify-content:space-between; padding:11px var(--ui-inset); border-bottom:1px solid var(--ui-separator); flex-wrap:wrap; }
.local-summary a { color:var(--ui-label); font-weight:560; text-decoration:none; min-height:32px; }
.local-summary header a:hover,.local-summary a svg,.local-summary header .action { color:var(--ui-link); }
.local-summary header .action { gap:3px; font-size:.84rem; }
.local-grid { display:grid; grid-template-columns:1fr repeat(3,1fr); align-items:center; gap:clamp(18px,3vw,52px); padding:var(--ui-inset); }
.engines { display:grid; gap:7px; font-size:.88rem; }
.engines span::before { content:""; width:7px; height:7px; background:var(--ui-tertiary); border-radius:50%; }
.engines span[data-running=true]::before { background:var(--mint); box-shadow:0 0 0 4px color-mix(in srgb,var(--mint) 10%,transparent); }
.engines small { margin-inline-start:auto; font-size:.78rem; font-weight:450; color:var(--ui-secondary); }
.local-summary p { color:var(--ui-secondary); padding:var(--ui-inset); }
@media(max-width:1020px){.local-grid{grid-template-columns:repeat(2,minmax(0,1fr))}}
@media(max-width:560px){
  .local-grid{grid-template-columns:1fr;gap:16px}
  .local-summary header a{font-size:.89rem}
}
</style>
