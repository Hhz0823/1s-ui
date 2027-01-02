<script setup lang="ts">
import type { HTMLAttributes } from "vue"
import { cn } from "@/lib/utils"

const props = defineProps<{
  class?: HTMLAttributes["class"]
}>()
</script>

<template>
  <kbd data-slot="kbd"
    :class="cn(
      'cn:bg-muted cn:text-muted-foreground cn:pointer-events-none cn:inline-flex cn:h-5 cn:w-fit cn:min-w-5 cn:items-center cn:justify-center cn:gap-1 cn:rounded-sm cn:px-1 cn:font-sans cn:text-xs cn:font-medium cn:select-none',
      `cn:[&_svg:not([class*='size-'])]:size-3`,
      'cn:[[data-slot=tooltip-content]_&]:bg-background/20 cn:[[data-slot=tooltip-content]_&]:text-background cn:dark:[[data-slot=tooltip-content]_&]:bg-background/10',
      props.class,
    )"
  >
    <slot />
  </kbd>
</template>
