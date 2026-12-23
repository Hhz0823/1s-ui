<template>
  <div class="list-toolbar">
    <div class="list-toolbar__actions"><slot /></div>
    <div :class="{ 'list-toolbar__filters': $slots.filters, 'list-toolbar__search': !$slots.filters }">
      <slot name="filters" />
      <v-text-field
        :model-value="query" @update:model-value="query = $event ?? ''"
        :class="{ 'list-toolbar__search': $slots.filters }" :placeholder="label" :aria-label="label"
        prepend-inner-icon="mdi-magnify" clearable density="compact" hide-details
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ searchLabel?: string }>()
const query = defineModel<string>({ required: true })
const { t } = useI18n()
const label = computed(() => props.searchLabel || t('list.search'))
</script>
