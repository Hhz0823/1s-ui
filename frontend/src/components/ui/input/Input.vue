<script setup lang="ts" generic="T extends string | number">
import type { HTMLAttributes } from "vue"
import { useTemplateRef } from "vue"
import { cn } from "@/lib/utils"

const props = defineProps<{
  class?: HTMLAttributes["class"]
}>()

const modelValue = defineModel<T>({ required: true })
const input = useTemplateRef<HTMLInputElement>("input")
defineExpose({ focus: (options?: FocusOptions) => input.value?.focus(options) })
</script>

<template>
  <input
    ref="input"
    v-model="modelValue"
    data-slot="input"
    :class="cn(
      'cn:file:text-foreground cn:placeholder:text-muted-foreground cn:selection:bg-primary cn:selection:text-primary-foreground cn:dark:bg-input/30 cn:border-input cn:h-9 cn:w-full cn:min-w-0 cn:rounded-md cn:border cn:bg-transparent cn:px-3 cn:py-1 cn:text-base cn:shadow-xs cn:transition-shadow cn:outline-none cn:file:inline-flex cn:file:h-7 cn:file:border-0 cn:file:bg-transparent cn:file:text-sm cn:file:font-medium cn:disabled:pointer-events-none cn:disabled:cursor-not-allowed cn:disabled:opacity-50 cn:md:text-sm',
      'cn:focus-visible:border-ring cn:focus-visible:ring-ring/50 cn:focus-visible:ring-3',
      'cn:aria-invalid:ring-destructive/20 cn:dark:aria-invalid:ring-destructive/40 cn:aria-invalid:border-destructive',
      props.class,
    )"
  >
</template>
