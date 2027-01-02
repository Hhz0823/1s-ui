<template>
  <canvas ref="canvas" class="scifi-field" aria-hidden="true" />
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { appearance, isNight, resolveTheme, useMotionActive } from '@/plugins/themes'

type Particle = {
  x: number
  y: number
  vx: number
  vy: number
  r: number
  phase: number
  speed: number
  colorIdx: number
  glow: boolean
}

const canvas = ref<HTMLCanvasElement>()
const motionActive = useMotionActive()
const reduce = window.matchMedia('(prefers-reduced-motion: reduce)')
const small = window.matchMedia('(max-width: 720px)')
const system = window.matchMedia('(prefers-color-scheme: dark)')
const economical =
  (navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData ||
  (navigator.hardwareConcurrency || 4) <= 2

let raf = 0
let last = 0
let w = 0
let h = 0
let rectLeft = 0
let rectTop = 0
let particles: Particle[] = []
let pointer = { x: -9999, y: -9999, active: false }
let observer: ResizeObserver | undefined
let cachedNight: boolean | undefined
let cachedPalette: [number, number, number][] = []
let cachedRGB: string[] = []
let haloSprites: HTMLCanvasElement[] = []

const NIGHT_PALETTE: [number, number, number][] = [
  [91, 196, 255],  // aerospace cyan-blue
  [34, 211, 238],  // holographic cyan
  [46, 230, 184],  // bio-mint
  [167, 139, 250], // prism violet
]
const DAY_PALETTE: [number, number, number][] = [
  [29, 99, 237],   // precision cobalt
  [8, 145, 178],   // ocean cyan
  [5, 150, 105],   // emerald telemetry
  [99, 102, 241],  // indigo prism
]

function ensureThemeCache() {
  const night = isNight(resolveTheme())
  if (cachedNight === night && haloSprites.length === 4) return night
  cachedNight = night
  cachedPalette = night ? NIGHT_PALETTE : DAY_PALETTE
  cachedRGB = cachedPalette.map(c => `rgb(${c[0]},${c[1]},${c[2]})`)
  haloSprites = cachedPalette.map(c => {
    const size = 32
    const half = size / 2
    const sprite = document.createElement('canvas')
    sprite.width = size
    sprite.height = size
    const sctx = sprite.getContext('2d')
    if (sctx) {
      const grad = sctx.createRadialGradient(half, half, 0.5, half, half, half)
      grad.addColorStop(0, `rgba(${c[0]}, ${c[1]}, ${c[2]}, 1)`)
      grad.addColorStop(1, `rgba(${c[0]}, ${c[1]}, ${c[2]}, 0)`)
      sctx.fillStyle = grad
      sctx.fillRect(0, 0, size, size)
    }
    return sprite
  })
  return night
}

function seeded(n: number) {
  const x = Math.sin(n * 12.9898 + 78.233) * 43758.5453
  return x - Math.floor(x)
}

function initParticles() {
  const vivid = appearance.motion === 'vivid'
  const count = vivid ? (small.matches ? 42 : 76) : small.matches || economical ? 28 : 54
  particles = Array.from({ length: count }, (_, i) => {
    const angle = seeded(i * 3 + 1) * Math.PI * 2
    const spd = (vivid ? 16 : 11) * (0.45 + seeded(i * 3 + 2) * 0.9)
    return {
      x: seeded(i * 5 + 1) * Math.max(w, 1),
      y: seeded(i * 5 + 2) * Math.max(h, 1),
      vx: Math.cos(angle) * spd,
      vy: Math.sin(angle) * spd,
      r: 0.95 + seeded(i * 7 + 3) * 1.45,
      phase: seeded(i * 11 + 4) * Math.PI * 2,
      speed: 0.9 + seeded(i * 13 + 5) * 1.4,
      colorIdx: i % 4,
      glow: i % 5 === 0,
    }
  })
}

function drawFrame(dtSec: number, nowSec: number) {
  const el = canvas.value
  const ctx = el?.getContext('2d')
  if (!ctx || !el || !w || !h) return

  const night = ensureThemeCache()
  ctx.clearRect(0, 0, w, h)

  // Update positions
  if (dtSec > 0) {
    for (const p of particles) {
      p.x += p.vx * dtSec
      p.y += p.vy * dtSec
      if (p.x < -20) p.x = w + 20
      else if (p.x > w + 20) p.x = -20
      if (p.y < -20) p.y = h + 20
      else if (p.y > h + 20) p.y = -20
    }
  }

  // Constellation tethers batched by color & 3 quantized opacity buckets
  const linkDist = small.matches ? 96 : 138
  const linkDistSq = linkDist * linkDist
  const maxTetherAlpha = night ? 0.22 : 0.14
  const buckets: number[][][] = Array.from({ length: 4 }, () => [[], [], []])
  const pointerSegments: number[] = []
  const pRange = 165
  const pRangeSq = pRange * pRange

  for (let i = 0; i < particles.length; i++) {
    const a = particles[i]
    for (let j = i + 1; j < particles.length; j++) {
      const b = particles[j]
      const dx = a.x - b.x
      const dy = a.y - b.y
      const d2 = dx * dx + dy * dy
      if (d2 > linkDistSq) continue
      const ratio = 1 - Math.sqrt(d2) / linkDist
      const bucket = ratio > 0.66 ? 2 : ratio > 0.33 ? 1 : 0
      buckets[a.colorIdx][bucket].push(a.x, a.y, b.x, b.y)
    }
    if (pointer.active) {
      const dx = a.x - pointer.x
      const dy = a.y - pointer.y
      if (dx * dx + dy * dy < pRangeSq) {
        pointerSegments.push(a.x, a.y)
      }
    }
  }

  ctx.lineWidth = 0.75
  const bucketScales = [0.18, 0.52, 0.92]
  for (let cIdx = 0; cIdx < 4; cIdx++) {
    ctx.strokeStyle = cachedRGB[cIdx]
    for (let bIdx = 0; bIdx < 3; bIdx++) {
      const segs = buckets[cIdx][bIdx]
      if (!segs.length) continue
      ctx.globalAlpha = maxTetherAlpha * bucketScales[bIdx]
      ctx.beginPath()
      for (let k = 0; k < segs.length; k += 4) {
        ctx.moveTo(segs[k], segs[k + 1])
        ctx.lineTo(segs[k + 2], segs[k + 3])
      }
      ctx.stroke()
    }
  }
  if (pointerSegments.length) {
    ctx.strokeStyle = cachedRGB[0]
    ctx.globalAlpha = night ? 0.2 : 0.13
    ctx.beginPath()
    for (let k = 0; k < pointerSegments.length; k += 2) {
      ctx.moveTo(pointerSegments[k], pointerSegments[k + 1])
      ctx.lineTo(pointer.x, pointer.y)
    }
    ctx.stroke()
  }

  // Luminous particles & pre-rendered starlight halo sprites
  const haloScale = night ? 5.6 : 4.6
  const haloAlphaScale = night ? 0.42 : 0.26
  const dotAlphaScale = night ? 0.85 : 0.56
  for (const p of particles) {
    const pulse = 0.55 + 0.45 * Math.sin(p.phase + nowSec * p.speed)
    if (p.glow) {
      const haloR = p.r * haloScale
      ctx.globalAlpha = pulse * haloAlphaScale
      ctx.drawImage(haloSprites[p.colorIdx], p.x - haloR, p.y - haloR, haloR * 2, haloR * 2)
    }
    ctx.fillStyle = cachedRGB[p.colorIdx]
    ctx.globalAlpha = pulse * dotAlphaScale
    ctx.beginPath()
    ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2)
    ctx.fill()
  }
  ctx.globalAlpha = 1
}

