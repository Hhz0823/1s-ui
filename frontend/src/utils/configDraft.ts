import { ref, watch } from 'vue'
import Data from '@/store/modules/data'
import type { Config } from '@/types/config'

// Basics, DNS and Rules each edit the whole core config. Background polling must
// never replace an open draft or advance the revision that draft was based on.
export function useConfigDraft() {
  const store = Data()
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
  async function saveConfig() {
    if (loading.value || revision.value === null) return
    loading.value = true
    try {
      if (await store.save('config', 'set', appConfig.value, undefined, revision.value)) reset()
    } finally { loading.value = false }
  }
  return { appConfig, oldConfig, loading, saveConfig }
}
