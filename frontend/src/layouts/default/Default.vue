<template>
  <v-app
    class="app-root"
    :class="[
      `ui-style--${uiStyle}`,
      `ui-density--${uiDensity}`,
    ]"
  >
    <SciFiField v-if="!bgImage" class="app-ambient-field" />
    <div
      v-if="bgImage"
      class="app-bg-image"
      :style="{
        backgroundImage: `url(${bgImage})`,
        backgroundSize: bgFit,
        backgroundPosition: bgPosition,
        filter: `blur(${bgBlur}px) saturate(${bgSaturate})`,
        opacity: Number(bgOpacity) / 100,
      }"
    ></div>
    <drawer
      v-if="menuPosition !== 'top' || isMobile"
      :isMobile="isMobile"
      :displayDrawer="drawerOpen"
      :expanded="drawerExpanded"
      @closeDrawer="closeDrawer"
    />
    <default-bar
      :isMobile="isMobile"
      :menuPosition="menuPosition"
      :drawerOpen="drawerOpen"
      :expanded="drawerExpanded"
      @toggleDrawer="toggleDrawer"
    />
    <default-view :inert="isMobile && drawerOpen" />
  </v-app>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import DefaultBar from './AppBar.vue'
import Drawer from './Drawer.vue'
import DefaultView from './View.vue'
import SciFiField from '@/components/SciFiField.vue'
import { useDisplay } from 'vuetify'
import { readUiPrefs, uiPreferenceEvent } from '@/utils/uiPreferences'
import bgAsset from '@/assets/panel-backdrop.svg'

const { smAndDown } = useDisplay()
const drawerOpen = ref(false)
const drawerExpanded = ref(localStorage.getItem('drawerExpanded') !== 'false')

const toggleDrawer = () => {
  if (isMobile.value) {
    drawerOpen.value = !drawerOpen.value
    return
  }

  if (menuPosition.value !== 'top') {
    drawerExpanded.value = !drawerExpanded.value
    localStorage.setItem('drawerExpanded', drawerExpanded.value ? 'true' : 'false')
  }
}

const closeDrawer = () => {
  if (isMobile.value) drawerOpen.value = false
}

const isMobile = smAndDown

const uiPrefs = ref(readUiPrefs())
const refreshUiPrefs = () => { uiPrefs.value = readUiPrefs() }
const documentUiClasses = [
  'ui-style--panel',
  'ui-style--glass',
  'ui-style--solid',
  'ui-style--clear',
  'ui-density--comfortable',
  'ui-density--compact',
]
const syncDocumentUiClasses = () => {
  document.body.classList.remove(...documentUiClasses)
  document.body.classList.add(`ui-style--${uiStyle.value}`, `ui-density--${uiDensity.value}`)
}

onMounted(() => {
  window.addEventListener(uiPreferenceEvent, refreshUiPrefs)
  window.addEventListener('storage', refreshUiPrefs)
})
onBeforeUnmount(() => {
  window.removeEventListener(uiPreferenceEvent, refreshUiPrefs)
  window.removeEventListener('storage', refreshUiPrefs)
  document.body.classList.remove(...documentUiClasses)
})

const bgImage = computed(() => {
  if (uiPrefs.value.uiStyle === 'panel' || uiPrefs.value.bgPreset === 'none') return ''
  if (uiPrefs.value.bgPreset === 'custom') return uiPrefs.value.bgImage
  return bgAsset
})
const bgBlur = computed(() => uiPrefs.value.bgBlur)
const bgOpacity = computed(() => uiPrefs.value.bgOpacity)
const bgSaturate = computed(() => uiPrefs.value.bgSaturate)
const bgFit = computed(() => uiPrefs.value.bgFit)
const bgPosition = computed(() => uiPrefs.value.bgPosition)
const uiStyle = computed(() => uiPrefs.value.uiStyle)
const uiDensity = computed(() => uiPrefs.value.uiDensity)
const menuPosition = computed(() => uiPrefs.value.menuPosition)

watch([uiStyle, uiDensity], syncDocumentUiClasses, { immediate: true })

watch([smAndDown, menuPosition], ([mobile, position]) => {
  drawerOpen.value = !mobile && position !== 'top'
}, { immediate: true })

</script>

<style>
.app-root {
  background: rgb(var(--v-theme-background));
  --ops-surface: rgb(var(--v-theme-surface));
  --ops-border: var(--ui-separator);
  --ops-muted: rgba(var(--v-theme-on-surface), 0.68);
  --ops-radius: var(--app-surface-radius);
  --ops-gap: clamp(12px, 1.5vw, 22px);
  --ops-control-fill: rgba(var(--v-theme-on-surface), 0.06);
  --ops-control-shadow: 0 1px 3px rgba(var(--v-theme-on-surface), 0.12);
  --ops-press-ease: cubic-bezier(0.23, 1, 0.32, 1);
  --ops-card-shadow: 0 2px 5px rgba(20, 37, 48, 0.035), 0 8px 24px rgba(20, 37, 48, 0.045);
  --ops-chrome-fill: rgb(var(--v-theme-surface));
  --ops-chrome-blur: none;
  --ops-chrome-edge: rgba(var(--v-theme-on-surface), 0.09);
  --ops-chrome-shadow: 0 8px 28px rgba(14, 32, 44, 0.14), 0 1px 3px rgba(14, 32, 44, 0.09);
}

@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .app-root:where(:not(.ui-style--solid)) {
    --ops-chrome-fill: rgba(var(--v-theme-surface), 0.88);
    --ops-chrome-blur: blur(20px) saturate(145%);
  }
}

@media (prefers-reduced-transparency: reduce), (prefers-contrast: more) {
  .app-root {
    --ops-chrome-fill: rgb(var(--v-theme-surface));
    --ops-chrome-blur: none;
    --ops-chrome-edge: rgba(var(--v-theme-on-surface), 0.28);
  }
}

.app-root:is(.ui-style--glass, .ui-style--clear) {
  --ops-surface: rgba(var(--v-theme-surface), 0.83);
}

.app-root.ui-density--compact {
  --ops-gap: 10px;
}

.app-ambient-field {
  position: fixed !important;
  inset: 0;
  z-index: 0;
  pointer-events: none;
}

</style>
