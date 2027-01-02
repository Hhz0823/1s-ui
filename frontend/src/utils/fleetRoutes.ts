import type { AgentNode } from '@/types/agents'
import type { Monitor } from './monitor'
import { regionCode, monitorStatus } from './monitor.ts'
import centers from '../assets/region-centers.json' with {type:'json'}

export const countryCenter=(code:string)=>Object.hasOwn(centers,code)?centers[code as keyof typeof centers]:undefined
export const regionCodes=Object.keys(centers)
export type MapFilter={server?:number,from?:string,to?:string,unknown?:boolean}
export type PathState='active'|'configured'|'offline'|'stale'|'checked'|'failed'|'pending'
export type FleetPath={
  key:string, id:number, server:number, from:string, to:string, protocol:string, engine:string, name:string,
  active:number, state:PathState, time:number, group?:boolean, bridge?:boolean, manual?:boolean, probe?:boolean, ms?:number
}

const known=(code?:string)=>code && countryCenter(code.toUpperCase())?code.toUpperCase():''
const protocolName:Record<string,string>={shadowsocks:'Shadowsocks',vmess:'VMess',trojan:'Trojan',hysteria:'Hysteria',hysteria2:'Hysteria2',anytls:'AnyTLS',naive:'Naive'}
export function protocolLabel(name:string) {
  return Object.hasOwn(protocolName,name)?protocolName[name]:name.toUpperCase()
}

// The map receives only display fields. A probe is a check from a particular
// server, never evidence of a routed session or a second configured exit.
export function fleetPaths(nodes:AgentNode[], monitors:Monitor[], now:number):FleetPath[] {
  const rows:FleetPath[]=[]
  const byID=new Map(nodes.map(n=>[n.id,n]))
  for(const node of nodes){
    const info=node.report.panel?.landings
    if(!info) continue
    const fresh=info.at>=now-75 && info.at<=now+15
    for(const exit of info.exits ?? []){
      const note=node.landing_notes?.[exit.id]
      const active=node.online && fresh?Math.max(0,exit.active||0):0
      rows.push({key:node.id+'-e'+exit.id,id:exit.id,server:node.id,from:known(regionCode(node)),
        to:known(note?.region || exit.region), name:note?.name || '', manual:!!note?.region,
        protocol:exit.protocol,engine:exit.engine,active,group:exit.group,bridge:exit.bridge,time:info.at,
        state:!node.online?'offline':!fresh?'stale':active?'active':'configured'})
    }
  }
  for(const m of monitors){
    const node=byID.get(m.server_id)
    if(!node || !m.enabled || m.status==='paused') continue
    const target=m.node_server_id && byID.get(m.node_server_id)
    const time=m.last?.time||0
    const stale=monitorStatus(m,now)==='stale'
    const checked=m.status==='up' && m.last?.ok
    const proto=m.type==='node'?m.protocol||'node':m.type
    rows.push({key:node.id+'-m'+m.id,id:m.id,server:node.id,from:known(regionCode(node)),
      to:known(m.last?.country)||known(target?regionCode(target):''),name:'',protocol:proto,engine:'',active:0,
      time,probe:true,ms:node.online && !stale && checked?m.last?.latency_ms:undefined,
      state:!node.online?'offline':stale?'stale':checked?'checked':m.status==='down'?'failed':'pending'})
  }
  return rows.sort((a,b)=>b.active-a.active || Number(!!a.probe)-Number(!!b.probe) || a.server-b.server || a.id-b.id)
}

// fleetPaths is ordered by active sessions, then configured exits before probes.
export function pathsByServer(rows:FleetPath[]) {
  const byServer=new Map<number,FleetPath[]>()
  for(const row of rows) {
    const group=byServer.get(row.server)
    if (group) group.push(row)
    else byServer.set(row.server,[row])
  }
  return byServer
}

export type Arc={from:string,to:string,state:PathState,active:number,count:number}
const rank:PathState[]=['active','failed','configured','checked','pending','stale','offline']
export function groupPaths(rows:FleetPath[]){
  const groups=new Map<string,Arc>()
  for (const p of rows){
    if (!p.to || !p.from) continue
    const id=p.from+'>'+p.to
    const arc=groups.get(id) ?? {from:p.from,to:p.to,count:0,active:0,state:p.state}
    arc.count++
    arc.active+=p.active
    if(rank.indexOf(p.state)<rank.indexOf(arc.state)) arc.state=p.state
    groups.set(id,arc)
  }
  return [...groups.values()].sort((a,b)=>rank.indexOf(a.state)-rank.indexOf(b.state)||b.active-a.active||b.count-a.count)
}

