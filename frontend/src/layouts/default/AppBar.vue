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
      <Button variant="ghost" size="icon-sm" type="button" :aria-label="$t('ops.navigation')"
        :aria-expanded="expanded" aria-controls="panel-navigation" @click="emit('toggleDrawer')"><Icons.PanelLeft /></Button>
      <Separator orientation="vertical" class="cn:h-4 cn:mx-1"/>
      <span v-if="nav.trail.group">{{ $t(nav.trail.group.label) }}</span>
      <Icons.ChevronRight v-if="nav.trail.group" class="crumb" :size="14" aria-hidden="true" />
      <router-link v-if="nested" to="/agents">{{ $t('pages.agents') }}</router-link>
      <Icons.ChevronRight v-if="nested" class="crumb" :size="14" aria-hidden="true"/>
      <strong>{{ $t(nested || !nav.trail.item ? String(route.name) : nav.trail.item.title) }}</strong>
    </div>
    <Button v-if="nav.active===route.path && !nested && nav.active!=='/settings'" class="pin-page"
      size="icon-sm" variant="ghost" type="button" :aria-pressed="nav.pinned" :aria-label="pinTitle" :title="pinTitle" @click="nav.togglePin">
      <Icons.Star :fill="nav.pinned ? 'currentColor' : 'none'" />
    </Button>
    <v-spacer/>
    <div class="bar-tools">
      <span v-if="!isMobile && menuPosition!=='top'" class="sync-time" :class="{stale:data.syncFailed}" :title="syncHint" :aria-label="syncHint">
        <v-icon :icon="data.syncFailed ? 'mdi-cloud-alert-outline' : 'mdi-pulse'" size="18"/>
        <bdi dir="ltr">{{ data.syncFailed || !data.lastSync ? '—' : data.syncMs+' ms' }}</bdi>
      </span>
      <button ref="findBtn" type="button" class="find-page" aria-keyshortcuts="Meta+K Control+K" :aria-label="prompt" @click="openModal(findBtn)">
        <Icons.Search :size="16" aria-hidden="true"/><span>{{ prompt }}</span><Kbd>{{ shortcut }}</Kbd>
      </button>
      <Button v-if="!isMobile" type="button" class="quick-actions" variant="ghost" size="icon"
        :aria-label="t('atlas.actions')" :title="t('atlas.actions')" @click="openModal($event.currentTarget,'atlas.actions')"><Icons.Zap/></Button>
      <v-menu location="bottom end" :offset="8">
        <template #activator="{props}">
          <Button v-bind="props" type="button" variant="ghost" size="icon" :aria-label="$t('ops.language')" :title="$t('ops.language')"><Icons.Languages/></Button>
        </template>
        <v-list nav min-width="164">
          <v-list-item v-for="language in languages" :key="language.value" :title="language.title" :active="language.value===locale" @click="changeLocale(language.value)"/>
        </v-list>
      </v-menu>
      <ThemePicker v-if="!isMobile && menuPosition!=='top'" inline/>
      <v-menu :close-on-content-click="false" location="bottom end" :offset="8">
        <template #activator="{props}">
          <Button v-bind="props" type="button" variant="ghost" size="icon" :aria-label="$t('ops.appearance')" :title="$t('ops.appearance')"><Icons.Palette/></Button>
        </template>
        <v-card class="pa-3" width="min(344px, 92vw)">
          <ThemePicker compact/>
          <v-btn block variant="text" prepend-icon="mdi-tune-variant" to="/settings?tab=t1" class="mt-2 theme-more">{{ $t('setting.themeMore') }}</v-btn>
        </v-card>
      </v-menu>
      <v-btn v-if="menuPosition==='top' && !isMobile" variant="text" size="small" icon="mdi-logout" :aria-label="$t('menu.logout')" :title="$t('menu.logout')" @click="logout"/>
    </div>
  </v-app-bar>

  <v-footer v-if="isMobile" tag="nav" class="workspace-dock" name="mobile-navigation" :inert="drawerOpen" :aria-label="$t('ops.navigation')">
    <router-link v-for="item in nav.dock" :key="item.path" :to="item.path" :class="{selected:nav.active===item.path}"
      :title="$t(item.title)" :aria-label="$t(item.title)" :aria-current="nav.active===item.path?'page':undefined">
      <component :is="navIcons[item.icon]" :size="20" aria-hidden="true"/><span>{{ $t(mobileLabels[item.path] || item.title) }}</span>
    </router-link>
    <button id="panel-navigation-toggle" type="button" aria-haspopup="dialog" aria-controls="panel-navigation" :aria-expanded="drawerOpen"
      :class="{selected:drawerOpen || !nav.dock.some(i => i.path===nav.active)}" @click="emit('toggleDrawer')">
      <Icons.Ellipsis :size="20" aria-hidden="true"/><span>{{ $t('ops.more') }}</span>
    </button>
  </v-footer>

  <v-dialog v-model="searching" max-width="620" scrollable :transition="{css:false}" :aria-label="prompt" @after-leave="onDialogLeft">
    <v-card class="page-search" @keydown.esc="onEscape">
      <div class="command-query">
        <Icons.Search :size="18" aria-hidden="true"/>
        <Input ref="searchInput" v-model="query" :placeholder="prompt" :aria-label="prompt" autocomplete="off"
          class="cn:border-0 cn:shadow-none cn:bg-transparent cn:dark:bg-transparent cn:focus-visible:ring-0 cn:px-0"
          @compositionstart="composing=true" @compositionend="composing=false" @blur="composing=false" @keydown="onInputKeydown"/>
        <Button v-if="query" variant="ghost" size="icon-sm" :aria-label="t('panelUX.clear')" @click="query='';searchInput?.focus()"><Icons.X/></Button>
      </div>
      <div class="scopes" role="group" :aria-label="t('atlas.filter')">
        <button v-for="item in scopes" :key="item" type="button" :aria-pressed="scope===item" @click="scope=item; searchInput?.focus()">{{ t(item) }}</button>
      </div>
      <v-list ref="searchList" nav density="compact" class="search-results" aria-live="polite">
        <v-list-item v-for="(item, index) in results.slice(0,limit)" :key="item.path"
          :prepend-icon="item.icon" :title="item.title" :to="item.path" :active="false" :aria-label="item.title+' · '+item.label"
          @click="closeOnSelect" @keydown.up="onResultUp($event, index)">
          <template #append><small>{{ item.label }}</small><v-icon icon="mdi-arrow-top-right" size="16" /></template>
        </v-list-item>
        <div v-if="!results.length" class="search-none" role="status">
          <v-icon :icon="loading ? 'mdi-refresh' : 'mdi-magnify'" size="26"/>
          <strong>{{ t(loading ? 'loading' : 'panelUX.noMatch') }}</strong>
          <button v-if="!loading && (query || scope!=='monitor.all')" type="button"
            @click="query='';scope='monitor.all';searchInput?.focus()">{{ t('fleet.resetFilters') }}</button>
        </div>
        <v-list-item v-if="results.length>limit" :title="t('atlas.more')" @click="limit+=40" />
        <v-list-item v-if="serverError && (scope==='monitor.all' || scope==='ops.mobileServers')" :title="t('atlas.noServerSearch')" />
      </v-list>
      <footer class="search-help">
        <span><Kbd>↑</Kbd><Kbd>↓</Kbd> {{ t('atlas.navigate') }}</span>
        <span><Kbd>↵</Kbd> {{ t('atlas.open') }}</span>
        <button type="button" @click="searching=false"><Kbd>Esc</Kbd> {{ t('actions.close') }}</button>
      </footer>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { changeLocale, languages } from '@/locales'
