<template>
  <v-main class="app-main">
    <div class="app-page" :data-area="nav.trail.group?.label" :data-page="nav.active">
      <v-alert
        v-if="showHostWarning"
        type="error"
        variant="tonal"
        density="comfortable"
        class="mb-4 host-req-alert"
        border="start"
        prominent
        icon="mdi-server-off"
      >
        <div class="text-subtitle-1 font-weight-bold">{{ $t('hostReq.title') }}</div>
        <div class="text-body-2 mt-1">{{ hostWarningText }}</div>
        <div class="text-caption mt-2 opacity-90">{{ $t('hostReq.hint') }}</div>
        <div class="text-caption mt-1">
          {{ $t('hostReq.minLabel') }}:
          {{ hostReq?.min_cpu_cores ?? 1 }} {{ $t('main.info.core') }} /
          {{ Math.round((hostReq?.min_mem_bytes ?? 512 * 1024 ** 2) / 1024 ** 2) }} MiB
          ·
          {{ $t('hostReq.current') }}:
          {{ hostReq?.cpu_cores ?? '?' }} {{ $t('main.info.core') }} /
          {{ currentMemGb }} GB
        </div>
      </v-alert>
      <v-alert
        v-if="uiOutdated"
        type="warning"
        variant="tonal"
        density="comfortable"
        class="mb-4 host-req-alert"
        border="start"
        icon="mdi-update"
      >
        <div class="text-subtitle-2 font-weight-bold">{{ $t('uiOutdated.title') }}</div>
        <div class="text-body-2 mt-1">{{ $t('uiOutdated.text', { ui: uiOutdated.ui, panel: uiOutdated.panel }) }}</div>
      </v-alert>
      <v-alert v-if="Data().saveWarning" type="warning" closable @click:close="Data().saveWarning = ''">{{ Data().saveWarning }}</v-alert>
      <header v-if="pageTitle" class="page-heading">
        <h1><v-icon v-if="nav.trail.item" class="heading-icon" :icon="nav.trail.item.icon"/>{{ $t(pageTitle) }}</h1>
        <Button v-if="resource && Data().controllerMode.can_control" as-child variant="outline" class="route-shortcut">
          <router-link to="/sdwan/landings"><Icons.Route/>{{ $t('net.routingDesk') }}</router-link>
        </Button>
      </header>
      <FlowNav v-if="['/rules','/outbounds','/inbounds'].includes(route.path)" />
      <router-view :key="route.path" />
    </div>
  </v-main>
</template>

<script lang="ts" setup>
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import { Icons } from '@/components/ui/icons'
import FlowNav from '@/components/routing/FlowNav.vue'
import { useNavigation } from './menu'
import { useRoute } from 'vue-router'
import Data from '@/store/modules/data'
import { i18n } from '@/locales'

const hostReq = computed(() => Data().hostRequirements)
const uiOutdated = computed(() => Data().uiOutdated)
const route = useRoute()
const nav = useNavigation()
const resource = computed(() => ['/inbounds', '/outbounds', '/clients'].includes(route.path))
const pageTitle = computed(() => {
  const { item } = nav.value.trail
  if (resource.value || item?.heading) return item?.title
})

// Only warn when used as cluster control plane (has agents) and below the controller minimum.
const showHostWarning = computed(() => {
  const r = hostReq.value
  return !!(r && r.applies === true && r.ok === false)
})
const currentMemGb = computed(() => {
  const bytes = hostReq.value?.mem_total_bytes
  if (!bytes) return '?'
  return (bytes / (1024 ** 3)).toFixed(2)
})
const hostWarningText = computed(() => {
  const r = hostReq.value
  if (!r) return ''
  const parts: string[] = []
  if (r.ok_cpu === false) {
    parts.push(i18n.global.t('hostReq.cpuFail', { current: r.cpu_cores, min: r.min_cpu_cores }))
  }
  if (r.ok_mem === false) {
    parts.push(i18n.global.t('hostReq.memFail', { current: currentMemGb.value, min: r.min_mem_gb }))
  }
  return parts.join(' · ') || i18n.global.t('hostReq.genericFail')
})
</script>

<style>
.app-main { min-width: 0; position: relative; z-index: 1; }
.app-page {
  position: relative; z-index: 1;
  max-width: 1540px; margin-inline: auto; min-width: 0;
  padding: clamp(18px, 2.2vw, 32px) var(--ui-gutter) 44px;
}
.app-page > .v-row { margin-inline: 0; }
.app-page > .v-row + .v-row { margin-top: 0; }
:where(.page-heading) {
  display: flex; align-items:center; justify-content:space-between; gap:12px;
}
.app-page > .page-heading { flex-wrap:wrap; margin-bottom:var(--ops-gap); }
.app-page .page-heading p { margin:4px 0 0; font-size:.875rem; line-height:1.5; color:rgba(var(--v-theme-on-surface),.68); }
.app-page .page-heading > div { min-width:0; }
.app-page h1 { margin: 0; font-size: var(--ui-title); font-weight: 600; letter-spacing: -.025em; line-height: 1.4; }
.app-page > .v-alert { margin-bottom: 1rem; }
</style>
