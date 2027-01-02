// Composables
import { createRouter, createWebHistory, START_LOCATION } from 'vue-router'
import { savedHome } from '@/layouts/default/menu'
import { homePage, roleAllowsPage } from '@/utils/panelRoles'
import Data from '@/store/modules/data'
import { fetchBackendObject, runtimeConfig } from '@/utils/backend'
import { isChunkLoadError, reloadForNewChunks } from '@/utils/chunkReload'

const routes = [
  {
    path: '/login',
    name: 'pages.login',
    component: () => import('@/views/Login.vue'),
  },
  {
    path: '/setup',
    name: 'pages.setup',
    component: () => import('@/views/Setup.vue'),
  },
  {
    path: '/',
    component: () => import('@/layouts/default/Default.vue'),
    meta: { requiresAuth: true },
    children: [
      {
        path: '/',
        name: 'pages.home',
        component: () => import('@/components/Main.vue'),
      },
      {
        path: '/topology', name: 'topo.title', component: () => import('@/views/Topology.vue'),
      },
      {
        path: '/network-center', name: 'networkCenter.title', component: () => import('@/views/NetworkCenter.vue'),
      },
      {
        path: '/inbounds',
        name: 'pages.inbounds',
        component: () => import('@/views/Inbounds.vue'),
      },
      {
        path: '/port-traffic',
        name: 'pages.portTraffic',
        component: () => import('@/components/PortTraffic.vue'),
      },
      {
        path: '/user-traffic',
        name: 'pages.userTraffic',
        component: () => import('@/views/UserTraffic.vue'),
      },
      {
        path: '/clients',
        name: 'pages.clients',
        component: () => import('@/views/Clients.vue'),
      },  
      {
        path: '/outbounds',
        name: 'pages.outbounds',
        component: () => import('@/views/Outbounds.vue'),
      },
      {
        path: '/services',
        name: 'pages.services',
        component: () => import('@/views/Services.vue'),
      },
      {
        path: '/endpoints',
        name: 'pages.endpoints',
        component: () => import('@/views/Endpoints.vue'),
      },
      {
        path: '/rules',
        name: 'pages.rules',
        component: () => import('@/views/Rules.vue'),
      },
      {
        path: '/tls',
        name: 'pages.tls',
        component: () => import('@/views/Tls.vue'),
      },
      {
        path: '/basics',
        name: 'pages.basics',
        component: () => import('@/views/Basics.vue'),
      },
      {
        path: '/dns',
        name: 'pages.dns',
        component: () => import('@/views/Dns.vue'),
      },
      {
        path: '/admins',
        name: 'pages.admins',
        component: () => import('@/views/Admins.vue'),
      },
      {
        path: '/settings',
        name: 'pages.settings',
        component: () => import('@/views/Settings.vue'),
      },
      {
        path: '/agents',
        name: 'pages.agents',
        component: () => import('@/views/Agents.vue'),
      },
      {
        path: '/proxy-monitors',
        name: 'pages.proxyMonitors',
        component: () => import('@/views/ProxyMonitors.vue'),
      },
      {
        path: '/proxy-client',
        name: 'pages.proxyClient',
        component: () => import('@/views/ProxyClient.vue'),
      },
      {
        path: '/agents/:id',
        name: 'agent.detail',
        component: () => import('@/views/AgentDetail.vue'),
      },
      {
        path: '/agents/:id/inbounds',
        name: 'agent.remoteInbounds',
        component: () => import('@/views/AgentInbounds.vue'),
      },
      {
        path: '/sdwan', redirect: '/sdwan/landings',
      },
      {path:'/sdwan/policy',redirect:(to: import('vue-router').RouteLocation)=>({path:'/sdwan/landings',query:{...to.query,advanced:'1'}})},
      ...['overview','domains','landings','relays','diagnostics'].map(section=>({
        path: '/sdwan/'+section, name:section==='domains'?'dnsSteer.title':section==='landings'?'net.routingDesk':'net.'+section, meta:{section}, component:()=>import('@/views/Sdwan.vue'),
      })),
      {
        path: '/system/overview', redirect: '/',
      },
    ],
  },
]

