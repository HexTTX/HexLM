<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import { useToast } from '@/composables/useToast'
import { useConfirm } from '@/composables/useConfirm'
import { useBackendHealth } from '@/composables/useBackendHealth'

const Toast = defineAsyncComponent(() => import('@/components/ui/toast/Toast.vue'))
const ConfirmDialog = defineAsyncComponent(() => import('@/components/ui/confirm/ConfirmDialog.vue'))
const BackendDownBanner = defineAsyncComponent(() => import('@/components/BackendDownBanner.vue'))

const { toasts } = useToast()
const { isOpen: confirmOpen } = useConfirm()

useBackendHealth()

const hasToasts = computed(() => toasts.value.length > 0)
</script>

<template>
  <BackendDownBanner />
  <router-view></router-view>
  <Toast v-if="hasToasts" />
  <ConfirmDialog v-if="confirmOpen" />
</template>
