import { iMultiplex } from "./multiplex"
import { iTls } from "./tls"
import { Dial } from "./dial"
import { Transport } from "./transport"
import RandomUtil from "@/plugins/randomUtil"

export const CoreTypes = {
  SingBox: 'sing-box',
  Hysteria: 'hysteria2',
  Xray: 'xray',
}

export type CoreType = typeof CoreTypes[keyof typeof CoreTypes]

export const InTypes = {
  Direct: 'direct',
  Mixed: 'mixed',
  SOCKS: 'socks',
  HTTP: 'http',
  MASQUE: 'masque',
  Shadowsocks: 'shadowsocks',
  VMess: 'vmess',
  Trojan: 'trojan',
  Naive: 'naive',
  Hysteria: 'hysteria',
  ShadowTLS: 'shadowtls',
  TUIC: 'tuic',
  Hysteria2: 'hysteria2',
  VLESS: 'vless',
  AnyTls: 'anytls',
  Tun: 'tun',
  Redirect: 'redirect',
  TProxy: 'tproxy',
  DokodemoDoor: 'dokodemo-door',
  WireGuard: 'wireguard',
}

type InType = typeof InTypes[keyof typeof InTypes]

export interface Addr {
  server: string
  server_port: number
  tls?: boolean
  insecure?: boolean
  server_name?: string
  remark?: string
}

export interface Listen {
  listen: string
  listen_port: number
  tcp_fast_open?: boolean
  tcp_multi_path?: boolean
  udp_fragment?: boolean
  udp_timeout?: string
  detour?: string
  disable_tcp_keep_alive?: boolean
  tcp_keep_alive?: string
  tcp_keep_alive_interval?: string
}

interface InboundBasics extends Listen {
  id: number
  hop_ports?: number
  hop_interval_seconds?: number
  core_type: CoreType
  type: InType
  tag: string
  tls_id: number
  upload_limit?: number
  download_limit?: number
  traffic_limit?: number
  traffic_reset_day?: number
  traffic_used?: number
  ip_limit?: number
  addrs?: Addr[]
  out_json?: any
}

export interface XrayTransport {
  type: 'tcp' | 'raw' | 'ws' | 'grpc' | 'httpupgrade' | 'xhttp' | 'kcp' | 'hysteria'
  host?: string
  path?: string
  mode?: 'auto' | 'packet-up' | 'stream-up' | 'stream-one'
  service_name?: string
  authority?: string
  multi_mode?: boolean
  idle_timeout?: number
  health_check_timeout?: number
  heartbeat_period?: number
  accept_proxy_protocol?: boolean
  trusted_x_forwarded_for?: string[]
  mtu?: number
  tti?: number
  uplink_capacity?: number
  downlink_capacity?: number
  cwnd_multiplier?: number
  max_sending_window?: number
  udp_idle_timeout?: number
}

interface ShadowTLSHandShake extends Dial {
  server: string
  server_port: number
}

export interface Direct extends InboundBasics {
  network?: "udp" | "tcp"
  override_address?: string
  override_port?: number
}
export interface Mixed extends InboundBasics {}
export interface SOCKS extends InboundBasics {}
export interface HTTP extends InboundBasics {}
export interface Masque extends InboundBasics {
  masque_alpn: 'h2' | 'h3'
  masque_path: string
  masque_mtu: number
  masque_address?: string
}
export interface Shadowsocks extends InboundBasics {
  method: string
  password: string
  network?: "udp" | "tcp"
  multiplex?: iMultiplex
  managed?: boolean
}
export interface VMess extends InboundBasics {
  tls: iTls
  multiplex?: iMultiplex
  transport?: Transport
}
export interface Trojan extends InboundBasics {
  tls: iTls
  fallback?: {
    server: string
    server_port: number
  }
  multiplex?: iMultiplex
  transport?: Transport
}
export interface Naive extends InboundBasics {
  tls: iTls,
  quic_congestion_control?: "" | "bbr" | "cubic" | "reno"
}
export interface Hysteria extends InboundBasics {
  up_mbps: number
  down_mbps: number
  obfs?: string
  recv_window_conn?: number
  recv_window_client?: number
  max_conn_client?: number
  disable_mtu_discovery?: boolean
}
export interface ShadowTLS extends InboundBasics {
  version: 1|2|3
  password?: string
  handshake: ShadowTLSHandShake
  handshake_for_server_name?: {
    [server_name: string]: ShadowTLSHandShake
  }
  strict_mode?: boolean
  wildcard_sni?: string
}
export interface VLESS extends InboundBasics {
  multiplex?: iMultiplex
  transport?: Transport | XrayTransport
  tls: iTls
}

