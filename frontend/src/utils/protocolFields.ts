import { validIP } from './routing.ts'

// Native core option names. Omitting an override lets the core choose its default.
export type Scope = 'listen' | 'inbound' | 'outbound' | 'endpoint' | 'quick' | 'client' | 'native'
type Kind = 'text' | 'password' | 'integer' | 'switch' | 'choice' | 'multi' | 'list' | 'duration'
export interface Field { path: string; en: string; zh: string; kind: Kind; choices?: string[]; min?: number; max?: number; hint?: string }
const text = (path:string,en:string,zh:string,hint?:string):Field=>({path,en,zh,hint,kind:'text'})
const num = (path:string,en:string,zh:string,min=0,max=2147483647):Field=>({path,en,zh,min,max,kind:'integer'})
const flag = (path:string,en:string,zh:string):Field=>({path,en,zh,kind:'switch'})
const choice = (path:string,en:string,zh:string,...choices:string[]):Field=>({path,en,zh,choices,kind:'choice'})
const duration = (path:string,en:string,zh:string,hint='30s'):Field=>({path,en,zh,hint,kind:'duration'})
const list = (path:string,en:string,zh:string):Field=>({path,en,zh,kind:'list'})
const network=choice('network','Network','网络类型','tcp','udp')
const mux=flag('multiplex.enabled','Multiplex connections','连接多路复用')
const tfo=flag('tcp_fast_open','TCP Fast Open','TCP 快速打开')
const udpTime=duration('udp_timeout','UDP timeout','UDP 会话超时')
const bandwidth=[num('up_mbps','Upload (Mbps)','上行带宽（Mbps）'),num('down_mbps','Download (Mbps)','下行带宽（Mbps）')]
const bbr=choice('bbr_profile','BBR profile','BBR 拥塞配置','standard','conservative','aggressive')
const cc=choice('congestion_control','Congestion control','拥塞控制','cubic','new_reno','bbr')
const zeroRTT=flag('zero_rtt_handshake','0-RTT handshake','0-RTT 握手')
const mtu=num('mtu','MTU (bytes)','MTU（字节）',1,65535)
const timeout=duration('connect_timeout','Connect timeout','连接超时')
const systemProxy=flag('set_system_proxy','Set system proxy','设置系统代理')
const singQuic=[
  duration('idle_timeout','QUIC idle timeout','QUIC 空闲超时'),duration('keep_alive_period','QUIC keepalive','QUIC 保活间隔'),
  num('initial_packet_size','Initial packet size (bytes)','初始包大小（字节）',1200,1452),
  flag('disable_path_mtu_discovery','Disable path MTU discovery','禁用路径 MTU 探测'),
  num('max_concurrent_streams','Concurrent streams','最大并发流数',1),
  num('stream_receive_window','Stream receive window (bytes)','单流接收窗口（字节）',16384),
  num('connection_receive_window','Connection receive window (bytes)','连接接收窗口（字节）',16384),
]
const bind=text('bind_interface','Listen interface','监听网卡','eth0')
const reuse=flag('reuse_addr','Reuse address','允许复用监听地址')
const keepAlive=duration('tcp_keep_alive','TCP keepalive idle','TCP 空闲保活时间','5m')
const udpFragment=flag('udp_fragment','Allow UDP fragmentation','允许 UDP 分片')
const tcpOptions=[flag('tcp_multi_path','Multipath TCP','多路径 TCP'),flag('disable_tcp_keep_alive','Disable TCP keepalive','关闭 TCP 保活'),keepAlive,duration('tcp_keep_alive_interval','TCP keepalive interval','TCP 保活间隔','75s')]
const multiplex=[mux,flag('multiplex.padding','Multiplex padding','多路复用填充'),flag('multiplex.brutal.enabled','Enable TCP Brutal','启用 TCP Brutal'),
  ...bandwidth.map(f=>({...f,path:'multiplex.brutal.'+f.path,min:1}))]
const natChoices=['endpoint_independent','address_dependent','address_and_port_dependent']
const udpNat=[udpTime,choice('udp_mapping','UDP mapping','UDP 映射方式',...natChoices),choice('udp_filtering','UDP filtering','UDP 过滤方式',...natChoices),
  num('udp_nat_max','UDP NAT table size','UDP NAT 最大条目数')]
