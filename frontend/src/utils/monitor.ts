import type { Graph } from './topology'
import type { AgentNode, AgentUsage } from '@/types/agents'

// Formatting and display helpers shared by the server monitor pages.

// Zero keeps the responsive grid.
export const maxGridColumns = 10
export const monitorGridColumns = (value: number) =>
  Number.isInteger(value) && value > 0 ? Math.min(value, maxGridColumns) : 0

export const usagePercent = (value?: AgentUsage) => value?.total ? Number(value.used || 0) * 100 / value.total : undefined

export const clampPercent = (value?: number) => Math.max(0, Math.min(100, Number(value) || 0))

export const percent = (value?: number) => {
  if (value == null || Number.isNaN(value)) return '-'
  return `${value.toFixed(value > 0 && value < 1 ? 2 : 1)}%`
}

const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']

// bytes uses 0 decimals for B and KB, 2 for MB and 1 above, and none once a
// value reaches three digits.
export const bytes = (value?: number) => {
  let size = Math.max(0, Number(value) || 0)
  let unit = 0
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024
    unit++
  }
  const digits = size >= 100 || unit < 2 ? 0 : unit === 2 ? 2 : 1
  return `${size.toFixed(digits)} ${units[unit]}`
}

export const rate = (value?: number) => value == null ? '-' : `${bytes(value)}/s`

export const usageText = (value?: AgentUsage) => value?.total ? `${bytes(value.used)} / ${bytes(value.total)}` : '-'

// usageTone follows the monitor's thresholds: red from 80%, orange from 60%.
export const usageTone = (value?: number) => {
  const current = Number(value) || 0
  return current >= 80 ? 'error' : current >= 60 ? 'warning' : 'success'
}

export const uptimeText = (seconds: number | undefined, t: (key: string, values?: Record<string, unknown>) => string) => {
  if (!seconds) return '-'
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  const parts = []
  if (days) parts.push(t('monitor.days', { n: days }))
  if (hours || days) parts.push(t('monitor.hours', { n: hours }))
  parts.push(t('monitor.minutes', { n: minutes }))
  return parts.join(' ')
}

export const flagEmoji = (region?: string) => {
  const code = String(region || '').toUpperCase()
  if (!/^[A-Z]{2}$/.test(code)) return ''
  return String.fromCodePoint(...[...code].map(char => 0x1f1e6 + char.charCodeAt(0) - 65))
}

// Format addresses only at display time. Routing and edits need their original values.
export const maskedAddress = (value = '') => {
  const ip = value.trim().replace(/^\[([^\]]+)\](?::\d+)?$/, '$1').split('%')[0]
  const v4 = ip.match(/(?:^|:)(\d{1,3})\.\d{1,3}\.\d{1,3}\.(\d{1,3})(?::\d+)?$/)
  if (v4) return v4[1] + '.XXX.XXX.' + v4[2]
  const parts = ip.split(':')
  if (parts.length >= 3) return (parts[0] || '0') + ':XXXX:…:XXXX:' + (parts.at(-1) || '0')
  return ''
}

export function publicHostForSave(input: string, original: string) {
  const host = input.trim()
  if (host && host === maskedAddress(original)) return original
  if (host !== original && (/^\d{1,3}\.[\dx.]*x[\dx.]*$/i.test(host) || /:XXXX:|…/i.test(host))) return undefined
  return host
}

export function monitorAddresses(node: AgentNode) {
  const ips = [node.public_host, ...(node.report.ipv4 ?? []), ...(node.report.ipv6 ?? [])]
  const addresses = [...new Set(ips.map(maskedAddress).filter(Boolean))]
  return addresses.length ? addresses : [maskedAddress(node.remote_ip) || '—']
}

// Count before masking, since different addresses can share the same visible ends.
export function ipFamilyLabel(family: 'V4' | 'V6', addresses?: string[]) {
  const count = new Set(addresses).size
  if (!count) return ''
  return count === 1 ? family : `${family} ×${count}`
}

export const regionName = (code: string | undefined, locale: string) => {
  const region = code?.trim().toUpperCase()
  if (!region || !/^[A-Z]{2}$/.test(region)) return ''
  const language = locale.replace(/^zh(Hans|Hant)$/, 'zh-$1')
  return new Intl.DisplayNames(language, { type: 'region' }).of(region) || region
}

