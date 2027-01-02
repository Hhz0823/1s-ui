import { watch } from 'vue'
import { normalizeNaiveServer, parseNaiveExtraHeaders, type NaiveQuickAddOptions } from '../types/naive.ts'
import { cloudflareHttpsPorts, normalizeCdnDomain, normalizeRealityServer, vlessCdnVariants, vlessVariantIsReality, type VlessQuickAddOptions } from '../types/vless.ts'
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

const invalidName=(value:string)=>[...value.trim()].length>100||/[\x00-\x1f\x7f-\x9f]/.test(value)

export function quickInputError(port:number,count:number,tag:string) {
  if(!Number.isInteger(port)||port<1||port>65535)return 'networkCenter.checkPort'
  if(!Number.isInteger(count)||count<1||count>100)return 'networkCenter.checkCount'
  if(invalidName(tag))return 'networkCenter.checkName'
  return ''
}

// A draft for a different protocol or an inactive variant must not affect a save.
export function quickVlessOptions(data:VlessQuickAddOptions,cdnSupported:boolean,port:number,count:number) {
  const options:Record<string,unknown>={vless_variant:data.variant}
  if(vlessVariantIsReality(data.variant)){
    try{options.reality_server=normalizeRealityServer(data.reality_server)}
    catch{return {error:'quickAdd.invalidRealityServer'}}
  }
  if(cdnSupported && data.cdn_enabled && vlessCdnVariants.includes(data.variant)){
    try{options.cdn_domain=normalizeCdnDomain(data.cdn_domain)}
    catch{return {error:'quickAdd.invalidCdnDomain'}}
    if(data.cdn_port && (data.cdn_port===port || count!==1 || !cloudflareHttpsPorts.includes(data.cdn_port)))return {error:'networkCenter.cdnPortConflict'}
    if(count>cloudflareHttpsPorts.length)return {error:'networkCenter.cdnBatchLimit'}
    options.cdn_port=data.cdn_port
  }
  return {options}
}

export function quickNaiveOptions(data:NaiveQuickAddOptions,host:string) {
  let server:string
  try{server=normalizeNaiveServer(data.server||host)}
  catch{return {error:'types.naive.invalidOptions',basic:true}}
  if(!data.username.trim() || !data.password)return {error:'types.naive.identityRequired'}
  if(invalidName(data.username))return {error:'networkCenter.checkName'}
  const concurrency=data.mode==='https'?Number(data.insecure_concurrency):0
  if(!Number.isInteger(concurrency)||concurrency<0||concurrency>4)return {error:'networkCenter.naiveConcurrencyRange'}
  try{
    return {options:{
      password:data.password,naive_username:data.username.trim(),naive_server:server,
      naive_mode:data.mode,naive_tls_id:Number(data.tls_id)||0,
      naive_extra_headers:parseNaiveExtraHeaders(data.extra_headers_text),naive_udp_over_tcp:data.udp_over_tcp,
      naive_insecure_concurrency:concurrency,naive_quic_congestion_control:data.quic_congestion_control,
    }}
  }catch{return {error:'types.naive.invalidOptions'}}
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
      retryPort = maxPort >= 65535 ? 1024 : maxPort + 1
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
  core_type: string, protocol: string, vless: { variant: string }, naive?: { mode: string }, advanced: Record<string, unknown>
}) {
  const drafts = new Map<string, Record<string, unknown>>()
  watch(() => {
    const { core_type, protocol, vless, naive } = form()
    return [core_type, protocol, protocol === 'vless' ? vless.variant : protocol === 'naive' ? naive?.mode : ''].join('/')
  }, (key, previous) => {
    drafts.set(previous, form().advanced)
    form().advanced = drafts.get(key) ?? {}
  })
  return () => { drafts.clear(); form().advanced = {} }
}

export const xrayShadowsocksMethod=(method:string)=>!['none','aes-192-gcm','2022-blake3-chacha20-poly1305'].includes(method)

// Xray expects an integer second count. Never round an imported duration.
function wholeSeconds(value:unknown){
  if(typeof value!=='string' || !/^(?:\d+[smhd])+$/.test(value))return
  const units:Record<string,number>={s:1,m:60,h:3600,d:86400}
  let seconds=0
  for(const [,amount,unit] of value.matchAll(/(\d+)([smhd])/g))seconds+=Number(amount)*units[unit]
  if(seconds<=2147483647)return seconds
}

