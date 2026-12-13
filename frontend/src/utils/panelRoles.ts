const monitorPages = new Set(['/', '/topology', '/agents', '/network-center', '/proxy-monitors', '/admins', '/settings'])
export function roleAllowsPage(profile: string, path: string) {
  if (profile === 'monitor') return monitorPages.has(path) || /^\/agents\/[^/]+$/.test(path)
  return profile === 'full' || !(path === '/sdwan' || path.startsWith('/sdwan/') || path.startsWith('/agents/'))
}
export function primaryPages(profile: string) {
  if (profile === 'monitor') return ['/', '/agents', '/proxy-monitors']
  if (profile === 'full') return ['/agents', '/sdwan/domains', '/sdwan/relays']
  return ['/', '/inbounds', '/clients']
}
