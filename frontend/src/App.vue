<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import { useToast } from '@/composables/useToast'
import { useConfirm } from '@/composables/useConfirm'

const Toast = defineAsyncComponent(() => import('@/components/ui/toast/Toast.vue'))
const ConfirmDialog = defineAsyncComponent(() => import('@/components/ui/confirm/ConfirmDialog.vue'))

const { toasts } = useToast()
const { isOpen: confirmOpen } = useConfirm()

const hasToasts = computed(() => toasts.value.length > 0)
</script>

<template>
  <router-view></router-view>
  <Toast v-if="hasToasts" />
  <ConfirmDialog v-if="confirmOpen" />
</template>
