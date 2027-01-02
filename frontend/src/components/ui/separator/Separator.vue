<script setup lang="ts">
import type { SeparatorProps } from "reka-ui"
import type { HTMLAttributes } from "vue"
import { reactiveOmit } from "@vueuse/core"
import { cn } from "@/lib/utils"
import { Separator } from "reka-ui"

const props = withDefaults(defineProps<
  SeparatorProps & { class?: HTMLAttributes["class"] }
>(), {
  orientation: "horizontal",
  decorative: true,
})

const delegatedProps = reactiveOmit(props, "class")
</script>

<template>
  <Separator
    data-slot="separator"
    v-bind="delegatedProps"
    :class="
      cn(
        'cn:bg-border cn:shrink-0 cn:data-[orientation=horizontal]:h-px cn:data-[orientation=horizontal]:w-full cn:data-[orientation=vertical]:h-full cn:data-[orientation=vertical]:w-px',
        props.class,
      )
    "
  />
</template>