const osIcons: [RegExp, string][] = [
  [/ubuntu/i, 'mdi-ubuntu'],
  [/debian/i, 'mdi-debian'],
  [/centos/i, 'mdi-centos'],
  [/red ?hat|rhel|rocky|alma/i, 'mdi-redhat'],
  [/fedora/i, 'mdi-fedora'],
  [/arch/i, 'mdi-arch'],
  [/gentoo/i, 'mdi-gentoo'],
  [/opensuse|suse/i, 'mdi-linux'],
  [/windows/i, 'mdi-microsoft-windows'],
  [/darwin|mac/i, 'mdi-apple'],
  [/freebsd/i, 'mdi-freebsd'],
]

export const osName = (node: AgentNode) => node.report.platform || node.report.os || ''

export const osIcon = (node: AgentNode) => {
  const name = `${node.report.platform || ''} ${node.report.os || ''}`
  return osIcons.find(([pattern]) => pattern.test(name))?.[1] || (node.report.os ? 'mdi-linux' : 'mdi-help-circle-outline')
}

export const nodeOnline = (node: AgentNode) => Boolean(node.online)

// trafficUsed picks the counted traffic for a limit type.
export const trafficUsed = (node: AgentNode) => {
  const sent = Number(node.traffic?.sent || 0)
  const recv = Number(node.traffic?.recv || 0)
  switch (node.traffic_limit_type) {
    case 'max': return Math.max(sent, recv)
    case 'min': return Math.min(sent, recv)
    case 'up': return sent
    case 'down': return recv
    default: return sent + recv
  }
}

export const trafficPercent = (node: AgentNode) => node.traffic_limit ? trafficUsed(node) * 100 / node.traffic_limit : undefined

export const daysLeft = (expireAt?: number) => expireAt ? Math.ceil((expireAt * 1000 - Date.now()) / 86400000) : undefined

// Tag colors, cycled for tags that do not name one.
export const tagPalette: Record<string, string> = {
  ruby: '#e54666', gray: '#8d8d8d', gold: '#978365', bronze: '#a18072', brown: '#ad7f58', yellow: '#d5ae39',
  amber: '#ffc53d', orange: '#f76b15', tomato: '#e54d2e', red: '#e5484d', crimson: '#e93d82', pink: '#d6409f',
  plum: '#ab4aba', purple: '#8e4ec6', violet: '#6e56cf', iris: '#5b5bd6', indigo: '#3e63dd', blue: '#0090ff',
  cyan: '#00a2c7', teal: '#12a594', jade: '#29a383', green: '#30a46c', grass: '#46a758', lime: '#bdee63',
  mint: '#86ead4', sky: '#7ce2fe',
}
const tagColors = Object.keys(tagPalette)

// parseTags splits "CN2<red>;IPv6" into labelled, colored tags.
export const parseTags = (value?: string) => String(value || '')
  .split(';')
  .map(part => part.trim())
  .filter(Boolean)
  .map((part, index) => {
    const match = part.match(/^(.*)<([a-z]+)>$/i)
    const name = match?.[2]?.toLowerCase()
    const label = (match ? match[1] : part).trim()
    const color = name && tagPalette[name] ? name : tagColors[index % tagColors.length]
    return { label, color: tagPalette[color] }
  })
  .filter(tag => tag.label)

export const billingCycles = [30, 92, 182, 365, 730, 1095, 1825, -1]

export const cycleKey = (days?: number) => {
  const value = Number(days || 0)
  if (value === -1) return 'once'
  if (value >= 27 && value <= 32) return 'monthly'
  if (value >= 87 && value <= 95) return 'quarterly'
  if (value >= 175 && value <= 185) return 'semiAnnual'
  if (value >= 360 && value <= 370) return 'annual'
  if (value >= 720 && value <= 750) return 'biennial'
  if (value >= 1080 && value <= 1150) return 'triennial'
  if (value >= 1800 && value <= 1850) return 'quinquennial'
  return ''
}

// ewma smooths a series; null gaps are kept.
export const ewma = (values: (number | null)[], alpha = 0.3) => {
  let last: number | null = null
  return values.map(value => {
    if (value == null) return null
    last = last == null ? value : alpha * value + (1 - alpha) * last
    return last
  })
}

export const regionCode = (node: AgentNode) => node.region?.trim().toUpperCase() || ''

export function monitorRegions(nodes: AgentNode[]) {
  const regions = new Map<string, { code: string, count: number, online: number }>()
  for (const node of nodes) {
    const code = regionCode(node)
    if (!code) continue
    const region = regions.get(code) ?? { code, count: 0, online: 0 }
    region.count++
    if (node.online) region.online++
    regions.set(code, region)
  }
  return [...regions.values()]
    .sort((a, b) => b.count - a.count || a.code.localeCompare(b.code))
}

