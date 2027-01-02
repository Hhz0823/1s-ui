<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref, shallowReactive, shallowRef, watch } from 'vue'
import { useNow } from '@vueuse/core'
import { ArrowDownWideNarrow, ArrowUpNarrowWide, Eye, EyeOff, Pause, Play } from '@lucide/vue'
import {useI18n} from 'vue-i18n'
import {useFleetPreferences} from '@/utils/fleetPreferences'
import {useMonitorPage} from '@/utils/monitorPage'
import {compareMetric} from '@/utils/proxyPanel'
import type {AgentMetricSample,AgentNode} from '@/types/agents'
import {sparkSeries,type FleetTimeline,type Metric} from '@/utils/fleetTimeline'
import {liveSample,localNode,localTimeline} from './fleetData'
import {classifyResourceHost,countResourceFilters,fleetResourceReadState,matchesResourceFilter,resourceFilterOptions,type ResourceFilter} from './fleetResource'
import {saveMonitorCSV} from './native'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Icons } from '@/components/ui/icons'
import PanelSearch from '@/components/PanelSearch.vue'
import RegionFlag from '@/components/RegionFlag.vue'
import FleetSummary from '@/components/monitor/FleetSummary.vue'
import PriceTags from '@/components/monitor/PriceTags.vue'
import RenewalBook from '@/components/monitor/RenewalBook.vue'
import Line from '@/components/dashboard/SvgLineChart.vue'
import UsageBar from '@/components/monitor/UsageBar.vue'
import { copyText } from '@/utils/clipboard'
import { billingFields,dateInput,nextBillingDate,serverIssues,trafficPercent,trafficUsed,issueKinds,type Billing,type ServerIssue,bytes,maskedAddress, rate, regionName, usagePercent, usageText, uptimeText } from '@/utils/monitor'
import ServerIPs from './ServerIPs.vue'
import { desk, message, website, serverIPs, sshStateOf, agentStateOf, type DesktopHistory, type FleetPoint, type LocalFleet, type LocalServer } from './native'

const FleetPreferences=defineAsyncComponent(()=>import('@/components/monitor/FleetPreferences.vue'))
const FleetReplay=defineAsyncComponent(()=>import('@/components/monitor/FleetReplay.vue'))
const FleetWall=defineAsyncComponent(()=>import('@/components/monitor/FleetWall.vue'))
const FleetHistory=defineAsyncComponent(()=>import('./FleetHistory.vue'))
const {t}=useI18n()
const prefs=useFleetPreferences()
const tune=ref(false),compact=ref(false),charts=ref(false)
const wall=defineModel<boolean>('wall',{required:true})
const filter=defineModel<string>('filter',{required:true})
const book=ref<InstanceType<typeof RenewalBook>>()
const saved=shallowRef<DesktopHistory>(),historyError=ref(''),updated=ref(0)
const recent=shallowReactive(new Map<number,AgentMetricSample[]>())
let readMinute=-1
const props=defineProps<{servers:LocalServer[],mac:boolean}>()
const emit=defineEmits<{attention:[count:number],inventory:[],bind:[],ssh:[server?:LocalServer],'update:servers':[rows:LocalServer[]]}>()
const state=shallowRef<LocalFleet>()
const error=ref(''),fetchError=ref(''),busy=ref(false),settings=ref(false),device=ref('')
const receiver=computed(()=>state.value?.receiver)
const setup=ref(false),bindIP=ref(''),peer=ref(''),working=ref(false),issue=ref('')
const invite=ref(''),copied=ref(false),expires=ref(0)
const region=ref(''),query=ref(''),group=ref(''),order=ref('default'),desc=ref(true)
const category=ref(''),resourceFilter=ref<ResourceFilter>('all')
watch(filter,()=>{category.value=''})
const selected=defineModel<number>('focus')
const reveal=ref(false)
const phases:Record<string,string>={
  inspect:'正在检查现有安装和系统环境',package:'正在获取并校验安装包',upload:'正在通过 SSH 上传',
  verify:'正在核对 SHA-256 并预检',install:'正在安装 1S-UI 与双内核',start:'正在启动并检查面板',
  tune:'正在应用网络加速调优',
  ready:'1S-UI '+__APP_VERSION__+' 安装成功',existing:'已有 1S-UI，已跳过安装',error:'安装未完成'
}
const deployOrder=['inspect','package','upload','verify','install','start','tune']
const deployTune=ref('bbr'),deployPublicSub=ref(false)
const deployModes:Record<string,string>={bbr:'BBR 加速',adaptive:'自适应',tcp:'TCP',quic:'QUIC',balanced:'均衡',off:'暂不调整'}
function deployPercent(phase?:string){
  const i=deployOrder.indexOf(phase||'')
  return i<0?0:Math.round(((i+1)/deployOrder.length)*100)
}
const now=useNow({interval:5000})
const seconds=computed(()=>Math.floor(now.value.getTime()/1000))
const clock=new Intl.DateTimeFormat('zh-CN',{hour:'2-digit',minute:'2-digit',second:'2-digit',hourCycle:'h23'})
const time=(at:number)=>clock.format(at*1000)
function processes(cores:NonNullable<AgentNode['report']['cores']>){
  return [cores.panel_running?'1S-UI (内置 1S-Core)':'',cores.singbox_running?'sing-box':'',cores.xray_running?'Xray':''].filter(Boolean).join(' · ')||'未检测到'
}
function hasPanelShortcut(r:{sshState:string,report?:AgentNode['report'],ssh?:{panel?:{phase?:string}}}){
  return r.sshState==='online'&&(!!r.report?.cores?.panel_running||['ready','existing'].includes(r.ssh?.panel?.phase||''))
}
const pct=(value?:number)=>value==null?'—':Number(value.toFixed(1))+'%'
const ms=(value?:number)=>value==null?'—':Number(value.toFixed(1))+' ms'
const percent=(lost:number,n:number)=>n?Number((100*lost/n).toFixed(1))+'%':'—'
const mean=(values:number[])=>values.length?values.reduce((a,b)=>a+b,0)/values.length:undefined
const groups=computed(()=>[...new Set(props.servers.map(s=>s.group||s.provider))].sort())
const valid=(p:FleetPoint)=>p.status!=='error'
const reply=(p:FleetPoint)=>p.status==='reply'

