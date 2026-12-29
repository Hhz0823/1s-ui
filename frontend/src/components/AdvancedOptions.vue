<template>
  <section class="advanced-options" :class="{ expanded:open, invalid }">
    <button type="button" ref="toggle" class="advanced-toggle" :aria-expanded="open" :aria-controls="panelId" @click="open=!open">
      <v-icon icon="mdi-tune-variant" size="20" />
      <span>{{ $t('advancedConfig.title') }}</span>
      <small :role="invalid?'status':undefined">{{ invalid ? $t(open?'networkCenter.checkOptions':'networkCenter.reviewOptions') : hint }}</small>
      <v-icon icon="mdi-chevron-down" size="20" />
    </button>
    <!-- Keep the same draft and validators alive while this section is collapsed. -->
    <div v-show="open" :id="panelId" class="advanced-content">
      <slot />
    </div>
  </section>
</template>

<script setup lang="ts">
import { nextTick, onMounted, useId, useTemplateRef, watch } from 'vue'
defineProps<{ hint:string; invalid?:boolean }>()
const open=defineModel<boolean>({default:false})
const panelId=useId()

const toggle=useTemplateRef<HTMLButtonElement>('toggle')
async function showFields(){
  await nextTick()
  const button=toggle.value
  const body=button?.closest('.v-dialog .v-card-text')
  if(!open.value || !button || !body)return
  const rect=button.getBoundingClientRect(), viewport=body.getBoundingClientRect()
  if(viewport.bottom-rect.bottom<Math.min(230,viewport.height/2)){
    body.scrollTop+=rect.top-viewport.top-10
  }
}
watch(open,showFields)
onMounted(showFields)
</script>

<style scoped>
.advanced-options{min-width:0;container-type:inline-size;margin-top:16px;border-top:1px solid var(--ui-separator);padding-top:14px}
.advanced-toggle{display:grid;grid-template-columns:auto auto minmax(0,1fr) auto;align-items:center;gap:10px;width:100%;min-height:48px;padding:10px 14px;text-align:start;border-radius:11px;color:var(--ui-link);background:rgba(var(--v-theme-primary),.065);font-size:.91rem;font-weight:600;line-height:1.4}
.advanced-toggle:hover,.expanded>.advanced-toggle{background:rgba(var(--v-theme-primary),.11)}
.advanced-toggle:focus-visible{outline:2px solid var(--ui-link);outline-offset:2px}
.advanced-toggle small{color:var(--ui-secondary);font-size:.81rem;font-weight:400;overflow-wrap:anywhere}
.advanced-toggle>.v-icon:last-child{transition:transform .16s ease}
.expanded>.advanced-toggle>.v-icon:last-child{transform:rotate(180deg)}
.invalid>.advanced-toggle{background:rgba(var(--v-theme-error),.075)}
.invalid>.advanced-toggle,.invalid>.advanced-toggle small{color:rgb(var(--v-theme-error))}
.advanced-content{padding-top:16px;min-width:0}
@container(max-width:535px){
  .advanced-toggle{grid-template-columns:auto minmax(0,1fr) auto;gap:2px 8px;padding:10px 12px}
  .advanced-toggle small{grid-area:2/2}
  .advanced-toggle>.v-icon:last-child{grid-area:1/3/3}
}
@media(prefers-reduced-motion:reduce){.advanced-toggle>.v-icon:last-child{transition:none}}
</style>
