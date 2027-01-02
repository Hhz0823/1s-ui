<template>
  <div ref="frame" class="earth" dir="ltr" :class="{flat, dragging: drag, expanded}" :aria-hidden="decorative || undefined">
    <canvas ref="surface" :aria-label="interactive ? t('atlas.rotate') : undefined" :tabindex="interactive ? 0 : undefined"
      @keydown="rotateKey" @pointerdown="start" @pointermove="move" @pointerup="drag = undefined" @lostpointercapture="drag = undefined" />
    <template v-if="!decorative">
      <div v-if="width >= 250" class="hud-top" aria-hidden="true">
        <span class="hud-dot" :class="{idle: !totalNodes}" />
        <b class="hud-mode">{{ flat ? '2D' : '3D' }}</b>
        <template v-if="regionCount">
          <i class="hud-sep" />
          <span class="hud-stat"><v-icon icon="mdi-map-marker-radius-outline" size="12" />{{ regionCount }}</span>
          <span v-if="totalNodes" class="hud-stat" :class="{ok: onlineNodes === totalNodes, warn: onlineNodes < totalNodes}">
            <v-icon icon="mdi-server-network-outline" size="12" />{{ onlineNodes }}/{{ totalNodes }}
          </span>
        </template>
      </div>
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
      <button v-for="pin in pins" :key="pin.code" type="button" class="pin" :class="[pin.state,{destination:pin.onlyExit,dual:pin.dual,selected:region===pin.code}]" :disabled="wall && pin.onlyExit"
        :style="{left:pin.x+'px', top:pin.y+'px'}" :aria-label="pin.title"
        @pointerenter="$event.pointerType==='mouse' && (hovered=pin.code)" @pointerleave="hovered=''"
        @focus="($event.target as HTMLElement).matches(':focus-visible') && (keyboard=pin.code)" @blur="keyboard=''" @keydown.esc="keyboard='';hovered=''"
        :aria-pressed="region === pin.code" @click="pin.onlyExit ? emit('routes',{to:pin.code}) : region = region === pin.code ? '' : pin.code">
        <span v-if="pin.label" :class="pin.label">{{ pin.code }} <b>{{ pin.count }}</b></span>
      </button>
      <div v-if="spot" aria-hidden="true" class="map-index" :class="{top:spot.y>height*.68}">
        <b>{{spot.code}}</b><span>{{spot.title}}</span><small v-if="spot.coord">{{spot.coord}}</small>
      </div>
      <div v-if="width >= 270 && !spot" class="hud-coords" aria-hidden="true">{{ hudReadout }}</div>
      <div class="map-tools">
        <button v-if="!expanded && !wall && paths" type="button" class="tool-btn" :aria-label="t('routes.expand')" :title="t('routes.expand')" @click="emit('routes',{})">
          <v-icon icon="mdi-arrow-expand" size="16"/>
        </button>
        <button v-if="!flat && yaw !== home" type="button" class="tool-btn" :aria-label="t('atlas.reset')" :title="t('atlas.reset')" @click="resetView">
          <v-icon icon="mdi-crosshairs-gps" size="16" />
        </button>
        <div class="mode-toggle" role="group" :aria-label="t(flat ? 'atlas.world' : 'atlas.globe')">
          <button type="button" :aria-pressed="!flat" :aria-label="t('atlas.globe')" :title="t('atlas.globe')" @click="setFlat(false)">
            <v-icon icon="mdi-earth" size="14" /><span>3D</span>
          </button>
          <button type="button" :aria-pressed="flat" :aria-label="t('atlas.world')" :title="t('atlas.world')" @click="setFlat(true)">
            <v-icon icon="mdi-map-outline" size="14" /><span>2D</span>
          </button>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useTheme } from 'vuetify'
import { appearance, useMotionActive } from '@/plugins/themes'
import { regionName, type monitorRegions } from '@/utils/monitor'
import { arcCenter, arcShape, fleetLongitude, countryCenter as center, groupPaths, type FleetPath, type MapFilter } from '@/utils/fleetRoutes'
import world from '@/assets/world-dots.svg?raw'

