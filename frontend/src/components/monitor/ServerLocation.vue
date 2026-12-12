<template>
  <div class="server-location">
    <span v-if="node.region || node.group" class="place">
      <RegionFlag :region="node.region" decorative />
      <span>{{ [regionName(node.region, locale), node.group].filter(Boolean).join(' · ') }}</span>
    </span>
    <bdi dir="ltr">{{ monitorAddresses(node)[0] }}</bdi>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import RegionFlag from '@/components/RegionFlag.vue'
import type { AgentNode } from '@/types/agents'
import { monitorAddresses, regionName } from '@/utils/monitor'

defineProps<{ node: AgentNode }>()
const { locale } = useI18n()
</script>

<style scoped>
.server-location, .place { display: flex; align-items: center; gap: 6px; min-width: 0; }
.server-location { flex-wrap: wrap; justify-content: space-between; font-size: .8rem; color: rgba(var(--v-theme-on-surface), .76); }
.place span { white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
.server-location bdi { font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
