<template>
  <div class="flow-filters" role="group" :aria-label="$t('flow.filters')">
    <button type="button" v-for="o in items" :key="o.key" :aria-pressed="value===o.key" @click="value=value===o.key?'':o.key">
      {{o.title}} <span>{{o.count}}</span>
    </button>
  </div>
</template>
<script setup lang="ts">
defineProps<{items:{key:string,title:string,count:number}[]}>()
const value=defineModel<string>({required:true})
</script>
<style scoped>
.flow-filters{display:flex;align-items:center;gap:4px 6px;flex-wrap:wrap;margin:0 0 14px}
button{display:flex;align-items:center;gap:7px;color:var(--ui-secondary);font-size:.84rem;border-radius:8px;padding:6px 10px;line-height:1.6}
button:hover{background:var(--ui-control)}
button[aria-pressed=true]{background:rgba(var(--v-theme-primary),.09);color:var(--ui-link);font-weight:600}
button span{font-variant-numeric:tabular-nums;font-size:.75rem;min-width:20px;padding-inline:5px;line-height:1.48;border-radius:6px;background:color-mix(in srgb,currentColor 9%,transparent)}
@media(max-width:580px){.flow-filters{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:2px 4px;margin-bottom:10px}button{justify-content:center;gap:4px;font-size:.8rem;padding:5px 3px;overflow-wrap:anywhere}}
</style>
