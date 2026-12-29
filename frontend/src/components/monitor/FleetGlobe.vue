<template>
  <div ref="frame" class="earth" dir="ltr" :class="{flat, dragging: drag}" :aria-hidden="decorative || undefined">
    <canvas ref="surface" :aria-label="interactive ? t('atlas.rotate') : undefined" :tabindex="interactive ? 0 : undefined"
      @keydown="rotateKey" @pointerdown="start" @pointermove="move" @pointerup="drag = undefined" @lostpointercapture="drag = undefined" />
    <template v-if="!decorative">
      <svg v-if="routes.length" class="connections" :viewBox="'0 0 '+width+' '+height" aria-hidden="true">
        <line v-for="s in stems" :key="s.code" :x1="s.x0" :y1="s.y0" :x2="s.x" :y2="s.y" stroke="#c2e0ff" stroke-width=".9" opacity=".76"/>
        <g v-for="route in routes" :key="route.from+route.to" :class="[route.state,{dim:spot ? !touches(route) : route.dim,selected:spot ? touches(route) : route.selected}]">
          <path class="shade" :d="route.path"/>
          <path class="beam" :d="route.path"/>
          <path v-if="route.active" class="pulse" :d="route.path" pathLength="100"/>
          <path v-if="route.arrow" class="direction" :transform="route.arrow" d="M-4 -3L1 0L-4 3"/>
          <path v-if="!wall" class="hit" :d="route.path" @click="emit('routes',{from:route.from,to:route.to})">
            <title>{{ route.title }}</title>
          </path>
        </g>
      </svg>
      <button v-for="pin in pins" :key="pin.code" type="button" class="pin" :class="[pin.state,{destination:pin.onlyExit,dual:pin.dual}]" :disabled="wall && pin.onlyExit"
        :style="{left:pin.x+'px', top:pin.y+'px'}" :aria-label="pin.title"
        @pointerenter="$event.pointerType==='mouse' && (hovered=pin.code)" @pointerleave="hovered=''"
        @focus="($event.target as HTMLElement).matches(':focus-visible') && (keyboard=pin.code)" @blur="keyboard=''" @keydown.esc="keyboard='';hovered=''"
        :aria-pressed="region === pin.code" @click="pin.onlyExit ? emit('routes',{to:pin.code}) : region = region === pin.code ? '' : pin.code">
        <span v-if="pin.label" :class="pin.label">{{ pin.code }} <b>{{ pin.count }}</b></span>
      </button>
      <div v-if="spot" aria-hidden="true" class="map-index" :class="{top:spot.y>height*.68}">
        <b>{{spot.code}}</b>{{spot.title}}
      </div>
      <div class="map-tools">
        <button v-if="!expanded && !wall && paths" type="button" :aria-label="t('routes.expand')" :title="t('routes.expand')" @click="emit('routes',{})">
          <v-icon icon="mdi-arrow-expand" size="17"/>
        </button>
        <button v-if="!flat && yaw !== home" type="button" :aria-label="t('atlas.reset')" :title="t('atlas.reset')" @click="resetView">
          <v-icon icon="mdi-crosshairs-gps" size="17" />
        </button>
        <button type="button" :aria-label="t(flat ? 'atlas.globe' : 'atlas.world')" :title="t(flat ? 'atlas.globe' : 'atlas.world')" @click="flat = !flat">
          <v-icon :icon="flat ? 'mdi-earth' : 'mdi-map-outline'" size="17" />
        </button>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useTheme } from 'vuetify'
import { regionName, type monitorRegions } from '@/utils/monitor'
import { arcCenter, arcShape, countryCenter as center, groupPaths, type FleetPath, type MapFilter } from '@/utils/fleetRoutes'
import world from '@/assets/world-dots.svg?raw'