const props = defineProps<{
  regions?:ReturnType<typeof monitorRegions>, replies?:boolean, decorative?:boolean, paths?:FleetPath[], expanded?:boolean, wall?:boolean, focus?:FleetPath
}>()
const emit=defineEmits<{routes:[filter:MapFilter]}>()
const region = defineModel<string>('region', {default:''})
const {t, locale} = useI18n()
const theme=useTheme()
const sunlit=computed(()=>!theme.global.current.value.dark)
const frame = ref<HTMLElement>(), surface = ref<HTMLCanvasElement>()
const width = ref(0), height = ref(0)
const flatStorageKey = 'fleet.atlasFlat'
const initialFlat = (() => {
  if (props.decorative) return false
  try { return localStorage.getItem(flatStorageKey) === '1' } catch { return false }
})()
const flat = ref(initialFlat)
function setFlat(next: boolean) {
  flat.value = next
  if (props.decorative) return
  try { localStorage.setItem(flatStorageKey, next ? '1' : '0') } catch { /* ignore private storage */ }
}
const interactive = computed(() => !flat.value && !props.decorative)
const arcs=computed(()=>groupPaths(props.paths || []))
const focused=computed(()=>{
  if(props.focus?.from && props.focus?.to) return arcCenter(props.focus.from,props.focus.to)
  if(arcs.value.length===1) return arcCenter(arcs.value[0].from,arcs.value[0].to)
})
const linked=computed(()=>!!arcs.value.length)
const regionCount = computed(() => props.regions?.length ?? 0)
const totalNodes = computed(() => (props.regions ?? []).reduce((sum, r) => sum + (r.count || 0), 0))
const onlineNodes = computed(() => (props.regions ?? []).reduce((sum, r) => sum + (r.online || 0), 0))
function formatCoord(lon: number, lat: number) {
  const ns = lat >= 0 ? 'N' : 'S'
  const ew = lon >= 0 ? 'E' : 'W'
  return `${Math.abs(lat).toFixed(1)}°${ns} · ${Math.abs(lon).toFixed(1)}°${ew}`
}
const home = computed(() => {
  if(focused.value) return focused.value.lon
  const active = center(region.value)
  if (active) return active[0] - 180
  if(linked.value) return fleetLongitude(arcs.value)
  const lon = (center(props.regions?.[0]?.code ?? '')?.[0] ?? 306) - 180
  return lon - (lon > 90 ? 24 : 0)
})
const yaw = ref(home.value)
const hudReadout = computed(() => {
  if (flat.value) return 'WGS-84 · GLOBAL TELEMETRY'
  const normalized = ((((yaw.value % 360) + 540) % 360) - 180)
  return `LON ${Math.abs(normalized).toFixed(0)}°${normalized >= 0 ? 'E' : 'W'} · ORBITAL`
})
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
  const mapWidth = Math.min(w*.95, room*2.08)
  const flatYOffset = props.expanded ? 10 : 14
  function project(lon:number, lat:number) {
    if (flat.value) return {x:w/2+lon*mapWidth/360, y:tools+room/2+(flatYOffset-lat)*mapWidth/360, z:1}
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
    const lon = coords[0] - 180, lat = 90 - coords[1]
    const {x,y,z}=project(lon,lat)
    if (z<0 || y<6 || y>h-6) return []
    const title=[regionName(code,locale.value)||code,count?(props.replies?'网络应答 '+online+' / '+count:t('monitor.totalNodes',{total:count,online})):'',exits?t('routes.inRegion',{n:exits}):''].filter(Boolean).join(' · ')
    return [{x,y,x0:x,y0:y,lon,lat,coord:formatCoord(lon,lat),code,title,count:count||exits,onlyExit:!count,dual:!!(count&&exits),state:!online?'off':online<count?'mixed':'on',label:''}]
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
            if(x<10 || y<10 || x>w-10 || y>h-10 || (y<55 && x>w-145 && !props.expanded))continue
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
  const compactFlat = flat.value && !props.expanded
  const labelOffset = compactFlat ? 30 : 38
  const pinGapX = compactFlat ? 24 : 35
  const pinGapY = compactFlat ? 15 : 20
  const labelGapX = compactFlat ? 48 : 58
  const labelGapY = compactFlat ? 22 : 30
  for (const p of points) {
    if (w<238 || p.y<16 || p.y>h-16) continue
    const candidates: Array<{cls:'east'|'west'|'north'|'south', x:number, y:number}> = compactFlat
      ? [
          {cls:'east', x:p.x+labelOffset, y:p.y},
          {cls:'west', x:p.x-labelOffset, y:p.y},
          {cls:'north', x:p.x, y:p.y-20},
          {cls:'south', x:p.x, y:p.y+20},
        ]
      : [
          {cls:'east', x:p.x+labelOffset, y:p.y},
          {cls:'west', x:p.x-labelOffset, y:p.y},
        ]
    for (const c of candidates) {
      if (c.x<28 || c.x>w-28 || c.y<18 || c.y>h-18) continue
      if (c.x>w-145 && c.y<48) continue
      if (c.x<150 && c.y<38) continue
      if (c.x<165 && c.y>h-26) continue
      if (points.some(q=>q!==p && Math.abs(q.x-c.x)<pinGapX && Math.abs(q.y-c.y)<pinGapY) ||
          labels.some(q=>Math.abs(q.x-c.x)<labelGapX && Math.abs(q.y-c.y)<labelGapY)) continue
      labels.push({x:c.x,y:c.y})
      p.label=c.cls
      break
    }
  }
  return points
})

const hovered=ref(''), keyboard=ref('')
const spot=computed(()=>pins.value.find(p=>p.code===(hovered.value || keyboard.value)))
const touches=(route:{from:string,to:string})=>route.from===spot.value?.code || route.to===spot.value?.code
const stems=computed(()=>pins.value.filter(p=>p.x!==p.x0 || p.y!==p.y0))

function drawBrackets(c:CanvasRenderingContext2D, w:number, h:number, day:boolean) {
  const pad = 8, arm = 9
  c.save()
  c.strokeStyle = day ? 'rgba(29, 99, 237, .24)' : 'rgba(91, 196, 255, .28)'
  c.lineWidth = 1
  c.beginPath()
  // Top-left
  c.moveTo(pad, pad + arm); c.lineTo(pad, pad); c.lineTo(pad + arm, pad)
  // Top-right
  c.moveTo(w - pad - arm, pad); c.lineTo(w - pad, pad); c.lineTo(w - pad, pad + arm)
  // Bottom-left
  c.moveTo(pad, h - pad - arm); c.lineTo(pad, h - pad); c.lineTo(pad + arm, h - pad)
  // Bottom-right
  c.moveTo(w - pad - arm, h - pad); c.lineTo(w - pad, h - pad); c.lineTo(w - pad, h - pad - arm)
  c.stroke()
  c.restore()
}