const readState=computed(()=>fleetResourceReadState(state.value,fetchError.value))
const rows=computed(()=>{
  const f=state.value
  const rs=readState.value
  const samples=new Map(f?.rows?.map(r=>[r.id,r]))
  return props.servers.map(s=>{
    const probe=samples.get(s.id)
    const allowed=f?.targets?.[s.id]===s.ip
    const probing=!!(allowed&&f?.enabled)
    const history=allowed&&probe?.ip===s.ip?(probe.samples??[]).filter(p=>p.at<=seconds.value+5&&seconds.value-p.at<3600):[]
    const last=history.at(-1)
    const status:keyof typeof statusText=!f?'loading':!allowed?'waiting':!f?.enabled?'paused':!last?'pending':seconds.value-last.at>75?'stale':last.status
    const probeText=status==='waiting'&&!f?.enabled?'探测未开启':statusText[status]
    const sent=history.filter(valid).length
    const lost=history.filter(p=>p.status==='timeout').length
    // SSH hints (username and port) are not an authenticated connection.
    const info=f?.ssh?.[s.id]
    const ssh=info?.fingerprint?info:undefined
    const agent=f?.receiver?.agents?.[s.id]
    const sshState=sshStateOf(ssh,seconds.value)
    const agentState=agentStateOf(f?.receiver,s.id,seconds.value)
    const viaSSH=sshState==='online'
    const ips=serverIPs(s,f,seconds.value)
    const sample=viaSSH?ssh?.sample:agentState==='online'?agent:undefined
    const report=sample?{...sample.reading,...sample.system}:undefined
    const resource=classifyResourceHost(sshState,agentState,rs)
    const configured=resource.configured
    const resourceError=resource.hasAnomaly
    const source=ssh&&(viaSSH||agentState!=='online')?'SSH '+sshText[sshState]:
      agent?'Agent '+agentText[agentState]:!f?(error.value?'状态未知':'读取中'):rs.readError?'状态未知':probing?'仅网络监控':'未配置资源采集'
    const delay=status==='reply'?last?.ms:undefined
    const node=localNode(s,ips,now.value.getTime(),saved.value?.traffic?.[s.id])
    node.online=!!report||delay!=null
    node.last_seen=sample?.seen??0
    if(report)Object.assign(node.report,report)
    if(probing&&last&&['reply','timeout'].includes(status))node.latency={last_ms:delay,loss_pct:sent?100*lost/sent:undefined,samples:sent}
    node.latency_history=history.filter(valid).map(p=>({time:p.at,ms:p.ms,ok:reply(p)}))
    node.history=recent.get(s.id)
    const warnings=serverIssues(node,undefined,now.value.getTime(),prefs.value.limits).filter(i=>i.kind!=='offline')
    if(['timeout','error','stale'].includes(status))warnings.unshift({kind:'network',label:'monitor.latency',value:statusText[status]})
    if(resourceError)warnings.push({kind:'offline',label:'agent.offline',value:resource.anomalyChannels.join(' / ')})
    if(ssh?.panel?.phase==='error')warnings.push({kind:'resources',label:'agent.installCommands',value:phases.error})
    return {s,ips,status,probeText,probing,history,last,sent,lost,agent,agentState,report,ssh,sshState,source,viaSSH,configured,resourceError,resource,delay,node,warnings} as const
  })
})
const sshText={none:'未授权',paused:'已暂停',error:'异常',connecting:'连接中',stale:'采样超时',online:'在线'}
const agentText={none:'未配对',paused:'接收暂停',pending:'等待上报',stale:'心跳超时',online:'在线'}
const statusText={loading:'读取中',waiting:'探测待授权',pending:'采样中',paused:'探测已暂停',stale:'已过时',error:'检测失败',timeout:'超时',reply:'已应答'}
const current=computed(()=>rows.value.find(r=>r.s.id===selected.value))
watch([selected,()=>current.value?.ssh?.last_install?.tune,()=>current.value?.ssh?.last_install?.public_sub],()=>{
  const opts=current.value?.ssh?.last_install
  deployTune.value=opts?.tune||'bbr'
  deployPublicSub.value=!!opts?.public_sub
},{immediate:true})
const addressCount=computed(()=>rows.value.reduce((n,r)=>n+r.ips.length,0))
const needsConfig=computed(()=>rows.value.filter(r=>r.status==='waiting').length)
const nodes=computed(()=>rows.value.map(r=>r.node))
const issues=computed(()=>new Map<number,ServerIssue[]>(rows.value.filter(r=>r.warnings.length).map(r=>[r.s.id,r.warnings])))
watch(()=>issues.value.size,count=>emit('attention',count),{immediate:true})
const scope=computed(()=>rows.value.filter(r=>(!region.value||r.s.region===region.value)&&(!group.value||r.node.group===group.value)))
const configured=computed(()=>scope.value.filter(r=>r.configured))
const live=computed(()=>configured.value.filter(r=>r.resource.live).length)
const probing=computed(()=>scope.value.filter(r=>r.probing))
const networkOnly=computed(()=>probing.value.filter(r=>r.resource.status==='unconfigured'))
const responded=computed(()=>scope.value.filter(r=>r.status==='reply'))
const attention=computed(()=>scope.value.filter(r=>r.warnings.length))
const searched=computed(()=>{
  const q=query.value.toLowerCase().trim()
  return !q?scope.value:scope.value.filter(({s,ips})=>
    [s.name,s.provider,s.region,s.service_id,...ips,s.plan,s.group,s.tags,s.remark,regionName(s.region,'zhHans')].some(v=>v?.toLowerCase().includes(q)))
})
const matchesPrimary=(r:typeof rows.value[number])=>{
  const ok=filter.value==='reply'?r.status==='reply':filter.value==='attention'?r.warnings.length>0:
    filter.value==='network'?r.probing&&r.resource.status==='unconfigured':true
  return ok&&(!category.value||r.warnings.some(w=>w.kind===category.value))
}
const statusBase=computed(()=>searched.value.filter(r=>matchesResourceFilter(r.resource,resourceFilter.value)))
const statusCounts=computed(()=>({
  all:statusBase.value.length,
  reply:statusBase.value.filter(r=>r.status==='reply').length,
  network:statusBase.value.filter(r=>r.probing&&r.resource.status==='unconfigured').length,
  attention:statusBase.value.filter(r=>r.warnings.length>0).length,
}))
const resourceBase=computed(()=>searched.value.filter(matchesPrimary))
const resourceCounts=computed(()=>countResourceFilters(resourceBase.value))
const showAlerts=computed(()=>filter.value==='attention'||resourceFilter.value==='error'||prefs.value.visible.alerts!==false)
const issueCounts=computed(()=>{
  const active=statusBase.value.filter(r=>r.warnings.length)
  return issueKinds.map(kind=>({kind,count:active.filter(r=>r.warnings.some(w=>w.kind===kind)).length}))
})
const resourceFilterTitle=computed(()=>{
  const base='按 SSH / Agent 资源采集状态筛选（SSH 与 Agent 共存时按单台计算；仅网络应答不计入资源在线）'
  return resourceCounts.value.partialAnomaly
    ?`${base}；当前有 ${resourceCounts.value.partialAnomaly} 台双通道服务器一通道在线、另一通道异常，同时可在这两项中定位`
    :base
})
function rowNotice(warnings:readonly ServerIssue[]){
  return (resourceFilter.value==='error'&&warnings.find(w=>w.kind==='offline'))||warnings[0]
}
const sent=computed(()=>scope.value.reduce((n,r)=>n+r.sent,0))
const lost=computed(()=>scope.value.reduce((n,r)=>n+r.lost,0))
const places=computed(()=>{
  const groups=new Map<string,{code:string,count:number,online:number}>()
  for(const r of rows.value) {
    const code=r.s.region
    if(!code)continue
    const place=groups.get(code)??{code,count:0,online:0}
    place.count++
    if(r.status==='reply')place.online++
    groups.set(code,place)
  }
  return [...groups.values()].sort((a,b)=>b.count-a.count)
})
const visible=computed(()=>{
  const list=resourceBase.value.filter(r=>matchesResourceFilter(r.resource,resourceFilter.value))
  if(order.value==='default')return list
  const value=(r:typeof list[number])=>{
    switch(order.value){
      case 'alerts':return r.warnings.length
      case 'cpu':return r.report?.cpu_percent
      case 'mem':return usagePercent(r.report?.memory)
      case 'disk':return usagePercent(r.report?.disk)
      case 'delay':return r.delay
      case 'loss':return r.sent?r.lost/r.sent:undefined
      case 'down':return r.report?.net_rate?.recv
      case 'up':return r.report?.net_rate?.sent
      case 'due':return nextBillingDate(r.node)===Number.MAX_SAFE_INTEGER?undefined:nextBillingDate(r.node)
      case 'traffic':return r.node.traffic?trafficUsed(r.node):undefined
    }
  }
  return list.sort((a,b)=>compareMetric(value(a),value(b),desc.value))
})
const sorts={default:'默认顺序',alerts:'告警',delay:'延迟',loss:'丢包率',cpu:'CPU',mem:'内存',disk:'磁盘',down:'下载速率',up:'上传速率',traffic:'周期流量',due:'到期时间'}
const {page,pages,range,pageItems}=useMonitorPage(visible,[query,region,group,filter,resourceFilter,category,order,desc])
const grid=computed(()=>prefs.value.columns?{'--width':100/Math.max(1,Math.min(prefs.value.columns,pageItems.value.length))+'%'}:{})
const nextServer=computed(()=>visible.value.find(r=>r.resource.status==='unconfigured')?.s)
function clear(){
  filter.value='all';resourceFilter.value='all';query.value='';region.value='';group.value='';category.value='';page.value=1
}
defineExpose({clear})
function series(samples:FleetPoint[]){
  const rtt=samples.map(p=>reply(p)?p.ms:null)
  return {labels:samples.map(p=>time(p.at)),failures:samples.map(p=>Number(p.status==='timeout')),datasets:[
    {data:rtt,label:'直连延迟',borderColor:'var(--signal-blue)',fill:true,fade:true,tension:.25},
  ]}
}
const timeline=computed(()=>localTimeline(scope.value,saved.value?.points??[],seconds.value))
const wallTimeline=computed(()=>localTimeline(rows.value,saved.value?.points??[],seconds.value))
const sparks=computed(()=>new Map([...wallTimeline.value.series].map(([id,series])=>[id,sparkSeries(series,true)])))
const replay=shallowRef<{nodes:AgentNode[],timeline:FleetTimeline,index?:number,metric?:Metric,server?:number}>()
function inspect(index?:number,metric:Metric='ping',server?:number){
  replay.value={nodes:scope.value.map(r=>r.node),timeline:timeline.value,index,metric,server}
}
function openServer(id:number){selected.value=id}
async function saveBilling(id:number,before:Billing,b:Billing){
  const row=rows.value.find(r=>r.s.id===id)
  if(!row||JSON.stringify(billingFields(row.node))!==JSON.stringify(before))throw Error('服务器资料已改变，请重新打开续费管理')
  const s=row.s
  const next={...s,price:b.price,currency:b.currency||s.currency,cycle:b.billing_cycle,expires:dateInput(b.expire_at),
    monthly_due_day:b.monthly_due_day,monthly_due_time:b.monthly_due_time,renewal_url:b.renewal_url}
  emit('update:servers',await desk().ChangeLocalServer('edit',s,next))
}
function recordLive(){
  for(const {s,node,report} of rows.value){
    const sample=report&&liveSample(report,node.last_seen)
    if(!sample)continue
    const samples=recent.get(s.id)??[]
    if(sample.time<=(samples.at(-1)?.time??0))continue
    recent.set(s.id,[...samples,sample].filter(p=>p.time>seconds.value-3600).slice(-240))
  }
}
async function history(force=false){
  const minute=Math.floor(Date.now()/60000)
  if((!force&&readMinute===minute)||!desk().FleetMetrics)return
  readMinute=minute
  try{saved.value=await desk().FleetMetrics(0,3600);historyError.value=''}
  catch(e){historyError.value=message(e)}
}
let timer:number|undefined,closed=false,refreshPending=false
// Keep the current filters, chart and scroll position between SSH authorizations.
watch(()=>props.servers,(servers,prior)=>{
  // Never carry over graph data when a primary address is changed or an ID reused.
  for(const s of prior)if(!servers.some(n=>s.id===n.id&&n.ip===s.ip&&n.provider===s.provider&&n.service_id===s.service_id))recent.delete(s.id)
  saved.value=undefined;readMinute=-1
  if(!groups.value.includes(group.value))group.value=''
  void load()
})
watch(()=>prefs.value.limits.refresh,()=>load())
async function load(action:Parameters<ReturnType<typeof desk>['Fleet']>[0]='status'){
  if(closed)return
  if(busy.value){refreshPending=true;return}
  refreshPending=false
  clearTimeout(timer)
  busy.value=true
  try{
    const v=await desk().Fleet(action,action==='configure'?device.value:'')
    fetchError.value=''
    state.value=v
    recordLive()
    updated.value=Date.now()
    await history(action==='refresh'||!prefs.value.limits.refresh)
    if(!v.enabled&&filter.value==='network')filter.value='all'
    error.value=v.error
    if(action==='configure')settings.value=false
  }catch(e){fetchError.value=error.value=message(e)}
  finally{
    busy.value=false
    if(!closed&&!document.hidden){
      const deploying=action!=='status'||rows.value.some(r=>r.ssh?.panel?.busy)
      const probing=Boolean(state.value?.busy)
      const baseMs=prefs.value.limits.refresh*1000
      const delay=refreshPending?0:deploying?650:probing?Math.min(baseMs||3000,3000):baseMs
      if(refreshPending||deploying||probing||baseMs)timer=window.setTimeout(()=>load(),delay)
    }
  }
}
function resume(){if(document.hidden)clearTimeout(timer);else void load()}
function configure(){
  device.value=props.mac?(state.value?.device||state.value?.devices?.[0]||''):'default'
  settings.value=true
}
function openReceiver(){
  bindIP.value=receiver.value?.choices?.includes(receiver.value.address)?receiver.value.address:receiver.value?.choices?.[0]||''
  issue.value=''
  setup.value=true
}
function clearPair(){
  invite.value=''
  copied.value=false
  peer.value=''
  issue.value=''
}
watch(selected,()=>{clearPair();reveal.value=false;charts.value=false})
watch(charts,()=>{reveal.value=false})
watch(()=>current.value?.agent?.seen,()=>{if(current.value?.agent)clearPair()})
watch(seconds,t=>{if(invite.value&&expires.value<=t)clearPair()})
async function control(action:Parameters<ReturnType<typeof desk>['AgentControl']>[0]){
  if(working.value)return
  working.value=true
  issue.value=''
  const row=current.value
  try{
    if(action==='start'&&!await desk().Confirm('仅在 '+bindIP.value+':18443 开启 HTTPS 指标接收？请先核对私网访问权限。退出应用后自动关闭。'))return
    if(action==='revoke'&&(!row||!await desk().Confirm('撤销「'+row.s.name+'」的上报授权和配对码？重新接入需要再次配对。')))return
    const result=await desk().AgentControl(action,row?.s.id||0,action==='pair'?peer.value.trim():bindIP.value)
    clearPair()
    if(action==='pair'&&row?.s.id===current.value?.s.id&&!closed){
      invite.value=result
      expires.value=Math.floor(Date.now()/1000)+900
    }
    await load()
  }catch(e){issue.value=message(e)}
  finally{working.value=false}
}
async function copyInvite(){
  try{await copyText(invite.value);copied.value=true}
  catch{issue.value='未能复制，请检查剪贴板权限'}
}
function connectSSH(server:LocalServer){
  setup.value=false
  selected.value=undefined
  emit('ssh',server)
}
async function quickPanel(id:number){
  if(working.value)return
  working.value=true
  error.value=''
  try{await website(await desk().OpenSSHPanel(id))}
  catch(e){error.value=message(e)}
  finally{working.value=false}
}
async function manageSSH(action:'pause'|'resume'|'forget'|'install'|'open'){
  const row=current.value
  if(!row||working.value)return
  working.value=true
  issue.value=''
  try{
    if(action==='forget'&&!await desk().Confirm('解除「'+row.s.name+'」的 SSH 监控并清除已保存的 SSH 凭据？本地记录、直连和 Agent 保持不变。'))return
    if(action==='open'){
      await website(await desk().OpenSSHPanel(row.s.id))
      return
    }
    if(action==='install'){
      const opts={tune:deployTune.value,public_sub:deployPublicSub.value}
      const network=opts.tune==='off'?'暂不调整网络':'网络调优采用'+deployModes[opts.tune]
      const subscription=opts.public_sub?'开放 2096 订阅端口':'2096 订阅端口仅本机可用'
      if(!await desk().Confirm('在「'+row.s.name+'」上检查并一键部署 1S-UI '+__APP_VERSION__+'？\n'+network+'，'+subscription+'。\n需要 root 或免密 sudo。已有面板跳过，新服务将启用双内核并开机自启，低内存时自动补充交换空间。'))return
      await desk().DeploySSHPanel(row.s.id,opts)
      await load()
      return
    }
    await desk().SSHControl(action,row.s.id)
    await load()
  }catch(e){issue.value=message(e)}
  finally{working.value=false}
}
onMounted(()=>{
  void load()
  document.addEventListener('visibilitychange',resume)
})
onBeforeUnmount(()=>{
  closed=true
  clearTimeout(timer)
  document.removeEventListener('visibilitychange',resume)
})
</script>

