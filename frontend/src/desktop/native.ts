import {ref} from 'vue'
import {downloadBlob} from '@/utils/backend'
import type {TuneRequest,TunePlan} from '@/utils/tuning'
import type {AgentNode,AgentMetricPoint,PortSnapshot} from '@/types/agents'
import type {Timeline,Minute} from '@/utils/fleetTimeline'
import type {CheckDetail} from '@/utils/proxyPanel'
import type {Billing,Monitor,Probe as ProxyProbe} from '@/utils/monitor'

// Temporary profiles keep their annotations across page or source switches.
export const sessionBills=new Map<string,Record<number,Billing>>()
export type LocalServer = {
  id:number, provider:string, service_id:string, name:string, ip:string, extra_ips?:string[], region:string, plan:string,
  price:number, currency:string, cycle:number, expires:string, website:string,
  group?:string,tags?:string,remark?:string,monthly_due_day?:number,monthly_due_time?:string,renewal_url?:string,
  traffic_limit?:number,traffic_limit_type?:AgentNode['traffic_limit_type'],traffic_reset_day?:number
}
export type DesktopMinute=Minute & Record<'disk'|'swap'|'load'|'processes'|'tcp'|'udp'|'recv'|'sent',number|null>
export type DesktopHistory={points:DesktopMinute[]|null,traffic:Record<number,NonNullable<AgentNode['traffic']>>|null}
export type FleetPoint={at:number,status:'reply'|'timeout'|'error',ms:number}
type ResourceSample={seen:number,ips?:string[],system?:AgentNode['report'],reading:AgentNode['report']}
export type ReceiverState={
  active:boolean,address:string,choices:string[]|null,error:string,
  agents:Record<number,ResourceSample>
}
export type InstallOptions={tune?:string,public_sub?:boolean}
export type SSHRequest={
  id:number,name:string,ip:string,port:number,user:string,fingerprint:string,password:string,private_key:string,remember:boolean,install:boolean,
  tune?:string,public_sub?:boolean
}
export type SSHStatus={
  last_install?:InstallOptions
  panel?:{phase:string,busy:boolean,message:string}
  user:string,port:number,fingerprint:string,remember:boolean,paused:boolean,error:string,
  sample:ResourceSample
}
export function sshStateOf(ssh:SSHStatus|undefined,now:number){
  return !ssh?.fingerprint?'none':ssh.paused?'paused':ssh.error?'error':!ssh.sample?.seen?'connecting':
    now-ssh.sample.seen>75?'stale':'online'
}

export function agentStateOf(receiver:ReceiverState|undefined,id:number,now:number){
  const sample=receiver?.agents?.[id]
  return !sample?'none':!receiver?.active?'paused':!sample.seen?'pending':now-sample.seen>45?'stale':'online'
}

