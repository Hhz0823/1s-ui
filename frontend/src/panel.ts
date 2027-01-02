// Composables
import { createApp, ref } from 'vue'

// Components
import App from './App.vue'

// Use router
import router, { type Access, setInitialAccess } from './router'

// Store
import store from './store'

// Plugins
import { registerPlugins } from '@/plugins'

// Locale
import { i18n, initialLocaleReady } from '@/locales'

// Notivue
import { createNotivue } from 'notivue'
import 'notivue/notification.css'
import 'notivue/animations.css'
import '@/styles/settings.scss'
import '@/styles/appearance.scss'
import '@/styles/orbit.scss'
import '@/styles/shadcn.css'
const notivue = createNotivue({
  position: 'bottom-center',
  limit: 4,
  enqueue: false,
  avoidDuplicates: true,
  notifications: {
    global: {
      duration: 3000
    }
  },
})

const loading = ref(false)

const app = createApp(App)
app.provide('loading', loading)

registerPlugins(app)

export async function mountPanel(access: Access) {
  setInitialAccess(access)
  await initialLocaleReady
  app.use(store).use(router).use(i18n).use(notivue).mount('#app')
}
