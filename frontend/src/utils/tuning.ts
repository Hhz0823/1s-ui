import type { AgentNode } from '@/types/agents'

export type TuneServer = { id:number, name:string, available:boolean }
export type TuneMode = 'once'|'auto'|'pause'|'resume'|'restore'
export type TuneRequest = { action:'status'|'preview'|'apply', profile:string, mode?:TuneMode, token?:string }
export type TunePlan = {
  supported:boolean, reason?:string, mode:'off'|'auto'|'once', profile:string, memory:number, tcp:number, udp:number,
  congestion?:string, qdisc?:string, algorithms?:string[], bbr_module?:boolean, token?:string, expires?:number,
  last_error?:string, last_check?:number, next_check?:number,
  rows:{key:string,current:string,target:string,status:string}[]
}
export const profiles = ['adaptive','bbr','balanced','tcp','quic'] as const

export function remoteTuner(a:AgentNode):TuneServer {
  return {id:a.id, name:a.name, available:!!(a.online && a.managed && a.ws_secure === true &&
      a.report.panel?.capabilities?.includes('network.tuning.v1'))}
}

export function acceptsTune(p:TunePlan|undefined, mode:TuneMode) {
  if (!p) return false
  if (mode==='pause') return p.mode==='auto'
  if (!p.supported) return false
  if (mode==='restore') return p.mode!=='off' && !p.rows.some(r=>r.status==='unavailable')
  if (mode==='resume') return p.mode==='once'
  return p.mode==='off' && p.rows.some(r=>r.status==='change')
}

export function bufferLimit(key:string,raw:string) {
  if (!/\.(?:[rw]mem_max|tcp_[rw]mem)$/.test(key)) return ''
  const n=Number(raw.trim().split(/\s+/).pop())
  if (!Number.isFinite(n)||n<1024) return ''
  return n>=1048576 ? Number((n/1048576).toFixed(2))+' MiB' : Number((n/1024).toFixed(1))+' KiB'
}
export function remoteHTTP(address:string) {
  try {
    const url = new URL(address)
    return url.protocol === 'http:' && !/^(localhost|127(?:\.\d+){3}|\[::1\])$/.test(url.hostname)
  } catch { return false }
}

// The saved connection determines the origin. The server may only provide a path.
export function tuningPage(panel:string,path:string|undefined,id:number) {
  if (!path || !/^\/(?:[\w.~-]+\/)*$/.test(path) || /\/\.{1,2}\//.test(path) || !Number.isSafeInteger(id) || id<0) return ''
  try {
    const url=new URL(panel)
    if (url.username||url.password||url.hash||url.search||!['https:','http:'].includes(url.protocol)||remoteHTTP(panel))return ''
    url.pathname=url.pathname.replace(/\/$/,'')+path+'settings'
    url.search=new URLSearchParams({tab:'t5',target:String(id)}).toString()
    return url.href
  }catch{return ''}
}
