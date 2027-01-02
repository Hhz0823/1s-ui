<template>
  <div class="server-location">
    <span v-if="place" class="place" :title="place">
      <RegionFlag v-if="!hideFlag" :region="regionCode(node)" decorative />
      <span>{{ place }}</span>
    </span>
    <bdi v-if="!hideAddress" dir="ltr" :title="addresses.join(' · ')">
      {{addresses[0]}}<span v-if="addresses.length>1"> +{{addresses.length-1}}</span>
    </bdi>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import RegionFlag from '@/components/RegionFlag.vue'
import type { AgentNode } from '@/types/agents'
import { monitorAddresses, regionName, regionCode } from '@/utils/monitor'

const props = defineProps<{ node: AgentNode, hideFlag?: boolean, hideAddress?:boolean }>()
const { locale } = useI18n()
const addresses=computed(()=>monitorAddresses(props.node))
const place = computed(() => {
  const country = regionName(regionCode(props.node), locale.value)
  const group = props.node.group?.trim()
  return country && group && country !== group ? country + ' · ' + group : country || group
})
</script>

<style scoped>
.server-location, .place { display: flex; align-items: center; gap: 6px; min-width: 0; max-width: 100%; }
.server-location { flex-wrap: wrap; justify-content: space-between; font-size: .8rem; color: rgba(var(--v-theme-on-surface), .76); }
.place :deep(.region-flag) { flex-shrink: 0; }
.place span { white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
.server-location bdi { font-variant-numeric: tabular-nums; white-space: nowrap; max-width: 100%; overflow: hidden; text-overflow: ellipsis; flex-shrink: 0; }
</style>
