<script setup lang="ts">
import { computed, useAttrs, useSlots } from 'vue'
import { RefreshCw } from 'lucide-vue-next'
import { TooltipButton } from '@/components/ui/button'
import { useAdminViewport } from '@/composables/useAdminViewport'
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability'

interface Props {
  label: string
  loading?: boolean
  disabled?: boolean
}

withDefaults(defineProps<Props>(), {
  loading: false,
  disabled: false,
})

defineOptions({ inheritAttrs: false })

const emit = defineEmits<{
  refresh: []
}>()

const attrs = useAttrs()
const slots = useSlots()
const { isCompactDesktopViewport } = useAdminViewport()
const { hasAppHeaderActions, hasPageHeaderActions } = useTeleportTargetAvailability()
const hasDefaultSlot = computed(() => Boolean(slots.default))
</script>

<template>
  <Teleport
    v-if="!isCompactDesktopViewport && hasPageHeaderActions && hasDefaultSlot"
    to="#page-header-actions"
    defer
  >
    <slot />
  </Teleport>

  <Teleport v-if="isCompactDesktopViewport && hasAppHeaderActions" to="#app-header-actions" defer>
    <TooltipButton
      v-bind="attrs"
      :label="label"
      variant="ghost"
      size="icon"
      :disabled="loading || disabled"
      @click="emit('refresh')"
    >
      <RefreshCw class="h-3.5 w-3.5" :class="{ 'animate-spin': loading }" />
    </TooltipButton>
  </Teleport>
</template>
