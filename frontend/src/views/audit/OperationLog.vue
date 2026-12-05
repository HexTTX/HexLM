/******************************************************************************
 *  File: frontend/src/views/audit/OperationLog.vue
 *  Description: Vue component OperationLog for OperationLog, with script setup and template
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
  <div data-testid="operation-log-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
    <Teleport to="#page-header-actions" defer>
      <Select v-if="isCompactDesktopViewport" v-model="scopeFilter" aria-label="筛选日志范围">
        <SelectTrigger
          data-testid="operation-log-compact-scope-filter-select"
          class="app-control-panel hidden h-8 w-24 shrink-0 border-input px-3 text-xs shadow-none sm:flex xl:hidden"
          aria-label="筛选日志范围"
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent data-testid="operation-log-compact-scope-filter-content">
          <SelectItem v-for="opt in scopeOptions" :key="opt.value" :value="opt.value" :disabled="opt.value === 'app' && !appStore.currentAppId">
            {{ opt.label }}
          </SelectItem>
        </SelectContent>
      </Select>
      <Select v-if="isCompactDesktopViewport" v-model="moduleFilter" aria-label="筛选模块">
        <SelectTrigger
          data-testid="operation-log-compact-module-filter-select"
          class="app-control-panel hidden h-8 w-24 shrink-0 border-input px-3 text-xs shadow-none sm:flex xl:hidden"
          aria-label="筛选模块"
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent data-testid="operation-log-compact-module-filter-content">
          <SelectItem v-for="opt in moduleOptions" :key="opt.value" :value="opt.value">
            {{ opt.label }}
          </SelectItem>
        </SelectContent>
      </Select>
      <Select v-if="isCompactDesktopViewport" v-model="actionGroupFilter" aria-label="筛选操作类型">
        <SelectTrigger
          data-testid="operation-log-compact-action-group-filter-select"
          class="app-control-panel hidden h-8 w-24 shrink-0 border-input px-3 text-xs shadow-none sm:flex xl:hidden"
          aria-label="筛选操作类型"
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent data-testid="operation-log-compact-action-group-filter-content">
          <SelectItem v-for="opt in actionGroupOptions" :key="opt.value" :value="opt.value">
            {{ opt.label }}
          </SelectItem>
        </SelectContent>
      </Select>
      <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="exportLogs" :disabled="logs.length === 0">
        <Download class="w-3.5 h-3.5 mr-1.5" /> 导出
      </Button>
    </Teleport>

    <Teleport v-if="hasAppFilterActions" to="#app-filter-actions" defer>
      <Button
        data-testid="operation-log-mobile-export-button"
        variant="outline"
        size="icon"
        :class="['app-control-panel h-8 !flex-none sm:hidden', appStore.currentAppId ? 'w-8' : 'w-full']"
        aria-label="导出操作日志"
        :disabled="logs.length === 0"
        @click="exportLogs"
      >
        <Download class="w-3.5 h-3.5" />
      </Button>
    </Teleport>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
      <TooltipButton label="操作日志说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
        <Lightbulb class="w-4 h-4" />
        <span class="sr-only">操作日志说明</span>
      </TooltipButton>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="operation-log-header-refresh" label="刷新操作日志" :loading="isRefreshing" @refresh="refreshLogs">
      <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshLogs" :disabled="isRefreshing">
        <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
      </Button>
    </CompactDesktopRefreshButton>

    <div data-testid="operation-log-filters" class="space-y-2 sm:flex sm:flex-wrap sm:items-center sm:gap-2 sm:space-y-0">
      <div data-testid="operation-log-scope-row" class="grid grid-cols-2 gap-2 sm:contents">
        <Label id="operation-scope-filter-mobile-label" for="operation-scope-filter-mobile" class="sr-only">筛选日志范围</Label>
        <Select id="operation-scope-filter-mobile" :model-value="scopeFilter" @update:model-value="value => scopeFilter = value as OperationLogScope">
          <SelectTrigger
            id="operation-scope-filter-mobile-trigger"
            data-testid="operation-log-scope-filter-select"
            class="app-control-panel h-9 w-full shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
            aria-labelledby="operation-scope-filter-mobile-label"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent
            data-testid="operation-log-scope-filter-content"
            align="end"
            class="min-w-0 max-w-[--reka-select-trigger-width]"
          >
            <SelectItem v-for="opt in scopeOptions" :key="opt.value" :value="opt.value" :disabled="opt.value === 'app' && !appStore.currentAppId">
              {{ opt.label }}
            </SelectItem>
          </SelectContent>
        </Select>
        <Label id="operation-scope-filter-desktop-label" for="operation-scope-filter-desktop" class="sr-only">筛选日志范围</Label>
        <Select id="operation-scope-filter-desktop" v-model="scopeFilter">
          <SelectTrigger
            id="operation-scope-filter-desktop-trigger"
            data-testid="operation-log-scope-filter-select-desktop"
            class="app-control-panel hidden h-9 w-24 shrink-0 border-input px-3 text-xs shadow-none xl:flex xl:w-auto"
            aria-labelledby="operation-scope-filter-desktop-label"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent
            data-testid="operation-log-scope-filter-content-desktop"
            class="hidden xl:block"
          >
            <SelectItem v-for="opt in scopeOptions" :key="opt.value" :value="opt.value" :disabled="opt.value === 'app' && !appStore.currentAppId">
              {{ opt.label }}
            </SelectItem>
          </SelectContent>
        </Select>

        <Label id="operation-module-filter-mobile-label" for="operation-module-filter-mobile" class="sr-only">筛选模块</Label>
        <Select id="operation-module-filter-mobile" :model-value="moduleFilter" @update:model-value="value => moduleFilter = value as string">
          <SelectTrigger
            id="operation-module-filter-mobile-trigger"
            data-testid="operation-log-module-filter-select"
            class="app-control-panel h-9 w-full shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
            aria-labelledby="operation-module-filter-mobile-label"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent
            data-testid="operation-log-module-filter-content"
            align="end"
            class="min-w-0 max-w-[--reka-select-trigger-width]"
          >
            <SelectItem v-for="opt in moduleOptions" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </SelectItem>
          </SelectContent>
        </Select>
        <Label id="operation-module-filter-desktop-label" for="operation-module-filter-desktop" class="sr-only">筛选模块</Label>
        <Select id="operation-module-filter-desktop" v-model="moduleFilter">
          <SelectTrigger
            id="operation-module-filter-desktop-trigger"
            data-testid="operation-log-module-filter-select-desktop"
            class="app-control-panel hidden h-9 w-24 shrink-0 border-input px-3 text-xs shadow-none xl:flex xl:w-auto"
            aria-labelledby="operation-module-filter-desktop-label"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent
            data-testid="operation-log-module-filter-content-desktop"
            class="hidden xl:block"
          >
            <SelectItem v-for="opt in moduleOptions" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </SelectItem>
          </SelectContent>
        </Select>

        <Label id="operation-action-group-filter-mobile-label" for="operation-action-group-filter-mobile" class="sr-only">筛选操作类型</Label>
        <Select id="operation-action-group-filter-mobile" :model-value="actionGroupFilter" @update:model-value="value => actionGroupFilter = value as string">
          <SelectTrigger
            id="operation-action-group-filter-mobile-trigger"
            data-testid="operation-log-action-group-filter-select"
            class="app-control-panel h-9 w-full shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
            aria-labelledby="operation-action-group-filter-mobile-label"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent data-testid="operation-log-action-group-filter-content" align="end" class="min-w-0 max-w-[--reka-select-trigger-width]">
            <SelectItem v-for="opt in actionGroupOptions" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </SelectItem>
          </SelectContent>
        </Select>
        <Label id="operation-action-group-filter-desktop-label" for="operation-action-group-filter-desktop" class="sr-only">筛选操作类型</Label>
        <Select id="operation-action-group-filter-desktop" v-model="actionGroupFilter">
          <SelectTrigger
            id="operation-action-group-filter-desktop-trigger"
            data-testid="operation-log-action-group-filter-select-desktop"
            class="app-control-panel hidden h-9 w-24 shrink-0 border-input px-3 text-xs shadow-none xl:flex xl:w-auto"
            aria-labelledby="operation-action-group-filter-desktop-label"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent data-testid="operation-log-action-group-filter-content-desktop" class="hidden xl:block">
            <SelectItem v-for="opt in actionGroupOptions" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </SelectItem>
          </SelectContent>
        </Select>
      </div>

      <div data-testid="operation-log-search-row" class="grid items-stretch gap-2 max-sm:grid-cols-[minmax(0,1fr)_6rem_6rem] sm:contents">
        <div data-testid="operation-log-search-field" class="relative min-w-0 flex-1 max-sm:w-full sm:min-w-[240px] sm:flex-1">
          <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input id="operation-search" aria-label="搜索操作日志" v-model="searchQuery" placeholder="搜索详情、目标 ID、IP" class="app-control-panel h-9 pl-9" />
        </div>
        <div class="flex w-auto shrink-0 items-center gap-2 sm:w-auto">
          <Label id="operation-level-filter-label" for="operation-level-filter" class="sr-only">筛选操作结果</Label>
          <Select id="operation-level-filter" :model-value="levelFilter" @update:model-value="value => levelFilter = value as string">
            <SelectTrigger
              id="operation-level-filter-trigger"
              data-testid="operation-log-level-filter-select"
              class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
              aria-labelledby="operation-level-filter-label"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent align="end" :class="['min-w-0', 'sm:min-w-32']">
              <SelectItem v-for="opt in levelOptions" :key="opt.value" :value="opt.value">
                {{ opt.label }}
              </SelectItem>
            </SelectContent>
          </Select>
          <FilterTabs
            :model-value="levelFilter"
            :options="levelOptions"
            ariaLabel="筛选操作结果"
            test-id="operation-log-level-filter-tabs"
            option-test-id-prefix="operation-log-level-filter-chip"
            class="hidden sm:inline-flex"
            @update:model-value="value => levelFilter = value"
          />
        </div>
        <div class="flex w-auto shrink-0 items-center gap-2 sm:w-auto">
          <Label id="operation-date-filter-label" for="operation-date-filter" class="sr-only">筛选操作时间</Label>
          <Select id="operation-date-filter" :model-value="dateRange" @update:model-value="value => dateRange = value as string">
            <SelectTrigger
              id="operation-date-filter-trigger"
              data-testid="operation-log-date-filter-select"
              class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
              aria-labelledby="operation-date-filter-label"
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
            ariaLabel="筛选操作时间"
            test-id="operation-log-date-filter-tabs"
            option-test-id-prefix="operation-log-date-filter-chip"
            class="hidden sm:inline-flex"
            @update:model-value="value => dateRange = value"
          />
        </div>
      </div>
    </div>

    <StaleDataAlert
      v-if="loadError && logs.length > 0"
      title="当前显示的是上次成功加载的操作日志"
      :message="loadError"
      @retry="refreshLogs"
    />

    <div v-if="organizationFilter" data-testid="operation-log-organization-filter" class="flex shrink-0 items-center justify-between gap-2 rounded-md border border-primary/30 bg-primary/10 px-3 py-1.5 text-xs text-foreground">
      <span class="min-w-0 truncate">只看 <span class="font-semibold">{{ organizationName || '这家企业' }}</span> 的记录</span>
      <TooltipButton data-testid="operation-log-organization-clear" label="看全部记录" variant="ghost" size="icon" class="h-6 w-6 shrink-0" @click="clearOrganizationFilter">
        <X class="h-3.5 w-3.5" />
      </TooltipButton>
    </div>

    <div
      :ref="operationLogListScrollbarAlignment.setScrollContainer"
      data-testid="operation-log-list-shell"
      class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
    >
      <div
        :ref="operationLogListScrollbarAlignment.setContentContainer"
        data-testid="operation-log-list-content"
        class="space-y-2"
      >
      <div v-if="!isWideDesktopViewport" class="xl:hidden">
        <div class="space-y-2">
          <div v-if="!loaded && loadingVisible" class="flex min-h-40 items-center justify-center text-sm text-muted-foreground">
            正在加载操作日志
          </div>
          <div v-else-if="loadError && logs.length === 0" class="flex min-h-40 flex-col items-center justify-center gap-3 text-center text-sm text-muted-foreground">
            <Activity class="h-8 w-8 text-muted-foreground/40" />
            <p class="break-words">{{ loadError }}</p>
            <Button variant="outline" size="sm" class="h-8 text-xs" @click="refreshLogs">
              <RefreshCw class="mr-1.5 h-3.5 w-3.5" />
              重新加载
            </Button>
          </div>
          <div v-else-if="loaded && logs.length === 0" class="flex min-h-40 flex-col items-center justify-center gap-2 text-sm text-muted-foreground">
            <Activity class="h-8 w-8 text-muted-foreground/40" />
            <p>当前筛选条件下没有操作日志</p>
          </div>
          <div
            v-for="log in logs"
            v-else
            :key="log.log_id"
            data-testid="operation-log-mobile-card"
            class="app-content-panel relative overflow-hidden rounded-lg border p-3 text-left transition-colors hover:bg-muted/30 xl:hidden"
            :class="{ 'border-red-500/30 bg-red-500/5': !log.success }"
          >
            <button
              type="button"
              data-testid="operation-log-mobile-card-trigger"
              class="block w-full pr-10 text-left"
              :aria-expanded="expandedLogId === log.log_id"
              @click="toggleLogDetail(log.log_id)"
            >
              <div class="sm:hidden">
              <div class="flex min-w-0 items-start gap-2">
                <div class="min-w-0 flex-1">
                  <div class="flex min-w-0 items-center gap-2">
                    <Badge variant="outline" :class="cn('shrink-0 whitespace-nowrap text-[10px]', getModuleStyle(log.module))">
                      {{ getModuleLabel(log.module) }}
                    </Badge>
                    <span class="truncate text-sm font-medium text-foreground">{{ getActionLabel(log.action) }}</span>
                  </div>
                  <p class="mt-2 break-words text-sm text-foreground">{{ log.detail || '-' }}</p>
                </div>
                <div class="flex shrink-0 items-center gap-1.5 text-xs" :class="log.success ? 'text-green-500' : 'text-red-500'">
                  <component :is="log.success ? CheckCircle : XCircle" class="h-4 w-4" />
                  <span>{{ log.success ? '成功' : '失败' }}</span>
                </div>
              </div>
              <div class="mt-2 flex min-w-0 justify-between gap-3 text-xs text-muted-foreground">
                <span class="truncate">{{ getOperatorLabel(log) }}</span>
                <span class="shrink-0 font-mono tabular-nums">{{ formatDateTime(log.created_at) }}</span>
              </div>

              <div v-if="expandedLogId === log.log_id" class="mt-3 space-y-3 border-t pt-3 text-xs">
                <div class="grid grid-cols-2 gap-x-3 gap-y-2">
                  <div class="min-w-0">
                    <p class="text-muted-foreground">目标 ID</p>
                    <p class="mt-0.5 truncate font-mono">{{ log.target_id || '-' }}</p>
                  </div>
                  <div class="min-w-0">
                    <p class="text-muted-foreground">IP 地址</p>
                    <IPLocationText :ip="log.ip" :location="log.location" :carrier="log.carrier" class="mt-0.5 block truncate" />
                  </div>
                </div>
                <p v-if="log.error" class="break-words rounded-md border border-red-500/20 bg-red-500/10 p-2 text-red-500">{{ log.error }}</p>
              </div>
              </div>
            </button>

            <div data-testid="operation-log-mobile-actions" class="absolute right-3 top-3 flex shrink-0 flex-col items-center gap-1 sm:hidden">
              <ChevronDown aria-hidden="true" class="h-4 w-4 text-muted-foreground transition-transform" :class="{ 'rotate-180': expandedLogId === log.log_id }" />
              <TooltipButton
                data-testid="operation-log-mobile-detail-button"
                label="查看完整详情"
                variant="ghost"
                size="icon"
                class="h-6 w-6 text-muted-foreground hover:text-foreground"
                @click.stop="viewDetail(log)"
              >
                <Eye class="h-3.5 w-3.5" />
              </TooltipButton>
            </div>

            <div
              data-testid="operation-log-compact-card"
              class="hidden cursor-pointer sm:block xl:hidden"
              @click="toggleLogDetail(log.log_id)"
            >
              <div class="flex min-w-0 items-center gap-2">
                <Badge variant="outline" :class="cn('shrink-0 whitespace-nowrap text-[10px]', getModuleStyle(log.module))">
                  {{ getModuleLabel(log.module) }}
                </Badge>
                <span class="min-w-0 flex-1 truncate text-sm font-medium text-foreground">{{ getActionLabel(log.action) }}</span>
                <div class="flex shrink-0 items-center gap-1 text-xs" :class="log.success ? 'text-green-500' : 'text-red-500'">
                  <component :is="log.success ? CheckCircle : XCircle" class="h-3.5 w-3.5" />
                  <span>{{ log.success ? '成功' : '失败' }}</span>
                </div>
                <TooltipButton label="查看完整详情" variant="ghost" size="icon" class="h-6 w-6 shrink-0 text-muted-foreground hover:text-foreground" @click.stop="viewDetail(log)">
                  <Eye class="h-3.5 w-3.5" />
                </TooltipButton>
                <button
                  type="button"
                  data-testid="operation-log-compact-toggle-button"
                  class="flex h-6 w-6 shrink-0 items-center justify-center text-muted-foreground transition-colors hover:text-foreground"
                  :aria-expanded="expandedLogId === log.log_id"
                  :aria-label="expandedLogId === log.log_id ? '收起操作日志详情' : '展开操作日志详情'"
                  @click.stop="toggleLogDetail(log.log_id)"
                >
                  <ChevronDown class="h-4 w-4 transition-transform" :class="{ 'rotate-180': expandedLogId === log.log_id }" />
                </button>
              </div>
              <div class="mt-2 grid grid-cols-2 gap-x-6 gap-y-1.5 text-xs">
                <div data-testid="operation-log-compact-detail-row" class="col-span-2 flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">内容</span><span class="min-w-0 flex-1 truncate text-right">{{ log.detail || '-' }}</span></div>
                <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">操作人</span><span class="min-w-0 flex-1 truncate text-right">{{ getOperatorLabel(log) }}</span></div>
                <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">时间</span><span class="min-w-0 flex-1 truncate text-right">{{ formatDateTime(log.created_at) }}</span></div>
              </div>
              <div v-if="expandedLogId === log.log_id" class="mt-2 grid grid-cols-2 gap-x-6 gap-y-1.5 border-t pt-2 text-xs">
                <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">目标 ID</span><span class="min-w-0 flex-1 truncate text-right font-mono">{{ log.target_id || '-' }}</span></div>
                <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">IP 地址</span><IPLocationText :ip="log.ip" :location="log.location" :carrier="log.carrier" class="min-w-0 flex-1 truncate text-right" /></div>
                <div v-if="log.error" class="col-span-2 flex min-w-0 items-center gap-2 text-red-500"><span class="shrink-0">错误</span><span class="min-w-0 flex-1 truncate text-right">{{ log.error }}</span></div>
              </div>
            </div>
          </div>
        </div>

        <div v-if="logs.length > 0" class="mt-2 flex items-center justify-between border-t pt-2">
          <p class="font-mono text-xs tabular-nums text-muted-foreground">第 {{ currentPage }} / {{ totalPages }} 页</p>
          <div class="flex gap-1.5">
            <Button variant="outline" size="sm" class="h-7 px-2" aria-label="上一页" :disabled="currentPage <= 1" @click="currentPage--">
              <ChevronLeft class="h-4 w-4" />
            </Button>
            <Button variant="outline" size="sm" class="h-7 px-2" aria-label="下一页" :disabled="currentPage >= totalPages" @click="currentPage++">
              <ChevronRight class="h-4 w-4" />
            </Button>
          </div>
        </div>
      </div>

      <div v-if="isWideDesktopViewport" class="app-content-panel hidden overflow-hidden rounded-xl border border-border xl:block">
        <div data-testid="operation-log-table-header" class="overflow-x-auto bg-muted/50">
          <table aria-hidden="true" class="w-full table-fixed">
            <colgroup>
              <col class="w-[15%]" />
              <col class="w-[9%]" />
              <col class="w-[13%]" />
              <col class="w-[22%]" />
              <col class="w-[16%]" />
              <col class="w-[7%]" />
              <col class="w-[12%]" />
              <col class="w-[6%]" />
            </colgroup>
            <thead>
              <tr>
                <th class="px-4 py-3 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider">操作人</th>
                <th class="px-4 py-3 text-center text-xs font-medium text-muted-foreground uppercase tracking-wider">模块</th>
                <th class="px-4 py-3 text-center text-xs font-medium text-muted-foreground uppercase tracking-wider">操作类型</th>
                <th class="px-4 py-3 text-left text-xs font-medium text-muted-foreground uppercase tracking-wider">操作内容</th>
                <th class="px-4 py-3 text-center text-xs font-medium text-muted-foreground uppercase tracking-wider">IP 地址</th>
                <th class="px-4 py-3 text-center text-xs font-medium text-muted-foreground uppercase tracking-wider">结果</th>
                <th class="px-4 py-3 text-center text-xs font-medium text-muted-foreground uppercase tracking-wider">时间</th>
                <th class="px-4 py-3 text-center text-xs font-medium text-muted-foreground uppercase tracking-wider">操作</th>
              </tr>
            </thead>
          </table>
        </div>

        <div data-testid="operation-log-table-body-scroll" class="min-w-0">
          <div class="overflow-x-auto">
            <table class="w-full table-fixed">
              <caption class="sr-only">操作日志</caption>
              <colgroup>
                <col class="w-[15%]" />
                <col class="w-[9%]" />
                <col class="w-[13%]" />
                <col class="w-[22%]" />
                <col class="w-[16%]" />
                <col class="w-[7%]" />
                <col class="w-[12%]" />
                <col class="w-[6%]" />
              </colgroup>
              <thead class="sr-only">
                <tr>
                  <th scope="col">操作人</th>
                  <th scope="col">模块</th>
                  <th scope="col">操作类型</th>
                  <th scope="col">操作内容</th>
                  <th scope="col">IP 地址</th>
                  <th scope="col">结果</th>
                  <th scope="col">时间</th>
                  <th scope="col">操作</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-border">
                <TableStatusRow v-if="!loaded && loadingVisible" :col-span="8" loading />
                <TableStatusRow
                  v-else-if="loadError && logs.length === 0"
                  :col-span="8"
                  :icon="Activity"
                  title="操作日志加载失败"
                  :message="loadError"
                  padded
                >
                  <Button variant="outline" size="sm" class="h-8 text-xs" @click="refreshLogs">
                    <RefreshCw class="w-3.5 h-3.5 mr-1.5" />
                    重新加载
                  </Button>
                </TableStatusRow>
                <TableStatusRow
                  v-else-if="loaded && logs.length === 0"
                  :col-span="8"
                  :icon="Activity"
                  title="暂无操作日志"
                  message="当前筛选条件下没有操作日志"
                  padded
                />
                <tr
                  v-else
                  v-for="log in logs"
                  :key="log.log_id"
                  class="transition-colors hover:bg-muted/30"
                  :class="{ 'bg-red-500/5': !log.success }"
                >
                  <td data-testid="operation-log-operator-cell" class="px-4 py-3 text-left">
                    <UserIdentity
                      :seed="getOperatorSeed(log)"
                      kind="admin"
                      :name="getOperatorLabel(log)"
                      :id-text="log.app_id || '全局'"
                      id-class="hidden"
                      class="w-fit max-w-full"
                    />
                  </td>
                  <td class="px-4 py-3 text-center">
                    <Badge variant="outline" :class="cn('whitespace-nowrap', getModuleStyle(log.module))">
                      {{ getModuleLabel(log.module) }}
                    </Badge>
                  </td>
                  <td class="px-4 py-3">
                    <div data-testid="operation-log-action-type" class="mx-auto flex w-fit max-w-full items-center justify-center gap-1">
                      <component :is="getActionIcon(log.action)" class="h-4 w-4 shrink-0 text-muted-foreground" />
                      <span class="min-w-0 text-left text-sm text-foreground">{{ getActionLabel(log.action) }}</span>
                    </div>
                  </td>
                  <td class="px-4 py-3">
                    <ThemedTooltipText
                      data-testid="operation-log-detail-text"
                      tooltip-test-id="operation-log-detail-tooltip"
                      :text="log.detail || '-'"
                      :tooltip="log.detail || '-'"
                      text-class="text-sm text-foreground truncate"
                    />
                    <p v-if="log.target_id" class="truncate text-xs text-muted-foreground">目标ID: {{ log.target_id }}</p>
                  </td>
                  <td class="px-4 py-3 text-center">
                    <IPLocationText :ip="log.ip" :location="log.location" :carrier="log.carrier" class="text-foreground" />
                  </td>
                  <td class="px-4 py-3">
                    <div class="flex items-center justify-center gap-1">
                      <component :is="log.success ? CheckCircle : XCircle" class="h-3.5 w-3.5" :class="log.success ? 'text-green-500' : 'text-red-500'" />
                      <span class="text-xs" :class="log.success ? 'text-green-500' : 'text-red-500'">
                        {{ log.success ? '成功' : '失败' }}
                      </span>
                    </div>
                  </td>
                  <td data-testid="operation-log-time-cell" class="px-4 py-3 text-center">
                    <p class="font-mono text-xs tabular-nums text-foreground">{{ formatDateTime(log.created_at) }}</p>
                  </td>
                  <td class="px-4 py-3 text-center">
                    <TooltipButton label="查看详情" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="viewDetail(log)">
                      <Eye class="w-4 h-4" />
                    </TooltipButton>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <div
          v-if="logs.length > 0"
          data-testid="operation-log-pagination-bar"
          class="px-4 py-2 border-t border-border flex items-center justify-between shrink-0"
        >
          <p class="text-xs tabular-nums text-muted-foreground">
            共 <span class="font-mono font-semibold text-foreground">{{ totalLogs }}</span> 条记录，当前第 <span class="font-mono">{{ currentPage }} / {{ totalPages }}</span> 页
          </p>
          <div class="flex gap-1.5">
            <Button
              data-testid="operation-log-pagination-button"
              variant="outline"
              size="sm"
              class="h-7 px-2"
              aria-label="上一页"
              :disabled="currentPage <= 1"
              @click="currentPage--"
            >
              <ChevronLeft class="w-4 h-4" />
            </Button>
            <Button
              data-testid="operation-log-pagination-button"
              variant="outline"
              size="sm"
              class="h-7 px-2"
              aria-label="下一页"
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
      <DialogContent class="max-w-2xl sm:max-w-[760px] sm:gap-3 sm:px-7 sm:py-4">
        <DialogHeader class="sm:border-b sm:pb-3">
          <DialogTitle>操作详情</DialogTitle>
          <DialogDescription>日志ID: {{ selectedLog?.log_id }}</DialogDescription>
        </DialogHeader>

        <div v-if="selectedLog" class="space-y-4 sm:hidden">
          <div class="grid grid-cols-2 gap-4 text-sm sm:gap-x-8 sm:gap-y-3 sm:border-y sm:border-border/60 sm:py-4">
            <div class="space-y-1">
              <p class="text-muted-foreground">操作时间</p>
              <p class="text-foreground">{{ formatDateTime(selectedLog.created_at) }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">操作人</p>
              <UserIdentity :seed="getOperatorSeed(selectedLog)" kind="admin" :name="getOperatorLabel(selectedLog)" :id-text="selectedLog.app_id || '全局'" />
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">所属模块</p>
              <Badge variant="outline" :class="getModuleStyle(selectedLog.module)">
                {{ getModuleLabel(selectedLog.module) }}
              </Badge>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">操作类型</p>
              <p class="text-foreground">{{ getActionLabel(selectedLog.action) }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">IP地址</p>
              <IPLocationText :ip="selectedLog.ip" :location="selectedLog.location" :carrier="selectedLog.carrier" class="text-foreground" />
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">执行结果</p>
              <p class="font-medium" :class="selectedLog.success ? 'text-green-500' : 'text-red-500'">
                {{ selectedLog.success ? '成功' : '失败' }}
              </p>
            </div>
          </div>

          <div
            v-if="selectedLog.detail"
            class="relative rounded-lg border border-border/60 bg-muted/10 px-3 py-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5"
            data-testid="operation-log-detail-section"
          >
            <p class="pr-24 text-sm text-foreground leading-relaxed sm:pr-0" data-testid="operation-log-detail-value">{{ selectedLog.detail }}</p>
            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
              操作详情
            </span>
          </div>

          <div
            v-if="selectedLog.target_id"
            class="relative rounded-lg border border-border/60 bg-muted/10 px-3 py-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5"
            data-testid="operation-log-target-section"
          >
            <p class="pr-20 text-sm text-foreground font-mono break-all sm:pr-0" data-testid="operation-log-target-value">{{ selectedLog.target_id }}</p>
            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 sm:hidden dark:text-cyan-400">
              目标 ID
            </span>
          </div>

          <div v-if="selectedLog.error" class="relative rounded-lg border border-red-500/20 bg-red-500/10 px-3 py-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
            <p class="pr-24 text-sm text-red-500 leading-relaxed sm:pr-0">{{ selectedLog.error }}</p>
            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-red-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-red-500 sm:hidden">
              错误信息
            </span>
          </div>

          <div
            v-if="selectedLog.user_agent"
            class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5"
            data-testid="operation-log-user-agent-section"
          >
            <p class="text-xs text-muted-foreground break-all" data-testid="operation-log-user-agent-value">{{ selectedLog.user_agent }}</p>
            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-slate-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-slate-600 sm:hidden dark:text-slate-400">
              User Agent
            </span>
          </div>
        </div>

        <div v-if="selectedLog" class="hidden text-sm sm:block">
          <div class="divide-y divide-border/60">
            <div class="grid gap-x-8 gap-y-2 py-2 sm:grid-cols-2">
              <div data-testid="operation-log-detail-operator" class="flex min-w-0 items-center gap-3"><span class="shrink-0 text-xs text-muted-foreground">操作人</span><div class="flex min-w-0 flex-1 items-center justify-between gap-2"><div class="flex min-w-0 items-center gap-2"><IdenticonAvatar :seed="getOperatorSeed(selectedLog)" kind="admin" size="xs" :label="`${getOperatorLabel(selectedLog)}头像`" /><span class="min-w-0 truncate text-sm font-medium">{{ getOperatorLabel(selectedLog) }}</span></div><span class="shrink-0 font-mono text-xs text-muted-foreground">{{ selectedLog.app_id || '全局' }}</span></div></div>
              <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">操作时间</span><span class="min-w-0 truncate text-right tabular-nums">{{ formatDateTime(selectedLog.created_at) }}</span></div>
              <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">所属模块</span><Badge variant="outline" :class="getModuleStyle(selectedLog.module)">{{ getModuleLabel(selectedLog.module) }}</Badge></div>
              <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">操作类型</span><span class="min-w-0 truncate text-right">{{ getActionLabel(selectedLog.action) }}</span></div>
              <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">IP 地址</span><IPLocationText :ip="selectedLog.ip" :location="selectedLog.location" :carrier="selectedLog.carrier" class="min-w-0 text-right" /></div>
              <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">执行结果</span><span :class="selectedLog.success ? 'text-green-500' : 'text-red-500'">{{ selectedLog.success ? '成功' : '失败' }}</span></div>
            </div>
            <div v-if="selectedLog.detail" class="flex min-w-0 items-start justify-between gap-4 py-2"><span class="shrink-0 text-xs text-muted-foreground">操作详情</span><span class="min-w-0 text-right leading-relaxed">{{ selectedLog.detail }}</span></div>
            <div v-if="selectedLog.target_id" class="flex min-w-0 items-start justify-between gap-4 py-2"><span class="shrink-0 text-xs text-muted-foreground">目标 ID</span><span class="min-w-0 break-all text-right font-mono">{{ selectedLog.target_id }}</span></div>
            <div v-if="selectedLog.error" class="flex min-w-0 items-start justify-between gap-4 py-2"><span class="shrink-0 text-xs text-muted-foreground">错误信息</span><span class="min-w-0 text-right leading-relaxed text-red-500">{{ selectedLog.error }}</span></div>
            <div v-if="selectedLog.user_agent" class="py-2"><span class="text-xs text-muted-foreground">User Agent</span><pre data-testid="operation-log-desktop-user-agent-value" class="mt-1.5 max-h-24 overflow-y-auto whitespace-pre-wrap break-all border-l-2 border-border/60 pl-3 font-mono text-xs leading-relaxed text-muted-foreground">{{ selectedLog.user_agent }}</pre></div>
          </div>
        </div>

        <DialogFooter class="sm:border-t sm:pt-3">
          <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="showDetailDialog = false">关闭</Button>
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
import { useRoute, useRouter } from 'vue-router';
import { useDebounceFn } from '@vueuse/core';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import { Badge } from '@/components/ui/badge';
import { Label } from '@/components/ui/label';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import TableStatusRow from '@/components/TableStatusRow.vue';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import UserIdentity from '@/components/UserIdentity.vue';
import IPLocationText from '@/components/IPLocationText.vue';
import ThemedTooltipText from '@/components/ThemedTooltipText.vue';
import { cn } from '@/lib/utils';
import { useAppStore } from '@/stores/app';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import FilterTabs from '@/components/FilterTabs.vue';
import { formatDateTime } from '@/utils/formatters';
import { getErrorMessage } from '@/utils/errors';
import { collectPagedCsvRows, downloadCsv } from '@/utils/pagedCsvExport';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import {
  Activity,
  XCircle,
  Search,
  Download,
  RefreshCw,
  Eye,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  CheckCircle,
  Plus,
  Pencil,
  Trash2,
  LogIn,
  LogOut,
  Settings,
  Lightbulb,
  HelpCircle,
  Database,
  Copy,
  KeyRound,
  Ban,
  Unlink,
  Unplug,
  X,
} from 'lucide-vue-next';

interface OperationLog {
  log_id: string;
  created_at: string;
  app_id: string;
  user_id: string;
  operator_username?: string;
  operator_display_name?: string;
  operator_role?: string;
  module: string;
  action: string;
  target_id: string;
  detail: string;
  ip: string;
  location?: string;
  carrier?: string;
  user_agent: string;
  success: boolean;
  error: string;
}

interface OperationLogQueryParams {
  page?: number;
  page_size?: number;
  start_date?: string;
  end_date?: string;
  app_id?: string | null;
  scope?: string;
  module?: string;
  action_group?: string;
  level?: string;
  keyword?: string;
  organization_id?: string;
}

type OperationLogScope = 'all' | 'app' | 'global';

const appStore = useAppStore();
const toast = useToast();
const route = useRoute();
const router = useRouter();
const { isCompactDesktopViewport, isWideDesktopViewport } = useAdminViewport();
const operationLogListScrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

const logs = ref<OperationLog[]>([]);
const loading = ref(false);
const loadingVisible = ref(false);
const loaded = ref(false);
const loadError = ref('');
const total = ref(0);
let loadingTimer: ReturnType<typeof setTimeout> | null = null;
let loadSeq = 0;

const searchQuery = ref('');
const scopeFilter = ref<OperationLogScope>('all');
const moduleFilter = ref('all');
const actionGroupFilter = ref('all');
const levelFilter = ref('all');
// The enterprise dashboard links here with ?org= to show what was done to one organization.
const organizationFilter = computed(() => typeof route.query.org === 'string' ? route.query.org : '');
const organizationName = ref('');
// An organization's record reaches back further than today, so its view starts from all dates.
const dateRange = ref(organizationFilter.value ? 'all' : 'today');
const currentPage = ref(1);
const pageSize = 15;
const isRefreshing = ref(false);

const showDetailDialog = ref(false);
const selectedLog = ref<OperationLog | null>(null);
const expandedLogId = ref<string | null>(null);

const scopeOptions: Array<{ value: OperationLogScope; label: string }> = [
  { value: 'all', label: '全部日志' },
  { value: 'app', label: '当前应用' },
  { value: 'global', label: '全局操作' },
];
const moduleOptions = [
  { value: 'all', label: '全部模块' },
  { value: 'account', label: '账户管理' },
  { value: 'app', label: '应用管理' },
  { value: 'app_version', label: '应用版本' },
  { value: 'agent', label: '游商管理' },
  { value: 'agent_audit', label: '提卡审计' },
  { value: 'card', label: '卡密管理' },
  { value: 'enterprise', label: '企业用户' },
  { value: 'cloud_var', label: '动态配置' },
  { value: 'link_host', label: '直链托管' },
  { value: 'cloud_function', label: '云端函数' },
  { value: 'push_message', label: '消息推送' },
  { value: 'data_host', label: '云端存档' },
  { value: 'order', label: '交易订单' },
  { value: 'refund', label: '退款审批' },
  { value: 'merchant_config', label: '收款配置' },
  { value: 'store_link', label: '专属链接' },
  { value: 'pay_case', label: '对账差异' },
  { value: 'sales_ledger', label: '销售流水' },
  { value: 'commission', label: '佣金结算' },
  { value: 'payment_channel', label: '收款渠道' },
  { value: 'pricing', label: '商品定价' },
  { value: 'product', label: '商品管理' },
  { value: 'promotion', label: '优惠活动' },
  { value: 'security_center', label: '安全中心' },
  { value: 'session', label: '会话管理' },
  { value: 'store_notice', label: '商城公告' },
  { value: 'supply_order', label: '供货订单' },
  { value: 'system_changelog', label: '更新日志' },
  { value: 'system_config', label: '系统配置' },
  { value: 'webhook', label: '网络钩子' },
  { value: 'alert', label: '告警渠道' },
];
const actionGroupOptions = [
  { value: 'all', label: '全部操作' },
  { value: 'data_change', label: '数据变更' },
  { value: 'account_permission', label: '账号与权限' },
  { value: 'secrets_tokens', label: '密钥与令牌' },
  { value: 'payment_fulfillment', label: '支付与履约' },
  { value: 'system_config', label: '系统与配置' },
];
const levelOptions = [
  { value: 'all', label: '全部' },
  { value: 'info', label: '正常' },
  { value: 'warning', label: '警告' },
  { value: 'error', label: '异常' },
];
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

const applyOperationLogFilters = (params: OperationLogQueryParams) => {
  params.scope = scopeFilter.value;
  if (scopeFilter.value === 'app' && appStore.currentAppId) {
    params.app_id = appStore.currentAppId;
  }
  if (moduleFilter.value !== 'all') {
    params.module = moduleFilter.value;
  }
  if (actionGroupFilter.value !== 'all') {
    params.action_group = actionGroupFilter.value;
  }
  if (levelFilter.value !== 'all') {
    params.level = levelFilter.value;
  }
  if (searchQuery.value.trim()) {
    params.keyword = searchQuery.value.trim();
  }
  if (organizationFilter.value) {
    params.organization_id = organizationFilter.value;
  }
  return params;
};

const loadLogs = async (refresh = false) => {
  const seq = ++loadSeq;
  const hadCachedItems = logs.value.length > 0;
  if (refresh && hadCachedItems) {
    isRefreshing.value = true;
  } else {
    loading.value = true;
    if (!loaded.value) {
      clearSafeTimeout(loadingTimer);
      loadingTimer = setSafeTimeout(() => {
        if (loading.value && !loaded.value) {
          loadingVisible.value = true;
        }
      }, 150);
    }
  }
  loadError.value = '';
  try {
    const params = applyOperationLogFilters({
      page: currentPage.value,
      page_size: pageSize,
      ...getDateRangeParams(dateRange.value),
    });

    const res = await api.get('logs/operation', { params });
    if (seq !== loadSeq) return false;
    logs.value = res.data.items || [];
    total.value = res.data.total || 0;
    loaded.value = true;
    return true;
  } catch (err: unknown) {
    if (seq !== loadSeq) return false;
    loadError.value = getErrorMessage(err, '加载操作日志失败，请稍后重试');
    toast.error(loadError.value);
    return false;
  } finally {
    if (seq === loadSeq) {
      clearSafeTimeout(loadingTimer);
      loadingTimer = null;
      loadingVisible.value = false;
      loading.value = false;
      isRefreshing.value = false;
    }
  }
};

const totalLogs = computed(() => total.value);
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize)));

const getModuleLabel = (module: string) => {
  const labels: Record<string, string> = {
    account: '账户管理',
    app: '应用管理',
    app_version: '应用版本',
    agent: '游商管理',
    agent_audit: '提卡审计',
    end_user: '用户档案',
    appeal: '申诉处理',
    oauth_app: '登录应用',
    mcp: 'MCP 调用',
    card: '卡密管理',
    enterprise: '企业用户',
    cloud_var: '动态配置',
    link_host: '直链托管',
    cloud_function: '云端函数',
    push_message: '消息推送',
    data_host: '云端存档',
    // Rows the old storage index wrote before data hosting replaced it
    cloud_storage: '云存储',
    order: '交易订单',
    refund: '退款审批',
    shop_order: '商城订单',
    store_notice: '商城公告',
    merchant_config: '收款配置',
    store_link: '专属链接',
    pay_case: '对账差异',
    sales_ledger: '销售流水',
    commission: '佣金结算',
    payment_channel: '收款渠道',
    pricing: '商品定价',
    product: '商品管理',
    promotion: '优惠活动',
    security_center: '安全中心',
    session: '会话管理',
    supply_order: '供货订单',
    system_changelog: '更新日志',
    system_config: '系统配置',
    webhook: '网络钩子',
    alert: '告警渠道',
    user: '用户管理',
    license: '授权管理',
    market: '商城管理',
    system: '系统设置',
    audit: '审计管理',
  };
  return labels[module] || module;
};

const getOperatorRoleLabel = (role?: string) => {
  const labels: Record<string, string> = {
    super_admin: '超级管理',
    admin: '普通管理',
    auditor: '系统审计',
    readonly_ops: '只读运维',
  };
  return role ? labels[role] : '';
};

const getOperatorLabel = (log: OperationLog) => {
  // 游商的操作记在会长的日志里，操作人显示为"游商 名称"
  if (log.operator_role === 'agent') return `游商 ${log.operator_display_name || log.operator_username || '已删除'}`;
  // Enterprise admins of the owner's organizations show the same way.
  if (log.operator_role === 'org_admin') return `企业管理 ${log.operator_username || '已删除'}`;
  return getOperatorRoleLabel(log.operator_role) || log.operator_display_name || log.operator_username || '管理员';
};

const getOperatorSeed = (log: OperationLog) => {
  return log.user_id;
};

const getModuleStyle = (module: string) => {
  const styles: Record<string, string> = {
    account: 'border-blue-500/50 text-blue-500',
    app: 'border-cyan-500/50 text-cyan-500',
    app_version: 'border-sky-500/50 text-sky-500',
    agent: 'border-violet-500/50 text-violet-500',
    agent_audit: 'border-indigo-500/50 text-indigo-500',
    card: 'border-green-500/50 text-green-500',
    enterprise: 'border-primary/50 text-primary',
    cloud_var: 'border-teal-500/50 text-teal-500',
    link_host: 'border-teal-500/50 text-teal-500',
    cloud_function: 'border-teal-500/50 text-teal-500',
    push_message: 'border-teal-500/50 text-teal-500',
    data_host: 'border-teal-500/50 text-teal-500',
    order: 'border-pink-500/50 text-pink-500',
    refund: 'border-pink-500/50 text-pink-500',
    shop_order: 'border-pink-500/50 text-pink-500',
    store_notice: 'border-lime-500/50 text-lime-600',
    merchant_config: 'border-primary/50 text-primary',
    store_link: 'border-primary/50 text-primary',
    pay_case: 'border-primary/50 text-primary',
    sales_ledger: 'border-primary/50 text-primary',
    commission: 'border-violet-500/50 text-violet-500',
    payment_channel: 'border-purple-500/50 text-purple-500',
    pricing: 'border-primary/50 text-primary',
    product: 'border-fuchsia-500/50 text-fuchsia-500',
    promotion: 'border-primary/50 text-primary',
    security_center: 'border-amber-500/50 text-amber-500',
    session: 'border-gray-500/50 text-gray-500',
    supply_order: 'border-pink-500/50 text-pink-500',
    system_changelog: 'border-amber-500/50 text-amber-500',
    system_config: 'border-amber-500/50 text-amber-500',
    webhook: 'border-orange-500/50 text-orange-500',
    alert: 'border-primary/50 text-primary',
    user: 'border-blue-500/50 text-blue-500',
    license: 'border-green-500/50 text-green-500',
    market: 'border-purple-500/50 text-purple-500',
    system: 'border-amber-500/50 text-amber-500',
    audit: 'border-gray-500/50 text-gray-500',
  };
  return styles[module] || '';
};

const getActionIcon = (action: string) => {
  const icons: Record<string, Component> = {
    create: Plus,
    update: Pencil,
    delete: Trash2,
    login: LogIn,
    logout: LogOut,
    config: Settings,
    export: Download,
    upload: Download,
    batch: Database,
    batch_update: Database,
    batch_delete: Trash2,
    generate: Plus,
    reset_password: Settings,
    force_password_change: Settings,
    revoke_session: LogOut,
    revoke_sessions: LogOut,
    unlock: Settings,
    regenerate_secrets: Settings,
    get_secrets: Eye,
    status_change: Pencil,
    program: Settings,
    recharge: Plus,
    update_config: Settings,
    sort: Database,
    test: Activity,
    test_email: Activity,
    test_sms: Activity,
    pay_refs: Settings,
    open_link: Plus,
    rotate_link: RefreshCw,
    retire_link: Ban,
    resolve: CheckCircle,
    generate_reset_code: Settings,
    freeze: Settings,
    unfreeze: Settings,
    update_remark: Pencil,
    deliver: CheckCircle,
    process: Activity,
    cancel: XCircle,
    retry: RefreshCw,
    publish: CheckCircle,
    revoke: Ban,
    code_sign_key: KeyRound,
    manifest: CheckCircle,
    disconnect: Unplug,
    unbind_device: Unlink,
    unbind_oauth: Unlink,
    set_account: Settings,
    pause: XCircle,
    resume: CheckCircle,
    send: Activity,
    kick: LogOut,
    kick_user: LogOut,
    clean: Trash2,
    approve: CheckCircle,
    reject: XCircle,
    run: Activity,
    health_check: Activity,
    health_check_all: Activity,
    refresh_cert: RefreshCw,
    delete_deliveries: Trash2,
    replay_delivery: RefreshCw,
		reconcile_receipt: CheckCircle,
		resend_notification: Activity,
		reveal: Eye,
    copy: Copy,
    fetch_codes: KeyRound,
    issue_trial: Plus,
    report_lost_dog: Settings,
    // The three steps of an appeal against a risk enforcement
    appeal_accept: CheckCircle,
    appeal_resolve: CheckCircle,
    appeal_reply: Activity,
    release_enforcement: Unlink,
    // A line's cloud vendor account behind its cloud functions
    account_save: Settings,
    account_rotate: KeyRound,
    // A line's data hosting: its quota per person and the files people keep
    quota_save: Settings,
    quota_off: Ban,
    object_delete: Trash2,
    // Operations on an organization, by its owner or its enterprise admins
    disable: Ban,
    enable: CheckCircle,
    create_account: Plus,
    create_card: Plus,
    enroll_dog: Plus,
    erase_credential: Trash2,
    grant: CheckCircle,
    ungrant: XCircle,
    drop_device: Trash2,
    create_admin: Plus,
    reset_admin_password: Settings,
    disable_admin: Ban,
    enable_admin: CheckCircle,
    delete_admin: Trash2,
    data_export: Download,
		mcp_token_create: KeyRound,
		mcp_token_reveal: Eye,
		mcp_token_view: Eye,
		mcp_token_revoke: KeyRound,
  };
  return icons[action] || Activity;
};

const getActionLabel = (action: string) => {
  const labels: Record<string, string> = {
    create: '新增',
    update: '修改',
    delete: '删除',
    login: '登录',
    logout: '登出',
    config: '配置',
    export: '导出',
    upload: '上传',
    batch: '批量操作',
    batch_update: '批量修改',
    batch_delete: '批量删除',
    generate: '生成',
    reset_password: '重置密码',
    force_password_change: '必须改密',
    revoke_session: '注销会话',
    revoke_sessions: '注销全部会话',
    unlock: '解除锁定',
    regenerate_secrets: '重置密钥',
    get_secrets: '查看密钥',
    status_change: '状态变更',
    // The owner's agent program
    program: '分销方案',
    recharge: '充值',
    update_config: '更新配置',
    sort: '排序',
    test: '测试',
    test_email: '测试邮件',
    test_sms: '测试短信',
    // A line's per-wallet pick of the owner's merchant configs
    pay_refs: '各线挑用',
    open_link: '开链接',
    rotate_link: '换链接',
    retire_link: '收回链接',
    // Closing a payment case with its finding
    resolve: '结案',
    generate_reset_code: '生成重置码',
    freeze: '冻结',
    unfreeze: '解冻',
    update_remark: '更新备注',
    deliver: '发货',
    process: '处理',
    cancel: '取消',
    retry: '重试',
    publish: '发布',
    revoke: '吊销',
    code_sign_key: '代码签名公钥',
    manifest: '交清单',
    disconnect: '断开设备',
    unbind_device: '解绑设备',
    unbind_oauth: '解绑社交',
    set_account: '设置账密',
    pause: '暂停',
    resume: '恢复',
    send: '发送',
    kick: '踢出会话',
    kick_user: '踢出用户',
    clean: '清理',
    approve: '批准',
    reject: '拒绝',
    run: '运行',
    health_check: '健康检查',
    health_check_all: '全部健康检查',
    refresh_cert: '刷新证书',
    delete_deliveries: '删除投递日志',
    replay_delivery: '重放投递',
		reconcile_receipt: '核对付款收据',
		resend_notification: '重发通知',
		reveal: '查看',
		copy: '复制',
    // 游商在门户里做的操作
    fetch_codes: '取卡号',
    issue_trial: '发试用卡',
    report_lost_dog: '挂失硬锁',
    // The three steps of an appeal against a risk enforcement
    appeal_accept: '受理申诉',
    appeal_resolve: '裁决申诉',
    appeal_reply: '发送申诉结果',
    release_enforcement: '解除处置',
    // A line's cloud vendor account behind its cloud functions
    account_save: '保存云账号',
    account_rotate: '换云账号密钥',
    // A line's data hosting: its quota per person and the files people keep
    quota_save: '设置托管额度',
    quota_off: '关闭数据托管',
    object_delete: '删除托管文件',
    // Operations on an organization, by its owner or its enterprise admins
    disable: '停用',
    enable: '启用',
    create_account: '新建账号',
    create_card: '新建卡号',
    enroll_dog: '登记硬锁',
    erase_credential: '注销凭据',
    grant: '加入名单',
    ungrant: '移出名单',
    drop_device: '删除设备',
    create_admin: '新建管理账号',
    reset_admin_password: '重置管理口令',
    disable_admin: '停用管理账号',
    enable_admin: '启用管理账号',
    delete_admin: '删除管理账号',
    data_export: '导出数据',
		mcp_token_create: '创建 MCP Token',
		mcp_token_reveal: '展示 MCP Token',
		mcp_token_view: '查看 MCP Token',
		mcp_token_revoke: '撤销 MCP Token',
    batch_ban: '批量封禁',
    batch_unban: '批量解封',
    batch_set_expired: '批量过期',
    batch_hide: '批量隐藏',
    batch_unhide: '批量恢复显示',
    batch_add_time: '批量增加时长',
    batch_add_points: '批量增加点数',
    batch_deduct_time: '批量扣除时长',
    batch_deduct_points: '批量扣除点数',
    batch_freeze: '批量冻结',
    batch_unfreeze: '批量解冻',
    batch_disable: '批量禁用',
    batch_enable: '批量启用',
  };
  return labels[action] || action;
};

const refreshLogs = async () => {
  const loaded = await loadLogs(true);
  if (loaded) {
    toast.success('操作日志已刷新');
  }
};

const viewDetail = (log: OperationLog) => {
  selectedLog.value = log;
  showDetailDialog.value = true;
};

const toggleLogDetail = (logId: string) => {
  expandedLogId.value = expandedLogId.value === logId ? null : logId;
};

const exportLogs = async () => {
  try {
    const params = applyOperationLogFilters({
      ...getDateRangeParams(dateRange.value),
    });

    const headers = ['时间', '模块', '操作', '目标ID', '详情', 'IP地址', 'User Agent', '成功', '错误信息'];
    const { rows, count } = await collectPagedCsvRows<OperationLog>(
      async (page, pageSize) => {
        const res = await api.get('logs/operation', { params: { ...params, page, page_size: pageSize } });
        return { items: res.data.items || [], total: res.data.total };
      },
      (log) => [
        log.created_at || '',
        log.module || '',
        log.action || '',
        log.target_id || '',
        log.detail || '',
        log.ip || '',
        log.user_agent || '',
        log.success ? '是' : '否',
        log.error || '',
      ],
    );

    downloadCsv(`操作日志_${new Date().toISOString().slice(0, 10)}.csv`, headers, rows);
    toast.success(`已导出 ${count} 条操作日志`);
  } catch (err: unknown) {
    toast.error(getErrorMessage(err, '导出失败'));
  }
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
    title: '操作日志说明',
    content: [
      '【日志级别】正常对应成功操作，警告对应敏感操作，异常对应失败操作。',
      '【模块分类】日志按真实写入模块分类，包括账户管理、应用管理、游商管理、卡密管理、安全中心等。',
      '【时间筛选】支持按今日、本周、本月换算成真实日期范围查询。',
      '【安全审计】所有操作都会记录 IP 地址和 User Agent，用于安全审计和问题追踪。',
      '【数据导出】可将当前筛选结果导出为 CSV，方便合规审计和问题排查。',
    ],
    paged: true,
    currentIndex: 0,
  };
};

watch(() => appStore.currentAppId, () => {
  if (!appStore.currentAppId && scopeFilter.value === 'app') {
    scopeFilter.value = 'all';
    return;
  }
  currentPage.value = 1;
  loadLogs();
});

const debouncedLoadLogs = useDebounceFn(() => {
  loadLogs();
}, 300);

watch(organizationFilter, async id => {
  organizationName.value = '';
  if (!id) return;
  try {
    const res = await api.get(`/license/enterprises/${encodeURIComponent(id)}`);
    if (id === organizationFilter.value) organizationName.value = res.data.name || '';
  } catch {
    // The list itself says whether the organization can be read; the notice falls back to a generic name.
  }
}, { immediate: true });

const clearOrganizationFilter = () => {
  const query = { ...route.query };
  delete query.org;
  void router.replace({ query });
};

watch([scopeFilter, moduleFilter, actionGroupFilter, levelFilter, dateRange, searchQuery, organizationFilter], () => {
  if (currentPage.value !== 1) {
    currentPage.value = 1;
    return;
  }
  debouncedLoadLogs();
});

watch(currentPage, () => {
  loadLogs();
});

onMounted(() => {
  loadLogs();
});
</script>