const props = defineProps<{
  regions?:ReturnType<typeof monitorRegions>, decorative?:boolean, paths?:FleetPath[], expanded?:boolean, wall?:boolean, focus?:FleetPath
}>()
const emit=defineEmits<{routes:[filter:MapFilter]}>()
const region = defineModel<string>('region', {default:''})
const {t, locale} = useI18n()
const theme=useTheme()
const sunlit=computed(()=>!theme.global.current.value.dark)
const frame = ref<HTMLElement>(), surface = ref<HTMLCanvasElement>()
const width = ref(0), height = ref(0), flat = ref(false)
const interactive = computed(() => !flat.value && !props.decorative)
const arcs=computed(()=>groupPaths(props.paths || []))
const focused=computed(()=>{
  if(props.focus?.from && props.focus?.to) return arcCenter(props.focus.from,props.focus.to)
  if(arcs.value.length===1) return arcCenter(arcs.value[0].from,arcs.value[0].to)
})
const linked=computed(()=>!!arcs.value.length)
const home = computed(() => {
  if(focused.value) return focused.value.lon
  const active = center(region.value)
  if (active) return active[0] - 180
  if(linked.value) return center(arcs.value[0].from)![0]-180
  const lon = (center(props.regions?.[0]?.code ?? '')?.[0] ?? 306) - 180
  return lon - (lon > 90 ? 24 : 0)
})
const yaw = ref(home.value)
let manual=false
function resetView(){manual=false;yaw.value=home.value}
watch(home,value=>{if(!manual)yaw.value=value})
watch([region,()=>props.focus?.from,()=>props.focus?.to],resetView)
const drag = ref<{x:number, yaw:number}>()
function start(e:PointerEvent) {
  if (!interactive.value || !e.isPrimary || e.button !== 0) return
  surface.value?.setPointerCapture(e.pointerId)
  drag.value = {x:e.clientX, yaw:yaw.value}
}
function move(e:PointerEvent) {
  if (drag.value && e.isPrimary){
    manual=true
    yaw.value=drag.value.yaw-(e.clientX-drag.value.x)*240/width.value
  }
}
function rotateKey(e:KeyboardEvent) {
  if (e.key === 'ArrowLeft') yaw.value -= 20
  else if (e.key === 'ArrowRight') yaw.value += 20
  else if (e.key === 'Home') resetView()
  else return
  manual=e.key!=='Home'
  e.preventDefault()
}

