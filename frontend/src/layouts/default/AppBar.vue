<template>
  <v-app-bar :elevation="0" class="app-bar" :height="isMobile ? 54 : 62" :inert="isMobile && drawerOpen">
    <template #prepend>
      <router-link v-if="isMobile || menuPosition === 'top'" to="/" class="nav-brand">
        <span class="ops-brand-mark"><v-icon icon="mdi-lan-connect" size="19" /></span>
        <span>1S-UI <small class="product-type">{{ panelName || workspaceBadge }}</small></span>
      </router-link>
    </template>

    <nav v-if="menuPosition === 'top' && !isMobile" class="top-nav" :aria-label="$t('ops.navigation')">
      <v-btn
        v-for="item in mainItems"
        :key="item.path"
        :to="item.path"
        :exact="item.path === '/'"
        :class="{ 'nav-item--current': activePath === item.path }"
        :aria-current="activePath === item.path ? 'page' : undefined"
        variant="text"
        class="nav-item"
      >
        <v-icon :icon="item.icon" size="17" class="nav-item__icon" />
        {{ $t(item.title) }}
      </v-btn>
      <v-menu v-for="section in sections" :key="section.label" location="bottom start">
        <template #activator="{ props }">
          <v-btn
            v-bind="props"
            variant="text"
            :class="{ 'nav-item--current': section.groups.some(group => group.items.some(item => activePath === item.path)) }"
            class="nav-item"
            append-icon="mdi-chevron-down"
          >{{ $t(section.label) }}</v-btn>
        </template>
        <v-list class="nav-dropdown" density="compact" nav>
          <template v-for="group in section.groups" :key="group.label">
            <v-list-subheader v-if="section.groups.length > 1">{{ $t(group.label) }}</v-list-subheader>
            <v-list-item
              v-for="item in group.items"
              :key="item.path"
              :to="item.path"
              :active="activePath === item.path"
              :prepend-icon="item.icon"
              :title="$t(item.title)"
            />
          </template>
        </v-list>
      </v-menu>
    </nav>

    <div v-else-if="!isMobile" class="app-bar-title">
      <span v-if="crumbGroup">{{ $t(crumbGroup) }}</span>
      <v-icon v-if="crumbGroup" icon="mdi-chevron-right" size="15" class="crumb-sep" />
      <strong>{{ $t(trail.item?.path===route.path ? trail.item.title : String(route.name)) }}</strong>
    </div>
    <span v-else-if="route.path !== '/' && route.path !== '/agents'" class="mobile-title">{{ $t(trail.item?.path===route.path ? trail.item.title : String(route.name)) }}</span>

    <template #append>
      <div class="app-bar-actions">
        <v-menu :close-on-content-click="false" location="bottom end">
          <template #activator="{ props }">
            <v-btn v-bind="props" class="action-btn" icon="mdi-translate" variant="text" size="small" :aria-label="$t('ops.language')" />
          </template>
          <v-card class="menu-card" elevation="8">
            <v-list density="compact" class="menu-dropdown">
              <v-list-item
                v-for="lang in languages"
                :key="lang.value"
                @click="changeLocale(lang.value)"
                :active="lang.value === i18nLocale"
                :title="lang.title"
              />
            </v-list>
          </v-card>
        </v-menu>

        <v-menu :close-on-content-click="false" location="bottom end">
          <template #activator="{ props }">
            <v-btn v-bind="props" class="action-btn" icon="mdi-palette-outline" variant="text" size="small" :aria-label="$t('ops.appearance')" />
          </template>
          <v-card class="menu-card theme-card" elevation="8">
            <theme-picker compact />
            <v-btn block variant="text" size="small" prepend-icon="mdi-tune-variant" class="mt-2" to="/settings?tab=t1">
              {{ $t('setting.themeMore') }}
            </v-btn>
          </v-card>
        </v-menu>
        <v-btn
          v-if="menuPosition === 'top' && !isMobile"
          class="action-btn"
          icon="mdi-logout"
          variant="text"
          size="small"
          :aria-label="$t('menu.logout')"
          :title="$t('menu.logout')"
          @click="logout"
        />
      </div>
    </template>
  </v-app-bar>

  <v-footer v-if="isMobile" app tag="nav" name="mobile-navigation" class="mobile-dock" :aria-label="$t('ops.navigation')" :inert="drawerOpen">
    <div class="mobile-dock__items">
      <router-link
        v-for="item in mainItems"
        :key="item.path"
        :to="item.path"
        :aria-current="activePath === item.path ? 'page' : undefined"
        class="mobile-tab"
        :class="{ 'mobile-tab--current': activePath === item.path }"
      >
        <v-icon :icon="item.icon" size="20" />
        <span>{{ $t(mobileLabels[item.path] || item.title) }}</span>
      </router-link>
      <button
        id="panel-navigation-toggle"
        type="button"
        class="mobile-tab"
        :class="{ 'mobile-tab--current': drawerOpen || !mainPaths.has(activePath || '') }"
        :aria-expanded="drawerOpen"
        aria-controls="panel-navigation"
        aria-haspopup="dialog"
        @click="$emit('toggleDrawer')"
      >
        <v-icon icon="mdi-dots-horizontal" size="23" />
        <span>{{ $t('ops.more') }}</span>
      </button>
    </div>
  </v-footer>
