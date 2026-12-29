<template>
  <v-navigation-drawer
    id="panel-navigation" :model-value="displayDrawer" :temporary="isMobile" :permanent="!isMobile"
    :width="isMobile ? 298 : 230" :rail="rail" :rail-width="66"
    :inert="isMobile && !displayDrawer" :aria-hidden="isMobile && !displayDrawer ? true : undefined"
    :retain-focus="isMobile" :tag="isMobile ? 'div' : 'nav'" :role="isMobile ? 'dialog' : undefined"
    :aria-modal="isMobile && displayDrawer ? 'true' : undefined" :aria-label="$t('ops.navigation')"
    class="workspace-rail" :class="{ compact:rail }"
    @update:model-value="open => !open && close()" @keydown.esc="close"
  >
    <div class="rail-top">
      <router-link class="brand" to="/" aria-label="1S-UI" @click="close">
        <PanelBrand />
        <span v-if="!rail">1S-UI <bdi :title="version" dir="ltr">v{{ version.replace(/-preview[.](\d+)$/, ' P$1') }}</bdi><small>{{ panelName && panelName !== '1S-UI' ? panelName : $t(roleLabel) }}</small></span>
      </router-link>
      <v-btn v-if="isMobile" ref="dismiss" icon="mdi-close" size="small" variant="text" :aria-label="$t('actions.close')" @click="close"/>
    </div>
    <section v-for="group in sections" :key="group.label" class="rail-group" :data-area="group.label">
      <button v-if="!rail" type="button" class="rail-group-title" :aria-expanded="isOpen(group.label)"
        :aria-controls="'section-'+group.label" @click="open[group.label] = !isOpen(group.label)">
        <v-icon v-if="group.label==='fleet.pinned'" icon="mdi-star" size="14"/>
        {{ $t(group.label) }} <v-icon icon="mdi-chevron-down" size="16"/>
      </button>
      <div :id="'section-'+group.label" v-show="rail || isOpen(group.label)">
        <router-link v-for="item in group.items" :key="item.path" :to="item.path" class="rail-link"
          :class="{chosen:nav.active===item.path}" :aria-current="nav.active===item.path?'page':undefined" :aria-label="$t(item.title)" :title="rail ? $t(item.title) : undefined" @click="close">
          <v-icon :icon="item.icon" size="19"/>
          <span v-if="!rail">{{ $t(item.title) }}</span>
        </router-link>
      </div>
    </section>
    <template #append>
      <router-link to="/settings" class="rail-link rail-settings" :class="{chosen:nav.active==='/settings'}" :title="$t('pages.settings')" :aria-label="$t('pages.settings')" @click="close">
        <v-icon icon="mdi-cog-outline" size="19"/><span v-if="!rail">{{ $t('pages.settings') }}</span>
      </router-link>
      <button type="button" class="rail-link rail-logout" :title="$t('menu.logout')" :aria-label="$t('menu.logout')" @click="logout">
        <v-icon icon="mdi-logout" size="18"/><span v-if="!rail">{{ $t('menu.logout') }}</span>
      </button>
    </template>
  </v-navigation-drawer>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import PanelBrand from '@/components/PanelBrand.vue'
import Data from '@/store/modules/data'
import { logout } from '@/plugins/httputil'
import { useNavigation } from './menu'

const props = defineProps<{isMobile:boolean,displayDrawer:boolean,expanded:boolean}>()
const emit = defineEmits<{closeDrawer:[]}>()
const nav = useNavigation()
const sections = computed(() => {
  const { groups, more, pins, dock } = nav.value
  const favorites = pins.filter(i => !props.isMobile || !dock.includes(i))
  const rest = (props.isMobile ? more : groups)
    .map(g => ({...g, items:g.items.filter(item => item.path !== '/settings' && !pins.includes(item))}))
    .filter(g => g.items.length)
  if (favorites.length) rest.unshift({label:'fleet.pinned',items:favorites})
  return rest
})
const version = __APP_VERSION__
const rail = computed(() => !props.isMobile && !props.expanded)
const open = reactive<Record<string, boolean>>({})
const panelName = window.__SUI_CONFIG__?.panelName?.trim()
const roleLabel = computed(() => {
  const {profile,configured} = Data().controllerMode
  if (profile === 'monitor') return 'setting.roleMonitor'
  if (profile === 'client') return 'setting.roleClient'
  return configured === 'commerce' ? 'workspace.commerce' : 'setting.roleFull'
})
const isOpen = (key:string) => open[key] ?? (key === nav.value.trail.group?.label || key === 'fleet.pinned' || key === 'desk.monitor' || key === 'desk.resources' || props.isMobile)
watch(() => nav.value.pinned ? 'fleet.pinned' : nav.value.trail.group?.label, group => { if (group) open[group] = true })
const dismiss = ref<{ $el:HTMLElement }>()
const close = () => { if (props.isMobile) emit('closeDrawer') }
watch(() => props.isMobile && props.displayDrawer, shown => {
  if (shown) dismiss.value?.$el.focus({preventScroll:true})
  else if (props.isMobile) document.getElementById('panel-navigation-toggle')?.focus({preventScroll:true})
}, {flush:'post'})
</script>

