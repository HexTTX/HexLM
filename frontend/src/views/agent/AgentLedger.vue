<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref, watch, type Component } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Button, TooltipButton } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import TableStatusRow from '@/components/TableStatusRow.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import UserIdentity from '@/components/UserIdentity.vue';
import {
    ArrowDownRight,
    ArrowUpRight,
    ChevronLeft,
    ChevronRight,
    Download,
    Gift,
    HelpCircle,
    Lightbulb,
    RefreshCw,
    Wallet,
    XCircle,
} from 'lucide-vue-next';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { cn } from '@/lib/utils';
import { useAppStore } from '@/stores/app';
import { useModuleGate } from '@/composables/useModuleGate';
import { useToast } from '@/composables/useToast';
import { formatDateTime } from '@/utils/formatters';
import { getErrorMessage } from '@/utils/errors';
import { collectPagedCsvRows, downloadCsv } from '@/utils/pagedCsvExport';
import api from '@/lib/axios';

const appStore = useAppStore();
const toast = useToast();
const hasAppHeaderActions = typeof document !== 'undefined' && document.getElementById('app-header-actions') !== null;
const hasAppFilterActions = typeof document !== 'undefined' && document.getElementById('app-filter-actions') !== null;
const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.agent_enabled,
    configTab: 'trial',
});

type LedgerTypeFilter = 'all' | 'recharge' | 'consume' | 'compensate' | 'admin';

interface AgentLedgerRecord {
    log_id?: string;
    created_at: string;
    app_id?: string;
    license_user_id: string;
    username: string;
    type: string;
    money_change: number;
    before_money: number;
    after_money: number;
    related_type?: string;
    related_id?: string;
    remark?: string;
}

interface AgentLedgerQueryParams {
    app_id?: string;
    type?: string;
    keyword?: string;
    page_size?: number;
}

const records = ref<AgentLedgerRecord[]>([]);
const expandedMobileLedgerId = ref<string | null>(null);
const toggleMobileLedger = (record: AgentLedgerRecord) => {
    const id = record.log_id || `${record.license_user_id}-${record.created_at}`;
    expandedMobileLedgerId.value = expandedMobileLedgerId.value === id ? null : id;
};
const loading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const searchQuery = ref('');
const typeFilter = ref<LedgerTypeFilter>('all');

const typeOptions: Array<{ v: LedgerTypeFilter; l: string }> = [
    { v: 'all', l: '全部' },
    { v: 'recharge', l: '充值' },
    { v: 'consume', l: '扣款' },
    { v: 'compensate', l: '退款' },
    { v: 'admin', l: '调整' },
];

const typeConfig: Record<string, { label: string; icon: Component; color: string; bg: string }> = {
    recharge: { label: '充值', icon: ArrowUpRight, color: 'text-green-600', bg: 'bg-green-500/10' },
    consume: { label: '扣款', icon: ArrowDownRight, color: 'text-red-600', bg: 'bg-red-500/10' },
    compensate: { label: '退款', icon: Gift, color: 'text-blue-600', bg: 'bg-blue-500/10' },
    admin: { label: '调整', icon: Wallet, color: 'text-amber-600', bg: 'bg-amber-500/10' },
};

const buildParams = (): AgentLedgerQueryParams => {
    const params: AgentLedgerQueryParams = {};
    if (appStore.currentAppId) params.app_id = appStore.currentAppId;
    if (typeFilter.value !== 'all') params.type = typeFilter.value;
    if (searchQuery.value.trim()) params.keyword = searchQuery.value.trim();
    return params;
};

const loadRecords = async (refresh = false) => {
    if (moduleDisabled.value || !appStore.currentAppId) {
        records.value = [];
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
    }
    loadError.value = '';

    try {
        const res = await api.get('/agents/ledger', { params: buildParams() });
        records.value = res.data.items || [];
        return true;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '加载代理流水失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
        void nextTick(syncAndObserveLedgerDesktopGrid);
    }
};

