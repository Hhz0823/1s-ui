// The API reports active sessions per physical relay across all landings and paths.
export interface Choice {id:number; tag:string; type:string}
export interface Binding {inbound_id:number; outbound_id:number}
export interface RelayMember {node_id:number; name:string; online:boolean}
export interface PathSample {relay:number; tag:string; active:number; network?:string; udp_ms?:number|null; quic_ms?:number|null; rtt_ms:number|null
  packet_tested_at?:number; preferred?:string[]; sessions?:Record<string,number>
}
export interface NetworkState {
  settings:{enabled:boolean;mode?:string;relay_limit:number;landings:Binding[]|null}
  members:RelayMember[]; landing_entries:Choice[]|null; landing_exits:Choice[]|null
  landing_paths:Record<number,PathSample[]|null>|null
}
export function relayRows(s:NetworkState, exit?:number) {
  const all=Object.values(s.landing_paths??{}).flatMap(p=>p??[])
  const scoped=exit==null ? [] : (s.landing_paths?.[exit]??[])
  return s.members.map(m=>{
    const counts=all.filter(p=>p.relay===m.node_id).map(p=>p.active)
    const times=scoped.filter(p=>p.relay===m.node_id && (s.settings.mode!=='split'||p.network==='tcp') && p.rtt_ms!=null).map(p=>p.rtt_ms!)
    return {...m,active:counts.length?Math.max(...counts):null,rtt:times.length?Math.min(...times):null}
  }).sort((a,b)=>(a.rtt??Infinity)-(b.rtt??Infinity)||a.node_id-b.node_id)
}
export function landingStatus(s:NetworkState,exit:number,relay?:number) {
  if(!s.settings.enabled)return 'disabled'
  const paths=(s.landing_paths?.[exit]??[]).filter(p=>relay==null||p.relay===relay)
  if(s.settings.mode==='split'){
    const ready=paths.filter(p=>p.active<s.settings.relay_limit)
    if(paths.length && !ready.length)return 'atCapacity'
    const tcp=ready.some(p=>p.network==='tcp' && p.rtt_ms!=null)
    const udp=ready.some(p=>p.network==='udp' && p.udp_ms!=null)
    const quic=ready.some(p=>p.network==='udp' && p.quic_ms!=null)
    return tcp && udp && quic ? 'available' : tcp || udp || quic ? 'partial' : 'unmeasured'
  }
  const measured=paths.filter(p=>p.rtt_ms!=null)
  if(!measured.length)return 'unmeasured'
  return measured.some(p=>p.active<s.settings.relay_limit)?'available':'atCapacity'
}

// A split relay has separate upstreams but only one physical connection count.
export function protocolRows(paths: PathSample[] | null = []) {
  const rows = new Map<string, { relay:number; active:number; tcp?:PathSample; udp?:PathSample }>()
  for (const path of paths ?? []) {
    const key = path.network ? 'split:' + path.relay : path.tag
    let row = rows.get(key)
    if (!row) {
      row = {relay:path.relay, active:path.active}
      rows.set(key, row)
    }
    if (!path.network || path.network === 'tcp') row.tcp = path
    if (!path.network || path.network === 'udp') row.udp = path
  }
  return Array.from(rows, ([id, row]) => ({
    id, relay:row.relay, active:row.active,
    metrics: [
      {kind:'tcp', path:row.tcp, delay:row.tcp?.rtt_ms},
      {kind:'udp', path:row.udp, delay:row.udp?.udp_ms},
      {kind:'quic', path:row.udp, delay:row.udp?.quic_ms},
    ]
  }))
}
