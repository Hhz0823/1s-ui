import { computed, reactive, type Component } from 'vue'
import { Icons } from '@/components/ui/icons'
import { useRoute } from 'vue-router'
import { dockPages, menuTrail, panelGroups, primaryPages, savedPages } from '@/utils/panelRoles'
import { runtimeConfig } from '@/utils/backend'

// Menu items also feed Vuetify selects. Keep those icon names as the shared keys.
export const navIcons: Record<string, Component> = {
  'mdi-server-network': Icons.Server, 'mdi-pulse': Icons.Activity, 'mdi-chart-timeline-variant': Icons.ChartNoAxesCombined,
  'mdi-chart-bar': Icons.ChartColumn, 'mdi-chip': Icons.Cpu, 'mdi-view-dashboard-outline': Icons.LayoutDashboard,
  'mdi-lan': Icons.Network, 'mdi-swap-horizontal': Icons.ArrowRightLeft, 'mdi-routes': Icons.Route, 'mdi-web': Icons.Globe,
  'mdi-speedometer': Icons.Gauge, 'mdi-dns-outline': Icons.ServerCog, 'mdi-arrow-bottom-left': Icons.ArrowDownLeft,
  'mdi-source-branch': Icons.GitBranch, 'mdi-arrow-top-right': Icons.ArrowUpRight, 'mdi-account-multiple-outline': Icons.Users,
  'mdi-access-point-network': Icons.Radio, 'mdi-router-network': Icons.Router, 'mdi-shield-outline': Icons.Shield,
  'mdi-cube-outline': Icons.Box, 'mdi-shield-lock-outline': Icons.ShieldCheck, 'mdi-tune-variant': Icons.SlidersHorizontal,
  'mdi-account-key-outline': Icons.KeyRound, 'mdi-cog-outline': Icons.Settings2,
}

const key = (profile:string, name:string) => `nav:${runtimeConfig.basePath}:${profile}:${name}`
const changes = reactive<Record<string,string>>({})
function read(k:string) { return changes[k] ?? localStorage.getItem(k) ?? '' }
function save(k:string, value:string) {
  changes[k] = value
  if (value) localStorage.setItem(k, value)
  else localStorage.removeItem(k)
}
window.addEventListener('storage', e => {
  if (!e.key) for (const k of Object.keys(changes)) delete changes[k]
  else if (e.key.startsWith('nav:')) changes[e.key] = e.newValue ?? ''
})

export function savedHome(profile: string, groups = panelGroups(profile)) {
  const path = read(key(profile, 'home'))
  return groups.flatMap(g => g.items).find(i => i.path === path)?.path
}

export function useNavigation() {
  const route = useRoute()
  return computed(() => {
    const profile = 'full'
    const groups = panelGroups(profile)
    const trail = menuTrail(route.path, groups)
    const items = groups.flatMap(g => g.items)
    const defaults = primaryPages(profile)
    const dockKey = key(profile, 'dock')
    const dock = dockPages(groups, defaults, read(dockKey))
    const paths = dock.map(item => item.path)
    const dockChanged = paths.some((path, index) => path !== defaults[index])
    const resetDock = () => save(dockKey, '')
    const setDock = (index:number, path:string) => {
      if (!dock[index] || path === '/settings' || !items.some(item => item.path === path)) return
      const next = [...paths]
      const existing = paths.indexOf(path)
      if (existing >= 0) next[existing] = paths[index]
      next[index] = path
      save(dockKey, next.join(',') === defaults.join(',') ? '' : next.join(','))
    }
    const more = groups.map(g => ({
      ...g, items:g.items.filter(i => !paths.includes(i.path)),
    })).filter(g => g.items.length)
    const pinKey = key(profile, 'pins')
    const pins = savedPages(groups, read(pinKey)).filter(item => item.path !== '/settings')
    const active = trail.item?.path
    const pinned = pins.some(i => i.path === active)
    const togglePin = () => {
      if (!active || active === '/settings' || route.path !== active) return
      const next = pins.map(i => i.path).filter(path => path !== active)
      if (!pinned) next.push(active)
      save(pinKey, next.join(','))
    }
    const home = savedHome(profile, groups) ?? ''
    const setHome = (path:string) => save(key(profile, 'home'), items.some(i => i.path === path) ? path : '')
    return { groups, trail, dock, dockChanged, setDock, resetDock, more, active, pins, pinned, togglePin, home, setHome }
  })
}

// Vuetify keeps aria-modal on the outgoing dialog during its leave animation.
export function hasOpenOverlay() {
  return !!document.querySelector('.v-overlay--active:is(.v-dialog,.v-menu), [aria-modal="true"]:not(.v-overlay), dialog[open]')
}
