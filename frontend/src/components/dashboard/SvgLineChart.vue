<template>
  <div class="svg-chart">
    <div v-if="!spark && options?.plugins?.legend?.display !== false && lines.length" class="svg-chart__legend">
      <button v-for="(line,i) in lines" :key="i" type="button" :aria-pressed="!hidden.has(i)" @click="toggle(i)">
        <svg width="18" height="8" viewBox="0 0 18 8" aria-hidden="true"><path d="M2 4h14" :stroke="line.borderColor" :stroke-dasharray="line.borderDash?.join(' ')" stroke-linecap="round" stroke-width="3"/></svg>
        {{ line.label }}
      </button>
    </div>
    <div ref="plot" class="svg-chart__plot">
      <svg :viewBox="`0 0 ${width} ${height}`" :aria-label="lines.map(l=>l.label).filter(Boolean).join(' · ') || $t('main.stats.title')"
        :role="inspectable ? 'button' : 'img'" :tabindex="tips ? 0 : undefined" @pointermove="pointAt" @pointerdown="pointAt"
        :preserveAspectRatio="spark ? 'none' : undefined" @click="inspect"
        @pointerleave="selected=null" @blur="selected=null" @keydown="keyAt" dir="ltr">
        <defs>
          <clipPath :id="clip"><rect :x="left-2" y="1" :width="right-left+4" :height="bottom+2"/></clipPath>
          <template v-for="line in drawing" :key="line.index">
            <linearGradient v-if="line.fade" :id="clip+'-fill-'+line.index" x2="0" y2="1">
              <stop offset="0" :stop-color="line.borderColor" stop-opacity=".38"/>
              <stop offset="1" :stop-color="line.borderColor" stop-opacity=".015"/>
            </linearGradient>
          </template>
        </defs>
        <template v-if="!spark">
        <g v-for="axis in axes" :key="axis">
          <g v-for="(value,i) in ticks(axis)" :key="i">
            <path v-if="axis==='y' && options?.scales?.y?.grid?.display !== false" :d="`M${left} ${y(value,axis)}H${right}`" class="svg-chart__grid"/>
            <text :x="axis==='y' ? left-6 : right+6" :y="y(value,axis)+3" :text-anchor="axis==='y' ? 'end' : 'start'">{{ tickLabel(value,axis,i) }}</text>
          </g>
        </g>
        <text v-for="(i,k) in xTicks" :key="i" :x="x(i)" :y="height-4" :text-anchor="k===0?'start':k===xTicks.length-1?'end':'middle'">{{ data.labels?.[i] }}</text>
        </template>
        <g :clip-path="`url(#${clip})`">
          <path v-if="failureBands" class="svg-chart__failures" :d="failureBands" fill="rgb(var(--v-theme-error))" fill-opacity=".21"/>
          <g v-for="line in drawing" :key="line.index">
            <path v-if="line.fill" :d="line.area" :fill="line.fade ? 'url(#'+clip+'-fill-'+line.index+')' : line.backgroundColor || line.borderColor" :fill-opacity="line.fade || line.backgroundColor ? 1 : .12"/>
            <path :d="line.path" fill="none" :stroke="line.borderColor" :stroke-width="line.borderWidth || 2" :stroke-dasharray="line.borderDash?.join(' ')" stroke-linecap="round" stroke-linejoin="round"/>
            <circle v-for="p in line.dots" :key="p.x" :cx="p.x" :cy="p.y" :r="line.pointRadius || 2" :fill="line.borderColor"/>
          </g>
          <path v-if="cursor != null && cursor<n" :d="`M${x(cursor)} 3V${bottom}`" class="svg-chart__cursor" style="opacity:.85"/>
          <path v-if="tips && selected!==null && selected<n" :d="`M${x(selected)} 3V${bottom}`" class="svg-chart__cursor"/>
        </g>
      </svg>
      <output v-if="tips && selected!==null && selected<n" class="svg-chart__tip" :style="x(selected)>(width/2)?{right:'5%'}:{left:'5%'}" aria-live="polite">
        <b>{{ data.labels?.[selected] }}</b><span v-for="(row,i) in tipRows" :key="i">{{ row }}</span>
      </output>
    </div>
  </div>
