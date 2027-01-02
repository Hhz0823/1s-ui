<script setup lang="ts">
import type { HTMLAttributes } from "vue"
import { cn } from "@/lib/utils"

const props = defineProps<{
  class?: HTMLAttributes["class"]
}>()
</script>

<template>
  <div
    data-slot="card-header"
    :class="cn('cn:@container/card-header cn:grid cn:auto-rows-min cn:grid-rows-[auto_auto] cn:items-start cn:gap-1.5 cn:px-6 cn:has-data-[slot=card-action]:grid-cols-[1fr_auto] cn:[.border-b]:pb-6', props.class)"
  >
    <slot />
  </div>
</template>
