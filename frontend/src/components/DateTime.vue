<template>
  <v-text-field :id="fieldId" :label="title" :model-value="formatted"
    prepend-inner-icon="mdi-calendar" readonly hide-details aria-haspopup="dialog"
    @click="open" @keydown.enter.prevent="open" @keydown.space.prevent="open"/>
  <PersianDate v-if="locale==='fa'" :model-value="instant" @update:model-value="pickPersian"
    locale="fa" :element="fieldId" compact-time type="datetime">
    <template #next-month><v-icon icon="mdi-chevron-right"/></template>
    <template #prev-month><v-icon icon="mdi-chevron-left"/></template>
    <template #submit-btn="{submit,canSubmit}">
      <v-btn :disabled="!canSubmit" @click="submit">{{ $t('submit') }}</v-btn>
    </template>
    <template #cancel-btn="{vm}">
      <v-btn @click="emit('submit',0); vm.visible=false">{{ $t('reset') }}</v-btn>
    </template>
    <template #now-btn="{goToday}"><v-btn @click="goToday">{{ $t('now') }}</v-btn></template>
  </PersianDate>
  <v-dialog v-else v-model="menu" max-width="410" :aria-label="title">
    <v-card>
      <v-card-title>{{ title }}</v-card-title>
      <v-card-text>
        <v-text-field v-model="draft" type="datetime-local" :label="title" step="1"
          dir="ltr" hide-details :error="!valid" @keydown.enter.prevent="commit"/>
      </v-card-text>
      <v-card-actions>
        <v-btn @click="emit('submit',0); menu=false">{{ $t('reset') }}</v-btn>
        <v-btn @click="draft=localDateInput(new Date(),true)">{{ $t('now') }}</v-btn>
        <v-spacer/>
        <v-btn variant="flat" color="primary" :disabled="!valid" @click="commit">{{ $t('submit') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, ref, useId } from 'vue'
import { i18n, locale } from '@/locales'
import { localDateInput } from '@/utils/configEdit'

// Gregorian locales use the OS controls. Only load the Jalali calendar for Persian.
const PersianDate = defineAsyncComponent(() => import('vue3-persian-datetime-picker'))
const props = defineProps<{expiry?:number|string, label?:string, inputId?:string}>()
const emit = defineEmits<{submit:[seconds:number]}>()
const fieldId = props.inputId || 'expiry-'+useId()
const title = computed(() => props.label || i18n.global.t('date.expiry'))
const instant = computed(() => Number(props.expiry)>0 ? new Date(Number(props.expiry)*1000) : new Date())
const formatted = computed(() => Number(props.expiry)>0 ? instant.value.toLocaleString(locale.value) : i18n.global.t('unlimited'))
const menu = ref(false)
const draft = ref('')
const value = computed(() => new Date(draft.value))
// Reject partial fields and non-existent local times at a daylight-saving transition.
const valid = computed(() => value.value.getTime()>0 && localDateInput(value.value,true).startsWith(draft.value))
function open() {
  if (locale.value === 'fa') return
  draft.value = localDateInput(Number(props.expiry)>0 ? instant.value : new Date(),true)
  menu.value = true
}
function commit() {
  if (!valid.value) return
  emit('submit',Math.floor(value.value.getTime()/1000))
  menu.value=false
}
function pickPersian(date: string | Date) {
  const ms=new Date(date).getTime()
  if (ms>0) emit('submit',Math.floor(ms/1000))
}
</script>

<style>
.vpd-addon-list,
.vpd-addon-list-item {
  background-color: rgb(var(--v-theme-background)) !important;
  border-color: rgb(var(--v-theme-background)) !important;
}
.vpd-content {
  background-color: rgb(var(--v-theme-background)) !important;
}
.vpd-addon-list-item.vpd-selected,
.vpd-addon-list-item:hover {
  background-color: rgb(var(--v-theme-primary)) !important;
}
.vpd-close-addon {
  color: rgb(var(--v-theme-on-surface)) !important;
  background-color: transparent;
}
.vpd-controls {
  overflow-x: hidden;
}
.vpd-month-label {
  width: auto;
}
.vpd-actions button:hover {
  background-color: transparent;
}
.vpd-wrapper[data-type=datetime].vpd-compact-time .vpd-time {
  border-top: 0;
}
.vpd-time .vpd-time-h .vpd-counter-item,
.vpd-time .vpd-time-m .vpd-counter-item {
  vertical-align: top;
}
</style>