<template>
  <section class="local-fleet">
    <header class="topline">
      <div>
        <h1>{{filter==='attention'?'告警中心':'服务器监控'}}</h1>
        <p>{{mac?'Mac 主控':'本机主控'}} · {{servers.length}} 台 · {{addressCount}} 个 IP
          <template v-if="!state"> · {{error?'状态读取失败':'正在读取状态'}}</template>
          <template v-else-if="state.enabled"> · {{mac?state.device+' 直连':'默认线路探测'}} · {{state.busy?'正在采样':state.updated?time(state.updated):'等待首轮'}}</template>
          <template v-else-if="servers.length"> · {{state.device?'网络探测已暂停':'网络探测未开启'}}</template>
          <template v-else> · SSH 只读监控</template>
        </p>
      </div>
      <div class="top-tools">
        <div class="icon-cluster" role="group" aria-label="快捷工具">
          <Button v-if="servers.length" variant="ghost" size="icon" aria-label="立即检测" title="立即检测" :disabled="busy||state?.busy" @click="load(state?.enabled?'refresh':'status')"><Icons.RefreshCw/></Button>
          <Button v-if="servers.length" variant="ghost" size="icon" aria-label="值守大屏" title="值守大屏" @click="wall=true"><Icons.Monitor/></Button>
          <Button variant="ghost" size="icon" aria-label="监控设置" title="监控设置" @click="tune=true"><Icons.SlidersHorizontal/></Button>
          <Button v-if="servers.length" variant="ghost" size="icon" aria-label="直连设置" title="直连设置" @click="configure"><Icons.Radio/></Button>
        </div>
        <template v-if="servers.length">
        <Button v-if="state?.device" variant="outline" :disabled="busy" @click="load(state.enabled?'stop':'start')">
          <Pause v-if="state.enabled"/><Play v-else/>{{state.enabled?'暂停探测':'恢复探测'}}
        </Button>
        <Button v-else variant="outline" @click="configure"><Icons.Radio/>开启直连探测</Button>
        </template>
        <Button variant="outline" @click="emit('inventory')"><Icons.Server/>管理服务器</Button>
        <Button class="add-ssh" @click="emit('ssh')"><Icons.Plus/>SSH 添加</Button>
      </div>
    </header>
    <v-alert v-if="historyError" type="warning" density="compact" variant="tonal">{{historyError}} <Button variant="link" @click="history(true)">重试</Button></v-alert>
    <v-alert v-if="error" type="warning" density="compact" variant="tonal">{{error}}</v-alert>
    <v-alert v-if="state?.device&&needsConfig" type="info" density="compact" variant="tonal">
      {{needsConfig}} 台新增或更换了地址，确认后才会进行直连探测。
      <Button variant="link" @click="configure">核对清单</Button>
    </v-alert>
    <v-alert v-if="receiver?.error" type="warning" density="compact" variant="tonal">{{receiver.error}}</v-alert>
    <v-alert v-if="state?.ssh_error" type="warning" density="compact" variant="tonal">{{state.ssh_error}}</v-alert>
    <Card v-if="!servers.length" class="fleet-start">
      <Icons.Server/><h2>添加第一台服务器</h2>
      <p>这台电脑就是监控主控。通过 SSH 读取 Linux 指标，或先在本地清单中登记实例。</p>
      <div class="top-tools">
        <Button @click="emit('ssh')"><Icons.Plus/>通过 SSH 添加</Button>
        <Button variant="outline" @click="emit('inventory')"><Icons.Server/>登记服务器</Button>
        <Button variant="ghost" @click="emit('bind')">绑定已有主控</Button>
      </div>
    </Card>
    <template v-else>
    <div v-if="prefs.visible.online!==false" class="stats">
      <Card><span>网络应答<Icons.Radio/></span>
        <strong v-if="probing.length">{{responded.length}} <small>/ {{probing.length}}</small></strong>
        <strong v-else>—</strong>
      </Card>
      <Card><span>平均延迟<Icons.Activity/></span><strong>{{ms(mean(responded.map(r=>r.delay!)))}}</strong></Card>
      <Card><span>近一小时丢包<Icons.ChartLine/></span><strong>{{percent(lost,sent)}} <small v-if="sent">{{lost}} / {{sent}}</small></strong></Card>
      <Card class="agent-entry">
        <span>{{configured.length?'资源在线':'资源采集'}}<Icons.Cpu/></span>
        <div class="resource-total">
          <strong v-if="configured.length" title="最新有效采样 / 已配置 SSH 或 Agent 的服务器">{{live}} <small>/ {{configured.length}}</small></strong>
          <strong v-else class="no-source">{{!state?'—':readState.readError?'状态未知':'未配置'}}</strong>
          <button type="button" @click="openReceiver">接入设置 <Icons.ChevronRight :size="13"/></button>
        </div>
      </Card>
    </div>
    <FleetSummary v-if="filter!=='attention'" v-model:region="region" probes :nodes="scope.map(r=>r.node)" :regions="places" :paths="[]" :alerts="attention.length"
      :attention="false" @attention="filter='attention'" :visible="prefs.visible" :timeline="timeline" :failed="!!historyError" @inspect="inspect" @retry="history(true)"/>
    <RenewalBook ref="book" :nodes="nodes" :now="now.getTime()" :lead="prefs.limits.lead" :show="prefs.visible.upkeep!==false"
      :save="saveBilling" local :visit="website"/>
    <div class="tools">
      <div class="switches" role="group" aria-label="监控状态">
        <button type="button" :aria-pressed="filter==='all'" @click="filter='all'">全部 <b>{{statusCounts.all}}</b></button>
        <button type="button" :aria-pressed="filter==='reply'" @click="filter='reply'">已应答 <b>{{statusCounts.reply}}</b></button>
        <button v-if="state?.enabled" type="button" :aria-pressed="filter==='network'" @click="filter='network'" title="已开启网络探测，尚未配置资源采集">仅网络 <b>{{statusCounts.network}}</b></button>
        <button type="button" :aria-pressed="filter==='attention'" @click="filter='attention'">需关注 <b>{{statusCounts.attention}}</b></button>
      </div>
      <label class="sort-order resource-filter" :class="{active:resourceFilter!=='all'}">
        <select v-model="resourceFilter" aria-label="资源采集" :title="resourceFilterTitle">
          <option v-for="opt in resourceFilterOptions" :key="opt.value" :value="opt.value">{{opt.label}} · {{resourceCounts[opt.value]}}</option>
        </select><Icons.ChevronDown :size="15" aria-hidden="true"/>
      </label>
      <label class="sort-order" v-if="filter==='attention'">
        <select v-model="category" aria-label="告警类型"><option value="">全部告警</option>
          <option v-for="v in issueCounts" :key="v.kind" :value="v.kind" :disabled="!v.count">{{t('atlas.'+v.kind)}} · {{v.count}}</option>
        </select><Icons.ChevronDown :size="15" aria-hidden="true"/>
      </label>
      <div class="sort-order">
        <select v-model="region" aria-label="地区"><option value="">全部地区</option>
          <option v-for="g in places" :key="g.code" :value="g.code">{{regionName(g.code,'zhHans')||g.code}} · {{g.count}}</option>
        </select><Icons.ChevronDown :size="15" aria-hidden="true"/>
      </div>
      <label v-if="groups.length>1" class="sort-order">
        <select v-model="group" aria-label="分组"><option value="">全部分组</option>
          <option v-for="g in groups" :key="g" :value="g">{{g}}</option>
        </select><Icons.ChevronDown :size="15" aria-hidden="true"/>
      </label>
      <div class="ordering">
        <label class="sort-order"><select v-model="order" aria-label="服务器排序" @change="desc=order!=='due'">
          <option v-for="(name,key) in sorts" :key="key" :value="key">{{name}}</option>
        </select><Icons.ChevronDown :size="15" aria-hidden="true"/></label>
        <Button v-if="order!=='default'" variant="outline" size="icon" :aria-label="desc?'改为升序':'改为降序'" @click="desc=!desc">
          <ArrowDownWideNarrow v-if="desc"/><ArrowUpNarrowWide v-else/>
        </Button>
      </div>
      <Button variant="outline" size="icon" :title="compact?'卡片视图':'精简列表'" :aria-label="compact?'卡片视图':'精简列表'" @click="compact=!compact">
        <Icons.LayoutGrid v-if="compact"/><Icons.Table2 v-else/>
      </Button>
      <Button v-if="prefs.visible.upkeep===false" variant="outline" @click="book?.open()">续费管理</Button>
      <Button v-if="prefs.visible.online===false" variant="outline" @click="openReceiver">接入设置</Button>
      <PanelSearch class="search" label="搜索服务器或 IP" v-model="query"/>
    </div>
    <div v-if="compact&&visible.length" role="region" class="server-table" aria-label="精简服务器列表" tabindex="0">
      <table><thead><tr><th>服务器</th><th>监控来源</th><th>延迟 / 丢包</th><th>CPU</th><th>内存</th><th>磁盘</th>
        <th v-if="prefs.visible.speed!==false">下载 / 上传</th><th>操作</th>
      </tr></thead><tbody>
        <tr v-for="r in pageItems" :key="r.s.id">
          <td><button type="button" @click="selected=r.s.id"><RegionFlag :region="r.s.region" decorative/>{{r.s.name}}</button>
            <small v-if="prefs.visible.address!==false" v-for="ip in r.ips" :key="ip" dir="ltr">{{maskedAddress(ip)}}</small></td>
          <td>{{r.source}}<small v-if="r.warnings.length&&showAlerts" class="notice">{{t(rowNotice(r.warnings).label)}} {{rowNotice(r.warnings).value}}</small></td>
          <td>{{r.delay==null?r.probeText:ms(r.delay)}} / {{percent(r.lost,r.sent)}}</td>
          <td>{{pct(r.report?.cpu_percent)}}</td><td>{{pct(usagePercent(r.report?.memory))}}</td><td>{{pct(usagePercent(r.report?.disk))}}</td>
          <td v-if="prefs.visible.speed!==false">{{rate(r.report?.net_rate?.recv)}} / {{rate(r.report?.net_rate?.sent)}}</td>
          <td class="table-actions">
            <button type="button" @click="r.configured?selected=r.s.id:connectSSH(r.s)">{{r.configured?'详情':'SSH 接入'}}</button>
            <button v-if="hasPanelShortcut(r)" type="button" @click="quickPanel(r.s.id)">面板 ↗</button>
          </td>
        </tr>
      </tbody></table>
    </div>
    <div v-else class="host-grid" :style="grid">
      <Card as="article" v-for="r in pageItems" :key="r.s.id" class="host" :class="{'has-alerts':showAlerts&&r.warnings.length}">
        <button class="inspect-host" type="button" :aria-label="'查看 '+r.s.name+' 的监控详情'" @click="selected=r.s.id"/>
        <header>
          <RegionFlag :region="r.s.region"/><b>{{r.s.name}}</b>
          <span v-if="!r.probing&&r.configured" class="health" :class="{live:!!r.report,error:r.resourceError&&!r.report}"><i class="signal" :class="{on:!!r.report}"/>{{r.source}}</span>
          <span v-else class="health" :class="r.status"><i class="signal" :class="{on:r.status==='reply'}"/>{{r.probeText}}</span>
        </header>
        <div v-if="prefs.visible.address!==false" class="host-addresses muted">
          <span>{{r.s.provider}} · <bdi dir="ltr">{{maskedAddress(r.s.ip)}}</bdi></span>
          <span v-if="r.ips.length>1">{{r.ips[1].includes(':')?'IPv6':'IPv4'}} · <bdi dir="ltr">{{maskedAddress(r.ips[1])}}</bdi>
            <small v-if="r.ips.length>2">+{{r.ips.length-2}}</small>
          </span>
        </div>
        <div class="metrics">
          <div><small>延迟</small><strong>{{ms(r.delay)}}</strong></div>
          <div><small>丢包率</small><strong>{{percent(r.lost,r.sent)}}</strong></div>
          <div class="spark"><Line v-if="r.sent" :data="series(r.history)" spark/></div>
        </div>
        <div v-if="showAlerts&&r.warnings.length" class="alerts">
          <small v-for="w in r.warnings" :key="w.label+w.value" class="notice">{{t(w.label)}} {{w.value}}</small>
        </div>
        <div class="resources" v-if="r.report">
          <UsageBar label="CPU" :value="r.report.cpu_percent"/>
          <UsageBar label="内存" metric="memory" :value="usagePercent(r.report.memory)"/>
          <UsageBar label="磁盘" metric="disk" :value="usagePercent(r.report.disk)"/>
        </div>
        <UsageBar v-if="prefs.visible.period!==false&&r.node.traffic_limit&&r.node.traffic" label="周期流量" :value="trafficPercent(r.node)" :text="bytes(trafficUsed(r.node))+' / '+bytes(r.node.traffic_limit)"/>
        <PriceTags v-if="prefs.visible.charges!==false" :node="r.node" :visit="website" :lead="prefs.limits.lead"/>
        <small class="panel-badge" v-if="prefs.visible.cores!==false&&r.report?.cores">
          {{r.report.cores.panel_running?'代理内核':'独立进程'}} · {{processes(r.report.cores)}}
        </small>
        <span class="panel-badge" v-if="r.ssh?.panel?.phase" :class="{warn:r.ssh.panel.phase==='error'}">{{phases[r.ssh.panel.phase]}}</span>
        <footer>
          <span v-if="!r.probing&&r.configured">{{r.probeText}}</span>
          <span v-else :class="{live:!!r.report,timeout:!r.report&&r.resourceError}">{{r.source}}</span>
          <span v-if="r.report&&prefs.visible.speed!==false">↓ {{rate(r.report.net_rate?.recv)}}　↑ {{rate(r.report.net_rate?.sent)}}
            <button v-if="hasPanelShortcut(r)" class="host-ssh" type="button" :aria-label="'打开 '+r.s.name+' 的服务器面板'" @click.stop="quickPanel(r.s.id)">面板 ↗</button>
          </span>
          <span v-else><template v-if="r.sent">{{r.sent}} 次采样</template>
            <button v-if="hasPanelShortcut(r)" class="host-ssh" type="button" :aria-label="'打开 '+r.s.name+' 的服务器面板'" @click.stop="quickPanel(r.s.id)">面板 ↗</button>
            <button v-else-if="!r.ssh" class="host-ssh" type="button" :aria-label="'通过 SSH 接入 '+r.s.name" @click="connectSSH(r.s)">SSH 接入</button>
            <Icons.ChevronRight v-else :size="14"/>
          </span>
        </footer>
      </Card>
    </div>
    <nav v-if="pages>1" class="pager" aria-label="服务器分页">
      <Button variant="outline" size="sm" :disabled="page===1" @click="page--">上一页</Button>
      <span>{{range}}</span><Button variant="outline" size="sm" :disabled="page===pages" @click="page++">下一页</Button>
    </nav>
    <p v-if="filter==='attention'&&resourceFilter==='all'&&!issues.size&&state&&!error" class="empty" role="status">
      当前没有需要关注的服务器 <Button variant="link" @click="clear">查看全部</Button>
    </p>
    <p v-else-if="!visible.length" class="empty">
      {{filter==='network'&&resourceFilter==='all'&&!query.trim()&&probing.length&&!networkOnly.length?'当前范围内开启网络探测的服务器都已配置资源采集。':'没有匹配的服务器'}}
      <Button variant="link" @click="clear">清除筛选</Button>
    </p>
    <p class="muted">网络应答按 ICMP 回包统计。资源在线只统计已配置 SSH 或 Agent 的服务器，两种方式同时使用时每台只计一次。</p>
    </template>
    <v-dialog v-model="settings" max-width="460" aria-label="直连监控设置">
      <v-card>
        <v-card-title>直连监控设置</v-card-title>
        <v-card-text class="probe-settings">
          <p v-if="mac">每 30 秒向本地清单里的 {{servers.length}} 台发送一次 ICMP 探测。仅探测使用所选物理网卡，服务器可以看到该网络的公网出口。</p>
          <p v-else>每 30 秒通过系统默认网络向本地清单里的 {{servers.length}} 台发送一次 ICMP 探测，服务器可以看到本机当前网络的公网出口。</p>
          <v-select v-if="mac" v-model="device" :items="state?.devices||[]" label="物理网卡" hide-details/>
          <p>{{mac?'网卡断开后不切换线路。':''}}新地址需要重新确认。退出应用后停止采样，在{{mac?'菜单栏':'托盘'}}运行时继续。</p>
          <v-alert v-if="error" type="warning" density="compact" variant="tonal">{{error}}</v-alert>
        </v-card-text>
        <v-card-actions><v-spacer/><Button variant="outline" @click="settings=false">取消</Button>
          <Button :disabled="busy||(mac&&!state?.devices?.includes(device))" @click="load('configure')">确认并启用</Button>
        </v-card-actions>
      </v-card>
    </v-dialog>
    <v-dialog v-model="setup" aria-labelledby="resource-title" max-width="500" scrollable>
      <v-card>
        <v-card-title id="resource-title">{{current?'Agent 接收设置':'资源采集设置'}}</v-card-title>
        <v-card-text class="probe-settings source-options">
          <template v-if="!current">
            <p>网络探测只测延迟和丢包。查看 CPU、内存和磁盘需要逐台授权，已配置 {{configured.length}} 台，资源在线 {{live}} 台。</p>
            <div class="agent-title"><b>SSH 采集</b><span>{{configured.filter(r=>r.ssh).length}} 台已配置</span></div>
            <p>只需监控时取消勾选「自动安装」。勾选「记住凭据」可在重启后继续采集。</p>
            <Button v-if="nextServer" variant="outline" @click="connectSSH(nextServer)"><Icons.KeyRound/>通过 SSH 接入</Button>
            <div class="agent-title"><b>Agent 私网上报</b><span>{{configured.filter(r=>r.agent).length}} 台已配对</span></div>
          </template>
          <p v-if="current">每台服务器单独配对。新版 Agent 添加 -extended 后，还可上报网卡公网 IP、负载、连接数和独立核心进程状态。</p>
          <p v-if="receiver?.active">正在接收 · {{receiver.address}}:18443<br>打开服务器卡片，填写对应的 Tailscale 地址以配对。</p>
          <template v-else>
            <v-select v-if="receiver?.choices?.length" :label="(mac?'Mac':'本机')+' 私网地址'" v-model="bindIP" :items="receiver.choices" hide-details/>
            <v-alert v-else type="info" density="compact" variant="tonal">未检测到私网地址。请先在本机连接 Tailscale。</v-alert>
            <p v-if="receiver?.choices?.length">仅在所选私网地址使用 HTTPS 和 TCP 18443。请将访问范围限制在信任的服务器。开启接收不会自动安装 Agent。</p>
          </template>
          <p v-if="receiver?.active||receiver?.choices?.length">退出应用或私网断开后需重新开启接收。配对记录保留在本机。</p>
          <v-alert v-if="issue" type="warning" density="compact" variant="tonal">{{issue}}</v-alert>
        </v-card-text>
        <v-card-actions><v-spacer/><Button variant="outline" @click="setup=false">关闭</Button>
          <Button :disabled="working||(!receiver?.active&&!bindIP)" @click="control(receiver?.active?'stop':'start')">{{receiver?.active?'暂停接收':'开启接收'}}</Button>
        </v-card-actions>
      </v-card>
    </v-dialog>
    <FleetPreferences v-if="tune" v-model="prefs" grid desktop @close="tune=false"/>
    <FleetWall v-if="wall" probes :nodes="nodes" :paths="[]" :regions="places" :issues="issues" :updated="updated||now.getTime()" :sparks="sparks"
      :timeline="wallTimeline" :stale="!!error" :manual="!prefs.limits.refresh" :history-error="!!historyError" @retry="history(true)" @close="wall=false"/>
    <FleetReplay v-if="replay" v-bind="replay" :open-server="openServer" :saveCSV="saveMonitorCSV" @close="replay=undefined"/>
    <v-dialog v-if="current&&!charts" :model-value="true" :aria-label="current.s.name" max-width="560" scrollable @update:model-value="!$event&&(selected=undefined)">
      <v-card>
        <v-card-title>{{current.s.name}}</v-card-title>
        <v-card-text class="probe-settings">
          <v-alert v-if="issue&&!setup" type="warning" density="compact" variant="tonal">{{issue}}</v-alert>
          <div class="address-title">
            <span>{{current.s.provider}}{{current.s.plan?' · '+current.s.plan:''}} · {{current.ips.length}} 个 IP</span>
            <Button variant="ghost" size="sm" @click="reveal=!reveal">
              <EyeOff v-if="reveal"/><Eye v-else/>{{reveal?'隐藏 IP':'显示完整 IP'}}
            </Button>
          </div>
          <ServerIPs :server="current.s" :ips="current.ips" :reveal="reveal"/>
          <div class="plot" v-if="current.sent"><Line :data="series(current.history)" :options="{scales:{y:{ticks:{callback:ms}}}}"/></div>
          <p v-if="current.sent">最近应答 {{ms(current.delay)}}　·　丢包 {{current.lost}} / {{current.sent}}　·　{{current.last?time(current.last.at):'待采样'}}</p>
          <p v-else>{{current.probeText}}</p>
          <div class="history-actions">
            <Button variant="outline" size="sm" @click="charts=true"><Icons.ChartLine/>监控历史</Button>
            <Button v-if="timeline.series.has(current.s.id)" variant="outline" size="sm" @click="inspect(undefined,current.report?'down':'ping',current.s.id)">对比回放</Button>
            <Button variant="ghost" size="sm" @click="book?.open(current.node)">续费设置</Button>
          </div>
          <div class="alerts" v-if="current.warnings.length"><small class="notice" v-for="w in current.warnings" :key="w.label+w.value">{{t(w.label)}} {{w.value}}</small></div>
          <details class="ports-info">
            <summary>端口流量与代理监测</summary>
            <p>需要 VPS 面板的监控授权。已绑定的面板可从侧栏「监控来源」打开，在服务器详情中查看端口流量。</p>
            <Button variant="outline" size="sm" @click="selected=undefined;emit('bind')">绑定 VPS 面板</Button>
          </details>
          <p v-if="current.node.remark">{{current.node.remark}}</p>
          <div class="agent-title">
            <b>SSH · {{sshText[current.sshState]}}</b>
            <span v-if="current.ssh?.sample.seen">上次采样 {{time(current.ssh.sample.seen)}}</span>
          </div>
          <div v-if="current.ssh" class="ssh-actions">
            <span>{{current.ssh.user}} · 端口 {{current.ssh.port}} · {{current.ssh.remember?'已记住':'仅本次'}}</span>
            <Button size="sm" variant="outline" :disabled="working||current.ssh.panel?.busy" @click="manageSSH(current.ssh.paused||current.ssh.error?'resume':'pause')">{{current.ssh.error?'重试':current.ssh.paused?'恢复':'暂停'}}</Button>
            <Button size="sm" variant="outline" :disabled="working||current.ssh.panel?.busy" @click="manageSSH('forget')">解除连接</Button>
          </div>
          <template v-else>
            <p v-if="!current.agent">通过 SSH 授权后可查看 CPU、内存、磁盘和流量。只需监控时取消勾选「自动安装」。</p>
            <Button variant="outline" @click="connectSSH(current.s)"><Icons.KeyRound/>通过 SSH 接入</Button>
          </template>
          <p v-if="current.ssh?.error">{{current.ssh.error}}</p>
          <section v-if="current.ssh&&!current.ssh.paused" class="ssh-panel">
            <b role="status">{{phases[current.ssh.panel?.phase||'']||'1S-UI 面板'}}</b>
            <template v-if="current.ssh.panel?.busy">
              <v-progress-linear :model-value="deployPercent(current.ssh.panel.phase)" color="primary" height="6" rounded/>
              <small>步骤 {{Math.max(1,deployOrder.indexOf(current.ssh.panel.phase)+1)}} / {{deployOrder.length}} · 可关闭详情，请保持桌面程序运行。</small>
            </template>
            <template v-else>
              <p v-if="current.ssh.panel?.message" class="warn">{{current.ssh.panel.message}}</p>
              <p v-else-if="current.ssh.panel?.phase==='ready'">首次打开请创建管理员。SSH 通道仅本机可用，有效期 30 分钟。</p>
              <p v-else>默认通过 SSH 访问服务器本机的 2095 端口，自定义面板请使用原入口。</p>
              <div v-if="!['ready','existing'].includes(current.ssh.panel?.phase||'')" class="deploy-inline">
                <label>网络调优
                  <select v-model="deployTune" aria-label="一键部署网络调优">
                    <option v-for="(label,value) in deployModes" :key="value" :value="value">{{label}}</option>
                  </select>
                </label>
                <label class="inline-check"><input type="checkbox" v-model="deployPublicSub"/>开放 2096 订阅端口</label>
              </div>
              <div class="ssh-actions">
                <Button v-if="!['ready','existing'].includes(current.ssh.panel?.phase||'')" size="sm" :disabled="working||!!current.ssh.error" @click="manageSSH('install')">{{current.ssh.panel?.phase==='error'?'重新检查并部署':'一键部署 1S-UI'}}</Button>
                <Button size="sm" :variant="['ready','existing'].includes(current.ssh.panel?.phase||'')?'default':'outline'" :disabled="working||!!current.ssh.error" @click="manageSSH('open')">打开面板<Icons.ArrowUpRight/></Button>
              </div>
            </template>
          </section>
          <div class="agent-title"><b>Agent · {{invite?'等待配对':agentText[current.agentState]}}</b><span v-if="current.agent?.seen">上次心跳 {{time(current.agent.seen)}}</span></div>
          <template v-if="current.report">
            <b>资源指标 · {{current.viaSSH?'SSH':'Agent'}}</b>
            <div class="resources">
              <UsageBar label="CPU" :value="current.report.cpu_percent" :detail="current.report.cpu_cores+' 核'"/>
              <UsageBar label="内存" metric="memory" :value="usagePercent(current.report.memory)" :detail="usageText(current.report.memory)"/>
              <UsageBar label="磁盘" metric="disk" :value="usagePercent(current.report.disk)" :detail="usageText(current.report.disk)"/>
            </div>
            <p v-if="current.report.cores">{{current.report.cores.panel_running?'代理内核':'独立进程'}}　{{processes(current.report.cores)}}<template v-if="!current.report.cores.panel_running">。面板内嵌核心的运行状态请在面板查看。</template></p>
            <p>实时速率　↓ {{rate(current.report.net_rate?.recv)}}　↑ {{rate(current.report.net_rate?.sent)}}<br>
              <template v-if="current.report.network">累计流量　↓ {{bytes(current.report.network.recv)}}　↑ {{bytes(current.report.network.sent)}}<br></template>
              运行时间　{{uptimeText(current.report.uptime,$t)}}</p>
          </template>
          <template v-if="!receiver?.active"><p v-if="!current.ssh">也可以启用私网接收，让服务器上的只读 Agent 上报指标。</p></template>
          <template v-else-if="!current.agent">
            <template v-if="!invite">
              <p>先确认服务器已接入同一私网。配对码仅允许指定的私网地址使用一次，15 分钟内有效。</p>
              <v-text-field v-model="peer" label="服务器的 Tailscale IPv4 地址" placeholder="100.x.x.x" autocomplete="off" hide-details/>
            </template>
            <p v-else>配对码在 {{time(expires)}} 前有效。请仅通过安全通道交给对应服务器，勿公开或粘贴到聊天中。</p>
          </template>
          <p v-else-if="current.agentState!=='online'">每 15 秒上报一次，超过 45 秒未收到心跳时暂停显示资源数据。</p>
        </v-card-text>
        <v-card-actions>
          <Button v-if="current.agent||invite" variant="outline" :disabled="working" @click="control('revoke')">撤销授权</Button>
          <v-spacer/><Button variant="outline" @click="selected=undefined">关闭</Button>
          <Button v-if="!receiver?.active" @click="openReceiver">接收设置</Button>
          <Button v-else-if="invite" @click="copyInvite">{{copied?'已复制':'复制配对码'}}</Button>
          <Button v-else-if="!current.agent" :disabled="working||!peer.trim()" @click="control('pair')">生成配对码</Button>
        </v-card-actions>
      </v-card>
    </v-dialog>
    <FleetHistory v-if="charts&&current" :key="current.s.id" :node="current.node" :source="current.source" :updated="updated" @close="charts=false"/>
  </section>
