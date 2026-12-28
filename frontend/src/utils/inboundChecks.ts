import { onMounted, onBeforeUnmount, ref, shallowRef } from 'vue'
import { socksByServer, type Monitor } from '@/utils/monitor'
import { fetchBackendObject } from '@/utils/backend'

export const inboundChecksLink = (source: number, inbound: number) => ({
  path: '/proxy-monitors', query: { source, inbound },
})

export function useInboundChecks(source: number) {
  const socks = shallowRef(new Map<number, Monitor[]>())
  const times = ref<Record<number, number>>({})
  let timer = 0, busy = false
  const refresh = async () => {
    if (document.hidden || busy) return
    busy = true
    try {
      if (source) {
        const items = await fetchBackendObject<Monitor[]>('api/proxy-monitors') ?? []
        socks.value = socksByServer(items)
        const latest: Record<number, number> = {}
        for (const m of items) {
          if (m.node_server_id !== source || !m.node_inbound_id || !m.last) continue
          latest[m.node_inbound_id] = Math.max(latest[m.node_inbound_id] || 0, m.last.time)
        }
        times.value = latest
      } else {
        times.value = await fetchBackendObject<Record<number, number>>('api/proxy-monitors?inbound_source=0') ?? {}
      }
    } catch { socks.value = socksByServer([...socks.value.values()].flat(), Infinity) }
    finally { busy = false }
  }
  onMounted(() => { void refresh(); timer = window.setInterval(refresh, 30000) })
  onBeforeUnmount(() => window.clearInterval(timer))
  return {
    socks,
    lastCheck: (id: number) => times.value[id] ? new Date(times.value[id] * 1000).toLocaleString() : '—',
    checksLink: (id: number) => inboundChecksLink(source, id),
  }
}

export function useSocksChecks() {
  const checks = shallowRef<Monitor[]>([])
  const socks = shallowRef(new Map<number, Monitor[]>())
  let next = 0, busy = false
  const refreshSocks = async () => {
    if (busy || document.hidden || Date.now() < next) return
    busy = true
    next = Date.now() + 15000
    try {
      checks.value = await fetchBackendObject<Monitor[]>('api/proxy-monitors') ?? []
      socks.value = socksByServer(checks.value)
    } catch {
      checks.value = checks.value.map(m=>({...m,status:'stale'}))
      socks.value = socksByServer(checks.value, Infinity)
    } finally { busy = false }
  }
  return { socks, checks, refreshSocks }
}
