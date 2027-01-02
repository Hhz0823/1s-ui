// The same frontend archive runs on routers and VPS hosts.
const runtime = globalThis.window?.__SUI_CONFIG__
export const isOpenWrtLite = runtime?.openWrtLite ?? (import.meta.env?.VITE_OPENWRT_LITE === 'true')
export const proxyClientAvailable = runtime?.proxyClient ?? isOpenWrtLite

export function roleAllowsPage(_profile: string, path: string, allowProxyClient = proxyClientAvailable) {
  if (path === '/proxy-client' && !allowProxyClient) return false
  return true
}

export function homePage(_profile = 'full', _commerce = false) {
  return '/'
}

export function primaryPages(_profile = 'full', _commerce = false) {
  return ['/', '/agents', '/inbounds']
}

export type MenuItem = { title: string, icon: string, path: string, heading?: boolean }
export type MenuGroup = { label: string, items: MenuItem[] }

const sections: MenuGroup[] = [
  { label: 'desk.proxy', items: [
    { path:'/', title:'desk.serverPanel', icon:'mdi-view-dashboard-outline' },
    { path:'/inbounds', title:'pages.inbounds', icon:'mdi-arrow-bottom-left' },
    { path:'/outbounds', title:'pages.outbounds', icon:'mdi-arrow-top-right' },
    { path:'/rules', heading:true, title:'flow.desk', icon:'mdi-source-branch' },
    { path:'/clients', title:'net.subscribers', icon:'mdi-account-multiple-outline' },
    { path:'/endpoints', heading:true, title:'pages.endpoints', icon:'mdi-access-point-network' },
    { path:'/proxy-client', title:'pages.proxyClient', icon:'mdi-router-network' },
  ] },
  { label: 'desk.monitor', items: [
    { path:'/agents', title:'pages.agents', icon:'mdi-server-network' },
    { path:'/proxy-monitors', title:'pages.proxyMonitors', icon:'mdi-pulse' },
    { path:'/port-traffic', title:'pages.portTraffic', icon:'mdi-chart-timeline-variant' },
    { path:'/user-traffic', title:'pages.userTraffic', icon:'mdi-chart-bar' },
  ] },
  { label: 'desk.network', items: [
    { path:'/sdwan/overview', title:'net.overview', icon:'mdi-view-dashboard-outline' },
    { path:'/topology', title:'topo.title', icon:'mdi-lan' },
    { path:'/sdwan/relays', title:'net.relays', icon:'mdi-swap-horizontal' },
    { path:'/sdwan/landings', title:'net.routingDesk', icon:'mdi-routes' },
    { path:'/sdwan/domains', title:'dnsSteer.title', icon:'mdi-web' },
    { path:'/sdwan/diagnostics', title:'net.diagnostics', icon:'mdi-speedometer' },
    { path:'/dns', heading:true, title:'pages.dns', icon:'mdi-dns-outline' },
  ] },
  { label: 'desk.manage', items: [
    { path:'/network-center', title:'networkCenter.title', icon:'mdi-shield-outline' },
    { path:'/services', heading:true, title:'pages.services', icon:'mdi-cube-outline' },
    { path:'/tls', heading:true, title:'pages.tls', icon:'mdi-shield-lock-outline' },
    { path:'/basics', heading:true, title:'pages.basics', icon:'mdi-tune-variant' },
    { path:'/admins', heading:true, title:'pages.admins', icon:'mdi-account-key-outline' },
    { path:'/settings', heading:true, title:'pages.settings', icon:'mdi-cog-outline' },
  ] },
]

export function panelGroups(profile = 'full', _commerce = false, allowProxyClient = proxyClientAvailable): MenuGroup[] {
  return sections
    .map(group => ({
      label: group.label,
      items: group.items.filter(item => roleAllowsPage(profile, item.path, allowProxyClient)),
    }))
    .filter(group => group.items.length)
}

// Only canonical menu paths can be restored. Never trust a query, a server
// identifier or an external URL saved in browser storage.
export function savedPages(groups: MenuGroup[], saved: string) {
  const allowed = new Map(groups.flatMap(group => group.items).map(item => [item.path,item]))
  return [...new Set(saved.split(','))].map(path => allowed.get(path)).filter((item): item is MenuItem => !!item)
}

// Fill missing or no-longer-authorized shortcuts from the panel defaults.
export function dockPages(groups: MenuGroup[], defaults: string[], saved: string) {
  return savedPages(groups, [saved, ...defaults].join(','))
    .filter(item => item.path !== '/settings').slice(0, defaults.length)
}

export function menuTrail(path: string, groups: MenuGroup[]) {
  for (const group of groups) {
    const item = group.items.find(i => i.path === path || (i.path !== '/' && path.startsWith(i.path + '/')))
    if (item) return { group, item }
  }
  return {}
}
