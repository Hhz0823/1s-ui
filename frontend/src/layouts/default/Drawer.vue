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
        <span v-if="!rail">1S-UI <Badge variant="outline" dir="ltr" :title="version" class="cn:text-[11px] cn:px-1.5 cn:font-medium cn:rounded-md cn:align-middle cn:tracking-normal">v{{ version.replace(/-preview[.](\d+)$/, ' P$1') }}</Badge><small>{{ panelName && panelName !== '1S-UI' ? panelName : $t('desk.unifiedPanel') }}</small></span>
      </router-link>
      <v-btn v-if="isMobile" ref="dismiss" icon="mdi-close" size="small" variant="text" :aria-label="$t('actions.close')" @click="close"/>
    </div>
    <section v-for="group in sections" :key="group.label" class="rail-group" :data-area="group.label">
      <button v-if="!rail" type="button" class="rail-group-title" :aria-expanded="isOpen(group.label)"
        :aria-controls="'section-'+group.label" @click="open[group.label] = !isOpen(group.label)">
        <Icons.Star v-if="group.label==='fleet.pinned'" :size="14" aria-hidden="true"/>
        {{ $t(group.label) }} <Icons.ChevronDown class="caret" :size="15" aria-hidden="true"/>
      </button>
      <div :id="'section-'+group.label" v-show="rail || isOpen(group.label)">
        <router-link v-for="item in group.items" :key="item.path" :to="item.path" class="rail-link"
          :class="{chosen:nav.active===item.path}" :aria-current="nav.active===item.path?'page':undefined" :aria-label="$t(item.title)" :title="rail ? $t(item.title) : undefined" @click="close">
          <component :is="navIcons[item.icon]" :size="17" aria-hidden="true"/>
          <span v-if="!rail">{{ $t(item.title) }}</span>
          <Icons.House v-if="!rail && item.path===nav.home" class="home-mark" :size="14" :aria-label="$t('fleet.homePage')"/>
        </router-link>
      </div>
    </section>
    <template #append>
      <router-link to="/settings" class="rail-link rail-settings" :aria-current="nav.active==='/settings'?'page':undefined" :class="{chosen:nav.active==='/settings'}" :title="$t('pages.settings')" :aria-label="$t('pages.settings')" @click="close">
        <Icons.Settings2 :size="17" aria-hidden="true"/><span v-if="!rail">{{ $t('pages.settings') }}</span>
      </router-link>
      <button type="button" class="rail-link rail-logout" :title="$t('menu.logout')" :aria-label="$t('menu.logout')" @click="logout">
        <Icons.LogOut :size="17" aria-hidden="true"/><span v-if="!rail">{{ $t('menu.logout') }}</span>
      </button>
    </template>
  </v-navigation-drawer>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { Badge } from '@/components/ui/badge'
import { Icons } from '@/components/ui/icons'
import PanelBrand from '@/components/PanelBrand.vue'
import { logout } from '@/plugins/httputil'
import { navIcons, useNavigation } from './menu'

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
const isOpen = (key:string) => open[key] ?? (
  props.isMobile || key === 'fleet.pinned' || key === nav.value.trail.group?.label ||
  nav.value.groups.slice(0, 2).some(group => group.label === key)
)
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
.rail-top { min-height:68px; justify-content:space-between; }
.brand { color:inherit; font-size:1.22rem; font-weight:700; letter-spacing:-.035em; text-decoration:none; line-height:1.25; min-width:0; }
.brand span { min-width:0; }
.brand small { display:block; margin-top:2px; font-size:.73rem; line-height:1.4; font-weight:450; letter-spacing:0; color:var(--ops-muted); overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
.rail-group { padding-top:8px; }
.rail-top { position:sticky;top:0;z-index:1;background:var(--ops-chrome-fill);padding-inline:5px; }
.rail-group + .rail-group { margin-block-start:9px; }
.rail-group-title {
  width:100%;padding:8px 10px;gap:6px;color:var(--ui-secondary);font-size:.76rem;
  font-weight:500;line-height:1.4;border-radius:var(--ui-radius-control);
}
.rail-group-title .caret {margin-inline-start:auto;transition:transform var(--ui-duration) var(--ui-ease)}
.rail-group-title[aria-expanded=false] .caret {transform:rotate(-90deg)}
:dir(rtl) .rail-group-title[aria-expanded=false] .caret {transform:rotate(90deg)}
.rail-link {
  text-decoration:none;min-height:36px;margin:2px 0;padding:7px 10px;line-height:1.4;
  font-size:.875rem;font-weight:450;border-radius:var(--ui-radius-control);color:var(--ui-label);
  scroll-margin-block-start:72px;transition:background-color var(--ui-duration) var(--ui-ease)
}
.rail-link span {min-width:0;overflow-wrap:anywhere}
.rail-link .home-mark {margin-inline-start:auto;color:var(--ui-secondary)}
.rail-link :deep(svg) {flex:none;stroke-width:1.75}
.rail-link:hover,.rail-group-title:hover {background:var(--ops-control-fill)}
.rail-link.chosen {
  font-weight:610;
  background:linear-gradient(90deg,color-mix(in srgb,var(--ui-link) 14%,transparent),color-mix(in srgb,var(--ui-link) 4%,transparent));
  color:var(--ui-label);
  box-shadow:inset 2.5px 0 0 var(--ui-link);
}
.rail-link.chosen :deep(svg) {color:var(--ui-link);filter:drop-shadow(0 0 6px color-mix(in srgb,var(--ui-link) 35%,transparent))}
:dir(rtl) .rail-link.chosen {box-shadow:inset -2.5px 0 0 var(--ui-link)}
.rail-link:focus-visible,.rail-group-title:focus-visible{outline:2px solid var(--ui-link);outline-offset:1px}
.rail-link.chosen :deep(.v-icon) { color:inherit; }
.workspace-rail :deep(.v-navigation-drawer__append) { border-top:1px solid var(--ops-chrome-edge); padding:9px 12px max(12px, env(safe-area-inset-bottom)); }
.rail-logout { width:100%; }
.rail-logout:hover { color:rgb(var(--v-theme-error)); }
.compact .rail-link,.compact .rail-top { justify-content:center; padding-inline:0; }
.compact .rail-group+.rail-group { margin-top:5px; }
@media(min-width:960px) and (max-height:820px) {
  .rail-top {min-height:60px}
  .rail-group+.rail-group {margin-top:5px}
  .rail-group {padding-top:3px}
  .rail-link {min-height:37px}
}
@media(max-width:959px),(pointer:coarse) { .rail-link,.rail-group-title {min-height:44px;} }
</style>
