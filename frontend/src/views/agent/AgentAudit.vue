<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { useAppStore } from '@/stores/app';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import TableStatusRow from '@/components/TableStatusRow.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog';
import {
    Eye, Download, CreditCard, User,
    Lightbulb, HelpCircle, ChevronLeft, ChevronRight,
    RefreshCw,
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { useToast } from '@/composables/useToast';
import type { AgentAuditRecord, AuditRecordStatus } from '@/types';
import { auditRecordStatusConfig } from '@/types';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import { useModuleGate } from '@/composables/useModuleGate';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';

const toast = useToast();
const appStore = useAppStore();
const hasAppHeaderActions = typeof document !== 'undefined' && document.getElementById('app-header-actions') !== null;
const hasAppFilterActions = typeof document !== 'undefined' && document.getElementById('app-filter-actions') !== null;

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.agent_enabled,
    configTab: 'trial'
});

// 数据状态
const records = ref<AgentAuditRecord[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);

const searchQuery = ref('');
type AuditStatusFilter = 'all' | AuditRecordStatus;
interface AuditRecordParams {
    app_id?: string;
    status?: AuditRecordStatus;
    keyword?: string;
}
interface AuditExportParams {
    app_id?: string;
    status?: AuditRecordStatus;
}
interface AgentAuditExportRecord {
    card_code: string;
    agent_name: string;
    product_name: string;
    fetch_time: string;
    status: AuditRecordStatus;
    use_user: string;
}
const statusOptions: Array<{ v: AuditStatusFilter; l: string }> = [
    { v: 'all', l: '全部' },
    { v: 'unused', l: '未使用' },
    { v: 'used', l: '已使用' },
    { v: 'expired', l: '已过期' },
];
const statusFilter = ref<AuditStatusFilter>('all');

// 加载审计记录
const loadRecords = async (refresh = false) => {
    if (moduleDisabled.value) {
        records.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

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
        const params: AuditRecordParams = {};
        if (appStore.currentAppId) params.app_id = appStore.currentAppId;
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value.trim();

        const res = await api.get('agents/audit', { params });
        records.value = res.data.items || [];
        return true;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '加载审计记录失败，请稍后重试');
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
        toast.success('提卡审计已刷新');
    }
};

// 监听应用切换
watch(() => appStore.currentAppId, async () => {
    await checkModuleStatus();
    loadRecords();
});

// 监听筛选变化
const debouncedLoadRecords = useDebounceFn(() => {
    loadRecords();
}, 300);

watch([statusFilter, searchQuery], () => {
    debouncedLoadRecords();
});

onMounted(async () => {
    await checkModuleStatus();
    loadRecords();
});

const filteredRecords = computed(() => records.value);

const detailDialogOpen = ref(false);
const viewingRecord = ref<AgentAuditRecord | null>(null);
const exporting = ref(false);

const viewDetail = (record: AgentAuditRecord) => {
    viewingRecord.value = record;
    detailDialogOpen.value = true;
};

const csvValue = (value: string | number | null | undefined) => `"${String(value ?? '').replace(/"/g, '""')}"`;

const exportRecords = async () => {
    if (!appStore.currentAppId) {
        toast.warning('请先选择应用');
        return;
    }

    exporting.value = true;
    try {
        const params: AuditExportParams = { app_id: appStore.currentAppId };
        if (statusFilter.value !== 'all') params.status = statusFilter.value;

        const res = await api.get('agents/audit/export', { params });
        const exportData: AgentAuditExportRecord[] = res.data.records || [];
        if (exportData.length === 0) {
            toast.warning('没有可导出的提卡审计记录');
            return;
        }

        const headers = ['卡密', '代理商', '商品', '提取时间', '状态', '使用用户'];
        const rows = exportData.map(record => [
            record.card_code,
            record.agent_name,
            record.product_name,
            record.fetch_time,
            auditRecordStatusConfig[record.status]?.label || record.status,
            record.use_user || '-'
        ].map(csvValue).join(','));
        const csv = [headers.join(','), ...rows].join('\n');
        const blob = new Blob(['\uFEFF' + csv], { type: 'text/csv;charset=utf-8;' });
        const link = document.createElement('a');
        link.href = URL.createObjectURL(blob);
        link.download = `提卡审计_${new Date().toISOString().slice(0, 10)}.csv`;
        link.click();
        URL.revokeObjectURL(link.href);
        toast.success(`已导出 ${exportData.length} 条提卡审计记录`);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '导出提卡审计失败'));
    } finally {
        exporting.value = false;
    }
};

// 帮助
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '提卡审计说明',
        content: [
            '【审计用途】\n记录所有代理商提取的卡密流向，便于追溯和核查。',
            '【状态说明】\n• 未使用: 卡密已发放但未被激活\n• 已使用: 卡密已被用户激活使用\n• 已过期: 超过有效期未使用',
            '【数据导出】\n支持导出Excel格式，可按时间、代理商、状态等条件筛选导出。'
        ],
        paged: true,
        currentIndex: 0
    };
};
</script>

