import { ref } from 'vue'
import type { Graph } from './topology'
import type { AgentNode, AgentUsage } from '@/types/agents'
import targets from '../../../backend/internal/ipecho/targets.json' with { type: 'json' }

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

// Network counters and limits arrive in bytes per second. Keep the raw
// values for comparisons and CSV, and only convert at the display boundary.
const bitUnits = ['bps','Kbps','Mbps','Gbps','Tbps','Pbps']
const byteUnits = ['B/s','KiB/s','MiB/s','GiB/s','TiB/s','PiB/s']
export const rateInBits = ref(false)
if (typeof window !== 'undefined') {
  try { rateInBits.value = window.localStorage.getItem('rateUnit') === 'bits' } catch { /* Storage may be unavailable. */ }
  window.addEventListener('storage', e => {
    if (!e.key || e.key === 'rateUnit') rateInBits.value = e.newValue === 'bits'
  })
}
export function toggleRateUnit() {
  rateInBits.value = !rateInBits.value
  try { window.localStorage.setItem('rateUnit', rateInBits.value ? 'bits' : 'bytes') } catch { /* Keep the in-memory choice. */ }
}
export function rate(value?: number|null, bits = rateInBits.value) {
  if (value == null || !Number.isFinite(value) || value < 0) return '—'
  const units = bits ? bitUnits : byteUnits
  const base = bits ? 1000 : 1024
  let size = bits ? value * 8 : value, unit = 0
  while (size >= base && unit < units.length - 1) {
    size /= base
    unit++
  }
  const digits = unit === 0 ? 0 : size >= 100 || unit === 1 ? 1 : 2
  return `${Number(size.toFixed(digits))} ${units[unit]}`
}

export function usageText(value?:AgentUsage) {
  if (!value?.total) return '—'
  const [used,unit] = bytes(value.used).split(' ')
  const [total,totalUnit] = bytes(value.total).split(' ')
  return (unit === totalUnit ? used : used + unit) + ' / ' + total + ' ' + totalUnit
}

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

// Different addresses can have the same visible prefix and suffix.
export function reportedIPs(node:AgentNode) {
  const ips=[node.public_host,...node.report.ipv4??[],...node.report.ipv6??[]]
  const addresses=[...new Set(ips.filter((ip):ip is string=>typeof ip==='string'&&!!maskedAddress(ip)))]
  if(!addresses.length&&maskedAddress(node.remote_ip))addresses.push(node.remote_ip)
  return addresses
}
export function monitorAddresses(node: AgentNode) {
  const addresses=reportedIPs(node)
  return addresses.length?addresses.map(maskedAddress):['—']
}

// Count before masking, since different addresses can share the same visible ends.
export function ipFamilyLabel(family: 'V4' | 'V6', addresses?: string[]) {
  const count = new Set(addresses).size
  if (!count) return ''
  return count === 1 ? family : `${family} ×${count}`
}

