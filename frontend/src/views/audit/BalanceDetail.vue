/******************************************************************************
 *  File: frontend/src/views/audit/BalanceDetail.vue
 *  Description: Vue component BalanceDetail for BalanceDetail, with script setup and template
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

﻿<script setup lang="ts">
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { ref, watch, onMounted, computed, type Component } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Card, CardContent } from '@/components/ui/card';
import { Button, TooltipButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import TableStatusRow from '@/components/TableStatusRow.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import UserIdentity from '@/components/UserIdentity.vue';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import {
    Wallet, Search, Download, TrendingUp, TrendingDown, ArrowDownRight,
    CreditCard, RefreshCw, Gift, ShoppingCart, Lightbulb, HelpCircle, ChevronLeft, ChevronRight, XCircle
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { useToast } from '@/composables/useToast';
import { useAppStore } from '@/stores/app';
import { useUserStore } from '@/stores/user';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { formatDateTime } from '@/utils/formatters';
import { getErrorMessage } from '@/utils/errors';
import { collectPagedCsvRows, downloadCsv } from '@/utils/pagedCsvExport';
import api from '@/lib/axios';
import FilterTabs from '@/components/FilterTabs.vue';

const toast = useToast();
const appStore = useAppStore();
const userStore = useUserStore();
const balanceDetailScrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions } = useTeleportTargetAvailability();

// 判断是否为代理商
const isAgent = computed(() => userStore.user?.role === 'agent');

// API 路径：管理员和代理商的后端路由不同
// 管理员：/logs/balance
// 代理商：/agent/balance/records
const balanceApiPath = computed(() => isAgent.value ? '/agent/balance/records' : '/logs/balance');

// 接口（兼容管理员 BalanceLog 与代理商余额记录）
interface BalanceRecord {
    log_id?: string;
    id?: string;
    created_at: string;
    app_id?: string | null;
    license_user_id?: string;
    username?: string;
    type: string;
    time_change?: number;
    points_change?: number;
    before_time?: number;
    before_points?: number;
    after_time?: number;
    after_points?: number;
    related_type?: string;
    related_id?: string;
    remark?: string;
    user_id?: string;
    amount?: number;
    balance_after?: number;
    description?: string;
}

interface BalanceQueryParams {
    app_id?: string;
    type?: string;
    keyword?: string;
    page_size?: number;
}

// 数据状态
const records = ref<BalanceRecord[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
const searchQuery = ref('');
const typeFilter = ref('all');
const adminTypeOptions = [
    { value: 'all', label: '全部' },
    { value: 'recharge', label: '充值' },
    { value: 'consume', label: '消费' },
    { value: 'deduct', label: '扣除' },
    { value: 'compensate', label: '补偿' },
    { value: 'expire', label: '过期' },
    { value: 'admin', label: '调整' },
];
const agentTypeOptions = [
    { value: 'all', label: '全部' },
    { value: 'expense', label: '支出' },
];
const typeOptions = computed(() => isAgent.value ? agentTypeOptions : adminTypeOptions);

// 类型配置
const typeConfig: Record<string, { label: string; icon: Component; color: string }> = {
    recharge: { label: '充值', icon: CreditCard, color: 'text-green-500' },
    consume: { label: '消费', icon: ShoppingCart, color: 'text-blue-500' },
    deduct: { label: '扣除', icon: TrendingDown, color: 'text-red-500' },
    compensate: { label: '补偿', icon: Gift, color: 'text-purple-500' },
    expire: { label: '过期', icon: RefreshCw, color: 'text-gray-500' },
    admin: { label: '调整', icon: TrendingUp, color: 'text-amber-500' },
    expense: { label: '支出', icon: ArrowDownRight, color: 'text-red-500' }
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
        const params: BalanceQueryParams = {};
        if (appStore.currentAppId) params.app_id = appStore.currentAppId;
        if (typeFilter.value !== 'all') params.type = typeFilter.value;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value.trim();

        const res = await api.get(balanceApiPath.value, { params });
        records.value = res.data.items || [];
        return true;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '加载余额明细失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
};

// 导出余额明细
const exportRecords = async () => {
    try {
        const params: BalanceQueryParams = {};
        if (appStore.currentAppId) params.app_id = appStore.currentAppId;
        if (typeFilter.value !== 'all') params.type = typeFilter.value;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value;

        const headers = isAgent.value
            ? ['类型', '金额', '余额', '说明', '时间']
            : ['类型', '用户名', '用户ID', '时长变化(分钟)', '点数变化', '变化前时长', '变化前点数', '变化后时长', '变化后点数', '备注', '时间'];
        const { rows, count } = await collectPagedCsvRows<BalanceRecord>(
            async (page, pageSize) => {
                const res = await api.get(balanceApiPath.value, { params: { ...params, page, page_size: pageSize } });
                return { items: res.data.items || [], total: res.data.total };
            },
            (record) => isAgent.value
                ? [
                    typeConfig[record.type]?.label || record.type,
                    record.type === 'expense' ? -(record.amount || 0) : (record.amount || 0),
                    record.balance_after || 0,
                    record.description || '',
                    record.created_at || ''
                ]
                : [
                    typeConfig[record.type]?.label || record.type,
                    record.username || '',
                    record.license_user_id || '',
                    record.time_change || 0,
                    record.points_change || 0,
                    record.before_time || 0,
                    record.before_points || 0,
                    record.after_time || 0,
                    record.after_points || 0,
                    record.remark || '',
                    record.created_at || ''
                ],
        );

        downloadCsv(`余额明细_${new Date().toISOString().slice(0, 10)}.csv`, headers, rows);
        toast.success(`已导出 ${count} 条余额明细`);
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
        title: '余额明细说明',
        content: [
            '【变动类型】\n• 充值：用户购买或激活卡密\n• 消费：正常使用扣时长/点数\n• 扣除：管理员手动扣除\n• 补偿：系统补偿或管理员赠送\n• 过期：时长/点数过期清零\n• 调整：管理员批量调整',
            '【时长和点数】系统支持双计费模式，时长按分钟计算，点数按次数扣减。',
            '【余额记录】每次余额变化都会生成详细记录，包含变化前后的余额快照。',
            '【数据导出】可将余额明细导出为 CSV 格式，用于财务审计和数据分析。'
        ],
        paged: true,
        currentIndex: 0
    };
};


const refreshRecords = async () => {
    const loaded = await loadRecords(true);
    if (loaded) {
        toast.success(isAgent.value ? '余额记录已刷新' : '余额明细已刷新');
    }
};

// 监听
watch(() => appStore.currentAppId, () => {
    loadRecords();
});

const debouncedLoadRecords = useDebounceFn(() => {
    loadRecords();
}, 300);

watch([searchQuery, typeFilter], () => debouncedLoadRecords());
onMounted(() => {
    loadRecords();
});
</script>

<template>
    <div data-testid="balance-detail-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <!-- 页面头部：导出和灯泡 -->
        <Teleport to="#page-header-actions" defer>
            <Button size="sm" variant="outline" class="app-control-panel h-8 text-xs" @click="exportRecords" :disabled="records.length === 0">
                <Download class="w-3.5 h-3.5 mr-1.5" /> 导出
            </Button>
            <Button size="sm" variant="outline" class="app-control-panel h-8 text-xs" @click="refreshRecords" :disabled="isRefreshing || !appStore.currentAppId">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton label="余额明细说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">余额明细说明</span>
            </TooltipButton>
        </Teleport>

        <div class="flex items-center gap-2" :class="{ 'opacity-50 pointer-events-none': !appStore.currentAppId }">
            <div class="relative flex-1">
                <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input id="balance-search" aria-label="搜索余额明细" v-model="searchQuery" :placeholder="isAgent ? '搜索订单号或商品...' : '搜索描述或单号...'" class="app-control-panel h-9 pl-9" :disabled="!appStore.currentAppId" />
            </div>
            <FilterTabs
                :model-value="typeFilter"
                :options="typeOptions"
                ariaLabel="筛选余额类型"
                test-id="balance-type-filter-tabs"
                option-test-id-prefix="balance-type-filter-chip"
                :disabled="!appStore.currentAppId"
                @update:model-value="value => typeFilter = value"
            />
        </div>

        <div :ref="balanceDetailScrollbarAlignment.setScrollContainer" data-testid="balance-detail-list-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
        <div :ref="balanceDetailScrollbarAlignment.setContentContainer" data-testid="balance-detail-content" class="space-y-3 md:space-y-4">
        <StaleDataAlert
            v-if="loadError && records.length > 0"
            :title="`当前显示的是上次成功加载的${isAgent ? '余额记录' : '余额明细'}`"
            :message="loadError"
            @retry="refreshRecords"
        />

        <Card class="app-content-panel shadow-none border-muted">
            <CardContent class="p-0">
                <div class="overflow-x-auto">
                <table class="w-full">
                    <thead class="bg-muted/30">
                        <tr v-if="isAgent" class="text-xs text-muted-foreground">
                            <th scope="col" class="text-left p-3 font-medium">类型</th>
                            <th scope="col" class="text-center p-3 font-medium">金额</th>
                            <th scope="col" class="text-center p-3 font-medium">余额</th>
                            <th scope="col" class="text-left p-3 font-medium">说明</th>
                            <th scope="col" class="text-center p-3 font-medium">时间</th>
                        </tr>
                        <tr v-else class="text-xs text-muted-foreground">
                            <th scope="col" class="text-left p-3 font-medium">类型</th>
                            <th scope="col" class="text-left p-3 font-medium">用户</th>
                            <th scope="col" class="text-center p-3 font-medium">时长变化</th>
                            <th scope="col" class="text-center p-3 font-medium">点数变化</th>
                            <th scope="col" class="text-left p-3 font-medium">备注</th>
                            <th scope="col" class="text-center p-3 font-medium">时间</th>
                        </tr>
                    </thead>
                    <tbody class="divide-y">
                        <TableStatusRow v-if="loading" :col-span="isAgent ? 5 : 6" loading />
                        <TableStatusRow v-else-if="!appStore.currentAppId" :col-span="isAgent ? 5 : 6" message="暂无数据，请先创建应用" />
                        <TableStatusRow v-else-if="loadError && records.length === 0" :col-span="isAgent ? 5 : 6" :icon="XCircle" :title="isAgent ? '余额记录暂时不可用' : '余额明细暂时不可用'" :message="loadError">
                            <Button variant="outline" size="sm" @click="refreshRecords">
                                <RefreshCw class="w-3.5 h-3.5 mr-1.5" />
                                重新加载
                            </Button>
                        </TableStatusRow>
                        <TableStatusRow v-else-if="records.length === 0" :col-span="isAgent ? 5 : 6" message="暂无数据" />
                        <template v-else-if="isAgent">
                            <tr v-for="record in records" :key="record.id || record.created_at" class="hover:bg-muted/30 transition-colors">
                                <td class="p-3">
                                    <div class="flex items-center space-x-2">
                                        <div :class="cn('p-1.5 rounded-lg', typeConfig[record.type]?.color ? 'bg-opacity-10' : 'bg-muted')">
                                            <component :is="typeConfig[record.type]?.icon || Wallet" :class="cn('w-4 h-4', typeConfig[record.type]?.color || 'text-muted-foreground')" />
                                        </div>
                                        <span class="text-sm">{{ typeConfig[record.type]?.label || record.type }}</span>
                                    </div>
                                </td>
                                <td class="p-3 text-center">
                                    <span class="font-bold text-sm" :class="record.type === 'expense' ? 'text-red-600' : 'text-green-600'">
                                        {{ record.type === 'expense' ? '-' : '+' }}{{ Number(record.amount || 0).toFixed(2) }}
                                    </span>
                                </td>
                                <td class="p-3 text-center">
                                    <span class="text-sm text-muted-foreground">{{ Number(record.balance_after || 0).toFixed(2) }}</span>
                                </td>
                                <td class="p-3 text-sm text-muted-foreground">{{ record.description || '-' }}</td>
                                <td class="p-3 text-center text-xs text-muted-foreground">{{ formatDateTime(record.created_at) }}</td>
                            </tr>
                        </template>
                        <template v-else>
                            <tr v-for="record in records" :key="record.log_id || record.created_at" class="hover:bg-muted/30 transition-colors">
                                <td class="p-3">
                                    <div class="flex items-center space-x-2">
                                        <div :class="cn('p-1.5 rounded-lg', typeConfig[record.type]?.color ? 'bg-opacity-10' : 'bg-muted')">
                                            <component :is="typeConfig[record.type]?.icon || Wallet" :class="cn('w-4 h-4', typeConfig[record.type]?.color || 'text-muted-foreground')" />
                                        </div>
                                        <span class="text-sm">{{ typeConfig[record.type]?.label || record.type }}</span>
                                    </div>
                                </td>
                                <td class="p-3">
                                    <UserIdentity :seed="record.license_user_id" :name="record.username" :id-text="record.license_user_id" id-prefix="ID:" />
                                </td>
                                <td class="p-3 text-center">
                                    <span v-if="record.time_change !== 0" :class="cn('font-bold text-sm', (record.time_change || 0) > 0 ? 'text-green-600' : 'text-red-600')">
                                        {{ (record.time_change || 0) > 0 ? '+' : '' }}{{ record.time_change || 0 }} 分钟
                                    </span>
                                    <span v-else class="text-muted-foreground">-</span>
                                </td>
                                <td class="p-3 text-center">
                                    <span v-if="record.points_change !== 0" :class="cn('font-bold text-sm', (record.points_change || 0) > 0 ? 'text-green-600' : 'text-red-600')">
                                        {{ (record.points_change || 0) > 0 ? '+' : '' }}{{ record.points_change || 0 }}
                                    </span>
                                    <span v-else class="text-muted-foreground">-</span>
                                </td>
                                <td class="p-3 text-sm text-muted-foreground">{{ record.remark || '-' }}</td>
                                <td class="p-3 text-center text-xs text-muted-foreground">{{ formatDateTime(record.created_at) }}</td>
                            </tr>
                        </template>
                    </tbody>
                </table>
                </div>
            </CardContent>
        </Card>
        </div>
        </div>

        <!-- 帮助弹窗 -->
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
