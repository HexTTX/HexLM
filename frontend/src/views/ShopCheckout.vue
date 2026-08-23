/******************************************************************************
 *  File: frontend/src/views/ShopCheckout.vue
 *  Description: Vue component ShopCheckout for ShopCheckout, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-16
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { ArrowLeft } from 'lucide-vue-next'
import { useRoute, useRouter } from 'vue-router'
import { Button } from '@/components/ui/button'
import ShopShell from '@/components/shop/ShopShell.vue'
import ShopCheckoutCard from './ShopCheckoutCard.vue'
const route = useRoute()
const router = useRouter()
function returnToShop(): void {
  const routeShopKey = typeof route.params.shopKey === 'string' ? route.params.shopKey : ''
  const queryShopKey = typeof route.query.shop_key === 'string' ? route.query.shop_key : ''
  const shopKey = routeShopKey || queryShopKey
  const filter = typeof route.query.filter === 'string' ? route.query.filter : ''
  if (shopKey) {
    router.push({ path: `/shop/${encodeURIComponent(shopKey)}`, query: filter ? { filter } : undefined }).catch(() => undefined)
    return
  }
  const appId = typeof route.query.app_id === 'string' ? route.query.app_id : ''
  router.push({ path: '/shop', query: { ...(appId ? { app_id: appId } : {}), ...(filter ? { filter } : {}) } }).catch(() => undefined)
}
</script>

<template>
  <ShopShell
    page-test-id="shop-checkout-page"
    header-test-id="shop-checkout-header"
    brand-clickable
    content-class="[scrollbar-gutter:stable_both-edges] py-4 sm:py-6"
    @brand-click="returnToShop"
  >
    <template #header-actions>
      <Button variant="ghost" size="sm" class="h-9 gap-1.5 px-2 max-[359px]:w-9 max-[359px]:px-0" @click="returnToShop">
        <ArrowLeft class="h-4 w-4 shrink-0" aria-hidden="true" />
        <span class="max-[359px]:sr-only">返回商城</span>
      </Button>
    </template>
    <template #default="{ surfaceStyle }">
      <div class="relative left-1/2 flex min-h-0 w-screen max-w-[1320px] shrink-0 -translate-x-1/2 flex-col px-4">
        <ShopCheckoutCard :style="surfaceStyle" />
      </div>
    </template>
  </ShopShell>
</template>
