<script setup lang="ts">
defineProps<{kind:string,icon:string,action:string,filtered:boolean}>()
const emit=defineEmits<{clear:[],create:[]}>()
</script>
<template>
  <div class="list-empty">
    <span><v-icon :icon="filtered?'mdi-magnify':icon" size="23"/></span>
    <div role="status">
      <strong>{{filtered?$t('panelUX.noMatch'):$t('fleet.empty.'+kind)}}</strong>
      <p v-if="!filtered">{{ $t('fleet.empty.'+kind+'Hint') }}</p>
    </div>
    <v-btn v-if="filtered" color="primary" variant="tonal" @click="emit('clear')">{{ $t('panelUX.clear') }}</v-btn>
    <v-btn v-else color="primary" variant="tonal" prepend-icon="mdi-plus" @click="emit('create')">{{ $t(action) }}</v-btn>
  </div>
</template>
<style scoped>
.list-empty{display:flex;align-items:center;gap:16px;flex-wrap:wrap;max-width:780px;margin-inline:auto;padding:clamp(24px,4vw,48px) 14px;text-align:start;line-height:1.55}
.list-empty>span{display:grid;place-items:center;flex:none;width:49px;height:49px;border-radius:15px;color:var(--ui-link);background:rgba(var(--v-theme-primary),.09)}
.list-empty>div{flex:1 1 218px;white-space:normal}
.list-empty strong{font-size:.98rem;font-weight:620;color:var(--ui-label)}
.list-empty p{color:var(--ui-secondary);font-size:.84rem;margin:4px 0 0}
@media(max-width:640px){.list-empty{flex-direction:column;text-align:center;padding:28px 0;gap:12px}.list-empty>div{flex:none}}
</style>
