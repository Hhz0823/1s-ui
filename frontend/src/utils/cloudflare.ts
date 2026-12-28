export type ProxyType='nginx'|'caddy'|'tunnel'
export type CFEntry={
  kind:'panel'|'subscription'|'node',domain:string,port:number,transport:''|'ws'|'grpc',
  path:string,proxy:ProxyType,id?:number,tag?:string,listen_port:number,
  tls?:boolean,loopback:boolean,usable:boolean,ipv6?:boolean
}

export const httpsPorts=[443,2053,2083,2087,2096,8443]

export function cfDomain(value:string){
  const s=value.trim().toLowerCase().replace(/\.$/,'')
  if(!s.includes('.') || s.length>253 || /^[\d.]+$/.test(s) ||
    !s.split('.').every(label=>/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label)))return ''
  return s
}

export function cfProblem(e:CFEntry,tunnel:string){
  if(!cfDomain(e.domain))return 'domainInvalid'
  if(!e.usable)return 'noLoopback'
  if(!Number.isInteger(e.listen_port)||e.listen_port<(e.kind==='node'?1024:1)||e.listen_port>65535)return 'invalidLocal'
  if(!httpsPorts.includes(e.port)||e.port===e.listen_port && e.proxy!=='tunnel')return 'portConflict'
  if(!['nginx','caddy','tunnel'].includes(e.proxy))return 'invalidProxy'
  if(e.transport==='grpc'&&(e.port!==443||e.proxy==='tunnel'))return 'grpcPort'
  if(e.proxy==='tunnel' && (e.port!==443||!/^[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}$/i.test(tunnel)))return 'tunnelId'
  if(e.kind==='node'){
    if(e.transport==='grpc'){
      if(!/^[a-zA-Z_][a-zA-Z0-9_.]{0,62}$/.test(e.path))return 'serviceInvalid'
    }else if(e.transport!=='ws'||!/^\/[a-zA-Z0-9._~/-]{1,126}$/.test(e.path)||/\/\/|\.\.|\/\.\/|^\/(?:cdn-cgi|\.well-known)\//.test(e.path))return 'pathInvalid'
  }
  return ''
}

// Only validated hostnames, ports, UUIDs and service paths enter these files.
// Existing panel and subscription paths are passed through, never interpolated.
export function proxyFile(entry:CFEntry,tunnel:string){
  if(cfProblem(entry,tunnel))return ''
  const {kind,port,listen_port,transport,path,proxy,tls}=entry
  const domain=cfDomain(entry.domain)
  const origin=(entry.ipv6?'[::1]':'127.0.0.1')+':'+listen_port
  const url=(tls?'https':'http')+'://'+origin
  const grpc=transport==='grpc'
  const match=grpc?'/'+path+'/*':path
  if(proxy==='tunnel'){
    return `tunnel: ${tunnel}
credentials-file: /etc/cloudflared/${tunnel}.json

ingress:
  - hostname: ${domain}
${kind==='node'?"    path: '^"+path.replaceAll('.',String.raw`\.`)+"$'\n":''}    service: ${url}${tls?`
    originRequest:
      originServerName: ${domain}`:''}
  - service: http_status:404
`
  }
  if(proxy==='caddy'){
    const upstream=grpc?'h2c://'+origin:url
    const directive=`reverse_proxy ${upstream}`+(tls?` {
    header_up Host ${domain}
    transport http {
      tls_server_name ${domain}
    }
  }`:'')
    return `https://${domain}${port===443?'':':'+port} {
  ${kind==='node'?`handle ${match} {
    ${directive}
  }
  respond 404`:directive}
}
`
  }
  const location=kind==='node'?(grpc?'^~ /'+path+'/':'= '+path):'/'
  return `server {
    listen ${port} ssl http2;
    server_name ${domain};
    ssl_certificate /etc/letsencrypt/live/${domain}/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/${domain}/privkey.pem;
    client_max_body_size 32m;

    location ${location} {
${grpc?`        grpc_pass grpc://${origin};
        grpc_set_header Host $host;
        grpc_read_timeout 3600s;
        grpc_send_timeout 3600s;`:`        proxy_pass ${url};
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
        proxy_buffering off;${tls?`
        proxy_ssl_server_name on;
        proxy_ssl_name ${domain};
        proxy_ssl_verify on;
        proxy_ssl_trusted_certificate /etc/ssl/certs/ca-certificates.crt;`:''}`}
    }${kind==='node'?'\n    location / { return 404; }':''}
}
`
}