import { logout } from '@/plugins/httputil'
import { hasOpenOverlay, navIcons, useNavigation } from './menu'
import { Button } from '@/components/ui/button'
import { Kbd } from '@/components/ui/kbd'
import { Input } from '@/components/ui/input'
import { Separator } from '@/components/ui/separator'
import { Icons } from '@/components/ui/icons'
import ThemePicker from '@/components/ThemePicker.vue'
import PanelBrand from '@/components/PanelBrand.vue'
import Data from '@/store/modules/data'
import { remoteTuner } from '@/utils/tuning'
import { quickProtocols } from '@/utils/quickAddDraft'
import type { AgentNode } from '@/types/agents'
import { fetchBackendObject } from '@/utils/backend'
import { regionName } from '@/utils/monitor'

const props = defineProps<{ isMobile:boolean,menuPosition:string,drawerOpen:boolean,expanded:boolean }>()
const emit = defineEmits<{toggleDrawer:[]}>()
const nav = useNavigation()
const route = useRoute()
const router = useRouter()
const nested = computed(() => route.path.startsWith('/agents/'))
const { locale,t } = useI18n()
const pinTitle = computed(() => t(nav.value.pinned ? 'fleet.unpin' : 'fleet.pin'))
const mobileLabels:Record<string,string> = {
  '/':'desk.shortPanel','/system/overview':'desk.shortPanel','/outbounds':'objects.outbound','/agents':'ops.mobileServers','/proxy-monitors':'ops.mobileMonitor',
  '/sdwan/landings':'net.mobileRouting','/inbounds':'objects.inbound','/clients':'pages.clients',
}