const router = createRouter({
  history: createWebHistory(runtimeConfig.basePath),
  routes,
  scrollBehavior: (_to, _from, savedPosition) => savedPosition ?? { left: 0, top: 0 },
})

const DATA_REFRESH_MS = 15000
const ACCESS_CACHE_MS = 60000
export type Access = { required: boolean, authenticated: boolean }
let initialAccess: Access | undefined
let cachedAccess: { value: Access, at: number } | undefined
export function setInitialAccess(access: Access) {
  initialAccess = access
  if (!access.required && access.authenticated) {
    cachedAccess = { value: access, at: Date.now() }
  }
}
export function clearAccessCache() {
  initialAccess = undefined
  cachedAccess = undefined
}
let intervalId: ReturnType<typeof setInterval> | undefined
let view: 'overview' | 'shell' | 'editor'

function dataView(path: string): typeof view {
  if (path === '/' || path === '/system/overview') return 'overview'
  if (path.startsWith('/sdwan/') || ['/settings','/agents','/topology','/port-traffic','/user-traffic','/proxy-monitors','/proxy-client'].includes(path)
    || /^\/agents\/\d+$/.test(path)) return 'shell'
  return 'editor'
}

const refreshData = () => {
  if (!document.hidden) void Data().loadData(view)
}

const stopDataInterval = () => {
  if (!intervalId) return
  clearInterval(intervalId)
  intervalId = undefined
}

router.beforeEach(async (to, from) => {
  // Preserve only the numeric server selection through login. There is
  // no arbitrary return URL or authorization data in the query string.
  const target = to.path === '/settings' && to.query.tab === 't5' ? to.query.target : undefined
  const login = typeof target === 'string' && /^\d{1,10}$/.test(target)
    ? {path:'/login',query:{tune:target}} : '/login'
  let access: Access
  try {
    if (initialAccess) {
      access = initialAccess
      initialAccess = undefined
    } else if (cachedAccess && Date.now() - cachedAccess.at < ACCESS_CACHE_MS && to.path !== '/login' && to.path !== '/setup') {
      access = cachedAccess.value
    } else {
      access = await fetchBackendObject<Access>('api/setup-status')
    }
    if (!access.required && access.authenticated) {
      cachedAccess = { value: access, at: Date.now() }
    } else {
      cachedAccess = undefined
    }
  } catch {
    cachedAccess = undefined
    stopDataInterval()
    if (to.path !== '/login') return login
    return
  }

  if (access.required) {
    stopDataInterval()
    if (to.path !== '/setup') return '/setup'
    return
  }
  if (!access.authenticated) {
    stopDataInterval()
    if (to.path !== '/login') return login
    return
  }
  const tune = to.path === '/login' ? to.query.tune : to.path === '/' && from.path === '/login' ? from.query.tune : undefined
  if(typeof tune==='string' && /^\d{1,10}$/.test(tune))return {path:'/settings',query:{tab:'t5',target:tune}}
  if (to.path === '/login' || to.path === '/setup') return '/'

  const data = Data()
  await data.loadControllerMode()
  const profile = data.controllerMode.profile || 'full'
  if (to.path === '/' && (from === START_LOCATION || from.path === '/login' || from.path === '/setup')
    && !Object.keys(to.query).length && !to.hash) {
    const start = savedHome(profile)
    if (start && start !== '/') return start
  }
  const home = homePage(profile)
  if (!roleAllowsPage(profile, to.name === 'pages.proxyClient' ? '/proxy-client' : to.path)) return home
  loadDataInterval(to.path)
})

const loadDataInterval = (path: string) => {
  const next = dataView(path)
  if (intervalId && view === next) return
  stopDataInterval()
  view = next
  refreshData()
  intervalId = setInterval(refreshData, DATA_REFRESH_MS)
}

router.onError((error, to) => {
  if (isChunkLoadError(error)) reloadForNewChunks(router.resolve(to).href)
})

document.addEventListener('visibilitychange', () => {
  if (intervalId && !document.hidden) refreshData()
})

export default router