const fallback=[text('fallback.server','Fallback host','回落主机','127.0.0.1'),num('fallback.server_port','Fallback port','回落端口',1,65535)]
const hy2=[...bandwidth,bbr,flag('ignore_client_bandwidth','Ignore client bandwidth','忽略客户端带宽声明')]
const inbound:Record<string,Field[]>={
  mixed:[systemProxy,udpTime,tfo,keepAlive],
  socks:[udpTime,tfo,keepAlive],
  http:[systemProxy,tfo,keepAlive],
  direct:[network,text('override_address','Destination override','覆盖目标地址'),num('override_port','Destination port','覆盖目标端口',1,65535),udpTime,tfo],
  shadowsocks:[network,udpTime,...multiplex],
  vmess:[...multiplex,tfo],
  vless:[...multiplex,tfo,keepAlive],
  trojan:[...fallback,...multiplex,tfo],
  naive:[choice('network','Naive transport','Naive 传输网络','tcp','udp'),choice('quic_congestion_control','QUIC congestion control','QUIC 拥塞控制','bbr','cubic','reno'),tfo,keepAlive,udpFragment],
  hysteria:[...bandwidth.map(f=>({...f,min:1})),{...text('obfs','Obfuscation password','混淆密码'),kind:'password'},udpTime,...singQuic],
  shadowtls:[flag('strict_mode','Strict handshake','严格握手模式'),tfo,keepAlive],
  tuic:[cc,duration('auth_timeout','Authentication timeout','认证超时'),duration('heartbeat','Heartbeat interval','心跳间隔'),zeroRTT,udpTime,...singQuic],
  hysteria2:[...hy2,udpTime,...singQuic],
  anytls:[list('padding_scheme','Padding rules (one per line)','填充规则（每行一条）'),tfo,keepAlive],
  tun:[text('interface_name','Interface name','虚拟网卡名称','tun0'),mtu,list('address','Interface addresses (CIDR per line)','网卡地址（每行一个 CIDR）'),
    choice('stack','Network stack','网络栈','system','gvisor','mixed'),choice('dns_mode','DNS mode','DNS 模式','disabled','native','hijack'),
    flag('auto_route','Auto route','自动路由'),flag('strict_route','Strict routing','严格路由'),flag('auto_redirect','Auto redirect','自动重定向'),
    flag('exclude_mptcp','Exclude MPTCP','排除多路径 TCP'),num('auto_redirect_iproute2_fallback_rule_index','Fallback rule priority','后备路由规则优先级'),
    ...udpNat],
  redirect:[bind,reuse,tfo,...tcpOptions],
  tproxy:[network,bind,...udpNat,tfo],
}
const sniff=flag('sniffing.enabled','Protocol sniffing','协议识别')
const sniffFields:Field[]=[sniff,{...choice('sniffing.destOverride','Destination protocols','识别目标协议','http','tls','quic','fakedns'),kind:'multi'},
  flag('sniffing.routeOnly','Use only for routing','识别结果仅用于路由')]
const tcpInterval=num('streamSettings.sockopt.tcpKeepAliveInterval','TCP keepalive interval (s)','TCP 保活间隔（秒）',1)
const xrayTfo=flag('streamSettings.sockopt.tcpFastOpen','TCP Fast Open','TCP 快速打开')
const xrayTCP=[xrayTfo,flag('streamSettings.sockopt.tcpMptcp','Multipath TCP','多路径 TCP'),
  num('streamSettings.sockopt.tcpKeepAliveIdle','TCP keepalive idle (s)','TCP 空闲保活（秒）',1),tcpInterval]
