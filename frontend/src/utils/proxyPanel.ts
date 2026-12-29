import type { Monitor, Probe } from './monitor'

export const testFilters=['all','passed','failed','untested'] as const
export type NodeTest = { delay_ms:number; tested_at:number; test_error?:string }
export function testState(node:NodeTest) {
  if (!node.tested_at) return 'untested'
  return node.delay_ms > 0 && !node.test_error ? 'passed' : 'failed'
}

// Empty measurements belong at the end, including with a descending sort.
export function compareMetric(a:number|undefined,b:number|undefined,desc=false) {
  if (a==null || b==null) return a==null ? (b==null?0:1) : -1
  return desc ? b-a : a-b
}

export function monitorLatency(item:Monitor) {
  return item.status==='up' && item.last?.ok ? item.last.latency_ms : undefined
}

export function checkSummary(items:Monitor[]) {
  let checks=0, passed=0
  const ms:number[]=[]
  for (const m of items) {
    const delay=monitorLatency(m)
    if(delay!=null)ms.push(delay)
    // Each 24 h percentage has a different denominator. The API omits missed probes.
    if(m.checks>0){
      checks+=m.checks
      passed+=Math.round(m.checks*m.uptime/100)
    }
  }
  ms.sort((a,b)=>a-b)
  return {
    checks, uptime:checks?100*passed/checks:undefined,
    median:ms.length?(ms[Math.floor((ms.length-1)/2)]+ms[Math.floor(ms.length/2)])/2:undefined
  }
}

export type CheckBucket={time:number;checks:number;failures:number;latency_ms:number;max_ms:number}

export type CheckDetail = Monitor & {
  range:number
  points:CheckBucket[]
  failures:Probe[]
  server_failures?:Probe[]
  missed_checks?:number
  exit_ips:{ip:string,country:string,first_seen:number,last_seen:number,checks:number}[]
}

export type RemoteChecks = {
  server:number|null
  list:()=>Promise<Monitor[]>
  detail:(id:number,seconds:number)=>Promise<CheckDetail>
  recheck?:(id:number)=>Promise<Probe>
}

// Match the server's time buckets. Absent and failed-only buckets break the line.
export function checkHistory(points:CheckBucket[],range:number,interval:number,now:number) {
  const step=Math.max(1,Math.floor(range/360),interval)
  const values=new Map(points.map(p=>[p.time,p]))
  const length=Math.ceil(range/step)+1
  // On older panels the browser clock is an estimate. Anchor it inside the
  // server's returned window so rounding or clock skew cannot lose a bucket.
  const clock=Math.floor(now/step)*step
  const end=points.length
    ? Math.max(points[points.length-1].time, Math.min(clock, points[0].time+(length-1)*step))
    : clock
  const rows=Array.from({length},(_,i)=>{
    const time=end-(length-1-i)*step
    const point=values.get(time)
    const ok=point && point.checks>point.failures
    return {time,checks:point?.checks??0,failures:point?.failures??0,
      latency:ok?point.latency_ms:null,peak:ok?point.max_ms??point.latency_ms:null}
  })
  let checks=0, failures=0, peak:number|undefined, total=0
  for(const row of rows){
    checks+=row.checks
    failures+=row.failures
    if(row.peak!=null)peak=Math.max(peak??0,row.peak)
    total+=(row.latency??0)*(row.checks-row.failures)
  }
  const good=checks-failures
  return {rows,checks,failures,peak,mean:good?total/good:undefined,uptime:checks?100*good/checks:undefined}
}

export function checkCsv(history:ReturnType<typeof checkHistory>) {
  const data=history.rows.map(p=>[new Date(p.time*1000).toISOString(),p.checks,p.failures,p.latency,p.peak].join(','))
  return ['time_utc,checks,failures,average_ms,peak_ms',...data].join('\r\n')
}