export interface AnyTls extends InboundBasics {
  padding_scheme: string[]
  tls: iTls
}
export interface TUIC extends InboundBasics {
  congestion_control: ""|"cubic"|"new_reno"|"bbr"
  auth_timeout?: string
  zero_rtt_handshake?: boolean
  heartbeat?: string
}
export interface Hysteria2 extends InboundBasics {
  bbr_profile?: 'standard' | 'conservative' | 'aggressive'
  up_mbps?: number
  down_mbps?: number
  obfs?: {
    type?: "salamander" | "gecko"
    min_packet_size?: number
    max_packet_size?: number
    password: string
  }
  ignore_client_bandwidth?: boolean
  masquerade?: string | {
    type: string
    directory?: string
    url?: string
    rewrite_host?: boolean
    status_code?: number
    headers?: Headers[]
    content?: string
  }
  brutal_debug?: boolean
}
export interface Tun extends InboundBasics {
  interface_name?: string
  address?: string[]
  mtu?: number
  endpoint_independent_nat?: boolean
  udp_timeout?: string
  stack?: string
  auto_route?: boolean
  strict_route?: boolean
  auto_redirect?: boolean
  exclude_mptcp?: boolean
  auto_redirect_iproute2_fallback_rule_index?: number
  // auto_redirect_input_mark?: string
  // auto_redirect_output_mark?: string
  // route_address?: string[]
  // route_exclude_address?: string[]
  // include_interface?: string[]
  // exclude_interface?: string[]
  // include_uid?: string[]
  // include_uid_range?: string[]
  // exclude_uid?: number[]
  // exclude_uid_range?: string[]
  // include_android_user?: number[]
  // include_package?: string[]
  // exclude_package?: string[]
}
export interface Redirect extends InboundBasics {}
export interface TProxy extends InboundBasics {
  network?: "udp" | "tcp"
}
export interface DokodemoDoor extends InboundBasics {
  network?: "tcp" | "udp" | "tcp,udp"
  address?: string
  port?: number
  follow_redirect?: boolean
  sniffing?: {
    enabled: boolean
    destOverride?: string[]
    routeOnly?: boolean
  }
}

export interface WireGuardPeer {
  public_key: string
  allowed_ips?: string[]
  endpoint?: string
  keep_alive?: number
  pre_shared_key?: string
}

export interface WireGuardInbound extends InboundBasics {
  secret_key: string
  peers: WireGuardPeer[]
  mtu?: number
  workers?: number
  domain_strategy?: string
}

// Create interfaces dynamically based on InTypes keys
type InterfaceMap = {
  direct: Direct
  mixed: Mixed
  socks: SOCKS
  masque: Masque
  http: SOCKS
  shadowsocks: Shadowsocks
  vmess: VMess
  trojan: Trojan
  naive: Naive
  hysteria: Hysteria
  shadowtls: ShadowTLS
  tuic: TUIC
  hysteria2: Hysteria2
  vless: VLESS
  anytls: AnyTls
  tun: Tun
  redirect: Redirect
  tproxy: TProxy
  'dokodemo-door': DokodemoDoor
  wireguard: WireGuardInbound
}

// Create union type from InterfaceMap
export type Inbound = InterfaceMap[keyof InterfaceMap]

