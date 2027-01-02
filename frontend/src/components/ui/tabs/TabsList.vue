<script setup lang="ts">
import type { TabsListProps } from "reka-ui"
import type { HTMLAttributes } from "vue"
import { reactiveOmit } from "@vueuse/core"
import { cn } from "@/lib/utils"
import { TabsList } from "reka-ui"

const props = defineProps<TabsListProps & { class?: HTMLAttributes["class"] }>()

const delegatedProps = reactiveOmit(props, "class")
</script>

<template>
  <TabsList
    data-slot="tabs-list"
    v-bind="delegatedProps"
    :class="cn(
      'cn:bg-muted cn:text-muted-foreground cn:inline-flex cn:h-9 cn:w-fit cn:items-center cn:justify-center cn:rounded-lg cn:p-0.75',
      props.class,
    )"
  >
    <slot />
  </TabsList>
</template>
