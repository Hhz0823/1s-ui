<template>
  <v-app-bar class="workspace-bar" :elevation="0" :height="isMobile ? 54 : 60" :inert="isMobile && drawerOpen">
    <router-link v-if="isMobile || menuPosition==='top'" to="/" class="wordmark">
      <PanelBrand/> <strong>1S-UI</strong>
    </router-link>
    <nav v-if="menuPosition==='top' && !isMobile" class="sections" :aria-label="$t('ops.navigation')">
      <v-menu v-for="group in nav.groups" :key="group.label" location="bottom start" :offset="6">
        <template #activator="{props}">
          <v-btn v-bind="props" variant="text" append-icon="mdi-chevron-down" :active="nav.trail.group===group">{{ $t(group.label) }}</v-btn>
        </template>
        <v-list nav min-width="202">
          <v-list-item v-for="item in group.items" :key="item.path" :to="item.path" :title="$t(item.title)"
            :active="nav.active===item.path" color="primary" :prepend-icon="item.icon" />
        </v-list>
      </v-menu>
    </nav>
    <div v-else-if="!isMobile" class="trail">
      <v-btn icon="mdi-page-layout-sidebar-left" size="small" variant="text" :aria-label="$t('ops.navigation')"
        :aria-expanded="expanded" aria-controls="panel-navigation" @click="emit('toggleDrawer')"/>
      <span v-if="nav.trail.group">{{ $t(nav.trail.group.label) }}</span>
      <v-icon v-if="nav.trail.group" class="crumb" icon="mdi-chevron-right" size="15" />
      <router-link v-if="nested" to="/agents">{{ $t('pages.agents') }}</router-link>
      <v-icon v-if="nested" class="crumb" icon="mdi-chevron-right" size="15"/>
      <strong>{{ $t(nested || !nav.trail.item ? String(route.name) : nav.trail.item.title) }}</strong>
    </div>
    <v-spacer/>
    <div class="bar-tools">
      <button ref="findBtn" type="button" class="find-page" aria-keyshortcuts="Meta+K Control+K" :aria-label="$t('desk.find')" @click="openModal(findBtn)">
        <v-icon icon="mdi-magnify" size="19"/><span>{{ $t('desk.find') }}</span><kbd>{{ shortcut }}</kbd>
      </button>
      <v-menu location="bottom end" :offset="8">
        <template #activator="{props}">
          <v-btn v-bind="props" icon="mdi-translate" variant="text" size="small" :aria-label="$t('ops.language')" :title="$t('ops.language')"/>
        </template>
        <v-list nav min-width="164">
          <v-list-item v-for="language in languages" :key="language.value" :title="language.title" :active="language.value===locale" @click="changeLocale(language.value)"/>
        </v-list>
      </v-menu>
      <v-menu :close-on-content-click="false" location="bottom end" :offset="8">
        <template #activator="{props}">
          <v-btn v-bind="props" icon="mdi-palette-outline" variant="text" size="small" :aria-label="$t('ops.appearance')" :title="$t('ops.appearance')"/>
        </template>
        <v-card class="pa-3" width="min(344px, 92vw)">
          <ThemePicker compact/>
          <v-btn block variant="text" prepend-icon="mdi-tune-variant" to="/settings?tab=t1" class="mt-2">{{ $t('setting.themeMore') }}</v-btn>
        </v-card>
      </v-menu>
      <v-btn v-if="menuPosition==='top' && !isMobile" variant="text" size="small" icon="mdi-logout" :aria-label="$t('menu.logout')" :title="$t('menu.logout')" @click="logout"/>
    </div>
  </v-app-bar>

  <v-footer v-if="isMobile" app tag="nav" class="workspace-dock" name="mobile-navigation" :inert="drawerOpen" :aria-label="$t('ops.navigation')">
    <router-link v-for="item in nav.dock" :key="item.path" :to="item.path" :class="{selected:nav.active===item.path}">
      <v-icon :icon="item.icon" size="21"/><span>{{ $t(mobileLabels[item.path] || item.title) }}</span>
    </router-link>
    <button id="panel-navigation-toggle" type="button" aria-haspopup="dialog" aria-controls="panel-navigation" :aria-expanded="drawerOpen"
      :class="{selected:drawerOpen || !nav.dock.some(i => i.path===nav.active)}" @click="emit('toggleDrawer')">
      <v-icon icon="mdi-dots-horizontal" size="21"/><span>{{ $t('ops.more') }}</span>
    </button>
  </v-footer>

  <v-dialog v-model="searching" max-width="520" scrollable :aria-label="$t('desk.find')" @after-leave="onDialogLeft">
    <v-card class="page-search" @keydown.esc="onEscape">
      <v-text-field ref="searchInput" v-model="query" :placeholder="$t('desk.find')" :aria-label="$t('desk.find')" hide-details clearable
        prepend-inner-icon="mdi-magnify" @compositionstart="composing=true" @compositionend="composing=false" @blur="composing=false" @keydown="onInputKeydown"/>
      <v-list ref="searchList" nav density="compact" class="search-results">
        <v-list-item v-for="(item, index) in results" :key="item.path"
          :prepend-icon="item.icon" :title="$t(item.title)" :to="item.path" :active="item.path===nav.active"
          @click="closeOnSelect" @keydown.up="onResultUp($event, index)">
          <template #append><small>{{ $t(item.label) }}</small></template>
        </v-list-item>
        <v-list-item v-if="!results.length" :title="$t('panelUX.noMatch')"/>
      </v-list>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onBeforeUnmount, ref } from 'vue'
