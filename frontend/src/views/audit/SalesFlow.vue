/******************************************************************************
 *  File: frontend/src/views/audit/SalesFlow.vue
 *  Description: Vue component SalesFlow for SalesFlow, with script setup and template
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

<template>
  <div data-testid="sales-flow-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
    <Teleport to="#page-header-actions" defer>
      <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="exportData" :disabled="records.length === 0">
        <Download class="w-3.5 h-3.5 mr-1.5" /> 导出
      </Button>
    </Teleport>

    <Teleport v-if="hasAppFilterActions && appStore.currentAppId" to="#app-filter-actions" defer>
      <Button
        data-testid="sales-flow-mobile-export-button"
        variant="outline"
        size="icon"
        class="app-control-panel h-8 w-8 !flex-none sm:hidden"
        aria-label="导出销售流水"
        :disabled="records.length === 0"
        @click="exportData"
      >
        <Download class="w-3.5 h-3.5" />
      </Button>
    </Teleport>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
      <TooltipButton label="销售流水说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
        <Lightbulb class="w-4 h-4" />
        <span class="sr-only">销售流水说明</span>
      </TooltipButton>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="sales-flow-header-refresh" label="刷新销售流水" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshData">
      <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshData" :disabled="!appStore.currentAppId || isRefreshing">
        <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
      </Button>
    </CompactDesktopRefreshButton>

    <div class="flex flex-wrap items-stretch gap-2 sm:items-center" :class="{ 'opacity-50 pointer-events-none': !appStore.currentAppId }">
      <div class="relative min-w-0 flex-1 sm:min-w-[220px] sm:flex-1">
        <label for="sales-search" class="sr-only">搜索销售记录</label>
        <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          id="sales-search"
          aria-label="搜索销售记录"
          v-model="searchQuery"
          :placeholder="isAgent ? '搜索订单号或商品名...' : '搜索订单号、买家或商品名...'"
          class="app-control-panel h-9 pl-9"
          :disabled="!appStore.currentAppId"
        />
      </div>
      <div class="flex w-auto shrink-0 items-center gap-2 sm:w-auto">
        <label id="sales-flow-type-filter-label" for="sales-flow-type-filter" class="sr-only">筛选销售类型</label>
        <Select :model-value="typeFilter" @update:model-value="value => typeFilter = value as string">
          <SelectTrigger
            id="sales-flow-type-filter"
            data-testid="sales-flow-type-filter-select"
            class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
            aria-labelledby="sales-flow-type-filter-label"
            :disabled="!appStore.currentAppId"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent align="end" :class="['min-w-0', 'sm:min-w-32']">
            <SelectItem v-for="opt in filterOptions" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </SelectItem>
          </SelectContent>
        </Select>
        <FilterTabs
          :model-value="typeFilter"
          :options="filterOptions"
          ariaLabel="筛选销售类型"
          test-id="sales-flow-type-filter-tabs"
          option-test-id-prefix="sales-flow-type-filter-chip"
          class="hidden sm:inline-flex"
          :disabled="!appStore.currentAppId"
          @update:model-value="value => typeFilter = value"
        />
      </div>
      <div class="flex w-auto shrink-0 items-center gap-2 sm:w-auto">
        <label id="sales-flow-date-filter-label" for="sales-flow-date-filter" class="sr-only">筛选销售时间</label>
        <Select :model-value="dateRange" @update:model-value="value => dateRange = value as string">
          <SelectTrigger
            id="sales-flow-date-filter"
            data-testid="sales-flow-date-filter-select"
            class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
            aria-labelledby="sales-flow-date-filter-label"
            :disabled="!appStore.currentAppId"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent align="end" :class="['min-w-0', 'sm:min-w-32']">
            <SelectItem v-for="opt in dateOptions" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </SelectItem>
          </SelectContent>
        </Select>
        <FilterTabs
          :model-value="dateRange"
          :options="dateOptions"
          ariaLabel="筛选销售时间"
          test-id="sales-flow-date-filter-tabs"
          option-test-id-prefix="sales-flow-date-filter-chip"
          class="hidden sm:inline-flex"
          :disabled="!appStore.currentAppId"
          @update:model-value="value => dateRange = value"
        />
      </div>
    </div>

    <div :ref="salesFlowScrollbarAlignment.setScrollContainer" data-testid="sales-flow-list-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
    <div :ref="salesFlowScrollbarAlignment.setContentContainer" data-testid="sales-flow-content" class="space-y-3 md:space-y-4">
    <StaleDataAlert
      v-if="loadError && records.length > 0"
      title="当前显示的是上次成功加载的销售记录"
      :message="loadError"
      @retry="refreshData"
    />

    <ListEmptyState v-if="!appStore.currentAppId" :icon="Wallet" message="暂无销售记录，请先创建应用" compact />

    <div v-else-if="records.length > 0 && !isWideDesktopViewport" class="space-y-2 xl:hidden">
      <div
        v-for="record in records"
        :key="getRecordKey(record)"
        data-testid="sales-flow-mobile-card"
        class="app-content-panel overflow-hidden rounded-lg border border-border p-3 text-left transition-colors hover:bg-muted/30 xl:hidden"
        @click="toggleRecordDetail(record)"
      >
        <div class="sm:hidden">
        <template v-if="isAgent">
          <div class="flex min-w-0 items-start gap-2">
            <div class="min-w-0 flex-1">
              <p class="truncate font-mono text-sm font-medium text-foreground">{{ record.order_no }}</p>
            </div>
            <Badge class="shrink-0" :class="getStatusStyle(record.status)">{{ getStatusLabel(record.status) }}</Badge>
            <button
              type="button"
              data-testid="sales-flow-mobile-toggle-button"
              class="flex h-6 w-6 shrink-0 items-center justify-center text-muted-foreground transition-colors hover:text-foreground"
              :aria-expanded="expandedRecordKey === getRecordKey(record)"
              :aria-label="expandedRecordKey === getRecordKey(record) ? '收起销售详情' : '展开销售详情'"
              @click.stop="toggleRecordDetail(record)"
            >
              <ChevronDown class="h-4 w-4 transition-transform" :class="{ 'rotate-180': expandedRecordKey === getRecordKey(record) }" />
            </button>
          </div>
          <div data-testid="sales-flow-mobile-product-row" class="mt-1 flex w-full min-w-0 items-center justify-between gap-1">
            <p class="min-w-0 flex-1 truncate text-xs text-muted-foreground">{{ record.product_name || '-' }} · {{ getProductTypeLabel(record.product_type) }}</p>
            <TooltipButton data-testid="sales-flow-mobile-detail-button" label="查看完整详情" variant="ghost" size="icon" class="h-6 w-6 shrink-0" @click.stop="viewDetail(record)">
              <Eye class="h-3.5 w-3.5" />
            </TooltipButton>
          </div>
          <div class="mt-2 flex items-center justify-between gap-3">
            <p class="text-sm font-medium text-red-500">-¥{{ Number(record.total_price || 0).toFixed(2) }}</p>
            <p class="truncate text-xs text-muted-foreground">数量 {{ record.quantity || 0 }} / 单价 ¥{{ Number(record.unit_price || 0).toFixed(2) }}</p>
          </div>
          <p class="mt-2 text-xs text-muted-foreground">{{ formatDateTime(record.created_at) }}</p>

          <div v-if="expandedRecordKey === getRecordKey(record)" class="mt-3 space-y-3 border-t pt-3 text-xs">
            <div class="grid grid-cols-2 gap-x-3 gap-y-2">
              <div class="min-w-0">
                <p class="text-muted-foreground">备注</p>
                <p class="mt-0.5 break-words">{{ record.remark || record.admin_remark || '-' }}</p>
              </div>
              <div class="min-w-0">
                <p class="text-muted-foreground">完成时间</p>
                <p class="mt-0.5 truncate">{{ formatCompletedAt(record.completed_at) }}</p>
              </div>
              <div v-if="record.remark && record.admin_remark" class="col-span-2 min-w-0">
                <p class="text-muted-foreground">后台备注</p>
                <p class="mt-0.5 break-words">{{ record.admin_remark }}</p>
              </div>
            </div>
          </div>
        </template>

        <template v-else>
          <div class="flex min-w-0 items-start gap-2">
            <div class="min-w-0 flex-1">
              <p class="truncate font-mono text-sm font-medium text-foreground">{{ record.order_no || '-' }}</p>
            </div>
            <Badge class="shrink-0" :class="getStatusStyle(record.status)">{{ getStatusLabel(record.status) }}</Badge>
            <button
              type="button"
              data-testid="sales-flow-mobile-toggle-button"
              class="flex h-6 w-6 shrink-0 items-center justify-center text-muted-foreground transition-colors hover:text-foreground"
              :aria-expanded="expandedRecordKey === getRecordKey(record)"
              :aria-label="expandedRecordKey === getRecordKey(record) ? '收起销售详情' : '展开销售详情'"
              @click.stop="toggleRecordDetail(record)"
            >
              <ChevronDown class="h-4 w-4 transition-transform" :class="{ 'rotate-180': expandedRecordKey === getRecordKey(record) }" />
            </button>
          </div>
          <div data-testid="sales-flow-mobile-product-row" class="mt-1 flex w-full min-w-0 items-center justify-between gap-1">
            <p class="min-w-0 flex-1 truncate text-xs text-muted-foreground">{{ getOrderTypeLabel(record.order_type) }} · {{ record.product_name || '-' }}</p>
            <TooltipButton data-testid="sales-flow-mobile-detail-button" label="查看完整详情" variant="ghost" size="icon" class="h-6 w-6 shrink-0" @click.stop="viewDetail(record)">
              <Eye class="h-3.5 w-3.5" />
            </TooltipButton>
          </div>
          <div class="mt-2 flex min-w-0 items-center justify-between gap-3 text-xs">
            <span class="truncate text-muted-foreground">{{ record.buyer_name || '-' }} · {{ getPaymentLabel(record.payment_method, record.payment_channel) }}</span>
            <b class="shrink-0 text-sm text-green-500">¥{{ Number(record.amount || 0).toFixed(2) }}</b>
          </div>
          <div class="mt-1 flex min-w-0 justify-between gap-3 text-xs text-muted-foreground">
            <span class="truncate">利润 ¥{{ Number(record.profit || 0).toFixed(2) }} / 佣金 ¥{{ Number(record.commission || 0).toFixed(2) }}</span>
            <span class="shrink-0">{{ formatSaleTime(record) }}</span>
          </div>

          <div v-if="expandedRecordKey === getRecordKey(record)" class="mt-3 space-y-3 border-t pt-3 text-xs">
            <div class="grid grid-cols-2 gap-x-3 gap-y-2">
              <div class="min-w-0">
                <p class="text-muted-foreground">记录 ID</p>
                <p class="mt-0.5 truncate font-mono">{{ record.record_id || '-' }}</p>
              </div>
              <div class="min-w-0">
                <p class="text-muted-foreground">买家 ID</p>
                <p class="mt-0.5 truncate font-mono">{{ record.buyer_id || '-' }}</p>
              </div>
              <div class="col-span-2 min-w-0">
                <p class="text-muted-foreground">订单类型</p>
                <p class="mt-0.5">{{ getOrderTypeLabel(record.order_type) }}</p>
              </div>
            </div>
          </div>
        </template>
        </div>

        <template v-if="isAgent">
          <div data-testid="sales-flow-compact-agent-card" class="hidden sm:block xl:hidden">
            <div class="flex min-w-0 items-center gap-2">
              <p class="min-w-0 flex-1 truncate font-mono text-sm font-medium text-foreground">{{ record.order_no || '-' }}</p>
              <Badge class="shrink-0 whitespace-nowrap" :class="getStatusStyle(record.status)">{{ getStatusLabel(record.status) }}</Badge>
              <TooltipButton label="查看完整详情" variant="ghost" size="icon" class="h-6 w-6 shrink-0" @click.stop="viewDetail(record)">
                <Eye class="h-3.5 w-3.5" />
              </TooltipButton>
              <button
                type="button"
                class="flex h-6 w-6 shrink-0 items-center justify-center text-muted-foreground transition-colors hover:text-foreground"
                :aria-expanded="expandedRecordKey === getRecordKey(record)"
                :aria-label="expandedRecordKey === getRecordKey(record) ? '收起销售详情' : '展开销售详情'"
                @click.stop="toggleRecordDetail(record)"
              >
                <ChevronDown class="h-4 w-4 transition-transform" :class="{ 'rotate-180': expandedRecordKey === getRecordKey(record) }" />
              </button>
            </div>
            <div class="mt-2 grid grid-cols-2 gap-x-6 gap-y-1.5 text-xs">
              <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">商品</span><span class="min-w-0 flex-1 truncate text-right">{{ record.product_name || '-' }}</span></div>
              <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">类型</span><span class="min-w-0 flex-1 truncate text-right">{{ getProductTypeLabel(record.product_type) }}</span></div>
              <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">数量</span><span class="min-w-0 flex-1 truncate text-right">{{ record.quantity || 0 }}</span></div>
              <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">金额</span><span class="min-w-0 flex-1 truncate text-right font-medium text-red-500">-¥{{ Number(record.total_price || 0).toFixed(2) }}</span></div>
              <div class="col-span-2 flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">时间</span><span class="min-w-0 flex-1 truncate text-right">{{ formatDateTime(record.created_at) }}</span></div>
            </div>
            <div v-if="expandedRecordKey === getRecordKey(record)" class="mt-2 grid grid-cols-2 gap-x-6 gap-y-1.5 border-t pt-2 text-xs">
              <div class="col-span-2 flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">备注</span><span class="min-w-0 flex-1 truncate text-right">{{ record.remark || record.admin_remark || '-' }}</span></div>
              <div class="col-span-2 flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">完成时间</span><span class="min-w-0 flex-1 truncate text-right">{{ formatCompletedAt(record.completed_at) }}</span></div>
            </div>
          </div>
        </template>

        <template v-else>
          <div data-testid="sales-flow-compact-admin-card" class="hidden sm:block xl:hidden">
            <div class="flex min-w-0 items-center gap-2">
              <p class="min-w-0 flex-1 truncate font-mono text-sm font-medium text-foreground">{{ record.order_no || '-' }}</p>
              <Badge class="shrink-0 whitespace-nowrap" :class="getStatusStyle(record.status)">{{ getStatusLabel(record.status) }}</Badge>
              <TooltipButton label="查看完整详情" variant="ghost" size="icon" class="h-6 w-6 shrink-0" @click.stop="viewDetail(record)">
                <Eye class="h-3.5 w-3.5" />
              </TooltipButton>
              <button
                type="button"
                class="flex h-6 w-6 shrink-0 items-center justify-center text-muted-foreground transition-colors hover:text-foreground"
                :aria-expanded="expandedRecordKey === getRecordKey(record)"
                :aria-label="expandedRecordKey === getRecordKey(record) ? '收起销售详情' : '展开销售详情'"
                @click.stop="toggleRecordDetail(record)"
              >
                <ChevronDown class="h-4 w-4 transition-transform" :class="{ 'rotate-180': expandedRecordKey === getRecordKey(record) }" />
              </button>
            </div>
            <div class="mt-2 grid grid-cols-2 gap-x-6 gap-y-1.5 text-xs">
              <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">商品</span><span class="min-w-0 flex-1 truncate text-right">{{ getOrderTypeLabel(record.order_type) }} · {{ record.product_name || '-' }}</span></div>
              <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">买家</span><span class="min-w-0 flex-1 truncate text-right">{{ record.buyer_name || '-' }}</span></div>
              <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">支付</span><span class="min-w-0 flex-1 truncate text-right">{{ getPaymentLabel(record.payment_method, record.payment_channel) }}</span></div>
              <div data-testid="sales-flow-compact-admin-amount-row" class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">金额</span><span class="min-w-0 flex-1 truncate text-right font-medium text-green-500">¥{{ Number(record.amount || 0).toFixed(2) }}</span></div>
              <div class="col-span-2 flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">时间</span><span class="min-w-0 flex-1 truncate text-right">{{ formatSaleTime(record) }}</span></div>
            </div>
            <div v-if="expandedRecordKey === getRecordKey(record)" class="mt-2 grid grid-cols-2 gap-x-6 gap-y-1.5 border-t pt-2 text-xs">
              <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">记录 ID</span><span class="min-w-0 flex-1 truncate text-right font-mono">{{ record.record_id || '-' }}</span></div>
              <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">买家 ID</span><span class="min-w-0 flex-1 truncate text-right font-mono">{{ record.buyer_id || '-' }}</span></div>
            </div>
          </div>
        </template>
      </div>
    </div>
    <div v-else-if="records.length === 0 && !loading && !loadError" class="py-12 text-center text-sm text-muted-foreground xl:hidden">暂无销售记录<br /><span class="text-xs">当前筛选条件下没有销售记录</span></div>
    <div v-if="isWideDesktopViewport && (records.length > 0 || loading || loadError)" class="app-content-panel hidden border border-border rounded-xl overflow-hidden xl:block">
      <div class="overflow-x-auto">
        <table data-testid="sales-flow-desktop-table" class="w-full table-auto">
          <thead class="bg-muted/50">
            <tr v-if="isAgent">
              <th scope="col" class="px-2 py-2.5 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">订单号</th>
              <th scope="col" class="px-2 py-2.5 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">商品</th>
              <th scope="col" class="px-2 py-2.5 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">数量金额</th>
              <th scope="col" class="px-2 py-2.5 text-center text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">状态</th>
              <th scope="col" class="px-2 py-2.5 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">备注</th>
              <th scope="col" class="px-2 py-2.5 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">时间</th>
              <th scope="col" class="px-2 py-2.5 text-right text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">操作</th>
            </tr>
            <tr v-else>
              <th scope="col" class="px-2 py-2.5 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">记录</th>
              <th scope="col" class="px-2 py-2.5 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">订单号</th>
              <th scope="col" class="px-2 py-2.5 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">买家</th>
              <th scope="col" class="px-2 py-2.5 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">支付</th>
              <th scope="col" class="px-2 py-2.5 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">金额</th>
              <th scope="col" class="px-2 py-2.5 text-center text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">状态</th>
              <th scope="col" class="px-2 py-2.5 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">时间</th>
              <th scope="col" class="px-2 py-2.5 text-right text-xs font-medium text-muted-foreground uppercase tracking-wider xl:px-4 xl:py-3">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            <TableStatusRow v-if="loading" :col-span="isAgent ? 7 : 8" loading />
            <TableStatusRow
              v-else-if="loadError && records.length === 0"
              :col-span="isAgent ? 7 : 8"
              :icon="Wallet"
              title="销售记录加载失败"
              :message="loadError"
              padded
            >
              <Button variant="outline" size="sm" class="h-8 text-xs" @click="refreshData">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" />
                重新加载
              </Button>
            </TableStatusRow>
            <TableStatusRow
              v-else-if="records.length === 0"
              :col-span="isAgent ? 7 : 8"
              :icon="Wallet"
              title="暂无销售记录"
              message="当前筛选条件下没有销售记录"
              padded
            />

            <template v-else-if="isAgent">
              <tr v-for="record in records" :key="record.id || record.order_no" class="hover:bg-muted/30 transition-colors">
                <td class="px-2 py-3 xl:px-4 xl:py-4">
                  <p class="truncate text-sm font-medium text-foreground font-mono">{{ record.order_no }}</p>
                  <p class="truncate text-xs text-muted-foreground">#{{ record.id }}</p>
                </td>
                <td class="px-2 py-3 xl:px-4 xl:py-4">
                  <p class="truncate text-sm text-foreground">{{ record.product_name || '-' }}</p>
                  <p class="truncate text-xs text-muted-foreground">{{ getProductTypeLabel(record.product_type) }}</p>
                </td>
                <td class="px-2 py-3 xl:px-4 xl:py-4">
                  <p class="text-sm font-medium text-red-500">-¥{{ Number(record.total_price || 0).toFixed(2) }}</p>
                  <p class="hidden text-xs text-muted-foreground xl:block">数量 {{ record.quantity || 0 }} / 单价 ¥{{ Number(record.unit_price || 0).toFixed(2) }}</p>
                </td>
                <td class="px-2 py-3 text-center xl:px-4 xl:py-4">
                  <Badge class="whitespace-nowrap" :class="getStatusStyle(record.status)">{{ getStatusLabel(record.status) }}</Badge>
                </td>
                <td class="px-2 py-3 max-w-xs xl:px-4 xl:py-4">
                  <p class="text-sm text-foreground truncate">{{ record.remark || record.admin_remark || '-' }}</p>
                  <p v-if="record.admin_remark && record.remark" class="hidden text-xs text-muted-foreground truncate xl:block">后台: {{ record.admin_remark }}</p>
                </td>
                <td class="px-2 py-3 xl:px-4 xl:py-4">
                  <p class="whitespace-pre-line text-xs leading-5 text-foreground xl:whitespace-normal xl:text-sm">{{ formatDateTime(record.created_at).replace(' ', '\n') }}</p>
                  <p v-if="record.completed_at" class="hidden text-xs text-muted-foreground xl:block">完成 {{ formatDateTime(record.completed_at) }}</p>
                </td>
                <td class="px-2 py-3 text-right xl:px-4 xl:py-4">
                  <DropdownMenu>
                    <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8">
                      <MoreHorizontal class="w-4 h-4" />
                    </TooltipDropdownMenuTriggerButton>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem @click="viewDetail(record)">
                        <Eye class="w-4 h-4 mr-2" />
                        查看详情
                      </DropdownMenuItem>
                      <DropdownMenuItem @click="copyOrderNo(record.order_no)">
                        <Copy class="w-4 h-4 mr-2" />
                        复制单号
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem @click="exportSingle(record)">
                        <FileText class="w-4 h-4 mr-2" />
                        导出凭证
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </td>
              </tr>
            </template>

            <template v-else>
              <tr v-for="record in records" :key="record.record_id || record.order_no" class="hover:bg-muted/30 transition-colors">
                <td class="px-2 py-3 xl:px-4 xl:py-4">
                  <div class="flex min-w-0 items-center gap-2 xl:gap-3">
                    <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg xl:h-10 xl:w-10" :class="getOrderTypeStyle(record.order_type).bg">
                      <component :is="getOrderTypeStyle(record.order_type).icon" class="h-4 w-4 xl:h-5 xl:w-5" :class="getOrderTypeStyle(record.order_type).text" />
                    </div>
                    <div class="min-w-0">
                      <HoverTooltip :content="record.record_id">
                        <p class="truncate text-sm font-medium text-foreground font-mono">{{ record.record_id }}</p>
                      </HoverTooltip>
                      <p class="truncate text-xs text-muted-foreground">{{ getOrderTypeLabel(record.order_type) }}</p>
                    </div>
                  </div>
                </td>
                <td class="px-2 py-3 xl:px-4 xl:py-4">
                  <p class="truncate text-sm text-foreground font-mono">{{ record.order_no || '-' }}</p>
                  <p class="truncate text-xs text-muted-foreground">{{ record.product_name || '-' }}</p>
                </td>
                <td class="px-2 py-3 xl:px-4 xl:py-4">
                  <p class="truncate text-sm text-foreground">{{ record.buyer_name || '-' }}</p>
                  <p class="truncate text-xs text-muted-foreground">{{ record.buyer_id || '-' }}</p>
                </td>
                <td class="px-2 py-3 xl:px-4 xl:py-4">
                  <div class="flex min-w-0 items-center gap-1.5 xl:gap-2">
                    <component :is="getPaymentIcon(record.payment_method, record.payment_channel)" class="h-4 w-4 shrink-0 text-muted-foreground" />
                    <span class="min-w-0 truncate text-sm text-foreground">{{ getPaymentLabel(record.payment_method, record.payment_channel) }}</span>
                  </div>
                </td>
                <td class="px-2 py-3 xl:px-4 xl:py-4">
                  <p class="text-sm font-medium text-green-500">¥{{ Number(record.amount || 0).toFixed(2) }}</p>
                  <p class="hidden text-xs text-muted-foreground xl:block">利润 ¥{{ Number(record.profit || 0).toFixed(2) }} / 佣金 ¥{{ Number(record.commission || 0).toFixed(2) }}</p>
                </td>
                <td class="px-2 py-3 text-center xl:px-4 xl:py-4">
                  <Badge class="whitespace-nowrap" :class="getStatusStyle(record.status)">{{ getStatusLabel(record.status) }}</Badge>
                </td>
                <td class="px-2 py-3 xl:px-4 xl:py-4">
                  <p class="whitespace-pre-line text-xs leading-5 text-foreground xl:whitespace-normal xl:text-sm">{{ formatDateTime(record.paid_at || record.created_at).replace(' ', '\n') }}</p>
                </td>
                <td class="px-2 py-3 text-right xl:px-4 xl:py-4">
                  <DropdownMenu>
                    <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8">
                      <MoreHorizontal class="w-4 h-4" />
                    </TooltipDropdownMenuTriggerButton>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem @click="viewDetail(record)">
                        <Eye class="w-4 h-4 mr-2" />
                        查看详情
                      </DropdownMenuItem>
                      <DropdownMenuItem @click="copyOrderNo(record.order_no)">
                        <Copy class="w-4 h-4 mr-2" />
                        复制单号
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem @click="exportSingle(record)">
                        <FileText class="w-4 h-4 mr-2" />
                        导出凭证
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>

      <div
        v-if="records.length > 0"
        data-testid="sales-flow-pagination-bar"
        class="px-3 md:px-4 py-2 border-t border-border flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between"
      >
        <p class="text-xs text-muted-foreground">
          共 {{ totalRecords }} 条记录，当前第 {{ currentPage }} / {{ totalPages }} 页
        </p>
        <div class="flex gap-1.5">
          <Button
            data-testid="sales-flow-pagination-button"
            variant="outline"
            size="sm"
            class="h-7 px-2"
            :disabled="currentPage <= 1"
            @click="currentPage--"
          >
            <ChevronLeft class="w-4 h-4" />
          </Button>
          <Button
            data-testid="sales-flow-pagination-button"
            variant="outline"
            size="sm"
            class="h-7 px-2"
            :disabled="currentPage >= totalPages"
            @click="currentPage++"
          >
            <ChevronRight class="w-4 h-4" />
          </Button>
        </div>
      </div>
    </div>
    </div>
    </div>

    <Dialog :open="showDetailDialog" @update:open="showDetailDialog = $event">
      <DialogContent class="max-w-[620px] sm:max-w-[760px] sm:gap-3 sm:px-7 sm:py-4">
        <DialogHeader class="sm:border-b sm:pb-3">
          <DialogTitle>{{ isAgent ? '供货订单详情' : '销售记录详情' }}</DialogTitle>
          <DialogDescription>订单号: {{ selectedRecord?.order_no || '-' }}</DialogDescription>
        </DialogHeader>

        <div v-if="selectedRecord" class="space-y-4 sm:hidden">
          <div v-if="isAgent" class="relative grid grid-cols-2 gap-4 rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 text-sm sm:gap-x-8 sm:gap-y-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
            <div class="space-y-1">
              <p class="text-muted-foreground">商品名称</p>
              <p class="text-foreground font-medium">{{ selectedRecord.product_name || '-' }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">商品类型</p>
              <p class="text-foreground font-medium">{{ getProductTypeLabel(selectedRecord.product_type) }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">订单金额</p>
              <p class="text-red-500 font-medium">¥{{ Number(selectedRecord.total_price || 0).toFixed(2) }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">数量 / 单价</p>
              <p class="text-foreground font-medium">{{ selectedRecord.quantity || 0 }} / ¥{{ Number(selectedRecord.unit_price || 0).toFixed(2) }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">状态</p>
              <Badge :class="getStatusStyle(selectedRecord.status)">{{ getStatusLabel(selectedRecord.status) }}</Badge>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">创建时间</p>
              <p class="text-foreground font-medium">{{ formatDateTime(selectedRecord.created_at) }}</p>
            </div>
            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
              供货信息
            </span>
          </div>

          <div v-else class="relative grid grid-cols-2 gap-4 rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 text-sm sm:gap-x-8 sm:gap-y-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
            <div class="space-y-1">
              <p class="text-muted-foreground">记录 ID</p>
              <p class="text-foreground font-medium font-mono">{{ selectedRecord.record_id || '-' }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">订单类型</p>
              <p class="text-foreground font-medium">{{ getOrderTypeLabel(selectedRecord.order_type) }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">买家</p>
              <p class="text-foreground font-medium">{{ selectedRecord.buyer_name || '-' }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">买家 ID</p>
              <p class="text-foreground font-medium">{{ selectedRecord.buyer_id || '-' }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">订单金额</p>
              <p class="text-green-500 font-medium">¥{{ Number(selectedRecord.amount || 0).toFixed(2) }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">利润 / 佣金</p>
              <p class="text-foreground font-medium">¥{{ Number(selectedRecord.profit || 0).toFixed(2) }} / ¥{{ Number(selectedRecord.commission || 0).toFixed(2) }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">支付方式</p>
              <p class="text-foreground font-medium">{{ getPaymentLabel(selectedRecord.payment_method, selectedRecord.payment_channel) }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">状态</p>
              <Badge :class="getStatusStyle(selectedRecord.status)">{{ getStatusLabel(selectedRecord.status) }}</Badge>
            </div>
            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 sm:hidden dark:text-cyan-400">
              销售信息
            </span>
          </div>

          <div v-if="selectedRecord.remark || selectedRecord.admin_remark" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
            <p class="text-sm text-foreground leading-relaxed">
              {{ selectedRecord.remark || selectedRecord.admin_remark }}
            </p>
            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 sm:hidden dark:text-amber-400">
              备注信息
            </span>
          </div>
        </div>

        <div v-if="selectedRecord" data-testid="sales-flow-detail-desktop" class="hidden text-sm sm:block">
          <div class="divide-y divide-border/60">
            <div class="grid gap-x-8 gap-y-2 py-2 sm:grid-cols-2">
              <template v-if="isAgent">
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">商品名称</span><span class="min-w-0 truncate text-right">{{ selectedRecord.product_name || '-' }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">商品类型</span><span class="min-w-0 truncate text-right">{{ getProductTypeLabel(selectedRecord.product_type) }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">订单金额</span><span class="min-w-0 truncate text-right tabular-nums">¥{{ Number(selectedRecord.total_price || 0).toFixed(2) }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">数量 / 单价</span><span class="min-w-0 truncate text-right tabular-nums">{{ selectedRecord.quantity || 0 }} / ¥{{ Number(selectedRecord.unit_price || 0).toFixed(2) }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">订单状态</span><Badge :class="getStatusStyle(selectedRecord.status)">{{ getStatusLabel(selectedRecord.status) }}</Badge></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">创建时间</span><span class="min-w-0 truncate text-right tabular-nums">{{ formatDateTime(selectedRecord.created_at) }}</span></div>
              </template>
              <template v-else>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">记录 ID</span><span class="min-w-0 truncate text-right font-mono">{{ selectedRecord.record_id || '-' }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">订单类型</span><span class="min-w-0 truncate text-right">{{ getOrderTypeLabel(selectedRecord.order_type) }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">买家</span><span class="min-w-0 truncate text-right">{{ selectedRecord.buyer_name || '-' }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">买家 ID</span><span class="min-w-0 truncate text-right font-mono">{{ selectedRecord.buyer_id || '-' }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">订单金额</span><span class="min-w-0 truncate text-right tabular-nums">¥{{ Number(selectedRecord.amount || 0).toFixed(2) }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">利润 / 佣金</span><span class="min-w-0 truncate text-right tabular-nums">¥{{ Number(selectedRecord.profit || 0).toFixed(2) }} / ¥{{ Number(selectedRecord.commission || 0).toFixed(2) }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">支付方式</span><span class="min-w-0 truncate text-right">{{ getPaymentLabel(selectedRecord.payment_method, selectedRecord.payment_channel) }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">订单状态</span><Badge :class="getStatusStyle(selectedRecord.status)">{{ getStatusLabel(selectedRecord.status) }}</Badge></div>
              </template>
            </div>
            <div v-if="selectedRecord.remark || selectedRecord.admin_remark" class="flex min-w-0 items-baseline justify-between gap-4 py-2"><span class="shrink-0 text-xs text-muted-foreground">备注信息</span><span class="min-w-0 text-right leading-relaxed">{{ selectedRecord.remark || selectedRecord.admin_remark }}</span></div>
          </div>
        </div>

        <DialogFooter class="sm:border-t sm:pt-3">
          <Button variant="outline" @click="showDetailDialog = false">关闭</Button>
          <Button @click="exportSingle(selectedRecord!)">
            <Download class="w-4 h-4 mr-2" />
            导出凭证
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
      <DialogContent class="max-w-[620px]">
        <DialogHeader>
          <DialogTitle class="flex items-center">
            <HelpCircle class="w-5 h-5 mr-2 text-primary" />
            {{ infoDialog.title }}
            <span v-if="infoDialog.paged" class="ml-2 text-xs text-muted-foreground font-normal">
              ({{ infoDialog.currentIndex + 1 }}/{{ infoDialog.content.length }})
            </span>
          </DialogTitle>
        </DialogHeader>
        <div class="space-y-4 text-sm text-muted-foreground">
          <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9">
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
import { computed, onMounted, ref, watch, type Component } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import ListEmptyState from '@/components/ListEmptyState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import TableStatusRow from '@/components/TableStatusRow.vue';
import { useAppStore } from '@/stores/app';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useUserStore } from '@/stores/user';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { formatDateTime } from '@/utils/formatters';
import { getErrorMessage } from '@/utils/errors';
import FilterTabs from '@/components/FilterTabs.vue';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  TooltipDropdownMenuTriggerButton,
} from '@/components/ui/dropdown-menu';
import {
  Wallet,
  Search,
  Download,
  RefreshCw,
  MoreHorizontal,
  Eye,
  Copy,
  FileText,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ShoppingCart,
  CreditCard,
  UserRound,
  Smartphone,
  Coins,
  ReceiptText,
  Lightbulb,
  HelpCircle,
} from 'lucide-vue-next';

interface SalesRecord {
  record_id?: string;
  id?: number;
  created_at: string;
  app_id?: string | null;
  order_id?: string;
  order_no: string;
  order_type?: string;
  amount?: number;
  profit?: number;
  commission?: number;
  payment_method?: string;
  payment_channel?: string;
  paid_at?: string | null;
  buyer_id?: string;
  buyer_name?: string;
  status: string;
  product_name?: string;
  product_type?: string;
  quantity?: number;
  unit_price?: number;
  total_price?: number;
  remark?: string;
  admin_remark?: string;
  completed_at?: string | null;
}

interface SalesQueryParams {
  page?: number;
  page_size?: number;
  start_date?: string;
  end_date?: string;
  app_id?: string;
  keyword?: string;
  status?: string;
  order_type?: string;
}

interface OrderTypeStyle {
  bg: string;
  text: string;
  icon: Component;
}

const toast = useToast();
const appStore = useAppStore();
const { isWideDesktopViewport } = useAdminViewport();
const salesFlowScrollbarAlignment = useScrollbarContentAlignment();
const userStore = useUserStore();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();
const isAgent = computed(() => userStore.user?.role === 'agent');

const records = ref<SalesRecord[]>([]);
const loading = ref(false);
const loadError = ref('');
const total = ref(0);

const searchQuery = ref('');
const typeFilter = ref('all');
const dateRange = ref('today');
const currentPage = ref(1);
const pageSize = 20;
const isRefreshing = ref(false);

const showDetailDialog = ref(false);
const selectedRecord = ref<SalesRecord | null>(null);
const expandedRecordKey = ref<string | null>(null);

const adminFilterOptions = [
  { value: 'all', label: '全部' },
  { value: 'product', label: '商品' },
  { value: 'card', label: '卡密' },
  { value: 'agent', label: '代理' },
];
const agentFilterOptions = [
  { value: 'all', label: '全部' },
  { value: 'pending', label: '待处理' },
  { value: 'processing', label: '处理中' },
  { value: 'completed', label: '已完成' },
  { value: 'failed', label: '失败' },
];
const filterOptions = computed(() => (isAgent.value ? agentFilterOptions : adminFilterOptions));
const dateOptions = [
  { value: 'today', label: '今日' },
  { value: 'week', label: '本周' },
  { value: 'month', label: '本月' },
  { value: 'all', label: '全部' },
];

const getDateRangeParams = (range: string) => {
  if (range === 'all') {
    return {};
  }

  const now = new Date();
  const end = new Date(now);
  let start = new Date(now);

  if (range === 'today') {
    start.setHours(0, 0, 0, 0);
  } else if (range === 'week') {
    const day = now.getDay() || 7;
    start.setDate(now.getDate() - day + 1);
    start.setHours(0, 0, 0, 0);
  } else if (range === 'month') {
    start = new Date(now.getFullYear(), now.getMonth(), 1);
  }

  const toDate = (date: Date) => {
    const year = date.getFullYear();
    const month = String(date.getMonth() + 1).padStart(2, '0');
    const day = String(date.getDate()).padStart(2, '0');
    return `${year}-${month}-${day}`;
  };
  return {
    start_date: toDate(start),
    end_date: toDate(end),
  };
};

const loadRecords = async (refresh = false) => {
  if (!appStore.currentAppId) {
    records.value = [];
    total.value = 0;
    loadError.value = '';
    loading.value = false;
    isRefreshing.value = false;
    return false;
  }

  const hadCachedItems = records.value.length > 0;
  if (refresh && hadCachedItems) {
    isRefreshing.value = true;
  } else {
    loading.value = true;
    records.value = [];
    total.value = 0;
  }
  loadError.value = '';
  try {
    const params: SalesQueryParams = {
      page: currentPage.value,
      page_size: pageSize,
      ...getDateRangeParams(dateRange.value),
    };

    if (appStore.currentAppId) {
      params.app_id = appStore.currentAppId;
    }
    if (searchQuery.value.trim()) {
      params.keyword = searchQuery.value.trim();
    }

    const endpoint = isAgent.value ? '/agent/sales/records' : '/sales';
    if (typeFilter.value !== 'all') {
      if (isAgent.value) {
        params.status = typeFilter.value;
      } else {
        params.order_type = typeFilter.value;
      }
    }

    const res = await api.get(endpoint, { params });
    records.value = res.data.items || [];
    total.value = res.data.total || 0;
    return true;
  } catch (err: unknown) {
    loadError.value = getErrorMessage(err, '加载销售记录失败，请稍后重试');
    toast.error(loadError.value);
    return false;
  } finally {
    loading.value = false;
    isRefreshing.value = false;
  }
};


watch(() => appStore.currentAppId, () => {
  currentPage.value = 1;
  loadRecords();
});

const debouncedLoadRecords = useDebounceFn(() => {
  loadRecords();
}, 300);

watch([typeFilter, dateRange, searchQuery], () => {
  if (currentPage.value !== 1) {
    currentPage.value = 1;
    return;
  }
  debouncedLoadRecords();
});

watch(currentPage, () => {
  loadRecords();
});

onMounted(() => {
  loadRecords();
});

const totalRecords = computed(() => total.value);
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize)));

const defaultOrderTypeStyle: OrderTypeStyle = { bg: 'bg-blue-500/10', text: 'text-blue-500', icon: ShoppingCart };
const getOrderTypeStyle = (type?: string) => {
  const styles: Record<string, OrderTypeStyle> = {
    product: defaultOrderTypeStyle,
    card: { bg: 'bg-purple-500/10', text: 'text-purple-500', icon: CreditCard },
    agent: { bg: 'bg-amber-500/10', text: 'text-amber-500', icon: UserRound },
  };
  return styles[type || ''] || defaultOrderTypeStyle;
};

const getOrderTypeLabel = (type?: string) => {
  const labels: Record<string, string> = {
    product: '商品',
    card: '卡密',
    agent: '代理',
  };
  return labels[type || ''] || (type || '-');
};

const getProductTypeLabel = (type?: string) => {
  const labels: Record<string, string> = {
    time: '时长',
    points: '点数',
    combo: '组合',
  };
  return labels[type || ''] || (type || '-');
};

const getPaymentIcon = (paymentMethod?: string, paymentChannel?: string) => {
  const key = paymentChannel || paymentMethod || '';
  const icons: Record<string, Component> = {
    alipay: Wallet,
    wechat: Smartphone,
    wxpay: Smartphone,
    balance: Coins,
    bank: CreditCard,
    system: ReceiptText,
  };
  return icons[key] || CreditCard;
};

const getPaymentLabel = (paymentMethod?: string, paymentChannel?: string) => paymentChannel || paymentMethod || '-';

const formatCompletedAt = (value?: string | null) => value ? formatDateTime(value) : '-';
const formatSaleTime = (record: SalesRecord) => formatDateTime(record.paid_at || record.created_at);

const getStatusLabel = (status?: string) => {
  const labels: Record<string, string> = {
    success: '成功',
    pending: '待处理',
    processing: '处理中',
    completed: '已完成',
    failed: '失败',
    paid: '已支付',
    delivered: '已发货',
  };
  return labels[status || ''] || (status || '-');
};

const getStatusStyle = (status?: string) => {
  const styles: Record<string, string> = {
    success: 'bg-green-100 text-green-600 dark:bg-green-900/30 dark:text-green-400',
    completed: 'bg-green-100 text-green-600 dark:bg-green-900/30 dark:text-green-400',
    paid: 'bg-green-100 text-green-600 dark:bg-green-900/30 dark:text-green-400',
    delivered: 'bg-green-100 text-green-600 dark:bg-green-900/30 dark:text-green-400',
    pending: 'bg-amber-100 text-amber-600 dark:bg-amber-900/30 dark:text-amber-400',
    processing: 'bg-blue-100 text-blue-600 dark:bg-blue-900/30 dark:text-blue-400',
    failed: 'bg-red-100 text-red-600 dark:bg-red-900/30 dark:text-red-400',
  };
  return styles[status || ''] || 'bg-muted text-muted-foreground';
};

const refreshData = async () => {
  const loaded = await loadRecords(true);
  if (loaded) {
    toast.success('销售记录已刷新');
  }
};

const viewDetail = (record: SalesRecord) => {
  selectedRecord.value = record;
  showDetailDialog.value = true;
};

const getRecordKey = (record: SalesRecord) => String(record.record_id || record.id || record.order_no);

const toggleRecordDetail = (record: SalesRecord) => {
  const recordKey = getRecordKey(record);
  expandedRecordKey.value = expandedRecordKey.value === recordKey ? null : recordKey;
};

const copyOrderNo = async (orderNo: string) => {
  await navigator.clipboard.writeText(orderNo);
  toast.success('订单号已复制');
};

const exportData = () => {
  const headers = isAgent.value
    ? ['订单号', '商品', '商品类型', '数量', '单价', '总价', '状态', '备注', '创建时间']
    : ['记录ID', '订单号', '订单类型', '买家ID', '买家名称', '金额', '利润', '佣金', '支付方式', '状态', '时间'];

  const rows = records.value.map((record) => isAgent.value
    ? [
        record.order_no,
        record.product_name || '-',
        getProductTypeLabel(record.product_type),
        record.quantity || 0,
        Number(record.unit_price || 0).toFixed(2),
        Number(record.total_price || 0).toFixed(2),
        getStatusLabel(record.status),
        record.remark || record.admin_remark || '-',
        formatDateTime(record.created_at),
      ]
    : [
        record.record_id || '-',
        record.order_no,
        getOrderTypeLabel(record.order_type),
        record.buyer_id || '-',
        record.buyer_name || '-',
        Number(record.amount || 0).toFixed(2),
        Number(record.profit || 0).toFixed(2),
        Number(record.commission || 0).toFixed(2),
        getPaymentLabel(record.payment_method, record.payment_channel),
        getStatusLabel(record.status),
        formatDateTime(record.paid_at || record.created_at),
      ]);

  const csvContent = '\uFEFF' + [
    headers.join(','),
    ...rows.map((row) => row.map((cell) => `"${String(cell).replace(/"/g, '""')}"`).join(',')),
  ].join('\n');

  const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = `销售记录_${new Date().toISOString().slice(0, 10)}.csv`;
  link.click();
  URL.revokeObjectURL(url);

  toast.success(`已导出 ${records.value.length} 条记录`);
};

const buildAgentReceipt = (record: SalesRecord) => `
 ================================
         供货订单凭证
================================

订单号：${record.order_no}
商品：${record.product_name || '-'}
商品类型：${getProductTypeLabel(record.product_type)}
数量：${record.quantity || 0}
单价：¥${Number(record.unit_price || 0).toFixed(2)}
总价：¥${Number(record.total_price || 0).toFixed(2)}
状态：${getStatusLabel(record.status)}
创建时间：${formatDateTime(record.created_at)}
 ${record.completed_at ? `完成时间：${formatDateTime(record.completed_at)}` : ''}
 ${record.remark ? `备注：${record.remark}` : ''}
 ${record.admin_remark ? `后台备注：${record.admin_remark}` : ''}
 ================================
    `;

const buildAdminReceipt = (record: SalesRecord) => `
 ================================
         销售记录凭证
================================

记录ID：${record.record_id || '-'}
订单号：${record.order_no}
订单类型：${getOrderTypeLabel(record.order_type)}
买家ID：${record.buyer_id || '-'}
买家名称：${record.buyer_name || '-'}
订单金额：¥${Number(record.amount || 0).toFixed(2)}
利润：¥${Number(record.profit || 0).toFixed(2)}
佣金：¥${Number(record.commission || 0).toFixed(2)}
支付方式：${getPaymentLabel(record.payment_method, record.payment_channel)}
状态：${getStatusLabel(record.status)}
 时间：${formatDateTime(record.paid_at || record.created_at)}
 ================================
    `;

const exportSingle = (record: SalesRecord) => {
  const content = isAgent.value ? buildAgentReceipt(record) : buildAdminReceipt(record);

  const blob = new Blob([content.trim()], { type: 'text/plain;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = `销售记录_${record.order_no}.txt`;
  link.click();
  URL.revokeObjectURL(url);

  toast.success('凭证已导出');
};

const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
  open: false,
  title: '',
  content: [],
  paged: false,
  currentIndex: 0,
});

const showHelp = () => {
  infoDialog.value = {
    open: true,
    title: '销售记录说明',
    content: isAgent.value
      ? [
          '【供货订单】展示代理商采购商品的订单记录，包括商品、数量、价格和处理状态。',
          '【状态筛选】支持按待处理、处理中、已完成、失败查看订单进度。',
          '【金额统计】顶部卡片展示累计销售额、订单总数、已完成和待处理数量。',
          '【导出功能】可导出当前列表为 CSV，也可单独导出一笔订单凭证。',
        ]
      : [
          '【销售记录】展示真实销售入账记录，对应后端 sales_records 数据。',
          '【订单类型】支持商品、卡密、代理三类销售记录筛选。',
          '【财务指标】顶部卡片展示今日金额、累计金额、累计利润和累计佣金。',
          '【导出功能】可导出当前列表为 CSV，也可单独导出一笔销售凭证。',
        ],
    paged: true,
    currentIndex: 0,
  };
};
</script>
