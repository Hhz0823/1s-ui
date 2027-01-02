import type {AgentMetricSample,AgentNode,MetricPoint} from '@/types/agents'
import {nextMonth,usagePercent} from '@/utils/monitor'
import {buildTimeline,type Minute} from '@/utils/fleetTimeline'
import type {DesktopMinute,FleetPoint,LocalServer} from './native'

export function localNode(s:LocalServer,ips:string[],at:number,traffic?:AgentNode['traffic']):AgentNode{
  const billing={price:s.price,currency:s.currency,billing_cycle:s.cycle,
    expire_at:s.expires?new Date(s.expires+'T23:59:59').getTime()/1000:0,
    monthly_due_day:s.monthly_due_day??0,monthly_due_time:s.monthly_due_time??'',renewal_url:s.renewal_url??s.website}
  const next=nextMonth(billing,at)
  return {
    id:s.id,name:s.name,region:s.region,group:s.group||s.provider,remark:s.remark,tags:s.tags,
    remote_ip:s.ip,public_host:s.ip,version:'',online:false,last_seen:0,
    report:{ipv4:ips.filter(ip=>!ip.includes(':')),ipv6:ips.filter(ip=>ip.includes(':'))},
    ...billing,next_due_at:next,next_due:next?new Date(next*1000).toLocaleString():'',
    traffic,traffic_limit:s.traffic_limit,traffic_limit_type:s.traffic_limit_type,traffic_reset_day:s.traffic_reset_day,
  }
}

export function metricPoint(p:DesktopMinute):MetricPoint{
  return {time:p.time,cpu:p.cpu,mem:p.mem,disk:p.disk,swap:p.swap,load1:p.load,tcp:p.tcp,udp:p.udp,processes:p.processes,
    net_sent_rate:p.up,net_recv_rate:p.down,net_sent:p.sent,net_recv:p.recv,ping_ms:p.ping,ping_loss:p.loss}
}

export function liveSample(r:AgentNode['report'],time:number):AgentMetricSample|undefined{
  const mem=usagePercent(r.memory)
  if(!time||mem==null||r.cpu_percent==null)return
  return {time,cpu_percent:r.cpu_percent,mem_percent:mem,swap_percent:usagePercent(r.swap),disk_percent:usagePercent(r.disk),
    process_count:r.process_count,net_sent_rate:r.net_rate?.sent,net_recv_rate:r.net_rate?.recv,
    load1:r.load?.load1,tcp_conns:r.tcp_conns,udp_conns:r.udp_conns}
}

const minute=(at:number)=>Math.floor(at/60)*60
// Overlay raw probes and the latest live readings on the persisted minute buckets.
// No new requests, cloned IPs or inferred zeroes in this view.
export function localTimeline(rows:{s:LocalServer,history:FleetPoint[],node:AgentNode}[],saved:Minute[],at:number){
  const points=new Map<number,Map<number,Minute>>()
  for(const {s} of rows)points.set(s.id,new Map())
  for(const p of saved)points.get(p.id)?.set(p.time,p)
  for(const {s,history,node} of rows){
    const series=points.get(s.id)!
    function bucket(time:number):Minute{
      return series.get(time)??{id:s.id,time,up:null,down:null,cpu:null,mem:null,ping:null,loss:null}
    }
    const batches=new Map<number,{sum:number,ok:number,count:number}>()
    for(const p of history){
      if(p.status==='error')continue
      const time=minute(p.at)
      const b=batches.get(time)??{sum:0,ok:0,count:0}
      b.count++
      if(p.status==='reply'){b.ok++;b.sum+=p.ms}
      batches.set(time,b)
    }
    for(const [time,b] of batches){
      series.set(time,{...bucket(time),ping:b.ok?b.sum/b.ok:null,loss:(b.count-b.ok)*100/b.count})
    }
    const sample=node.history?.at(-1)
    if(sample){
      const time=minute(sample.time)
      series.set(time,{...bucket(time),cpu:sample.cpu_percent,mem:sample.mem_percent,
        up:sample.net_sent_rate??null,down:sample.net_recv_rate??null})
    }
  }
  return buildTimeline({end:minute(at)+60,points:[...points.values()].flatMap(row=>[...row.values()])})
}