const rad=Math.PI/180
const wrap=(lon:number)=>((lon+540)%360)-180
export function arcCenter(from:string,to:string) {
  const [a,b]=countryCenter(from)!,[c,d]=countryCenter(to)!
  return {lon:wrap(a-180+wrap(c-a)/2),lat:90-(b+d)/2}
}
// Pick a stable view that shows entire routes instead of centering whichever
// server happened to report the most sessions. Ignore the far side of Earth.
export function fleetLongitude(arcs: Arc[]) {
  const displayed = arcs.slice(0,48)
  const positions = new Map<string,number>()
  for (const {from,to} of displayed) {
    for (const code of [from,to]) {
      const location = countryCenter(code)
      if (location) positions.set(code,location[0]-180)
    }
  }
  let best = 0, bestScore = -1
  for (let angle = -180; angle < 180; angle += 15) {
    const visible = new Map<string,number>()
    let score = 0
    for (const [code, lon] of positions) {
      const depth = Math.cos((lon-angle)*rad)
      if (depth > 0) {
        visible.set(code,depth)
        score += depth
      }
    }
    for (const {from,to} of displayed) {
      score += 2 * Math.min(visible.get(from) ?? 0,visible.get(to) ?? 0)
    }
    if (score > bestScore) { bestScore = score; best = angle }
  }
  return best
}
type Point={x:number,y:number,z:number}
type View={project:(lon:number,lat:number)=>Point,mapWidth:number,r:number,cx:number,cy:number,w:number,h:number}
const xy=(x:number,y:number)=>x.toFixed(1)+' '+y.toFixed(1)

// Sample the short great-circle arc. Break the SVG path at the date line
// and the globe horizon instead of joining points across the back of Earth.
export function arcShape(arc:Arc,view:View,flat:boolean) {
  const [a,b]=countryCenter(arc.from)!,[c,d]=countryCenter(arc.to)!
  const {project,cx,cy,mapWidth,r,w,h}=view
  const start=project(a-180,90-b), end=project(c-180,90-d)
  if(!flat && start.z<0 && end.z<0) return
  const dist=Math.hypot(start.x-end.x,start.y-end.y)
  if(a===c && b===d){
    if(start.z<=0)return
    const {x,y}=start,k=Math.min(27,Math.max(13,w*.046)),s=x>w/2?-1:1,v=y<2*k?1:-1
    return {path:`M${xy(x,y)}c${xy(2*s*k,0)} ${xy(0,2*v*k)} 0 0`,arrow:''}
  }
  const vec=(x:number,y:number)=>[Math.sin(y*rad)*Math.cos((x-180)*rad),Math.sin(y*rad)*Math.sin((x-180)*rad),Math.cos(y*rad)]
  const u=vec(a,b),v=vec(c,d)
  const angle=Math.acos(Math.min(1,Math.max(-1,u[0]*v[0]+u[1]*v[1]+u[2]*v[2])))
  const steps=36
  let path='',arrow='',prev:Point|undefined
  const height=Math.max(10,Math.min(h*.11,dist*.31))
  for(let i=0;i<=steps;i++){
    const t=i/steps,f=Math.sin((1-t)*angle),g=Math.sin(t*angle),lift=Math.sin(t*Math.PI)
    const x=u[0]*f+v[0]*g,y=u[1]*f+v[1]*g,z=u[2]*f+v[2]*g
    const anti=Math.PI-angle<1e-5
    const lon=anti?wrap(a-180+wrap(c-a)*t):Math.atan2(y,x)/rad
    const lat=anti?90-b-(d-b)*t:Math.atan2(z,Math.hypot(x,y))/rad
    const p=project(lon,lat)
    if(!flat){
      const rise=lift*Math.min(.12,dist/Math.max(r,1)*.11)
      p.x+=(p.x-cx)*rise
      p.y+=(p.y-cy)*rise
      if(p.z<0 && Math.hypot(p.x-cx,p.y-cy)<r){prev=undefined;continue}
    }
    const bend=flat?1:Math.max(0,Math.min(1,p.z*1.25))
    p.y-=lift*height*bend*Math.min(1,Math.max(0,(p.y-6)/height))
    if(flat && prev && Math.abs(p.x-prev.x)>mapWidth/2) prev=undefined
    path+=(prev?'L':'M')+xy(p.x,p.y)
    if(i===22 && prev && dist>46){
      const angle=Math.atan2(p.y-prev.y,p.x-prev.x)/rad
      arrow=`translate(${xy(p.x,p.y)}) rotate(${angle.toFixed(1)})`
    }
    prev=p
  }
  if(path.includes('L'))return {path,arrow}
}
