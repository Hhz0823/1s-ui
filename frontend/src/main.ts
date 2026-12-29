import { createApp } from 'vue'
import { fetchBackendObject, resolveFrontendUrl } from '@/utils/backend'
import { reloadForNewChunks } from '@/utils/chunkReload'
import type { Access } from '@/router'

window.addEventListener('vite:preloadError', () => {
  window.setTimeout(() => reloadForNewChunks(), 200)
})

async function start() {
  const access = await fetchBackendObject<Access>('api/setup-status').catch(() => null)
  if (access?.required || access?.authenticated) {
    const { mountPanel } = await import('./panel')
    return mountPanel(access)
  }
  // A signed-out browser never loads the panel store, editors or component library.
  const url = new URL(location.href)
  const login = new URL(resolveFrontendUrl('login'))
  if (url.pathname !== login.pathname) {
    const target = url.searchParams.get('target') || ''
    if (url.pathname === new URL(resolveFrontendUrl('settings')).pathname &&
      url.searchParams.get('tab') === 't5' && /^\d{1,10}$/.test(target)) login.searchParams.set('tune', target)
    history.replaceState(null, '', login)
  }
  const { default: Login } = await import('./views/Login.vue')
  createApp(Login).mount('#app')
}
void start()