const userLevel=num('settings.userLevel','User policy level','用户策略等级',0,4294967295)
const socksUdp=[flag('udp','UDP forwarding','UDP 转发'),text('settings.ip','UDP reply address','UDP 应答地址','127.0.0.1'),userLevel]
const xrayNetwork=choice('network','Network','网络类型','tcp','udp','tcp,udp')
const quicPath='streamSettings.finalmask.quicParams.'
const xrayQuic=[
  choice(quicPath+'congestion','QUIC congestion control','QUIC 拥塞控制','bbr','reno','brutal'),
  {...bbr,path:quicPath+'bbrProfile'},
  num(quicPath+'maxIdleTimeout','Max idle timeout (s)','最大空闲时间（秒）',4,120),
  num(quicPath+'keepAlivePeriod','Keepalive (s)','保活时间（秒）',2,60),
  num(quicPath+'maxIncomingStreams','Concurrent streams','最大并发流数',8),
  flag(quicPath+'disablePathMTUDiscovery','Disable path MTU discovery','禁用路径 MTU 探测'),
]
const wsHeartbeat=num('transport.heartbeat_period','WebSocket heartbeat (s)','WebSocket 心跳间隔（秒）',0,4294967295)
const grpcTimers=[num('transport.idle_timeout','gRPC idle timeout (s)','gRPC 空闲超时（秒）'),num('transport.health_check_timeout','Health check timeout (s)','健康检查超时（秒）')]
const kcpFields=[
  num('transport.mtu','MTU (bytes)','MTU（字节）',21),num('transport.tti','Transmission interval (ms)','传输间隔（毫秒）',10,1000),
  num('transport.uplink_capacity','Uplink (MB/s)','上行容量（MB/s）',1),num('transport.downlink_capacity','Downlink (MB/s)','下行容量（MB/s）',1),
  num('transport.cwnd_multiplier','Congestion window multiplier','拥塞窗口倍数',1),num('transport.max_sending_window','Send window (bytes)','最大发送窗口（字节）',21),
]
const xray:Record<string,Field[]>={
  mixed:[...socksUdp,xrayTfo,...sniffFields],socks:[...socksUdp,...sniffFields],
  http:[flag('allow_transparent','Transparent HTTP proxy','透明 HTTP 代理'),userLevel,xrayTfo,...sniffFields],
  vmess:[num('settings.default.level','Default VMess level','VMess 默认等级',0,255),tcpInterval,xrayTfo,...sniffFields],
  vless:[tcpInterval,xrayTfo,...sniffFields],
  trojan:[...fallback,tcpInterval,...sniffFields],
  shadowsocks:[xrayNetwork,xrayTfo,...sniffFields],
  masque:[choice('masque_alpn','HTTP version (ALPN)','HTTP 版本（ALPN）','h3','h2'),
    text('masque_path','CONNECT-IP path','CONNECT-IP 路径','/.well-known/masque/ip/*/*/'),
    text('masque_address','Tunnel IP prefix','隧道 IP 前缀','10.207.91.1/24'),
    num('masque_mtu','Tunnel MTU','隧道 MTU',1280,65535)],
  hysteria2:[num('udp_idle_timeout','UDP idle timeout (s)','UDP 空闲超时（秒）',2,600),...xrayQuic,...sniffFields],
  'dokodemo-door':[xrayNetwork,flag('follow_redirect','Follow redirected destination','跟随重定向目标'),text('address','Forward address','转发地址'),num('port','Forward port','转发端口',1,65535),userLevel,...sniffFields],
  wireguard:[mtu,list('settings.address','Tunnel addresses (one per line)','隧道地址（每行一个）')],
}
const outbound:Record<string,Field[]>={
  tsubasa:[{path:'link',kind:'password',en:'Tsubasa share link',zh:'Tsubasa 分享链接',hint:'tsubasa://…'}],
  xray:[network,flag('config.mux.enabled','Multiplexing','多路复用'),num('config.streamSettings.sockopt.tcpKeepAliveIdle','TCP keep-alive idle (s)','TCP 空闲保活（秒）',0)],
  direct:[timeout,tfo], socks:[choice('version','SOCKS version','SOCKS 版本','4','4a','5'),network],
  http:[text('path','Request path','请求路径'),timeout],shadowsocks:[network,mux],
  vmess:[choice('security','Encryption','加密方式','auto','aes-128-gcm','chacha20-poly1305','none','zero'),flag('global_padding','Global padding','全局填充')],
  vless:[choice('packet_encoding','Packet encoding','数据包编码','xudp','packetaddr'),network],
  trojan:[mux,network],naive:[num('insecure_concurrency','Connection concurrency','并发连接数',1),flag('udp_over_tcp','UDP over TCP','通过 TCP 转发 UDP')],
  hysteria:[...bandwidth,flag('disable_mtu_discovery','Disable MTU discovery','禁用 MTU 探测')],shadowtls:[num('version','ShadowTLS version','ShadowTLS 版本',1,3),timeout],
  tuic:[cc,choice('udp_relay_mode','UDP relay mode','UDP 中继模式','native','quic'),zeroRTT],
  hysteria2:[...bandwidth,bbr],anytls:[duration('idle_session_timeout','Idle session timeout','空闲会话超时'),num('min_idle_session','Minimum idle sessions','最少空闲会话')],
  tor:[text('data_directory','Tor data directory','Tor 数据目录'),timeout],
  ssh:[text('user','SSH user','SSH 用户'),text('client_version','Client version string','客户端版本标识')],
  selector:[text('default','Default outbound tag','默认出站标签'),flag('interrupt_exist_connections','Interrupt existing connections','切换时中断已有连接')],
  urltest:[text('url','Test URL','测速 URL'),duration('interval','Test interval','测速间隔','3m'),num('tolerance','Tolerance (ms)','延迟容差（毫秒）',0,65535)],
}
// The native editor only patches scalar paths supported by this Xray build.
// Older servers/vnext arrays remain editable as one original JSON object.
export const nativeProtocols:Record<string,string>={
  socks:'SOCKS5',http:'HTTP',vless:'VLESS',vmess:'VMess',trojan:'Trojan',shadowsocks:'Shadowsocks',
  hysteria:'Hysteria 2',masque:'MASQUE',wireguard:'WireGuard',
}
export function newNativeExit(protocol:string):Record<string,any> {
  if(!Object.hasOwn(nativeProtocols,protocol))throw Error('protocol')
  if(protocol==='wireguard')return {protocol,settings:{secretKey:'',peers:[{publicKey:'',endpoint:''}]}}
  const settings:Record<string,unknown>={port:protocol==='socks'?1080:protocol==='http'?8080:443}
  if(protocol==='socks'||protocol==='http')return {protocol,settings}
  if(protocol==='shadowsocks')return {protocol,settings:{port:8388,method:'aes-256-gcm'}}
  const streamSettings:Record<string,unknown>={security:'tls'}
  if(protocol==='vless')settings.encryption='none'
  if(protocol==='vmess')settings.security='auto'
  if(protocol==='hysteria' || protocol==='masque'){
    streamSettings.network=protocol
    streamSettings.tlsSettings={alpn:['h3']}
    if(protocol==='hysteria'){
      settings.version=2
      streamSettings.hysteriaSettings={version:2}
    }
  }
  return {protocol,settings,streamSettings}
}

