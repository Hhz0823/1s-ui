import { roleAllowsPage } from '@/utils/panelRoles'
import { computed } from 'vue'
import Data from '@/store/modules/data'

export interface MenuItem {
  title: string
  icon: string
  path: string
}

export interface MenuGroup {
  label: string
  items: MenuItem[]
}

const servers = { title: 'pages.agents', icon: 'mdi-server-network', path: '/agents' }

// Navigation shared by the side menu, the top menu and the header breadcrumb.
export const allMenuGroups: MenuGroup[] = [
  {
    label:'net.workspace',
    items:[
      {title:'net.overview', icon:'mdi-view-dashboard-outline',path:'/'},
      {title:'topo.title',icon:'mdi-lan',path:'/topology'},
      {title:'dnsSteer.title',icon:'mdi-dns-outline',path:'/sdwan/domains'},
      {title:'net.relays',icon:'mdi-server-network',path:'/sdwan/relays'},
      {title:'dnsSteer.gateway',icon:'mdi-map-marker-outline',path:'/sdwan/landings'},
      {title:'net.policy',icon:'mdi-tune-variant',path:'/sdwan/policy'},
      {title:'net.diagnostics',icon:'mdi-speedometer',path:'/sdwan/diagnostics'},
    ],
  },
  {
    label: 'menu.group.overview',
    items: [
      { title: 'net.systemHealth', icon: 'mdi-pulse', path: '/system/overview' },
      servers,
      { title: 'networkCenter.title', icon: 'mdi-shield-outline', path: '/network-center' },
      { title: 'pages.proxyMonitors', icon: 'mdi-shield-check-outline', path: '/proxy-monitors' },
      { title: 'pages.portTraffic', icon: 'mdi-chart-timeline-variant', path: '/port-traffic' },
      { title: 'pages.userTraffic', icon: 'mdi-trophy-outline', path: '/user-traffic' },
    ],
  },
  {
    label: 'menu.group.proxy',
    items: [
      { title: 'net.entries', icon: 'mdi-arrow-down-bold-circle-outline', path: '/inbounds' },
      { title: 'net.subscribers', icon: 'mdi-account-group-outline', path: '/clients' },
      { title: 'net.exits', icon: 'mdi-arrow-up-bold-circle-outline', path: '/outbounds' },
      { title: 'pages.proxyClient', icon: 'mdi-router-network', path: '/proxy-client' },
      { title: 'pages.endpoints', icon: 'mdi-access-point-network', path: '/endpoints' },
    ],
  },
  {
    label: 'menu.group.system',
    items: [
      { title: 'pages.services', icon: 'mdi-cog-outline', path: '/services' },
      { title: 'pages.tls', icon: 'mdi-shield-lock-outline', path: '/tls' },
      { title: 'pages.basics', icon: 'mdi-tune-variant', path: '/basics' },
    ],
  },
  {
    label: 'menu.group.routing',
    items: [
      { title: 'pages.rules', icon: 'mdi-routes', path: '/rules' },
      { title: 'pages.dns', icon: 'mdi-dns-outline', path: '/dns' },
    ],
  },
  {
    label: 'menu.group.admin',
    items: [
      { title: 'pages.admins', icon: 'mdi-account-tie-outline', path: '/admins' },
      { title: 'pages.settings', icon: 'mdi-cog-outline', path: '/settings' },
    ],
  },
]

export const useMenuGroups = () => computed(() => {
  const profile = Data().controllerMode.profile
  if (profile === 'full' && Data().controllerMode.configured === 'commerce') {
    return allMenuGroups.map(group => ({...group, items:group.items.map(item =>
      item.path === '/' ? {...item, title:'workspace.commerce'} : item)}))
  }
  if (profile === 'full') return allMenuGroups.map(group => ({
    ...group,
    items: group.items.filter(item => item !== servers).flatMap(item =>
      item.path === '/' ? [servers, { ...item, path: '/sdwan/overview' }] : [item]),
  }))
  return allMenuGroups.map(group => ({
    ...group,
    label: group.label === 'net.workspace' ? 'pages.home' : group.label,
    items: group.items.filter(item => item.path !== '/system/overview' && roleAllowsPage(profile, item.path))
      .map(item => {
        if (item.path === '/') return {...item, title:profile === 'monitor' ? 'pages.home' : 'net.systemHealth'}
        if (profile === 'monitor' && item.path === '/agents') return {...item, title:'ops.manageServers'}
        return item
      }),
  })).filter(group => group.items.length)
})

// menuTrail finds the group and item a route belongs to; nested pages such as
// /agents/3/inbounds belong to their top-level entry.
export const menuTrail = (path: string, groups: MenuGroup[] = allMenuGroups): { group?: MenuGroup, item?: MenuItem } => {
  for (const group of groups) {
    const item = group.items.find(entry => entry.path === path)
      ?? group.items.find(entry => entry.path !== '/' && path.startsWith(entry.path + '/'))
    if (item) return { group, item }
  }
  return {}
}
