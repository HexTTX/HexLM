<script setup lang="ts">
import { computed, onMounted, ref, useAttrs, useSlots } from 'vue'
import { RefreshCw } from 'lucide-vue-next'
import { TooltipButton } from '@/components/ui/button'
import { useAdminViewport } from '@/composables/useAdminViewport'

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
const hasPageHeaderActions = ref(
  typeof document !== 'undefined' && document.getElementById('page-header-actions') !== null,
)
const hasAppHeaderActions = ref(
  typeof document !== 'undefined' && document.getElementById('app-header-actions') !== null,
)
const hasDefaultSlot = computed(() => Boolean(slots.default))

function updateTeleportTargets() {
  if (typeof document === 'undefined') return

  hasPageHeaderActions.value = document.getElementById('page-header-actions') !== null
  hasAppHeaderActions.value = document.getElementById('app-header-actions') !== null
}

onMounted(() => {
  updateTeleportTargets()
})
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
      class="app-control-panel"
      :disabled="loading || disabled"
      @click="emit('refresh')"
    >
      <RefreshCw class="h-3.5 w-3.5" :class="{ 'animate-spin': loading }" />
    </TooltipButton>
  </Teleport>
</template>
