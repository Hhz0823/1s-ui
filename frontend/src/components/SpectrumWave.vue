<template>
  <canvas ref="canvas" class="spectrum-wave" :class="{sculpture:ring}" aria-hidden="true" />
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { appearance, isNight, resolveTheme, useMotionActive } from '@/plugins/themes'

const props = defineProps<{ ring?: boolean }>()
const system = window.matchMedia('(prefers-color-scheme: dark)')

const canvas = ref<HTMLCanvasElement>()
const motionActive = useMotionActive()
const reduce = window.matchMedia('(prefers-reduced-motion: reduce)')
const small = window.matchMedia('(max-width: 640px)')
const economical = (navigator as Navigator & {connection?: {saveData?: boolean}}).connection?.saveData || navigator.hardwareConcurrency <= 2
let frame = 0, last = 0, time = 0, visible = false
let size: ResizeObserver, viewport: IntersectionObserver
let draw: (t: number) => void

function resize() {
  const el = canvas.value
  const ctx = el?.getContext('2d')
  if (!ctx || !el) return
  const w = el.clientWidth, h = el.clientHeight
  if (!w || !h) return
  const scale = Math.min(devicePixelRatio, 2, Math.sqrt(960000 / (w * h)))
  el.width = Math.round(w * scale)
  el.height = Math.round(h * scale)
  ctx.setTransform(scale, 0, 0, scale, 0, 0)
  ctx.lineCap = 'round'
  const night = isNight(resolveTheme())
  const gradient = ctx.createLinearGradient(props.ring ? w*.19 : 0, h*.12, props.ring ? w*.81 : w, h*.71)
  const colors = night
    ? ['#61ffe2','#4ff2fa','#65beff','#7f92ff','#bf8fff','#ff92cc']
    : ['#0086c1','#00b3bc','#1478ff','#3e54f5','#8641f4','#d439a5']
  colors.forEach((color,i) => gradient.addColorStop(i / (colors.length-1), color))
  const vivid = appearance.motion === 'vivid'
  const rows = vivid ? 32 : small.matches || economical ? 14 : 24
  const gap = vivid ? 3.65 : 4.75
  const spacing = [.1, gap]
  const { sin, cos, PI } = Math

  // Project a twisted ring from a fixed number of cross-sections. Cache the
  // section axes on resize; only the roll and lighting vary between frames.
  const segments = small.matches ? 80 : 144
  const axes = props.ring ? Array.from({length:segments}, (_,j) => {
    const u = 2*PI*j/segments
    return {x:cos(u),y:sin(u),u}
  }) : []
  const radius = Math.min(h,w) * .336
  const count = vivid ? 52 : small.matches || economical ? 22 : 38
  const dense = [.18, small.matches ? 2 : 3.6]
  const solid:number[] = []
  const ringFrame = (t:number) => {
    const tilt = .38 + .18 * sin(t*.53)
    const plane = cos(tilt), depth = sin(tilt)
    const spin = t*.31
    ctx.globalCompositeOperation = night ? 'lighter' : 'source-over'
    for (let i=0; i<count; i++) {
      const lane = i/(count-1)
      const a = (lane-.5)*4.8
      ctx.beginPath()
      for (const {x,y,u} of axes) {
        const roll = 3*u + spin
        const phi = 2*u + a - t*.48
        const r = radius*(.95 + .10*sin(roll) + .245*cos(phi) + .072*sin(2*phi+u))
        const z = radius*(.25*sin(phi) + .26*cos(roll) + .08*sin(u-t*.4))
        const perspective = 1 + z/radius*.135
        ctx.lineTo(w*.5 + perspective*(x*r + y*z*.18), h*.5 + perspective*(y*r*plane - z*depth))
      }
      ctx.closePath()
      const trace = i%7===0 || i===count-1
      ctx.lineWidth = trace ? .88 : Math.min(2.1,Math.max(1,radius/74))
      ctx.setLineDash(trace ? solid : dense)
      ctx.lineDashOffset = -t*12 - a*5
      ctx.globalAlpha = (night ? .88 : .72) * (trace ? .77 : .57+.4*cos(a*.63) ** 2)
      ctx.stroke()
    }
    ctx.setLineDash(solid)
    ctx.globalCompositeOperation = 'source-over'
  }

  draw = t => {
    ctx.clearRect(0, 0, w, h)
    ctx.strokeStyle = gradient
    ctx.fillStyle = gradient
    const wave = sin(t * .57)
    const drift = cos(t * .38)
    // Two ribbons cross at different depths. Each row uses one dotted stroke
    // so a frame never needs to allocate or track thousands of particles.
    if (props.ring) ringFrame(t)
    else for (let layer = 0; layer < 2; layer++) {
      const side = layer ? -1 : 1
      const count = layer ? Math.ceil(rows * .68) : rows
      for (let i = 0; i < count; i++) {
        const z = i / (count - 1)
        const phase = z * 1.6 + layer * 2.5
        const tilt = .38 + .1 * wave - z * .24
        const y = .54 + side * (.04 + .18 * (z - .5))
        const bend = .57 + .045 * drift + (z - .5) * .12
        const cross = .53 + .08 * sin(t + phase) + .10 * (z - .5)
        ctx.beginPath()
        ctx.moveTo(-5, h * (.53 + .15 * sin(phase + t)))
        ctx.bezierCurveTo(w * .17, h * (y + side * (.5 - z * .62)),
          w * (bend - .19), h * (cross - side * tilt * 1.6), w * bend, h * cross)
        ctx.bezierCurveTo(w * (bend + .16), h * (cross + side * tilt * 1.35),
          w * (.78 + .11 * z), h * (y - side * (.47 + .11 * sin(phase + t))), w + 6, h * (y - side * (.08 + .18 * cos(phase + t * .56))))
        const edge = i === 0 || i === count - 1
        ctx.globalAlpha = (layer ? .59 : .91) * (.48 + .52 * cos(PI * (z - .36)) ** 2)
        ctx.lineWidth = edge ? 2.15 : 1.04 + 1.26 * (1 - z)
        ctx.lineDashOffset = -t * (15 + 6 * z) - z * 22
        ctx.setLineDash(spacing)
        ctx.stroke()
        if (edge || i % 6 === 0) {
          ctx.setLineDash(solid)
          ctx.lineWidth = edge ? .9 : .55
          ctx.globalAlpha = edge ? .5 : .18
          ctx.stroke()
        }
      }
    }
    // Multi-tier glowing sci-fi particle stream + data-packet comets
    ctx.globalCompositeOperation = night ? 'lighter' : 'source-over'
    const sparkCount = vivid ? 195 : small.matches || economical ? 72 : 128
    const comets: number[] = []
    for (let i = 1; i <= sparkCount; i++) {
      const speed = .008 + .0045 * (i % 5)
      const x = (i * .618034 + t * speed) % 1
      const y = .5 + .38 * sin(i * 13.73 + t * .21) + .068 * cos(x * 11 + t * 1.1)
      const px = w * x
      const py = h * y
      const twinkle = .34 + .44 * (0.5 + 0.5 * sin(i * 2.3 + t * 2.1))
      const r = .7 + .55 * (i % 3)
      ctx.globalAlpha = night ? twinkle : twinkle * .78
      if (r < 1.35) {
        ctx.fillRect(px - r, py - r, r * 2, r * 2)
      } else {
        ctx.beginPath()
        ctx.arc(px, py, r, 0, PI * 2)
        ctx.fill()
      }

      // Luminous energy orb with soft radial bloom
      if (i % 7 === 0) {
        ctx.globalAlpha = (night ? .88 : .65) * twinkle
        ctx.beginPath()
        ctx.arc(px, py, 2.35, 0, PI * 2)
        ctx.fill()
        ctx.globalAlpha = (night ? .24 : .16) * twinkle
        ctx.beginPath()
        ctx.arc(px, py, 7.2, 0, PI * 2)
        ctx.fill()
      }

      if (!props.ring && i % 11 === 0) {
        const tailLen = 16 + (i % 4) * 5
        const prevX = px - tailLen
        const prevY = h * (.5 + .38 * sin(i * 13.73 + (t - .12) * .21) + .068 * cos(((x - tailLen / Math.max(w, 1)) * 11) + t * 1.1))
        comets.push(prevX, prevY, px, py, twinkle)
      }
    }
    if (comets.length) {
      ctx.setLineDash(solid)
      ctx.lineWidth = 1.6
      const cometScale = night ? .62 : .44
      for (let k = 0; k < comets.length; k += 5) {
        ctx.globalAlpha = cometScale * comets[k + 4]
        ctx.beginPath()
        ctx.moveTo(comets[k], comets[k + 1])
        ctx.lineTo(comets[k + 2], comets[k + 3])
        ctx.stroke()
      }
    }
    ctx.globalCompositeOperation = 'source-over'
  }
  draw(time)
  schedule()
}

