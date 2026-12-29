import { computed, onMounted, onBeforeUnmount, ref, shallowRef } from 'vue'
import { checksByServer, type Monitor } from '@/utils/monitor'
import { fetchBackendObject } from '@/utils/backend'

export async function getProxyChecks(signal?:AbortSignal) {
  const items=await fetchBackendObject<Monitor[]>('api/proxy-monitors',{signal})??[]
  const now=Date.now()/1000
  for(const item of items)item.receivedAt=now
  return items
}

export const inboundChecksLink = (source: number, inbound: number) => ({
  path: '/proxy-monitors', query: { source, inbound },
})

export function useInboundChecks(source: number) {
  const probes = shallowRef<Monitor[]>([])
  const times = ref<Record<number, number>>({})
  let timer = 0, busy = false
  const refresh = async () => {
    if (document.hidden || busy) return
    busy = true
    try {
      if (source) {
        const items = await getProxyChecks()
        probes.value = checksByServer(items).get(source) ?? []
        const latest: Record<number, number> = {}
        for (const m of items) {
          if (m.node_server_id !== source || !m.node_inbound_id || !m.last) continue
          latest[m.node_inbound_id] = Math.max(latest[m.node_inbound_id] || 0, m.last.time)
        }
        times.value = latest
      } else {
        times.value = await fetchBackendObject<Record<number, number>>('api/proxy-monitors?inbound_source=0') ?? {}
      }
    } catch { probes.value = checksByServer(probes.value, Infinity).get(source) ?? [] }
    finally { busy = false }
  }
  onMounted(() => { void refresh(); timer = window.setInterval(refresh, 30000) })
  onBeforeUnmount(() => window.clearInterval(timer))
  return {
    probes,
    lastCheck: (id: number) => times.value[id] ? new Date(times.value[id] * 1000).toLocaleString() : '—',
    checksLink: (id: number) => inboundChecksLink(source, id),
  }
}

export function useProxyChecks() {
  const checks = shallowRef<Monitor[]>([])
  const byServer=computed(()=>checksByServer(checks.value))
  let next = 0, busy = false
  const unavailable = ref(false)
  const refreshChecks = async (force=false) => {
    if (busy || document.hidden || (!force && Date.now() < next)) return
    busy = true
    next = Date.now() + 15000
    try {
      checks.value = await getProxyChecks()
      unavailable.value = false
    } catch {
      unavailable.value = true
      checks.value = checks.value.map(m=>m.status==='paused'?m:{...m,status:'stale'})
    } finally { busy = false }
  }
  return { byServer, checks, refreshChecks, unavailable }
}