const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)')
let animPhase = 0
let baseCanvas: HTMLCanvasElement | undefined
let baseScale = 0

function renderStaticBase(w: number, h: number, scale: number, day: boolean) {
  const { r, cx, cy, project, mapWidth } = projection.value
  if (!baseCanvas) baseCanvas = document.createElement('canvas')
  const bw = Math.round(w * scale)
  const bh = Math.round(h * scale)
  if (baseCanvas.width !== bw) baseCanvas.width = bw
  if (baseCanvas.height !== bh) baseCanvas.height = bh
  const c = baseCanvas.getContext('2d')
  if (!c) return
  c.setTransform(scale, 0, 0, scale, 0, 0)
  c.clearRect(0, 0, w, h)

  if (flat.value) {
    // Tactical 2D world map backdrop, lat/lon graticule and coordinate ticks
    const mapLeft = project(-180, 0).x
    const mapRight = project(180, 0).x
    const mapTop = Math.max(8, project(0, 78).y)
    const mapBottom = Math.min(h - 8, project(0, -56).y)

    const field = c.createRadialGradient(w * .5, h * .48, 8, w * .5, h * .48, Math.max(w, h) * .62)
    if (day) {
      field.addColorStop(0, 'rgba(29, 99, 237, .075)')
      field.addColorStop(.55, 'rgba(8, 145, 178, .035)')
      field.addColorStop(1, 'rgba(29, 99, 237, 0)')
    } else {
      field.addColorStop(0, 'rgba(56, 189, 248, .13)')
      field.addColorStop(.55, 'rgba(59, 130, 246, .05)')
      field.addColorStop(1, 'rgba(15, 23, 42, 0)')
    }
    c.fillStyle = field
    c.fillRect(0, 0, w, h)

    // Lat/lon grid lines
    c.save()
    c.beginPath()
    for (let lon = -150; lon <= 150; lon += 30) {
      const x = project(lon, 0).x
      if (x < 4 || x > w - 4) continue
      c.moveTo(x, mapTop)
      c.lineTo(x, mapBottom)
    }
    for (const lat of [-45, -30, 30, 60]) {
      const y = project(0, lat).y
      if (y < 6 || y > h - 6) continue
      c.moveTo(Math.max(8, mapLeft), y)
      c.lineTo(Math.min(w - 8, mapRight), y)
    }
    c.lineWidth = .65
    c.strokeStyle = day ? 'rgba(29, 99, 237, .12)' : 'rgba(91, 196, 255, .12)'
    c.stroke()

    // Equator tactical reference line
    const eqY = project(0, 0).y
    if (eqY > 8 && eqY < h - 8) {
      c.beginPath()
      c.setLineDash([4, 4])
      c.moveTo(Math.max(8, mapLeft), eqY)
      c.lineTo(Math.min(w - 8, mapRight), eqY)
      c.lineWidth = .85
      c.strokeStyle = day ? 'rgba(8, 145, 178, .28)' : 'rgba(56, 189, 248, .28)'
      c.stroke()
      c.setLineDash([])
    }

    // Precision crosshair ticks at key graticule intersections
    c.beginPath()
    for (const lon of [-90, 0, 90]) {
      for (const lat of [-30, 0, 30]) {
        const pt = project(lon, lat)
        if (pt.x < 12 || pt.x > w - 12 || pt.y < 12 || pt.y > h - 12) continue
        c.moveTo(pt.x - 3, pt.y); c.lineTo(pt.x + 3, pt.y)
        c.moveTo(pt.x, pt.y - 3); c.lineTo(pt.x, pt.y + 3)
      }
    }
    c.lineWidth = .8
    c.strokeStyle = day ? 'rgba(29, 99, 237, .24)' : 'rgba(91, 196, 255, .28)'
    c.stroke()

    // Minimalist coordinate edge ticks
    if (!props.decorative && w >= 320 && h >= 170) {
      c.font = '500 8.5px ui-monospace, SFMono-Regular, Menlo, monospace'
      c.fillStyle = day ? 'rgba(56, 86, 134, .48)' : 'rgba(148, 197, 255, .42)'
      c.textAlign = 'left'
      c.textBaseline = 'middle'
      for (const [lat, label] of [[30, '30°N'], [0, '0°'], [-30, '30°S']] as const) {
        const y = project(0, lat).y
        if (y > 38 && y < h - 24) c.fillText(label, 12, y)
      }
      c.textAlign = 'center'
      c.textBaseline = 'bottom'
      for (const [lon, label] of [[-120, '120°W'], [0, '0°'], [120, '120°E']] as const) {
        const x = project(lon, 0).x
        if (x > 145 && x < w - 26) c.fillText(label, x, h - 8)
      }
    }
    c.restore()
  } else {
    const disk = (radius: number, fill: CanvasGradient) => {
      c.beginPath(); c.arc(cx, cy, radius, 0, Math.PI * 2); c.fillStyle = fill; c.fill()
    }
    const glow = c.createRadialGradient(cx, cy, r * .88, cx, cy, r * 1.36)
    glow.addColorStop(0, day ? 'rgba(29, 99, 237, .34)' : 'rgba(56, 189, 248, .58)')
    glow.addColorStop(.35, day ? 'rgba(8, 145, 178, .15)' : 'rgba(37, 99, 235, .24)')
    glow.addColorStop(1, 'rgba(23, 94, 222, 0)')
    disk(r * 1.36, glow)
    const ocean = c.createRadialGradient(cx - r * .34, cy - r * .48, 0, cx, cy, r)
    const colors = day
      ? ['#ffffff', '#f0f8ff', '#cde2ff', '#b5d5fb', '#f2faff']
      : ['#16496b', '#0e254c', '#061026', '#0e3e6b', '#6ce7ff']
    const stops = [0, .5, .87, .97, 1]
    stops.forEach((stop, i) => ocean.addColorStop(stop, colors[i]))
    disk(r, ocean)
    c.strokeStyle = day ? 'rgba(29, 99, 237, .55)' : 'rgba(125, 227, 255, .78)'
    c.lineWidth = 1.25
    c.stroke()
    if (r > 96 && !props.decorative) {
      c.beginPath()
      for (let i = 0; i < 120; i++) {
        const dx = Math.cos(i * rad * 3), dy = Math.sin(i * rad * 3)
        const length = i % 5 === 0 ? 6 : 2.5
        c.moveTo(cx + dx * (r + 6), cy + dy * (r + 6))
        c.lineTo(cx + dx * (r + 6 + length), cy + dy * (r + 6 + length))
      }
      c.strokeStyle = day ? 'rgba(29, 99, 237, .32)' : 'rgba(125, 227, 255, .38)'
      c.lineWidth = .83
      c.stroke()
    }
    c.beginPath()
    const grid = (meridian: boolean, fixed: number) => {
      let started = false
      for (let v = -180; v <= 180; v += 3) {
        const p = meridian ? project(fixed, v / 2) : project(v, fixed)
        if (p.z < 0) started = false
        else { if (started) c.lineTo(p.x, p.y); else c.moveTo(p.x, p.y); started = true }
      }
    }
    for (let i = -180; i < 180; i += 15) grid(true, i)
    for (let i = -75; i <= 75; i += 15) grid(false, i)
    c.lineWidth = .65; c.strokeStyle = day ? 'rgba(29, 99, 237, .22)' : 'rgba(125, 211, 252, .20)'; c.stroke()
  }

  // Dot-matrix continents (batched into a single path in flat mode)
  const fill = c.createLinearGradient(w * .1, 0, w * .92, h * .6)
  fill.addColorStop(0, day ? '#0891b2' : '#22d3ee')
  fill.addColorStop(.38, day ? '#1d63ed' : '#67e8f9')
  fill.addColorStop(.72, day ? '#3b5bdb' : '#60a5fa')
  fill.addColorStop(1, day ? '#6346d9' : '#a78bfa')
  c.fillStyle = fill
  const size = flat.value ? Math.max(1.02, mapWidth / 375) : r / 102
  if (flat.value) {
    c.globalAlpha = day ? .74 : .78
    c.beginPath()
    for (const [lon, lat] of land) {
      const { x, y, z } = project(lon, lat)
      if (z <= 0 || y < 2 || y > h - 2 || x < 2 || x > w - 2) continue
      c.moveTo(x + size, y)
      c.arc(x, y, size, 0, Math.PI * 2)
    }
    c.fill()
  } else {
    for (const [lon, lat] of land) {
      const { x, y, z } = project(lon, lat)
      if (z <= 0 || y < 2 || y > h - 2 || x < 2 || x > w - 2) continue
      c.globalAlpha = day ? .52 + z * .46 : .34 + z * .64
      c.beginPath(); c.arc(x, y, size * (.54 + z * .46), 0, Math.PI * 2); c.fill()
    }
  }
  c.globalAlpha = 1

  // Static geodesic mesh + pin halos + range rings
  if (!props.decorative && pins.value.length) {
    const activePins = pins.value
    if (flat.value && !linked.value && activePins.length > 1) {
      const hub = activePins[0]
      c.save()
      c.lineWidth = 1
      c.setLineDash([3, 4])
      for (let i = 1; i < activePins.length; i++) {
        const target = activePins[i]
        const mx = (hub.x + target.x) / 2
        const dist = Math.hypot(target.x - hub.x, target.y - hub.y)
        const lift = Math.min(42, Math.max(12, dist * .22))
        const my = Math.min(hub.y, target.y) - lift
        const grad = c.createLinearGradient(hub.x, hub.y, target.x, target.y)
        grad.addColorStop(0, day ? 'rgba(8, 145, 178, .36)' : 'rgba(46, 230, 184, .42)')
        grad.addColorStop(.5, day ? 'rgba(29, 99, 237, .28)' : 'rgba(91, 196, 255, .36)')
        grad.addColorStop(1, day ? 'rgba(99, 102, 241, .34)' : 'rgba(167, 139, 250, .40)')
        c.strokeStyle = grad
        c.beginPath()
        c.moveTo(hub.x, hub.y)
        c.quadraticCurveTo(mx, Math.max(10, my), target.x, target.y)
        c.stroke()
      }
      c.setLineDash([])
      c.restore()
    }

    for (const p of activePins) {
      const tone = p.state === 'off'
        ? (day ? [213, 36, 79] : [255, 128, 120])
        : p.state === 'mixed'
          ? (day ? [180, 90, 0] : [255, 196, 102])
          : (day ? [5, 150, 105] : [46, 230, 184])
      const radius = flat.value ? Math.min(26, 14 + Math.sqrt(p.count) * 2.5) : 18
      const aura = c.createRadialGradient(p.x, p.y, 1, p.x, p.y, radius)
      aura.addColorStop(0, `rgba(${tone[0]}, ${tone[1]}, ${tone[2]}, ${day ? .26 : .34})`)
      aura.addColorStop(1, `rgba(${tone[0]}, ${tone[1]}, ${tone[2]}, 0)`)
      c.fillStyle = aura
      c.beginPath()
      c.arc(p.x, p.y, radius, 0, Math.PI * 2)
      c.fill()

      if (flat.value) {
        c.beginPath()
        c.arc(p.x, p.y, Math.min(16, 9 + Math.sqrt(p.count) * 1.4), 0, Math.PI * 2)
        c.strokeStyle = `rgba(${tone[0]}, ${tone[1]}, ${tone[2]}, ${day ? .28 : .35})`
        c.lineWidth = .85
        c.stroke()
      }
    }
  }

  if (!props.decorative && w >= 220 && h >= 140) {
    drawBrackets(c, w, h, day)
  }

  if (!flat.value && !linked.value) {
    for (const [tilt, offset] of [[-.42, .13], [.36, -.08]]) {
      c.beginPath()
      let visible = false
      for (let i = 0; i <= 360; i++) {
        const a = Math.cos(i * rad) * 1.28, b = Math.sin(i * rad) * .33 + offset
        if (i > 180 && a * a + b * b < 1) { visible = false; continue }
        const x = cx + r * (a * Math.cos(tilt) - b * Math.sin(tilt)), y = cy + r * (a * Math.sin(tilt) + b * Math.cos(tilt))
        if (visible) c.lineTo(x, y); else c.moveTo(x, y)
        visible = true
      }
      c.lineWidth = .95
      c.strokeStyle = day ? 'rgba(29, 99, 237, .40)' : tilt < 0 ? 'rgba(103, 232, 249, .58)' : 'rgba(96, 165, 250, .48)'
      c.stroke()
    }
  }
}