</template>

<style scoped>
.fleet-start{align-items:center;text-align:center;padding:60px 20px;gap:16px}
.fleet-start>svg{width:32px;height:32px;color:var(--ui-link)}
.fleet-start p{color:var(--ui-secondary);max-width:36em;font-size:.88rem}
.stats.compact{grid-template-columns:repeat(2,minmax(0,1fr))}
.ssh-actions{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
.ssh-actions span{margin-right:auto}
.ssh-panel{display:grid;gap:8px;border:1px solid var(--ui-separator);border-radius:12px;padding:13px 15px;background:color-mix(in srgb,var(--ui-control) 55%,transparent)}
.deploy-inline{display:flex;flex-wrap:wrap;align-items:center;gap:10px 14px;font-size:.8rem;color:var(--ui-secondary)}
.deploy-inline label{display:inline-flex;align-items:center;gap:6px}
.deploy-inline select{border:1px solid var(--ui-separator);border-radius:7px;padding:4px 8px;background:var(--ui-surface);color:var(--ui-label);font-size:.79rem}
.deploy-inline input[type=checkbox]{appearance:auto;accent-color:var(--ui-link);width:14px;height:14px}
.ssh-panel p,.ssh-panel small,.panel-badge{font-size:.79rem;color:var(--ui-secondary)}
.ssh-panel .warn,.panel-badge.warn{color:rgb(var(--v-theme-warning))}
.icon-cluster{display:inline-flex;align-items:center;padding:2px;gap:2px;background:var(--card-glass,var(--ui-surface));backdrop-filter:var(--card-blur,none);-webkit-backdrop-filter:var(--card-blur,none);border:1px solid var(--card-glass-border,var(--ui-separator));border-radius:calc(var(--ui-radius-control) + 2px);box-shadow:var(--ui-shadow)}
.icon-cluster :deep([data-slot="button"]){width:32px;height:32px;border-radius:calc(var(--ui-radius-control) - 1px);color:var(--ui-secondary)}
.icon-cluster :deep([data-slot="button"]:hover){color:var(--ui-link);background:color-mix(in srgb,var(--ui-link) 12%,transparent)}
.add-ssh{box-shadow:0 4px 16px color-mix(in srgb,var(--ui-action) 34%,transparent)}
.stats,.host-grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:15px}
.stats>[data-slot],.host{
  gap:8px;min-width:0;padding:16px 19px;box-shadow:var(--ui-shadow);
  border-color:var(--card-glass-border,var(--ui-separator));
  backdrop-filter:var(--card-blur,none);-webkit-backdrop-filter:var(--card-blur,none);
  transition:border-color var(--ui-duration) var(--ui-ease),box-shadow var(--ui-duration) var(--ui-ease),transform var(--ui-duration) var(--ui-ease);
}
.stats>[data-slot]{
  --kpi-tone:var(--signal-blue);
  position:relative;overflow:hidden;
  background:radial-gradient(circle at 96% 8%,color-mix(in srgb,var(--kpi-tone) 12%,transparent),transparent 54%),
    linear-gradient(155deg,color-mix(in srgb,var(--kpi-tone) 6%,var(--card-glass,var(--ui-surface))),var(--card-glass,var(--ui-surface)) 66%);
}
.stats>[data-slot]:nth-child(2){--kpi-tone:var(--signal-cyan,var(--signal-blue))}
.stats>[data-slot]:nth-child(3){--kpi-tone:var(--signal-purple)}
.stats>[data-slot]:nth-child(4){--kpi-tone:var(--signal-teal)}
.stats>[data-slot]::before{
  content:'';position:absolute;inset:0 0 auto;height:2px;pointer-events:none;
  background:linear-gradient(90deg,color-mix(in srgb,var(--kpi-tone) 75%,transparent),color-mix(in srgb,var(--kpi-tone) 18%,transparent) 52%,transparent 82%);
}
.stats>[data-slot]:hover{
  border-color:color-mix(in srgb,var(--kpi-tone) 48%,var(--ui-separator));
  box-shadow:0 8px 24px color-mix(in srgb,var(--kpi-tone) 12%,rgba(0,0,0,.08)),var(--ui-shadow);
}
.stats span,.tools,.host header,.metrics,.host footer,.host footer span{display:flex;align-items:center;gap:8px}
.stats span,.host footer{justify-content:space-between;color:var(--ui-secondary);font-size:.81rem;font-weight:520}
.stats span svg{
  width:30px;height:30px;padding:6px;border-radius:9px;color:var(--kpi-tone);
  background:color-mix(in srgb,var(--kpi-tone) 12%,transparent);
  border:1px solid color-mix(in srgb,var(--kpi-tone) 24%,transparent);
}
.stats strong{font-size:1.68rem;font-weight:650;letter-spacing:-.032em;line-height:1.25}
.resource-total{display:flex;align-items:baseline;justify-content:space-between;gap:6px;flex-wrap:wrap}
.stats .no-source{font-size:1.15rem;font-weight:560;line-height:1.68;letter-spacing:-.01em;color:var(--ui-secondary)}
.agent-entry button{display:inline-flex;gap:1px;align-items:center;padding:3px 7px;border-radius:6px;font-size:.78rem;font-weight:530;color:var(--ui-link);cursor:pointer;transition:background-color var(--ui-duration)}
.agent-entry button:hover{background:rgba(var(--v-theme-primary),.1);text-decoration:none}
.agent-title{border-top:1px solid var(--ui-separator);padding-top:14px;display:flex;justify-content:space-between;align-items:center}
.resources{display:grid;gap:15px;grid-template-columns:repeat(3,minmax(0,1fr))}
.host .resources{gap:10px;margin-bottom:8px}
.host .resources :deep(.usage-bar__head){font-size:.73rem;gap:2px}
.host .live{color:var(--mint);font-weight:520}
.stats small{font-size:.78rem;color:var(--ui-secondary);font-weight:450;letter-spacing:0}
.top-tools{justify-content:flex-end}
.ordering,.history-actions,.alerts,.pager,.table-actions{display:flex;align-items:center;gap:6px;flex-wrap:wrap}
.alerts{gap:5px;margin-bottom:4px}
.ports-info{border:1px solid var(--ui-separator);border-radius:10px;padding:9px 12px;background:color-mix(in srgb,var(--ui-control) 45%,transparent)}
.ports-info summary{font-size:.82rem;font-weight:530;color:var(--ui-link);cursor:pointer}
.ports-info p{margin:7px 0;color:var(--ui-secondary)}
.pager{justify-content:center;font-size:.82rem;gap:12px}
.tools .sort-order select{max-width:136px;text-overflow:ellipsis}
.tools .resource-filter select{max-width:184px}
.tools .resource-filter.active select{border-color:color-mix(in srgb,var(--ui-link) 58%,var(--panel-edge));color:var(--ui-link);font-weight:560}
.tools .resource-filter.active svg{color:var(--ui-link)}
.notice{display:inline-flex;align-items:center;padding:2px 8px;border-radius:999px;background:rgba(var(--v-theme-warning),.12);color:rgb(var(--v-theme-warning));font-size:.73rem;font-weight:520;line-height:1.45;overflow-wrap:anywhere}
.host :deep(.price-tags){margin-bottom:7px}
.host :deep(.price-tag){max-width:100%;overflow:hidden;text-overflow:ellipsis}
.host :deep(.price-tags a){position:relative;z-index:2}
.server-table{overflow:auto;border:1px solid var(--ui-separator);border-radius:var(--ui-radius-control)}
.server-table table{width:100%;border-collapse:collapse;font-size:.81rem;white-space:nowrap}
.server-table :is(th,td){text-align:start;padding:10px;border-bottom:1px solid var(--ui-separator)}
.server-table th{background:var(--ui-control);font-weight:550}
.server-table small{display:block;margin-top:3px}
.server-table small:not(.notice){color:var(--ui-secondary)}
.server-table button{color:var(--ui-link);display:flex;align-items:center;gap:6px}
.plot{height:153px;min-width:0;margin-top:8px}
.plot p{display:grid;height:100%;place-items:center;font-size:.82rem;color:var(--ui-secondary)}
.tools{flex-wrap:wrap}
.search{margin-inline-start:auto;flex:1 1 172px;max-width:255px}
.host-grid{grid-template-columns:repeat(auto-fill,minmax(min(100%,max(292px,calc(var(--width,0%) - 14px))),1fr))}
.host{
  position:relative;overflow:hidden;gap:7px;padding:16px 18px 12px;
  background:linear-gradient(165deg,color-mix(in srgb,var(--signal-blue) 4%,var(--card-glass,var(--ui-surface))),var(--card-glass,var(--ui-surface)) 54%);
}
.host::after{
  content:'';position:absolute;inset:0 0 auto;height:1px;pointer-events:none;
  background:linear-gradient(90deg,color-mix(in srgb,var(--signal-blue) 35%,transparent),transparent 65%);
}
.host.has-alerts{border-color:color-mix(in srgb,rgb(var(--v-theme-warning)) 46%,var(--ui-separator));box-shadow:inset 0 2px 0 rgba(var(--v-theme-warning),.85),var(--ui-shadow)}
.host-addresses{display:grid;gap:2px;overflow-wrap:anywhere;font-size:.77rem}
.host-addresses bdi{font-family:ui-monospace,"SFMono-Regular",Menlo,monospace;font-size:.74rem;letter-spacing:.01em}
.host-addresses small{margin-left:4px;font-size:.74rem;color:var(--ui-link)}
.address-title{display:flex;justify-content:space-between;align-items:center;gap:10px;overflow-wrap:anywhere}
.host:hover,.host:focus-within{
  border-color:color-mix(in srgb,var(--ui-link) 56%,var(--ui-separator));
  box-shadow:0 10px 28px color-mix(in srgb,var(--signal-blue) 14%,rgba(0,0,0,.09)),var(--ui-shadow);
}
.inspect-host{position:absolute;inset:0;border-radius:inherit;z-index:1;cursor:pointer}
.host header b{font-size:.95rem;font-weight:630;letter-spacing:-.012em;text-overflow:ellipsis;white-space:nowrap;overflow:hidden;min-width:0}
.host .health.reply{color:var(--mint);font-weight:560}
.host .timeout,.host .error{color:rgb(var(--v-theme-warning))}
.metrics{display:grid;grid-template-columns:minmax(72px,.95fr) minmax(56px,.75fr) minmax(84px,1.15fr);margin-block:6px 4px;gap:10px;align-items:center}
.metrics small{font-size:.73rem;color:var(--ui-secondary)}
.metrics strong{display:block;font-size:1.05rem;font-weight:630;white-space:nowrap;letter-spacing:-.022em}
.spark{height:40px;padding:2px 4px;border-radius:8px;background:color-mix(in srgb,var(--signal-blue) 5%,transparent);border:1px solid color-mix(in srgb,var(--ui-separator) 65%,transparent);pointer-events:none}
.host-ssh{
  position:relative;z-index:2;color:var(--ui-link);padding:2px 8px;border-radius:999px;font-weight:580;cursor:pointer;
  background:color-mix(in srgb,var(--ui-link) 10%,transparent);border:1px solid color-mix(in srgb,var(--ui-link) 24%,transparent);
  transition:background-color var(--ui-duration),border-color var(--ui-duration);
}
.host-ssh:hover{background:color-mix(in srgb,var(--ui-link) 18%,transparent);border-color:color-mix(in srgb,var(--ui-link) 48%,transparent);text-decoration:none}
.host footer{margin-top:auto;border-top:1px solid var(--ui-separator);padding-top:9px;font-size:.76rem}
.probe-settings{display:grid;grid-auto-rows:max-content;align-content:start;gap:12px;font-size:.87rem;line-height:1.65}
.source-options{align-content:start}
.source-options p{margin:0}
@media(max-width:1080px){
 .top-tools :deep([data-slot="button"]){padding-inline:9px}
 .stats,.host-grid{gap:9px}
 .stats>[data-slot]{padding:12px}
 .agent-entry button{font-size:.72rem}
 .stats .no-source{font-size:.94rem;line-height:1.65}
 .stats strong{font-size:1.23rem}
 .stats small{font-size:.73rem}
 .topline{flex-wrap:wrap}
 .topline>div:first-child{flex-basis:252px}
 .top-tools{justify-content:flex-start}
 .tools .switches button{padding-inline:7px}
 .tools .resource-filter select{max-width:172px}
}
</style>
