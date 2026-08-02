<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch, type Component } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import ListEmptyState from '@/components/ListEmptyState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import UserIdentity from '@/components/UserIdentity.vue';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import {
    Gift, Plus, Search, CheckCircle, Clock, XCircle,
    Lightbulb, HelpCircle, ChevronLeft, ChevronRight, Download, RefreshCw
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import { useAppStore } from '@/stores/app';
import { useListViewport } from '@/composables/useListViewport';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { formatDateTime } from '@/utils/formatters';
import { getErrorMessage } from '@/utils/errors';
import { getLicenseUserStatusLabel } from '@/utils/displayLabels';
import { collectPagedCsvRows, downloadCsv } from '@/utils/pagedCsvExport';
import type { LicenseUser } from '@/types';
import api from '@/lib/axios';
import FilterTabs from '@/components/FilterTabs.vue';

const toast = useToast();
const appStore = useAppStore();
const { isDesktopListViewport } = useListViewport();
const { isWideDesktopViewport } = useAdminViewport();
const compensationScrollbarAlignment = useScrollbarContentAlignment();

// 接口（匹配后端 Compensation 模型）
interface CompensationRecord {
    record_id: string;
    created_at: string;
    app_id: string;
    license_user_id: string;
    username: string;
    type: string;
    time_value: number;
    points_value: number;
    reason: string;
    status: string;
    operator_id: number;
    operator_name: string;
    processed_at: string | null;
    user_id: string;
}

interface CompensationQueryParams {
    app_id?: string | null;
    status?: StatusType;
    keyword?: string;
    page_size?: number;
}

// 数据状态
const records = ref<CompensationRecord[]>([]);
const expandedMobileRecordIds = ref<Set<string>>(new Set());
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
const searchQuery = ref('');
const statusFilter = ref<StatusFilter>('all');
const isDesktopEmptyState = computed(() => (
    isDesktopListViewport.value &&
    !loading.value &&
    !loadError.value &&
    records.value.length === 0
));
const compensationDesktopGridContainerRef = ref<HTMLElement | null>(null);
const compensationDesktopGridStyle = ref<Record<string, string>>({});

type CompType = 'time' | 'points' | 'card' | 'refund';
type StatusType = 'pending' | 'approved' | 'rejected' | 'processed';
type StatusFilter = StatusType | 'all';

const statusOptions: Array<{ value: StatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'pending', label: '待审核' },
    { value: 'approved', label: '已通过' },
    { value: 'rejected', label: '已拒绝' }
];

const typeConfig: Record<CompType, { label: string; unit: string; color: string; bg: string }> = {
    time: { label: '时长补偿', unit: '天', color: 'text-blue-500', bg: 'bg-blue-500/10' },
    points: { label: '点数补偿', unit: '点', color: 'text-green-500', bg: 'bg-green-500/10' },
    card: { label: '卡密补发', unit: '张', color: 'text-purple-500', bg: 'bg-purple-500/10' },
    refund: { label: '退款', unit: '元', color: 'text-amber-500', bg: 'bg-amber-500/10' }
};

const statusConfig: Record<StatusType, { label: string; icon: Component; color: string; bg: string }> = {
    pending: { label: '待审核', icon: Clock, color: 'text-amber-500', bg: 'bg-amber-500/10' },
    approved: { label: '已通过', icon: CheckCircle, color: 'text-green-500', bg: 'bg-green-500/10' },
    rejected: { label: '已拒绝', icon: XCircle, color: 'text-red-500', bg: 'bg-red-500/10' },
    processed: { label: '已处理', icon: CheckCircle, color: 'text-green-500', bg: 'bg-green-500/10' }
};

const toggleMobileRecord = (recordId: string) => {
    expandedMobileRecordIds.value = expandedMobileRecordIds.value.has(recordId) ? new Set() : new Set([recordId]);
};

const isMobileRecordExpanded = (recordId: string) => expandedMobileRecordIds.value.has(recordId);

