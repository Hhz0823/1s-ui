// The API reports active sessions per physical relay across all landings and paths.
export interface Choice {id:number; tag:string; type:string}
export interface Binding {inbound_id:number; outbound_id:number}
export interface RelayMember {node_id:number; name:string; online:boolean}
export interface PathSample {relay:number; tag:string; active:number; rtt_ms:number|null}
export interface NetworkState {
  settings:{enabled:boolean;relay_limit:number;landings:Binding[]|null}
  members:RelayMember[]; landing_entries:Choice[]|null; landing_exits:Choice[]|null
  landing_paths:Record<number,PathSample[]|null>|null
}
export function relayRows(s:NetworkState, exit?:number) {
  const all=Object.values(s.landing_paths??{}).flatMap(p=>p??[])
  const scoped=exit==null ? [] : (s.landing_paths?.[exit]??[])
  return s.members.map(m=>{
    const counts=all.filter(p=>p.relay===m.node_id).map(p=>p.active)
    const times=scoped.filter(p=>p.relay===m.node_id && p.rtt_ms!=null).map(p=>p.rtt_ms!)
    return {...m,active:counts.length?Math.max(...counts):null,rtt:times.length?Math.min(...times):null}
  }).sort((a,b)=>(a.rtt??Infinity)-(b.rtt??Infinity)||a.node_id-b.node_id)
}
export function landingStatus(s:NetworkState,exit:number) {
  if(!s.settings.enabled)return 'disabled'
  const measured=(s.landing_paths?.[exit]??[]).filter(p=>p.rtt_ms!=null)
  if(!measured.length)return 'unmeasured'
  return measured.some(p=>p.active<s.settings.relay_limit)?'available':'atCapacity'
}