const searching = ref(false)
const composing = ref(false)
const findBtn = ref<HTMLButtonElement | null>(null)
const searchInput = ref<{ focus(): void }>()
const searchList = ref<{ focus(position: 'first'): void }>()
let returnFocusEl: HTMLElement | null = null
const shortcut = /Mac/i.test(navigator.platform) ? '⌘ K' : 'Ctrl K'
const query = ref('')
const data = Data()
const syncHint = computed(() => [
  t(data.syncFailed ? 'atlas.stale' : 'fleet.syncTime'),
  data.lastSync ? new Date(data.lastSync).toLocaleTimeString() : '',
].filter(Boolean).join(' · '))
const mode = computed(() => data.controllerMode)
const prompt = computed(() => t(mode.value.enabled ? 'atlas.find' : 'atlas.findLocal'))
const scope = ref('monitor.all')
const limit = ref(40)
const scopes = computed(() => [
  'monitor.all','atlas.actions', ...(mode.value.enabled ? ['ops.mobileServers'] : []),
  ...(mode.value.profile==='monitor' ? [] : ['desk.entries','flow.exit','pages.clients']), 'atlas.pages',
])
const servers = shallowRef<AgentNode[]>([])
const serverError = ref(false), loading = ref(false)
watch([searching, () => mode.value.enabled], ([open, enabled], _, cleanup) => {
  servers.value = []
  serverError.value = false
  loading.value = open && enabled
  if (!loading.value) return
  const request = new AbortController()
  cleanup(() => request.abort())
  fetchBackendObject<AgentNode[]>('api/agents',{signal:request.signal})
    .then(list => { if (!request.signal.aborted) servers.value = list ?? [] })
    .catch(() => { if (!request.signal.aborted) serverError.value = true })
    .finally(() => { if (!request.signal.aborted) loading.value = false })
})
watch([query, scope], () => { limit.value = 40 })
const results = computed(() => {
  const items: {title:string, icon:string, path:string, label:string}[] = []
  if (!searching.value) return items
  const terms = query.value?.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean) ?? []
  const all = scope.value === 'monitor.all'
  const add = (title:string, icon:string, path:string, label:string, extra='') => {
    const text = [title,path,label,extra].join(' ').toLocaleLowerCase()
    if (terms.every(term => text.includes(term))) items.push({title,icon,path,label})
  }
  const action = (title:string, icon:string, path:string, extra='') => add(t(title)+(path.includes('engine=xray')?' · Xray':''),icon,path,t('atlas.actions'),extra)
  const showPins = !terms.length && (all || scope.value==='atlas.pages')
  if (showPins) for (const item of nav.value.pins) add(t(item.title), item.icon, item.path, t('fleet.pinned'))
  if (all || scope.value==='atlas.actions') {
    if (mode.value.enabled) {
      action('atlas.compare','mdi-chart-timeline-variant','/agents?inspect=replay',t('atlas.replay'))
      action('atlas.wall','mdi-monitor-dashboard','/agents?inspect=wall')
      action('monitor.attention','mdi-alert-circle-outline','/agents?inspect=attention',t('topo.issues'))
      if (mode.value.can_enable) action('agent.enroll','mdi-server-plus','/agents?inspect=enroll')
    }
    action('setting.versionCheckTitle','mdi-update','/settings?tab=updates','GitHub release 分支 升级 下载')
    action('setting.interface','mdi-palette-outline','/settings?tab=t1','theme appearance dock navigation 外观 主题 白色 深色 首页 底栏 导航 手机')
    action('networkCenter.cores','mdi-chip','/network-center?tab=cores','Xray sing-box')
    action('networkCenter.cloudflare','mdi-cloud-outline','/network-center?tab=cloudflare','Cloudflare nginx caddy tunnel')
    action('networkCenter.edge','mdi-access-point-network','/network-center?tab=edge','Cloudflare CN 大陆')
    action('networkCenter.tune.quick','mdi-tune-variant','/settings?tab=t5','BBR TCP UDP QUIC sysctl 服务器调优')
    action('networkCenter.tune.link','mdi-monitor-cellphone','/settings?tab=monitor','桌面 授权 密钥 Android Windows macOS')
    if(mode.value.can_control)action('networkCenter.tune.batch','mdi-server-network','/network-center?tab=tuning','BBR 批量')
    if (mode.value.profile!=='monitor') {
      action('pages.quickAddNode','mdi-lightning-bolt-outline','/inbounds?create=quick')
      if (terms.length) {
        for (const { title,value,cores } of quickProtocols) {
          if (mode.value.singbox_only && !cores.some(c=>c.value==='sing-box')) continue
          const alias = value==='hysteria2' ? 'hy2' : value==='shadowsocks' ? 'ss' : ''
          if (!terms.some(term => term.length>=2 && (value.startsWith(term) || term===alias))) continue
          add(t('flow.quick')+' · '+title,'mdi-lightning-bolt-outline','/inbounds?create=quick&protocol='+value,t('atlas.actions'),alias+' '+t('pages.quickAddNode'))
        }
      }
      action('flow.newRule','mdi-transit-connection-variant','/rules?add=1','sing-box route')
      if (data.routing) action('flow.preview','mdi-vector-polyline','/rules?preview=1','route 路由 测试')
      if (data.routing && !mode.value.singbox_only) action('flow.newRule','mdi-source-branch','/rules?engine=xray&add=1','Xray route')
    }
    if (mode.value.can_control) action('topo.batchTitle','mdi-playlist-plus','/inbounds?create=batch',t('desk.batch')+' vless')
  }
  if (all || scope.value==='atlas.pages') {
    for (const {label,items:pages} of nav.value.groups) {
      for (const item of pages) if (!showPins || !nav.value.pins.includes(item)) add(t(item.title),item.icon,item.path,t(label),item.path==='/inbounds'?'vless socks5':'')
    }
  }
  if (all && !terms.length) return items
  if (mode.value.enabled && (all || scope.value==='ops.mobileServers')) {
    for (const n of servers.value) {
      const country = regionName(n.region, locale.value)
      add(n.name, 'mdi-server-outline','/agents/'+n.id,[country,t(n.online?'online':'agent.offline')].filter(Boolean).join(' · '),
        [n.region,n.group,n.tags,n.report.hostname,n.public_host,n.remote_ip].join(' '))
      if(terms.length&&mode.value.can_control&&remoteTuner(n).available) {
        add(n.name+' · '+t('networkCenter.tune.quick'),'mdi-tune-variant','/settings?tab=t5&target='+n.id,t('atlas.actions'),'BBR TCP UDP QUIC '+n.group)
      }
    }
  }
  if (mode.value.profile!=='monitor') {
    if (all || scope.value==='desk.entries') for (const row of data.inbounds) {
      add(row.tag, 'mdi-arrow-bottom-left','/inbounds?focus='+row.id,[t('desk.entries'),row.type,row.listen_port].join(' · '),row.core_type)
    }
    if (all || scope.value==='flow.exit') for (const row of data.outbounds) {
      add(row.tag, 'mdi-arrow-top-right','/outbounds?focus='+row.id,[t('flow.exit'),row.type].join(' · '),row.outbounds?.join(' '))
    }
    if (all || scope.value==='pages.clients') for (const row of data.clients) {
      add(row.name, 'mdi-account-outline','/clients?focus='+row.id,t('pages.clients'),row.group)
    }
  }
  if (terms.length) {
    const text = terms.join(' ')
    const exact = items.findIndex(item => item.title.toLocaleLowerCase() === text)
    if (exact>0) items.unshift(...items.splice(exact,1))
  }
  return items
})
function isIme(e: KeyboardEvent) {
  return composing.value || e.isComposing || e.key === 'Process' || e.keyCode === 229
}
async function openModal(trigger?: HTMLElement | null, initialScope='monitor.all') {
  const active = document.activeElement
  // A quick reopen can interrupt the previous leave transition.
  returnFocusEl = trigger ?? returnFocusEl ?? (active instanceof HTMLElement && active !== document.body ? active : findBtn.value)
  composing.value = false
  query.value = ''
  scope.value = initialScope
  searching.value = true
  if (mode.value.profile !== 'monitor' && (data.revision === null || Date.now() - data.lastEditorSync > 15000)) void data.loadData()
  await nextTick()
  if (searching.value) searchInput.value?.focus()
}
function closeOnSelect() {
  returnFocusEl = null
  searching.value = false
}
async function onDialogLeft() {
  await nextTick()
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
.workspace-bar.v-app-bar {
  border-bottom:1px solid var(--ops-chrome-edge);
  box-shadow:inset 0 -1px 0 color-mix(in srgb,var(--signal-blue) 12%,transparent);
}
.workspace-bar :deep(.v-toolbar__content) { padding-inline:clamp(12px,2.1vw,30px); gap:14px; }
.wordmark,.sections,.trail,.bar-tools,.find-page { display:flex; align-items:center; gap:8px; }
.wordmark { color:inherit; font-size:1.08rem; letter-spacing:-.035em; text-decoration:none; white-space:nowrap; }
.trail { min-width:0; color:var(--ops-muted); font-size:.86rem; white-space:nowrap; }
.trail strong { color:var(--ui-label); font-weight:610; overflow:hidden; text-overflow:ellipsis; }
.trail .crumb {opacity:.65}
.trail>span { overflow:hidden;text-overflow:ellipsis;min-width:0 }
.trail>.v-btn {margin-inline-start:-6px}
.bar-tools {min-width:0}
.bar-tools .sync-time {
  margin-inline-end:10px; padding:4px 10px;
  border:1px solid color-mix(in srgb,var(--mint) 28%,var(--ui-separator));
  background:color-mix(in srgb,var(--mint) 7%,var(--ui-surface));
  border-radius:20px; white-space:nowrap;
}
.bar-tools .sync-time.stale {border-color:rgba(var(--v-theme-warning),.36);background:rgba(var(--v-theme-warning),.10)}
@media(min-width:1151px){
  .trail ~ .bar-tools .find-page {width:clamp(226px,20vw,324px);justify-content:flex-start;min-height:38px;margin-inline-end:4px}
  .trail ~ .bar-tools .find-page kbd { margin-inline-start:auto; }
  .trail ~ .bar-tools .find-page:hover {border-color:color-mix(in srgb,var(--ui-link) 40%,var(--ui-separator))}
}
.pin-page { color:var(--ops-muted); margin-inline-start:-10px; }
.pin-page[aria-pressed=true],.pin-page:hover { color:var(--ui-link); }
@media(max-width:959px){.pin-page{margin:0;min-width:44px;min-height:44px}}
@media(max-width:359px){.wordmark strong{display:none}}
.trail a { color:inherit; text-decoration:none; }
:dir(rtl) .trail .crumb { transform:scaleX(-1); }
.bar-tools { gap:4px; }
.sync-time { display:flex; align-items:center; gap:6px; margin-inline-end:15px; min-width:64px; font-size:.76rem; font-variant-numeric:tabular-nums; color:var(--ui-secondary); }
.sync-time .v-icon { color:rgb(var(--v-theme-success)); }
.sync-time.stale .v-icon { color:rgb(var(--v-theme-warning)); }
@media(max-width:1070px) { .sync-time { display:none; } }
.bar-tools .quick-actions{margin-inline-start:3px}
.bar-tools :is(button,a):focus-visible{outline:2px solid var(--ui-link);outline-offset:2px}
.find-page { color:var(--ops-muted); background:var(--ops-control-fill); padding:6px 9px; border-radius:var(--ui-radius-control); font-size:.825rem; min-height:36px; margin-inline-end:8px; border:1px solid transparent; }
.find-page:hover { border-color:var(--ops-border); }
.find-page span { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; max-width:clamp(125px,16vw,250px); }
.find-page kbd,.search-help kbd { font:inherit; font-size:.72rem; padding:2px 5px; border-radius:5px; background:var(--ui-surface); border:1px solid var(--ui-separator); box-shadow:0 1px 2px rgba(0,0,0,.04); }
.find-page kbd { margin-inline-start:24px; white-space:nowrap; }
.page-search {padding:0 12px 6px}
.command-query {
  display:flex;align-items:center;gap:10px;min-height:55px;margin-inline:-12px;padding-inline:18px;
  border-bottom:1px solid var(--ui-separator);color:var(--ui-secondary);
}
.command-query input {height:46px;font-size:1rem;color:var(--ui-label)}
.command-query > svg {flex:none}
.command-query:focus-within {border-color:var(--ui-tertiary)}

.search-none { display:grid;justify-items:center;align-content:center;gap:10px;height:100%;color:var(--ui-secondary);text-align:center; }
.search-none strong {font-size:.95rem;font-weight:550}
.search-none button {color:var(--ui-link);font-size:.88rem;min-height:40px;padding-inline:14px;background:var(--ui-control);border-radius:var(--ui-radius-control)}
.page-search .scopes button[aria-pressed=true] {font-weight:600}
.page-search .search-results :deep(.v-list-item-title) { white-space:normal;overflow-wrap:anywhere;line-height:1.4;padding-block:5px; }
.search-results { height:min(48dvh,380px); overflow-y:auto; padding:4px 0; }
.search-results small,.search-help { color:rgba(var(--v-theme-on-surface),.67); }
.search-results small { font-size:.77rem; margin-inline-end:10px; max-width:15em; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
.search-results :deep(.v-list-item) { min-height:43px; border-radius:var(--ui-radius-control); }
.search-results :deep(.v-list-item-title) { font-weight:500; font-size:.9rem; }
.search-results :deep(.v-list-item__spacer) { width:12px; }
.search-results :deep(.v-list-item__prepend .v-icon) { font-size:19px; }
.search-results:not(:focus-within) :deep(a:first-child),.search-results :deep(a:focus-visible) { background:rgba(var(--v-theme-primary),.085); color:var(--ui-link); }
.scopes,.search-help { display:flex; align-items:center; flex-wrap:wrap; gap:5px; border-bottom:1px solid var(--ui-separator); padding-block:10px; }
.scopes button { min-height:32px; font-size:.8rem; border-radius:7px; padding:3px 10px; color:rgba(var(--v-theme-on-surface),.75); }
.scopes button:is(:hover,[aria-pressed=true]) {background:var(--ui-control);color:var(--ui-label)}
.search-help { font-size:.76rem; gap:14px; border:none; border-top:1px solid var(--ui-separator); padding:12px 4px 0; }
.search-help button { margin-inline-start:auto; }
@media(max-width:600px){
  .scopes { gap:3px; padding:7px 0; }
  .scopes button { font-size:.74rem; padding-inline:6px; min-height:38px; }
  .search-help span { display:none; }
  .search-help button { min-height:36px; }
  .search-results small { max-width:8em; font-size:.7rem; }
}
/* In-flow sticky footer reserves its actual height without feeding measurements back into v-main. */
.workspace-dock {
  order:1; flex:none; position:sticky; bottom:0; z-index:2;
  display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:4px; padding:5px 8px calc(5px + env(safe-area-inset-bottom)); border-top:1px solid var(--ops-chrome-edge);
}
.workspace-dock a,.workspace-dock button { min-height:48px; min-width:0; display:flex; align-items:center; justify-content:center; flex-direction:column; gap:2px; text-decoration:none; color:var(--ops-muted); border-radius:12px; font-size:.73rem; line-height:1.25; font-weight:500; overflow-wrap:anywhere; }
.workspace-dock :is(a,button) span {max-width:100%;padding-inline:3px;text-align:center}
.workspace-dock .selected { position:relative;color:var(--ui-link); background:linear-gradient(to bottom,rgba(var(--v-theme-primary),.11),transparent); font-weight:620; }
.workspace-dock .selected::before { content:'';position:absolute;height:3px;width:26px;top:-5px;border-radius:0 0 4px 4px;background:currentColor; }
.workspace-dock :focus-visible {outline:2px solid var(--ui-link);outline-offset:-2px}
.mode-switch { margin-inline:5px 0; }
@media(max-width:1199px){.mode-switch{display:none}}
@media(max-width:1150px){.find-page span,.find-page kbd{display:none}.find-page{background:transparent;width:42px;min-height:42px;justify-content:center;margin:0}.bar-tools{gap:0}.sections{gap:0}}
@media(max-width:1330px){
  .sections ~ .bar-tools .find-page :is(span,kbd) { display:none; }
  .sections ~ .bar-tools .find-page { background:transparent; width:42px; min-height:42px; justify-content:center; margin:0; }
}
@media(max-width:1000px){
  .sections :deep(.v-btn) { padding-inline:8px; font-size:.8rem; }
  .workspace-bar :deep(.v-toolbar__content) { gap:6px; }
}
@media(max-width:600px){
  .bar-tools [data-slot=button],.find-page{min-width:44px;min-height:44px}
  .workspace-bar :deep(.v-toolbar__content){gap:2px}
  .workspace-bar :deep(.v-btn--icon .v-icon) {font-size:min(1.35rem,24px)}
}
</style>