const formatMobileTimeValue = (minutes: number) => {
    if (!minutes) return '';
    if (minutes % 1440 === 0) return `+${minutes / 1440} 天`;
    if (minutes % 60 === 0) return `+${minutes / 60} 小时`;
    return `+${minutes} 分钟`;
};

const formatCompensationValue = (record: CompensationRecord) => {
    if (record.time_value) return formatMobileTimeValue(record.time_value);
    if (record.points_value) return `+${record.points_value} 点数`;
    return '-';
};

// 加载数据
const loadRecords = async (refresh = false) => {
    if (!appStore.currentAppId) {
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
        const params: CompensationQueryParams = {};
        if (appStore.currentAppId) params.app_id = appStore.currentAppId;
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value.trim();

        const res = await api.get('compensations', { params });
        records.value = res.data.items || [];
        return true;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '加载补偿记录失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
};


const refreshRecords = async () => {
    const loaded = await loadRecords(true);
    if (loaded) {
        toast.success('补偿记录已刷新');
    }
};

const createDialogOpen = ref(false);
const newComp = ref({ user_id: '', type: 'time' as CompType, amount: 0, reason: '' });
type CompensationUserOption = Pick<LicenseUser, 'id' | 'username' | 'status' | 'balance_time' | 'balance_points'>;
const compensationUserSearch = ref('');
const compensationUserOptions = ref<CompensationUserOption[]>([]);
const compensationUserLoading = ref(false);
const compensationUserError = ref('');
const selectedCompensationUser = ref<CompensationUserOption | null>(null);
const compensationAmountLabel = computed(() => {
    switch (newComp.value.type) {
        case 'time':
            return '补偿时长（分钟）';
        case 'points':
            return '补偿点数';
        case 'card':
            return '补发卡密数量';
        case 'refund':
            return '退款金额';
        default:
            return '补偿数量';
    }
});

const compensationAmountPlaceholder = computed(() => {
    switch (newComp.value.type) {
        case 'time':
            return '例如：1440 表示 1 天';
        case 'points':
            return '请输入补偿点数';
        case 'card':
            return '请输入补发数量';
        case 'refund':
            return '请输入退款金额';
        default:
            return '请输入补偿数量';
    }
});

const openCreateDialog = () => {
    newComp.value = { user_id: '', type: 'time', amount: 0, reason: '' };
    compensationUserSearch.value = '';
    compensationUserOptions.value = [];
    compensationUserError.value = '';
    selectedCompensationUser.value = null;
    createDialogOpen.value = true;
};

const searchCompensationUsers = async () => {
    const keyword = compensationUserSearch.value.trim();
    compensationUserError.value = '';
    if (!appStore.currentAppId || keyword === '') {
        compensationUserOptions.value = [];
        return;
    }

    compensationUserLoading.value = true;
    try {
        const res = await api.get('/license/users', {
            params: {
                app_id: appStore.currentAppId,
                keyword,
                page_size: 8
            }
        });
        compensationUserOptions.value = res.data.items || [];
    } catch (err: unknown) {
        compensationUserOptions.value = [];
        compensationUserError.value = getErrorMessage(err, '搜索用户失败');
    } finally {
        compensationUserLoading.value = false;
    }
};

const debouncedSearchCompensationUsers = useDebounceFn(searchCompensationUsers, 250);

const selectCompensationUser = (user: CompensationUserOption) => {
    selectedCompensationUser.value = user;
    newComp.value.user_id = user.id;
    compensationUserSearch.value = user.username;
    compensationUserOptions.value = [];
    compensationUserError.value = '';
};

watch(compensationUserSearch, value => {
    if (selectedCompensationUser.value && value === selectedCompensationUser.value.username) {
        return;
    }
    selectedCompensationUser.value = null;
    newComp.value.user_id = value.trim();
    debouncedSearchCompensationUsers();
});

const createCompensation = async () => {
    const licenseUserID = selectedCompensationUser.value?.id || newComp.value.user_id.trim();
    if (!licenseUserID || !newComp.value.reason) {
        toast.warning('请填写完整信息');
        return;
    }
    try {
        await api.post('compensations', {
            app_id: appStore.currentAppId,
            license_user_id: licenseUserID,
            type: newComp.value.type,
            time_value: newComp.value.type === 'time' ? newComp.value.amount : 0,
            points_value: newComp.value.type === 'points' ? newComp.value.amount : 0,
            reason: newComp.value.reason
        });
        toast.success('补偿申请已提交');
        createDialogOpen.value = false;
        loadRecords();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '创建失败'));
    }
};

