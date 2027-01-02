<script setup lang="ts">
import {computed,defineAsyncComponent,ref,shallowRef,watch} from 'vue'
import type {AgentNode,MetricPoint} from '@/types/agents'
import {bytes,metricRanges,osName,rate,trafficPercent,trafficUsed,uptimeText,usageText} from '@/utils/monitor'
import {Button} from '@/components/ui/button'
import MetricCharts from '@/components/monitor/MetricCharts.vue'
import UsageBar from '@/components/monitor/UsageBar.vue'
import {metricPoint} from './fleetData'
import {desk,message,saveMonitorCSV} from './native'
const PortTraffic=defineAsyncComponent(()=>import('@/components/PortTraffic.vue'))
const props=defineProps<{node:AgentNode,source:string,updated:number,panel?:string,ports?:boolean,liveOnly?:boolean}>()
const live=shallowRef<AgentNode>()
const plotted=computed(()=>live.value?{...props.node,history:live.value.history,latency_history:live.value.latency_history}:props.node)
const portSnapshot=()=>desk().PanelPorts(props.panel!,props.node.id)
const emit=defineEmits<{close:[]}>()
const r=computed(()=>props.node.report)
const tab=ref(props.panel||r.value.cpu_percent!=null?'load':'ping')
const range=ref('live'),busy=ref(false),error=ref('')
const metrics=shallowRef<MetricPoint[]>([])
const clock=(t:number)=>new Date(t*1000).toLocaleDateString()
const minute=computed(()=>Math.floor(props.updated/60000))
const tick=computed(()=>range.value==='live'&&props.panel?props.updated:minute.value)
watch([range,tick,tab],async ([value,,section],[last],cleanup)=>{
  let stale=false
  cleanup(()=>{stale=true})
  if(value!==last)metrics.value=[]
  error.value=''
  const seconds=metricRanges.find(v=>v.key===value)?.seconds
  if(section==='traffic'||!seconds&&!props.panel){busy.value=false;return}
  busy.value=true
  try{
    const {node,panel}=props
    if(panel&&!seconds){
      const data=await desk().PanelServer(panel,node.id)
      if(!stale)live.value=data
    }else if(seconds){
      const points=panel?await desk().PanelMetrics(panel,node.id,seconds):
        (await desk().FleetMetrics(node.id,seconds)).points?.map(metricPoint)
      if(!stale)metrics.value=points??[]
    }
  }catch(e){if(!stale)error.value=message(e)}
  finally{if(!stale)busy.value=false}
},{immediate:true})
</script>

<template>
  <v-dialog :model-value="true" scrollable max-width="1180" aria-label="监控历史" @update:model-value="!$event&&emit('close')">
    <v-card class="history">
      <v-card-title><b>{{node.name}}</b><small>{{source}}</small><v-spacer/>
        <Button variant="outline" size="sm" @click="emit('close')">关闭</Button>
      </v-card-title>
      <v-card-text>
        <div v-if="r.cpu_percent!=null" class="facts">
          <span>{{osName(node)}} {{r.arch}} · {{r.cpu_cores}} 核 · {{uptimeText(r.uptime,$t)}}</span>
          <span v-if="r.kernel">{{r.kernel}} · {{r.cpu_model}}</span>
          <span>内存 {{usageText(r.memory)}} · 磁盘 {{usageText(r.disk)}}</span>
          <span v-if="r.load">负载 {{r.load.load1}} / {{r.load.load5}} / {{r.load.load15}} · 交换空间 {{usageText(r.swap)}}</span>
          <span v-if="r.network">本次开机累计 ↓ {{bytes(r.network?.recv)}} · ↑ {{bytes(r.network?.sent)}}</span>
          <span>实时速率 ↓ {{rate(r.net_rate?.recv)}} · ↑ {{rate(r.net_rate?.sent)}}</span>
        </div>
        <p v-if="node.traffic">{{panel?'主控统计周期':'本机记录周期'}} {{clock(node.traffic.period_start)}} – {{clock(node.traffic.next_reset)}}　↓ {{bytes(node.traffic.recv)}}　↑ {{bytes(node.traffic.sent)}}</p>
        <UsageBar v-if="node.traffic&&node.traffic_limit" label="周期流量" :value="trafficPercent(node)" :text="bytes(trafficUsed(node))+' / '+bytes(node.traffic_limit)"/>
        <v-tabs v-model="tab" color="primary" density="comfortable">
          <v-tab value="load">{{$t('monitor.loadTab')}}</v-tab>
          <v-tab value="ping">{{$t('monitor.pingTab')}}</v-tab>
          <v-tab v-if="ports&&panel" value="traffic">{{$t('pages.portTraffic')}}</v-tab>
        </v-tabs>
        <v-alert v-if="error" type="warning" density="compact" variant="tonal">{{error}}</v-alert>
        <p v-if="!panel&&tab==='load'&&r.cpu_percent==null">等待 SSH 或 Agent 的有效采样。历史数据仍可按时间段查询。</p>
        <PortTraffic v-if="tab==='traffic'&&ports&&panel" :read="portSnapshot" :agent-id="node.id" embedded/>
        <MetricCharts v-else v-model:range="range" :tab="tab" :node="plotted" :live-only="liveOnly" :metrics="metrics" :metrics-loading="busy"
          :saveCSV="saveMonitorCSV"  :hint="panel?undefined:'主控发出的 ICMP 探测，仅统计已返回或超时的样本。'"/>
        <p v-if="panel&&liveOnly">此主控仅提供该服务器的实时采样。最近一小时的趋势可在主控总览回放。</p>
        <p v-else-if="!panel">主控运行时每分钟记录一次，24 小时前的数据按 15 分钟汇总。周期流量只计连续采样的增量，以服务商账单为准。</p>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>
<style scoped>
.history{--ops-surface:var(--ui-surface);--ops-border:var(--ui-separator);--ops-radius:var(--ui-radius-control)}
.history .v-card-title{display:flex;align-items:center;gap:12px}
.history b{max-width:70%;overflow:hidden;text-overflow:ellipsis}
.history :is(p,small),.facts{color:var(--ui-secondary);font-size:.82rem}
.facts{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,320px),1fr));gap:6px 18px;overflow-wrap:anywhere}
.history p{margin:12px 0}
.history :deep(.range-bar){margin:14px 0}
</style>