export function nativeForm(config:Record<string,any>|undefined):string {
  if(!config || !Object.hasOwn(nativeProtocols,config.protocol))return ''
  const s=config.settings
  if(!s || typeof s!=='object' || Array.isArray(s))return ''
  if(s.servers || s.vnext || config.streamSettings?.masqueSettings?.warp)return ''
  if(config.protocol==='wireguard' && (!Array.isArray(s.peers) || s.peers.some((p:any)=>!p || typeof p!=='object' || Array.isArray(p))))return ''
  return config.protocol
}
const nativeAddress=text('settings.address','Server address','服务器地址')
const nativePort=num('settings.port','Server port','服务器端口',1,65535)
const secret=(path:string,label='Password',zh='密码'):Field=>({path,kind:'password',en:label,zh})
function nativeFields(protocol:string,security:string) {
  if(protocol==='wireguard')return [list('settings.address','Tunnel addresses (CIDR per line)','隧道地址（每行一个 CIDR）')]
  const fields=[nativeAddress,nativePort]
  if(['socks','http','masque'].includes(protocol)){
    const prefix=protocol==='masque'?'streamSettings.masqueSettings.':'settings.'
    fields.push(text(prefix+'user','Username','用户名'),secret(prefix+'pass'))
  }
  if(protocol==='vless'||protocol==='vmess')fields.push(secret('settings.id','UUID','UUID'))
  if(protocol==='shadowsocks')fields.push(choice('settings.method','Cipher','加密方式','aes-128-gcm','aes-256-gcm','chacha20-ietf-poly1305','2022-blake3-aes-128-gcm','2022-blake3-aes-256-gcm'))
  if(protocol==='trojan'||protocol==='shadowsocks')fields.push(secret('settings.password'))
  if(protocol==='hysteria')fields.push(secret('streamSettings.hysteriaSettings.auth'))
  if(security==='tls'||security==='reality')fields.push(text('streamSettings.'+security+'Settings.serverName','SNI','SNI'))
  return fields
}

export function nativeProblem(c:Record<string,any>):string {
  const protocol=nativeForm(c),s=c?.settings
  if(!protocol)return ''
  if(protocol==='wireguard')return inboundProblem(protocol,s)
  if(typeof s.address!=='string'||!s.address.trim())return 'needHost'
  if(!Number.isInteger(s.port)||s.port<1||s.port>65535)return 'checkPort'
  if((protocol==='vmess'||protocol==='vless')&&!s.id?.trim?.())return 'needId'
  if((protocol==='trojan'||protocol==='shadowsocks')&&!s.password || protocol==='hysteria'&&!c.streamSettings?.hysteriaSettings?.auth)return 'needPassword'
  if(protocol==='shadowsocks' && !s.method)return 'needMethod'
  const account=protocol==='masque'?c.streamSettings?.masqueSettings:s
  if(['http','socks','masque'].includes(protocol) && !!account?.user!==!!account?.pass)return 'authPair'
  return ''
}

