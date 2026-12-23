import { ref, watch } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { FindDiff } from '@/plugins/utils'
import Data from '@/store/modules/data'
import type { Config } from '@/types/config'

// Basics, DNS and Rules each edit the whole core config. Background polling must
// never replace an open draft or advance the revision that draft was based on.
export function useConfigDraft() {
  const store = Data()
  const {t}=useI18n()
  const copy = (): Config => JSON.parse(JSON.stringify(store.config))
  const appConfig = ref(copy())
  const oldConfig = ref(copy())
  const revision = ref<number | null>(null)
  const loading = ref(false)
  const reset = () => {
    revision.value = store.revision
    appConfig.value = copy()
    oldConfig.value = copy()
  }
  watch(() => store.config, () => {
    if (revision.value === null && store.revision !== null) reset()
  }, { immediate: true })
  onBeforeRouteLeave(()=>FindDiff.deepCompare(appConfig.value,oldConfig.value) || window.confirm(t('net.discard')))
  async function saveConfig() {
    if (loading.value || revision.value === null) return
    loading.value = true
    try {
      if (await store.save('config', 'set', appConfig.value, undefined, revision.value)) reset()
      else if(store.lastSaveConflict && store.revision!==revision.value && window.confirm(t('topo.mergeDraft'))){
        const before=oldConfig.value as Record<string,unknown>
        const draft=appConfig.value as Record<string,unknown>
        const updates=[...new Set([...Object.keys(before),...Object.keys(draft)])].filter(k=>!FindDiff.deepCompare(before[k],draft[k]))
        reset()
        const merged=appConfig.value as Record<string,unknown>
        for(const k of updates) {
          if(k in draft) merged[k]=draft[k]
          else delete merged[k]
        }
      }
    } finally { loading.value = false }
  }
  return { appConfig, oldConfig, loading, saveConfig }
}
