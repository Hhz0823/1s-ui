import { watch } from 'vue'
import catalog from '../../../backend/service/quick_add_protocols.json' with { type: 'json' }

// Derive both selectors from the same catalog the backend validates.
const coreNames = { 'sing-box': 'sing-box', xray: 'Xray-core', hysteria2: 'Hysteria 2' }
const catalogEntries = Object.entries(catalog) as [keyof typeof catalog, string[]][]
const labels = [...new Set([...catalog['sing-box'], ...catalog.xray])]
export const quickProtocols = labels.map(title => ({
  title, value: title.toLowerCase(),
  cores: catalogEntries.filter(([, supported]) => supported.includes(title))
    .map(([value]) => ({ title: coreNames[value], value })),
}))
export const manualProtocols = Object.entries({
  hysteria:'Hysteria', shadowtls:'ShadowTLS', tun:'TUN', redirect:'Redirect', tproxy:'TProxy', wireguard:'WireGuard',
}).map(([value,title])=>({value,title,core:value==='wireguard'?'xray':'sing-box'}))

export const configurableProtocols = quickProtocols.filter(item => item.cores.length > 1)
export const coreSetting = (protocol: string) => 'nodeCore.' + protocol
export const factoryCore = (protocol: string) => protocol === 'hysteria2' ? 'hysteria2' : 'sing-box'
export const fullCores = Object.keys(coreNames)
export const coreLabel = (core: string) => coreNames[core as keyof typeof coreNames] ?? core

// No credentials are reused between newly opened dialogs.
export function hyDraft(password: string): Record<string,any> {
  return {obfs:{type:'salamander',password}}
}

export function hyPayload(hy: Record<string,any>) {
  return {obfs:hy.obfs ?? {type:'none'}, hop_ports:hy.hop_ports, hop_interval_seconds:hy.hop_interval_seconds}
}

export type QuickAddCreatedItem = {
  id: number
  tag: string
  port: number
  client_id?: number
  client_name?: string
  link?: string
}

export type QuickAddResponse = {
  revision?: number
  created?: QuickAddCreatedItem[]
  remaining?: number
  failed_port?: number
  partial_error?: string
}

export function quickAddPartialInfo(result: QuickAddResponse | null | undefined, requestedCount: number, requestedPort: number) {
  const created = Array.isArray(result?.created) ? result!.created : []
  const reportedRemaining = Math.floor(Number(result?.remaining) || 0)
  const partialError = String(result?.partial_error || '').trim()
  const remaining = reportedRemaining > 0
    ? reportedRemaining
    : Math.max(0, requestedCount - created.length)
  const isPartial = remaining > 0 && (Boolean(partialError) || reportedRemaining > 0 || Array.isArray(result?.created))
  const reportedFailedPort = Math.floor(Number(result?.failed_port) || 0)
  let retryPort = requestedPort
  if (reportedFailedPort >= 1 && reportedFailedPort <= 65535) {
    retryPort = reportedFailedPort
  } else if (created.length > 0) {
    const maxPort = Math.max(...created.map(item => Math.floor(Number(item.port) || 0)))
    if (maxPort >= 1 && maxPort <= 65535) {
      retryPort = maxPort >= 65535 ? 1 : maxPort + 1
    }
  }
  return { created, remaining, partialError, isPartial, retryPort }
}

export function compatibleCores(protocol: string, available: string[] = fullCores) {
  return quickProtocols.find(item => item.value === protocol)?.cores.filter(c => available.includes(c.value)) ?? []
}

export function preferredCore(protocol: string, saved: Record<string, string>, available: string[] = fullCores) {
  const preferred = saved[protocol] || factoryCore(protocol)
  const supported = compatibleCores(protocol, available)
  return supported.find(c => c.value === preferred)?.value ?? supported[0]?.value
}

export function useQuickAddDraft(form: () => {
  core_type: string, protocol: string, vless: { variant: string }, advanced: Record<string, unknown>
}) {
  const drafts = new Map<string, Record<string, unknown>>()
  watch(() => {
    const { core_type, protocol, vless } = form()
    return [core_type, protocol, protocol === 'vless' ? vless.variant : ''].join('/')
  }, (key, previous) => {
    drafts.set(previous, form().advanced)
    form().advanced = drafts.get(key) ?? {}
  })
  return () => { drafts.clear(); form().advanced = {} }
}

