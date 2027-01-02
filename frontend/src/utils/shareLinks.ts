// QR version 40 in byte mode. Keep medium redundancy when the link fits.
const utf8 = new TextEncoder()
export function qrLevel(value:string) {
  if (!value || value.length > 2953) return
  const size = utf8.encode(value).length
  return size <= 2331 ? 'M' : size <= 2953 ? 'L' : undefined
}

export function subscriptionURL(base:string, format:'v2rayn'|'json'|'clash') {
  const url = new URL(base, globalThis.location?.href)
  url.searchParams.set('format',format)
  return url.href
}

const protocols:Record<string,string> = {
  vless:'VLESS', vmess:'VMess', trojan:'Trojan', ss:'Shadowsocks', hysteria:'Hysteria',
  hy2:'Hysteria 2', hysteria2:'Hysteria 2', tuic:'TUIC', anytls:'AnyTLS', masque:'MASQUE',
  'naive+https':'Naive · HTTPS', 'naive+quic':'Naive · QUIC', http:'HTTP', https:'HTTPS',
  socks:'SOCKS', socks4:'SOCKS4', socks4a:'SOCKS4a', socks5:'SOCKS5', shadowtls:'ShadowTLS',
}
export function linkProtocol(uri:string) {
  const scheme=uri.split(':',1)[0].toLowerCase()
  if(scheme==='v2rayn'){
    const kind=uri.split('/',4)[2]?.toLowerCase()
    if(kind==='outbound')return 'v2rayN Outbound'
    if(kind==='naive')return 'v2rayN Naive'
    return kind==='http' || kind==='masque' ? 'v2rayN '+protocols[kind] : 'v2rayN'
  }
  return Object.hasOwn(protocols,scheme) ? protocols[scheme] : 'Node'
}