const regionLabels = new Map<string, Intl.DisplayNames>()
export const regionName = (code: string | undefined, locale: string) => {
  const region = code?.trim().toUpperCase()
  if (!region || !/^[A-Z]{2}$/.test(region)) return ''
  const language = locale.replace(/^zh(Hans|Hant)$/, 'zh-$1')
  if (!regionLabels.has(language)) regionLabels.set(language,new Intl.DisplayNames(language, { type: 'region' }))
  return regionLabels.get(language)!.of(region) || region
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

export const regionCode = (node: AgentNode) => (node.region?.trim() || node.geo_region?.trim() || '').toUpperCase()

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

export const supportsClient=(node:AgentNode)=>node.online && node.report.panel?.capabilities?.includes('client.v1')

export function currentLatency(node: AgentNode, now = Date.now()) {
  const latency = node.latency
  if (!node.online || !latency || latency.updated_at != null && now - latency.updated_at * 1000 > 45000) return
  return latency
}

export const latencyClass = (node: AgentNode, now = Date.now()) => {
  const sample = currentLatency(node, now)
  const loss = sample?.loss_pct ?? 0
  if (loss >= 20 || (sample?.last_ms ?? 0) >= 250) return 'text-error'
  if (sample?.last_ms == null) return 'text-medium-emphasis'
  return loss > 0 || sample.last_ms >= 100 ? 'text-warning' : 'text-success'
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

export const issueKinds = ['offline','network','resources','quota','billing'] as const
export type IssueKind = typeof issueKinds[number]
export type ServerIssue = { kind: IssueKind, label: string, value?: string }

export const optionsForFleet = {
  refresh:[0,3,5,10,15,30,60],
  cpu:[60,70,75,80,85,90,95,100],memory:[60,70,75,80,85,90,95,100],disk:[60,70,75,80,85,90,95,100],
  quota:[50,60,70,75,80,85,90,95,100],loss:[1,3,5,10,15,20,30,50,100],
  latency:[50,80,100,150,200,250,300,500,800,1000],lead:[1,3,5,7,10,14,21,30],
}
export type FleetOptions=Record<keyof typeof optionsForFleet,number>
export const fleetDefaults:FleetOptions={refresh:5,cpu:90,memory:90,disk:90,quota:90,loss:20,latency:250,lead:7}

export function fleetOptions(value?:Partial<FleetOptions>|null) {
  const result={...fleetDefaults}
  for(const key of Object.keys(result) as (keyof FleetOptions)[]){
    const n=value?.[key]
    if(n!==undefined && optionsForFleet[key].includes(n)) result[key]=n
  }
  return result
}

export function serverIssues(node: AgentNode, checks?: Monitor[], now = Date.now(), limits:FleetOptions=fleetDefaults) {
  const issues: ServerIssue[] = []
  if (!node.online) issues.push({kind:'offline', label:'agent.offline'})
  else {
    const sample = currentLatency(node, now)
    if ((sample?.loss_pct ?? 0) >= limits.loss) issues.push({kind:'network', label:'monitor.loss', value:percent(sample?.loss_pct)})
    if (sample?.last_ms != null && sample.last_ms >= limits.latency) issues.push({kind:'network', label:'agent.latency', value:sample.last_ms + ' ms'})
    const down = checks?.filter(m => m.last && monitorStatus(m,now/1000)==='down').length
    if (down) issues.push({kind:'network', label:'atlas.failedChecks', value:String(down)})
    const {cpu_percent, memory, disk} = node.report
    for (const [label, value,limit] of [['atlas.cpu', cpu_percent,limits.cpu], ['monitor.ram', usagePercent(memory),limits.memory], ['agent.disk', usagePercent(disk),limits.disk]] as const) {
      if (value != null && value >= limit) issues.push({kind:'resources', label, value:percent(value)})
    }
  }
  const quota = trafficPercent(node)
  if (quota != null && quota >= limits.quota) issues.push({kind:'quota', label:'topo.monthUse', value:percent(quota)})
  const due = nextBillingDate(node) * 1000
  if (due - now <= limits.lead * 86400000) {
    issues.push({kind:'billing', label:due <= now ? 'monitor.expired' : 'topo.nextDue', value:new Date(due).toLocaleDateString()})
  }
  return issues
}

export const serverNeedsAttention = (node: AgentNode) => serverIssues(node).length > 0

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

export const ipCheckTargets = targets

// Never display a custom check URL or its query parameters on summary cards.
export function ipCheckHost(target?: string) {
  if (!target || target === targets[0]) return 'Cloudflare'
  const preset = target.replace(/\/$/, '')
  return targets.includes(preset) ? new URL(preset).hostname : ''
}

export type Monitor = {
  id: number
  sampled_at?: number
  receivedAt?: number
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
export function monitorStatus(item:Monitor,now:number) {
  if(item.status==='paused'||item.enabled===false)return 'paused'
  // Advance the controller's last snapshot by the time elapsed in this browser.
  if(item.sampled_at && item.receivedAt)now+=item.sampled_at-item.receivedAt
  if(item.last && (now-item.last.time>2*item.interval+15 || item.last.time>now+15))return 'stale'
  return item.status
}

export function checksByServer(items: Monitor[], now = Date.now() / 1000, includeLocal=false) {
  const rows = new Map<number, Monitor[]>()
  for (const m of items) {
    if (!includeLocal && !m.server_id) continue
    const group = rows.get(m.server_id) ?? []
    const status=monitorStatus(m,now)
    group.push(status===m.status?m:{...m,status})
    rows.set(m.server_id, group)
  }
  return rows
}

// v1.8.5 encodes pool and inbound IDs in the path. Use the configured endpoint,
// never the observed egress IP, which can be shared by different SOCKS servers.
export function inboundSocks(graph: Graph | undefined, server: number, checks: Monitor[] = []) {
  const rows = new Map<number, Monitor[]>()
  if (!graph || !checks.length) return rows
  const endpoints = new Map<string, Monitor[]>()
  for (const item of checks) {
    if (item.server_id !== server || item.type !== 'socks5') continue
    const host = item.host.includes(':') ? '[' + item.host + ']' : item.host
    const key = host + ':' + item.port
    const group = endpoints.get(key) ?? []
    group.push(item)
    endpoints.set(key, group)
  }
  for (const path of graph.paths) {
    if (path.kind !== 'pool' || path.nodes[1] !== 'server:' + server) continue
    const exit = graph.nodes[path.nodes[2]]
    const id = Number(path.id.split(':').at(-1))
    if (!id || exit?.protocol !== 'SOCKS5') continue
    const matched = endpoints.get(exit.label)
    if (!matched) continue
    const group = rows.get(id) ?? []
    for (const item of matched) if (!group.includes(item)) group.push(item)
    rows.set(id, group)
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

export function renewalRows(nodes:AgentNode[],now:number,lead:number){
  return nodes.map(node=>{
    const due=nextBillingDate(node)
    const url=renewalLink(node.renewal_url)
    const days=due===Number.MAX_SAFE_INTEGER?null:Math.ceil((due*1000-now)/86400000)
    const status=days==null?'none':days<=0?'late':days<=lead?'soon':'later'
    return {node,due,days,status,url,host:url?new URL(url).hostname:''}
  }).sort((a,b)=>a.due-b.due || a.node.id-b.node.id)
}

export function renewalTotals(rows:ReturnType<typeof renewalRows>){
  const totals=new Map<string,number>()
  for(const {status,node} of rows){
    if(status!=='soon' || !(node.price && node.price>0) || node.billing_cycle===-1)continue
    const code=node.currency?.trim().toUpperCase()||'￥'
    totals.set(code,(totals.get(code)||0)+Math.round(node.price*100))
  }
  return Array.from(totals,([code,amount])=>code+' '+(amount/100).toFixed(2))
}

export function billingFields(n:AgentNode) {
  return {price:n.price??0,currency:n.currency||'',billing_cycle:n.billing_cycle??30,expire_at:n.expire_at||0,
    monthly_due_day:n.monthly_due_day||0,monthly_due_time:n.monthly_due_time||'',renewal_url:n.renewal_url||''}
}
export type Billing=ReturnType<typeof billingFields>
export function nextMonth(b:Billing,at:number){
 if(!b.monthly_due_day)return 0
 const now=new Date(at),[hour,min]=(b.monthly_due_time||'23:59').split(':').map(Number)
 for(const m of [now.getMonth(),now.getMonth()+1]){
   const day=Math.min(b.monthly_due_day,new Date(now.getFullYear(),m+1,0).getDate())
   const due=new Date(now.getFullYear(),m,day,hour,min).getTime()
   if(due>=Math.floor(at/60000)*60000)return due/1000
 }
 return 0
}

export const metricRanges = [
  { key: 'live', seconds: 0 },
  { key: '1h', seconds: 3600 },
  { key: '6h', seconds: 6 * 3600 },
  { key: '1d', seconds: 86400 },
  { key: '7d', seconds: 7 * 86400 },
  { key: '30d', seconds: 30 * 86400 },
]

export function dateInput(unix?:number){
  if(!unix)return ''
  const d=new Date(unix*1000)
  return Number.isFinite(d.getTime())?[d.getFullYear(),String(d.getMonth()+1).padStart(2,'0'),String(d.getDate()).padStart(2,'0')].join('-'):''
}

// The app reads "1sui-monitor:" + base64url(JSON) from the QR code or clipboard.
export const encodeBindCode = (url: string, value: string) => {
  const json = JSON.stringify({ v: 1, url, key: value })
  const bytes = new TextEncoder().encode(json)
  let binary = ''
  bytes.forEach(b => { binary += String.fromCharCode(b) })
  return '1sui-monitor:' + btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

export function decodeBindCode(code:string){
  if(!code.startsWith('1sui-monitor:') || code.length>4096)return
  try{
    const binary=atob(code.slice('1sui-monitor:'.length).replace(/-/g,'+').replace(/_/g,'/'))
    const item=JSON.parse(new TextDecoder('utf-8',{fatal:true}).decode(Uint8Array.from(binary,c=>c.charCodeAt(0))))
    if(item.v!==1||typeof item.url!=='string'||typeof item.key!=='string'||!/^[^\s\x00-\x1F]{16,256}$/.test(item.key))return
    if(!/^https?:\/\//i.test(item.url)||/[\s\\?#]/.test(item.url))return
    const u=new URL(item.url)
    if(u.username||u.password||!u.hostname)return
    if(u.protocol!=='https:' && u.protocol!=='http:')return
    u.pathname=u.pathname.replace(/\/+$/,'').replace(/\/(settings|login)$/,'').replace(/\/app$/,'')+'/'
    return {url:u.href,key:item.key as string}
  }catch{return}
}