</template>

<script lang="ts" setup>
import { computed } from 'vue'
import { useLocale } from 'vuetify'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { languages } from '@/locales'
import { logout } from '@/plugins/httputil'
import { menuTrail, useMenuGroups } from './menu'
import {primaryPages} from '@/utils/panelRoles'
import Data from '@/store/modules/data'
import ThemePicker from '@/components/ThemePicker.vue'

defineProps<{ isMobile: boolean, menuPosition: string, drawerOpen: boolean }>()
defineEmits<{ toggleDrawer: [] }>()

const route = useRoute()
const groups = useMenuGroups()
const trail = computed(() => menuTrail(route.path, groups.value))
const activePath = computed(() => trail.value.item?.path)
const crumbGroup = computed(() => route.path === '/' ? '' : trail.value.group?.label)
const panelName = window.__SUI_CONFIG__?.panelName
const workspaceBadge = computed(() => Data().controllerMode.configured === 'commerce' ? t('workspace.commerce') : Data().controllerMode.monitor_only ? t('workspace.fleet') : 'SD-WAN')
const mainPaths = computed(() => new Set(Data().controllerMode.configured === 'commerce'
  ? ['/', '/agents', '/outbounds'] : primaryPages(Data().controllerMode.profile)))
const mobileLabels: Record<string, string> = {
  '/sdwan/domains':'dnsSteer.title', '/sdwan/landings':'net.mobileRouting', '/sdwan/relays':'net.mobileRelays',
  '/agents': 'ops.mobileServers',
  '/proxy-monitors': 'ops.mobileMonitor',
}
const mainItems = computed(() => groups.value.flatMap(group => group.items.filter(item => mainPaths.value.has(item.path))))
const sections = computed(() => {
  const remaining = groups.value.map(group => ({
    ...group, items: group.items.filter(item => !mainPaths.value.has(item.path)),
  })).filter(group => group.items.length)
  const proxyGroups = remaining.filter(group => ['menu.group.proxy', 'menu.group.routing', 'net.workspace'].includes(group.label))
  const adminGroups = remaining.filter(group => !proxyGroups.includes(group))
  return [
    { label: 'net.resources', groups: proxyGroups },
    { label: 'net.operations', groups: adminGroups },
  ].filter(section => section.groups.length)
})

const { locale: i18nLocale, t } = useI18n()
const vuetifyLocale = useLocale()

const changeLocale = (language: string) => {
  i18nLocale.value = language
  vuetifyLocale.current.value = language
  localStorage.setItem('locale', language)
  window.location.reload()
}
</script>

<style scoped>
.product-type{font-size:9px;letter-spacing:.06em;padding:2px 5px;border:1px solid var(--ops-chrome-edge);border-radius:4px;vertical-align:middle;color:rgb(var(--v-theme-primary))}
@media(max-width:400px){.product-type{display:none}}
.app-bar {
  background: var(--ops-chrome-fill) !important;
  border-bottom: 1px solid var(--ops-chrome-edge);
  -webkit-backdrop-filter: var(--ops-chrome-blur);
  backdrop-filter: var(--ops-chrome-blur);
}

.app-bar :deep(.v-toolbar__prepend) {
  margin-inline: clamp(14px, 2.6vw, 36px) 0;
}

.app-bar :deep(.v-toolbar__append) {
  margin-inline: auto clamp(8px, 2.6vw, 36px);
}

.app-bar:has(.top-nav) :deep(.v-toolbar__append) {
  margin-inline-start: 0;
}

.nav-brand {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  gap: 9px;
  color: inherit;
  font-size: 17px;
  font-weight: 750;
  letter-spacing: -0.045em;
  text-decoration: none;
  white-space: nowrap;
}

.top-nav {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-inline: auto;
  padding: 4px;
  border-radius: calc(var(--app-control-radius-lg, 12px) + 4px);
  background: var(--ops-control-fill);
}