export const latencyClass = (node: AgentNode) => {
  if (!node.online || node.latency?.last_ms == null) return 'text-medium-emphasis'
  const loss = Number(node.latency.loss_pct || 0)
  return loss >= 20 || node.latency.last_ms >= 250 ? 'text-error' : loss > 0 || node.latency.last_ms >= 100 ? 'text-warning' : 'text-success'
}

export interface InboundCheck {
  node_server_id?: number
  node_inbound_id?: number
  status: 'up' | 'down' | 'pending' | 'unknown' | 'paused'
  last?: { time: number, latency_ms: number }
}

// Inbound IDs are local to a server. A paused check must not mask an active check.
export function latestInboundChecks(items: InboundCheck[], source: number) {
  const checks = new Map<number, InboundCheck>()
  for (const item of items) {
    const id = item.node_inbound_id
    if (!id || (item.node_server_id ?? 0) !== source) continue
    const previous = checks.get(id)
    if (previous && previous.status !== 'paused' &&
        (item.status === 'paused' || (previous.last?.time ?? 0) >= (item.last?.time ?? 0))) continue
    checks.set(id, {status:item.status, last:item.last})
  }
  return checks
}

export const nextBillingDate = (node:AgentNode) =>
  Math.min(node.expire_at || Number.MAX_SAFE_INTEGER, node.next_due_at || Number.MAX_SAFE_INTEGER)

export const serverNeedsAttention = (node: AgentNode) => !node.online ||
  [node.report.cpu_percent, usagePercent(node.report.memory), usagePercent(node.report.disk), trafficPercent(node)]
    .some(value => (value ?? 0) >= 90) ||
  nextBillingDate(node) * 1000 - Date.now() < 7 * 86400000

export type Probe = {
  ok: boolean
  time: number
  connect_ms: number
  handshake_ms: number
  tls_ms: number
  ttfb_ms: number
  latency_ms: number
  status: number
  exit_ip?: string
  country?: string
  stage?: string
  error?: string
}

export type Monitor = {
  id: number
  name: string
  type: string
  protocol?: string
  node_server_id?: number
  node_inbound_id?: number
  node_server_name?: string
  host: string
  port: number
  username: string
  has_password: boolean
  target: string
  server_id: number
  server_name: string
  interval: number
  enabled: boolean
  status: string
  last?: Probe
  uptime: number
  avg_latency: number
  checks: number
  recent: { time: number, ok: boolean, latency_ms: number, stage?: string }[]
}

// The checking server owns the sample. A linked inbound may live on a different server.
export function socksByServer(items: Monitor[], now = Date.now() / 1000) {
  const rows = new Map<number, Monitor[]>()
  for (const m of items) {
    if (m.type !== 'socks5' || !m.server_id) continue
    const group = rows.get(m.server_id) ?? []
    const stale = m.last && now - m.last.time > 2 * m.interval + 15
    group.push(stale && m.status !== 'paused' ? { ...m, status: 'stale' } : m)
    rows.set(m.server_id, group)
  }
  return rows
}

// v1.8.5 encodes pool and inbound IDs in the path. Use the configured endpoint,
// never the observed egress IP, which can be shared by different SOCKS servers.
export function inboundSocks(graph: Graph | undefined, server: number, checks: Monitor[] = []) {
  const rows = new Map<number, Monitor[]>()
  if (!graph || !checks.length) return rows
  for (const path of graph.paths) {
    if (path.kind !== 'pool' || path.nodes[1] !== 'server:' + server) continue
    const exit = graph.nodes[path.nodes[2]]
    const id = Number(path.id.split(':').at(-1))
    if (!id || exit?.protocol !== 'SOCKS5') continue
    const matched = checks.filter(m => m.server_id === server && m.type === 'socks5' &&
      (m.host.includes(':') ? '[' + m.host + ']' : m.host) + ':' + m.port === exit.label)
    if (matched.length) rows.set(id, matched)
  }
  return rows
}

export function renewalLink(value?:string) {
  const text=value?.trim() || ''
  if (!/^https?:\/\//i.test(text) || /[\s\\]/.test(text)) return ''
  try {
    const url=new URL(text)
    return url.username || url.password ? '' : url.href
  } catch { return '' }
}