function tick(now: number) {
  const fps = appearance.motion === 'vivid' ? 30 : small.matches ? 15 : 20
  if (now - last >= 1000 / fps - 1) {
    time += Math.min(100, now - last) * .00062
    last = now
    draw(time)
  }
  frame = requestAnimationFrame(tick)
}
function schedule() {
  cancelAnimationFrame(frame)
  if (!visible || !motionActive.value || document.hidden || reduce.matches || appearance.motion === 'static' ||
    (economical && appearance.motion === 'auto') || !draw) return
  last = performance.now()
  frame = requestAnimationFrame(tick)
}
onMounted(() => {
  const el = canvas.value!
  size = new ResizeObserver(resize)
  size.observe(el)
  viewport = new IntersectionObserver(([entry]) => { visible = entry.isIntersecting; schedule() })
  viewport.observe(el)
  document.addEventListener('visibilitychange', schedule)
  reduce.addEventListener('change', schedule)
  small.addEventListener('change', resize)
  system.addEventListener('change', resize)
})
watch(motionActive, schedule)
watch(() => [appearance.motion,resolveTheme()], resize, {flush:'post'})
onBeforeUnmount(() => {
  cancelAnimationFrame(frame)
  size.disconnect()
  viewport.disconnect()
  document.removeEventListener('visibilitychange', schedule)
  reduce.removeEventListener('change', schedule)
  small.removeEventListener('change', resize)
  system.removeEventListener('change', resize)
})
</script>

<style scoped>
.spectrum-wave {
  display:block; width:100%; height:100%; pointer-events:none;
  background:radial-gradient(ellipse at 37% 45%,#00daff23,transparent 40%),
    radial-gradient(ellipse at 76% 58%,#6435ed36,transparent 46%);
}
.sculpture { background:none; }
</style>
