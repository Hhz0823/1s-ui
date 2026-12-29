import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { deepCompare, mergeConfig } from './configEdit'
import Data from '@/store/modules/data'
import type { Config } from '@/types/config'

// Basics, DNS and Rules each edit the whole core config. Background polling must
// never replace an open draft or advance the revision that draft was based on.
export function useConfigDraft() {
  const store = Data()
  const {t}=useI18n()
  function copy(): Config {
    const data = JSON.parse(JSON.stringify(store.config ?? {}))
    data.log ??= {}
    data.experimental ??= {}
    const stats = data.experimental.v2ray_api
    if (stats) stats.stats ??= {enabled: false, inbounds: [], outbounds: [], users: []}
    data.dns ??= {}
    data.dns.servers ??= []
    data.dns.rules ??= []
    return data
  }
  const appConfig = ref(copy())
  const oldConfig = ref(copy())
  const revision = ref<number | null>(null)
  const loading = ref(false)
  const reset = () => {
    revision.value = store.revision
    appConfig.value = copy()
    oldConfig.value = copy()
  }
  const dirty = computed(() => !deepCompare(appConfig.value, oldConfig.value))
  watch(() => store.revision, () => {
    if (store.revision === null || loading.value) return
    if (revision.value === null || !dirty.value) reset()
    else if (deepCompare(oldConfig.value, copy())) revision.value = store.revision
  }, { immediate: true })
  onBeforeRouteLeave(() => !loading.value && (!dirty.value || window.confirm(t('net.discard'))))
  function beforeUnload(event: BeforeUnloadEvent) {
    if (dirty.value || loading.value) {
      event.preventDefault()
      event.returnValue = true
    }
  }
  window.addEventListener('beforeunload', beforeUnload)
  onBeforeUnmount(() => window.removeEventListener('beforeunload', beforeUnload))
  async function saveConfig() {
    if (loading.value || revision.value === null) return
    loading.value = true
    try {
      if (await store.save('config', 'set', appConfig.value, undefined, revision.value)) reset()
      else if (store.lastSaveConflict && store.revision !== revision.value) {
        const conflicts: string[] = []
        const merged = mergeConfig(oldConfig.value, appConfig.value, copy(), conflicts) as Config
        const detail = conflicts.length ? '\n' + t('rule.import.conflict') + ' · ' + conflicts.join(', ') : ''
        if (window.confirm(t('topo.mergeDraft') + detail)) {
          reset()
          appConfig.value = merged
        }
      }
    } finally { loading.value = false }
  }
  return { appConfig, oldConfig, loading, saveConfig }
}
