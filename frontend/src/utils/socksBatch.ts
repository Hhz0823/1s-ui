import {flagEmoji, regionName, type Probe} from './monitor.ts'
import {autoBlock, availablePort, onlineRelays, sameAccount, type Api, type Exit, type Panel, type Row, type Wan} from './autoVless.ts'

export type Preview = { line: number, address?: string, ip?: string, ms?: number, reason?: string, row?: Row, country?: string }

function ip(value: string) {
  const parts = value.split('.')
  if (parts.length === 4 && parts.every(p => /^(0|[1-9]\d{0,2})$/.test(p) && Number(p)<256)) return value
  if (!value.includes(':') || !/^[a-f0-9:.]+$/i.test(value)) return ''
  try { return new URL('http://['+value+']/').hostname.slice(1,-1) } catch { return '' }
}

export function parseSocks(value: string): Exit | undefined {
  let host, port, username='', password=''
  if (/^socks5:\/\//i.test(value)) {
    try {
      const u = new URL(value)
      if (u.search || u.hash || (u.pathname && u.pathname !== '/')) return
      host = u.hostname.replace(/^\[|\]$/g,'')
      port = u.port
      username = decodeURIComponent(u.username)
      password = decodeURIComponent(u.password)
    } catch { return }
  } else {
    const m = /^(?:\[([0-9a-f:.]+)\]|([0-9.]+)):(\d{1,5})(?::([^:]+):(.+))?$/i.exec(value)
    if (!m) return
    host = m[1] || m[2]
    port = m[3]
    username = m[4] ?? ''
    password = m[5] ?? ''
  }
  const server = ip(host)
  if (!server || Number(port)<1 || Number(port)>65535 || !!username !== !!password ||
    [username,password].some(s => /[\x00-\x1f\x7f]/.test(s) || new TextEncoder().encode(s).length > 255)) return
  return {id:0, type:'socks', version:'5', tag:'',server,server_port:Number(port),username,password}
}

export async function previewSocks(api:Api, text:string, label:string, revision:number, signal:AbortSignal, previous:Preview[]=[], retryLine?:number) {
  if (!label.trim() || /[\x00-\x1f\x7f]/.test(label) || new TextEncoder().encode(label).length > 100) throw new Error('batchLabelError')
  const lines = text.split(/\r?\n/).map((s,i)=>({line:i+1,value:s.trim()})).filter(l=>l.value)
  if (!lines.length || lines.length>32) throw new Error('batchSize')
  const [db, wan] = await Promise.all([api<Panel>('api/load',{signal}), api<Wan>('api/sdwan',{signal})])
  if (db.revision!==revision) throw new Error('autoChanged')
  const blocked = autoBlock(wan)
  if (blocked) throw new Error(blocked)
  const seen:Exit[] = []
  const result:Preview[] = []
  const jobs:{item:Preview,exit:Exit}[]=[]
  for (const {line,value} of lines) {
    const x = parseSocks(value)
    const item:Preview = {line}
    result.push(item)
    if (!x) { item.reason='batchInvalid';continue }
    item.address = (x.server.includes(':')?'['+x.server+']':x.server)+':'+x.server_port
    const duplicate = seen.find(o=>sameAccount(o,x))
    if (duplicate) { item.reason=duplicate.password===x.password?'batchDup':'batchConflict';continue }
    seen.push(x)
    const saved = (db.outbounds ?? []).filter(o=>sameAccount(o,x))
    const existing = saved.find(o=>(o.password ?? '')===x.password)
    if (!existing && saved.length) { item.reason='batchConflict';continue }
    if (existing && wan.settings.landings?.some(b=>b.outbound_id===existing.id)) { item.reason='batchBound';continue }
    jobs.push({item, exit:existing ? {...x,id:existing.id,tag:existing.tag} : x})
  }
  // Check through an online relay only. Routing stays dynamic after import.
  const relays = onlineRelays(wan)
  for (let i=0;i<jobs.length;i+=3) {
    await Promise.all(jobs.slice(i,i+3).map(async ({item,exit})=>{
      const prior=previous.find(p=>p.line===item.line)
      if (retryLine && retryLine!==item.line && prior && prior.address===item.address && !prior.reason?.match(/^batch(Bound|Invalid|Conflict|Dup)$/)) {
        item.country=prior.country
        item.ip=prior.ip
        item.ms=prior.ms
        item.reason=prior.reason
        return
      }
      let reason = 'batchOffline'
      for (const relay of relays) {
        signal.throwIfAborted()
        try {
          const r = await api<Probe>('api/proxy-monitors/test',{method:'POST',signal,body:JSON.stringify({
            type:'socks5',server_id:relay.node_id,host:exit.server,port:exit.server_port,
            username:exit.username,password:exit.password,interval:60,
          })})
          const code = r?.country?.toUpperCase() ?? ''
          if (!r?.ok || !r.exit_ip || !ip(r.exit_ip)) continue
          item.ip = r.exit_ip
          item.ms = r.latency_ms
          item.country = /^[A-Z]{2}$/.test(code) && !['XX','ZZ','T1'].includes(code) && regionName(code,'zhHans')!==code ? code : undefined
          return
        } catch (e) {
          signal.throwIfAborted()
          reason = /too many|429|busy/i.test(String(e)) ? 'batchBusy' :
            /timeout|timed out|504|超时/i.test(String(e)) ? 'batchTimeout' : 'batchError'
        }
      }
      item.reason = reason
    }))
  }
  const entries = [...(db.inbounds ?? []),...(db.endpoints ?? []),...(db.services ?? [])]
  const used = new Set([...entries,...(db.outbounds ?? [])].map(o=>o.tag))
  const ports:{listen_port:number}[] = [...entries]
  // Allocate after probing so response order never affects the names.
  for (const {item,exit} of jobs) {
    if (!item.ip || item.reason) continue
    const flag = item.country ? flagEmoji(item.country) : 'SOCKS5'
    const prefix = item.country ? flag+'-'+regionName(item.country,'zhHans')+'-' : flag+'-'
    let seq = 0
    for (const name of used) {
      if (!name?.startsWith(flag+'-')) continue
      const match = /-(\d{3,7})-/.exec(name)
      if (match) seq = Math.max(seq,Number(match[1]))
    }
    let tag=''
    do { tag = prefix+String(++seq).padStart(3,'0')+'-'+label.trim() } while (used.has(tag) || used.has('SOCKS5 · '+tag))
    const port = availablePort(ports)
    if (!port) throw new Error('autoInvalid')
    ports.push({listen_port:port})
    used.add(tag)
    if (!exit.id) exit.tag='SOCKS5 · '+tag
    item.row = {tag,port,exit}
  }
  return result
}