const wg=[mtu,num('workers','Worker threads','工作线程',1),udpTime]
const endpoint:Record<string,Field[]>={wireguard:wg,warp:wg,tailscale:[text('hostname','Hostname','主机名'),flag('accept_routes','Accept routes','接受路由'),flag('ephemeral','Ephemeral device','临时设备')]}
export function protocolFields(scope:Scope, protocol:string, isXray=false, officialHy=false, variant=''):Field[] {
  if(scope==='native')return nativeFields(protocol,variant)
  if(scope==='outbound' && protocol==='xray'){
    const fields=outbound.xray
    switch(variant){
      case 'http':return fields.filter(f=>f.path!=='network')
      case 'hysteria':return [num('config.streamSettings.hysteriaSettings.udpIdleTimeout','UDP idle timeout (s)','UDP 空闲超时（秒）',2,600),network]
      case 'masque':return [text('config.streamSettings.masqueSettings.host','Host','主机名'),text('config.streamSettings.masqueSettings.path','Path','路径'),network]
      case 'wireguard':return [num('config.settings.mtu','MTU','MTU',1,65535),network]
    }
    return fields
  }
  if (scope==='listen') {
    if(protocol==='stun')return [bind,reuse,udpFragment,udpTime]
    if(protocol==='service')return [bind,reuse,tfo,...tcpOptions,udpFragment,udpTime]
    if (isXray)return xrayTCP.filter(f=>!xray[protocol]?.includes(f))
    if (officialHy || protocol==='tun') return []
    const primary=inbound[protocol]??[]
    const tcp=!['hysteria','hysteria2','tuic'].includes(protocol)
    const udp=['direct','mixed','socks','shadowsocks','tproxy','naive','hysteria','hysteria2','tuic'].includes(protocol)
    return [bind,reuse,...(tcp?[tfo,...tcpOptions]:[]),...(udp?[udpFragment]:[])].filter(f=>!primary.includes(f))
  }
  if (scope==='inbound' || scope==='quick') {
    if (officialHy) return protocol==='hysteria2'?hy2:[]
    const fields=(isXray?xray:inbound)[protocol]??[]
    if(scope==='inbound' && isXray && ['vless','vmess','trojan','socks','http','mixed'].includes(protocol))
      return [wsHeartbeat,...grpcTimers,...kcpFields,...fields]
    if(scope==='inbound' && !isXray && ['vless','vmess','trojan'].includes(protocol))return [
      duration('transport.idle_timeout','Transport idle timeout','传输空闲超时'),
      duration('transport.ping_timeout','Transport ping timeout','传输探测超时'),...fields]
    if (scope!=='quick') return fields
    // Quick add owns the Naive network and the VLESS transport type.
    if (protocol==='naive') return variant==='quic'?[bind,udpFragment]:[tfo,keepAlive]
    if (protocol==='vmess' || (isXray && protocol==='trojan')) return [text('transport.path','WebSocket path','WebSocket 路径','/'),...(isXray?[wsHeartbeat]:[]),...fields]
    if (protocol==='vless' && isXray && (variant.includes('xhttp') || variant==='tls')) {
      const path=text('transport.path','XHTTP path','XHTTP 路径','/xhttp')
      return variant==='tls-xhttp-h3'?[path,...sniffFields]:[path,...fields]
    }
    return fields
  }
  if(scope==='client'){
    if(protocol==='tsubasa')return []
    const fields=(outbound[protocol]??[]).filter(f=>!['data_directory','default','interrupt_exist_connections','url','interval','tolerance'].includes(f.path))
    return [...fields, ...[timeout,tfo].filter(f=>!fields.some(i=>i.path===f.path))]
  }
  return (scope==='outbound'?outbound:endpoint)[protocol] ?? []
}

// Display defaults without putting them in the draft or overriding kernel policy.
const defaults:Record<string,string|number|boolean>={
  network:'TCP + UDP',set_system_proxy:false,udp_timeout:'5m',tcp_keep_alive:'5m',tcp_keep_alive_interval:'75s',
  'multiplex.enabled':false,zero_rtt_handshake:false,auth_timeout:'3s',heartbeat:'10s',congestion_control:'cubic',
  quic_congestion_control:'bbr',udp:true,allow_transparent:false,'settings.userLevel':0,'settings.default.level':0,
  udp_idle_timeout:60,masque_alpn:'h3',masque_mtu:1280,masque_path:'/.well-known/masque/ip/*/*/',masque_address:'10.207.91.1/24',
  'transport.mtu':1350,'transport.tti':50,'transport.uplink_capacity':5,'transport.downlink_capacity':20,
  'transport.cwnd_multiplier':2,'transport.max_sending_window':2048,
}
export function optionDefault(field:Field,scope:Scope,protocol:string) {
  if(protocol==='dokodemo-door' && ['sniffing.enabled','sniffing.routeOnly','follow_redirect'].includes(field.path))return scope==='quick'
  return defaults[field.path]
}

// Only protocol inputs that define a destination, identity or required address
// belong on the first screen. All controls share the same native draft.
const basicPaths:Record<string,string[]>={
  direct:['override_address','override_port'],
  'dokodemo-door':['follow_redirect','address','port'],
  hysteria:['up_mbps','down_mbps'],
  tun:['address'],
  wireguard:['settings.address'],
}
export const basicField=(type:string,path:string)=>basicPaths[type]?.includes(path)??false
export const basicProblem=(type:string,problem:string)=>problem==='invalidPrefix' ? type==='tun' :
  ['forwardPair','hyRates','handshakePair','wireguardPeer','wgBadKey','wgBadPeer','ssPassword'].includes(problem)

