import type {TuneRequest,TunePlan} from '@/utils/tuning'
import type {AgentNode} from '@/types/agents'
import type {Timeline} from '@/utils/fleetTimeline'
import type {CheckDetail} from '@/utils/proxyPanel'
import type {Billing,Monitor,Probe as ProxyProbe} from '@/utils/monitor'

// Temporary profiles keep their annotations across page or source switches.
export const sessionBills=new Map<string,Record<number,Billing>>()
export type Panel={id:string,name:string,url:string,remember:boolean}
export type SystemState={active:boolean,pending:boolean,warning:string}
export type Info={version:string,core:string,os:string,arch:string,xray:string,source:string,notice:string,system:SystemState}
export type Overview={servers:(AgentNode&{local?:boolean})[],panel_version:string,web_path?:string,server_time:number,features:{host_tuning?:boolean,speedtest?:boolean,proxy_monitors:boolean,manage_proxies?:boolean,timeline?:boolean}}
export type Version={latest:string,prerelease:boolean,update_available:boolean,release_url:string}
export type Probe={sent:number,received:number,min_ms:number,avg_ms:number,max_ms:number,jitter_ms:number,loss_pct:number}
type Transfer={bits_per_second:number,bytes:number,seconds:number,streams:number}
export type LineReport={tcp:Probe,udp?:Probe,down?:Transfer,up?:Transfer,warnings?:string[],port:number}
interface Desk {
  Tune(id:string,target:number,request:TuneRequest,grant:string):Promise<TunePlan>
  TestLine(id:string,target:number,bandwidth:boolean):Promise<LineReport>
  Info():Promise<Info>
  Panels():Promise<Panel[]>
  Connect(name:string,url:string,key:string,remember:boolean):Promise<Panel>
  Forget(id:string):Promise<void>
  Overview(id:string):Promise<Overview>
  Timeline(id:string):Promise<Timeline>
  Checks(id:string):Promise<Monitor[]>
  CheckDetail(id:string,monitor:number,seconds:number):Promise<CheckDetail>
  Recheck(id:string,monitor:number):Promise<ProxyProbe>
  OpenWebsite(url:string):Promise<void>
  Confirm(message:string):Promise<boolean>
  OpenV2rayN():Promise<void>
  Client(action:string,data:string):Promise<any>
  SystemProxy(action:string):Promise<SystemState>
  CheckUpdate(source:string):Promise<Version>
  Branches():Promise<string[]>
  Hide():Promise<void>
  Quit():Promise<void>
}
declare global {
  interface Window {
    go:{main:{Desk:Desk}}
    runtime:{EventsOn:(name:string,handler:(page:'monitor'|'proxy',message:string)=>void)=>()=>void}
  }
}
export const desk=()=>window.go.main.Desk
export const message=(e:unknown)=>e instanceof Error?e.message:String(e||'操作失败')
export function website(url:string){
  if(/^https?:\/\//i.test(url))return desk().OpenWebsite(url)
}
