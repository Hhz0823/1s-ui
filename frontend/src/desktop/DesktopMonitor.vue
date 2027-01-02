<template>
  <section v-if="active && checksScope!==undefined" class="desktop-monitor">
    <ProxyMonitors :remote="remote" @all="checksScope=null">
      <template #navigation>
        <Button variant="outline" @click="closeChecks"><ArrowLeft/>返回服务器</Button>
        <span class="muted">{{source.name}} · {{canCheck?'允许复测':'只读'}}</span>
      </template>
    </ProxyMonitors>
  </section>
  <section v-else-if="active" class="desktop-monitor">
    <header class="topline">
      <div>
        <h1>{{source.id?'服务器监控':'本机监控'}}</h1>
        <p>
          <span class="monitor-name" :title="source.name">{{source.id?source.name:nodes[0]?.name||'本机'}}</span>
          <span v-if="version&&source.id"> · v{{version}}</span>
          <span v-if="updated"><i class="signal" :class="{on:!error}"/>{{ error?'上次成功':prefs.limits.refresh?'实时':'手动' }} {{new Date(updated).toLocaleTimeString([], {hourCycle:'h23'})}}</span>
        </p>
      </div>
      <div class="top-tools">
        <Button v-if="hasChecks" variant="outline" @click="checksScope=null"><Icons.Activity/>代理监测</Button>
        <Button variant="outline" size="icon" aria-label="刷新" title="刷新" @click="refresh(true)" :disabled="loading" :aria-busy="loading"><Icons.RefreshCw/></Button>
        <Button variant="outline" size="icon" aria-label="值守大屏" title="值守大屏" :disabled="!nodes.length" @click="wall=true"><Icons.Monitor/></Button>
        <Button variant="outline" size="icon" aria-label="监控设置" title="监控设置" @click="tune=true"><Icons.SlidersHorizontal/></Button>
        <Button @click="emit('bind')"><Icons.Plus/>连接主控</Button>
      </div>
    </header>
    <v-alert v-if="error" type="warning" density="compact" variant="tonal">{{error}}{{updated?'。保留上次采样。':''}}
      <template #append><v-btn v-if="source.id" variant="text" size="small" @click="emit('adjust')">更新密钥</v-btn><v-btn variant="text" size="small" @click="refresh(true)">重试</v-btn></template>
    </v-alert>
    <v-progress-linear v-if="loading && !updated" color="primary" indeterminate/>
    <FleetSummary v-if="nodes.length" :local="!source.id" v-model:region="region" :nodes="nodes" :regions="regions" :paths="paths"
      :alerts="issues.size" :attention="filter==='attention'" :visible="prefs.visible" :timeline="timeline" :failed="false"
      @routes="map=$event" @attention="source.id?toggleAttention():detail=nodes[0]?.id" @inspect="openReplay" @retry="refresh(true)"/>
    <RenewalBook ref="book" :nodes="nodes" :lead="prefs.limits.lead" :show="!!source.id && prefs.visible.upkeep!==false"
      :now="updated" :save="saveBilling" local :visit="website"/>
    <div v-if="source.id" class="selection">
      <div class="switches" role="group" aria-label="服务器状态">
        <button v-for="(label,k) in filters" type="button" :key="k" :aria-pressed="filter===k" @click="filter=k">{{label}} <b>{{counts[k]}}</b></button>
      </div>
      <button type="button" class="chip" v-if="region" @click="region=''">{{regionName(region,'zhHans')}} ×</button>
      <v-spacer/>
      <button class="book-link" v-if="prefs.visible.upkeep===false" type="button" @click="book?.open()"><v-icon size="17" icon="mdi-calendar-clock-outline"/>续费管理</button>
      <Button variant="outline" size="icon" :title="compact?'卡片视图':'精简列表'"
        :aria-label="compact?'卡片视图':'精简列表'" @click="compact=!compact">
        <Icons.LayoutGrid v-if="compact"/><Icons.Table2 v-else/>
      </Button>
      <label class="sort-order">
        <select v-model="order" aria-label="服务器排序">
          <option v-for="item in sortOrders" :key="item.value" :value="item.value">{{item.title}}</option>
        </select>
        <Icons.ChevronDown :size="15" aria-hidden="true"/>
      </label>
      <PanelSearch v-model="query" label="搜索服务器、地区或分组" class="search"/>
    </div>
    <div v-if="source.id && compact && shown.length" role="region" aria-label="精简服务器列表" class="metrics-table" tabindex="0">
      <table>
        <thead><tr><th>服务器</th><th>状态</th><th>CPU</th><th>内存</th><th v-if="prefs.visible.speed!==false">实时速率</th><th>线路</th><th>操作</th></tr></thead>
        <tbody><tr v-for="n in shown" :key="n.id">
          <td><button type="button" class="jump" :title="n.name" @click="detail=n.id"><RegionFlag :region="regionCode(n)" decorative/> {{ n.name }}</button></td>
          <td><span class="health" :class="{live:n.online}"><i class="signal" :class="{on:n.online}"/>{{n.online?'在线':'离线'}}</span></td>
          <td><UsageBar label="CPU" :value="n.online?n.report.cpu_percent:undefined"/></td>
          <td><UsageBar label="内存" metric="memory" :value="n.online?usagePercent(n.report.memory):undefined"/></td>
          <td v-if="prefs.visible.speed!==false" class="rates"><bdi>↓ {{n.online?rate(n.report.net_rate?.recv):'—'}}</bdi><bdi>↑ {{n.online?rate(n.report.net_rate?.sent):'—'}}</bdi></td>
          <td><button v-if="nodePaths.has(n.id)" type="button" @click="map={server:n.id}">{{nodePaths.get(n.id)!.length}} 条</button><span v-else>—</span></td>
          <td><button type="button" @click="emit('tuning',n.id)">测试调优</button></td>
        </tr></tbody>
      </table>
    </div>
    <div v-else class="machines" :style="columnStyle" :class="{single:shown.length===1}">
      <Card as="article" class="machine" v-for="n in shown" :key="n.id" :class="{'is-offline':!n.online}">
        <header>
          <RegionFlag v-if="regionCode(n)" :region="regionCode(n)" decorative/>
          <v-icon v-else :icon="osIcon(n)" size="20"/>
          <button type="button" class="jump" :title="n.name" @click="detail=n.id">{{n.name||'本机'}}</button>
          <span class="health" :class="{live:n.online}"><i class="signal" :class="{on:n.online}"/>{{n.online?'在线':'离线'}}</span>
        </header>
        <ServerLocation :node="n" hide-flag :hide-address="prefs.visible.address===false || !source.id"/>
        <PathPreview v-if="nodePaths.has(n.id)" :rows="nodePaths.get(n.id)!" @open="map={server:n.id}"/>
        <div class="callouts" v-if="issues.has(n.id)">
          <button type="button" v-for="i in issues.get(n.id)" :key="i.label" @click="i.kind==='billing'?book?.open(n):i.label==='atlas.failedChecks'?openChecks(n.id):detail=n.id">{{t(i.label)}} {{i.value}}</button>
        </div>
        <div class="resources">
          <UsageBar label="CPU" :value="n.online?n.report.cpu_percent:undefined" :detail="(n.report.cpu_cores||'—')+' 核'"/>
          <UsageBar label="内存" metric="memory" :value="n.online?usagePercent(n.report.memory):undefined" :detail="usageText(n.report.memory)"/>
          <UsageBar label="磁盘" metric="disk" :value="n.online?usagePercent(n.report.disk):undefined" :detail="usageText(n.report.disk)"/>
        </div>
        <button v-if="source.id && prefs.visible.speed!==false && sparks.has(n.id)" type="button" class="spark"
          :aria-label="'流量回放 · '+n.name" @click="openReplay(undefined,'down',n.id)"><Line spark :data="sparks.get(n.id)!"/></button>
        <div v-if="prefs.visible.speed!==false" class="machine-rate">
          <bdi>↓ {{n.online?rate(n.report.net_rate?.recv):'—'}}</bdi>
          <bdi>↑ {{n.online?rate(n.report.net_rate?.sent):'—'}}</bdi>
          <span>{{osName(n)}} {{n.report.arch}}</span>
        </div>
        <UsageBar v-if="n.traffic_limit" :label="t('topo.monthUse')" :value="trafficPercent(n)" :text="bytes(trafficUsed(n))+' / '+bytes(n.traffic_limit)"/>
        <PriceTags v-if="source.id&&prefs.visible.charges!==false" :node="n" :lead="prefs.limits.lead" :visit="website"/>
        <footer>
          <button v-if="source.id" type="button" @click="emit('tuning',n.id)">测试调优</button>
          <button v-if="source.id" type="button" @click="book?.open(n)">{{n.renewal_url?'编辑账单':'绑定续费网站'}}</button>
          <span v-if="!source.id" class="muted">已运行 {{uptimeText(n.report.uptime,t)}}</span>
          <button type="button" @click="detail=n.id">详情 <Icons.ChevronRight :size="14"/></button>
        </footer>
      </Card>
    </div>
    <Card v-if="!source.id&&fleetCount" class="local-intro">
      <Icons.Network :size="20"/>
      <div><strong>本机主控 · {{fleetCount}} 台服务器</strong><p>查看服务器的网络应答、SSH 和 Agent 指标。</p></div>
      <Button variant="outline" @click="emit('fleet')">查看监控<Icons.ChevronRight/></Button>
    </Card>
    <Card v-else-if="!source.id" class="local-intro">
      <Icons.Server :size="20"/>
      <div><strong>将服务器接入桌面</strong><p>粘贴主控绑定码，查看中转、落地线路、资源告警和续费日期。</p></div>
      <Button variant="outline" @click="emit('bind')">添加主控<Icons.Plus/></Button>
    </Card>
    <div v-if="updated&&!shown.length" class="empty">没有匹配的服务器。<button type="button" @click="filter='all';region='';query=''">清除筛选</button></div>
    <p v-if="checksError" class="muted">尚未获取代理监测数据，服务器心跳照常显示。</p>
    <p v-if="updated" class="muted">{{history?'已同步主控最近一小时的子服务器趋势，空白处表示缺少采样。':'趋势按分钟记录，只保留当前窗口最近一小时的采样。'}}</p>
  </section>
  <FleetPreferences v-if="tune" v-model="prefs" grid desktop @close="tune=false"/>
  <FleetRoutes v-if="map" :initial="map" :nodes="nodes" :paths="paths" :editable="false" @close="map=undefined"/>
  <FleetReplay v-if="replay" v-bind="replay" :saveCSV="saveMonitorCSV" @close="replay=undefined"/>
  <FleetWall v-if="wall" :nodes="nodes" :paths="paths" :regions="regions" :issues="issues" :updated="updated" :sparks="sparks" :timeline="timeline" :stale="!!error" :manual="!prefs.limits.refresh" :history-error="false" @retry="refresh(true)" @close="wall=false"/>
  <v-dialog v-if="focused&&!charts" :model-value="true" :aria-label="focused?.name" max-width="540" scrollable @update:model-value="!$event&&(detail=undefined)">
    <v-card class="machine-dialog">
      <v-card-title>{{focused.name}}</v-card-title>
      <v-card-text>
        <template v-if="addresses.length">
          <Button variant="ghost" size="sm" @click="reveal=!reveal">{{reveal?'隐藏 IP':'显示完整 IP'}} · {{addresses.length}}</Button>
          <ServerIPs :server="focused" :ips="addresses" :reveal="reveal" class="mb-3"/>
        </template>
        <div class="pairs"><span>操作系统</span><b>{{osName(focused)}} {{focused.report.arch}}</b>
          <span>在线时长</span><b>{{uptimeText(focused.report.uptime,t)}}</b>
          <span>内存</span><b>{{usageText(focused.report.memory)}}</b>
          <span>磁盘</span><b>{{usageText(focused.report.disk)}}</b>
          <span>累计流量</span><b v-if="focused.report.network">↓ {{bytes(focused.report.network.recv)}}　↑ {{bytes(focused.report.network.sent)}}</b><b v-else>—</b>
          <span>代理内核</span><b>{{!focused.online || !focused.report.cores ? '—' :
            'sing-box '+(focused.report.cores.singbox_running?'运行中':'未运行')+'　Xray '+(focused.report.cores.xray_running?'运行中':'未运行')}}</b>
          <span>采样时间</span><b>{{new Date(focused.last_seen*1000).toLocaleString()}}</b>
        </div>
        <button v-if="hasChecks && byServer.get(focused.id)?.length" type="button" class="check-link" @click="openChecks(focused.id)">代理监测 · {{byServer.get(focused.id)?.length}} <v-icon icon="mdi-chevron-right" size="16"/></button>
        <div class="check" v-for="r in byServer.get(focused.id)" :key="r.id">
          <b>{{r.name}}</b>
          <span>{{ (r.protocol||r.type).toUpperCase() }} · {{ !focused.online?'离线':r.status==='up'&&r.last?.ok?r.last.latency_ms+' ms':t(r.status==='stale'?'fleet.signals.stale':'proxyMonitor.status.'+r.status) }}</span>
        </div>
      </v-card-text>
      <v-card-actions>
        <v-btn v-if="source.id" variant="tonal" @click="charts=true">监控历史{{ports?'与端口流量':''}}</v-btn>
        <v-btn v-if="localBills[focused.id]" variant="text" @click="clearBilling(focused.id)">移除本机标注</v-btn>
        <v-spacer/>
        <v-btn @click="detail=undefined">关闭</v-btn>
        <v-btn v-if="source.id" variant="tonal" color="primary" @click="book?.open(focused)">编辑账单</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
  <FleetHistory v-if="charts&&focused&&source.id" :key="focused.id" :node="focused" :source="source.name"
    :panel="source.id" :ports="ports" :live-only="!metricHistory||!focused.id" :updated="updated" @close="charts=false"/>
