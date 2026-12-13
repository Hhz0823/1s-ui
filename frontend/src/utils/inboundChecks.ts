import { onMounted, onBeforeUnmount, ref } from 'vue'
import { fetchBackendObject } from '@/utils/backend'

export const inboundChecksLink = (source: number, inbound: number) => ({
  path: '/proxy-monitors', query: { source, inbound },
})

export function useInboundChecks(source: number) {
  const times = ref<Record<number, number>>({})
  let timer = 0, busy = false
  const refresh = async () => {
    if (document.hidden || busy) return
    busy = true
    try { times.value = await fetchBackendObject<Record<number, number>>('api/proxy-monitors?inbound_source=' + source) ?? {} }
    catch { /* Keep the last known check time. */ }
    finally { busy = false }
  }
  onMounted(() => { void refresh(); timer = window.setInterval(refresh, 30000) })
  onBeforeUnmount(() => window.clearInterval(timer))
  return {
    lastCheck: (id: number) => times.value[id] ? new Date(times.value[id] * 1000).toLocaleString() : '—',
    checksLink: (id: number) => inboundChecksLink(source, id),
  }
}