// Convert only values representable by both listeners. An Xray queue length
// or a fractional second must not become a boolean or a rounded timeout.
function convertListener(node:Record<string,any>,target:string,blocked:Set<string>){
  if(!['xray','sing-box'].includes(target))return
  const toXray=target==='xray'
  const stream=node.streamSettings??{},sock=stream.sockopt??{}
  if(typeof stream!=='object'||Array.isArray(stream)||typeof sock!=='object'||Array.isArray(sock)){
    blocked.add('streamSettings')
    return
  }
  for(const [sing,xray] of [['tcp_fast_open','tcpFastOpen'],['tcp_multi_path','tcpMptcp'],
    ['tcp_keep_alive','tcpKeepAliveIdle'],['tcp_keep_alive_interval','tcpKeepAliveInterval']]){
    const source=toXray?node:sock, dest=toXray?sock:node
    const from=toXray?sing:xray,to=toXray?xray:sing
    if(!Object.hasOwn(source,from))continue
    let v=source[from]
    if(sing.startsWith('tcp_keep_alive')){
      if(toXray)v=wholeSeconds(v)
      if(!Number.isSafeInteger(v)||v<1||v>2147483647)continue
      if(!toXray)v=v+'s'
    }else if(typeof v!=='boolean')continue
    if(Object.hasOwn(dest,to)&&dest[to]!==v){blocked.add(sing);continue}
    dest[to]=v
    delete source[from]
  }
  if(Object.keys(sock).length)stream.sockopt=sock
  else delete stream.sockopt
  if(Object.keys(stream).length)node.streamSettings=stream
  else delete node.streamSettings
}

// Convert the existing draft, never rebuild a live node from new-node defaults.
export function switchInboundCore(input:Record<string,any>, target:string) {
  const result = JSON.parse(JSON.stringify(input)) as Record<string,any>
  const blocked = new Set<string>()
  const type = result.type
  if (!compatibleCores(type).some(c=>c.value===target)) blocked.add(type)
  if(target==='xray' && type==='shadowsocks' && !xrayShadowsocksMethod(result.method))blocked.add('method')
  if(target==='hysteria2' && result.masquerade && result.masquerade.type!=='proxy')blocked.add('masquerade')
  convertListener(result,target,blocked)
  if (target!=='sing-box') {
    // These are sing-box listener options. Xray silently ignores them at the root.
    for (const key of ['bind_interface','reuse_addr','detour','set_system_proxy','domain_resolver','tcp_fast_open','tcp_multi_path',
      'tcp_keep_alive','disable_tcp_keep_alive','tcp_keep_alive_interval','udp_timeout','udp_fragment','managed','routing_mark','netns',
      'initial_packet_size','max_concurrent_streams','idle_timeout','keep_alive_period','disable_path_mtu_discovery',
      'stream_receive_window','connection_receive_window','fallback_for_alpn','brutal_debug','realm']) {
      if (result[key]!=null && result[key]!=='' && result[key]!==false && result[key]!==0) blocked.add(key)
      else delete result[key]
    }
    if (target==='xray' && type==='hysteria2') {
      for(const key of ['up_mbps','down_mbps','bbr_profile','ignore_client_bandwidth']) {
        if(result[key])blocked.add(key)
        else delete result[key]
      }
    }
    for (const k of ['upload_limit','download_limit','traffic_limit','ip_limit']) if (result[k]>0) blocked.add(k)
    if (result.multiplex?.enabled || result.multiplex?.padding || result.multiplex?.brutal) blocked.add('multiplex')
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
        if(tr.idle_timeout){
          const seconds=wholeSeconds(tr.idle_timeout)
          if(seconds===undefined)blocked.add('idle_timeout')
          else tr.idle_timeout=seconds
        }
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
    if(target!=='xray'){
      if((result.udp_idle_timeout??tr.udp_idle_timeout??60)!==60)blocked.add('udp_idle_timeout')
      else delete result.udp_idle_timeout
    }
    if(target==='xray') result.transport={type:'hysteria',udp_idle_timeout:60}
    else delete result.transport
  } else if (tr.type && target!=='xray') blocked.add(tr.type)
  result.core_type=target
  return {result,blocked:[...blocked]}
}

export const protocolCores = (available:string[],missing:string[],protocol:string) =>
  available.filter(core=>core!=='xray'||!missing.includes(protocol))