function resize() {
  const el = canvas.value
  const ctx = el?.getContext('2d')
  if (!el || !ctx) return
  const rect = el.getBoundingClientRect()
  w = el.clientWidth
  h = el.clientHeight
  rectLeft = rect.left
  rectTop = rect.top
  if (!w || !h) return
  const scale = Math.min(window.devicePixelRatio || 1, 1.5)
  el.width = Math.round(w * scale)
  el.height = Math.round(h * scale)
  ctx.setTransform(scale, 0, 0, scale, 0, 0)
  initParticles()
  drawFrame(0, performance.now() * 0.001)
  schedule()
}

function tick(now: number) {
  const fps = appearance.motion === 'vivid' ? 30 : small.matches ? 16 : 24
  const delta = now - last
  if (delta >= 1000 / fps - 1) {
    last = now
    drawFrame(Math.min(delta, 100) * 0.001, now * 0.001)
  }
  raf = requestAnimationFrame(tick)
}

function schedule() {
  cancelAnimationFrame(raf)
  raf = 0
  if (
    !motionActive.value || document.hidden ||
    reduce.matches ||
    appearance.motion === 'static' ||
    (economical && appearance.motion === 'auto')
  ) {
    return
  }
  last = performance.now()
  raf = requestAnimationFrame(tick)
}

function onPointerMove(e: PointerEvent) {
  if (!raf || e.pointerType !== 'mouse' || !w || !h) return
  pointer.x = e.clientX - rectLeft
  pointer.y = e.clientY - rectTop
  pointer.active = pointer.x >= 0 && pointer.y >= 0 && pointer.x <= w && pointer.y <= h
}
function onPointerLeave() {
  pointer.active = false
}

onMounted(() => {
  observer = new ResizeObserver(resize)
  if (canvas.value) observer.observe(canvas.value)
  document.addEventListener('visibilitychange', schedule)
  window.addEventListener('pointermove', onPointerMove, { passive: true })
  window.addEventListener('pointerleave', onPointerLeave)
  reduce.addEventListener('change', schedule)
  small.addEventListener('change', resize)
  system.addEventListener('change', resize)
})

watch(motionActive, schedule)
watch(() => [appearance.motion, resolveTheme()], resize, { flush: 'post' })

onBeforeUnmount(() => {
  cancelAnimationFrame(raf)
  observer?.disconnect()
  document.removeEventListener('visibilitychange', schedule)
  window.removeEventListener('pointermove', onPointerMove)
  window.removeEventListener('pointerleave', onPointerLeave)
  reduce.removeEventListener('change', schedule)
  small.removeEventListener('change', resize)
  system.removeEventListener('change', resize)
})
</script>

<style scoped>
.scifi-field {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
  z-index: 0;
  background:
    radial-gradient(circle 46vmax at 14% 92%, rgb(99 102 241 / .055) 10px, rgb(5 150 105 / .025) 60%, transparent),
    radial-gradient(circle 52vmax at 86% 8%, rgb(29 99 237 / .075) 10px, rgb(8 145 178 / .035) 55%, transparent);
}
:root[data-surface=dark] .scifi-field {
  background:
    radial-gradient(circle 46vmax at 14% 92%, rgb(46 230 184 / .075) 10px, rgb(139 92 246 / .04) 60%, transparent),
    radial-gradient(circle 52vmax at 86% 8%, rgb(56 189 248 / .105) 10px, rgb(99 102 241 / .045) 55%, transparent);
}
</style>
