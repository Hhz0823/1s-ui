const monitorPages = new Set(['/', '/topology', '/agents', '/network-center', '/proxy-monitors', '/admins', '/settings'])
export function roleAllowsPage(profile: string, path: string) {
  if (profile === 'monitor') return monitorPages.has(path) || /^\/agents\/[^/]+$/.test(path)
  return profile === 'full' || !(path === '/sdwan' || path.startsWith('/sdwan/') || path.startsWith('/agents/'))
}

export function homePage(profile: string) {
  return profile === 'full' || profile === 'monitor' ? '/agents' : '/'
}

export function primaryPages(profile: string, commerce = false) {
  if (profile === 'monitor') return ['/agents', '/topology', '/proxy-monitors']
  if (profile === 'full') return commerce
    ? ['/agents', '/inbounds', '/clients'] : ['/agents', '/sdwan/landings', '/inbounds']
  return ['/', '/inbounds', '/clients']
}

export type MenuItem = { title: string, icon: string, path: string, heading?: boolean }
export type MenuGroup = { label: string, items: MenuItem[] }

const sections: MenuGroup[] = [
  { label: 'desk.monitor', items: [
    { path:'/agents', title:'pages.agents', icon:'mdi-server-network' },
    { path:'/proxy-monitors', title:'pages.proxyMonitors', icon:'mdi-pulse' },
    { path:'/port-traffic', title:'pages.portTraffic', icon:'mdi-chart-timeline-variant' },
    { path:'/user-traffic', title:'pages.userTraffic', icon:'mdi-chart-bar' },
    { path:'/system/overview', title:'net.systemHealth', icon:'mdi-chip' },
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
  { label: 'desk.resources', items: [
    { path:'/inbounds', title:'pages.inbounds', icon:'mdi-arrow-bottom-left' },
    { path:'/rules', heading:true, title:'flow.desk', icon:'mdi-source-branch' },
    { path:'/outbounds', title:'pages.outbounds', icon:'mdi-arrow-top-right' },
    { path:'/clients', title:'net.subscribers', icon:'mdi-account-multiple-outline' },
    { path:'/endpoints', heading:true, title:'pages.endpoints', icon:'mdi-access-point-network' },
    { path:'/proxy-client', title:'pages.proxyClient', icon:'mdi-router-network' },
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

export function panelGroups(profile: string, commerce = false): MenuGroup[] {
  const groups = sections.map(group => ({
    label: group.label,
    items: group.items.filter(item => roleAllowsPage(profile, item.path)).map(item => {
      if (item.path === '/system/overview' && profile !== 'full') return { ...item, path: '/' }
      if (item.path === '/agents' && profile === 'full' && commerce) return { ...item, title:'workspace.commerce' }
      return item
    }),
  })).filter(group => group.items.length)
  // Put each role's starting destination first, including the single-host dashboard.
  const first = groups[0].items
  const start = first.findIndex(item => item.path === homePage(profile))
  if (start > 0) first.unshift(...first.splice(start, 1))
  return groups
}

// Only canonical menu paths can be restored. Never trust a query, a server
// identifier or an external URL saved in browser storage.
export function savedPages(groups: MenuGroup[], saved: string) {
  const allowed = new Map(groups.flatMap(group => group.items).map(item => [item.path,item]))
  return [...new Set(saved.split(','))].map(path => allowed.get(path)).filter((item): item is MenuItem => !!item)
}

export function menuTrail(path: string, groups: MenuGroup[]) {
  for (const group of groups) {
    const item = group.items.find(i => i.path === path || (i.path !== '/' && path.startsWith(i.path + '/')))
    if (item) return { group, item }
  }
  return {}
}
