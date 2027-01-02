import {createApp} from 'vue'
import {createRouter,createMemoryHistory} from 'vue-router'
import Desktop from './Desktop.vue'
import store from '@/store'
import vuetify from '@/plugins/vuetify'
import {i18n,initialLocaleReady} from '@/locales'
import {website} from './native'
import '@/styles/settings.scss'
import '@/styles/appearance.scss'
import '@/styles/orbit.scss'
import '@/styles/shadcn.css'
import './style.scss'

const router=createRouter({history:createMemoryHistory(),routes:[{path:'/:pathMatch(.*)*',component:Desktop}]})
document.addEventListener('click',e=>{
  const a=(e.target as Element)?.closest('a')
  if(!a||e.defaultPrevented||!/^https?:/i.test(a.getAttribute('href')||''))return
  e.preventDefault()
  void website(a.href)
})
document.addEventListener('dragover',e=>e.preventDefault())
document.addEventListener('drop',e=>e.preventDefault())
void initialLocaleReady.then(() => createApp(Desktop).use(vuetify).use(store).use(i18n).use(router).mount('#app'))
