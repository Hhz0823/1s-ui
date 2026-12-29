<script setup lang="ts">
import { rateInBits, toggleRateUnit } from '@/utils/monitor'
</script>

<template>
  <button type="button" class="rate-unit" dir="ltr" :aria-pressed="rateInBits"
    :title="$t(rateInBits ? 'fleet.units.bytes' : 'fleet.units.bits')"
    :aria-label="$t(rateInBits ? 'fleet.units.bytes' : 'fleet.units.bits')" @click="toggleRateUnit">
    {{ rateInBits ? 'bps' : 'B/s' }} <v-icon icon="mdi-swap-horizontal" size="15"/>
  </button>
</template>

<style scoped>
.rate-unit { display:inline-flex; align-items:center; justify-content:center; flex-shrink:0; gap:5px; font-size:.76rem; font-weight:590; min-height:32px; padding:3px 9px; border-radius:var(--ui-radius-control,8px); background:color-mix(in srgb,var(--ui-label) 5%,transparent); color:var(--ui-secondary); }
.rate-unit:hover,.rate-unit:focus-visible { background:color-mix(in srgb,var(--ui-link) 11%,transparent); color:var(--ui-link); }
@media(pointer:coarse){.rate-unit{min-height:40px}}
</style>