const refreshRecords = async () => {
    const loaded = await loadRecords(true);
    if (loaded) {
        toast.success('代理流水已刷新');
    }
};

const formatMoney = (value: number | undefined) => Number(value || 0).toFixed(2);
const relatedLabel = (record: AgentLedgerRecord) => {
    if (!record.related_id) return '-';
    const typeText: Record<string, string> = {
        supply_order: '供货单',
        agent_supply_order: '供货单',
        supply_order_cancel: '取消退款',
    };
    return `${typeText[record.related_type || ''] || record.related_type || '关联'} ${record.related_id}`;
};

const exportRecords = async () => {
    try {
        const params = buildParams();
        const headers = ['类型', '代理商', '代理商ID', '金额变化', '变动前余额', '变动后余额', '关联对象', '备注', '时间'];
        const { rows, count } = await collectPagedCsvRows<AgentLedgerRecord>(
            async (page, pageSize) => {
                const res = await api.get('/agents/ledger', { params: { ...params, page, page_size: pageSize } });
                return { items: res.data.items || [], total: res.data.total };
            },
            (record) => [
                typeConfig[record.type]?.label || record.type,
                record.username || '',
                record.license_user_id || '',
                record.money_change || 0,
                record.before_money || 0,
                record.after_money || 0,
                relatedLabel(record),
                record.remark || '',
                record.created_at || '',
            ],
        );

        downloadCsv(`代理流水_${new Date().toISOString().slice(0, 10)}.csv`, headers, rows);
        toast.success(`已导出 ${count} 条代理流水`);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '导出代理流水失败'));
    }
};

const infoDialog = ref({ open: false, currentIndex: 0 });
const expandedDesktopLedgerId = ref<string | null>(null);
const infoContent = [
    '【代理流水】只展示代理商余额金额变动，包括后台充值、供货扣款、供货订单取消退款和管理员调整。',
    '【口径边界】终端用户的时长和点数余额不进入代理流水，避免授权余额审计和渠道资金账本混在一起。',
    '【应用筛选】代理流水跟随当前选择的应用，仅展示当前应用下的代理资金变动。',
];

const showHelp = () => {
    infoDialog.value = { open: true, currentIndex: 0 };
};

const desktopLedgerId = (record: AgentLedgerRecord) => record.log_id || `${record.license_user_id}-${record.created_at}`;
const toggleDesktopLedger = (record: AgentLedgerRecord) => {
    const recordId = desktopLedgerId(record);
    expandedDesktopLedgerId.value = expandedDesktopLedgerId.value === recordId ? null : recordId;
};
const ledgerDesktopGridStyle = ref<Record<string, string>>({});
const ledgerDesktopBreakpoint = 640;
let ledgerDesktopGridObserver: ResizeObserver | null = null;
let ledgerDesktopGridObservedTargets: HTMLElement[] = [];
let ledgerDesktopGridFrame: number | null = null;