export const isQuicField=(field:Field)=>singQuic.includes(field)||xrayQuic.includes(field)
// The network bound by the server differs from traffic inside a tunnel.
export function listenNetwork(protocol:string, node:Record<string,any>, variant='') {
  if(protocol==='tun') return ''
  if(['hysteria','hysteria2','tuic','wireguard'].includes(protocol)) return 'UDP'
  if(protocol==='masque') return node.masque_alpn==='h2'?'TCP':'UDP'
  if(protocol==='naive' && variant) return variant==='quic'?'UDP':'TCP'
  if(['direct','naive','shadowsocks','dokodemo-door','tproxy'].includes(protocol)){
    const network=readOption(node,'network')
    return network==='tcp'?'TCP':network==='udp'?'UDP':'TCP + UDP'
  }
  const tr=node.transport
  return ['quic','kcp','mkcp'].includes(tr?.type) || (tr?.type==='xhttp' && tr.http_version==='h3') || variant==='tls-xhttp-h3' ? 'UDP':'TCP'
}
export function listensTCP(protocol:string, node:Record<string,any>, variant='') {
  return listenNetwork(protocol,node,variant).includes('TCP')
}

export function applicable(f:Field, node:Record<string,any>, quickDokodemo=false):boolean {
  const path=f.path
  if(f===wsHeartbeat)return node.transport?.type==='ws' || (!node.type && !node.transport?.type)
  if(grpcTimers.includes(f))return node.transport?.type==='grpc'
  if(kcpFields.includes(f))return ['kcp','mkcp'].includes(node.transport?.type)
  if(path==='transport.idle_timeout'||path==='transport.ping_timeout')return ['http','grpc'].includes(node.transport?.type)
  if(path==='multiplex.padding'||path==='multiplex.brutal.enabled')return node.multiplex?.enabled===true
  if(path.startsWith('multiplex.brutal.'))return !!(node.multiplex?.enabled && node.multiplex.brutal?.enabled)
  if(path.startsWith('sniffing.') && path!==sniff.path)return (quickDokodemo || !!node.sniffing) && node.sniffing?.enabled!==false
  if(path==='settings.ip')return node.udp!==false
  if(path==='strict_mode')return node.version===3
  if(path.startsWith('fallback.'))return !node.fallbacks?.length
  if(path==='quic_congestion_control'||path.startsWith('udp_'))return readOption(node,'network')!=='tcp'
  if(node.disable_tcp_keep_alive && (path==='tcp_keep_alive'||path==='tcp_keep_alive_interval'))return false
  if(path.startsWith('tcp_')||path==='disable_tcp_keep_alive'||path.startsWith('streamSettings.sockopt.tcp'))
    return listensTCP(node.type,node)
  if(path==='strict_route'||path==='auto_redirect')return !!node.auto_route
  if(path==='exclude_mptcp'||path==='auto_redirect_iproute2_fallback_rule_index')return !!(node.auto_route && node.auto_redirect)
  return true
}

export function hyTransportProblem(data:Record<string,any>,port:number,count=1,listen=data.listen):string {
  const {obfs,hop_ports:n,hop_interval_seconds:t}=data
  if(obfs && obfs.type!=='none'){
    if(typeof obfs.password!=='string'||new TextEncoder().encode(obfs.password.trim()).length<4)return 'hyPassword'
    if(obfs.type==='gecko'){
      const lo=obfs.min_packet_size??512,hi=obfs.max_packet_size??1200
      if(!Number.isInteger(lo)||!Number.isInteger(hi)||lo<1||hi>2048||lo>hi)return 'hyPackets'
    }
  }
  if(n==null && t==null)return ''
  if(![port,count,n,t].every(Number.isInteger)||count<1||n<2||n>1024||t<5||t>86400||port<1024||port+n*count>65536)return 'hyRange'
  if(listen && (typeof listen!=='string'||!validIP(listen)||listen.includes('/')||/^(?:127\.|::1$|2(?:2[4-9]|3[0-9])\.|ff[\da-f]{2}:)/i.test(listen)))return 'hyAddress'
  return ''
}

// Validate edited scalar overrides. Leave other native representations intact.
export function badOverride(fields:Field[], draft:Record<string,any>, original:Record<string,any>):Field|undefined {
  return fields.find(f=>{
    if(f.path==='network' && Array.isArray(draft.network))return draft.network.some(n=>n!=='tcp'&&n!=='udp')
    const value=readOption(draft,f.path)
    if(value==null || value===readOption(original,f.path))return false
    if(f.kind==='integer' && typeof value!=='number'){
      // sing-box accepts memory sizes like "1 MiB" as well as byte counts.
      if(f.path.endsWith('_receive_window') && typeof value==='string')return false
      return true
    }
    if(f.kind==='duration' && typeof value!=='string')return !(f.path==='udp_timeout'&&Number.isSafeInteger(value)&&Number(value)>=0)
    if(f.path==='streamSettings.sockopt.tcpFastOpen' && Number.isSafeInteger(value))return false
    if(f.kind==='multi')return false // Xray accepts aliases and comma-separated protocol names.
    if(f.kind==='list'){
      if(!Array.isArray(value)&&typeof value!=='string')return true
      return [value].flat().some(v=>typeof v!=='string'||f.path==='settings.address'&&!validIP(v))
    }
    if(f.kind==='text'||f.kind==='password')return typeof value!=='string'
    if(value==='')return true
    try{writeOption({},f,value);return false}catch{return true}
  })
}