function draw(phase = animPhase) {
  const c = surface.value?.getContext('2d')
  const { w, h, r, cx, cy, project } = projection.value
  if (!c || !w || !h) return
  const scale = Math.min(2, window.devicePixelRatio || 1, Math.sqrt(1600000 / (w * h)))
  const bw = Math.round(w * scale)
  const bh = Math.round(h * scale)
  if (c.canvas.width !== bw) c.canvas.width = bw
  if (c.canvas.height !== bh) c.canvas.height = bh
  const day = sunlit.value

  if (!baseCanvas || baseScale !== scale) {
    renderStaticBase(w, h, scale, day)
    baseScale = scale
  }

  c.setTransform(scale, 0, 0, scale, 0, 0)
  c.clearRect(0, 0, w, h)

  // Ambient drifting starfield particles inside the tactical viewport
  const starCount = props.expanded ? 58 : 34
  for (let i = 1; i <= starCount; i++) {
    const sx = ((i * .618034 + phase * (.004 + (i % 3) * .002)) % 1) * w
    const sy = ((i * .381966 + Math.sin(i * 4.1 + phase * .35) * .018 + 1) % 1) * h
    const twinkle = .35 + .65 * (0.5 + 0.5 * Math.sin(i * 3.7 + phase * 1.9))
    const sr = i % 6 === 0 ? 1.55 : .85
    c.fillStyle = i % 3 === 0
      ? (day ? `rgba(8, 145, 178, ${(twinkle * .32).toFixed(3)})` : `rgba(46, 230, 184, ${(twinkle * .65).toFixed(3)})`)
      : i % 3 === 1
        ? (day ? `rgba(29, 99, 237, ${(twinkle * .28).toFixed(3)})` : `rgba(103, 232, 249, ${(twinkle * .68).toFixed(3)})`)
        : (day ? `rgba(99, 102, 241, ${(twinkle * .24).toFixed(3)})` : `rgba(167, 139, 250, ${(twinkle * .56).toFixed(3)})`)
    c.beginPath(); c.arc(sx, sy, sr, 0, Math.PI * 2); c.fill()
    if (i % 6 === 0) {
      c.fillStyle = day ? `rgba(29, 99, 237, ${(twinkle * .08).toFixed(3)})` : `rgba(103, 232, 249, ${(twinkle * .18).toFixed(3)})`
      c.beginPath(); c.arc(sx, sy, 4.5, 0, Math.PI * 2); c.fill()
    }
  }

  // Blit cached static map/globe, 2,687 land dots, halos, brackets & orbit rings
  if (baseCanvas) {
    c.drawImage(baseCanvas, 0, 0, w, h)
  }

  if (flat.value) {
    // Sweeping holographic radar scan veil across 2D map
    if (!props.decorative) {
      const mapTop = Math.max(8, project(0, 78).y)
      const mapBottom = Math.min(h - 8, project(0, -56).y)
      const scanX = ((phase * .11) % 1.25 - 0.125) * w
      const scan = c.createLinearGradient(scanX - 42, 0, scanX + 42, 0)
      scan.addColorStop(0, 'rgba(56, 189, 248, 0)')
      scan.addColorStop(.5, day ? 'rgba(29, 99, 237, .055)' : 'rgba(56, 189, 248, .085)')
      scan.addColorStop(1, 'rgba(56, 189, 248, 0)')
      c.fillStyle = scan
      c.fillRect(Math.max(0, scanX - 42), mapTop, 84, Math.max(0, mapBottom - mapTop))
    }

    // Animated telemetry sparks flowing along geodesic arcs
    if (!props.decorative && !linked.value && pins.value.length > 1) {
      const activePins = pins.value
      const hub = activePins[0]
      for (let i = 1; i < activePins.length; i++) {
        const target = activePins[i]
        const mx = (hub.x + target.x) / 2
        const dist = Math.hypot(target.x - hub.x, target.y - hub.y)
        const lift = Math.min(42, Math.max(12, dist * .22))
        const qy = Math.max(10, Math.min(hub.y, target.y) - lift)
        const u = (phase * .28 + i * .23) % 1
        const inv = 1 - u
        const px = inv * inv * hub.x + 2 * inv * u * mx + u * u * target.x
        const py = inv * inv * hub.y + 2 * inv * u * qy + u * u * target.y
        const glow = c.createRadialGradient(px, py, .4, px, py, 6.5)
        glow.addColorStop(0, day ? 'rgba(29, 99, 237, .65)' : 'rgba(103, 232, 249, .95)')
        glow.addColorStop(1, 'rgba(103, 232, 249, 0)')
        c.fillStyle = glow
        c.beginPath(); c.arc(px, py, 6.5, 0, Math.PI * 2); c.fill()
        c.fillStyle = day ? '#1d63ed' : '#e0faff'
        c.beginPath(); c.arc(px, py, 1.85, 0, Math.PI * 2); c.fill()
      }
    }
    return
  }

  if (linked.value) return
  // Live orbiting telemetry satellites along front arcs
  for (const [tilt, offset, satAngle] of [[-.42, .13, 42], [.36, -.08, 136]]) {
    const liveAngle = (satAngle + phase * (tilt < 0 ? 18 : -14)) % 360
    const normAngle = ((liveAngle % 360) + 360) % 360
    const sa = Math.cos(normAngle * rad) * 1.28, sb = Math.sin(normAngle * rad) * .33 + offset
    if (!(normAngle > 180 && sa * sa + sb * sb < 1)) {
      const sx = cx + r * (sa * Math.cos(tilt) - sb * Math.sin(tilt))
      const sy = cy + r * (sa * Math.sin(tilt) + sb * Math.cos(tilt))
      if (sx > 6 && sx < w - 6 && sy > 6 && sy < h - 6) {
        const sg = c.createRadialGradient(sx, sy, .4, sx, sy, 8)
        sg.addColorStop(0, day ? 'rgba(29, 99, 237, .55)' : 'rgba(103, 232, 249, .92)')
        sg.addColorStop(1, 'rgba(103, 232, 249, 0)')
        c.fillStyle = sg
        c.beginPath(); c.arc(sx, sy, 8, 0, Math.PI * 2); c.fill()
        c.beginPath(); c.arc(sx, sy, 2.3, 0, Math.PI * 2)
        c.fillStyle = day ? '#1d63ed' : '#e0faff'
        c.fill()
      }
    }
  }
}
let observer:ResizeObserver, io:IntersectionObserver|undefined, paint=0, loopRaf=0, lastTick=0, inView=true
const motionActive=useMotionActive()
function shouldAnimate() {
  return inView && (motionActive.value || props.wall) && !document.hidden && !reduceMotion.matches && appearance.motion !== 'static' && !props.decorative
}
function tickLoop(now:number) {
  const fps = appearance.motion === 'vivid' ? 30 : 20
  const delta = now - lastTick
  if (delta >= 1000 / fps - 1) {
    lastTick = now
    animPhase += Math.min(delta, 100) * 0.001
    draw(animPhase)
  }
  loopRaf = requestAnimationFrame(tickLoop)
}
function syncLoop() {
  cancelAnimationFrame(loopRaf)
  if (!shouldAnimate()) return
  lastTick = performance.now()
  loopRaf = requestAnimationFrame(tickLoop)
}
watch(motionActive,syncLoop)
watch([projection, flat, linked, sunlit, pins, () => props.decorative, () => appearance.motion], () => {
  // Redraw geography on data or view changes, never on a particle-only frame.
  baseScale = 0
  if (!paint) paint=requestAnimationFrame(()=>{paint=0;draw();syncLoop()})
})
onMounted(()=>{
  observer=new ResizeObserver(([entry])=>{
    width.value=entry.contentRect.width
    height.value=entry.contentRect.height
  })
  observer.observe(frame.value!)
  io = new IntersectionObserver(([entry]) => { inView = entry.isIntersecting; syncLoop() })
  io.observe(frame.value!)
  document.addEventListener('visibilitychange', syncLoop)
  reduceMotion.addEventListener('change', syncLoop)
})
onBeforeUnmount(()=>{
  observer?.disconnect(); io?.disconnect()
  cancelAnimationFrame(paint); cancelAnimationFrame(loopRaf)
  document.removeEventListener('visibilitychange', syncLoop)
  reduceMotion.removeEventListener('change', syncLoop)
})
</script>