// Keep the contact address first. Never use discovered addresses to dial or probe.
export function serverIPs(server:LocalServer,state:LocalFleet|undefined,now:number){
  const ssh=state?.ssh?.[server.id]
  const fromSSH=sshStateOf(ssh,now)==='online'?ssh?.sample.ips:undefined
  const fromAgent=agentStateOf(state?.receiver,server.id,now)==='online'?state?.receiver.agents[server.id].ips:undefined
  return [...new Set([server.ip,...server.extra_ips??[],...fromSSH??[],...fromAgent??[]])]
}
export type LocalFleet={
  ssh:Record<number,SSHStatus>,ssh_error:string
  receiver:ReceiverState
  enabled:boolean,device:string,targets:Record<number,string>|null,busy:boolean,error:string,updated:number,
  devices:string[]|null,rows:{id:number,ip:string,samples:FleetPoint[]|null}[]|null
}
export type Panel={id:string,name:string,url:string,remember:boolean}
export type SystemState={active:boolean,pending:boolean,warning:string}
export type Info={version:string,paired_installers?:boolean,core:string,os:string,arch:string,xray:string,source:string,notice:string,system:SystemState}
export type Overview={servers:(AgentNode&{local?:boolean})[],panel_version:string,web_path?:string,server_time:number,features:{nodes?:boolean,metric_history?:boolean,host_tuning?:boolean,speedtest?:boolean,proxy_monitors:boolean,manage_proxies?:boolean,timeline?:boolean}}
export type Version={latest:string,prerelease:boolean,update_available:boolean,release_url:string}
export type Probe={sent:number,received:number,min_ms:number,avg_ms:number,max_ms:number,jitter_ms:number,loss_pct:number}
type Transfer={bits_per_second:number,bytes:number,seconds:number,streams:number}
export type LineReport={tcp:Probe,udp?:Probe,down?:Transfer,up?:Transfer,warnings?:string[],port:number}
export type MCPToolInfo={name:string,title:string,description:string,read_only:boolean}
export type MCPLogEntry={time:number,tool:string,ok:boolean,duration_ms:number,summary:string}
export type MCPAgentStatus={
  id:string,name:string,description:string,transport:'stdio'|'http',config_path:string,
  detected:boolean,configured:boolean,up_to_date:boolean,needs_sync:boolean,snippet:string
}
export type MCPStatusView={
  enabled:boolean,running:boolean,port:number,endpoint:string,executable:string,allow_write:boolean,
  token:string,error:string,tools:MCPToolInfo[],logs:MCPLogEntry[],agents:MCPAgentStatus[]
}
export type MCPTestResult={ok:boolean,protocol_version:string,server_name:string,tool_count:number,latency_ms:number,message:string}
export type MCPUpdateRequest={enabled?:boolean,port?:number,allow_write?:boolean,rotate_token?:boolean}
interface Desk {
  Tune(id:string,target:number,request:TuneRequest,grant:string):Promise<TunePlan>
  TestLine(id:string,target:number,bandwidth:boolean):Promise<LineReport>
  Info():Promise<Info>
  PanelServer(panel:string,node:number):Promise<AgentNode>
  PanelMetrics(panel:string,node:number,seconds:number):Promise<AgentMetricPoint[]|null>
  PanelPorts(panel:string,node:number):Promise<PortSnapshot>
  FleetMetrics(id:number,seconds:number):Promise<DesktopHistory>
  SaveMonitorCSV?(csv:string):Promise<void>
  Fleet(action:'status'|'start'|'stop'|'configure'|'refresh',device:string):Promise<LocalFleet>
  SSHFingerprint(ip:string,port:number):Promise<string>
  ConnectSSH(input:SSHRequest):Promise<number>
  SSHControl(action:'pause'|'resume'|'forget'|'install',id:number):Promise<void>
  DeploySSHPanel(id:number,opts:InstallOptions):Promise<void>
  OpenSSHPanel(id:number):Promise<string>
  AgentControl(action:'start'|'stop'|'pair'|'revoke',id:number,address:string):Promise<string>
  LocalServers():Promise<LocalServer[]>
  ChangeLocalServer(action:'add'|'edit'|'remove',before:LocalServer,next:LocalServer):Promise<LocalServer[]>
  Panels():Promise<Panel[]>
  Connect(name:string,url:string,key:string,remember:boolean,confirmHTTP:boolean):Promise<Panel>
  Forget(id:string):Promise<void>
  Overview(id:string):Promise<Overview>
  Timeline(id:string):Promise<Timeline>
  Checks(id:string):Promise<Monitor[]>
  CheckDetail(id:string,monitor:number,seconds:number):Promise<CheckDetail>
  Recheck(id:string,monitor:number):Promise<ProxyProbe>
  MCPStatus?():Promise<MCPStatusView>
  ConfigureMCP?(req:MCPUpdateRequest):Promise<MCPStatusView>
  TestMCP?():Promise<MCPTestResult>
  MCPAgents?():Promise<MCPAgentStatus[]>
  ConfigureMCPAgent?(agentID:string,action:'install'|'remove'):Promise<MCPStatusView>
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

export const exportError=ref('')
export async function saveMonitorCSV(csv:string){
  try{
    const save=desk().SaveMonitorCSV
    if(save)await save(csv)
    else downloadBlob(new Blob([csv],{type:'text/csv;charset=utf-8'}),'1s-ui-monitor.csv')
  }catch(e){exportError.value=message(e)}
}