const approveRecord = async (record: CompensationRecord) => {
    try {
        await api.put(`/compensations/${record.record_id}/approve`);
        toast.success('已通过');
        loadRecords();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败'));
    }
};

const rejectRecord = async (record: CompensationRecord) => {
    try {
        await api.put(`/compensations/${record.record_id}/reject`);
        toast.rejected('已拒绝');
        loadRecords();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败'));
    }
};

// 导出补偿记录
const exportRecords = async () => {
    try {
        const params: CompensationQueryParams = { app_id: appStore.currentAppId };
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value;

        const headers = ['用户名', '用户ID', '补偿类型', '时长(分钟)', '点数', '原因', '状态', '审批人', '申请时间', '处理时间'];
        const { rows, count } = await collectPagedCsvRows<CompensationRecord>(
            async (page, pageSize) => {
                const res = await api.get('compensations', { params: { ...params, page, page_size: pageSize } });
                return { items: res.data.items || [], total: res.data.total };
            },
            (record) => [
                record.username || '',
                record.license_user_id || '',
                typeConfig[record.type as CompType]?.label || record.type,
                record.time_value || 0,
                record.points_value || 0,
                record.reason || '',
                statusConfig[record.status as StatusType]?.label || record.status,
                record.operator_name || '',
                record.created_at || '',
                record.processed_at || ''
            ],
        );

        downloadCsv(`补偿记录_${new Date().toISOString().slice(0, 10)}.csv`, headers, rows);
        toast.success(`已导出 ${count} 条补偿记录`);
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
        title: '补偿记录说明',
        content: [
            '【补偿类型】\n• 时长补偿：为用户增加使用时长\n• 点数补偿：为用户增加功能点数\n• 卡密补发：重新发放卡密\n• 退款：退还用户款项',
            '【审核流程】新建的补偿申请需要管理员审核，审核通过后会自动为用户充值或处理退款。',
            '【统计数据】顶部卡片展示补偿总数、待审核数量、已通过数量及累计补偿时长等关键指标。',
            '【导出功能】可将补偿记录导出为 CSV 格式，包含完整的申请和审批信息。',
            '【操作记录】每条补偿记录会保留审批人信息和处理时间，便于追溯和审计。'
        ],
        paged: true,
        currentIndex: 0
    };
};

