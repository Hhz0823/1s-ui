<template>
  <div class="server-location">
    <span v-if="place" class="place" :title="place">
      <RegionFlag v-if="!hideFlag" :region="node.region" decorative />
      <span>{{ place }}</span>
    </span>
    <bdi dir="ltr">{{ monitorAddresses(node)[0] }}</bdi>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import RegionFlag from '@/components/RegionFlag.vue'
import type { AgentNode } from '@/types/agents'
import { monitorAddresses, regionName } from '@/utils/monitor'

const props = defineProps<{ node: AgentNode, hideFlag?: boolean }>()
const { locale } = useI18n()
const place = computed(() => {
  const country = regionName(props.node.region, locale.value)
  const group = props.node.group?.trim()
  return country && group && country !== group ? country + ' · ' + group : country || group
})
</script>

<style scoped>
.server-location, .place { display: flex; align-items: center; gap: 6px; min-width: 0; }
.server-location { flex-wrap: wrap; justify-content: space-between; font-size: .8rem; color: rgba(var(--v-theme-on-surface), .76); }
.place :deep(.region-flag) { flex-shrink: 0; }
.place span { white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
.server-location bdi { font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
