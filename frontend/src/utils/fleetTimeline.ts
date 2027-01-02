export const metrics = ['down', 'up', 'cpu', 'mem', 'ping', 'loss'] as const
export type Metric = typeof metrics[number]
export type Minute = {
  id: number, time: number, down: number|null, up: number|null, cpu: number|null, mem: number|null,
  ping: number | null, loss: number | null
}
export type Timeline = { end: number, points: Minute[] }
export type Series = (Minute | undefined)[]

// Keep one time axis for every server, including offline servers and gaps.
export function buildTimeline({end, points}: Timeline) {
  const times = Array.from({length:60}, (_,i) => end - (60-i)*60)
  const series = new Map<number, Series>()
  const totals = times.map(() => ({ down:null as number|null, up:null as number|null, count:0 }))
  for (const point of points) {
    const i = (point.time - times[0])/60
    if (!Number.isInteger(i) || !totals[i]) continue
    if (!series.has(point.id)) series.set(point.id, Array(60).fill(undefined))
    const row = series.get(point.id)!
    if (row[i]) continue
    row[i] = point
    for(const key of ['down','up'] as const){
      if(point[key]!=null)totals[i][key]=(totals[i][key]??0)+point[key]
    }
    totals[i].count++
  }
  return {times, series, totals}
}
export type FleetTimeline = ReturnType<typeof buildTimeline>

// Overview and replay both show the bandwidth sum or the highest reported reading.
export function timelineValues(data:FleetTimeline,key:Metric,id?:number) {
  if(id!=null)return data.times.map((_,i)=>data.series.get(id)?.[i]?.[key] ?? null)
  if(key==='down'||key==='up')return data.totals.map(row=>row.count?row[key]:null)
  const values=Array<number|null>(data.times.length).fill(null)
  for(const row of data.series.values()){
    row.forEach((sample,i)=>{
      const value=sample?.[key]
      if(value!=null && Number.isFinite(value))values[i]=Math.max(values[i]??value,value)
    })
  }
  return values
}

export function sparkSeries(row:Series, probes=false) {
  const keys:Metric[]=probes&&!row.some(p=>p?.down!=null)?['ping']:['down','up']
  return {datasets:keys.map(key=>({
    data:row.map(point => point?.[key] ?? null),
    borderColor:key!=='up'?'var(--chart-down,var(--ui-accent))':'var(--chart-up,#0fbd99)',
    tension:.28, fill:true, fade:true, borderWidth:1.7,
  }))}
}

// Numeric data only. Never include node names, original IDs, addresses or notes.
export function timelineCsv(data: FleetTimeline, ids: number[]) {
  const rows = ['server,time_utc,download_Bps,upload_Bps,cpu_pct,memory_pct,ping_ms,loss_pct']
  ids.forEach((id, index) => {
    data.times.forEach((time, i) => {
      const point = data.series.get(id)?.[i]
      const values = metrics.map(key => Number.isFinite(point?.[key]) ? point?.[key] : '')
      rows.push(['S'+(index+1),new Date(time*1000).toISOString(),...values].join(','))
    })
  })
  return rows.join('\r\n')
}