// Both views use the same Natural Earth grid and country coordinates. The SVG
// stores each row of land as one or more horizontal runs of 2.4 degree dots.
const land:number[][] = []
for (const [,x,y,n] of world.matchAll(/M(\d+) (\d+)h(\d+)\.1/g)) {
  for (let i=0;i<=Number(n);i++) land.push([(Number(x)+i)*2.4-180, 89-Number(y)*2.4])
}
const rad = Math.PI/180
const projection = computed(() => {
  const w=width.value, h=height.value, angle=yaw.value
  // On narrow cards the toolbar would otherwise cover northern markers.
  const tools = !props.decorative && w < 290 ? Math.min(44, h * .3) : 0
  const room = h - tools
  const r=props.expanded ? Math.min(w*.43,room*.438) : Math.min(w*.406,room*(linked.value ? .46 : .69))
  const cx=w*.505, cy=tools + room*(props.expanded ? .505 : linked.value ? .52 : w<290 ? .61 : .74)
  const pitch = (focused.value?.lat ?? (90-(center(region.value)?.[1] ?? (linked.value?63:74))))*rad
  const sin=Math.sin(pitch), cos=Math.cos(pitch)
  const mapWidth = Math.min(w*.93, room*1.94)
  function project(lon:number, lat:number) {
    if (flat.value) return {x:w/2+lon*mapWidth/360, y:tools+room/2+(7-lat)*mapWidth/360, z:1}
    const a=(lon-angle)*rad, b=lat*rad
    const dx=Math.cos(b)*Math.sin(a), dz=Math.cos(b)*Math.cos(a)
    const dy=dz*sin-Math.sin(b)*cos
    return {x:cx+r*(.985*dx+.174*dy), y:cy+r*(.985*dy-.174*dx), z:dz*cos+Math.sin(b)*sin}
  }
  return {w,h,r,cx,cy,project,mapWidth}
})
const routes=computed(()=>{
  if(!width.value || !height.value)return []
  const focus=props.focus
  const shown=arcs.value.slice(0,props.expanded?128:48)
  const selected=arcs.value.find(a=>a.from===focus?.from && a.to===focus?.to)
  if(selected && !shown.includes(selected))shown.push(selected)
  return shown.reverse().flatMap(a=>{
    const shape=arcShape(a,projection.value,flat.value)
    if(!shape) return []
    const title=regionName(a.from,locale.value)+' → '+regionName(a.to,locale.value)+' · '+t('routes.paths',{n:a.count})
    return [{...a,...shape,title,dim:!!selected && selected!==a,selected:selected===a}]
  })
})
const pins = computed(() => {
  const {w,h,project} = projection.value
  const places=new Map((props.regions??[]).map(r=>[r.code,{...r,exits:0}]))
  for(const path of props.paths??[]){
    if(!path.to || !path.from)continue
    const node=places.get(path.to) || {code:path.to,count:0,online:0,exits:0}
    node.exits++
    places.set(path.to,node)
  }
  const points=[...places.values()].flatMap(({code,count,online,exits})=>{
    const coords=center(code)
    if (!coords) return []
    const {x,y,z}=project(coords[0]-180,90-coords[1])
    if (z<0 || y<6 || y>h-6) return []
    const title=[regionName(code,locale.value)||code,count?t('monitor.totalNodes',{total:count,online}):'',exits?t('routes.inRegion',{n:exits}):''].filter(Boolean).join(' · ')
    return [{x,y,x0:x,y0:y,code,title,count:count||exits,onlyExit:!count,dual:!!(count&&exits),state:!online?'off':online<count?'mixed':'on',label:''}]
  })
  // Keep the true endpoints fixed. A short leader separates overlapping pins
  // without moving the actual line or inventing a more precise location.
  if(linked.value){
    const gap=props.expanded?24:w<220?15:20
    const placed:typeof points=[]
    for(const p of points){
      if(placed.some(q=>Math.hypot(q.x-p.x,q.y-p.y)<gap)){
        find: for(const scale of [1,1.55,2,2.6]){
          for(let i=0;i<16;i++){
            const theta=i*Math.PI/8
            const x=p.x0+Math.cos(theta)*gap*scale, y=p.y0+Math.sin(theta)*gap*scale
            if(x<10 || y<10 || x>w-10 || y>h-10 || (y<55 && x>w-126 && !props.expanded))continue
            if(placed.every(q=>Math.hypot(q.x-x,q.y-y)>=gap-1)){
              p.x=x;p.y=y
              break find
            }
          }
        }
      }
      placed.push(p)
    }
  }
  const labels:{x:number,y:number}[]=[]
  for (const p of points) {
    if (w<238 || (flat.value && !props.expanded) || p.y<16 || p.y>h-16) continue
    for (const side of [1,-1]) {
      const x=p.x+side*38, y=p.y
      if (x<28 || x>w-28 || (x>w-135 && y<60)) continue
      if (points.some(q=>Math.abs(q.x-x)<35 && Math.abs(q.y-y)<20) ||
          labels.some(q=>Math.abs(q.x-x)<58 && Math.abs(q.y-y)<30)) continue
      labels.push({x,y})
      p.label=side===1?'east':'west'
      break
    }
  }
  return points
})

const hovered=ref(''), keyboard=ref('')
const spot=computed(()=>pins.value.find(p=>p.code===(hovered.value || keyboard.value)))
const touches=(route:{from:string,to:string})=>route.from===spot.value?.code || route.to===spot.value?.code
const stems=computed(()=>pins.value.filter(p=>p.x!==p.x0 || p.y!==p.y0))