.top-nav .nav-item.v-btn {
  min-width: auto;
  min-height: 34px;
  height: 34px;
  padding-inline: 12px !important;
  border: 0 !important;
  border-radius: var(--app-control-radius-lg, 12px) !important;
  background: transparent !important;
  box-shadow: none !important;
  color: rgba(var(--v-theme-on-surface), 0.76);
  font-weight: 600;
  letter-spacing: 0;
  text-transform: none;
}

.nav-item__icon {
  margin-inline-end: 4px;
}

.top-nav .nav-item--current.v-btn {
  color: rgb(var(--v-theme-primary));
  background: rgb(var(--v-theme-surface)) !important;
  box-shadow: var(--ops-control-shadow) !important;
}

.nav-item--current :deep(.v-btn__overlay) {
  opacity: 0;
}

.nav-dropdown {
  min-width: 194px;
  max-height: min(580px, 76vh);
  overflow-y: auto;
  border: 1px solid rgba(var(--v-theme-on-surface), 0.12);
  border-radius: var(--app-overlay-radius, 14px);
}

.app-bar-title,
.app-bar-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.app-bar-title {
  margin-inline: 18px;
  color: rgba(var(--v-theme-on-surface), 0.66);
  font-size: 14px;
  white-space: nowrap;
}

.app-bar-title strong {
  color: rgb(var(--v-theme-on-surface));
  font-weight: 650;
}

.crumb-sep:dir(rtl) {
  transform: scaleX(-1);
}

.action-btn {
  color: rgba(var(--v-theme-on-surface), 0.84);
  width: 44px !important;
  min-width: 44px !important;
  height: 44px !important;
  border-radius: var(--app-control-radius-lg, 12px) !important;
}

.menu-card {
  min-width: 144px;
  overflow: hidden;
  border-radius: 10px;
}

.theme-card {
  width: min(416px, calc(100vw - 24px));
  max-height: min(560px, calc(100vh - 80px));
  overflow-y: auto !important;
  padding: 10px;
}

.mobile-title {
  overflow: hidden;
  margin-inline: 12px 8px;
  color: rgba(var(--v-theme-on-surface), 0.72);
  font-size: 13px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mobile-dock {
  justify-content: center;
  padding: 6px max(12px, env(safe-area-inset-right)) max(10px, env(safe-area-inset-bottom)) max(12px, env(safe-area-inset-left));
  background: transparent;
  pointer-events: none;
}

.mobile-dock__items {
  display: flex;
  gap: 3px;
  width: min(100%, 30rem);
  padding: 4px;
  border: 1px solid var(--ops-chrome-edge);
  border-radius: var(--ops-radius);
  background: var(--ops-chrome-fill);
  box-shadow: var(--ops-chrome-shadow);
  -webkit-backdrop-filter: var(--ops-chrome-blur);
  backdrop-filter: var(--ops-chrome-blur);
  pointer-events: auto;
}

.mobile-tab {
  display: flex;
  flex: 1 1 0;
  min-width: 0;
  min-height: 50px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  padding: 4px;
  appearance: none;
  border: 0;
  border-radius: var(--app-control-radius-lg, 12px);
  background: transparent;
  color: var(--ops-muted);
  cursor: pointer;
  font-size: 0.75rem;
  font-weight: 650;
  line-height: 1.25;
  text-decoration: none;
  touch-action: manipulation;
  user-select: none;
  -webkit-tap-highlight-color: transparent;
}

.mobile-tab span {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mobile-tab--current {
  background: rgba(var(--v-theme-primary), 0.11);
  color: rgb(var(--v-theme-primary));
}

.top-nav .nav-item.v-btn,
.app-bar .action-btn,
.mobile-tab {
  transition: transform 140ms var(--ops-press-ease) !important;
}

.top-nav .nav-item.v-btn:hover,
.app-bar .action-btn:hover {
  transform: none;
}

.top-nav .nav-item.v-btn:active,
.app-bar .action-btn:active,
.mobile-tab:active {
  transform: scale(0.97);
}

.nav-brand:focus-visible,
.top-nav .nav-item.v-btn:focus-visible,
.app-bar .action-btn:focus-visible,
.mobile-tab:focus-visible {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: 2px;
}

@media (prefers-reduced-motion: reduce) {
  .top-nav .nav-item.v-btn,
  .app-bar .action-btn,
  .mobile-tab {
    transform: none !important;
    transition: none !important;
  }
}

@media (max-width: 1100px) {
  .top-nav .nav-item.v-btn {
    padding-inline: 8px !important;
  }
  .nav-item__icon {
    display: none;
  }
}
</style>