</template>
<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, useId } from 'vue'
interface Series { label?: string; data: (number|null)[]; borderColor?: string; backgroundColor?: string; borderWidth?: number; borderDash?: number[]; yAxisID?: string; pointRadius?: number; fill?: boolean; fade?:boolean; tension?: number }
interface Point {x:number; y:number}
const props=defineProps<{data:{labels?:unknown[];datasets?:Series[];failures?:number[]};options?:any; spark?:boolean; inspectable?:boolean; cursor?:number}>()
const emit=defineEmits<{inspect:[index:number]}>()
function inspect() {
  if(props.inspectable && n.value) emit('inspect', selected.value ?? props.cursor ?? n.value-1)
}
const lines=computed(()=>props.data?.datasets ?? [])
const n=computed(()=>Math.max(0,props.data?.labels?.length ?? 0,...lines.value.map(l=>l.data.length)))
const plot=ref<HTMLElement>(),width=ref(props.spark?300:560),height=ref(props.spark?42:200),selected=ref<number|null>(null)
const hidden=ref(new Set<number>()), clip='plot-'+useId(),tips=computed(()=>!props.spark && props.options?.plugins?.tooltip?.enabled!==false)
const active=computed(()=>lines.value.map((l,index)=>({...l,index})).filter(l=>!hidden.value.has(l.index)))
const axes=computed(()=>props.options?.scales?.y1?['y','y1']:['y'])
const left=computed(()=>props.spark?1:Math.min(72, Math.max(56,width.value*.14))), right=computed(()=>props.spark?width.value-1:Math.max(left.value+1,width.value-(axes.value.length>1?Math.min(58,width.value*.14):10)))
const bottom=computed(()=>props.spark?height.value-2:Math.max(15,height.value-22))
const x=(i:number)=>left.value+(n.value<2?.5:i/(n.value-1))*(right.value-left.value)
const failureBands=computed(()=>{
  const width=Math.max(2,(right.value-left.value)/Math.max(1,n.value-1))
  return props.data?.failures?.map((count,i)=>count?`M${x(i)-width/2} 3h${width}V${bottom.value}h-${width}Z`:'').join('')
})
const bounds=computed(()=>Object.fromEntries(axes.value.map(id=>{
  const opts=props.options?.scales?.[id], lo=opts?.min ?? 0
  let hi=Math.max(lo+1,opts?.suggestedMax ?? 0)
  for(const l of active.value.filter(l=>(l.yAxisID??'y')===id)) for(const v of l.data) if(typeof v==='number' && Number.isFinite(v)) hi=Math.max(hi,v)
  return [id,[lo,Math.max(lo+1,opts?.max ?? hi)]]
})))
const y=(v:number,id:string)=>{const [a,b]=bounds.value[id]??[0,1];return bottom.value-(v-a)/(b-a)*(bottom.value-8)}
function ticks(id:string) {
  const [a,b]=bounds.value[id]
  // Whole-byte rates and counts can round adjacent ticks to the same label.
  for(let steps=height.value<145?2:4;steps>1;steps/=2){
    const values=Array.from({length:steps+1},(_,i)=>a+(b-a)*i/steps)
    if(new Set(values.map((v,i)=>tickLabel(v,id,i))).size===values.length)return values
  }
  return [a,b]
}
function tickLabel(v:number,id:string,i:number){return props.options?.scales?.[id]?.ticks?.callback?.(v,i) ?? Number(v.toPrecision(3)).toLocaleString()}
const xTicks=computed(()=>{const count=Math.min(n.value,props.options?.scales?.x?.ticks?.maxTicksLimit ?? 6,Math.max(2,Math.floor((right.value-left.value)/85)));return Array.from({length:count},(_,i)=>Math.round(i*(n.value-1)/Math.max(1,count-1)))})
const drawing=computed(()=>active.value.map(l=>{
  const runs:Point[][]=[]; let run:Point[]=[]
  l.data.forEach((v,i)=>{if(typeof v!=='number'||!Number.isFinite(v)){run=[];return} if(!run.length)runs.push(run);run.push({x:x(i),y:y(v,l.yAxisID??'y')})})
  const path=(r:Point[])=>r.map((p,i)=>{if(!i)return `M${p.x},${p.y}`;const a=r[i-1];const dx=(p.x-a.x)*Math.min(.5,l.tension ?? 0);return dx?`C${a.x+dx},${a.y} ${p.x-dx},${p.y} ${p.x},${p.y}`:`L${p.x},${p.y}`}).join('')
  return {...l,path:runs.map(path).join(' '),area:runs.map(r=>path(r)+`V${bottom.value}H${r[0].x}Z`).join(' '),dots:runs.flatMap(r=>l.pointRadius || r.length===1 ? r:[])}
}))
function toggle(i:number){const copy=new Set(hidden.value);if(copy.has(i))copy.delete(i);else copy.add(i);hidden.value=copy}
function pointAt(e:PointerEvent){if(!tips.value||!plot.value||!n.value)return;const v=e.clientX-plot.value.getBoundingClientRect().left;selected.value=Math.max(0,Math.min(n.value-1,Math.round((v-left.value)/(right.value-left.value)*(n.value-1))))}
function keyAt(e:KeyboardEvent) {
  if (!tips.value || !n.value) return
  const i=selected.value ?? props.cursor ?? -1
  if (props.inspectable && (e.key==='Enter' || e.key===' ')) { e.preventDefault(); inspect() }
  else if (e.key==='Escape') selected.value=null
  else if (['ArrowLeft','ArrowRight','Home','End'].includes(e.key)) {
    e.preventDefault()
    selected.value=Math.max(0,Math.min(n.value-1,e.key==='Home'?0:e.key==='End'?n.value-1:i+(e.key==='ArrowRight'?1:-1)))
  }
}
const tipRows=computed(()=>{const i=selected.value??0, cb=props.options?.plugins?.tooltip?.callbacks;const items=active.value.filter(l=>typeof l.data[i]==='number').map(l=>({dataset:l,raw:l.data[i],parsed:{y:l.data[i]},dataIndex:i}));const rows=items.map(c=>cb?.label?.(c)??`${c.dataset.label??''} · ${tickLabel(c.raw!,c.dataset.yAxisID??'y',i)}`);if(items.length&&cb?.footer)rows.push(cb.footer(items));if(!items.length&&cb?.empty)rows.push(cb.empty(i));return rows})
let ro:ResizeObserver
onMounted(()=>{if(props.spark || !plot.value)return;ro=new ResizeObserver(([e])=>{width.value=Math.max(1,e.contentRect.width);height.value=Math.max(1,e.contentRect.height)});ro.observe(plot.value)})
onBeforeUnmount(()=>ro?.disconnect())
</script>
<style scoped>
.svg-chart svg[role="button"] { cursor:crosshair; }
.svg-chart{height:100%;width:100%;min-width:0;display:flex;flex-direction:column;gap:4px;color:rgb(var(--v-theme-on-surface))}.svg-chart__plot{position:relative;min-height:0;flex:1}.svg-chart__plot>svg{display:block;width:100%;height:100%;overflow:visible}.svg-chart text{fill:currentColor;font:10px system-ui,sans-serif;opacity:.78;font-variant-numeric:tabular-nums}.svg-chart__grid,.svg-chart__cursor{stroke:currentColor;opacity:.13;fill:none}.svg-chart__cursor{opacity:.5;stroke-dasharray:3 3}.svg-chart__legend{display:flex;gap:4px 12px;justify-content:center;flex-wrap:wrap}.svg-chart__legend button{font:inherit;font-size:12px;display:flex;align-items:center;gap:4px;min-height:25px}.svg-chart__legend [aria-pressed=false]{opacity:.5;text-decoration:line-through}.svg-chart__tip{position:absolute;top:4px;display:grid;padding:6px 10px;pointer-events:none;background:rgb(var(--v-theme-surface));border:1px solid rgba(var(--v-theme-on-surface),.2);border-radius:8px;font-size:12px}.svg-chart :focus-visible{outline:2px solid rgb(var(--v-theme-primary));outline-offset:1px}
</style>