<style scoped>
.workspace-rail.v-navigation-drawer { background:var(--ops-chrome-fill); border-inline-end:1px solid var(--ops-chrome-edge); backdrop-filter:var(--ops-chrome-blur); color:var(--ui-label); }
.workspace-rail :deep(.v-navigation-drawer__content) { padding:0 12px 12px; scrollbar-width:thin; }
.rail-top,.brand,.rail-link,.rail-group-title { display:flex; align-items:center; gap:11px; min-width:0; }
.rail-top { min-height:76px; justify-content:space-between; margin:0 7px; }
.brand { color:inherit; font-size:1.22rem; font-weight:700; letter-spacing:-.035em; text-decoration:none; line-height:1.25; min-width:0; }
.brand bdi { white-space:nowrap; font-size:.675rem; font-weight:550; color:var(--ui-link); padding:2px 5px; background:rgba(var(--v-theme-primary),.085); border-radius:5px; vertical-align:middle; letter-spacing:0; }
.brand span { min-width:0; }
.brand small { display:block; margin-top:2px; font-size:.73rem; line-height:1.4; font-weight:450; letter-spacing:0; color:var(--ops-muted); overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
.rail-group { padding-top:5px; }
[data-area="fleet.pinned"] .rail-group-title { color:var(--ui-link); }
[data-area="fleet.pinned"] .rail-group-title .v-icon:first-child { order:0; }
.rail-top { position:sticky; top:0; z-index:1; background:var(--ops-chrome-fill); margin-inline:0; padding-inline:7px; }
.rail-top::after { content:""; position:absolute; inset:auto 0 0; height:1px; background:linear-gradient(90deg,var(--ops-chrome-edge),transparent); }
.rail-group + .rail-group { margin-top:8px; }
.rail-group-title { width:100%; padding:8px 11px; justify-content:space-between; color:var(--ops-muted); font-weight:590; font-size:.76rem; border-radius:8px; }
.rail-group-title::after { content:''; height:1px; flex:1; background:var(--ops-chrome-edge); }
.rail-group-title .v-icon { order:2; transition:transform var(--ui-duration) var(--ui-ease); }
.rail-group-title[aria-expanded=false] .v-icon { transform:rotate(-90deg); }
:dir(rtl) .rail-group-title[aria-expanded=false] .v-icon { transform:rotate(90deg); }
.rail-group-title:hover { background:var(--ops-control-fill); }
.rail-group-title[aria-expanded=false] { min-height:38px; }
.rail-link { text-decoration:none; min-height:40px; margin:2px 0; padding:7px 11px; line-height:1.4; font-size:.875rem; font-weight:500; border-radius:var(--ui-radius-control); color:color-mix(in srgb,var(--ui-label) 84%,var(--ui-surface)); transition:background-color var(--ui-duration) ease,color var(--ui-duration) ease; overflow-wrap:anywhere; }
.rail-link :deep(.v-icon) { color:var(--ops-muted); }
.rail-link:hover { background:var(--ops-control-fill); }
.rail-link.chosen { position:relative; color:var(--area-color,var(--ui-link)); background:linear-gradient(99deg,color-mix(in srgb,currentColor 16%,transparent),color-mix(in srgb,currentColor 6%,transparent)); font-weight:620; box-shadow:inset 0 0 0 1px color-mix(in srgb,currentColor 11%,transparent); }
.workspace-rail:not(.compact) .rail-link.chosen::before { content:""; height:17px; width:3px; position:absolute; inset-inline-start:0; background:currentColor; border-radius:5px; box-shadow:0 0 10px color-mix(in srgb,currentColor 45%,transparent); }
.rail-link:focus-visible,.rail-group-title:focus-visible{outline:2px solid var(--ui-link);outline-offset:1px}
.rail-link.chosen :deep(.v-icon) { color:inherit; }
.workspace-rail :deep(.v-navigation-drawer__append) { border-top:1px solid var(--ops-chrome-edge); padding:9px 12px max(12px, env(safe-area-inset-bottom)); }
.rail-logout { width:100%; }
.rail-logout:hover { color:rgb(var(--v-theme-error)); }
.compact .rail-link,.compact .rail-top { justify-content:center; padding-inline:0; }
.compact .rail-group+.rail-group { margin-top:5px; border-top:1px solid var(--ops-chrome-edge); }
@media(max-width:959px),(pointer:coarse) { .rail-link,.rail-group-title {min-height:44px;} }
</style>