function draw() {
  const c=surface.value?.getContext('2d')
  const {w,h,r,cx,cy,project,mapWidth}=projection.value
  if (!c || !w || !h) return
  const scale=Math.min(2,window.devicePixelRatio||1,Math.sqrt(1600000/(w*h)))
  if (c.canvas.width!==Math.round(w*scale)) c.canvas.width=Math.round(w*scale)
  if (c.canvas.height!==Math.round(h*scale)) c.canvas.height=Math.round(h*scale)
  c.setTransform(scale,0,0,scale,0,0)
  c.clearRect(0,0,w,h)
  const day = sunlit.value
  if (!flat.value) {
    const disk = (radius:number, fill:CanvasGradient) => {
      c.beginPath(); c.arc(cx,cy,radius,0,Math.PI*2); c.fillStyle=fill; c.fill()
    }
    const glow=c.createRadialGradient(cx,cy,r*.9,cx,cy,r*1.32)
    glow.addColorStop(0,day?'#4b94ff65':'#5aebffad')
    glow.addColorStop(.32,day?'#5ea1ff32':'#328cf848')
    glow.addColorStop(1,'#175ede00')
    disk(r*1.32,glow)
    const ocean=c.createRadialGradient(cx-r*.34,cy-r*.48,0,cx,cy,r)
    const colors = day
      ? ['#ffffff','#f4fcff','#c4ddff','#b8d9fb','#f8ffff']
      : ['#174665','#102650','#07122b','#114472','#7debff']
    const stops=[0,.5,.87,.97,1]
    stops.forEach((stop,i)=>ocean.addColorStop(stop,colors[i]))
    disk(r,ocean)
    c.strokeStyle=day?'#528df8a6':'#b8eaffc7'
    c.lineWidth=1.2
    c.stroke()
    // Compass graduations stay on the canvas, independent of map labels.
    if (r>100 && !props.decorative) {
      c.beginPath()
      for(let i=0;i<120;i++) {
        const dx=Math.cos(i*rad*3),dy=Math.sin(i*rad*3)
        const length=i%5===0 ? 6 : 2.5
        c.moveTo(cx+dx*(r+6),cy+dy*(r+6))
        c.lineTo(cx+dx*(r+6+length),cy+dy*(r+6+length))
      }
      c.strokeStyle=day?'#4974bd62':'#93e4ff66'
      c.lineWidth=.83
      c.stroke()
    }
    c.beginPath()
    const grid = (meridian:boolean, fixed:number) => {
      let started=false
      for (let v=-180;v<=180;v+=3) {
        const p = meridian ? project(fixed,v/2) : project(v,fixed)
        if (p.z<0) started=false
        else { if (started) c.lineTo(p.x,p.y); else c.moveTo(p.x,p.y); started=true }
      }
    }
    for (let i=-180;i<180;i+=15) grid(true,i)
    for (let i=-75;i<=75;i+=15) grid(false,i)
    c.lineWidth=.65; c.strokeStyle=day?'#4982d63d':'#85cbff30'; c.stroke()
  }
  const fill=c.createLinearGradient(w*.14,0,w*.9,h*.55)
  fill.addColorStop(0,day?'#087c84':'#24cbbd')
  fill.addColorStop(.38,day?'#1677d1':'#87faff')
  fill.addColorStop(.73,day?'#395ac5':'#77adff')
  fill.addColorStop(1,day?'#6947ca':'#ab8fff')
  c.fillStyle=fill
  const size=flat.value?Math.max(.75,mapWidth/430):r/106
  for (const [lon,lat] of land) {
    const {x,y,z}=project(lon,lat)
    if (z<=0 || y<0 || y>h) continue
    c.globalAlpha=day ? .46+z*.5 : .28+z*.66
    c.beginPath(); c.arc(x,y,size*(.54+z*.46),0,Math.PI*2); c.fill()
  }
  c.globalAlpha=1
  if (flat.value || linked.value) return
  // The far side of each orbit passes behind the globe.
  for (const [tilt,offset] of [[-.42,.13],[.36,-.08]]) {
    c.beginPath()
    let visible=false
    for (let i=0;i<=360;i++) {
      const a=Math.cos(i*rad)*1.28, b=Math.sin(i*rad)*.33+offset
      if (i>180 && a*a+b*b<1) { visible=false; continue }
      const x=cx+r*(a*Math.cos(tilt)-b*Math.sin(tilt)), y=cy+r*(a*Math.sin(tilt)+b*Math.cos(tilt))
      if (visible) c.lineTo(x,y); else c.moveTo(x,y)
      visible=true
    }
    c.lineWidth=.95; c.strokeStyle=day?'#2a68dd70':tilt<0?'#89e0ff9c':'#5b9dff80'; c.stroke()
  }
}
let observer:ResizeObserver, paint=0
watch([projection,flat,linked,sunlit],()=>{ if (!paint) paint=requestAnimationFrame(()=>{paint=0;draw()}) })
onMounted(()=>{
  observer=new ResizeObserver(([entry])=>{
    width.value=entry.contentRect.width
    height.value=entry.contentRect.height
  })
  observer.observe(frame.value!)
})
onBeforeUnmount(()=>{ observer?.disconnect(); cancelAnimationFrame(paint) })
</script>

