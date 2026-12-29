import { computed, reactive } from 'vue'
import { useRoute } from 'vue-router'
import Data from '@/store/modules/data'
import { menuTrail, panelGroups, primaryPages, savedPages } from '@/utils/panelRoles'
import { runtimeConfig } from '@/utils/backend'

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
  const data = Data()
  return computed(() => {
    const { profile, configured } = data.controllerMode
    const commerce = configured === 'commerce'
    const groups = panelGroups(profile, commerce)
    const trail = menuTrail(route.path, groups)
    const items = groups.flatMap(g => g.items)
    const paths = primaryPages(profile, commerce)
    const dock = paths.flatMap(path => items.filter(i => i.path === path))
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
    return { groups, trail, dock, more, active, pins, pinned, togglePin, home, setHome }
  })
}

// Vuetify keeps aria-modal on the outgoing dialog during its leave animation.
export function hasOpenOverlay() {
  return !!document.querySelector('.v-overlay--active:is(.v-dialog,.v-menu), [aria-modal="true"]:not(.v-overlay), dialog[open]')
}