</template>
<script setup lang="ts">
import {computed,defineAsyncComponent,onMounted,onBeforeUnmount,ref,shallowRef,watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {ArrowLeft} from '@lucide/vue'
import {Icons} from '@/components/ui/icons'
import {Button} from '@/components/ui/button'
import {Card} from '@/components/ui/card'
import PanelSearch from '@/components/PanelSearch.vue'
import ServerIPs from './ServerIPs.vue'
import {useRouter} from 'vue-router'
import {desk,message,website,saveMonitorCSV,sessionBills,type Panel} from './native'
import type {AgentNode} from '@/types/agents'
import {compareMetric,type RemoteChecks} from '@/utils/proxyPanel'
import {checksByServer,currentLatency,regionCode,regionName,monitorRegions,usageText,usagePercent,uptimeText,serverIssues,bytes,rate,osIcon,osName,trafficUsed,trafficPercent,
  nextMonth,reportedIPs,type Billing,type Monitor,type ServerIssue} from '@/utils/monitor'
import {useFleetPreferences} from '@/utils/fleetPreferences'
import {buildTimeline,sparkSeries,type FleetTimeline,type Metric,type Minute} from '@/utils/fleetTimeline'
import PathPreview from '@/components/monitor/PathPreview.vue'
import {fleetPaths,pathsByServer,type MapFilter} from '@/utils/fleetRoutes'
import RegionFlag from '@/components/RegionFlag.vue'
import Line from '@/components/dashboard/SvgLineChart.vue'
import FleetSummary from '@/components/monitor/FleetSummary.vue'
import UsageBar from '@/components/monitor/UsageBar.vue'
import ServerLocation from '@/components/monitor/ServerLocation.vue'
import PriceTags from '@/components/monitor/PriceTags.vue'
import RenewalBook from '@/components/monitor/RenewalBook.vue'

const ProxyMonitors=defineAsyncComponent(()=>import('@/views/ProxyMonitors.vue'))
const FleetRoutes = defineAsyncComponent(() => import('@/components/monitor/FleetRoutes.vue'))
const FleetHistory=defineAsyncComponent(()=>import('./FleetHistory.vue'))
const FleetPreferences = defineAsyncComponent(() => import('@/components/monitor/FleetPreferences.vue'))
const FleetReplay = defineAsyncComponent(() => import('@/components/monitor/FleetReplay.vue'))
const FleetWall = defineAsyncComponent(() => import('@/components/monitor/FleetWall.vue'))


const {t}=useI18n()
const props=defineProps<{source:Panel,active:boolean,fleetCount:number}>()
const emit=defineEmits<{bind:[],adjust:[],tuning:[id:number],fleet:[],attention:[count:number]}>()
const raw=shallowRef<AgentNode[]>([]),checks=shallowRef<Monitor[]>([])
const compact=ref(false)
const prefs=useFleetPreferences(),tune=ref(false),wall=ref(false),map=ref<MapFilter>()
const error=ref(''),version=ref(''),checksError=ref(false),updated=ref(0),loading=ref(false)
const book=ref<InstanceType<typeof RenewalBook>>()
const detail=ref<number>(),charts=ref(false),ports=ref(false),metricHistory=ref(false)
const reveal=ref(false)
watch(detail,()=>{charts.value=false;reveal.value=false})
watch(charts,()=>{reveal.value=false})
const query=ref(''),region=ref('')
const checksScope=ref<number|null>()
const hasChecks=ref(false),canCheck=ref(false)
const remote=computed<RemoteChecks>(()=>({
 server:checksScope.value??null,
 list:async()=>{
   const items=await desk().Checks(props.source.id)||[]
   const now=Date.now()/1000
   return items.map(item=>({...item,receivedAt:now}))
 },
 detail:(id,range)=>desk().CheckDetail(props.source.id,id,range),
 recheck:canCheck.value?id=>desk().Recheck(props.source.id,id):undefined,
}))
function openChecks(id:number){detail.value=undefined;checksScope.value=id}
function closeChecks(){checksScope.value=undefined;void refresh(true)}
watch(checksScope,()=>{document.querySelector('.work-area')?.scrollTo({top:0})})
const order=ref('default')
const sortOrders=[
 {title:'默认顺序',value:'default'},{title:'异常优先',value:'health'},{title:'延迟最高',value:'ping'},
 {title:'CPU 最高',value:'cpu'},{title:'内存最高',value:'mem'},{title:'下载最快',value:'down'},
]
const filters={all:'全部',online:'在线',offline:'离线',attention:'需要关注'}
const filter=ref<keyof typeof filters>('all')
function toggleAttention(){filter.value=filter.value==='attention'?'all':'attention';region.value='';query.value=''}
const ledgerKey='billing:'+props.source.id
const localBills=ref<Record<number,Billing>>(sessionBills.get(props.source.id)||{})
if(props.source.remember)try{localBills.value=JSON.parse(localStorage.getItem(ledgerKey)||'{}')||{}}catch{}
function updateBilling(next:Record<number,Billing>){
  if(props.source.remember)localStorage.setItem(ledgerKey,JSON.stringify(next))
  else sessionBills.set(props.source.id,next)
  localBills.value=next
}
function clearBilling(id:number){
 const next={...localBills.value}
 delete next[id]
 updateBilling(next)
}
async function saveBilling(id:number,before:Billing,billing:Billing){
 if(!raw.value.some(n=>n.id===id))throw Error('服务器已变更')
 updateBilling({...localBills.value,[id]:billing})
}
const nodes=computed(()=>raw.value.map(n=>{
 const b=localBills.value[n.id]
 if(!b)return n
 const next=nextMonth(b,updated.value)
 return {...n,...b,next_due_at:next,next_due:next?new Date(next*1000).toLocaleString():''}
}))
const focused=computed(()=>nodes.value.find(n=>n.id===detail.value))
const addresses=computed(()=>focused.value&&props.source.id?reportedIPs(focused.value):[])
const regions=computed(()=>monitorRegions(nodes.value))
const paths=computed(()=>fleetPaths(nodes.value,checks.value,Math.floor(sampleTime.value/1000)))
const nodePaths=computed(()=>pathsByServer(paths.value))
const sampleTime=ref(Date.now())
const byServer=computed(()=>checksByServer(checks.value,sampleTime.value/1000,true))
const issues=computed(()=>{
 const out=new Map<number,ServerIssue[]>()
 for(const node of nodes.value){
  const row=serverIssues(node,byServer.value.get(node.id),sampleTime.value,prefs.value.limits)
  if(row.length)out.set(node.id,row)
 }
 return out
})
watch(()=>issues.value.size,count=>emit('attention',count),{immediate:true})
const inAlerts=computed(()=>filter.value==='attention')
function openAlerts(){filter.value='attention';region.value='';query.value='';checksScope.value=undefined}
function clearAlerts(){if(filter.value==='attention')filter.value='all'}
function openWall(){checksScope.value=undefined;wall.value=true}
defineExpose({inAlerts,openAlerts,clearAlerts,openWall})
const counts=computed(()=>{
 const all=nodes.value.length,online=nodes.value.filter(n=>n.online).length
 return {all,online,offline:all-online,attention:issues.value.size}
})
const shown=computed(()=>{
 const text=query.value?.trim().toLowerCase()
 const list=nodes.value.filter(n=>(!region.value||region.value===regionCode(n))&&
  (filter.value==='all'||(filter.value==='attention'?issues.value.has(n.id):filter.value===(n.online?'online':'offline')))&&
  (!text || [n.name,n.group,regionName(regionCode(n),'zhHans'),regionCode(n),n.tags,osName(n),...reportedIPs(n)].some(s=>s?.toLowerCase().includes(text))))
 if(order.value==='default')return list
 const metric=(n:AgentNode)=>{
  if(order.value==='health')return issues.value.get(n.id)?.length??0
  if(!n.online)return
  if(order.value==='ping')return currentLatency(n,sampleTime.value)?.last_ms??undefined
  if(order.value==='cpu')return n.report.cpu_percent
  if(order.value==='mem')return usagePercent(n.report.memory)
  return n.report.net_rate?.recv
 }
 return list.sort((a,b)=>compareMetric(metric(a),metric(b),true))
})
const columnStyle=computed(()=>prefs.value.columns?{'--width':(100/Math.max(1,Math.min(prefs.value.columns,shown.value.length)))+'%'}:{})
const timeline=shallowRef<FleetTimeline>()
const replay=shallowRef<{nodes:AgentNode[],timeline:FleetTimeline,index?:number,metric?:Metric,server?:number}>()
const sparks=computed(()=>new Map(Array.from(timeline.value?.series??[],([id,row])=>[id,sparkSeries(row)])))
function openReplay(index?:number,metric:Metric='down',server?:number){if(timeline.value)replay.value={nodes:nodes.value,timeline:timeline.value,index,metric,server}}
const samples=new Map<string,Minute>()
const history=ref(false)
let lastMinute=0
function syncHistory(serverTime:number){
 const minute=Math.floor(serverTime/60)*60
 if(!props.source.id||minute===lastMinute)return
 lastMinute=minute
 void desk().Timeline(props.source.id).then(({end,points})=>{
   if(closed||lastMinute!==minute||!Array.isArray(points))return
   // Replace the last completed hour with the controller's minute averages.
   // The controller host (id 0) is sampled by this window only.
   for(const [key,p] of samples)if(p.id && p.time<end)samples.delete(key)
   for(const p of points)if(p.id>0&&p.time>=end-3600&&p.time<end)samples.set(p.id+'/'+p.time,p)
   history.value=points.length>0
   sample()
 }).catch(()=>{history.value=false})
}
function sample(){
 const time=Math.floor(sampleTime.value/60000)*60
 for(const n of raw.value)if(n.online){
  const latency=currentLatency(n,sampleTime.value)
  samples.set(n.id+'/'+time,{id:n.id,time,down:n.report.net_rate?.recv??null,up:n.report.net_rate?.sent??null,
    cpu:n.report.cpu_percent??null,mem:usagePercent(n.report.memory)??null,ping:latency?.last_ms??null,loss:latency?.loss_pct??null})
 }
 const ids=new Set(raw.value.map(n=>n.id))
 for(const [k,p] of samples)if(p.time<=time-3600||p.time>time||!ids.has(p.id))samples.delete(k)
 timeline.value=buildTimeline({end:time+60,points:[...samples.values()]})
}
let timer:number|undefined,closed=false,checking=false,lastChecks=0
async function refresh(force=false){
 if(closed||loading.value||checksScope.value!==undefined)return
 loading.value=true
 try{
  const state=await desk().Overview(props.source.id)
  if(closed)return
  raw.value=props.source.id?state.servers:state.servers.map(n=>({...n,name:'本机 · '+(n.report.os==='darwin'?'macOS':osName(n))}))
  if(region.value&&!regions.value.some(r=>r.code===region.value))region.value=''
  version.value=state.panel_version
  updated.value=Date.now()
  sampleTime.value=state.server_time*1000
  error.value=''
  sample()
  if(state.features?.timeline)syncHistory(state.server_time)
  ports.value=!!state.features?.nodes
  metricHistory.value=!!state.features?.metric_history
  hasChecks.value=!!(props.source.id && state.features?.proxy_monitors)
  canCheck.value=!!state.features?.manage_proxies
  if(!hasChecks.value){checks.value=[];checksError.value=false}
  if(hasChecks.value&&!checking && (force||!prefs.value.limits.refresh||Date.now()-lastChecks>=30000)){
   checking=true
   lastChecks=Date.now()
   void desk().Checks(props.source.id).then(r=>{checks.value=r||[];checksError.value=false}).catch(()=>{checks.value=[];checksError.value=true}).finally(()=>{checking=false})
  }
 }catch(e){error.value=message(e)}finally{loading.value=false}
}
function visible(){if(props.active&&!document.hidden)void refresh()}
function schedule(){
 clearInterval(timer)
 const seconds=prefs.value.limits.refresh
 if(seconds&&props.active&&!document.hidden)timer=window.setInterval(visible,seconds*1000)
}
const off=useRouter().afterEach(to=>{
 const id=/^\/agents\/(\d+)$/.exec(to.path)?.[1]
 if(id)detail.value=Number(id)
})
function resume(){schedule();visible()}
watch(()=>prefs.value.limits.refresh,schedule)
watch(()=>props.active,active=>{
 if(active)resume()
 else {clearInterval(timer);checksScope.value=undefined;detail.value=undefined;map.value=undefined;replay.value=undefined;tune.value=false;wall.value=false}
})
onMounted(()=>{
 resume()
 document.addEventListener('visibilitychange',resume)
 window.addEventListener('panel-connected',visible)
})
onBeforeUnmount(()=>{
 off()
 closed=true
 clearInterval(timer)
 document.removeEventListener('visibilitychange',resume)
 window.removeEventListener('panel-connected',visible)
})
</script>
