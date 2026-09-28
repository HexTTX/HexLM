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
// showClose=false drops only the corner close button, for dialogs that put their own close
// control in their header; Escape and a click outside still close them.
const props = withDefaults(defineProps<DialogContentProps & { class?: HTMLAttributes["class"]; dismissible?: boolean; showClose?: boolean }>(), {
  dismissible: true,
  showClose: true,
})
const emits = defineEmits<DialogContentEmits>()
const attrs = useAttrs()

const delegatedProps = reactiveOmit(props, "class", "dismissible", "showClose")

const forwarded = useForwardPropsEmits(delegatedProps, emits)

function blockDismiss(event: Event) {
  if (!props.dismissible) event.preventDefault()
}

// A form dialog's header close button (DialogHeaderRow) comes first in the DOM, but the dialog
// opens on its first field instead; the close button is then reached last by Tab, after the
// footer buttons, because the focus trap wraps from the last element to the first. Dialogs that
// set their own initial focus prevent the event first and are left alone.
function isTabbable(element: HTMLElement, container: HTMLElement) {
  const disabled = (element as HTMLButtonElement).disabled
  const hiddenInput = element instanceof HTMLInputElement && element.type === "hidden"
  if (disabled || element.hidden || hiddenInput || element.tabIndex < 0) return false
  if (getComputedStyle(element).visibility === "hidden") return false
  for (let node: HTMLElement | null = element; node && node !== container; node = node.parentElement) {
    if (getComputedStyle(node).display === "none") return false
  }
  return true
}

function focusFirstField(event: Event) {
  const container = event.target as HTMLElement | null
  if (event.defaultPrevented || !container?.querySelector("[data-dialog-header-close]")) return
  event.preventDefault()
  const candidates = Array.from(container.querySelectorAll<HTMLElement>("*"))
    .filter(element => isTabbable(element, container))
  const first = candidates.find(element => !element.hasAttribute("data-dialog-header-close")) ?? candidates[0] ?? container
  first.focus({ preventScroll: true })
  if (first instanceof HTMLInputElement) first.select()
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
      @open-auto-focus="focusFirstField"
      :class="
        cn(
          'fixed left-1/2 top-1/2 z-modal grid w-[calc(100vw-1rem)] max-w-lg max-h-[calc(100dvh-1rem)] -translate-x-1/2 -translate-y-1/2 gap-4 overflow-y-auto border border-border/80 bg-popover/95 p-4 text-popover-foreground shadow-2xl shadow-black/10 backdrop-blur-md duration-200 data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 data-[state=closed]:slide-out-to-left-1/2 data-[state=closed]:slide-out-to-top-[48%] data-[state=open]:slide-in-from-left-1/2 data-[state=open]:slide-in-from-top-[48%] sm:w-full sm:rounded-lg sm:p-6',
          props.class,
        )"
    >
      <slot />

      <DialogClose
        v-if="dismissible && showClose"
        class="absolute right-4 top-4 rounded-md p-0.5 text-muted-foreground opacity-70 ring-offset-background transition-colors hover:bg-muted hover:text-foreground hover:opacity-100 focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2 disabled:pointer-events-none data-[state=open]:bg-accent data-[state=open]:text-muted-foreground"
      >
        <X class="w-4 h-4" />
        <span class="sr-only">Close</span>
      </DialogClose>
    </DialogContent>
  </DialogPortal>
</template>
