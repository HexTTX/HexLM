/******************************************************************************
 *  File: frontend/src/views/audit/ScriptErrorLog.vue
 *  Description: Vue component ScriptErrorLog for ScriptErrorLog, with script setup and template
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
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { computed, onMounted, ref, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import ListEmptyState from '@/components/ListEmptyState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import TableStatusRow from '@/components/TableStatusRow.vue';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import UserIdentity from '@/components/UserIdentity.vue';
import IPLocationText from '@/components/IPLocationText.vue';
import ThemedTooltipText from '@/components/ThemedTooltipText.vue';
import {
  AlertTriangle,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Download,
  Eye,
  HelpCircle,
  Lightbulb,
  RefreshCw,
  Search,
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { useToast } from '@/composables/useToast';
import { usePermission } from '@/composables/usePermission';
import { useAppStore } from '@/stores/app';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { formatDateTime } from '@/utils/formatters';
import { getErrorMessage } from '@/utils/errors';
import api from '@/lib/axios';
import FilterTabs from '@/components/FilterTabs.vue';

interface ScriptErrorLog {
  id: number;
  created_at: string;
  app_id: string;
  license_user_id: string;
  username: string;
  session_id: string;
  device_id: string;
  device_info: string;
  client_version: string;
  ip: string;
  location?: string;
  carrier?: string;
  user_agent: string;
  level: string;
  module: string;
  error_code: string;
  message: string;
  stack: string;
  file_name: string;
  line_no: number;
  column_no: number;
  extra_data: string;
}


interface ScriptErrorQueryParams {
  page: number;
  page_size: number;
  app_id?: string | null;
  keyword?: string;
  level?: string;
  module?: string;
}

const PAGE_SIZE = 20;

const toast = useToast();
const { can } = usePermission();
const appStore = useAppStore();
const { isWideDesktopViewport } = useAdminViewport();
const scriptErrorScrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

const logs = ref<ScriptErrorLog[]>([]);
const loading = ref(false);
const loadingVisible = ref(false);
const loaded = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
let loadingTimer: ReturnType<typeof setTimeout> | null = null;
let loadSeq = 0;
const exporting = ref(false);
const total = ref(0);
const currentPage = ref(1);
const searchQuery = ref('');
const levelFilter = ref('all');
const moduleFilter = ref('');
const detailDialogOpen = ref(false);
const viewingLog = ref<ScriptErrorLog | null>(null);
const detailContextExpanded = ref(false);
const expandedErrorId = ref<number | null>(null);
const levelOptions = [
  { value: 'all', label: '全部' },
  { value: 'warn', label: '警告' },
  { value: 'error', label: '异常' },
  { value: 'fatal', label: '致命' },
];

const infoDialog = ref({
  open: false,
  title: '',
  content: [] as string[],
  currentIndex: 0
});

const canViewApps = computed(() => can('app:view'));
// Auditors lack app:view so appStore.currentAppId stays null; query globally without app_id.
const canQueryLogs = computed(() => Boolean(appStore.currentAppId) || !canViewApps.value);
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));

const levelMeta: Record<string, { label: string; dot: string; badge: string }> = {
  debug: { label: '调试', dot: 'bg-slate-400', badge: 'border-slate-500/30 text-slate-500' },
  info: { label: '信息', dot: 'bg-sky-500', badge: 'border-sky-500/30 text-sky-500' },
  warn: { label: '警告', dot: 'bg-amber-500', badge: 'border-amber-500/30 text-amber-500' },
  warning: { label: '警告', dot: 'bg-amber-500', badge: 'border-amber-500/30 text-amber-500' },
  error: { label: '异常', dot: 'bg-rose-500', badge: 'border-rose-500/30 text-rose-500' },
  fatal: { label: '致命', dot: 'bg-violet-500', badge: 'border-violet-500/30 text-violet-500' }
};

const buildParams = (page = currentPage.value, pageSize = PAGE_SIZE) => {
  const params: ScriptErrorQueryParams = {
    page,
    page_size: pageSize
  };

  if (appStore.currentAppId) {
    params.app_id = appStore.currentAppId;
  }
  if (searchQuery.value.trim()) {
    params.keyword = searchQuery.value.trim();
  }
  if (levelFilter.value !== 'all') {
    params.level = levelFilter.value;
  }
  if (moduleFilter.value.trim()) {
    params.module = moduleFilter.value.trim();
  }

  return params;
};

const stopLoadingDelay = () => {
  clearSafeTimeout(loadingTimer);
  loadingTimer = null;
  loadingVisible.value = false;
};

const loadLogs = async (refresh = false) => {
  const seq = ++loadSeq;
  if (!canQueryLogs.value) {
    stopLoadingDelay();
    logs.value = [];
    total.value = 0;
    loadError.value = '';
    loading.value = false;
    loaded.value = false;
    isRefreshing.value = false;
    return false;
  }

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
    const res = await api.get('logs/script-errors', { params: buildParams() });
    if (seq !== loadSeq) return false;
    logs.value = res.data.items || [];
    total.value = res.data.total || 0;
    loaded.value = true;
    return true;
  } catch (err: unknown) {
    if (seq !== loadSeq) return false;
    loadError.value = getErrorMessage(err, '加载脚本错误日志失败，请稍后重试');
    toast.error(loadError.value);
    return false;
  } finally {
    if (seq === loadSeq) {
      stopLoadingDelay();
      loading.value = false;
      isRefreshing.value = false;
    }
  }
};


const refreshLogs = async () => {
  const loaded = await loadLogs(true);
  if (loaded) {
    toast.success('脚本错误日志已刷新');
  }
};

const viewDetail = (log: ScriptErrorLog) => {
  viewingLog.value = log;
  detailContextExpanded.value = false;
  detailDialogOpen.value = true;
};

const isLongDetailText = (value: string, maxLength = 120) => value.length > maxLength || /[\r\n]/.test(value);

const formatLogLocation = (log: ScriptErrorLog, fallback = '-') => {
  if (!log.line_no) {
    return log.file_name || fallback;
  }
  return `${log.file_name || fallback}:${log.line_no}:${log.column_no || 0}`;
};

const formatLogPosition = (log: ScriptErrorLog) =>
  log.line_no ? `${log.line_no}:${log.column_no || 0}` : '位置未知';

const getLevelLabel = (level?: string) => levelMeta[level || '']?.label || level || '-';

const toggleErrorDetail = (id: number) => {
  expandedErrorId.value = expandedErrorId.value === id ? null : id;
};

const csvEscape = (value: unknown) => `"${String(value ?? '').replace(/"/g, '""')}"`;

const exportLogs = async () => {
  if (!canQueryLogs.value || exporting.value) {
    return;
  }

  exporting.value = true;
  try {
    const exportItems: ScriptErrorLog[] = [];
    let page = 1;
    const exportPageSize = 100;

    while (true) {
      const res = await api.get('logs/script-errors', {
        params: buildParams(page, exportPageSize)
      });
      const items = res.data.items || [];
      const totalCount = res.data.total || 0;

      exportItems.push(...items);

      if (exportItems.length >= totalCount || items.length < exportPageSize) {
        break;
      }
      page += 1;
    }

    const headers = ['时间', '级别', '模块', '错误码', '错误信息', '文件', '行列', '用户名', '授权用户ID', '设备ID', '客户端版本', '会话ID', 'IP地址'];
    const rows = exportItems.map((log) => [
      formatDateTime(log.created_at),
      getLevelLabel(log.level),
      log.module || '-',
      log.error_code || '-',
      log.message || '-',
      log.file_name || '-',
      formatLogLocation(log),
      log.username || '-',
      log.license_user_id || '-',
      log.device_id || '-',
      log.client_version || '-',
      log.session_id || '-',
      log.ip || '-'
    ]);

    const csv = [headers, ...rows]
      .map((row) => row.map(csvEscape).join(','))
      .join('\n');
    const blob = new Blob(['\uFEFF' + csv], { type: 'text/csv;charset=utf-8;' });
    const link = document.createElement('a');
    link.href = URL.createObjectURL(blob);
    link.download = `脚本错误日志_${new Date().toISOString().slice(0, 10)}.csv`;
    link.click();
    URL.revokeObjectURL(link.href);

    toast.success(`已导出 ${exportItems.length} 条错误日志`);
  } catch (err: unknown) {
    toast.error(getErrorMessage(err, '导出脚本错误日志失败'));
  } finally {
    exporting.value = false;
  }
};

const showHelp = () => {
  infoDialog.value = {
    open: true,
    title: '脚本错误日志说明',
    content: [
      '这里展示客户端主动上报的脚本异常，可按错误级别、模块、关键字筛选具体问题。',
      '如果客户端带了会话令牌，日志会自动关联到授权用户、会话和设备信息，便于定位个体问题。',
      '顶部统计卡片用于快速判断当日波动、致命错误数量以及影响用户范围。',
      '详情弹窗会显示错误堆栈、文件位置、设备信息和原始附加数据，适合直接排查线上问题。'
    ],
    currentIndex: 0
  };
};

watch(() => [appStore.currentAppId, canViewApps.value], async () => {
  currentPage.value = 1;
  await loadLogs();
});

watch(currentPage, () => {
  loadLogs();
});

const debouncedLoadLogs = useDebounceFn(() => {
  loadLogs();
}, 300);

watch([searchQuery, levelFilter, moduleFilter], () => {
  if (currentPage.value !== 1) {
    currentPage.value = 1;
    return;
  }
  debouncedLoadLogs();
});

onMounted(async () => {
  await loadLogs();
});
</script>

<template>
  <div data-testid="script-error-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
    <Teleport to="#page-header-actions" defer>
      <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="exportLogs" :disabled="!canQueryLogs || logs.length === 0 || exporting">
        <Download class="w-3.5 h-3.5 mr-1.5" />
        {{ exporting ? '导出中' : '导出' }}
      </Button>
    </Teleport>

    <Teleport v-if="hasAppFilterActions && canQueryLogs" to="#app-filter-actions" defer>
      <Button
        data-testid="script-error-mobile-export-button"
        variant="outline"
        size="icon"
        class="app-control-panel h-8 w-8 !flex-none sm:hidden"
        aria-label="导出脚本错误"
        :disabled="!canQueryLogs || logs.length === 0 || exporting"
        @click="exportLogs"
      >
        <Download class="w-3.5 h-3.5" />
      </Button>
    </Teleport>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
      <TooltipButton label="脚本错误说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
        <Lightbulb class="w-4 h-4" />
        <span class="sr-only">脚本错误说明</span>
      </TooltipButton>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="script-error-header-refresh" label="刷新脚本错误日志" :loading="isRefreshing" :disabled="!canQueryLogs" @refresh="refreshLogs">
      <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshLogs" :disabled="!canQueryLogs || isRefreshing">
        <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
      </Button>
    </CompactDesktopRefreshButton>

    <div class="flex flex-wrap items-stretch gap-2 sm:items-center" :class="{ 'opacity-50 pointer-events-none': !canQueryLogs }">
      <div class="relative min-w-0 flex-1 sm:min-w-[220px] sm:flex-1">
        <label for="script-error-search" class="sr-only">搜索脚本错误日志</label>
        <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
        <Input id="script-error-search" v-model="searchQuery" aria-label="搜索脚本错误日志" placeholder="搜索错误信息、文件名、用户名或设备 ID" class="app-control-panel h-9 pl-9" :disabled="!canQueryLogs" />
      </div>
      <label for="script-error-module" class="sr-only">按模块筛选</label>
      <Input id="script-error-module" v-model="moduleFilter" aria-label="按模块筛选" placeholder="模块名" class="app-control-panel h-9 w-24 shrink-0 sm:w-36" :disabled="!canQueryLogs" />
      <div class="flex w-auto shrink-0 items-center gap-2 sm:w-auto">
        <label id="script-error-level-filter-label" for="script-error-level-filter" class="sr-only">筛选错误级别</label>
        <Select :model-value="levelFilter" @update:model-value="value => levelFilter = value as string">
          <SelectTrigger
            id="script-error-level-filter"
            data-testid="script-error-level-filter-select"
            class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
            aria-labelledby="script-error-level-filter-label"
            :disabled="!canQueryLogs"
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
          ariaLabel="筛选错误级别"
          test-id="script-error-level-filter-tabs"
          option-test-id-prefix="script-error-level-filter-chip"
          class="hidden sm:inline-flex"
          :disabled="!canQueryLogs"
          @update:model-value="value => levelFilter = value"
        />
      </div>
    </div>

    <div
      :ref="scriptErrorScrollbarAlignment.setScrollContainer"
      data-testid="script-error-list-scroll"
      class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
    >
    <div :ref="scriptErrorScrollbarAlignment.setContentContainer" data-testid="script-error-content" class="space-y-3 md:space-y-4">
    <StaleDataAlert
      v-if="loadError && logs.length > 0"
      title="当前显示的是上次成功加载的脚本错误日志"
      :message="loadError"
      @retry="refreshLogs"
    />

    <ListEmptyState v-if="!canQueryLogs" :icon="AlertTriangle" message="暂无数据，请先创建应用" compact />

    <div v-else-if="!loaded && loadingVisible" class="py-12 xl:hidden">
      <ListEmptyState :icon="AlertTriangle" message="正在加载脚本错误日志" compact />
    </div>

    <div v-else-if="loadError && logs.length === 0" class="py-12 xl:hidden">
      <ListEmptyState :icon="AlertTriangle" :message="loadError" compact />
    </div>

    <ListEmptyState v-else-if="loaded && logs.length === 0" :icon="AlertTriangle" message="暂无脚本错误日志" compact class="xl:hidden" />

    <div v-else-if="logs.length > 0 && !isWideDesktopViewport" class="space-y-2 xl:hidden">
      <div
        v-for="log in logs"
        :key="log.id"
        data-testid="script-error-mobile-card"
        class="app-content-panel w-full overflow-hidden rounded-lg border p-3 text-left transition-colors hover:bg-muted/30 xl:hidden"
        @click="toggleErrorDetail(log.id)"
      >
        <div class="sm:hidden">
        <div class="flex min-w-0 items-start gap-2">
          <div class="min-w-0 flex-1">
            <div class="flex min-w-0 items-center gap-2">
              <Badge variant="outline" :class="cn('shrink-0 whitespace-nowrap text-[10px]', levelMeta[log.level]?.badge || 'border-muted text-muted-foreground')">
                <span class="mr-1.5 h-1.5 w-1.5 rounded-full" :class="levelMeta[log.level]?.dot || 'bg-muted-foreground'" />
                {{ levelMeta[log.level]?.label || log.level || '-' }}
              </Badge>
              <span class="truncate text-xs text-muted-foreground">{{ log.module || '-' }}</span>
              <span v-if="log.error_code" class="truncate text-xs text-muted-foreground">{{ log.error_code }}</span>
            </div>
            <div data-testid="script-error-mobile-summary-row" class="mt-2 min-w-0">
              <p class="min-w-0 flex-1 break-words text-sm font-medium">{{ log.message || '-' }}</p>
            </div>
          </div>
          <div data-testid="script-error-mobile-actions" class="flex shrink-0 flex-col items-center gap-1">
            <button
              type="button"
              data-testid="script-error-mobile-toggle-button"
              class="flex h-6 w-6 shrink-0 items-center justify-center text-muted-foreground transition-colors hover:text-foreground"
              :aria-expanded="expandedErrorId === log.id"
              :aria-label="expandedErrorId === log.id ? '收起脚本错误详情' : '展开脚本错误详情'"
              @click.stop="toggleErrorDetail(log.id)"
            >
              <ChevronDown class="h-4 w-4 transition-transform" :class="{ 'rotate-180': expandedErrorId === log.id }" />
            </button>
              <TooltipButton
                data-testid="script-error-mobile-detail-button"
                label="查看完整详情"
                variant="ghost"
                size="icon"
                class="h-6 w-6 shrink-0 text-muted-foreground hover:text-foreground"
                @click.stop="viewDetail(log)"
              >
                <Eye class="h-3.5 w-3.5" />
              </TooltipButton>
          </div>
        </div>
        <p class="mt-2 font-mono text-xs tabular-nums text-muted-foreground">{{ formatDateTime(log.created_at) }}</p>

        <div v-if="expandedErrorId === log.id" class="mt-3 space-y-3 border-t pt-3 text-xs">
          <div class="grid grid-cols-2 gap-x-3 gap-y-2">
            <div class="min-w-0">
              <p class="text-muted-foreground">文件位置</p>
              <p class="mt-0.5 truncate">{{ formatLogLocation(log) }}</p>
            </div>
            <div class="min-w-0">
              <p class="text-muted-foreground">关联用户</p>
              <p class="mt-0.5 truncate">{{ log.username || '-' }}</p>
            </div>
            <div class="min-w-0">
              <p class="text-muted-foreground">设备 ID</p>
              <p class="mt-0.5 truncate font-mono">{{ log.device_id || '-' }}</p>
            </div>
            <div class="min-w-0">
              <p class="text-muted-foreground">客户端版本</p>
              <p class="mt-0.5 truncate">{{ log.client_version || log.device_info || '-' }}</p>
            </div>
          </div>
          <pre v-if="log.stack" class="max-h-32 overflow-auto whitespace-pre-wrap break-words rounded-md border bg-muted/20 p-2 text-xs">{{ log.stack }}</pre>
        </div>
        </div>

        <div data-testid="script-error-compact-card" class="hidden sm:block xl:hidden">
          <div class="flex min-w-0 items-center gap-2">
            <Badge variant="outline" :class="cn('shrink-0 whitespace-nowrap text-[10px]', levelMeta[log.level]?.badge || 'border-muted text-muted-foreground')">
              <span class="mr-1.5 h-1.5 w-1.5 rounded-full" :class="levelMeta[log.level]?.dot || 'bg-muted-foreground'" />
              {{ getLevelLabel(log.level) }}
            </Badge>
            <span class="min-w-0 flex-1 truncate text-xs text-muted-foreground">{{ log.module || '-' }}<template v-if="log.error_code"> · {{ log.error_code }}</template></span>
            <TooltipButton label="查看完整详情" variant="ghost" size="icon" class="h-6 w-6 shrink-0 text-muted-foreground hover:text-foreground" @click.stop="viewDetail(log)">
              <Eye class="h-3.5 w-3.5" />
            </TooltipButton>
            <button
              type="button"
              class="flex h-6 w-6 shrink-0 items-center justify-center text-muted-foreground transition-colors hover:text-foreground"
              :aria-expanded="expandedErrorId === log.id"
              :aria-label="expandedErrorId === log.id ? '收起脚本错误详情' : '展开脚本错误详情'"
              @click.stop="toggleErrorDetail(log.id)"
            >
              <ChevronDown class="h-4 w-4 transition-transform" :class="{ 'rotate-180': expandedErrorId === log.id }" />
            </button>
          </div>
          <div class="mt-2 grid grid-cols-2 gap-x-6 gap-y-1.5 text-xs">
            <div data-testid="script-error-compact-message-row" class="col-span-2 flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">错误</span><span class="min-w-0 flex-1 truncate text-right font-medium">{{ log.message || '-' }}</span></div>
            <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">文件</span><span class="min-w-0 flex-1 truncate text-right">{{ formatLogLocation(log) }}</span></div>
            <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">用户</span><span class="min-w-0 flex-1 truncate text-right">{{ log.username || '-' }}</span></div>
            <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">设备</span><span class="min-w-0 flex-1 truncate text-right font-mono">{{ log.device_id || '-' }}</span></div>
            <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">版本</span><span class="min-w-0 flex-1 truncate text-right">{{ log.client_version || log.device_info || '-' }}</span></div>
            <div class="col-span-2 flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">时间</span><span class="min-w-0 flex-1 truncate text-right">{{ formatDateTime(log.created_at) }}</span></div>
          </div>
          <pre v-if="expandedErrorId === log.id && log.stack" class="mt-2 max-h-20 overflow-auto whitespace-pre-wrap break-words rounded-md border bg-muted/20 p-2 text-xs">{{ log.stack }}</pre>
        </div>
      </div>
    </div>

    <div
      v-if="!isWideDesktopViewport && canQueryLogs && total > 0"
      data-testid="script-error-pagination-bar"
      class="mt-2 flex items-center justify-between border-t py-2 xl:hidden"
    >
      <p class="text-xs tabular-nums text-muted-foreground">
        共 <span class="font-mono font-semibold text-foreground">{{ total }}</span> 条记录，当前第 <span class="font-mono">{{ currentPage }} / {{ totalPages }}</span> 页
      </p>
      <div class="flex gap-1.5">
        <Button
          data-testid="script-error-pagination-button"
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
          data-testid="script-error-pagination-button"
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

    <Card v-if="isWideDesktopViewport && canQueryLogs" class="app-content-panel hidden shadow-none border-muted xl:block">
      <CardContent class="p-0">
        <div class="overflow-x-auto">
        <table data-testid="script-error-desktop-table" class="w-full">
          <thead class="bg-muted/30">
            <tr class="text-xs text-muted-foreground">
              <th class="text-left p-3 font-medium">用户</th>
              <th class="text-left p-3 font-medium">模块 / 错误</th>
              <th class="text-left p-3 font-medium">设备</th>
              <th class="text-left p-3 font-medium">位置</th>
              <th class="text-center p-3 font-medium">级别</th>
              <th class="text-center p-3 font-medium">时间</th>
              <th class="text-center p-3 font-medium">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y">
            <TableStatusRow v-if="!loaded && loadingVisible" :col-span="7" loading />
            <TableStatusRow
              v-else-if="loadError && logs.length === 0"
              :col-span="7"
              :icon="AlertTriangle"
              title="脚本错误日志加载失败"
              :message="loadError"
            />
            <TableStatusRow v-else-if="loaded && logs.length === 0" :col-span="7" message="暂无脚本错误日志" />
            <tr
              v-else
              v-for="log in logs"
              :key="log.id"
              class="hover:bg-muted/30 transition-colors"
            >
              <td class="p-3 align-top">
                <UserIdentity :seed="log.license_user_id" :name="log.username" :id-text="log.license_user_id" id-prefix="ID:" />
              </td>
              <td class="p-3 align-top max-w-[340px]">
                <div class="flex items-center gap-2">
                  <ThemedTooltipText
                    :text="log.module || '-'"
                    :tooltip="log.module || '-'"
                    :tooltip-test-id="`script-error-module-tooltip-${log.id}`"
                    text-class="text-sm font-medium truncate"
                  />
                  <Badge v-if="log.error_code" variant="secondary" class="whitespace-nowrap font-mono text-[10px]">{{ log.error_code }}</Badge>
                </div>
                <ThemedTooltipText
                  :text="log.message"
                  :tooltip="log.message"
                  :tooltip-test-id="`script-error-message-tooltip-${log.id}`"
                  text-class="text-xs text-muted-foreground mt-1 line-clamp-2"
                />
              </td>
              <td class="p-3 align-top">
                <p class="text-sm font-mono">{{ log.device_id || '-' }}</p>
                <ThemedTooltipText
                  :text="log.client_version || log.device_info || '-'"
                  :tooltip="log.client_version || log.device_info || '-'"
                  :tooltip-test-id="`script-error-client-tooltip-${log.id}`"
                  text-class="text-xs text-muted-foreground truncate max-w-[220px]"
                />
              </td>
              <td class="p-3 align-top">
                <p class="text-sm">{{ log.file_name || '-' }}</p>
                <p class="text-xs text-muted-foreground">
                  {{ formatLogPosition(log) }}
                </p>
              </td>
              <td class="p-3 align-top text-center">
                <Badge variant="outline" :class="cn('whitespace-nowrap text-[10px]', levelMeta[log.level]?.badge || 'border-muted text-muted-foreground')">
                  <span class="w-1.5 h-1.5 rounded-full mr-1.5" :class="levelMeta[log.level]?.dot || 'bg-muted-foreground'" />
                  {{ levelMeta[log.level]?.label || log.level || '-' }}
                </Badge>
              </td>
              <td class="p-3 align-top text-center">
                <p class="font-mono text-xs tabular-nums">{{ formatDateTime(log.created_at) }}</p>
                <p class="font-mono text-xs tabular-nums text-muted-foreground">ID: {{ log.id }}</p>
              </td>
              <td class="p-3 text-center align-top">
                <TooltipButton label="查看详情" variant="ghost" size="icon" class="h-7 w-7 text-muted-foreground hover:text-foreground" @click="viewDetail(log)">
                  <Eye class="w-4 h-4" />
                </TooltipButton>
              </td>
            </tr>
          </tbody>
        </table>
        </div>
      </CardContent>
      <div
        v-if="canQueryLogs && total > 0"
        data-testid="script-error-pagination-bar"
        class="px-3 md:px-4 py-2 border-t flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between"
      >
        <p class="text-xs tabular-nums text-muted-foreground">
          共 <span class="font-mono font-semibold text-foreground">{{ total }}</span> 条记录，当前第 <span class="font-mono">{{ currentPage }} / {{ totalPages }}</span> 页
        </p>
        <div class="flex gap-1.5">
          <Button
            data-testid="script-error-pagination-button"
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
            data-testid="script-error-pagination-button"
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
    </Card>

    </div>
    </div>

    <Dialog :open="detailDialogOpen" @update:open="detailDialogOpen = $event">
      <DialogContent class="max-w-3xl sm:max-w-[760px] sm:gap-3 sm:px-7 sm:py-4 sm:max-h-[calc(100vh-4rem)]">
        <DialogHeader class="sm:border-b sm:pb-3">
          <DialogTitle>脚本错误详情</DialogTitle>
          <DialogDescription>日志 ID: {{ viewingLog?.id }}</DialogDescription>
        </DialogHeader>

        <div v-if="viewingLog" data-testid="script-error-detail-mobile-scroll-area" class="space-y-4 sm:hidden">
          <div class="grid grid-cols-2 gap-4 text-sm sm:gap-x-8 sm:gap-y-3 sm:border-y sm:border-border/60 sm:py-4">
            <div class="space-y-1">
              <p class="text-muted-foreground">错误时间</p>
              <p>{{ formatDateTime(viewingLog.created_at) }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">错误级别</p>
              <Badge variant="outline" :class="cn('text-[10px]', levelMeta[viewingLog.level]?.badge || 'border-muted text-muted-foreground')">
                {{ levelMeta[viewingLog.level]?.label || viewingLog.level || '-' }}
              </Badge>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">所属模块</p>
              <p>{{ viewingLog.module || '-' }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">错误码</p>
              <p>{{ viewingLog.error_code || '-' }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">关联用户</p>
              <UserIdentity :seed="viewingLog.license_user_id" :name="viewingLog.username" :id-text="viewingLog.license_user_id" id-prefix="授权用户ID:" />
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">设备ID</p>
              <p class="font-mono break-all">{{ viewingLog.device_id || '-' }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">客户端版本</p>
              <p>{{ viewingLog.client_version || '-' }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">会话ID</p>
              <p class="font-mono break-all">{{ viewingLog.session_id || '-' }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">IP 地址</p>
              <IPLocationText :ip="viewingLog.ip" :location="viewingLog.location" :carrier="viewingLog.carrier" />
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">文件位置</p>
              <p>{{ formatLogLocation(viewingLog) }}</p>
            </div>
            <div class="space-y-1">
              <p class="text-muted-foreground">设备信息</p>
              <p class="break-all">{{ viewingLog.device_info || '-' }}</p>
            </div>
          </div>

          <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 py-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
            <pre class="max-h-40 overflow-y-auto pr-24 text-sm whitespace-pre-wrap break-all sm:pr-0">{{ viewingLog.message || '-' }}</pre>
            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
              错误信息
            </span>
          </div>

          <div v-if="viewingLog.stack" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 py-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
            <pre class="max-h-64 overflow-y-auto pr-24 text-xs whitespace-pre-wrap break-all sm:pr-0">{{ viewingLog.stack }}</pre>
            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 sm:hidden dark:text-cyan-400">
              错误堆栈
            </span>
          </div>

          <div v-if="viewingLog.extra_data" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 py-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
            <pre class="max-h-48 overflow-y-auto pr-24 text-xs whitespace-pre-wrap break-all sm:pr-0">{{ viewingLog.extra_data }}</pre>
            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-blue-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-blue-600 sm:hidden dark:text-blue-400">
              附加数据
            </span>
          </div>

          <div v-if="viewingLog.user_agent" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 py-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
            <pre class="max-h-32 overflow-y-auto pr-28 text-xs whitespace-pre-wrap break-all sm:pr-0">{{ viewingLog.user_agent }}</pre>
            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-slate-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-slate-600 sm:hidden dark:text-slate-400">
              User Agent
            </span>
          </div>
        </div>

        <div v-if="viewingLog" data-testid="script-error-detail-scroll-area" class="hidden text-sm sm:block sm:max-h-[calc(100vh-14rem)] sm:overflow-y-auto sm:pr-2">
          <div class="divide-y divide-border/60">
            <div class="grid gap-x-8 gap-y-2 py-2 sm:grid-cols-2">
              <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">错误时间</span><span class="min-w-0 truncate text-right tabular-nums">{{ formatDateTime(viewingLog.created_at) }}</span></div>
              <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">错误级别</span><Badge variant="outline" :class="cn('text-[10px]', levelMeta[viewingLog.level]?.badge || 'border-muted text-muted-foreground')">{{ getLevelLabel(viewingLog.level) }}</Badge></div>
              <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">所属模块</span><span class="min-w-0 truncate text-right">{{ viewingLog.module || '-' }}</span></div>
              <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">错误码</span><span class="min-w-0 truncate text-right">{{ viewingLog.error_code || '-' }}</span></div>
              <div data-testid="script-error-detail-user" class="flex min-w-0 items-center gap-3"><span class="shrink-0 text-xs text-muted-foreground">关联用户</span><div class="flex min-w-0 flex-1 items-center justify-between gap-2"><div class="flex min-w-0 items-center gap-2"><IdenticonAvatar :seed="viewingLog.license_user_id" size="xs" :label="`${viewingLog.username || '未知用户'}头像`" /><span class="min-w-0 truncate text-sm font-medium">{{ viewingLog.username || '-' }}</span></div><span class="shrink-0 font-mono text-xs text-muted-foreground">{{ viewingLog.license_user_id || '-' }}</span></div></div>
              <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">文件位置</span><span class="min-w-0 truncate text-right">{{ formatLogLocation(viewingLog) }}</span></div>
            </div>
            <div v-if="isLongDetailText(viewingLog.message || '-')" class="py-2"><p class="mb-1.5 text-xs text-muted-foreground">错误信息</p><p data-testid="script-error-detail-message-expanded" class="max-h-24 overflow-y-auto whitespace-pre-wrap break-words border-l-2 border-border/60 pl-3 text-sm leading-relaxed">{{ viewingLog.message || '-' }}</p></div>
            <div v-else data-testid="script-error-detail-message-compact" class="flex min-w-0 items-start justify-between gap-4 py-2"><span class="shrink-0 text-xs text-muted-foreground">错误信息</span><span class="min-w-0 break-words text-right leading-relaxed">{{ viewingLog.message || '-' }}</span></div>
            <div v-if="viewingLog.stack && isLongDetailText(viewingLog.stack)" class="py-2"><p class="mb-1.5 text-xs text-muted-foreground">错误堆栈</p><pre data-testid="script-error-detail-stack" class="max-h-52 overflow-y-auto whitespace-pre-wrap break-all border-l-2 border-border/60 pl-3 font-mono text-xs leading-relaxed">{{ viewingLog.stack }}</pre></div>
            <div v-else-if="viewingLog.stack" data-testid="script-error-detail-stack-compact" class="flex min-w-0 items-start justify-between gap-4 py-2"><span class="shrink-0 text-xs text-muted-foreground">错误堆栈</span><span class="min-w-0 break-words text-right font-mono text-xs leading-relaxed">{{ viewingLog.stack }}</span></div>
            <div class="py-0">
              <button data-testid="script-error-detail-context-toggle" type="button" class="flex h-9 w-full items-center justify-between text-sm font-medium transition-colors hover:text-primary" @click="detailContextExpanded = !detailContextExpanded">
                <span>诊断上下文</span>
                <ChevronDown class="h-4 w-4 text-muted-foreground transition-transform" :class="{ 'rotate-180': detailContextExpanded }" />
              </button>
              <div v-if="detailContextExpanded" data-testid="script-error-detail-context" class="grid gap-x-8 gap-y-2 pb-2 sm:grid-cols-2">
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">设备 ID</span><span class="min-w-0 break-all text-right font-mono">{{ viewingLog.device_id || '-' }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">客户端版本</span><span class="min-w-0 truncate text-right">{{ viewingLog.client_version || '-' }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">会话 ID</span><span class="min-w-0 break-all text-right font-mono">{{ viewingLog.session_id || '-' }}</span></div>
                <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">IP 地址</span><IPLocationText :ip="viewingLog.ip" :location="viewingLog.location" :carrier="viewingLog.carrier" class="min-w-0 text-right" /></div>
                <div class="flex min-w-0 items-start justify-between gap-3 sm:col-span-2"><span class="shrink-0 text-xs text-muted-foreground">设备信息</span><span class="min-w-0 break-all text-right">{{ viewingLog.device_info || '-' }}</span></div>
                <div v-if="viewingLog.extra_data" class="flex min-w-0 items-start justify-between gap-3 sm:col-span-2"><span class="shrink-0 text-xs text-muted-foreground">附加数据</span><pre class="max-h-24 min-w-0 overflow-y-auto whitespace-pre-wrap break-all border-l-2 border-border/60 pl-3 text-right font-mono text-xs leading-relaxed">{{ viewingLog.extra_data }}</pre></div>
                <div v-if="viewingLog.user_agent" class="flex min-w-0 items-start justify-between gap-3 sm:col-span-2"><span class="shrink-0 text-xs text-muted-foreground">User Agent</span><pre class="max-h-20 min-w-0 overflow-y-auto whitespace-pre-wrap break-all border-l-2 border-border/60 pl-3 text-right font-mono text-xs leading-relaxed text-muted-foreground">{{ viewingLog.user_agent }}</pre></div>
              </div>
            </div>
          </div>
        </div>

        <DialogFooter class="sm:border-t sm:pt-3">
          <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="detailDialogOpen = false">关闭</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
      <DialogContent class="max-w-[620px]">
        <DialogHeader>
          <DialogTitle class="flex items-center">
            <HelpCircle class="w-5 h-5 mr-2 text-primary" />
            {{ infoDialog.title }}
            <span class="ml-2 text-xs text-muted-foreground font-normal">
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
        </div>
        <DialogFooter class="flex-row items-center justify-between">
          <Button variant="outline" size="sm" :disabled="infoDialog.currentIndex === 0" @click="infoDialog.currentIndex--">
            上一页
          </Button>
          <Button variant="outline" size="sm" :disabled="infoDialog.currentIndex >= infoDialog.content.length - 1" @click="infoDialog.currentIndex++">
            下一页
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
