/******************************************************************************
 *  File: frontend/src/views/market/OrderList.vue
 *  Description: Vue component OrderList for OrderList, with script setup and template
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

﻿<template>
    <ModuleDisabledState
        v-if="moduleLoading || moduleDisabled"
        :loading="moduleLoading"
        :disabled="moduleDisabled"
        title="商城功能已禁用"
        description="当前应用的商城功能未启用。如需使用订单管理功能，请前往应用配置中开启「商城」选项。"
        @configure="goToAppConfig"
    />

    <!-- 正常内容 -->
  <div v-else data-testid="order-list-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

    <!-- Teleport 按钮和帮助到 Tabs 右侧 -->
    <Teleport to="#page-header-actions">
      <div class="flex items-center gap-2">
        <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="exportOrders" :disabled="orders.length === 0">
          <Download class="w-3.5 h-3.5 mr-1.5" /> 导出
        </Button>
      </div>
    </Teleport>

    <Teleport v-if="hasAppFilterActions && appStore.currentAppId" to="#app-filter-actions" defer>
      <Button
        data-testid="order-mobile-export-button"
        variant="outline"
        size="icon"
        class="app-control-panel h-8 w-8 !flex-none sm:hidden"
        aria-label="导出交易订单"
        :disabled="orders.length === 0"
        @click="exportOrders"
      >
        <Download class="w-3.5 h-3.5" />
      </Button>
    </Teleport>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
      <TooltipButton label="交易订单说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
        <Lightbulb class="w-4 h-4" />
        <span class="sr-only">交易订单说明</span>
      </TooltipButton>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="order-list-header-refresh" label="刷新交易订单" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshOrders">
      <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshOrders" :disabled="isRefreshing || !appStore.currentAppId">
        <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
      </Button>
    </CompactDesktopRefreshButton>

    <!-- 筛选和搜索 -->
    <ListSearchToolbar
      v-model="searchQuery"
      search-id="order-search"
      search-label="搜索订单"
      search-placeholder="搜索订单号、用户名..."
      :disabled="!appStore.currentAppId"
      filter-variant="tabs"
      mobile-inline-controls
    >
      <template #filters>
        <Label id="order-status-filter-label" for="order-status-filter" class="sr-only">筛选订单状态</Label>
        <Select id="order-status-filter" :model-value="statusFilter" @update:model-value="value => statusFilter = value as OrderStatusFilter">
          <SelectTrigger
            id="order-status-filter-trigger"
            aria-labelledby="order-status-filter-label"
            data-testid="order-status-filter-select"
            class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
            aria-label="筛选订单状态"
            :disabled="!appStore.currentAppId"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent align="end" :class="['min-w-0', 'sm:min-w-32']">
            <SelectItem v-for="opt in statusOptions" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </SelectItem>
          </SelectContent>
        </Select>
        <FilterTabs
          :model-value="statusFilter"
          :options="orderQuickStatusOptions"
          ariaLabel="筛选订单状态"
          test-id="order-status-filter-tabs"
          option-test-id-prefix="order-status-filter-chip"
          class="hidden sm:inline-flex"
          :disabled="!appStore.currentAppId"
          @update:model-value="value => statusFilter = value as OrderStatusFilter"
        />
        <Label id="order-additional-status-filter-label" for="order-additional-status-filter" class="sr-only">更多订单状态</Label>
        <Select
          id="order-additional-status-filter"
          data-testid="order-additional-status-filter"
          :model-value="additionalStatusFilter"
          :disabled="!appStore.currentAppId"
          @update:model-value="updateAdditionalStatus"
        >
          <SelectTrigger
            id="order-additional-status-filter-trigger"
            aria-labelledby="order-additional-status-filter-label"
            data-testid="order-additional-status-filter-trigger"
            class="app-control-panel hidden h-9 w-28 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:flex"
          >
            <SelectValue placeholder="更多状态" />
          </SelectTrigger>
          <SelectContent align="end" class="min-w-28">
            <SelectItem v-for="opt in orderAdditionalStatusOptions" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </SelectItem>
          </SelectContent>
        </Select>
      </template>
    </ListSearchToolbar>

    <div
      :ref="orderListScrollbarAlignment.setScrollContainer"
      data-testid="order-list-list-scroll"
      class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
    >
    <div :ref="orderListScrollbarAlignment.setContentContainer" data-testid="order-list-content" class="space-y-3 md:space-y-4">
    <!-- 加载状态 -->
    <ListLoadingState v-if="loading" />

    <ListEmptyState v-else-if="!appStore.currentAppId" :icon="ShoppingCart" message="暂无订单数据，请先创建应用" />

    <ListErrorState
      v-else-if="loadError && orders.length === 0"
      title="订单列表暂时不可用"
      :message="loadError"
      @retry="loadOrders"
    />

    <ListEmptyState v-else-if="orders.length === 0" :icon="ShoppingCart" message="暂无订单数据" compact />

    <!-- 订单列表 -->
    <div v-else class="space-y-4">
      <StaleDataAlert
        v-if="loadError"
        title="当前显示的是上次成功加载的订单列表"
        :message="loadError"
        @retry="refreshOrders"
      />

      <div v-if="!isDesktopListViewport" class="space-y-3 sm:hidden">
        <div v-for="order in orders" :key="order.id" class="app-content-panel overflow-hidden rounded-xl border border-border p-3" :aria-expanded="expandedMobileOrderId === order.id" @click="toggleMobileOrder(order.id)">
          <div class="flex min-w-0 items-start gap-3">
            <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg" :class="getOrderTypeStyle(order.product_type).bg"><component :is="getOrderTypeStyle(order.product_type).icon" class="h-4 w-4" :class="getOrderTypeStyle(order.product_type).text" /></div>
            <div class="min-w-0 flex-1"><div class="flex min-w-0 items-center justify-between gap-2"><p class="truncate font-mono text-sm font-medium">{{ order.order_no }}</p><Badge class="shrink-0" :class="getStatusStyle(order.status)">{{ getStatusLabel(order.status) }}</Badge></div><div class="mt-2 flex items-center justify-end text-xs"><b>¥{{ (order.amount ?? order.total_amount ?? 0).toFixed(2) }}</b></div></div>
          </div>
          <div v-if="expandedMobileOrderId === order.id" class="mt-3 grid grid-cols-2 gap-2 rounded-md bg-background/35 px-2.5 py-2 text-xs text-muted-foreground"><span class="truncate">{{ order.product_name }} x{{ order.quantity }}</span><span class="truncate text-right">{{ getPaymentLabel(order.payment_method) }}</span><span class="truncate">来源 {{ getOrderSourceLabel(order.source) }}</span><span class="truncate text-right">{{ formatDateTime(order.created_at) }}</span><span v-if="isShopOrder(order) && (order.fulfillment?.status || order.notifications?.delivery)" class="col-span-2 truncate"><template v-if="order.fulfillment?.status">履约 {{ getFulfillmentLabel(order) }}</template><template v-if="order.fulfillment?.status && order.notifications?.delivery"> · </template><template v-if="order.notifications?.delivery">邮件 {{ getNotificationLabel(order.notifications.delivery) }}</template></span><span v-if="(order.discount ?? order.discount_amount ?? 0) > 0" class="text-green-500">优惠 ¥{{ (order.discount ?? order.discount_amount ?? 0).toFixed(2) }}</span></div>
        </div>
      </div>
      <div v-if="isDesktopListViewport" class="app-content-panel hidden overflow-hidden rounded-xl border border-border bg-card sm:block">
        <div ref="orderDesktopGridContainerRef" data-testid="order-desktop-grid-container" class="divide-y">
        <div v-for="order in orders" :key="order.id" data-testid="order-desktop-row" :aria-expanded="expandedDesktopOrderId === order.id" :style="orderDesktopGridStyle" class="group hidden cursor-pointer items-center transition-colors hover:bg-muted/30 sm:grid sm:grid-cols-[minmax(0,1.35fr)_120px_minmax(130px,.8fr)_92px_128px_84px_110px_112px] sm:py-0" @click="toggleDesktopOrder(order.id)">
          <div class="min-w-0 px-3 py-2"><p class="truncate font-mono text-sm font-semibold text-foreground">{{ order.order_no }}</p><p class="mt-0.5 truncate text-[10px] text-muted-foreground">{{ getOrderSourceLabel(order.source) }}</p></div>
          <div class="min-w-0 truncate border-l border-border/60 px-2 py-2 text-center text-sm text-foreground">{{ order.username }}</div>
          <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center"><p class="truncate text-sm text-foreground">{{ order.product_name }}</p><p class="text-[10px] text-muted-foreground">{{ order.is_unlimited_points ? '无上 · ' : order.is_permanent ? '永久 · ' : '' }}x{{ order.quantity }}</p></div>
          <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center"><p class="truncate text-sm font-semibold text-foreground">¥{{ (order.amount ?? order.total_amount ?? 0).toFixed(2) }}</p><p class="truncate text-[10px] text-muted-foreground">{{ (order.discount ?? order.discount_amount ?? 0) > 0 ? `优惠 ¥${(order.discount ?? order.discount_amount ?? 0).toFixed(2)}` : '实付' }}</p></div>
          <div class="flex min-w-0 items-center justify-center gap-1 border-l border-border/60 px-2 py-2 text-xs text-muted-foreground"><component :is="getPaymentIcon(order.payment_method)" class="h-3.5 w-3.5 shrink-0" /><span class="min-w-0 truncate">{{ getPaymentLabel(order.payment_method) }}</span></div>
          <div data-testid="order-desktop-status" class="flex min-w-0 flex-col items-center justify-center gap-1 border-l border-border/60 py-2"><Badge :class="cn('h-5 shrink-0 text-[10px]', getStatusStyle(order.status))">{{ getStatusLabel(order.status) }}</Badge><template v-if="isShopOrder(order) && isWideDesktopViewport"><span v-if="order.fulfillment?.status" class="block w-full max-w-full truncate text-center text-[10px] text-muted-foreground">{{ getFulfillmentLabel(order) }}</span><span v-if="order.notifications?.delivery" class="block w-full max-w-full truncate text-center text-[10px] text-muted-foreground">邮件 {{ getNotificationLabel(order.notifications.delivery) }}</span></template></div>
          <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center text-[10px] text-muted-foreground">{{ formatDateTime(order.created_at) }}</div>
          <div data-testid="order-desktop-actions" class="flex min-w-0 items-center justify-end gap-1 border-l border-border px-2 py-2" @click.stop><DropdownMenu><TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8"><MoreHorizontal class="w-4 h-4" /></TooltipDropdownMenuTriggerButton><DropdownMenuContent align="end"><DropdownMenuItem @click="viewOrderDetail(order)"><Eye class="w-4 h-4 mr-2" /> 查看详情</DropdownMenuItem><DropdownMenuItem v-if="!isAgent && order.status === 'paid'" :disabled="isDeliveringOrder(order.id)" @click="deliverOrder(order)"><Loader2 v-if="isDeliveringOrder(order.id)" class="w-4 h-4 mr-2 animate-spin" /><Send v-else class="w-4 h-4 mr-2" />{{ deliveryActionLabel(order) }}</DropdownMenuItem><DropdownMenuItem v-if="!isAgent && canResendNotification(order, 'order.delivered')" :disabled="isResendingNotification(order.id)" @click="resendShopNotification(order, 'order.delivered')"><RefreshCw class="w-4 h-4 mr-2" />重发发货通知</DropdownMenuItem><DropdownMenuItem v-if="!isAgent && canResendNotification(order, 'order.refunded')" :disabled="isResendingNotification(order.id)" @click="resendShopNotification(order, 'order.refunded')"><RefreshCw class="w-4 h-4 mr-2" />重发退款通知</DropdownMenuItem><DropdownMenuItem v-if="!isAgent && canResendNotification(order, 'order.refund_failed')" :disabled="isResendingNotification(order.id)" @click="resendShopNotification(order, 'order.refund_failed')"><RefreshCw class="w-4 h-4 mr-2" />重发退款异常通知</DropdownMenuItem><DropdownMenuItem v-if="!isAgent && canReconcileReceipt(order)" :disabled="isReconcilingReceipt(order.id)" @click="reconcileShopReceipt(order)"><RefreshCw class="w-4 h-4 mr-2" />核对付款收据</DropdownMenuItem><DropdownMenuItem v-if="!isAgent && isShopOrder(order) && order.fulfillment?.card_id" @click="revealShopOrderCard(order, 'view')"><Eye class="w-4 h-4 mr-2" />查看商城卡密</DropdownMenuItem><DropdownMenuItem v-if="!isAgent && isShopOrder(order) && order.fulfillment?.card_id" @click="revealShopOrderCard(order, 'copy')"><Copy class="w-4 h-4 mr-2" />复制商城卡密</DropdownMenuItem><DropdownMenuItem @click="copyOrderNo(order.order_no)"><Copy class="w-4 h-4 mr-2" />复制订单号</DropdownMenuItem></DropdownMenuContent></DropdownMenu><TooltipButton :label="expandedDesktopOrderId === order.id ? '收起详情' : '展开详情'" variant="ghost" size="icon" class="h-8 w-8" @click="toggleDesktopOrder(order.id)"><ChevronDown :class="cn('h-4 w-4 transition-transform', expandedDesktopOrderId === order.id && 'rotate-180')" /></TooltipButton></div>
          <div v-if="expandedDesktopOrderId === order.id" data-testid="order-desktop-details" :style="orderDesktopGridStyle" class="col-span-full hidden border-t border-border/60 bg-muted/10 py-2 text-xs text-muted-foreground sm:grid sm:grid-cols-[minmax(0,1.35fr)_120px_minmax(130px,.8fr)_92px_128px_84px_110px_112px]"><p class="min-w-0 truncate px-3"><span class="mr-1 text-muted-foreground/70">来源</span>{{ getOrderSourceLabel(order.source) }}</p><div aria-hidden="true" /><p class="min-w-0 truncate px-2 text-center"><span class="mr-1 text-muted-foreground/70">数量</span>{{ order.quantity }}</p><p class="min-w-0 truncate px-2 text-center"><span class="mr-1 text-muted-foreground/70">优惠</span>¥{{ (order.discount ?? order.discount_amount ?? 0).toFixed(2) }}</p><div aria-hidden="true" /><p v-if="isShopOrder(order) && !isWideDesktopViewport" class="min-w-0 truncate px-2 text-center">履约 {{ getFulfillmentLabel(order) }} · 邮件 {{ getNotificationLabel(order.notifications?.delivery) }}</p><div v-else aria-hidden="true" /><p v-if="isShopOrder(order)" class="min-w-0 truncate px-2 text-center">退款邮件 {{ getNotificationLabel(order.notifications?.refund) }}</p><div v-else aria-hidden="true" /><div aria-hidden="true" /></div>
        </div>
      </div>

      <!-- 分页 -->
      <div
        v-if="orders.length > 0"
        data-testid="order-list-pagination-bar"
        class="px-3 md:px-4 py-2 border-t border-border flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between"
      >
        <p class="text-xs text-muted-foreground">共 {{ total }} 条记录</p>
        <div class="flex gap-1.5">
          <Button
            data-testid="order-list-pagination-button"
            variant="outline"
            size="sm"
            class="h-7 px-2"
            :disabled="page <= 1"
            @click="page--; loadOrders()"
          >
            <ChevronLeft class="w-4 h-4" />
          </Button>
          <span class="flex items-center text-xs px-2">{{ page }} / {{ totalPages }}</span>
          <Button
            data-testid="order-list-pagination-button"
            variant="outline"
            size="sm"
            class="h-7 px-2"
            :disabled="page >= totalPages"
            @click="page++; loadOrders()"
          >
            <ChevronRight class="w-4 h-4" />
          </Button>
        </div>
      </div>
    </div>
    </div>
    </div>
    </div>

    <!-- 订单详情弹窗 -->
    <Dialog :open="showDetailDialog" @update:open="showDetailDialog = $event">
      <DialogContent class="max-w-2xl sm:max-w-[560px] sm:gap-4">
        <DialogHeader>
          <DialogTitle>订单详情</DialogTitle>
          <DialogDescription>订单号: {{ selectedOrder?.order_no }}</DialogDescription>
        </DialogHeader>
        <div v-if="selectedOrder" data-testid="order-detail-fields" class="grid grid-cols-2 gap-x-6 gap-y-2.5 border-t pt-3 text-sm">
          <div class="flex min-w-0 items-center justify-between gap-3"><span class="shrink-0 text-muted-foreground">用户名</span><span class="truncate">{{ selectedOrder.username }}</span></div>
          <div class="flex min-w-0 items-center justify-between gap-3"><span class="shrink-0 text-muted-foreground">创建时间</span><span class="truncate">{{ formatDateTime(selectedOrder.created_at) }}</span></div>
          <div class="flex min-w-0 items-center justify-between gap-3"><span class="shrink-0 text-muted-foreground">商品</span><span class="truncate">{{ selectedOrder.product_name }}{{ selectedOrder.is_unlimited_points ? ' · 无上' : selectedOrder.is_permanent ? ' · 永久' : '' }} x{{ selectedOrder.quantity }}</span></div>
          <div class="flex min-w-0 items-center justify-between gap-3"><span class="shrink-0 text-muted-foreground">支付方式</span><span class="truncate">{{ getPaymentLabel(selectedOrder.payment_method) }}</span></div>
          <template v-if="isShopOrder(selectedOrder)">
            <div class="flex min-w-0 items-center justify-between gap-3"><span class="shrink-0 text-muted-foreground">履约状态</span><span class="truncate">{{ getFulfillmentLabel(selectedOrder) }}</span></div>
          </template>
          <div class="flex min-w-0 items-center justify-between gap-3"><span class="shrink-0 text-muted-foreground">实付金额</span><span class="shrink-0 font-semibold text-foreground">¥{{ (selectedOrder.amount ?? selectedOrder.total_amount ?? 0).toFixed(2) }}</span></div>
          <template v-if="isShopOrder(selectedOrder)">
            <div class="flex min-w-0 items-center justify-between gap-3"><span class="shrink-0 text-muted-foreground">退款通知</span><span class="truncate">{{ getNotificationLabel(selectedOrder.notifications?.refund) }}</span></div>
            <div class="flex min-w-0 items-center justify-between gap-3"><span class="shrink-0 text-muted-foreground">发货通知</span><span class="truncate">{{ getNotificationLabel(selectedOrder.notifications?.delivery) }}</span></div>
            <div v-if="selectedOrder.receipt" class="flex min-w-0 items-center justify-between gap-3"><span class="shrink-0 text-muted-foreground">付款收据</span><span class="truncate">{{ selectedOrder.receipt.status }}</span></div>
          </template>
        </div>
        <DialogFooter class="gap-3 sm:border-t sm:pt-4" :class="showRefundReason ? 'flex-col sm:flex-row sm:items-end' : ''">
          <div v-if="showRefundReason" data-testid="order-refund-reason-field" class="w-full min-w-0 sm:mr-auto sm:max-w-[320px]">
            <Input id="order-refund-reason" v-model="refundReason" placeholder="请输入退款原因" aria-label="退款原因" autocomplete="off" />
          </div>
          <div class="flex shrink-0 items-center justify-end gap-2">
            <Button v-if="selectedOrder && canRequestRefund(selectedOrder)" :disabled="isRefundingOrder(selectedOrder.id)" @click="requestShopRefund(selectedOrder)"><Loader2 v-if="isRefundingOrder(selectedOrder.id)" class="mr-1.5 h-4 w-4 animate-spin" /><RotateCcw v-else class="mr-1.5 h-4 w-4" />申请退款</Button>
            <Button variant="outline" @click="showDetailDialog = false">关闭</Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <Dialog :open="showRevealedCardDialog" @update:open="showRevealedCardDialog = $event">
      <DialogContent class="max-w-[460px] sm:gap-4">
        <DialogHeader>
          <DialogTitle>商城卡密</DialogTitle>
          <DialogDescription>订单号: {{ revealedCardOrderNo }}</DialogDescription>
        </DialogHeader>
        <code class="block break-all rounded-md border border-border/60 bg-muted/20 p-3 font-mono text-sm text-foreground select-all">{{ revealedCardCode }}</code>
        <DialogFooter>
          <Button variant="outline" @click="showRevealedCardDialog = false">关闭</Button>
          <Button @click="copyRevealedCardCode"><Copy class="mr-1.5 h-4 w-4" />复制</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <!-- 帮助弹窗 -->
    <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
      <DialogContent class="max-w-[620px] sm:max-w-[500px] sm:gap-4">
        <DialogHeader>
          <DialogTitle class="flex items-center">
            <HelpCircle class="w-5 h-5 mr-2 text-primary" />
            {{ infoDialog.title }}
            <span v-if="infoDialog.paged" class="ml-2 text-xs text-muted-foreground font-normal">
              ({{ infoDialog.currentIndex + 1 }}/{{ infoDialog.content.length }})
            </span>
          </DialogTitle>
        </DialogHeader>
        <div class="space-y-4 text-sm text-muted-foreground sm:space-y-3">
          <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-0">
            <p class="min-h-[80px] whitespace-pre-line leading-relaxed">
              {{ infoDialog.content[infoDialog.currentIndex] }}
            </p>
            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
              功能说明
            </span>
          </div>
          <div v-if="infoDialog.paged && infoDialog.content.length > 1" class="flex items-center justify-between border-t pt-4">
            <Button v-if="infoDialog.currentIndex > 0" variant="ghost" size="sm" @click="infoDialog.currentIndex--" class="h-8 text-xs">
              <ChevronLeft class="w-4 h-4 mr-1" /> 上一条
            </Button>
            <div v-else></div>
            <Button v-if="infoDialog.currentIndex < infoDialog.content.length - 1" variant="ghost" size="sm" @click="infoDialog.currentIndex++" class="h-8 text-xs">
              下一条 <ChevronRight class="w-4 h-4 ml-1" />
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  </div>
</template>

<script setup lang="ts">
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { ref, computed, nextTick, onMounted, onUnmounted, watch, type Component } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import { Badge } from '@/components/ui/badge';
import { Label } from '@/components/ui/label';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import {
  ShoppingCart, RefreshCw, MoreHorizontal,
  Eye, Send, Copy, ChevronDown, ChevronLeft, ChevronRight, CreditCard, Wallet, Smartphone, Timer, Coins, Package,
  Download, Lightbulb, HelpCircle, Loader2, RotateCcw
} from 'lucide-vue-next';
import { useAppStore } from '@/stores/app';
import { useListViewport } from '@/composables/useListViewport';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useUserStore } from '@/stores/user';
import { formatDateTime } from '@/utils/formatters';
import { collectPagedCsvRows, downloadCsv } from '@/utils/pagedCsvExport';
import { useToast } from '@/composables/useToast';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { useModuleGate } from '@/composables/useModuleGate';
import type { Order } from '@/types';
import { orderStatusConfig, paymentMethodConfig } from '@/types';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';
import { getOrderSourceLabel } from '@/utils/displayLabels';

const toast = useToast();
const appStore = useAppStore();
const { isDesktopListViewport } = useListViewport();
const { isWideDesktopViewport } = useAdminViewport();
const orderListScrollbarAlignment = useScrollbarContentAlignment();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const userStore = useUserStore();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

// 判断是否为代理商
const isAgent = computed(() => userStore.user?.role === 'agent');

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
  disabledWhen: app => !app.market_enabled,
  configTab: 'trial',
  skipForAgent: true
});

// 数据状态
const orders = ref<Order[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
const total = ref(0);
const page = ref(1);
const pageSize = 20;


type QueryParamValue = string | number | boolean | null | undefined;
type QueryParams = Record<string, QueryParamValue>;

// 筛选
type OrderStatusFilter = 'all' | 'pending' | 'paid' | 'recharging' | 'delivered' | 'completed' | 'refunding' | 'refunded' | 'refund_failed' | 'cancelled';
type OrderStatusOption = { value: OrderStatusFilter; label: string };

const statusOptions: OrderStatusOption[] = [
  { value: 'all', label: '全部' },
  { value: 'pending', label: '待支付' },
  { value: 'paid', label: '待发货' },
  { value: 'recharging', label: '处理中' },
  { value: 'delivered', label: '已发货' },
  { value: 'completed', label: '已完成' },
  { value: 'refunding', label: '退款中' },
  { value: 'refunded', label: '已退款' },
  { value: 'refund_failed', label: '退款异常' },
  { value: 'cancelled', label: '已取消' },
];
const orderQuickStatusOptions: OrderStatusOption[] = [
  { value: 'all', label: '全部' },
  { value: 'paid', label: '待发货' },
  { value: 'refunding', label: '退款中' },
  { value: 'refund_failed', label: '退款异常' },
];
const orderAdditionalStatusOptions: OrderStatusOption[] = [
  { value: 'pending', label: '待支付' },
  { value: 'recharging', label: '处理中' },
  { value: 'delivered', label: '已发货' },
  { value: 'completed', label: '已完成' },
  { value: 'refunded', label: '已退款' },
  { value: 'cancelled', label: '已取消' },
];
const searchQuery = ref('');
const statusFilter = ref<OrderStatusFilter>('all');
const additionalStatusFilter = computed<OrderStatusFilter | undefined>(() => (
  orderAdditionalStatusOptions.some(option => option.value === statusFilter.value)
    ? statusFilter.value
    : undefined
));
const updateAdditionalStatus = (value: unknown) => {
  if (typeof value === 'string' && orderAdditionalStatusOptions.some(option => option.value === value)) {
    statusFilter.value = value as OrderStatusFilter;
  }
};
const expandedMobileOrderId = ref<string | null>(null);
const toggleMobileOrder = (orderId: string) => {
  expandedMobileOrderId.value = expandedMobileOrderId.value === orderId ? null : orderId;
};
const expandedDesktopOrderId = ref<string | null>(null);
const orderDesktopGridContainerRef = ref<HTMLElement | null>(null);
const orderDesktopGridStyle = ref<Record<string, string>>({});
let orderDesktopGridObserver: ResizeObserver | null = null;
let orderDesktopGridObservedTargets: HTMLElement[] = [];
let orderDesktopGridFrame: number | null = null;
const toggleDesktopOrder = (orderId: string) => {
  expandedDesktopOrderId.value = expandedDesktopOrderId.value === orderId ? null : orderId;
};

// 弹窗
const showDetailDialog = ref(false);
const selectedOrder = ref<Order | null>(null);
const defaultRefundReason = '管理员申请商城全额退款';
const showRefundReason = ref(false);
const refundReason = ref(defaultRefundReason);
const deliveringOrderIds = ref<Set<string>>(new Set());
const resendingNotificationOrderIds = ref<Set<string>>(new Set());
const reconcilingReceiptOrderIds = ref<Set<string>>(new Set());
const refundingOrderIds = ref<Set<string>>(new Set());
const revealedCardCode = ref('');
const revealedCardOrderNo = ref('');
const showRevealedCardDialog = ref(false);

const totalPages = computed(() => Math.ceil(total.value / pageSize));

const syncOrderDesktopGrid = () => {
  if (typeof window === 'undefined' || !isWideDesktopViewport.value || !orderDesktopGridContainerRef.value) {
    orderDesktopGridStyle.value = {};
    return;
  }

  const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
  const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
  const statusTabs = document.querySelector<HTMLElement>('[data-testid="order-status-filter-tabs"]');
  const additionalStatusTrigger = document.querySelector<HTMLElement>('[data-testid="order-additional-status-filter-trigger"]');
  if (!searchField || !filters || !statusTabs || !additionalStatusTrigger) return;

  const listRect = orderDesktopGridContainerRef.value.getBoundingClientRect();
  const firstDesktopRow = orderDesktopGridContainerRef.value.querySelector<HTMLElement>('[data-testid="order-desktop-row"]');
  const gridRect = firstDesktopRow?.getBoundingClientRect();
  const searchRect = searchField.getBoundingClientRect();
  const filterRect = filters.getBoundingClientRect();
  const statusTabsRect = statusTabs.getBoundingClientRect();
  const additionalStatusRect = additionalStatusTrigger.getBoundingClientRect();
  const controlsShareARow = [searchRect, filterRect, statusTabsRect, additionalStatusRect]
    .every(rect => Math.abs(searchRect.top - rect.top) <= 2);
  const contentRect = gridRect && gridRect.width > 0 ? gridRect : listRect;
  if (!controlsShareARow || contentRect.width === 0) return;

  const statusDivider = (searchRect.right + filterRect.left) / 2 - contentRect.left;
  const actionsDivider = (statusTabsRect.right + additionalStatusRect.left) / 2 - contentRect.left;
  const userWidth = 120;
  const productWidth = 130;
  const amountWidth = 92;
  const paymentWidth = 128;
  const statusWidth = 84;
  const primaryWidth = statusDivider - userWidth - productWidth - amountWidth - paymentWidth;
  const dateWidth = actionsDivider - statusDivider - statusWidth;
  const actionsWidth = contentRect.width - actionsDivider;
  if (primaryWidth < 180 || dateWidth < 96 || actionsWidth < 84) return;

  const roundWidth = (width: number) => Math.round(width * 100) / 100;
  orderDesktopGridStyle.value = {
    gridTemplateColumns: `${roundWidth(primaryWidth)}px ${userWidth}px ${productWidth}px ${amountWidth}px ${paymentWidth}px ${statusWidth}px ${dateWidth}px ${roundWidth(actionsWidth)}px`
  };
};

const scheduleOrderDesktopGridSync = () => {
  if (typeof window === 'undefined' || orderDesktopGridFrame !== null) return;
  orderDesktopGridFrame = window.requestAnimationFrame(() => {
    orderDesktopGridFrame = null;
    syncOrderDesktopGrid();
  });
};

const observeOrderDesktopGrid = () => {
  if (typeof window === 'undefined' || !isWideDesktopViewport.value || typeof ResizeObserver === 'undefined' || !orderDesktopGridContainerRef.value) return;

  const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
  const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
  const statusTabs = document.querySelector<HTMLElement>('[data-testid="order-status-filter-tabs"]');
  const additionalStatusTrigger = document.querySelector<HTMLElement>('[data-testid="order-additional-status-filter-trigger"]');
  if (!searchField || !filters || !statusTabs || !additionalStatusTrigger) return;

  const targets = [orderDesktopGridContainerRef.value, searchField, filters, statusTabs, additionalStatusTrigger];
  if (orderDesktopGridObserver && targets.every(target => orderDesktopGridObservedTargets.includes(target))) return;

  orderDesktopGridObserver?.disconnect();
  orderDesktopGridObservedTargets = targets;
  orderDesktopGridObserver = new ResizeObserver(() => {
    syncOrderDesktopGrid();
    scheduleOrderDesktopGridSync();
  });
  targets.forEach(target => orderDesktopGridObserver?.observe(target));
};

const syncAndObserveOrderDesktopGrid = () => {
  observeOrderDesktopGrid();
  syncOrderDesktopGrid();
  scheduleOrderDesktopGridSync();
};

// 加载订单
const loadOrders = async (refresh = false) => {
  const request = latestAppRequest.start();
  if (!request.appId) {
    orders.value = [];
    total.value = 0;
    loadError.value = '';
    loading.value = false;
    isRefreshing.value = false;
    return false;
  }

  const hadCachedItems = orders.value.length > 0;
  if (refresh && hadCachedItems) {
    isRefreshing.value = true;
  } else {
    loading.value = true;
    orders.value = [];
    total.value = 0;
  }
  loadError.value = '';
  try {
    const params: QueryParams = { page: page.value, page_size: pageSize };
    params.app_id = request.appId;
    if (statusFilter.value !== 'all') params.status = statusFilter.value;
    if (searchQuery.value.trim()) params.keyword = searchQuery.value.trim();

    const endpoint = isAgent.value ? '/agent/supply/orders' : '/market/orders';
    const res = await api.get(endpoint, { params });
    if (!request.isCurrent()) return false;
    orders.value = res.data.items || [];
    total.value = res.data.total || 0;
    return true;
  } catch (err: unknown) {
    if (!request.isCurrent()) return false;
    loadError.value = getErrorMessage(err, '加载订单失败，请稍后重试');
    toast.error(loadError.value);
    return false;
  } finally {
    if (request.isCurrent()) {
      loading.value = false;
      isRefreshing.value = false;
    }
  }
};


const refreshOrders = async () => {
  const loaded = await loadOrders(true);
  if (loaded) {
    toast.success('订单列表已刷新');
  }
};

// 监听
watch(() => appStore.currentAppId, () => { checkModuleStatus(); page.value = 1; loadOrders(); });

// 创建防抖版本的加载函数
const debouncedLoadOrders = useDebounceFn(() => {
    page.value = 1;
    loadOrders();
}, 300);

watch([statusFilter, searchQuery], () => { debouncedLoadOrders(); });

watch(orders, () => {
  void nextTick(syncAndObserveOrderDesktopGrid);
}, { flush: 'post' });

watch([moduleLoading, moduleDisabled], ([isLoading, isDisabled]) => {
  if (!isLoading && !isDisabled) {
    void nextTick(syncAndObserveOrderDesktopGrid);
  }
});

onMounted(() => {
  checkModuleStatus();
  loadOrders();
  window.addEventListener('resize', syncAndObserveOrderDesktopGrid);
  void nextTick(syncAndObserveOrderDesktopGrid);
});

onUnmounted(() => {
  window.removeEventListener('resize', syncAndObserveOrderDesktopGrid);
  orderDesktopGridObserver?.disconnect();
  orderDesktopGridObserver = null;
  orderDesktopGridObservedTargets = [];
  if (orderDesktopGridFrame !== null) {
    window.cancelAnimationFrame(orderDesktopGridFrame);
    orderDesktopGridFrame = null;
  }
});

// 工具函数
const getOrderTypeStyle = (type: string) => {
  const styles: Record<string, { bg: string; text: string; icon: Component }> = {
    time: { bg: 'bg-blue-500/10', text: 'text-blue-500', icon: Timer },
    points: { bg: 'bg-amber-500/10', text: 'text-amber-500', icon: Coins },
    combo: { bg: 'bg-purple-500/10', text: 'text-purple-500', icon: Package }
  };
  return styles[type] || { bg: 'bg-blue-500/10', text: 'text-blue-500', icon: Timer };
};

const getPaymentIcon = (method: string) => {
  const icons: Record<string, Component> = { alipay: Wallet, wechat: Smartphone, balance: Coins, card: CreditCard };
  return icons[method] || CreditCard;
};

const getPaymentLabel = (method: string): string => paymentMethodConfig[method as keyof typeof paymentMethodConfig]?.label || method || '-';
const getStatusLabel = (status: string): string => orderStatusConfig[status as keyof typeof orderStatusConfig]?.label || status;
const getStatusStyle = (status: string): string => {
  const config = orderStatusConfig[status as keyof typeof orderStatusConfig];
  return config ? `${config.bg} ${config.color}` : 'bg-muted text-muted-foreground';
};

const isShopOrder = (order: Order): boolean => Boolean(order.is_shop_order || order.source === 'shop');
const getFulfillmentLabel = (order: Order): string => {
  const status = order.fulfillment?.status;
  const labels: Record<string, string> = { pending: '待发货', processing: '发货中', delivered: '已发货', failed: '发货失败', manual_review: '待人工处理', cancelling: '撤销中', cancelled: '已取消', revoking: '撤销中', revoked: '已撤销' };
  return status ? labels[status] || status : '-';
};
const getNotificationLabel = (status?: string): string => {
  const labels: Record<string, string> = { pending: '待发送', sending: '发送中', sent: '已发送', failed: '待重试', manual_review: '发送异常' };
  return status ? labels[status] || status : '-';
};
const canRequestRefund = (order: Order): boolean => isShopOrder(order) && (order.status === 'paid' || order.status === 'delivered');
const canResendNotification = (order: Order, eventType: string): boolean => {
  if (!isShopOrder(order)) return false;
  if (eventType === 'order.delivered') return order.status === 'delivered' || order.status === 'completed';
  if (eventType === 'order.refunded') return order.status === 'refunded';
  return order.status === 'refund_failed';
};
const canReconcileReceipt = (order: Order): boolean => order.receipt?.status === 'pending' || order.receipt?.status === 'manual_review';
const deliveryActionLabel = (order: Order): string => (order.fulfillment?.status === 'failed' || order.fulfillment?.status === 'manual_review') ? '重试发货' : '立即发货';

const resetRefundRequest = () => {
  showRefundReason.value = false;
  refundReason.value = defaultRefundReason;
};

const viewOrderDetail = (order: Order) => {
  selectedOrder.value = order;
  resetRefundRequest();
  showDetailDialog.value = true;
};

const setOrderDelivery = (orderID: string, active: boolean) => {
  const next = new Set(deliveringOrderIds.value);
  if (active) {
    next.add(orderID);
  } else {
    next.delete(orderID);
  }
  deliveringOrderIds.value = next;
};

const isDeliveringOrder = (orderID: string) => deliveringOrderIds.value.has(orderID);
const isResendingNotification = (orderID: string) => resendingNotificationOrderIds.value.has(orderID);
const isReconcilingReceipt = (orderID: string) => reconcilingReceiptOrderIds.value.has(orderID);
const isRefundingOrder = (orderID: string) => refundingOrderIds.value.has(orderID);

const setPendingOrderAction = (target: typeof resendingNotificationOrderIds | typeof reconcilingReceiptOrderIds, orderID: string, active: boolean) => {
  const next = new Set(target.value);
  if (active) next.add(orderID);
  else next.delete(orderID);
  target.value = next;
};

const deliverOrder = async (order: Order) => {
  if (isDeliveringOrder(order.id)) return;
  setOrderDelivery(order.id, true);
  try {
    await api.post(`/market/orders/${order.id}/deliver`);
    order.status = 'delivered';
    toast.success('发货成功');
  } catch (err: unknown) {
    toast.error(getErrorMessage(err, '发货失败'));
  } finally {
    setOrderDelivery(order.id, false);
  }
};

const resendShopNotification = async (order: Order, eventType: string) => {
  if (isResendingNotification(order.id)) return;
  setPendingOrderAction(resendingNotificationOrderIds, order.id, true);
  try {
    await api.post(`/market/orders/${order.id}/notifications/resend`, { event_type: eventType });
    toast.success('通知重发任务已创建');
    await loadOrders(true);
  } catch (err: unknown) {
    toast.error(getErrorMessage(err, '创建通知重发任务失败'));
  } finally {
    setPendingOrderAction(resendingNotificationOrderIds, order.id, false);
  }
};

const reconcileShopReceipt = async (order: Order) => {
  if (isReconcilingReceipt(order.id)) return;
  setPendingOrderAction(reconcilingReceiptOrderIds, order.id, true);
  try {
    await api.post(`/market/orders/${order.id}/receipt/reconcile`);
    toast.success('付款收据已提交核对');
    await loadOrders(true);
  } catch (err: unknown) {
    toast.error(getErrorMessage(err, '付款收据核对失败'));
  } finally {
    setPendingOrderAction(reconcilingReceiptOrderIds, order.id, false);
  }
};

const requestShopRefund = async (order: Order) => {
  if (isRefundingOrder(order.id) || !canRequestRefund(order)) return;
  if (!showRefundReason.value) {
    showRefundReason.value = true;
    refundReason.value = defaultRefundReason;
    await nextTick();
    document.getElementById('order-refund-reason')?.focus();
    return;
  }
  const reason = refundReason.value.trim();
  if (!reason) {
    toast.warning('请输入退款原因');
    return;
  }
  const next = new Set(refundingOrderIds.value);
  next.add(order.id);
  refundingOrderIds.value = next;
  try {
    await api.post(`/market/orders/${order.id}/refund`, { amount: order.total_amount, currency: order.currency, amount_minor: order.total_amount_minor, reason: reason.trim() });
    order.status = 'refunding';
    toast.success('退款申请已提交');
    resetRefundRequest();
    await loadOrders(true);
  } catch (err: unknown) {
    toast.error(getErrorMessage(err, '退款申请失败'));
  } finally {
    const updated = new Set(refundingOrderIds.value);
    updated.delete(order.id);
    refundingOrderIds.value = updated;
  }
};

const revealShopOrderCard = async (order: Order, purpose: 'view' | 'copy') => {
  const cardID = order.fulfillment?.card_id;
  if (!cardID) return;
  try {
    const response = await api.post(`/license/cards/${cardID}/reveal`, { purpose });
    const code = String(response.data?.code || '');
    if (!code) throw new Error('商城卡密读取失败');
    if (purpose === 'copy') {
      await navigator.clipboard.writeText(code);
      toast.success('卡密已复制');
      return;
    }
    revealedCardCode.value = code;
    revealedCardOrderNo.value = order.order_no;
    showRevealedCardDialog.value = true;
  } catch (err: unknown) {
    toast.error(getErrorMessage(err, '读取商城卡密失败'));
  }
};

const copyRevealedCardCode = async () => {
  await navigator.clipboard.writeText(revealedCardCode.value);
  toast.success('卡密已复制');
};

const copyOrderNo = async (orderNo: string) => {
  await navigator.clipboard.writeText(orderNo);
  toast.success('已复制订单号');
};

// 导出订单列表
const exportOrders = async () => {
  try {
    const params: QueryParams = {};
    if (appStore.currentAppId) params.app_id = appStore.currentAppId;
    if (statusFilter.value !== 'all') params.status = statusFilter.value;
    if (searchQuery.value.trim()) params.keyword = searchQuery.value;

    const endpoint = isAgent.value ? '/agent/supply/orders' : '/market/orders';
    const headers = ['订单号', '用户名', '商品名称', '数量', '金额', '优惠', '支付方式', '状态', '来源', '创建时间'];
    const { rows, count } = await collectPagedCsvRows<Order>(
      async (page, pageSize) => {
        const res = await api.get(endpoint, { params: { ...params, page, page_size: pageSize } });
        return { items: res.data.items || [], total: res.data.total };
      },
      (order) => [
        order.order_no,
        order.username || '',
        order.product_name || '',
        order.quantity || 0,
        (order.amount ?? order.total_amount ?? 0).toFixed(2),
        (order.discount ?? order.discount_amount ?? 0).toFixed(2),
        getPaymentLabel(order.payment_method),
        getStatusLabel(order.status),
        getOrderSourceLabel(order.source),
        order.created_at || ''
      ],
    );

    downloadCsv(`订单列表_${new Date().toISOString().slice(0, 10)}.csv`, headers, rows);
    toast.success(`已导出 ${count} 条订单数据`);
  } catch (err: unknown) {
    toast.error(getErrorMessage(err, '导出失败'));
  }
};

// 帮助信息
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
  open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
  infoDialog.value = {
    open: true,
    title: '订单管理说明',
    content: [
      '【订单状态】\n• 待支付：用户下单未支付\n• 待发货：已支付待处理\n• 已发货：商品已发出\n• 退款中：用户申请退款',
      '【支付方式】支持支付宝、微信、余额、卡密等多种支付方式。',
      '【发货操作】订单支付成功后，点击「立即发货」完成订单。发货后会自动为用户充值时长或点数。',
      '【订单统计】顶部卡片显示今日订单数、今日收入、待发货数量等关键指标。',
      '【导出功能】可将订单数据导出为 CSV 格式，便于财务对账和数据分析。'
    ],
    paged: true,
    currentIndex: 0
  };
};
</script>
