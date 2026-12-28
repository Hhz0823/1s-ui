import type { Client } from '@/types/clients'
import type { tls } from '@/types/tls'
import type { Monitor } from './monitor'

export type Api = <T>(url: string, init?: RequestInit) => Promise<T>
type Listener = {listen_port?:number, hop_ports?:number, cdn?:{ port?:number }}
type Entry = Listener & { id: number, tag: string, type: string, listen_port: number, tls_id: number }
export type Exit = { id: number, tag: string, type: string, server: string, server_port: number, version?: string, username?: string, password?: string }
type Binding = { inbound_id: number, outbound_id: number }
export type Wan = {
  settings: { enabled: boolean, mode?:string, landings: Binding[] | null }
  can_control: boolean
  core_running: boolean
  members: { node_id: number, managed: boolean, online: boolean, paths?: { disabled?: boolean }[] }[]
  landing_exits: Pick<Exit, 'id' | 'type' | 'tag'>[]
  landing_paths: Record<number, { relay: number, network?: string, rtt_ms?: number | null, active: number }[] | null>
}
export type Panel = { revision: number, inbounds: Entry[], clients: Client[], outbounds: Exit[], tls: tls[], endpoints?: Entry[], services?: Entry[] }
export type Target = { revision: number, host: string, tlsId: number }
export type Row = { tag: string, port: number, exit: Exit }
type Saved = Partial<Panel> & { revision: number, saved: boolean, apply_error?: string, refresh_error?: string }

export function socksChoices(wan: Wan, outbounds: Exit[], checks: Monitor[]) {
  const members = new Set(wan.members?.map(m => m.node_id))
  return (outbounds ?? []).filter(o => o.type === 'socks' && String(o.version || '5') === '5' &&
    wan.landing_exits?.some(x => x.id === o.id && x.type === o.type && x.tag === o.tag)
  ).map(({id, tag, type, server, server_port}) => {
    const check = checks.filter(m => m.type === 'socks5' && members.has(m.server_id) &&
      m.host === server && m.port === server_port && m.status === 'up' && m.last?.ok && m.last.country)
      .sort((a,b) => b.last!.time - a.last!.time)[0]
    return { id, tag, type, server, server_port, region: check?.last?.country }
  })
}

function reservedPorts(entries: Listener[]) {
  const taken = new Set<number>()
  for (const {listen_port, hop_ports, cdn} of entries) {
    if (cdn?.port) taken.add(cdn.port)
    if (!listen_port) continue
    const count = Math.min(1024, Math.max(1, hop_ports || 1))
    for (let i=0; i<count; i++) taken.add(listen_port + i)
  }
  return taken
}

export function availablePort(entries: Listener[], start=31000) {
  if (!Number.isInteger(start) || start<1024 || start>65535) return null
  const taken = reservedPorts(entries)
  for (let n=start; n<=65535; n++) if (!taken.has(n)) return n
  return null
}

export const onlineRelays = (wan: Wan) => (wan.members ?? []).filter(m => m.node_id > 0 && m.online && m.managed && m.paths?.some(p => !p.disabled))
export const slots = (wan: Wan) => 32 - (wan.settings.landings?.length ?? 0)

export function autoBlock(wan: Wan) {
  if (!wan.can_control || !wan.settings.enabled || !wan.core_running) return 'autoEnable'
  if (!onlineRelays(wan).length) return 'autoRelayMissing'
  if (slots(wan) <= 0) return 'autoFull'
  return ''
}

export function invalidNames(rows: Row[], existing: {tag: string}[]) {
  const used = new Set(existing.map(i => i.tag))
  for (const {exit} of rows) if (!exit.id) used.add(exit.tag)
  const invalid = new Set<string>()
  for (const {tag} of rows) {
    if (!tag.trim() || tag !== tag.trim() || /[\x00-\x1f\x7f]/.test(tag) ||
        new TextEncoder().encode(tag).length > 255 || used.has(tag)) invalid.add(tag)
    used.add(tag)
  }
  return invalid
}

export function entryLink(c: Client, tag: string) {
  const link = c.links?.find(l => l.type === 'local' && l.remark === tag && l.uri.startsWith('vless://'))
  if (!link) return ''
  const url = new URL(link.uri)
  url.hash = encodeURIComponent(tag)
  return url.href
}

export const sameAccount = (a: Exit, b: Exit) => a.type === 'socks' && String(a.version || '5') === '5' &&
  a.server === b.server && a.server_port === b.server_port && (a.username ?? '') === (b.username ?? '')

