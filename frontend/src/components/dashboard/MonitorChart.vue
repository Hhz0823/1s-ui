<template>
  <div class="monitor-chart">
    <Line :data="chartData" :options="<any>chartOptions" />
  </div>
</template>

<script lang="ts" setup>
import { computed } from 'vue'
import {useI18n} from 'vue-i18n'
import Line from '@/components/dashboard/SvgLineChart.vue'


export interface MonitorSeries {
  label: string
  data: (number|null)[]
  color: string
}

const props = defineProps<{
  labels: string[]
  series: MonitorSeries[]
  format: (value: number) => string
  max?: number
  // Keeps an idle chart from scaling to fractions (e.g. 1 KB/s for rates).
  suggestedMax?: number
}>()

const {t}=useI18n()
const chartData = computed(() => ({
  labels: [...props.labels],
  datasets: props.series.map(series => ({
    label: series.label,
    data: [...series.data],
    borderColor: series.color,
    fade: true,
    fill: true,
    tension: 0.35,
    borderWidth: 2,
    pointRadius: 0,
    pointHoverRadius: 3,
  })),
}))

const chartOptions=computed(()=>({
  plugins:{
    legend:{display:false},
    tooltip:{callbacks:{empty:()=>t('fleet.signals.gap')}},
  },
  scales:{
    x:{ticks:{maxTicksLimit:6}},
    y:{min:0,max:props.max,suggestedMax:props.suggestedMax,ticks:{callback:(value:number)=>props.format(value)}},
  },
}))
</script>

<style scoped>
.monitor-chart {
  position: relative;
  width: 100%;
  height: 202px;
}

@media (max-width: 600px) {
  .monitor-chart {
    height: 174px;
  }
}
</style>