// Cross-field constraints also apply to the JSON and quick-add paths.
const looksLikeKey=(v:unknown)=>typeof v==='string' && /^(?:[\da-f]{64}|[a-z\d+/]{43}=?|[a-z\d_-]{43}=?)$/i.test(v)
export function peerTuningError(peers:Record<string,any>[]):string {
  for(const peer of peers){
    const psk=peer?.pre_shared_key||peer?.preSharedKey
    if(psk && !looksLikeKey(psk))return 'wgBadPsk'
    const interval=peer?.keep_alive??peer?.keepAlive??peer?.persistent_keepalive_interval
    if(interval!=null && interval!=='' && (!Number.isInteger(interval)||interval<0||interval>4294967295))return 'wgBadInterval'
  }
  return ''
}

export function inboundProblem(type:string, node:Record<string,any>, quick=false, core=node.core_type):string {
  const validPort=(port:unknown)=>typeof port==='number' && Number.isInteger(port) && port>0 && port<=65535
  if(type==='hysteria2' && node.masquerade!=null){
    const m=node.masquerade
    if(core==='hysteria2' && m.type!=='proxy')return 'hyBadResponse'
    if(typeof m==='string'){
      if(!m.trim() || (core!=='xray' && !/^(?:https?:\/\/|file:\/\/\/).+/i.test(m)))return 'hyBadResponse'
    }else if(m.type==='proxy'){
      if(typeof m.url!=='string' || !/^https?:\/\/[^\s]+$/i.test(m.url))return 'hyBadResponse'
      try{new URL(m.url)}catch{return 'hyBadResponse'}
    }else if(m.type==='file'){
      if(!m.directory?.trim?.())return 'hyBadResponse'
    }else if(m.type==='string'){
      if(m.status_code!=null && (!Number.isInteger(m.status_code)||m.status_code<100||m.status_code>599))return 'hyBadResponse'
      if(core==='xray' && Object.values(m.headers??{}).some(h=>typeof h!=='string'))return 'hyBadResponse'
    }else return 'hyBadResponse'
  }
  if(type==='masque'){
    if(node.masque_path && !/^\/[^\s?#]*$/.test(node.masque_path))return 'invalidPath'
    if(node.masque_address && !(typeof node.masque_address==='string' && node.masque_address.includes('/') && validIP(node.masque_address)))return 'invalidPrefix'
  }
  if(['vless','trojan'].includes(type) && node.fallbacks!=null){
    if(!Array.isArray(node.fallbacks) || node.fallbacks.some((v:any)=>!v || !String(v.dest??'').trim() || (v.path && !String(v.path).startsWith('/'))))return 'invalidFallback'
    if(type==='vless' && node.fallbacks.length && node.decryption && node.decryption!=='none')return 'fallbackConflict'
  }
  if(type==='trojan' && !node.fallbacks?.length && node.fallback && (!node.fallback.server?.trim?.() || !validPort(node.fallback.server_port)))return 'fallbackPair'
  if(type==='dokodemo-door' && node.follow_redirect===false && !node.settings?.portMap && (!node.address?.trim?.() || !validPort(node.port)))return 'forwardPair'
  if(node.multiplex?.enabled && node.multiplex.brutal?.enabled && !(node.multiplex.brutal.up_mbps>0 && node.multiplex.brutal.down_mbps>0))return 'brutalRates'
  const tr=node.transport
  if(['kcp','mkcp'].includes(tr?.type) && (tr.max_sending_window??2048)<(tr.mtu??1350))return 'kcpWindow'
  if(!quick && tr?.type==='xhttp' && tr.http_version==='h3' && (!node.tls_id||type!=='vless'))return 'h3Tls'
  if(node.transport?.path && !String(node.transport.path).startsWith('/'))return 'invalidPath'
  if(type==='tun'){
    if(!node.address?.length || ![node.address].flat().every(ip=>typeof ip==='string' && ip.includes('/') && validIP(ip)))return 'invalidPrefix'
    if(!node.auto_route && (node.strict_route || node.auto_redirect))return 'autoRoute'
  }
  if(type==='shadowtls' && (!node.handshake?.server?.trim?.() || !validPort(node.handshake?.server_port)))return 'handshakePair'
  if(type==='wireguard'){
    const key=node.secret_key||node.secretKey
    if(!key || !Array.isArray(node.peers) || !node.peers.length || node.peers.some(p=>!(p?.public_key||p?.publicKey)))return 'wireguardPeer'
    if(!looksLikeKey(key))return 'wgBadKey'
    for(const peer of node.peers){
      if(!looksLikeKey(peer.public_key||peer.publicKey))return 'wgBadKey'
      if([peer.allowed_ips??peer.allowedIPs??[]].flat().some((ip:unknown)=>typeof ip!=='string'||!validIP(ip)))return 'wgBadPeer'
    }
    return peerTuningError(node.peers)
  }
  if(type==='shadowsocks' && !quick && node.method!=='none' && !node.password && !node.managed && !node.id)return 'ssPassword'
  if(type==='naive' && readOption(node,'network')!=='tcp' && node.quic_congestion_control && !['bbr','cubic','reno'].includes(node.quic_congestion_control))return 'naiveCongestion'
  if(!quick && type==='hysteria' && (!(node.up_mbps>0 || node.up) || !(node.down_mbps>0 || node.down) || node.up_mbps<0 || node.down_mbps<0))return 'hyRates'
  return ''
}
// An older Hysteria node can still use the pre-QUIC names. Migrate only a field the user changes.
const hyLegacy:Record<string,string>={
  stream_receive_window:'recv_window_client',connection_receive_window:'recv_window_conn',
  max_concurrent_streams:'max_conn_client',disable_path_mtu_discovery:'disable_mtu_discovery',
}
export function readOption(data:Record<string,any>,path:string):unknown {
  const value=path.split('.').reduce((v,k)=>v && typeof v==='object' ? v[k] : undefined,data as any)
  if(path==='network' && Array.isArray(value))return value.length===1?value[0]:undefined
  if(data.type==='hysteria' && hyLegacy[path])return value || data[hyLegacy[path]] || value
  if(path==='udp_idle_timeout')return value??data.transport?.udp_idle_timeout
  if(path==='sniffing.destOverride')return value??data.sniffing?.dest_override
  if(path==='sniffing.routeOnly')return value??data.sniffing?.route_only
  return value
}
export function writeOption(source:Record<string,any>,field:Field,input:unknown):Record<string,any> {
  const keys=field.path.split('.'), clear=input==null || input==='' || (Array.isArray(input) && !input.length)
  let value=input
  if(!clear){
    if(field.kind==='integer'){
      if(typeof input!=='number' && (typeof input!=='string'|| !/^-?\d+$/.test(input)))throw Error('range')
      value=Number(input);if(!Number.isSafeInteger(value)||Number(value)<field.min!||Number(value)>field.max!)throw Error('range')}
    if(field.kind==='duration'&&!/^(?:0|(?:(?:\d+(?:\.\d*)?|\.\d+)(?:ns|us|µs|μs|ms|s|m|h|d))+)$/.test(String(input)))throw Error('duration')
    if(field.kind==='switch' && typeof input!=='boolean')throw Error('switch')
    if(field.kind==='choice'&&!field.choices?.includes(String(input)))throw Error('choice')
    if(field.kind==='multi' && (!Array.isArray(input)||input.some(v=>!field.choices?.includes(v))))throw Error('choice')
    if(field.kind==='list'){
      const lines=String(input).split(/\r?\n/).map(s=>s.trim()).filter(Boolean)
      if(field.path==='settings.address' && !lines.every(validIP))throw Error('address')
      value=lines.length?lines:undefined
    }
  }
  function update(obj:Record<string,any>,depth:number):Record<string,any>{
    const copy={...obj},k=keys[depth]
    if(depth===keys.length-1){if(clear || value===undefined)delete copy[k];else copy[k]=value}
    else {const parent=copy[k];if(parent!=null&&(typeof parent!=='object'||Array.isArray(parent)))throw Error('shape')
      const next=update(parent??{},depth+1);if(Object.keys(next).length)copy[k]=next;else delete copy[k]}
    return copy
  }
  const next=update(source,0)
  if(source.type==='hysteria' && hyLegacy[field.path])delete next[hyLegacy[field.path]]
  // Xray reads the top-level override first. Preserve the existing storage form.
  if(field.path==='udp_idle_timeout' && source.transport?.udp_idle_timeout!=null && (clear || source.udp_idle_timeout==null)){
    next.transport={...source.transport}
    if(clear)delete next.transport.udp_idle_timeout
    else next.transport.udp_idle_timeout=value
    delete next.udp_idle_timeout
  }
  if(field.path==='sniffing.destOverride' && next.sniffing)delete next.sniffing.dest_override
  if(field.path==='sniffing.routeOnly' && next.sniffing)delete next.sniffing.route_only
  if(field.path.startsWith('sniffing.') && next.sniffing && !Object.keys(next.sniffing).length)delete next.sniffing
  if(source.type==='naive' && field.path==='network' && value==='tcp')delete next.quic_congestion_control
  if(field.path==='auto_route' && !value){
    delete next.strict_route
    delete next.auto_redirect
  }
  if(['auto_route','auto_redirect'].includes(field.path) && !value){
    delete next.exclude_mptcp
    delete next.auto_redirect_iproute2_fallback_rule_index
  }
  return next
}