// Stage empty listeners, bind the entire group once, then issue credentials in one save.
export async function createEntries(api: Api, target: Target, rows: Row[], uuid: () => string) {
  const {host, tlsId} = target
  let revision = target.revision
  const save = async (object: string, action: string, value: unknown) => {
    const body = new URLSearchParams({object, action, data: JSON.stringify(value), expected_revision: String(revision)})
    const r = await api<Saved>('api/save', {method:'POST', body, headers:{'Content-Type':'application/x-www-form-urlencoded'}})
    if (!r.saved || r.apply_error || r.refresh_error || !Number.isInteger(r.revision)) throw new Error('autoReview')
    revision = r.revision
    return r
  }
  const wan = () => api<Wan>('api/sdwan')
  const [current, db] = await Promise.all([wan(), api<Panel>('api/load')])
  const blocked = autoBlock(current)
  if (blocked) throw new Error(blocked)
  if (!rows.length || rows.length > slots(current)) throw new Error('batchLimit')
  if (revision !== db.revision || !db.tls?.some(t => t.id === tlsId && t.server.enabled && t.server.server_name === host))
    throw new Error('autoChanged')
  const exits = socksChoices(current, db.outbounds, [])
  if (invalidNames(rows, [...(db.inbounds ?? []), ...(db.endpoints ?? []), ...(db.services ?? []), ...(db.outbounds ?? [])]).size) throw new Error('autoInvalid')
  const ports = reservedPorts([...(db.inbounds ?? []), ...(db.endpoints ?? []), ...(db.services ?? [])])
  const existing = [...(db.outbounds ?? [])]
  for (const {port,exit} of rows) {
    if (!Number.isInteger(port) || port < 1024 || port > 65535 || ports.has(port)) throw new Error('autoInvalid')
    ports.add(port)
    if (exit.id) {
      if (!exits.some(o => o.id === exit.id && o.tag === exit.tag && o.server === exit.server && o.server_port === exit.server_port))
        throw new Error('autoChanged')
    } else {
      if (exit.type !== 'socks' || exit.version !== '5' || existing.some(o => o.tag === exit.tag || sameAccount(o,exit)))
        throw new Error('autoChanged')
      existing.push(exit)
    }
  }
  // Generate before writing any resources. The injected generator also works on HTTP.
  const credentials = rows.map(() => ({name:'user-'+uuid().slice(0,12),id:uuid()}))
  const entries: Entry[] = [], added: Exit[] = [], bindings: Binding[] = []
  const previous = current.settings.landings ?? []
  const apply = (state: Wan, landings: Binding[]) => api<Wan>('api/sdwan/settings', {
    method:'POST', body:JSON.stringify({...state.settings, landings}),
  })
  const matches = (b: Binding) => bindings.some(x => x.inbound_id === b.inbound_id && x.outbound_id === b.outbound_id)
  try {
    for (const {tag,port,exit} of rows) {
      let outId = exit.id
      if (!outId) {
        const out = await save('outbounds','new',exit)
        const item = out.outbounds?.find(o => o.tag === exit.tag && sameAccount(o,exit))
        if (!item?.id) throw new Error('autoReview')
        added.push(item)
        outId = item.id
      }
      const result = await save('inbounds','new',{
        id:0, type:'vless', core_type:'sing-box', tag, listen:'0.0.0.0', listen_port:port, tls_id:tlsId,
        addrs:[{server:host,server_port:port,remark:''}], out_json:{}, transport:{type:'ws',path:'/'},
      })
      const entry = result.inbounds?.find(i => i.tag === tag && i.listen_port === port && i.tls_id === tlsId)
      if (!entry?.id) throw new Error('autoReview')
      entries.push(entry)
      bindings.push({inbound_id:entry.id,outbound_id:outId})
    }
    const latest = await wan()
    if (autoBlock(latest) || JSON.stringify(latest.settings) !== JSON.stringify(current.settings)) throw new Error('autoChanged')
    await apply(latest, [...previous,...bindings])
    const check = await wan()
    if (!check.settings.enabled || !check.core_running || check.settings.landings?.filter(matches).length !== bindings.length ||
        !bindings.every(b => {
          const paths = check.landing_paths?.[b.outbound_id] ?? []
          return latest.settings.mode==='split' ? check.settings.mode==='split' && ['tcp','udp'].every(n=>paths.some(p=>p.network===n)) : paths.length>0
        })) throw new Error('autoVerify')
    const clients = entries.map((entry,index) => {
      const {name,id} = credentials[index]
      return {id:0,name,enable:true,inbounds:[entry.id],links:[],config:{vless:{name,uuid:id,flow:''}},
        up:0,down:0,expiry:0,volume:0,desc:'',group:'',remark:''}
    })
    const result = clients.length === 1 ? await save('clients','new',clients[0]) : await save('clients','addbulk',clients)
    return clients.map(c => {
      const entry = c.inbounds[0]
      const id = result.clients?.find(v => v.name === c.name && v.inbounds?.includes(entry))?.id
      if (!id) throw new Error('autoReview')
      return {id,entry}
    })
  } catch (cause) {
    // Never remove ambiguous writes, someone else's revision, or an entry with users.
    const [now,state] = await Promise.all([api<Panel>('api/load'),wan()])
    const ids = new Set(entries.map(e => e.id))
    if (now.revision !== revision || now.clients?.some(c => c.inbounds?.some(id => ids.has(id))) ||
        entries.some(e => !now.inbounds?.some(i => i.id === e.id && i.tag === e.tag && i.listen_port === e.listen_port)) ||
        added.some(x => !now.outbounds?.some(o => o.id === x.id && o.tag === x.tag))) throw new Error('autoReview')
    const list = state.settings.landings ?? []
    if (list.some(b => !matches(b) && (ids.has(b.inbound_id) || added.some(o => o.id === b.outbound_id)))) throw new Error('autoReview')
    if (list.some(matches)) await apply(state,list.filter(b => !matches(b)))
    for (const e of entries.reverse()) await save('inbounds','del',e.tag)
    for (const o of added.reverse()) await save('outbounds','del',o.tag)
    throw cause
  }
}
