/******************************************************************************
 *  File: frontend/src/components/ui/dialog/DialogContent.vue
 *  Description: Vue component DialogContent for DialogContent, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import type { DialogContentEmits, DialogContentProps } from "reka-ui"
import type { HTMLAttributes } from "vue"
import { reactiveOmit } from "@vueuse/core"
import { X } from "lucide-vue-next"
import { useAttrs } from "vue"
import {
  DialogClose,
  DialogContent,
  DialogOverlay,
  DialogPortal,
  useForwardPropsEmits,
} from "reka-ui"
import { cn } from "@/lib/utils"

defineOptions({
  inheritAttrs: false,
})

// dismissible=false keeps a dialog open until the caller closes it: no close button, and Escape
// or a click outside does nothing. It is for dialogs that show something once, such as card
// numbers or a new password, where an accidental close loses it for good.
const props = withDefaults(defineProps<DialogContentProps & { class?: HTMLAttributes["class"]; dismissible?: boolean }>(), {
  dismissible: true,
})
const emits = defineEmits<DialogContentEmits>()
const attrs = useAttrs()

const delegatedProps = reactiveOmit(props, "class", "dismissible")

const forwarded = useForwardPropsEmits(delegatedProps, emits)

function blockDismiss(event: Event) {
  if (!props.dismissible) event.preventDefault()
}
</script>

<template>
  <DialogPortal>
    <DialogOverlay
      class="fixed inset-0 z-modal-backdrop bg-background/80 backdrop-blur-sm data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0"
    />
    <DialogContent
      v-bind="{ ...forwarded, ...attrs }"
      @escape-key-down="blockDismiss"
      @interact-outside="blockDismiss"
      :class="
        cn(
          'fixed left-1/2 top-1/2 z-modal grid w-[calc(100vw-1rem)] max-w-lg max-h-[calc(100dvh-1rem)] -translate-x-1/2 -translate-y-1/2 gap-4 overflow-y-auto border border-border/80 bg-popover/95 p-4 text-popover-foreground shadow-2xl shadow-black/10 backdrop-blur-md duration-200 data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 data-[state=closed]:slide-out-to-left-1/2 data-[state=closed]:slide-out-to-top-[48%] data-[state=open]:slide-in-from-left-1/2 data-[state=open]:slide-in-from-top-[48%] sm:w-full sm:rounded-lg sm:p-6',
          props.class,
        )"
    >
      <slot />

      <DialogClose
        v-if="dismissible"
        class="absolute right-4 top-4 rounded-md p-0.5 text-muted-foreground opacity-70 ring-offset-background transition-colors hover:bg-muted hover:text-foreground hover:opacity-100 focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2 disabled:pointer-events-none data-[state=open]:bg-accent data-[state=open]:text-muted-foreground"
      >
        <X class="w-4 h-4" />
        <span class="sr-only">Close</span>
      </DialogClose>
    </DialogContent>
  </DialogPortal>
</template>