const syncLedgerDesktopGrid = () => {
    if (typeof window === 'undefined' || window.innerWidth < ledgerDesktopBreakpoint) {
        if (Object.keys(ledgerDesktopGridStyle.value).length > 0) {
            ledgerDesktopGridStyle.value = {};
        }
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    const firstDesktopRow = document.querySelector<HTMLElement>('[data-testid="agent-ledger-desktop-row"]');
    if (!searchField || !filters || !firstDesktopRow) return;

    const contentRect = firstDesktopRow.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    if (Math.abs(searchRect.top - filterRect.top) >= 2 || contentRect.width === 0) return;

    const typeDivider = (searchRect.right + filterRect.left) / 2 - contentRect.left;
    const beforeMoneyWidth = 110;
    const moneyChangeWidth = 104;
    const afterMoneyWidth = 104;
    const typeWidth = 96;
    const flexibleWidth = typeDivider - beforeMoneyWidth - moneyChangeWidth - afterMoneyWidth;
    const timeWidth = contentRect.width - typeDivider - typeWidth;
    if (flexibleWidth < 360 || timeWidth < 148) return;

    const roundWidth = (width: number) => Math.round(width * 100) / 100;
    const gridTemplateColumns = `${roundWidth(flexibleWidth * 1.35 / 2.5)}px ${roundWidth(flexibleWidth * 1.15 / 2.5)}px ${beforeMoneyWidth}px ${moneyChangeWidth}px ${afterMoneyWidth}px ${typeWidth}px ${timeWidth}px`;
    if (ledgerDesktopGridStyle.value.gridTemplateColumns !== gridTemplateColumns) {
        ledgerDesktopGridStyle.value = { gridTemplateColumns };
    }
};

const scheduleLedgerDesktopGridSync = () => {
    if (typeof window === 'undefined' || ledgerDesktopGridFrame !== null) return;
    ledgerDesktopGridFrame = window.requestAnimationFrame(() => {
        ledgerDesktopGridFrame = null;
        syncLedgerDesktopGrid();
    });
};

const syncAndObserveLedgerDesktopGrid = () => {
    if (typeof window === 'undefined' || window.innerWidth < ledgerDesktopBreakpoint) return;
    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) return;

    syncLedgerDesktopGrid();
    scheduleLedgerDesktopGridSync();
    if (typeof ResizeObserver === 'undefined') return;

    const firstDesktopRow = document.querySelector<HTMLElement>('[data-testid="agent-ledger-desktop-row"]');
    if (!firstDesktopRow) return;
    const targets = [firstDesktopRow, searchField, filters];
    if (!ledgerDesktopGridObserver || !targets.every(target => ledgerDesktopGridObservedTargets.includes(target))) {
        ledgerDesktopGridObserver?.disconnect();
        ledgerDesktopGridObservedTargets = targets;
        ledgerDesktopGridObserver = new ResizeObserver(() => {
            syncLedgerDesktopGrid();
            scheduleLedgerDesktopGridSync();
        });
        targets.forEach(target => ledgerDesktopGridObserver?.observe(target));
    }
};

watch(() => appStore.currentAppId, async () => {
    await checkModuleStatus();
    loadRecords();
});

watch(records, () => {
    void nextTick(syncAndObserveLedgerDesktopGrid);
}, { flush: 'post' });

const debouncedLoadRecords = useDebounceFn(() => {
    loadRecords();
}, 300);

watch([searchQuery, typeFilter], () => {
    debouncedLoadRecords();
});

onMounted(async () => {
    await checkModuleStatus();
    loadRecords();
    window.addEventListener('resize', syncAndObserveLedgerDesktopGrid);
    void nextTick(syncAndObserveLedgerDesktopGrid);
});

onUnmounted(() => {
    window.removeEventListener('resize', syncAndObserveLedgerDesktopGrid);
    ledgerDesktopGridObserver?.disconnect();
    ledgerDesktopGridObserver = null;
    ledgerDesktopGridObservedTargets = [];
    if (ledgerDesktopGridFrame !== null) {
        window.cancelAnimationFrame(ledgerDesktopGridFrame);
        ledgerDesktopGridFrame = null;
    }
});

</script>

