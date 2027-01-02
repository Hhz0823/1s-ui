<script setup lang="ts">
import { useTemplateRef } from 'vue'
import { Icons } from '@/components/ui/icons'
import { Input } from '@/components/ui/input'
import { Kbd } from '@/components/ui/kbd'

defineProps<{ label: string; shortcut?: string }>()
const emit = defineEmits<{ submit: [event: KeyboardEvent] }>()
const query = defineModel<string>({ required: true })
const field = useTemplateRef('field')
const focus = (options?: FocusOptions) => field.value?.focus(options)
defineExpose({ focus })
</script>

<template>
  <div class="panel-search">
    <Icons.Search :size="16" aria-hidden="true" />
    <Input ref="field" v-model="query" type="search" :placeholder="label" :aria-label="label"
      :aria-keyshortcuts="shortcut" autocomplete="off" class="cn:ps-9 cn:pe-9"
      @keydown.esc="!$event.isComposing && (query = '')"
      @keydown.enter="!$event.isComposing && emit('submit', $event)" />
    <button v-if="query" type="button" :aria-label="$t('panelUX.clear')" @click="query = ''; focus()">
      <Icons.X :size="15" aria-hidden="true" />
    </button>
    <Kbd v-else-if="shortcut" aria-hidden="true">{{ shortcut }}</Kbd>
  </div>
</template>

<style scoped>
.panel-search {position:relative; display:flex; align-items:center; min-width:0; color:var(--ui-secondary)}
.panel-search > svg,.panel-search kbd {position:absolute; pointer-events:none; z-index:1}
.panel-search > svg {inset-inline-start:11px}
.panel-search input {color:var(--ui-label); background:var(--ui-surface); height:var(--control-height,36px)}
.panel-search input::-webkit-search-cancel-button {appearance:none}
.panel-search kbd {inset-inline-end:9px; border:1px solid var(--ui-separator)}
.panel-search button {position:absolute;inset-inline-end:2px;display:grid;place-items:center;width:32px;height:32px;border-radius:var(--ui-radius-control)}
.panel-search button:hover {background:var(--ui-control);color:var(--ui-label)}
@media(max-width:740px){
  .panel-search input {height:40px; font-size:1rem}
  .panel-search kbd {display:none}
  .panel-search button {width:36px;height:36px}
}
</style>