import { useLocale } from 'vuetify'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { languages } from '@/locales'
import { logout } from '@/plugins/httputil'
import { hasOpenOverlay, useNavigation } from './menu'
import ThemePicker from '@/components/ThemePicker.vue'
import PanelBrand from '@/components/PanelBrand.vue'

const props = defineProps<{ isMobile:boolean,menuPosition:string,drawerOpen:boolean,expanded:boolean }>()
const emit = defineEmits<{toggleDrawer:[]}>()
const nav = useNavigation()
const route = useRoute()
const router = useRouter()
const nested = computed(() => route.path.startsWith('/agents/'))
const { locale,t } = useI18n()
const vuetifyLocale = useLocale()
const mobileLabels:Record<string,string> = {
  '/':'pages.home','/agents':'ops.mobileServers','/proxy-monitors':'ops.mobileMonitor',
  '/sdwan/landings':'net.mobileRouting','/inbounds':'desk.entries','/clients':'pages.clients',
}
function changeLocale(lang:string) {
  locale.value = lang
  vuetifyLocale.current.value = lang
  localStorage.setItem('locale',lang)
  window.location.reload()
}

const searching = ref(false)
const composing = ref(false)
const findBtn = ref<HTMLButtonElement | null>(null)
const searchInput = ref<{ focus(): void }>()
const searchList = ref<{ focus(position: 'first'): void }>()
let returnFocusEl: HTMLElement | null = null
const shortcut = /Mac/i.test(navigator.platform) ? '⌘ K' : 'Ctrl K'
const query = ref('')
const results = computed(() => {
  const needle = query.value?.trim().toLocaleLowerCase()
  return nav.value.groups.flatMap(({ label, items }) => items.filter(item => {
    if (!needle) return true
    const names = [t(label), t(item.title), item.path]
    if (item.path === '/inbounds') names.push(t('topo.batchTitle'), 'vless', 'socks5')
    return names.some(name => name.toLocaleLowerCase().includes(needle))
  }).map(item => ({ ...item, label })))
})
function isIme(e: KeyboardEvent) {
  return composing.value || e.isComposing || e.key === 'Process' || e.keyCode === 229
}
async function openModal(trigger?: HTMLElement | null) {
  const active = document.activeElement
  // A quick reopen can interrupt the previous leave transition.
  returnFocusEl = trigger ?? returnFocusEl ?? (active instanceof HTMLElement && active !== document.body ? active : findBtn.value)
  composing.value = false
  query.value = ''
  searching.value = true
  await nextTick()
  if (searching.value) searchInput.value?.focus()
}
function closeOnSelect() {
  returnFocusEl = null
  searching.value = false
}
function onDialogLeft() {
  if (searching.value) return
  if (returnFocusEl) {
    const target = returnFocusEl.isConnected ? returnFocusEl : findBtn.value
    target?.focus({ preventScroll: true })
    returnFocusEl = null
  }
}
function onEscape(e: KeyboardEvent) {
  if (isIme(e)) {
    e.stopPropagation()
    return
  }
  e.preventDefault()
  searching.value = false
}
function onInputKeydown(e: KeyboardEvent) {
  if (!(e.target instanceof HTMLInputElement) || isIme(e) || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
  if (e.key === 'Enter') {
    e.preventDefault()
    if (!results.value.length) return
    const targetPath = results.value[0].path
    closeOnSelect()
    router.push(targetPath)
  } else if (e.key === 'ArrowDown') {
    e.preventDefault()
    if (results.value.length) searchList.value?.focus('first')
  }
}
// Vuetify handles navigation within the list. Up from its first item exits to the field.
function onResultUp(e: KeyboardEvent, index: number) {
  if (index !== 0 || isIme(e) || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
  e.preventDefault()
  e.stopPropagation()
  searchInput.value?.focus()
}
function openSearch(e: KeyboardEvent) {
  if (e.defaultPrevented || isIme(e) || e.altKey || e.shiftKey) return
  if (!(e.metaKey || e.ctrlKey) || e.key.toLowerCase() !== 'k') return
  if (searching.value) {
    e.preventDefault()
    if (!e.repeat) searchInput.value?.focus()
    return
  }
  if (e.repeat || (props.isMobile && props.drawerOpen)) return
  if (hasOpenOverlay()) return
  e.preventDefault()
  openModal()
}
onMounted(() => document.addEventListener('keydown', openSearch))
onBeforeUnmount(() => document.removeEventListener('keydown', openSearch))
</script>

<style scoped>
.workspace-bar.v-app-bar,.workspace-dock.v-footer { background:var(--ops-chrome-fill); color:var(--ui-label); backdrop-filter:var(--ops-chrome-blur); -webkit-backdrop-filter:var(--ops-chrome-blur); }
.workspace-bar.v-app-bar { border-bottom:1px solid var(--ops-chrome-edge); }
.workspace-bar :deep(.v-toolbar__content) { padding-inline:clamp(12px,2.1vw,30px); gap:14px; }
.wordmark,.sections,.trail,.bar-tools,.find-page { display:flex; align-items:center; gap:8px; }
.wordmark { color:inherit; font-size:1.08rem; letter-spacing:-.035em; text-decoration:none; white-space:nowrap; }
.trail { min-width:0; color:var(--ops-muted); font-size:.86rem; white-space:nowrap; }
.trail strong { color:var(--ui-label); font-weight:550; overflow:hidden; text-overflow:ellipsis; }
.trail a { color:inherit; text-decoration:none; }
:dir(rtl) .trail .crumb { transform:scaleX(-1); }
.bar-tools { gap:4px; }
.find-page { color:var(--ops-muted); background:var(--ops-control-fill); padding:6px 9px; border-radius:10px; font-size:.84rem; min-height:35px; margin-inline-end:6px; }
.find-page kbd { font:inherit; font-size:.72rem; padding:1px 4px; border-radius:5px; background:var(--ui-surface); margin-inline-start:32px; box-shadow:0 1px 2px rgba(0,0,0,.05); }
.page-search { padding:12px; }
.search-results { max-height:min(56dvh,450px); overflow-y:auto; }
.search-results small { color:var(--ui-secondary); }
.workspace-dock { display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:4px; padding:5px 8px calc(5px + env(safe-area-inset-bottom)); border-top:1px solid var(--ops-chrome-edge); }
.workspace-dock a,.workspace-dock button { min-height:48px; min-width:0; display:flex; align-items:center; justify-content:center; flex-direction:column; gap:2px; text-decoration:none; color:var(--ops-muted); border-radius:12px; font-size:.73rem; line-height:1.25; font-weight:500; overflow-wrap:anywhere; }
.workspace-dock .selected { color:var(--ui-link); background:rgba(var(--v-theme-primary),.09); }
@media(max-width:1150px){.find-page span,.find-page kbd{display:none}.find-page{background:transparent;width:42px;min-height:42px;justify-content:center;margin:0}.bar-tools{gap:0}.sections{gap:0}}
@media(max-width:600px){.bar-tools .v-btn,.find-page{min-width:44px;min-height:44px}.workspace-bar :deep(.v-toolbar__content){gap:2px}}
</style>
