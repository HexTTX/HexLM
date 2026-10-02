/******************************************************************************
 *  File: frontend/src/App.vue
 *  Description: Vue component App for App, with script setup and template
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
import { computed, defineAsyncComponent } from 'vue'
import { useRoute } from 'vue-router'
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
// Buyers are not told about the console's backend; their pages say what failed themselves.
const route = useRoute()
const isBuyerPage = computed(() => route.meta.buyer === true)
</script>

<template>
  <BackendDownBanner v-if="!isBuyerPage" />
  <router-view></router-view>
  <Toast v-if="hasToasts" />
  <ConfirmDialog v-if="confirmOpen" />
</template>