<template>
    <ModuleDisabledState
        v-if="moduleLoading || moduleDisabled"
        :loading="moduleLoading"
        :disabled="moduleDisabled"
        title="代理商系统已禁用"
        description="当前应用的代理商系统未启用。如需使用代理流水，请前往应用配置中开启「代理商系统」选项。"
        @configure="goToAppConfig"
    />

    <div v-else class="flex-1 overflow-y-auto p-3 md:p-4 space-y-3 md:space-y-4 animate-in fade-in duration-300">
        <Teleport to="#page-header-actions" defer>
            <Button size="sm" variant="outline" class="hidden h-8 text-xs sm:inline-flex" @click="exportRecords" :disabled="records.length === 0">
                <Download class="w-3.5 h-3.5 mr-1.5" /> 导出
            </Button>
            <Button size="sm" variant="outline" class="hidden h-8 text-xs sm:inline-flex" @click="refreshRecords" :disabled="isRefreshing || !appStore.currentAppId">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </Teleport>

        <Teleport v-if="hasAppFilterActions" to="#app-filter-actions" defer>
            <Button
                data-testid="agent-ledger-mobile-export-button"
                variant="outline"
                size="icon"
                class="h-8 w-8 !flex-none sm:hidden"
                aria-label="导出代理流水"
                :disabled="records.length === 0"
                @click="exportRecords"
            >
                <Download class="w-3.5 h-3.5" />
            </Button>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton label="代理流水说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">代理流水说明</span>
            </TooltipButton>
        </Teleport>

        <ListSearchToolbar
            v-model="searchQuery"
            search-id="agent-ledger-search"
            search-label="搜索代理流水"
            search-placeholder="搜索代理商、流水号、备注..."
            :disabled="!appStore.currentAppId"
            mobile-inline-controls
        >
            <template #filters>
                <Select :model-value="typeFilter" @update:model-value="value => typeFilter = value as LedgerTypeFilter">
                    <SelectTrigger
                        data-testid="agent-ledger-type-filter-select"
                        class="h-9 w-24 shrink-0 border-muted/70 bg-muted/30 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-label="筛选流水类型"
                        :disabled="!appStore.currentAppId"
                    >
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end" :class="['min-w-0', 'sm:min-w-32']">
                        <SelectItem v-for="opt in typeOptions" :key="opt.v" :value="opt.v">
                            {{ opt.l }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <button
                    v-for="opt in typeOptions"
                    :key="opt.v"
                    :data-testid="`agent-ledger-type-filter-chip-${opt.v}`"
                    @click="typeFilter = opt.v"
                    :class="cn('hidden shrink-0 rounded px-3 py-1 text-xs font-medium transition-colors sm:inline-flex sm:items-center', typeFilter === opt.v ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted')">
                    {{ opt.l }}
                </button>
            </template>
        </ListSearchToolbar>

        <StaleDataAlert
            v-if="loadError && records.length > 0"
            title="当前显示的是上次成功加载的代理流水"
            :message="loadError"
            @retry="refreshRecords"
        />

        <ListEmptyState v-if="!appStore.currentAppId" :icon="Wallet" message="暂无代理流水，请先创建应用" compact />

        <div v-else-if="records.length > 0" class="space-y-3 sm:hidden"><div v-for="record in records" :key="record.log_id || `${record.license_user_id}-${record.created_at}`" class="rounded-lg border border-border bg-card p-3" :aria-expanded="expandedMobileLedgerId === (record.log_id || `${record.license_user_id}-${record.created_at}`)" @click="toggleMobileLedger(record)"><div class="flex min-w-0 items-start justify-between gap-2"><div class="min-w-0"><p class="truncate text-sm">{{ typeConfig[record.type]?.label || record.type }} · {{ record.username }}</p><p class="mt-1 truncate text-xs text-muted-foreground">{{ formatDateTime(record.created_at) }}</p></div><b :class="cn('shrink-0 text-sm', record.money_change >= 0 ? 'text-green-600' : 'text-red-600')">{{ record.money_change >= 0 ? '+' : '' }}{{ formatMoney(record.money_change) }}</b></div><div v-if="expandedMobileLedgerId === (record.log_id || `${record.license_user_id}-${record.created_at}`)" class="mt-3 grid grid-cols-2 gap-x-3 gap-y-2 rounded-md bg-background/35 px-2.5 py-2 text-xs text-muted-foreground"><span>变动前 {{ formatMoney(record.before_money) }}</span><span class="text-right">变动后 {{ formatMoney(record.after_money) }}</span><span class="col-span-2 truncate">关联 {{ relatedLabel(record) }}</span><span class="col-span-2 break-words">备注 {{ record.remark || '-' }}</span></div></div></div>
        <div v-else-if="!loading && !loadError" class="py-12 text-center text-sm text-muted-foreground sm:hidden">暂无代理流水<br /><span class="text-xs">当前筛选条件下没有代理商资金变动记录</span></div>
        <div v-if="records.length > 0" class="hidden overflow-hidden rounded-lg border border-border bg-card sm:block">
            <div class="divide-y">
                <div v-for="record in records" :key="desktopLedgerId(record)" data-testid="agent-ledger-desktop-row" :data-grid-template="ledgerDesktopGridStyle.gridTemplateColumns || ''" :aria-expanded="expandedDesktopLedgerId === desktopLedgerId(record)" class="hidden cursor-pointer items-center transition-colors hover:bg-muted/30 sm:grid sm:grid-cols-[minmax(0,1.35fr)_minmax(0,1.15fr)_110px_104px_104px_96px_148px] sm:py-0" :style="ledgerDesktopGridStyle" @click="toggleDesktopLedger(record)">
                    <div class="min-w-0 px-3 py-2"><UserIdentity :seed="record.license_user_id" kind="agent" :name="record.username" :id-text="record.license_user_id" /></div>
                    <div class="min-w-0 border-l border-border/60 px-3 py-2 text-sm text-muted-foreground"><p class="truncate">{{ relatedLabel(record) }}</p></div>
                    <div class="border-l border-border/60 px-2 py-2 text-center text-sm tabular-nums text-muted-foreground">{{ formatMoney(record.before_money) }}</div>
                    <div :class="cn('border-l border-border/60 px-2 py-2 text-center text-sm font-semibold tabular-nums', record.money_change >= 0 ? 'text-green-600' : 'text-red-600')">{{ record.money_change >= 0 ? '+' : '' }}{{ formatMoney(record.money_change) }}</div>
                    <div class="border-l border-border/60 px-2 py-2 text-center text-sm font-medium tabular-nums">{{ formatMoney(record.after_money) }}</div>
                    <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center"><p class="truncate text-sm font-medium">{{ typeConfig[record.type]?.label || record.type }}</p><p class="mt-0.5 truncate text-[10px] text-muted-foreground">流水类型</p></div>
                    <div class="border-l border-border/60 py-2 pl-2 pr-3 text-right text-xs text-muted-foreground">{{ formatDateTime(record.created_at) }}</div>
                    <div v-if="expandedDesktopLedgerId === desktopLedgerId(record)" data-testid="agent-ledger-desktop-details" class="col-span-full hidden border-t border-border/60 bg-muted/10 py-2 text-xs text-muted-foreground sm:grid sm:grid-cols-[minmax(0,1.35fr)_minmax(0,1.15fr)_110px_104px_104px_96px_148px]" :style="ledgerDesktopGridStyle"><p class="col-span-2 min-w-0 truncate px-3"><span class="mr-1 text-muted-foreground/70">备注</span>{{ record.remark || '-' }}</p><div aria-hidden="true" /><div aria-hidden="true" /><div aria-hidden="true" /><div aria-hidden="true" /><div aria-hidden="true" /></div>
                </div>
            </div>
        </div>
        <div v-if="records.length > 0 || loading || loadError" class="hidden">
            <div class="overflow-x-auto">
                <table class="w-full">
                    <thead class="bg-muted/40">
                        <tr class="text-xs text-muted-foreground">
                            <th class="text-left p-3 font-medium">类型</th>
                            <th class="text-left p-3 font-medium">代理商</th>
                            <th class="text-right p-3 font-medium">金额变化</th>
                            <th class="text-right p-3 font-medium">变动前</th>
                            <th class="text-right p-3 font-medium">变动后</th>
                            <th class="text-left p-3 font-medium">关联对象</th>
                            <th class="text-left p-3 font-medium">备注</th>
                            <th class="text-center p-3 font-medium">时间</th>
                        </tr>
                    </thead>
                    <tbody class="divide-y">
                        <TableStatusRow v-if="loading" :col-span="8" loading />
                        <TableStatusRow v-else-if="loadError && records.length === 0" :col-span="8" :icon="XCircle" title="代理流水暂时不可用" :message="loadError">
                            <Button variant="outline" size="sm" @click="refreshRecords">
                                <RefreshCw class="w-3.5 h-3.5 mr-1.5" />
                                重新加载
                            </Button>
                        </TableStatusRow>
                        <TableStatusRow v-else-if="records.length === 0" :col-span="8" :icon="Wallet" title="暂无代理流水" message="当前筛选条件下没有代理商资金变动记录" />
                        <template v-else>
                            <tr v-for="record in records" :key="record.log_id || `${record.license_user_id}-${record.created_at}`" class="hover:bg-muted/30 transition-colors">
                                <td class="p-3">
                                    <div class="flex items-center space-x-2">
                                        <div :class="cn('p-1.5 rounded-lg', typeConfig[record.type]?.bg || 'bg-muted')">
                                            <component :is="typeConfig[record.type]?.icon || Wallet" :class="cn('w-4 h-4', typeConfig[record.type]?.color || 'text-muted-foreground')" />
                                        </div>
                                        <span class="text-sm">{{ typeConfig[record.type]?.label || record.type }}</span>
                                    </div>
                                </td>
                                <td class="p-3">
                                    <UserIdentity :seed="record.license_user_id" kind="agent" :name="record.username" :id-text="record.license_user_id" />
                                </td>
                                <td class="p-3 text-right">
                                    <span :class="cn('text-sm font-bold tabular-nums', record.money_change >= 0 ? 'text-green-600' : 'text-red-600')">
                                        {{ record.money_change >= 0 ? '+' : '' }}{{ formatMoney(record.money_change) }}
                                    </span>
                                </td>
                                <td class="p-3 text-right text-sm tabular-nums text-muted-foreground">{{ formatMoney(record.before_money) }}</td>
                                <td class="p-3 text-right text-sm tabular-nums text-foreground">{{ formatMoney(record.after_money) }}</td>
                                <td class="p-3 text-sm text-muted-foreground">{{ relatedLabel(record) }}</td>
                                <td class="p-3 text-sm text-muted-foreground max-w-[220px] truncate">{{ record.remark || '-' }}</td>
                                <td class="p-3 text-center text-xs text-muted-foreground whitespace-nowrap">{{ formatDateTime(record.created_at) }}</td>
                            </tr>
                        </template>
                    </tbody>
                </table>
            </div>
        </div>

        <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
            <DialogContent class="max-w-[620px] sm:max-w-[520px] sm:gap-3">
                <DialogHeader>
                    <DialogTitle class="flex items-center">
                        <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                        代理流水说明
                        <span class="ml-2 text-xs text-muted-foreground font-normal">
                            ({{ infoDialog.currentIndex + 1 }}/{{ infoContent.length }})
                        </span>
                    </DialogTitle>
                </DialogHeader>
                <div class="space-y-4 text-sm text-muted-foreground sm:space-y-3">
                    <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0">
                        <p class="min-h-[80px] whitespace-pre-line leading-relaxed sm:min-h-0">
                            {{ infoContent[infoDialog.currentIndex] }}
                        </p>
                        <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                            功能说明
                        </span>
                    </div>
                    <div class="flex items-center justify-between border-t pt-4 sm:pt-3">
                        <Button v-if="infoDialog.currentIndex > 0" variant="ghost" size="sm" @click="infoDialog.currentIndex--" class="h-8 text-xs">
                            <ChevronLeft class="w-4 h-4 mr-1" /> 上一条
                        </Button>
                        <div v-else></div>
                        <Button v-if="infoDialog.currentIndex < infoContent.length - 1" variant="ghost" size="sm" @click="infoDialog.currentIndex++" class="h-8 text-xs">
                            下一条 <ChevronRight class="w-4 h-4 ml-1" />
                        </Button>
                    </div>
                </div>
            </DialogContent>
        </Dialog>
    </div>
</template>
