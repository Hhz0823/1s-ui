export type DomainEntry = {domain:string;port:number;landing:number|null;relays:number[]}
export type DomainConfig = {revision?:number;enabled:boolean;ns:string;limit:number;routes:DomainEntry[]|null}
export type DomainPath = {node:number;ip?:string;rtt_ms:number;entry_rtt_ms:number;exit_rtt_ms:number;active:number;at:number;error?:string}
export type DomainState = {listening:boolean;config:DomainConfig;paths:Record<string,DomainPath[]>;answers?:Record<string,number[]>;sampled_at?:number;error?:string}
export const normalizeDomain = (s:string) => s.trim().toLowerCase().replace(/\.$/, '')
const hostname = (s:string) => s.length<=253 && s.includes('.') && !/^\d+\.\d+\.\d+\.\d+$/.test(s) && s.split('.').every(l=>/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(l))
const within = (name:string,zone:string) => name===zone || name.endsWith('.'+zone)
export function domainIssue(cfg:DomainConfig): {key:string;row?:number} | undefined {
  const ns=normalizeDomain(cfg.ns), routes=cfg.routes??[]
  if(!Number.isInteger(cfg.limit)||cfg.limit<1||cfg.limit>100000)return {key:'limit'}
  if(cfg.enabled && !hostname(ns))return {key:'ns'}
  if(cfg.enabled && !routes.length)return {key:'noRoutes'}
  if(routes.reduce((n,r)=>n+r.relays.length,0)>16 || routes.length>16)return {key:'pairs'}
  const names:string[]=[],ports=new Set<number>()
  for(const [i,r] of routes.entries()){
    const row=i+1,name=normalizeDomain(r.domain)
    if(!hostname(name))return {key:'domain',row}
    if(names.some(n=>within(n,name)||within(name,n))||within(ns,name))return {key:'overlap',row}
    if(!Number.isInteger(r.port)||r.port<1024||r.port>65535||ports.has(r.port))return {key:'port',row}
    if(!r.landing||!r.relays.length)return {key:'binding',row}
    names.push(name);ports.add(r.port)
  }
}
export type ReportedAnswer = {family:'A'|'AAAA';path:DomainPath}
export function currentAnswers(state:DomainState,domain:string,now:number):ReportedAnswer[]{
  if(!state.listening||!state.config.enabled||state.error)return []
  const ids=state.answers?.[domain]??[]
  return (state.paths?.[domain]??[]).filter(p=>ids.includes(p.node)&&!!p.ip&&!p.error&&p.at<=now&&now-p.at<60)
    .map(path=>({family:path.ip!.includes(':')?'AAAA':'A',path}))
}