const syncCompensationDesktopGrid = () => {
    if (typeof window === 'undefined' || !isWideDesktopViewport.value || !compensationDesktopGridContainerRef.value) {
        compensationDesktopGridStyle.value = {};
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="compensation-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="compensation-status-filters"]');
    if (!searchField || !filters) {
        compensationDesktopGridStyle.value = {};
        return;
    }

    const listRect = compensationDesktopGridContainerRef.value.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    const controlsShareARow = Math.abs(searchRect.top - filterRect.top) < 2;
    if (!controlsShareARow || listRect.width === 0) {
        compensationDesktopGridStyle.value = {};
        return;
    }

    const statusDivider = (searchRect.right + filterRect.left) / 2 - listRect.left;
    const statusWidth = 88;
    const informationWidth = statusDivider - statusWidth;
    const actionsWidth = listRect.width - statusDivider;
    if (informationWidth < 700 || actionsWidth < 132) {
        compensationDesktopGridStyle.value = {};
        return;
    }

    const userWidth = Math.round(informationWidth * (1.25 / 3.25));
    const benefitWidth = Math.round(informationWidth * (0.8 / 3.25));
    const auditWidth = informationWidth - userWidth - benefitWidth;
    compensationDesktopGridStyle.value = {
        gridTemplateColumns: `${userWidth}px ${benefitWidth}px ${auditWidth}px ${statusWidth}px ${actionsWidth}px`
    };
};

// 监听
watch(() => appStore.currentAppId, () => {
    loadRecords();
});

const debouncedLoadRecords = useDebounceFn(() => {
    loadRecords();
}, 300);

watch([searchQuery, statusFilter], () => debouncedLoadRecords());
watch(records, () => {
    void nextTick(syncCompensationDesktopGrid);
}, { flush: 'post' });
watch(isWideDesktopViewport, () => {
    void nextTick(syncCompensationDesktopGrid);
});
const hasAppHeaderActions = typeof document !== 'undefined' && document.getElementById('app-header-actions') !== null;
const hasAppFilterActions = typeof document !== 'undefined' && document.getElementById('app-filter-actions') !== null;
onMounted(() => {
    loadRecords();
    window.addEventListener('resize', syncCompensationDesktopGrid);
    void nextTick(syncCompensationDesktopGrid);
});

onUnmounted(() => {
    window.removeEventListener('resize', syncCompensationDesktopGrid);
});
</script>

<template>
    <div :ref="compensationScrollbarAlignment.setScrollContainer" data-testid="compensation-record-page" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
        <div :ref="compensationScrollbarAlignment.setContentContainer" data-testid="compensation-record-content" class="space-y-3 md:space-y-4">

        <!-- 页面头部：导出和刷新 -->
        <Teleport to="#page-header-actions" defer>
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="exportRecords" :disabled="records.length === 0">
                <Download class="w-3.5 h-3.5 mr-1.5" /> 导出
            </Button>
            <Button v-if="records.length > 0" size="sm" class="hidden h-8 text-xs sm:inline-flex" @click="openCreateDialog">
                <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建补偿
            </Button>
        </Teleport>

        <Teleport v-if="hasAppFilterActions && appStore.currentAppId" to="#app-filter-actions" defer>
            <Button
                data-testid="compensation-mobile-export-button"
                variant="outline"
                size="icon"
                class="app-control-panel h-8 w-8 !flex-none sm:hidden"
                aria-label="导出补偿记录"
                :disabled="records.length === 0"
                @click="exportRecords"
            >
                <Download class="w-3.5 h-3.5" />
            </Button>
            <Button
                v-if="records.length > 0"
                data-testid="compensation-mobile-create-button"
                size="icon"
                class="h-8 w-8 !flex-none sm:hidden"
                aria-label="新建补偿"
                @click="openCreateDialog"
            >
                <Plus class="w-3.5 h-3.5" />
            </Button>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton
                label="补偿记录说明"
                variant="ghost"
                size="icon"
                class="h-9 w-9 text-amber-400/70 hover:text-amber-400"
                @click="showHelp"
            >
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">补偿记录说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="compensation-header-refresh" label="刷新补偿记录" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshRecords">
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshRecords" :disabled="isRefreshing || !appStore.currentAppId">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <div
            data-testid="compensation-toolbar"
            class="flex flex-wrap items-center gap-2 sm:flex-row"
            :class="{ 'opacity-50 pointer-events-none': !appStore.currentAppId }"
        >
            <div data-testid="compensation-search-field" class="relative min-w-0 flex-1 sm:max-xl:w-full sm:max-xl:flex-none sm:flex-1">
                <label for="compensation-search" class="sr-only">搜索补偿记录</label>
                <Search class="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted-foreground" />
                <Input id="compensation-search" aria-label="搜索补偿记录" v-model="searchQuery" placeholder="搜索用户..." class="app-control-panel h-9 pl-9" :disabled="!appStore.currentAppId" />
            </div>
            <div data-testid="compensation-status-filters" class="flex w-auto shrink-0 items-center gap-2 sm:max-xl:w-full sm:max-xl:justify-between sm:w-auto sm:gap-2 sm:overflow-visible [&::-webkit-scrollbar]:hidden">
                <label id="compensation-status-filter-label" for="compensation-status-filter" class="sr-only">筛选补偿状态</label>
                <Select :model-value="statusFilter" @update:model-value="value => statusFilter = value as StatusFilter">
                    <SelectTrigger
                        id="compensation-status-filter"
                        data-testid="compensation-status-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-labelledby="compensation-status-filter-label"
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
                    :options="statusOptions"
                    ariaLabel="筛选补偿状态"
                    test-id="compensation-status-filter-tabs"
                    option-test-id-prefix="compensation-status-filter-chip"
                    class="hidden sm:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => statusFilter = value as StatusFilter"
                />
            </div>
        </div>

        <StaleDataAlert
            v-if="loadError && records.length > 0"
            title="当前显示的是上次成功加载的补偿记录"
            :message="loadError"
            @retry="refreshRecords"
        />

        <ListEmptyState v-if="!appStore.currentAppId" :icon="Gift" message="暂无补偿记录，请先创建应用" compact />

        <template v-else>
            <ListEmptyState
                v-if="isDesktopEmptyState"
                :icon="Gift"
                title="暂无补偿记录"
                message="还没有创建任何补偿记录，为用户创建第一条补偿吧"
                compact
            >
                <Button @click="openCreateDialog">
                    <Plus class="w-4 h-4 mr-2" /> 创建第一条补偿记录
                </Button>
            </ListEmptyState>

            <Card v-else-if="isDesktopListViewport" data-testid="compensation-desktop-list" class="app-content-panel hidden overflow-hidden shadow-none border-muted sm:block">
                <CardContent class="p-0">
                    <div ref="compensationDesktopGridContainerRef" data-testid="compensation-desktop-grid-container">
                    <div v-if="loading" class="p-6 text-center text-sm text-muted-foreground">正在加载补偿记录...</div>
                    <div v-else-if="loadError && records.length === 0" class="py-12 text-center">
                        <Gift class="w-10 h-10 mx-auto mb-3 text-muted-foreground/30" />
                        <p class="text-sm font-medium">补偿记录加载失败</p>
                        <p class="mt-1 text-sm text-muted-foreground">{{ loadError }}</p>
                        <Button variant="outline" class="mt-4" @click="refreshRecords">
                            <RefreshCw class="w-4 h-4 mr-2" /> 重新加载
                        </Button>
                    </div>
                    <div
                        v-else
                        v-for="record in records"
                        :key="record.record_id"
                        data-testid="compensation-desktop-card"
                        class="group border-b last:border-b-0 transition-colors hover:bg-muted/30"
                    >
                        <div
                            data-testid="compensation-desktop-main"
                            :style="compensationDesktopGridStyle"
                            class="grid items-center divide-x divide-border/60 sm:grid-cols-[minmax(190px,1.25fr)_minmax(180px,1fr)_minmax(180px,1.2fr)_72px_72px] sm:divide-x xl:grid-cols-[minmax(260px,1.25fr)_minmax(180px,0.8fr)_minmax(260px,1.2fr)_88px_132px]"
                        >
                            <div data-testid="compensation-desktop-user" class="min-w-0 p-3 sm:py-2">
                                <UserIdentity :seed="record.license_user_id" :name="record.username" :id-text="record.license_user_id" id-prefix="ID:" />
                            </div>
                            <div class="min-w-0 p-3 sm:flex sm:items-center sm:justify-between sm:gap-3 sm:py-2">
                                <Badge :class="cn('text-[10px]', typeConfig[record.type as CompType]?.bg || 'bg-muted', typeConfig[record.type as CompType]?.color || 'text-muted-foreground')">
                                    {{ typeConfig[record.type as CompType]?.label || record.type }}
                                </Badge>
                                <p
                                    data-testid="compensation-desktop-value"
                                    :class="cn('mt-1 truncate text-sm font-medium sm:mt-0 sm:text-foreground', record.time_value ? 'text-blue-500' : record.points_value ? 'text-purple-500' : 'text-muted-foreground')"
                                >
                                    {{ formatCompensationValue(record) }}
                                </p>
                            </div>
                            <div data-testid="compensation-desktop-audit" class="min-w-0 space-y-1 p-3 sm:space-y-0.5 sm:py-2">
                                <p class="truncate text-sm text-foreground">{{ record.reason || '-' }}</p>
                                <p class="truncate text-xs text-muted-foreground">
                                    {{ record.status === 'pending'
                                        ? `创建于 ${formatDateTime(record.created_at)}`
                                        : `处理时间 ${record.processed_at ? formatDateTime(record.processed_at) : '-'} · 处理人 ${record.operator_name || '-'}` }}
                                </p>
                            </div>
                            <div data-testid="compensation-desktop-status" class="flex min-w-0 justify-center p-2 sm:py-2 xl:p-3">
                                <Badge :class="cn('shrink-0 text-[10px]', statusConfig[record.status as StatusType]?.bg || 'bg-muted', statusConfig[record.status as StatusType]?.color || 'text-muted-foreground')">
                                    <component :is="statusConfig[record.status as StatusType]?.icon || Clock" class="w-3 h-3 mr-1" />
                                    {{ statusConfig[record.status as StatusType]?.label || record.status }}
                                </Badge>
                            </div>
                            <div data-testid="compensation-desktop-actions" class="flex min-w-0 items-center justify-end gap-1 p-2 sm:w-full sm:justify-self-stretch sm:py-2 xl:p-3">
                                <template v-if="record.status === 'pending'">
                                    <TooltipButton label="通过" size="icon" class="h-7 w-6 p-0 xl:hidden" @click="approveRecord(record)">
                                        <CheckCircle class="h-3.5 w-3.5" />
                                        <span class="sr-only">通过</span>
                                    </TooltipButton>
                                    <TooltipButton label="拒绝" variant="outline" size="icon" class="h-7 w-6 p-0 xl:hidden" @click="rejectRecord(record)">
                                        <XCircle class="h-3.5 w-3.5" />
                                        <span class="sr-only">拒绝</span>
                                    </TooltipButton>
                                    <Button size="sm" class="hidden h-7 text-xs xl:inline-flex" @click="approveRecord(record)">通过</Button>
                                    <Button size="sm" variant="outline" class="hidden h-7 text-xs xl:inline-flex" @click="rejectRecord(record)">拒绝</Button>
                                </template>
                                <span v-else class="text-xs text-muted-foreground">-</span>
                            </div>
                        </div>
                    </div>
                    </div>
                </CardContent>
            </Card>

            <div v-if="!isDesktopListViewport" data-testid="compensation-mobile-list" class="space-y-3 sm:hidden">
                <Card v-if="loading" class="app-content-panel shadow-none border-muted">
                    <CardContent class="p-6 text-center text-sm text-muted-foreground">正在加载补偿记录...</CardContent>
                </Card>
                <ListEmptyState
                    v-else-if="loadError && records.length === 0"
                    :icon="Gift"
                    title="补偿记录加载失败"
                    :message="loadError"
                    compact
                >
                    <Button variant="outline" @click="refreshRecords">
                        <RefreshCw class="w-4 h-4 mr-2" /> 重新加载
                    </Button>
                </ListEmptyState>
                <ListEmptyState
                    v-else-if="records.length === 0"
                    :icon="Gift"
                    title="暂无补偿记录"
                    message="还没有创建任何补偿记录，为用户创建第一条补偿吧"
                    compact
                >
                    <Button @click="openCreateDialog">
                        <Plus class="w-4 h-4 mr-2" /> 创建第一条补偿记录
                    </Button>
                </ListEmptyState>
                <Card
                    v-else
                    v-for="record in records"
                    :key="`mobile-${record.record_id}`"
                    data-testid="compensation-mobile-card"
                    class="app-content-panel shadow-none border-muted"
                    :aria-expanded="isMobileRecordExpanded(record.record_id)"
                    @click="toggleMobileRecord(record.record_id)"
                >
                    <CardContent class="space-y-2 p-2.5">
                        <div class="flex items-start justify-between gap-2">
                            <UserIdentity :seed="record.license_user_id" :name="record.username" :id-text="record.license_user_id" id-prefix="ID:" />
                            <Badge :class="cn('shrink-0 text-[10px]', statusConfig[record.status as StatusType]?.bg || 'bg-muted', statusConfig[record.status as StatusType]?.color || 'text-muted-foreground')">
                                <component :is="statusConfig[record.status as StatusType]?.icon || Clock" class="w-3 h-3 mr-1" />
                                {{ statusConfig[record.status as StatusType]?.label || record.status }}
                            </Badge>
                        </div>
                        <div class="flex min-w-0 items-center justify-between gap-2">
                            <div class="flex min-w-0 items-center gap-2">
                                <Badge :class="cn('shrink-0 text-[10px]', typeConfig[record.type as CompType]?.bg || 'bg-muted', typeConfig[record.type as CompType]?.color || 'text-muted-foreground')">
                                    {{ typeConfig[record.type as CompType]?.label || record.type }}
                                </Badge>
                                <span
                                    data-testid="compensation-mobile-value"
                                    :class="cn('truncate text-sm font-medium', record.time_value ? 'text-blue-500' : record.points_value ? 'text-purple-500' : 'text-muted-foreground')"
                                >
                                    {{ formatCompensationValue(record) }}
                                </span>
                            </div>
                            <span
                                data-testid="compensation-mobile-meta"
                                class="shrink-0 text-xs text-muted-foreground"
                            >
                                {{ formatDateTime(record.created_at) }}
                            </span>
                        </div>
                        <p
                            data-testid="compensation-mobile-reason"
                            :class="cn('break-words text-sm text-muted-foreground', !isMobileRecordExpanded(record.record_id) && 'line-clamp-1')"
                        >
                            {{ record.reason || '-' }}
                        </p>
                        <div
                            v-if="record.status !== 'pending' && isMobileRecordExpanded(record.record_id)"
                            data-testid="compensation-mobile-processed-meta"
                            class="border-t border-border/50 pt-1.5 text-xs text-muted-foreground"
                        >
                            <span class="block truncate">
                                处理时间 {{ record.processed_at ? formatDateTime(record.processed_at) : '-' }} · 处理人 {{ record.operator_name || '-' }}
                            </span>
                        </div>
                        <div v-if="record.status === 'pending'" class="grid grid-cols-2 gap-2 pt-0.5" @click.stop>
                            <Button size="sm" class="h-7 text-xs" @click="approveRecord(record)">通过</Button>
                            <Button size="sm" variant="outline" class="h-7 text-xs" @click="rejectRecord(record)">拒绝</Button>
                        </div>
                    </CardContent>
                </Card>
            </div>
        </template>
    </div>

    <Dialog :open="createDialogOpen" @update:open="v => createDialogOpen = v">
        <DialogContent class="max-w-[620px] sm:max-w-[640px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center"><Gift class="w-5 h-5 mr-2 text-primary" /> 新建补偿</DialogTitle>
                <DialogDescription class="hidden sm:block">为指定授权用户提交时间或点数补偿申请。</DialogDescription>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 sm:space-y-5">
                <div data-testid="compensation-create-target-section" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">补偿对象</p>
                    <div class="space-y-1.5">
                        <Label for="compensation-user-search" class="block text-xs font-bold opacity-70 uppercase">搜索用户</Label>
                        <Input
                            id="compensation-user-search"
                            v-model="compensationUserSearch"
                            :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]"
                            placeholder="搜索用户名 / 用户ID"
                        />
                        <div v-if="selectedCompensationUser" class="rounded-md border border-emerald-500/20 bg-emerald-500/10 px-3 py-2 text-xs text-emerald-700 dark:text-emerald-300">
                            已选择：{{ selectedCompensationUser.username }} · {{ selectedCompensationUser.id }}
                        </div>
                        <div v-else-if="compensationUserLoading" class="rounded-md border border-border/60 bg-background/60 px-3 py-2 text-xs text-muted-foreground">
                            正在搜索用户...
                        </div>
                        <div v-else-if="compensationUserOptions.length > 0" class="max-h-44 overflow-y-auto rounded-md border border-border/60 bg-background/95 p-1 shadow-sm">
                            <button
                                v-for="user in compensationUserOptions"
                                :key="user.id"
                                type="button"
                                class="flex w-full items-center justify-between rounded px-2 py-2 text-left text-xs hover:bg-muted"
                                @click="selectCompensationUser(user)"
                            >
                                <span class="min-w-0">
                                    <span class="block truncate font-medium">{{ user.username }}</span>
                                    <span class="block truncate text-muted-foreground">{{ user.id }}</span>
                                </span>
                                <span class="ml-3 shrink-0 text-muted-foreground">{{ getLicenseUserStatusLabel(user.status) }}</span>
                            </button>
                        </div>
                        <p v-else-if="compensationUserError" class="text-xs text-destructive">{{ compensationUserError }}</p>
                        <p v-else class="text-xs text-muted-foreground">输入用户名或用户 ID 搜索，也可以直接粘贴用户 ID。</p>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        补偿对象
                    </span>
                </div>

                <div data-testid="compensation-create-content-section" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:border-t sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">补偿内容</p>
                    <div class="space-y-3">
                        <div data-testid="compensation-create-content-grid" class="grid grid-cols-1 gap-2 sm:grid-cols-[220px_minmax(0,1fr)]">
                            <div class="space-y-1.5">
                                <Label id="compensation-type-label" for="compensation-type" class="block text-xs font-bold opacity-70 uppercase">补偿类型</Label>
                                <Select v-model="newComp.type">
                                    <SelectTrigger id="compensation-type" aria-labelledby="compensation-type-label" :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="time">时长补偿</SelectItem>
                                        <SelectItem value="points">点数补偿</SelectItem>
                                        <SelectItem value="card">卡密补发</SelectItem>
                                        <SelectItem value="refund">退款</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div class="space-y-1.5">
                                <Label for="compensation-amount" class="block text-xs font-bold opacity-70 uppercase">{{ compensationAmountLabel }}</Label>
                                <Input id="compensation-amount" type="number" v-model.number="newComp.amount" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" :placeholder="compensationAmountPlaceholder" min="0" />
                            </div>
                        </div>
                        <div class="space-y-1.5">
                            <Label for="compensation-reason" class="block text-xs font-bold opacity-70 uppercase">补偿原因</Label>
                            <Textarea id="compensation-reason" v-model="newComp.reason" rows="3" :class="['w-full min-w-0 rounded-md', dialogTextareaClass]" placeholder="详细说明补偿原因..." />
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400 sm:hidden">
                        补偿内容
                    </span>
                </div>
            </div>
            <DialogFooter class="sm:border-t sm:pt-4">
                <Button variant="outline" @click="createDialogOpen = false">取消</Button>
                <Button @click="createCompensation">提交</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 帮助弹窗 -->
    <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
        <DialogContent class="max-w-[620px] sm:max-w-[640px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ infoDialog.title }}
                    <span v-if="infoDialog.paged" class="ml-2 text-xs text-muted-foreground font-normal">
                        ({{ infoDialog.currentIndex + 1 }}/{{ infoDialog.content.length }})
                    </span>
                </DialogTitle>
                <DialogDescription class="hidden sm:block">查看补偿记录的规则与处理说明。</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground sm:space-y-5">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9 sm:space-y-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">功能说明</p>
                    <p class="min-h-[80px] whitespace-pre-line leading-relaxed">
                        {{ infoDialog.content[infoDialog.currentIndex] }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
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
