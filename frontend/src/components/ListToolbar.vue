<template>
  <div class="list-toolbar">
    <div class="list-toolbar__actions"><slot /></div>
    <div v-if="!hideSearch" :class="{ 'list-toolbar__filters': $slots.filters, 'list-toolbar__search': !$slots.filters }">
      <slot name="filters" />
      <PanelSearch v-model="query" :label="label" :class="{ 'list-toolbar__search': $slots.filters }" />
    </div>
  </div>
</template>

<script setup lang="ts">
import PanelSearch from '@/components/PanelSearch.vue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ searchLabel?: string, hideSearch?: boolean }>()
const query = defineModel<string>({ required: true })
const { t } = useI18n()
const label = computed(() => props.searchLabel || t('list.search'))
</script>
