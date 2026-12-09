<template>
  <v-dialog :model-value="modelValue" :persistent="loading" :aria-label="title || $t('actions.del')" width="min(420px, calc(100vw - 24px))" @update:model-value="$emit('update:modelValue', $event)">
    <v-card :title="title || $t('actions.del')" rounded="lg">
      <v-divider />
      <v-card-text>
        {{ message || $t('confirm') }}
        <div v-if="target" class="delete-target-tag">{{ target }}</div>
      </v-card-text>
      <v-card-actions class="justify-end">
        <v-btn color="secondary" variant="outlined" :disabled="loading" @click="$emit('update:modelValue', false)">{{ $t('no') }}</v-btn>
        <v-btn color="error" variant="tonal" :loading="loading" @click="$emit('confirm')">{{ title || $t('actions.del') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script lang="ts" setup>
defineProps<{
  title?: string
  message?: string
  modelValue: boolean
  target?: string
  loading?: boolean
}>()

defineEmits<{
  (event: 'update:modelValue', value: boolean): void
  (event: 'confirm'): void
}>()
</script>