<style scoped>
.earth { position:relative; isolation:isolate; overflow:hidden; min-width:0; }
.earth::before { content:''; position:absolute; inset:0; background:radial-gradient(rgba(91,196,255,.32) .65px,transparent 1.1px) 4px 0/64px 52px,radial-gradient(rgba(167,139,250,.22) .7px,transparent 1.2px) 16px 20px/48px 66px; mask-image:linear-gradient(90deg, transparent,#000 18%,#000 84%,transparent); pointer-events:none; }
canvas { position:absolute; width:100%; height:100%; inset:0; }
canvas[tabindex],.earth[aria-hidden] canvas { mask-image:linear-gradient(to right,transparent,#000 8%,#000 94%,transparent); }
canvas[tabindex] { touch-action:pan-y; cursor:grab; }
.dragging canvas { cursor:grabbing; }

/* Minimal sci-fi HUD telemetry chrome */
.hud-top,.hud-coords {
  position:absolute; z-index:2; pointer-events:none; display:flex; align-items:center; gap:6px;
  font-family:ui-monospace, "SFMono-Regular", Menlo, Consolas, monospace; font-variant-numeric:tabular-nums;
}
.hud-top {
  top:10px; left:12px; padding:4px 9px; border-radius:999px; font-size:.69rem; line-height:1.25;
  color:#d7ebff; background:rgba(8, 18, 38, .66); border:1px solid rgba(110, 198, 255, .24);
  backdrop-filter:blur(10px); -webkit-backdrop-filter:blur(10px);
}
.hud-dot {
  width:6px; height:6px; border-radius:50%; background:#2ee6b8; flex:none;
  box-shadow:0 0 8px rgba(46, 230, 184, .85);
}
.hud-dot.idle { background:#7b93b8; box-shadow:none; }
.hud-mode { font-weight:700; letter-spacing:.06em; color:#67e8f9; }
.hud-sep { width:1px; height:10px; background:rgba(148, 197, 255, .28); }
.hud-stat { display:inline-flex; align-items:center; gap:3px; color:#c8dff8; font-weight:550; }
.hud-stat.ok { color:#46f3c4; }
.hud-stat.warn { color:#ffc466; }
.hud-coords {
  bottom:9px; left:12px; font-size:.64rem; letter-spacing:.06em; color:rgba(164, 210, 255, .58);
  padding:2px 6px; border-radius:5px; background:rgba(6, 14, 30, .42);
}

.earth .pin { --tone:#2ee6b8; display:grid; place-items:center; position:absolute; height:24px; width:24px; margin:-12px; border-radius:50%; cursor:pointer; }
.earth .off { --tone:#ff8078; }
.earth .mixed { --tone:#ffc466; }
.earth .pin::after {
  content:''; width:9px; height:9px; border:1.5px solid #fff; background:var(--tone); border-radius:50%;
  box-shadow:0 0 0 4px color-mix(in srgb,var(--tone) 26%,transparent),0 0 16px var(--tone);
  transition:transform var(--ui-duration) var(--ui-ease);
}
.earth .pin.on:not(.dual)::before {
  content:''; position:absolute; width:10px; height:10px; border-radius:50%;
  border:1.25px solid var(--tone); opacity:0; pointer-events:none;
  animation:pin-sonar 2.9s cubic-bezier(.15,.7,.25,1) infinite;
}
@keyframes pin-sonar {
  0% { transform:scale(1); opacity:.78; }
  70%, 100% { transform:scale(2.85); opacity:0; }
}
:root[data-motion=static] .earth .pin.on:not(.dual)::before { display:none; }
@media(prefers-reduced-motion:reduce) { .earth .pin.on:not(.dual)::before { display:none; } }
.pin:is(:hover,:focus-visible,[aria-pressed=true]) { z-index:3; }
.pin:is(:hover,:focus-visible,[aria-pressed=true])::after { transform:scale(1.22); }
.pin:is(:focus-visible,[aria-pressed=true]) { outline:1.5px solid #67e8f9; outline-offset:1px; }
.pin span {
  position:absolute; display:flex; align-items:center; gap:4px; padding:1.5px 6px;
  font:600 10.5px/1.45 ui-monospace, "SFMono-Regular", Menlo, var(--ui-font);
  letter-spacing:.02em; white-space:nowrap;
  color:#e8f4ff; background:rgba(7, 20, 44, .82); border:1px solid rgba(110, 198, 255, .36);
  border-radius:6px; backdrop-filter:blur(8px); -webkit-backdrop-filter:blur(8px);
  box-shadow:0 2px 10px rgba(0, 8, 24, .32);
}
.pin .east { left:calc(100% - 2px); }
.pin .west { right:calc(100% - 2px); }
.pin .north { bottom:calc(100% - 1px); left:50%; transform:translateX(-50%); }
.pin .south { top:calc(100% - 1px); left:50%; transform:translateX(-50%); }
.pin b { color:var(--tone); font-weight:700; }
.earth:has(.connections) .pin:not(.destination) { --tone:#45f7c8; }
.earth:has(.connections) .pin.off:not(.destination) { --tone:#ff8078 }
.earth .pin.destination,.earth .pin.dual { --tone:#ffca70; }
.earth .pin.destination::after { border-radius:2px; width:9px; height:9px; transform:rotate(45deg); border-color:#fff1cd; }
.earth .pin.dual::before { content:''; position:absolute; width:17px; height:17px; border:1px solid #ffca70; transform:rotate(45deg); border-radius:4px; animation:none; opacity:1; }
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
.map-index {
  position:absolute; z-index:4; inset:auto auto 10px 50%; transform:translateX(-50%);
  width:max-content; max-width:92%; display:flex; align-items:center; gap:7px; color:#eaf4ff;
  background:rgba(7, 19, 42, .88); font-size:.76rem; line-height:1.4; padding:6px 10px;
  border:1px solid rgba(110, 198, 255, .36); border-radius:9px;
  backdrop-filter:blur(12px); -webkit-backdrop-filter:blur(12px);
  box-shadow:0 6px 22px rgba(2, 10, 28, .42); pointer-events:none;
}
.map-index b { color:#67e8f9; font-family:ui-monospace, monospace; }
.map-index small { color:#8fb2d9; font-family:ui-monospace, monospace; font-size:.68rem; margin-inline-start:2px; }
.map-index.top { bottom:auto; top:10px; }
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

.map-tools { position:absolute; top:10px; right:12px; z-index:3; display:flex; align-items:center; gap:5px; }
.map-tools .tool-btn {
  display:grid; place-items:center; width:30px; height:30px; color:#cfe6ff; border-radius:8px;
  background:rgba(10, 24, 52, .74); border:1px solid rgba(110, 198, 255, .28);
  backdrop-filter:blur(10px); -webkit-backdrop-filter:blur(10px);
  transition:border-color var(--ui-duration), color var(--ui-duration), background-color var(--ui-duration);
}
.map-tools .tool-btn:hover { color:#fff; border-color:#67e8f9; background:rgba(16, 40, 82, .88); }
.mode-toggle {
  display:inline-flex; align-items:center; gap:2px; padding:2px; border-radius:9px;
  background:rgba(10, 24, 52, .74); border:1px solid rgba(110, 198, 255, .28);
  backdrop-filter:blur(10px); -webkit-backdrop-filter:blur(10px);
}
.mode-toggle button {
  display:inline-flex; align-items:center; gap:3px; height:24px; padding:0 7px; border-radius:6px;
  font:600 10.5px/1 ui-monospace, "SFMono-Regular", Menlo, monospace; letter-spacing:.03em;
  color:#9dc0e6; transition:background-color var(--ui-duration), color var(--ui-duration);
}
.mode-toggle button:hover { color:#fff; }
.mode-toggle button[aria-pressed=true] {
  background:rgba(91, 196, 255, .22); color:#7ce8ff;
  box-shadow:inset 0 0 0 1px rgba(103, 232, 249, .45);
}

:root[data-surface=light] .earth::before {
  background:radial-gradient(rgba(29,99,237,.16) .65px,transparent 1.1px) 4px 0/64px 52px,radial-gradient(rgba(8,145,178,.12) .7px,transparent 1.2px) 16px 20px/48px 66px;
}
:root[data-surface=light] .hud-top {
  color:#15315b; background:rgba(255, 255, 255, .82); border-color:rgba(29, 99, 237, .20);
  box-shadow:0 2px 10px rgba(15, 42, 92, .06);
}
:root[data-surface=light] .hud-dot { background:#059669; box-shadow:0 0 8px rgba(5, 150, 105, .55); }
:root[data-surface=light] .hud-mode { color:#1d63ed; }
:root[data-surface=light] .hud-sep { background:rgba(29, 99, 237, .20); }
:root[data-surface=light] .hud-stat { color:#365078; }
:root[data-surface=light] .hud-stat.ok { color:#047857; }
:root[data-surface=light] .hud-stat.warn { color:#b45309; }
:root[data-surface=light] .hud-coords { color:rgba(36, 68, 118, .62); background:rgba(255, 255, 255, .64); }
:root[data-surface=light] .earth .pin:not(.destination) { --tone:#059669; }
:root[data-surface=light] .earth .pin.off:not(.destination) { --tone:#d5244f; }
:root[data-surface=light] .earth .pin:is(.mixed,.destination,.dual) { --tone:#b45309; }
:root[data-surface=light] .pin span {
  color:#0f284d; background:rgba(255, 255, 255, .90); border-color:rgba(29, 99, 237, .28);
  box-shadow:0 2px 10px rgba(18, 52, 112, .10);
}
:root[data-surface=light] .map-index {
  color:#0f284d; background:rgba(255, 255, 255, .94); border-color:rgba(29, 99, 237, .26);
  box-shadow:0 6px 20px rgba(15, 42, 92, .12);
}
:root[data-surface=light] .map-index b { color:#1d63ed; }
:root[data-surface=light] .map-index small { color:#546c91; }
:root[data-surface=light] .map-tools .tool-btn,
:root[data-surface=light] .mode-toggle {
  color:#1c3d72; background:rgba(255, 255, 255, .86); border-color:rgba(29, 99, 237, .22);
  box-shadow:0 2px 8px rgba(15, 42, 92, .07);
}
:root[data-surface=light] .map-tools .tool-btn:hover { color:#1d63ed; border-color:#1d63ed; background:#fff; }
:root[data-surface=light] .mode-toggle button { color:#526a8f; }
:root[data-surface=light] .mode-toggle button:hover { color:#0f284d; }
:root[data-surface=light] .mode-toggle button[aria-pressed=true] {
  background:rgba(29, 99, 237, .12); color:#1d63ed;
  box-shadow:inset 0 0 0 1px rgba(29, 99, 237, .32);
}
:root[data-surface=light] .pin:is(:focus-visible,[aria-pressed=true]) { outline-color:#1d63ed; }
:root[data-surface=light] .earth .pin.dual::after { background:#009485; }
:root[data-surface=light] .earth .pin.dual::before { border-color:#b75800; }
:root[data-surface=light] .connections g { --beam:#5855c8; }
:root[data-surface=light] .connections .active { --beam:#00815f; }
:root[data-surface=light] .connections :is(.checked,.pending) { --beam:#205ada; }
:root[data-surface=light] .connections .failed { --beam:#ce2254; }
:root[data-surface=light] .connections :is(.offline,.stale) { --beam:#536f9c; }
:root[data-surface=light] .connections :is(.shade,line) { stroke:#f8fcff; }
:root[data-surface=light] .connections g:has(.hit:hover) .beam { stroke:#0a2258; }
@media(max-width:600px) {
  .map-tools { top:6px; right:6px; }
  .hud-top { top:6px; left:6px; padding:3px 7px; font-size:.64rem; }
  .hud-coords { display:none; }
  .map-tools .tool-btn { width:32px; height:32px; }
}
</style>
