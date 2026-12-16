<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import RegionFlag from '@/components/RegionFlag.vue'
import { maskedAddress, regionName, type Monitor } from '@/utils/monitor'

defineProps<{ checks?: Monitor[], online: boolean }>()
const { t, locale } = useI18n()
const state = (m: Monitor) => m.status === 'stale' ? t('topo.stale') : t('proxyMonitor.status.' + m.status)
</script>

<template>
  <div v-if="checks?.length" class="downstream">
    <table>
      <thead>
        <tr>
          <th scope="col">
            <router-link :to="{path:'/proxy-monitors', query:{server:checks[0].server_id}}" @click.stop>{{ t('topo.socks') }} ↗</router-link>
          </th>
          <th scope="col">{{ t('topo.tcp') }}</th>
          <th scope="col" :title="t('topo.probeHint')">{{ t('topo.total') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="m in checks" :key="m.id" :title="m.last?.time ? t('review.lastProbe') + ' · ' + new Date(m.last.time * 1000).toLocaleString() : ''">
          <th scope="row">
            <div><RegionFlag :region="m.last?.country" /> {{ m.name }} {{ regionName(m.last?.country, locale) }}</div>
            <bdi v-if="maskedAddress(m.host)" dir="ltr">{{ maskedAddress(m.host) }}:{{ m.port }}</bdi>
          </th>
          <template v-if="online && m.status === 'up' && m.last?.ok">
            <td><bdi dir="ltr">{{ m.last.connect_ms }} ms</bdi></td>
            <td class="text-success"><bdi dir="ltr">{{ m.last.latency_ms }} ms</bdi></td>
          </template>
          <td v-else colspan="2" :class="online && m.status === 'down' ? 'text-error' : 'text-medium-emphasis'">
            {{ online ? state(m) : t('agent.offline') }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<style scoped>
.downstream { container-type: inline-size; padding-block-start: 5px; border-block-start: 1px solid rgba(var(--v-theme-on-surface), .1); }
.downstream table { width: 100%; border-collapse: collapse; font-size: .8rem; font-variant-numeric: tabular-nums; }
.downstream :is(th,td) { padding: 4px 0; text-align: end; font-weight: 500; line-height: 1.4; }
.downstream th:first-child { text-align: start; }
.downstream th div, .downstream th bdi { max-width: 48cqi; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.downstream thead, .downstream th bdi { color: rgba(var(--v-theme-on-surface),.68); font-size: .735rem; }
.downstream th bdi { display: block; font-size: .7rem; font-weight: 400; }
.downstream a { color: rgb(var(--v-theme-primary)); text-decoration: none; }
.downstream a:hover { text-decoration: underline; }
@container (width < 250px) {
  .downstream th bdi { display: none; }
  .downstream table, .downstream thead { font-size: .7rem; white-space: normal; }
}
</style>
