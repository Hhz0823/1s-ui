<template>
  <v-dialog :model-value="true" width="390" scrollable :aria-label="t('topo.nodeQr')"
    @update:model-value="open => { if (!open) emit('close') }">
    <v-card>
      <v-card-title class="d-flex align-center ga-2">
        <v-icon icon="mdi-qrcode" size="21" color="primary" />
        {{ t('topo.nodeQr') }}
      </v-card-title>
      <v-card-text class="text-center">
        <div class="font-weight-bold text-wrap text-break" dir="auto">{{ tag }}</div>
        <v-progress-circular v-if="loading" indeterminate color="primary" class="my-6" />
        <v-alert v-else-if="!link" type="warning" variant="tonal" class="mt-4">{{ t('topo.qrMissing') }}</v-alert>
        <template v-else>
          <div class="text-medium-emphasis text-body-2 text-break mb-3" dir="ltr">VLESS · {{ address }}</div>
          <button v-if="fits" class="entry-qr" type="button" :aria-label="t('topo.autoCopy')+' · '+tag" @click="copy">
            <QrcodeVue render-as="svg" :value="link" :margin="4" level="M" :size="288" />
          </button>
          <div class="mt-2 text-body-2" aria-live="polite">
            {{ t(copied ? 'topo.qrCopied' : fits ? 'topo.qrHint' : 'topo.qrTooLong') }}
          </div>
          <template v-if="manual">
            <v-textarea class="mt-3" :model-value="link" :label="t('proxyMonitor.nodeLink')" readonly rows="3" dir="ltr" hide-details />
            <div class="text-body-2">{{ t('topo.autoManual') }}</div>
          </template>
        </template>
      </v-card-text>
      <v-card-actions>
        <v-btn @click="emit('close')">{{ t('actions.close') }}</v-btn>
        <v-btn v-if="link" color="primary" variant="flat" :prepend-icon="copied ? 'mdi-check' : 'mdi-content-copy'" @click="copy">
          {{ t(copied ? 'topo.autoCopied' : 'topo.autoCopy') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import {computed, onMounted, ref} from 'vue'
import {useI18n} from 'vue-i18n'
import QrcodeVue from 'qrcode.vue'
import Data from '@/store/modules/data'
import {entryLink} from '@/utils/autoVless'
import {copyText} from '@/utils/clipboard'

const props = defineProps<{user: number, entry: number, tag: string}>()
const emit = defineEmits<{close: []}>()
const {t} = useI18n()
const loading = ref(true), copied = ref(false), manual = ref(false)
const link = ref('')
const address = computed(() => link.value && new URL(link.value).host)
// QR version 40 at level M fits up to 2331 bytes in byte mode.
const fits = computed(() => new TextEncoder().encode(link.value).length <= 2331)

onMounted(async () => {
  try {
    const client = await Data().loadClients(props.user)
    if (client.id === props.user && client.enable && client.inbounds?.includes(props.entry))
      link.value = entryLink(client, props.tag)
  } catch { link.value = '' }
  finally { loading.value = false }
})

async function copy() {
  try { await copyText(link.value); copied.value = true; manual.value = false }
  catch { copied.value = false; manual.value = true }
}
</script>

<style scoped>
.entry-qr { appearance: none; border: 0; padding: 0; display: block; width: min(100%, 288px); margin: auto; background: white; cursor: copy; border-radius: 10px; box-shadow: 0 0 0 1px rgba(var(--v-theme-on-surface), .12); }
.entry-qr :deep(svg) { display: block; width: 100%; height: auto; border-radius: inherit; }
.entry-qr:hover, .entry-qr:focus-visible { outline: 2px solid rgb(var(--v-theme-primary)); outline-offset: 3px; }
</style>