// Convert the existing draft, never rebuild a live node from new-node defaults.
export function switchInboundCore(input:Record<string,any>, target:string) {
  const result = JSON.parse(JSON.stringify(input)) as Record<string,any>
  const blocked = new Set<string>()
  const type = result.type
  if (!compatibleCores(type).some(c=>c.value===target)) blocked.add(type)
  if (target!=='sing-box') {
    for (const k of ['upload_limit','download_limit','traffic_limit','ip_limit']) if (result[k]>0) blocked.add(k)
    if (result.multiplex?.enabled) blocked.add('multiplex')
    else delete result.multiplex
  }
  if (target!=='xray') {
    for (const key of ['cdn','decryption','encryption','settings','streamSettings','sniffing','fallbacks']) {
      const value=result[key]
      if (value && value!=='none' && Object.keys(value).length) blocked.add(key)
      else delete result[key]
    }
    if (result.tls_id && ['mixed','socks'].includes(type)) blocked.add('TLS')
    if (['mixed','socks'].includes(type) && result.udp===false) blocked.add('udp')
    if (['mixed','socks'].includes(type)) delete result.udp
    if (type==='shadowsocks' && result.network==='tcp,udp') delete result.network
    for (const key of ['allow_transparent','disableInsecureEncryption']) {
      if (result[key]) blocked.add(key)
      else delete result[key]
    }
  }
  const tr=result.transport??{}
  if (['vless','vmess','trojan'].includes(type)) {
    const kind=tr.type||'tcp'
    if (['tcp','raw'].includes(kind)){
      if(tr.accept_proxy_protocol) blocked.add('accept_proxy_protocol')
      result.transport=target==='xray'?{type:'tcp'}:{}
    } else if (kind==='ws'||kind==='httpupgrade'){
      const header=tr.headers?.Host??tr.headers?.host
      const host=tr.host??(Array.isArray(header)?header[0]:header)
      if(target==='xray'){
        if(tr.max_early_data || (tr.early_data_header_name && tr.early_data_header_name!=='Sec-WebSocket-Protocol') || (Array.isArray(header)&&header.length>1) || Object.keys(tr.headers??{}).some(k=>k.toLowerCase()!=='host')) blocked.add('headers')
        delete tr.max_early_data
        delete tr.early_data_header_name
        if (host) tr.host=host
        delete tr.headers
      } else {
        if(kind==='ws'){
          if(host) tr.headers={Host:host}
          delete tr.host
        }
        for (const key of ['heartbeat_period','accept_proxy_protocol','trusted_x_forwarded_for']){
          if(tr[key] && tr[key]?.length!==0) blocked.add(key)
          else delete tr[key]
        }
      }
    } else if (kind==='grpc'){
      if (target==='xray') {
        if(tr.permit_without_stream || tr.ping_timeout) blocked.add('gRPC')
        if (tr.idle_timeout && !/^\d+s$/.test(tr.idle_timeout)) blocked.add('idle_timeout')
        if (tr.idle_timeout) tr.idle_timeout=parseInt(tr.idle_timeout)
        delete tr.permit_without_stream
        delete tr.ping_timeout
      } else {
        if (typeof tr.idle_timeout==='number') tr.idle_timeout=tr.idle_timeout>0?tr.idle_timeout+'s':undefined
        for(const key of ['multi_mode','authority','trusted_x_forwarded_for','health_check_timeout']){
          if(tr[key] && tr[key]?.length!==0) blocked.add(key)
          else delete tr[key]
        }
      }
    } else blocked.add(kind)
  } else if (type==='hysteria2'){
    if(target==='xray') result.transport={type:'hysteria',udp_idle_timeout:60}
    else delete result.transport
  } else if (tr.type && target!=='xray') blocked.add(tr.type)
  result.core_type=target
  return {result,blocked:[...blocked]}
}

export const protocolCores = (available:string[],missing:string[],protocol:string) =>
  available.filter(core=>core!=='xray'||!missing.includes(protocol))