<template>
    <ModuleDisabledState
        v-if="moduleLoading || moduleDisabled"
        :loading="moduleLoading"
        :disabled="moduleDisabled"
        title="代理商系统已禁用"
        description="当前应用的代理商系统未启用。如需使用代理商审计功能，请前往应用配置中开启「代理商系统」选项。"
        @configure="goToAppConfig"
    />

    <!-- 正常内容 -->
    <div v-else class="flex-1 overflow-y-auto p-3 md:p-4 space-y-3 md:space-y-4 animate-in fade-in duration-300">

        <!-- Teleport 按钮和帮助到 Tabs 右侧 -->
        <Teleport to="#page-header-actions">
            <div class="flex items-center gap-2">
                <Button size="sm" variant="outline" class="hidden h-8 text-xs sm:inline-flex" @click="exportRecords" :disabled="exporting || filteredRecords.length === 0">
                    <Download class="w-3.5 h-3.5 mr-1.5" /> {{ exporting ? '导出中' : '导出' }}
                </Button>
                <Button size="sm" variant="outline" class="hidden h-8 text-xs sm:inline-flex" @click="refreshRecords" :disabled="isRefreshing || !appStore.currentAppId">
                    <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
                </Button>
            </div>
        </Teleport>

        <Teleport v-if="hasAppFilterActions" to="#app-filter-actions" defer>
            <Button
                data-testid="agent-audit-mobile-export-button"
                variant="outline"
                size="icon"
                class="h-8 w-8 !flex-none sm:hidden"
                aria-label="导出提卡审计"
                :disabled="exporting || filteredRecords.length === 0"
                @click="exportRecords"
            >
                <Download class="w-3.5 h-3.5" />
            </Button>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton label="提卡审计说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">提卡审计说明</span>
            </TooltipButton>
        </Teleport>

        <ListSearchToolbar
            v-model="searchQuery"
            search-id="audit-search"
            search-label="搜索审计记录"
            search-placeholder="搜索卡密、代理商或订单号..."
            :disabled="!appStore.currentAppId"
            mobile-inline-controls
        >
            <template #filters>
                <Select :model-value="statusFilter" @update:model-value="value => statusFilter = value as AuditStatusFilter">
                    <SelectTrigger
                        data-testid="agent-audit-status-filter-select"
                        class="h-9 w-24 shrink-0 border-muted/70 bg-muted/30 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-label="筛选提卡状态"
                        :disabled="!appStore.currentAppId"
                    >
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end" :class="['min-w-0', 'sm:min-w-32']">
                        <SelectItem v-for="opt in statusOptions" :key="opt.v" :value="opt.v">
                            {{ opt.l }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <button v-for="opt in statusOptions"
                    :key="opt.v" :data-testid="`agent-audit-status-filter-chip-${opt.v}`" @click="statusFilter = opt.v"
                    :class="cn('hidden shrink-0 rounded px-3 py-1 text-xs font-medium transition-colors sm:inline-flex sm:items-center', statusFilter === opt.v ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted')">
                    {{ opt.l }}
                </button>
            </template>
        </ListSearchToolbar>

        <StaleDataAlert
            v-if="loadError && filteredRecords.length > 0"
            title="当前显示的是上次成功加载的提卡审计"
            :message="loadError"
            @retry="refreshRecords"
        />

        <ListEmptyState v-if="!appStore.currentAppId" :icon="CreditCard" message="暂无提卡审计，请先创建应用" compact />

        <div v-else-if="filteredRecords.length > 0" class="space-y-3 sm:hidden"><Card v-for="record in filteredRecords" :key="record.record_id" class="border-muted shadow-none"><CardContent class="p-3"><div class="flex min-w-0 items-start justify-between gap-2"><div class="min-w-0"><code class="block truncate text-sm font-mono">{{ record.card_code }}</code><p class="mt-1 truncate text-xs text-muted-foreground">{{ record.agent_name }} · {{ record.product_name }}</p></div><Badge :class="cn('shrink-0 text-[10px]', auditRecordStatusConfig[record.status].bg, auditRecordStatusConfig[record.status].color)">{{ auditRecordStatusConfig[record.status].label }}</Badge></div><div class="mt-2 flex justify-between text-xs text-muted-foreground"><span>{{ formatDateTime(record.fetch_time) }}</span><span>{{ record.use_user || '未使用' }}</span></div></CardContent></Card></div>
        <div v-else-if="!loading && !loadError" class="py-10 text-center text-sm text-muted-foreground">暂无提卡审计记录<br /><span class="text-xs">当前筛选条件下没有提卡审计记录</span></div>
        <Card v-if="filteredRecords.length > 0 || loading || loadError" class="hidden shadow-none border-muted sm:block">
            <CardContent class="p-0">
                <div class="overflow-x-auto">
                <table class="w-full">
                    <thead class="bg-muted/30">
                        <tr class="text-xs text-muted-foreground">
                            <th class="text-left p-3 font-medium">卡密</th>
                            <th class="text-left p-3 font-medium">代理商</th>
                            <th class="text-center p-3 font-medium">商品</th>
                            <th class="text-center p-3 font-medium">提取时间</th>
                            <th class="text-center p-3 font-medium">使用信息</th>
                            <th class="text-center p-3 font-medium">状态</th>
                            <th class="text-right p-3 font-medium">操作</th>
                        </tr>
                    </thead>
                    <tbody class="divide-y">
                        <TableStatusRow v-if="loading" :col-span="7" loading />
                        <TableStatusRow
                            v-else-if="loadError && filteredRecords.length === 0"
                            :col-span="7"
                            :icon="CreditCard"
                            title="提卡审计加载失败"
                            :message="loadError"
                            padded
                        >
                            <Button variant="outline" size="sm" class="h-8 text-xs" @click="refreshRecords">
                                <RefreshCw class="w-3.5 h-3.5 mr-1.5" />
                                重新加载
                            </Button>
                        </TableStatusRow>
                        <TableStatusRow
                            v-else-if="filteredRecords.length === 0"
                            :col-span="7"
                            :icon="CreditCard"
                            title="暂无提卡审计记录"
                            message="当前筛选条件下没有提卡审计记录"
                            padded
                        />
                        <tr v-else v-for="record in filteredRecords" :key="record.record_id" class="hover:bg-muted/30 transition-colors">
                            <td class="p-3">
                                <code class="text-sm font-mono">{{ record.card_code }}</code>
                            </td>
                            <td class="p-3">
                                <div class="flex items-center space-x-2">
                                    <User class="w-4 h-4 text-muted-foreground" />
                                    <span class="text-sm">{{ record.agent_name }}</span>
                                </div>
                            </td>
                            <td class="p-3 text-center text-sm">{{ record.product_name }}</td>
                            <td class="p-3 text-center text-xs text-muted-foreground">{{ formatDateTime(record.fetch_time) }}</td>
                            <td class="p-3 text-center">
                                <div v-if="record.use_time" class="text-xs">
                                    <p>{{ record.use_user }}</p>
                                    <p class="text-muted-foreground">{{ formatDateTime(record.use_time) }}</p>
                                </div>
                                <span v-else class="text-xs text-muted-foreground">-</span>
                            </td>
                            <td class="p-3 text-center">
                                <Badge :class="cn('text-[10px]', auditRecordStatusConfig[record.status].bg, auditRecordStatusConfig[record.status].color)">
                                    {{ auditRecordStatusConfig[record.status].label }}
                                </Badge>
                            </td>
                            <td class="p-3 text-right">
                                <TooltipButton label="查看详情" variant="ghost" size="icon" class="h-7 w-7" @click="viewDetail(record)">
                                    <Eye class="w-4 h-4" />
                                </TooltipButton>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div>
            </CardContent>
        </Card>
    </div>

    <Dialog :open="detailDialogOpen" @update:open="v => detailDialogOpen = v">
        <DialogContent class="max-w-[620px]" v-if="viewingRecord">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <CreditCard class="w-5 h-5 mr-2 text-primary" />
                    卡密详情
                </DialogTitle>
                <DialogDescription class="sr-only">查看卡密提取和使用详细信息</DialogDescription>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9">
                    <div class="rounded-lg border border-border/50 bg-background/70 p-3">
                        <code class="text-lg font-mono font-bold">{{ viewingRecord.card_code }}</code>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        卡密信息
                    </span>
                </div>

                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 py-3">
                    <div class="grid gap-3 pr-24 text-sm sm:grid-cols-2">
                        <div><span class="text-muted-foreground">代理商:</span> {{ viewingRecord.agent_name }}</div>
                        <div><span class="text-muted-foreground">商品:</span> {{ viewingRecord.product_name }}</div>
                        <div><span class="text-muted-foreground">供货单:</span> {{ viewingRecord.supply_order }}</div>
                        <div><span class="text-muted-foreground">提取时间:</span> {{ formatDateTime(viewingRecord.fetch_time) }}</div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                        提取记录
                    </span>
                </div>

                <div v-if="viewingRecord.use_time" class="relative rounded-lg border border-green-500/20 bg-green-500/10 px-3 py-3">
                    <div class="pr-24">
                        <p class="mb-1 text-sm font-medium text-green-600">使用信息</p>
                        <p class="text-xs">用户: {{ viewingRecord.use_user }}</p>
                        <p class="text-xs">时间: {{ formatDateTime(viewingRecord.use_time) }}</p>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-green-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-green-600 dark:text-green-400">
                        使用信息
                    </span>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" @click="detailDialogOpen = false">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
        <DialogContent class="max-w-[620px]">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ infoDialog.title }}
                </DialogTitle>
                <DialogDescription class="sr-only">查看提卡审计功能说明</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9">
                    <p class="min-h-[80px] whitespace-pre-line leading-relaxed">{{ infoDialog.content[infoDialog.currentIndex] }}</p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        功能说明
                    </span>
                </div>
                <div v-if="infoDialog.content.length > 1" class="flex items-center justify-between border-t pt-4">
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
</template>
