// Native core option names. Omitting an override lets the core choose its default.
export type Scope = 'inbound' | 'outbound' | 'endpoint' | 'quick' | 'client'
type Kind = 'text' | 'password' | 'integer' | 'switch' | 'choice' | 'list' | 'duration'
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
const resolver=text('domain_resolver.server','DNS server tag','DNS 服务器标签')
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
const inbound:Record<string,Field[]>={
  mixed:[resolver,systemProxy], socks:[resolver,udpTime], http:[resolver,systemProxy],
  direct:[network,text('override_address','Destination override','覆盖目标地址'),num('override_port','Destination port','覆盖目标端口',1,65535)],
  shadowsocks:[network,mux], vmess:[mux,tfo], vless:[mux,tfo],
  trojan:[mux,text('fallback.server','Fallback host','回落主机'),num('fallback.server_port','Fallback port','回落端口',1,65535)],
  naive:[tfo,udpTime], hysteria:[...bandwidth,flag('disable_mtu_discovery','Disable MTU discovery','禁用 MTU 探测')],
  shadowtls:[flag('strict_mode','Strict handshake','严格握手模式'),text('handshake.server','Handshake server','握手服务器')],
  tuic:[cc,duration('auth_timeout','Authentication timeout','认证超时'),duration('heartbeat','Heartbeat interval','心跳间隔'),zeroRTT],
  hysteria2:[...bandwidth,bbr,flag('ignore_client_bandwidth','Ignore client bandwidth','忽略客户端带宽声明')],
  anytls:[list('padding_scheme','Padding rules (one per line)','填充规则（每行一条）'),tfo],
  tun:[mtu,choice('stack','Network stack','网络栈','system','gvisor','mixed'),flag('strict_route','Strict routing','严格路由')],
  redirect:[tfo,flag('tcp_multi_path','Multipath TCP','多路径 TCP')], tproxy:[network,udpTime],
}
const sniff=flag('sniffing.enabled','Protocol sniffing','协议识别')
const tcpInterval=num('streamSettings.sockopt.tcpKeepAliveInterval','TCP keepalive interval (s)','TCP 保活间隔（秒）',1)
const fallback=[text('fallback.server','Fallback host','回落主机'),num('fallback.server_port','Fallback port','回落端口',1,65535)]
const quicPath='streamSettings.finalmask.quicParams.'
const xrayQuic=[
  choice(quicPath+'congestion','QUIC congestion control','QUIC 拥塞控制','bbr','reno','brutal'),
  {...bbr,path:quicPath+'bbrProfile'},
  num(quicPath+'maxIdleTimeout','Max idle timeout (s)','最大空闲时间（秒）',4,120),
  num(quicPath+'keepAlivePeriod','Keepalive (s)','保活时间（秒）',2,60),
  flag(quicPath+'disablePathMTUDiscovery','Disable path MTU discovery','禁用路径 MTU 探测'),
]
const xray:Record<string,Field[]>={
  mixed:[flag('udp','UDP forwarding','UDP 转发'),sniff],socks:[flag('udp','UDP forwarding','UDP 转发'),sniff],
  http:[flag('allow_transparent','Transparent HTTP proxy','透明 HTTP 代理'),sniff],
  vmess:[flag('disableInsecureEncryption','Reject insecure encryption','拒绝不安全加密'),tcpInterval],
  vless:[tcpInterval,sniff],trojan:[...fallback,tcpInterval],
  shadowsocks:[choice('network','Network','网络类型','tcp','udp','tcp,udp'),sniff],
  masque:[choice('masque_alpn','HTTP version (ALPN)','HTTP 版本（ALPN）','h3','h2'),
    text('masque_path','CONNECT-IP path','CONNECT-IP 路径','/.well-known/masque/ip/*/*/'),
    text('masque_address','Tunnel IP prefix','隧道 IP 前缀','10.207.91.1/24'),
    num('masque_mtu','Tunnel MTU','隧道 MTU',1280,65535)],
  hysteria2:[...xrayQuic,num('udp_idle_timeout','UDP idle timeout (s)','UDP 空闲超时（秒）',1),sniff],
  'dokodemo-door':[text('address','Forward address','转发地址'),num('port','Forward port','转发端口',1,65535),flag('follow_redirect','Follow redirected destination','跟随重定向目标')],
  wireguard:[mtu,num('workers','Worker threads','工作线程',1)],
}
const outbound:Record<string,Field[]>={
  tsubasa:[{path:'link',kind:'password',en:'Tsubasa share link',zh:'Tsubasa 分享链接',hint:'tsubasa://…'}],
  xray:[network,flag('config.mux.enabled','Multiplexing','多路复用'),num('config.streamSettings.sockopt.tcpKeepAliveIdle','TCP keep-alive idle (s)','TCP 空闲保活（秒）',0)],
  direct:[timeout,tfo], socks:[choice('version','SOCKS version','SOCKS 版本','4','4a','5'),network],
  http:[text('path','Request path','请求路径'),timeout],shadowsocks:[network,mux],
  vmess:[choice('security','Encryption','加密方式','auto','aes-128-gcm','chacha20-poly1305','none','zero'),flag('global_padding','Global padding','全局填充')],
  vless:[choice('packet_encoding','Packet encoding','数据包编码','xudp','packetaddr'),network],
  trojan:[mux,network],naive:[num('insecure_concurrency','Connection concurrency','并发连接数',1),flag('udp_over_tcp','UDP over TCP','通过 TCP 转发 UDP')],
  hysteria:inbound.hysteria,shadowtls:[num('version','ShadowTLS version','ShadowTLS 版本',1,3),timeout],
  tuic:[cc,choice('udp_relay_mode','UDP relay mode','UDP 中继模式','native','quic'),zeroRTT],
  hysteria2:[...bandwidth,bbr],anytls:[duration('idle_session_timeout','Idle session timeout','空闲会话超时'),num('min_idle_session','Minimum idle sessions','最少空闲会话')],
  tor:[text('data_directory','Tor data directory','Tor 数据目录'),timeout],
  ssh:[text('user','SSH user','SSH 用户'),text('client_version','Client version string','客户端版本标识')],
  selector:[text('default','Default outbound tag','默认出站标签'),flag('interrupt_exist_connections','Interrupt existing connections','切换时中断已有连接')],
  urltest:[text('url','Test URL','测速 URL'),duration('interval','Test interval','测速间隔','3m'),num('tolerance','Tolerance (ms)','延迟容差（毫秒）',0,65535)],
}
const wg=[mtu,num('workers','Worker threads','工作线程',1),udpTime]
const endpoint:Record<string,Field[]>={wireguard:wg,warp:wg,tailscale:[text('hostname','Hostname','主机名'),flag('accept_routes','Accept routes','接受路由'),flag('ephemeral','Ephemeral device','临时设备')]}
export function protocolFields(scope:Scope, protocol:string, isXray=false, officialHy=false):Field[] {
  if ((scope==='inbound' || scope==='quick') && !isXray && !officialHy && ['hysteria2','tuic'].includes(protocol)) return [...inbound[protocol],...singQuic]
  if(scope==='client'){
    if(protocol==='tsubasa')return []
    const fields=(outbound[protocol]??[]).filter(f=>!['data_directory','default','interrupt_exist_connections','url','interval','tolerance'].includes(f.path))
    return [...fields, ...[timeout,tfo].filter(f=>!fields.some(i=>i.path===f.path))]
  }
  return (scope==='outbound'?outbound:scope==='endpoint'?endpoint:isXray?xray:inbound)[protocol] ?? []
}
export function readOption(data:Record<string,any>,path:string):unknown {
  return path.split('.').reduce((v,k)=>v && typeof v==='object' ? v[k] : undefined,data as any)
}
export function writeOption(source:Record<string,any>,field:Field,input:unknown):Record<string,any> {
  const keys=field.path.split('.'), clear=input==null || input===''
  let value=input
  if(!clear){
    if(field.kind==='integer'){value=Number(input);if(!Number.isSafeInteger(value)||Number(value)<field.min!||Number(value)>field.max!)throw Error('range')}
    if(field.kind==='duration'&&!/^(?:0|(?:(?:\d+(?:\.\d*)?|\.\d+)(?:ns|us|µs|μs|ms|s|m|h))+)$/.test(String(input)))throw Error('duration')
    if(field.kind==='switch' && typeof input!=='boolean')throw Error('switch')
    if(field.kind==='choice'&&!field.choices?.includes(String(input)))throw Error('choice')
    if(field.kind==='list')value=String(input).split(/\r?\n/).map(s=>s.trim()).filter(Boolean)
  }
  function update(obj:Record<string,any>,depth:number):Record<string,any>{
    const copy={...obj},k=keys[depth]
    if(depth===keys.length-1){if(clear)delete copy[k];else copy[k]=value}
    else {const parent=copy[k];if(parent!=null&&(typeof parent!=='object'||Array.isArray(parent)))throw Error('shape')
      const next=update(parent??{},depth+1);if(Object.keys(next).length)copy[k]=next;else delete copy[k]}
    return copy
  }
  return update(source,0)
}
