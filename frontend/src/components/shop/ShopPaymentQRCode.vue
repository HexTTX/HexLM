/******************************************************************************
 *  File: frontend/src/components/shop/ShopPaymentQRCode.vue
 *  Description: Vue component ShopPaymentQRCode for ShopPaymentQRCode, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-09
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { toDataURL } from 'qrcode'
import { Loader2 } from 'lucide-vue-next'

interface Props {
  value: string
  alt?: string
}

const props = withDefaults(defineProps<Props>(), {
  alt: '支付二维码',
})

const source = ref('')
const failed = ref(false)
let requestID = 0
let disposed = false

async function generate(value: string): Promise<void> {
  const currentRequest = ++requestID
  source.value = ''
  failed.value = false
  if (!value) return

  try {
    const dataURL = await toDataURL(value, {
      errorCorrectionLevel: 'M',
      margin: 1,
      width: 192,
    })
    if (disposed || currentRequest !== requestID) return
    source.value = dataURL
  } catch {
    if (disposed || currentRequest !== requestID) return
    failed.value = true
  }
}

watch(() => props.value, value => { void generate(value) }, { immediate: true })

onBeforeUnmount(() => {
  disposed = true
  requestID += 1
})
</script>

<template>
  <div class="flex min-h-48 items-center justify-center" aria-live="polite">
    <img v-if="source" :src="source" :alt="alt" class="size-48 rounded bg-white p-2" />
    <p v-else-if="failed" class="text-sm text-destructive">二维码生成失败，请刷新订单后重试。</p>
    <div v-else class="flex items-center gap-2 text-sm text-muted-foreground">
      <Loader2 class="h-4 w-4 animate-spin" aria-hidden="true" />
      正在生成支付二维码...
    </div>
  </div>
</template>
