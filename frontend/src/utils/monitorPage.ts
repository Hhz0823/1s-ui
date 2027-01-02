import { computed, ref, watch, type ComputedRef, type WatchSource } from 'vue'

// Pagination only limits rendering. Filters, health totals and actions still use the complete result.
export function useMonitorPage<T>(items: ComputedRef<T[]>, filters: WatchSource[]) {
  const page = ref(1)
  const size = 24
  const pages = computed(() => Math.ceil(items.value.length / size))
  const start = computed(() => (page.value - 1) * size)
  const pageItems = computed(() => items.value.slice(start.value, start.value + size))
  const range = computed(() => `${start.value + 1}–${start.value + pageItems.value.length} / ${items.value.length}`)
  watch(filters, () => { page.value = 1 })
  watch(pages, total => { page.value = Math.min(page.value, Math.max(1, total)) })
  return { page, pages, range, pageItems }
}
