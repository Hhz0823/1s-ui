<script setup lang="ts">
import type { HTMLAttributes } from "vue"
import { cn } from "@/lib/utils"

const props = defineProps<{
  as?: "article" | "section" | "div"
  class?: HTMLAttributes["class"]
}>()
</script>

<template>
  <component :is="as ?? 'div'"
    data-slot="card"
    :class="
      cn(
        'cn:bg-card cn:text-card-foreground cn:flex cn:flex-col cn:gap-6 cn:rounded-xl cn:border cn:py-6 cn:shadow-sm',
        props.class,
      )
    "
  >
    <slot />
  </component>
</template>
