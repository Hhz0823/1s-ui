<script setup lang="ts">
import type { TabsTriggerProps } from "reka-ui"
import type { HTMLAttributes } from "vue"
import { reactiveOmit } from "@vueuse/core"
import { cn } from "@/lib/utils"
import { TabsTrigger, useForwardProps } from "reka-ui"

const props = defineProps<TabsTriggerProps & { class?: HTMLAttributes["class"] }>()

const delegatedProps = reactiveOmit(props, "class")

const forwardedProps = useForwardProps(delegatedProps)
</script>

<template>
  <TabsTrigger
    data-slot="tabs-trigger"
    :class="cn(
      `cn:data-[state=active]:bg-background cn:dark:data-[state=active]:text-foreground cn:focus-visible:border-ring cn:focus-visible:ring-ring/50 cn:focus-visible:outline-ring cn:dark:data-[state=active]:border-input cn:dark:data-[state=active]:bg-input/30 cn:text-foreground cn:dark:text-muted-foreground cn:inline-flex cn:h-[calc(100%-1px)] cn:flex-1 cn:items-center cn:justify-center cn:gap-1.5 cn:rounded-md cn:border cn:border-transparent cn:px-2 cn:py-1 cn:text-sm cn:font-medium cn:whitespace-nowrap cn:transition-shadow cn:focus-visible:ring-3 cn:focus-visible:outline-1 cn:disabled:pointer-events-none cn:disabled:opacity-50 cn:data-[state=active]:shadow-sm cn:[&_svg]:pointer-events-none cn:[&_svg]:shrink-0 cn:[&_svg:not([class*='size-'])]:size-4`,
      props.class,
    )"
    v-bind="forwardedProps"
  >
    <slot />
  </TabsTrigger>
</template>
