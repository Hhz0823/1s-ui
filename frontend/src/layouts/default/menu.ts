import { computed } from 'vue'
import { useRoute } from 'vue-router'
import Data from '@/store/modules/data'
import { menuTrail, panelGroups, primaryPages } from '@/utils/panelRoles'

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
    return { groups, trail, dock, more, active: trail.item?.path }
  })
}

// Vuetify keeps aria-modal on the outgoing dialog during its leave animation.
export function hasOpenOverlay() {
  return !!document.querySelector('.v-overlay--active:is(.v-dialog,.v-menu), [aria-modal="true"]:not(.v-overlay), dialog[open]')
}
