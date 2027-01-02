import type { VariantProps } from "class-variance-authority"
import { cva } from "class-variance-authority"

export { default as Badge } from "./Badge.vue"

export const badgeVariants = cva(
  "cn:inline-flex cn:items-center cn:justify-center cn:rounded-full cn:border cn:px-2 cn:py-0.5 cn:text-xs cn:font-medium cn:w-fit cn:whitespace-nowrap cn:shrink-0 cn:[&>svg]:size-3 cn:gap-1 cn:[&>svg]:pointer-events-none cn:focus-visible:border-ring cn:focus-visible:ring-ring/50 cn:focus-visible:ring-3 cn:aria-invalid:ring-destructive/20 cn:dark:aria-invalid:ring-destructive/40 cn:aria-invalid:border-destructive cn:transition-shadow cn:overflow-hidden",
  {
    variants: {
      variant: {
        default:
          "cn:border-transparent cn:bg-primary cn:text-primary-foreground cn:[a&]:hover:bg-primary/90",
        secondary:
          "cn:border-transparent cn:bg-secondary cn:text-secondary-foreground cn:[a&]:hover:bg-secondary/90",
        destructive:
         "cn:border-transparent cn:bg-destructive cn:text-white cn:[a&]:hover:bg-destructive/90 cn:focus-visible:ring-destructive/20 cn:dark:focus-visible:ring-destructive/40 cn:dark:bg-destructive/60",
        outline:
          "cn:text-foreground cn:[a&]:hover:bg-accent cn:[a&]:hover:text-accent-foreground",
      },
    },
    defaultVariants: {
      variant: "default",
    },
  },
)
export type BadgeVariants = VariantProps<typeof badgeVariants>