<style scoped>
.earth { position:relative; isolation:isolate; overflow:hidden; min-width:0; }
.earth::before { content:''; position:absolute; inset:0; background:radial-gradient(#a3ddff95 .6px,transparent 1.1px) 4px 0/83px 59px,radial-gradient(#abc9ff70 .7px,transparent 1.2px) 10px 19px/49px 71px; mask-image:linear-gradient(90deg, transparent,#000 25%,#000 85%,transparent); }
canvas { position:absolute; width:100%; height:100%; inset:0; }
canvas[tabindex],.earth[aria-hidden] canvas { mask-image:linear-gradient(to right,transparent,#000 10%,#000 92%,transparent); }
canvas[tabindex] { touch-action:pan-y; cursor:grab; }
.dragging canvas { cursor:grabbing; }
.earth .pin { --tone:#46f3c4; display:grid; place-items:center; position:absolute; height:24px; width:24px; margin:-12px; border-radius:50%; }
.earth .off { --tone:#ff8078; }
.earth .mixed { --tone:#ffc466; }
.earth .pin::after { content:''; width:10px; height:10px; border:1.5px solid white; background:var(--tone); border-radius:50%; box-shadow:0 0 0 5px color-mix(in srgb,var(--tone) 24%,transparent),0 0 18px var(--tone); }
.pin:is(:hover,:focus-visible,[aria-pressed=true]) { z-index:3; outline:1px solid white; }
.pin span { position:absolute; display:flex; align-items:center; gap:5px; padding:2px 7px; font:600 11px/1.5 var(--ui-font); color:#fff; background:#071c43e6; border:1px solid #88c5ff63; border-radius:6px; }
.pin .east { left:100%; }
.pin .west { right:100%; }
.pin b { color:var(--tone); }
.earth:has(.connections) .pin:not(.destination) { --tone:#54f9cc; }
.earth:has(.connections) .pin.off:not(.destination) { --tone:#ff8078 }
.earth .pin.destination,.earth .pin.dual { --tone:#ffca70; }
.earth .pin.destination::after { border-radius:2px; width:9px; height:9px; transform:rotate(45deg); border-color:#fff1cd; }
.earth .pin.dual::before { content:''; position:absolute; width:17px; height:17px; border:1px solid #ffca70; transform:rotate(45deg); border-radius:4px; }
.earth .pin.dual::after { background:#61eed1; }
.connections { position:absolute; inset:0; width:100%; height:100%; pointer-events:none; fill:none; stroke-linejoin:round; stroke-linecap:round; }
.connections g { --beam:#bdcafe; }
.connections .active { --beam:#45ffcf; }
:root[data-motion=static] .connections .pulse { display:none; }
.connections :is(.checked,.pending) { --beam:#79ccff; }
.connections .failed { --beam:#ff8786; }
.connections :is(.offline,.stale) { --beam:#92a6c6; }
.connections .dim { opacity:.16; }
.connections .dim .pulse { animation-play-state:paused; }
.map-index { position:absolute; z-index:4; inset:auto auto 11px 50%; transform:translateX(-50%);
  width:max-content; max-width:94%; display:flex; align-items:center; gap:7px; color:var(--ui-label);
  background:var(--ui-surface); font-size:.78rem; line-height:1.4; padding:7px 10px;
  border:1px solid var(--ui-separator); border-radius:9px; box-shadow:0 4px 20px #08132c1c; pointer-events:none; }
.map-index b {color:var(--ui-link)}
.map-index.top {bottom:auto;top:11px}
@media(hover:hover) and (prefers-reduced-motion:no-preference) {
  .connections g {transition:opacity var(--ui-duration) ease}
}
.connections .shade { stroke:#07183975; stroke-width:3; }
.connections .beam { stroke:var(--beam); stroke-width:1.45; stroke-dasharray:4 4; }
.connections .direction { stroke:var(--beam); stroke-width:1.8; }
.connections :is(.checked,.failed,.pending) .beam { stroke-dasharray:.7 4; }
.connections .active .beam { stroke-width:1.85; stroke-dasharray:none; }
.connections .selected .beam { stroke-width:2.6; }
.connections .pulse { stroke:#fff; stroke-width:2.3; stroke-dasharray:3 97; animation:forward 3.25s linear infinite; }
.connections .hit { pointer-events:stroke; stroke:transparent; stroke-width:11; cursor:pointer; }
.connections g:has(.hit:hover) .beam { stroke:var(--ui-link); stroke-width:2.5; }
@keyframes forward { to { stroke-dashoffset:-100; } }
@media(prefers-reduced-motion:reduce){ .connections .pulse { display:none; } }
.map-tools { position:absolute; top:14px; right:16px; display:flex; gap:5px; }
.map-tools button { display:grid; place-items:center; width:32px; height:32px; font-size:1rem; color:#d3e7ff; border-radius:9px; background:#122c57ba; border:1px solid #a8ceff45; }
.map-tools button:hover { color:white; border-color:currentColor; }
:root[data-surface=light] .earth .pin:not(.destination) { --tone:#00836d; }
:root[data-surface=light] .earth .pin.off:not(.destination) { --tone:#d5244f; }
:root[data-surface=light] .earth .pin:is(.mixed,.destination,.dual) { --tone:#a95200; }
:root[data-surface=light] .pin span,:root[data-surface=light] .map-tools button {
  color:#112f56; background:#ffffffef; border-color:#6094d76e; box-shadow:0 2px 9px #183d7010;
}
:root[data-surface=light] .pin[aria-pressed=true] { outline-color:#1741aa; }
:root[data-surface=light] .earth .pin.dual::after { background:#009485; }
:root[data-surface=light] .earth .pin.dual::before { border-color:#b75800; }
:root[data-surface=light] .connections g { --beam:#5855c8; }
:root[data-surface=light] .connections .active { --beam:#00815f; }
:root[data-surface=light] .connections :is(.checked,.pending) { --beam:#205ada; }
:root[data-surface=light] .connections .failed { --beam:#ce2254; }
:root[data-surface=light] .connections :is(.offline,.stale) { --beam:#536f9c; }
:root[data-surface=light] .connections :is(.shade,line) { stroke:#f8fcff; }
:root[data-surface=light] .connections g:has(.hit:hover) .beam { stroke:#0a2258; }
:root[data-surface=light] .map-tools button:hover { border-color:#2865e3; }
@media(max-width:600px) { .map-tools { top:6px; right:6px; } .map-tools button { width:34px; height:34px; } }
</style>