// Create defaultValues object dynamically
const defaultValues: Record<InType, Inbound> = {
  direct: <Direct>{ type: InTypes.Direct },
  mixed: <Mixed>{ type: InTypes.Mixed },
  socks: <SOCKS>{ type: InTypes.SOCKS },
  masque: <Masque>{ type: InTypes.MASQUE, core_type: CoreTypes.Xray, tls_id: 0, masque_alpn: 'h3', masque_mtu: 1280, masque_path: '/.well-known/masque/ip/*/*/' },
  http: <HTTP>{ type: InTypes.HTTP, tls_id: 0 },
  shadowsocks: <Shadowsocks>{ type: InTypes.Shadowsocks, method: '2022-blake3-aes-256-gcm' },
  vmess: <VMess>{ type: InTypes.VMess, tls_id: 0, transport: {} },
  trojan: <Trojan>{ type: InTypes.Trojan, tls_id: 0, transport: {} },
  naive: <Naive>{ type: InTypes.Naive, tls_id: 0 },
  hysteria: <Hysteria>{ type: InTypes.Hysteria, up_mbps: 100, down_mbps: 100, tls_id: 0 },
  shadowtls: <ShadowTLS>{ type: InTypes.ShadowTLS, version: 3, handshake: {server_port:443}, handshake_for_server_name: {} },
  tuic: <TUIC>{ type: InTypes.TUIC, congestion_control: "cubic", tls_id: 0 },
  hysteria2: <Hysteria2>{ type: InTypes.Hysteria2, tls_id: 0 },
  vless: <VLESS>{ type: InTypes.VLESS, tls_id: 0, transport: {} },
  anytls: <AnyTls>{ type: InTypes.AnyTls, tls_id: 0, padding_scheme: [
    "stop=8",
    "0=30-30",
    "1=100-400",
    "2=400-500,c,500-1000,c,500-1000,c,500-1000,c,500-1000",
    "3=9-9,500-1000",
    "4=500-1000",
    "5=500-1000",
    "6=500-1000",
    "7=500-1000"
  ]},
  tun: <Tun>{ type: InTypes.Tun, mtu: 9000, stack: 'system', udp_timeout: '5m', auto_route: false },
  redirect: <Redirect>{ type: InTypes.Redirect },
  tproxy: <TProxy>{ type: InTypes.TProxy },
  'dokodemo-door': <DokodemoDoor>{
    type: InTypes.DokodemoDoor,
    network: 'tcp,udp',
    follow_redirect: true,
    sniffing: { enabled: true, destOverride: ['http', 'tls', 'quic'], routeOnly: true },
  },
  wireguard: <WireGuardInbound>{
    type: InTypes.WireGuard,
    secret_key: '',
    peers: [{ public_key: '', allowed_ips: ['0.0.0.0/0', '::/0'] }],
    mtu: 1420,
  },
}

export function createInbound<T extends Inbound>(type: InType,json?: Partial<T>, host = location.hostname): Inbound {
  // A new editor must never inherit another draft's peers, handshake or transport.
  const defaultObject: Inbound = { ...structuredClone(defaultValues[type] ?? {}), ...(json ?? {}) }
  defaultObject.core_type = defaultObject.core_type || CoreTypes.SingBox
  defaultObject.upload_limit = Number(defaultObject.upload_limit || 0)
  defaultObject.download_limit = Number(defaultObject.download_limit || 0)
  defaultObject.traffic_limit = Number(defaultObject.traffic_limit || 0)
  defaultObject.traffic_reset_day = Number(defaultObject.traffic_reset_day || 1)
  defaultObject.ip_limit = Number(defaultObject.ip_limit || 0)
  if (defaultObject.core_type == CoreTypes.Xray && [InTypes.VLESS, InTypes.VMess, InTypes.Trojan, InTypes.Hysteria2].includes(type)) {
    const inbound = <any>defaultObject
    if (!inbound.transport || Object.keys(inbound.transport).length == 0) {
      if (type == InTypes.VLESS) inbound.transport = { type: 'xhttp', path: '/xhttp', mode: 'auto' }
      else if (type == InTypes.Hysteria2) inbound.transport = { type: 'hysteria', udp_idle_timeout: 60 }
      else inbound.transport = { type: 'ws', path: '/', host }
    }
  }
  if (type == InTypes.Shadowsocks && !(<Shadowsocks>defaultObject).password) {
    const method = (<Shadowsocks>defaultObject).method
    if (method == "2022-blake3-aes-128-gcm") {
      (<Shadowsocks>defaultObject).password = RandomUtil.randomShadowsocksPassword(16)
    } else if (method?.startsWith("2022")) {
      (<Shadowsocks>defaultObject).password = RandomUtil.randomShadowsocksPassword(32)
    }
  }
  return defaultObject
}
