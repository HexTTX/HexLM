<script setup lang="ts">
import { ref, computed, onMounted, watch, shallowRef, type Component } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription, DialogFooter } from '@/components/ui/dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import {
    CreditCard, Plus, Copy, Download, Eye, EyeOff,
    Clock, Zap, Lightbulb, HelpCircle, ChevronLeft, ChevronRight,
    CheckCircle2, XCircle, Timer, Trash2, Loader2, AlertTriangle,
    Square, CheckSquare, Layers, Ban, Check, RefreshCw, Settings
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import { useClipboard } from '@vueuse/core';
import { useAppStore } from '@/stores/app';
import { useUserStore } from '@/stores/user';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { formatTime, formatDateTime } from '@/utils/formatters';
import { getErrorMessage } from '@/utils/errors';
import type { Card as CardItem } from '@/types';
import { cardStatusConfig, cardTypes } from '@/types';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import { useModuleGate } from '@/composables/useModuleGate';
import api from '@/lib/axios';

const toast = useToast();
const { copy } = useClipboard();
const appStore = useAppStore();
const userStore = useUserStore();

// 判断是否为代理商
const isAgent = computed(() => userStore.user?.role === 'agent');

// API 基础路径
const apiBase = computed(() => isAgent.value ? '/agent/cards' : '/license/cards');

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !String(app.login_mode || '').includes('card'),
    configTab: 'basic',
    skipForAgent: true
});

// 数据状态
const cards = ref<CardItem[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);

// 筛选状态
const searchQuery = ref('');
type CardStatusFilter = 'all' | 'unused' | 'bound' | 'recharged' | 'expired' | 'disabled';

interface CardListQueryParams {
    page?: number;
    page_size?: number;
    app_id?: string | null;
    status?: Exclude<CardStatusFilter, 'all'>;
    keyword?: string;
    batch_no?: string;
}

const statusFilter = ref<CardStatusFilter>('all');
const statusOptions: Array<{ v: CardStatusFilter; l: string }> = [
    { v: 'all', l: '全部' },
    { v: 'unused', l: '未使用' },
    { v: 'bound', l: '已绑定' },
    { v: 'recharged', l: '已充值' },
    { v: 'expired', l: '已过期' },
    { v: 'disabled', l: '已禁用' }
];
const showCardCode = ref<string | null>(null);
const generateDialogOpen = ref(false);
const generating = ref(false);
const generateForm = ref({
    type: 'month',
    usage_type: 'login', // 登录卡或充值卡
    count: 10,
    prefix: 'HEXLM',
    expires_days: 365
});

// 管理模式
const isManageMode = ref(false);
const selectedCardIds = shallowRef<Set<string>>(new Set());
const selectedCount = ref(0); // 追踪选中数量，避免频繁访问 Set.size
const isProcessing = ref(false);

// 新建单张卡密弹窗
const createDialogOpen = ref(false);
const createForm = ref({
    code: '',
    type: 'month',
    usage_type: 'login', // 登录卡或充值卡
    expires_days: 365
});
const isCreating = ref(false);
const createdCode = ref<string | null>(null);
const showCreatedDialog = ref(false);

// 生成随机卡密码
const generateCardCode = () => {
    const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789';
    const prefix = createForm.value.code.split('-')[0] || 'HEXLM';
    let code = prefix;
    for (let i = 0; i < 3; i++) {
        code += '-';
        for (let j = 0; j < 4; j++) {
            code += chars.charAt(Math.floor(Math.random() * chars.length));
        }
    }
    createForm.value.code = code;
};

// 打开新建弹窗
const openCreateDialog = () => {
    if (isAgent.value) {
        toast.warning('代理商请通过供货订单提取卡密');
        return;
    }
    createForm.value = {
        code: '',
        type: 'month',
        usage_type: 'login',
        expires_days: 365
    };
    generateCardCode();
    createDialogOpen.value = true;
};

// 创建单张卡密
const handleCreateCard = async () => {
    if (isAgent.value) {
        toast.warning('代理商请通过供货订单提取卡密');
        return;
    }
    if (!createForm.value.code.trim()) {
        toast.warning('请输入卡密码');
        return;
    }
    if (!appStore.currentAppId) {
        toast.warning('请先选择应用');
        return;
    }

    isCreating.value = true;
    try {
        const cardType = cardTypes.find(t => t.value === createForm.value.type);
        const expiresAt = new Date(Date.now() + createForm.value.expires_days * 24 * 60 * 60 * 1000)
            .toISOString().slice(0, 10);

        const res = await api.post(apiBase.value, {
            app_id: appStore.currentAppId,
            code: createForm.value.code.trim(),
            type: cardType?.label || createForm.value.type,
            usage_type: createForm.value.usage_type,
            time_value: cardType?.time || 0,
            points_value: cardType?.points || 0,
            expires_at: expiresAt
        });

        createdCode.value = res.data?.card?.code || res.data?.code || createForm.value.code;
        createDialogOpen.value = false;
        showCreatedDialog.value = true;
        loadCards();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '创建失败'));
    } finally {
        isCreating.value = false;
    }
};

// 卡密状态图标映射
const statusIcons: Record<string, Component> = { unused: CheckCircle2, bound: Timer, recharged: Check, expired: XCircle, disabled: Ban };

// 加载卡密列表
const loadCards = async (refresh = false) => {
    if (!appStore.currentAppId) {
        cards.value = [];
        total.value = 0;
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (moduleDisabled.value) {
        cards.value = [];
        total.value = 0;
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    const hadCachedItems = cards.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        cards.value = [];
        total.value = 0;
    }
    loadError.value = '';
    try {
        const params: CardListQueryParams = {
            page: page.value,
            page_size: pageSize.value,
        };
        if (appStore.currentAppId) {
            params.app_id = appStore.currentAppId;
        }
        if (statusFilter.value !== 'all') {
            params.status = statusFilter.value;
        }
        if (searchQuery.value.trim()) {
            params.keyword = searchQuery.value.trim();
        }

        const res = await api.get(apiBase.value, { params });
        cards.value = res.data.items || [];
        total.value = res.data.total || 0;
        return true;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '加载卡密列表失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
};

const refreshCards = async () => {
    const loaded = await loadCards(true);
    if (loaded) {
        toast.success('卡密列表已刷新');
    }
};

// 监听应用切换
watch(() => appStore.currentAppId, async () => {
    await checkModuleStatus();
    page.value = 1;
    loadCards();
});

// 创建防抖版本的加载函数
const debouncedLoadCards = useDebounceFn(() => {
    page.value = 1;
    loadCards();
}, 300);

// 监听筛选条件变化
watch([statusFilter, searchQuery], () => {
    debouncedLoadCards();
});

// 初始加载
onMounted(async () => {
    await checkModuleStatus();
    loadCards();
});

// 分页
const totalPages = computed(() => Math.ceil(total.value / pageSize.value));
const prevPage = () => {
    if (page.value > 1) {
        page.value--;
        loadCards();
    }
};
const nextPage = () => {
    if (page.value < totalPages.value) {
        page.value++;
        loadCards();
    }
};

const maskCode = (code: string) => {
    const parts = code.split('-');
    if (parts.length < 2) return code;
    return parts[0] + '-****-****-' + parts[parts.length - 1];
};

const copyCode = (code: string) => {
    copy(code);
    toast.success('卡密已复制');
};

const singleDeleteDialogOpen = ref(false);
const deletingCard = ref<CardItem | null>(null);
const deletingCardId = ref('');

const confirmDeleteCard = (card: CardItem) => {
    deletingCard.value = card;
    singleDeleteDialogOpen.value = true;
};

const deleteCard = async (card: CardItem) => {
    if (deletingCardId.value) return;
    deletingCardId.value = card.id;
    try {
        await api.delete(`${apiBase.value}/${card.id}`);
        toast.deleted('卡密已删除');
        loadCards();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败'));
    } finally {
        deletingCardId.value = '';
        singleDeleteDialogOpen.value = false;
        deletingCard.value = null;
    }
};

const handleGenerate = async () => {
    if (isAgent.value) {
        toast.warning('代理商请通过供货订单提取卡密');
        return;
    }
    if (!appStore.currentAppId) {
        toast.error('请先选择应用');
        return;
    }

    generating.value = true;
    try {
        const cardType = cardTypes.find(t => t.value === generateForm.value.type);
        const expiresAt = new Date(Date.now() + generateForm.value.expires_days * 24 * 60 * 60 * 1000)
            .toISOString().slice(0, 10);

        const generateEndpoint = `${apiBase.value}/generate`;
        const generatePayload = {
            app_id: appStore.currentAppId,
            type: cardType?.label || generateForm.value.type,
            usage_type: generateForm.value.usage_type,
            count: generateForm.value.count,
            time_value: cardType?.time || 0,
            points_value: cardType?.points || 0,
            prefix: generateForm.value.prefix,
            expires_at: expiresAt
        };

        await api.post(generateEndpoint, generatePayload);

        toast.success(`成功生成 ${generateForm.value.count} 张卡密`);
        generateDialogOpen.value = false;
        loadCards();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '生成失败'));
    } finally {
        generating.value = false;
    }
};

// 帮助信息
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '激活码说明',
        content: [
            '【卡密类型】\n• 体验卡：供新用户试用\n• 周卡/月卡/年卡：按时长计费\n• 点数卡：按功能次数计费',
            '【卡密状态】\n• 未使用：可正常激活\n• 已使用：已被用户激活\n• 已过期：超过有效期\n• 已禁用：紧急停用，无法使用',
            isAgent.value ? '【代理提卡】代理商通过供货订单提取卡密，系统会按商品价格和代理折扣扣除余额。' : '【批量生成】支持一次性生成多张卡密，可自定义前缀和数量。',
            '【导出功能】可将卡密导出为 Excel 或 CSV 格式，便于分发给代理商。',
            '【紧急禁用】发现卡密泄露或异常时，可紧急禁用卡密，禁用后可在管理模式下重新启用。'
        ],
        paged: true,
        currentIndex: 0
    };
};

// ========== 管理模式 ==========
const enterManageMode = () => {
    isManageMode.value = true;
    selectedCardIds.value.clear();
    selectedCount.value = 0;
};

const exitManageMode = () => {
    isManageMode.value = false;
    selectedCardIds.value.clear();
    selectedCount.value = 0;
};

const toggleSelectCard = (cardId: string) => {
    const set = selectedCardIds.value;
    if (set.has(cardId)) {
        set.delete(cardId);
        selectedCount.value--;
    } else {
        set.add(cardId);
        selectedCount.value++;
    }
    // shallowRef 需要重新赋值触发更新
    selectedCardIds.value = set;
};

const isCardSelected = (cardId: string) => selectedCardIds.value.has(cardId);

const selectAll = () => {
    const set = selectedCardIds.value;
    cards.value.forEach(card => set.add(card.id));
    selectedCount.value = set.size;
    selectedCardIds.value = set;
};

const deselectAll = () => {
    selectedCardIds.value.clear();
    selectedCount.value = 0;
    selectedCardIds.value = new Set();
};

// 使用 ref 追踪选中状态，避免 every 循环
const isAllSelected = ref(false);

// 在 loadCards 后更新 isAllSelected
watch([cards, selectedCount], () => {
    if (cards.value.length === 0) {
        isAllSelected.value = false;
    } else {
        isAllSelected.value = cards.value.every(card => selectedCardIds.value.has(card.id));
    }
}, { immediate: true });

// ========== 确认弹窗 ==========
interface ConfirmAction {
    type: 'delete' | 'expired' | 'disabled' | 'enable';
    label: string;
    description: string;
    color: string;
    icon: Component;
}

const confirmDialog = ref<{ open: boolean; action: ConfirmAction | null }>({
    open: false,
    action: null
});

const actionConfigs: Record<string, ConfirmAction> = {
    delete: { type: 'delete', label: '删除', description: '删除后将无法恢复', color: 'text-red-600', icon: Trash2 },
    expired: { type: 'expired', label: '设为过期', description: '卡密将变更为已过期状态，无法再被使用', color: 'text-amber-600', icon: Clock },
    disabled: { type: 'disabled', label: '禁用', description: '卡密将被紧急禁用，无法再被使用', color: 'text-red-600', icon: Ban },
    enable: { type: 'enable', label: '启用', description: '卡密将恢复为未使用状态，可正常使用', color: 'text-green-600', icon: Check }
};

const showConfirm = (actionType: string) => {
    if (selectedCardIds.value.size === 0) {
        toast.warning('请先选择卡密');
        return;
    }
    confirmDialog.value = {
        open: true,
        action: actionConfigs[actionType] ?? null
    };
};

const executeAction = async () => {
    if (!confirmDialog.value.action) return;

    const actionType = confirmDialog.value.action.type;
    confirmDialog.value.open = false;

    const actionMap: Record<string, string> = {
        delete: 'delete',
        expired: 'set_expired',
        disabled: 'disable',
        enable: 'enable'
    };

    const successMap: Record<string, string> = {
        delete: '已删除',
        expired: '已设为过期',
        disabled: '已禁用',
        enable: '已启用'
    };

    isProcessing.value = true;
    const count = selectedCount.value;
    try {
        const cardIds = Array.from(selectedCardIds.value);
        if (isAgent.value) {
            if (actionType === 'delete') {
                await Promise.all(cardIds.map(id => api.delete(`${apiBase.value}/${id}`)));
            } else {
                const statusMap: Record<string, string> = {
                    expired: 'expired',
                    disabled: 'disabled',
                    enable: 'unused'
                };
                await Promise.all(cardIds.map(id => api.put(`${apiBase.value}/${id}/status`, {
                    status: statusMap[actionType]
                })));
            }
        } else {
            await api.post(`${apiBase.value}/batch`, {
                action: actionMap[actionType],
                card_ids: cardIds
            });
        }
        const message = `${successMap[actionType]} ${count} 张卡密`;
        if (actionType === 'delete') {
            toast.deleted(message);
        } else if (actionType === 'disabled') {
            toast.disabled(message);
        } else if (actionType === 'expired') {
            toast.expired(message);
        } else {
            toast.enabled(message);
        }
        selectedCardIds.value.clear();
        selectedCount.value = 0;
        loadCards();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败'));
    } finally {
        isProcessing.value = false;
    }
};

// 导出卡密列表 - 使用后端导出接口，减少前端内存压力
const exportCards = async () => {
    // 代理商暂不支持导出功能
    if (isAgent.value) {
        toast.warning('代理商暂不支持导出功能');
        return;
    }

    try {
        const params: CardListQueryParams = { app_id: appStore.currentAppId };
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (searchQuery.value.trim()) params.batch_no = searchQuery.value.trim();

        // 调用后端导出接口（后端已做流式处理，最多返回 10000 条卡密代码）
        const res = await api.get('/license/cards/export', { params });
        const codes: string[] = res.data.codes || [];

        if (codes.length === 0) {
            toast.warning('没有可导出的卡密');
            return;
        }

        // 分批处理 CSV 生成，避免一次性拼接大字符串
        const batchSize = 1000;
        let csv = '卡密码\n';

        for (let i = 0; i < codes.length; i += batchSize) {
            const batch = codes.slice(i, i + batchSize);
            csv += batch.map(code => `"${code}"`).join('\n');
            if (i + batchSize < codes.length) {
                csv += '\n';
            }
        }

        // 使用 Blob 下载
        const blob = new Blob(['\uFEFF' + csv], { type: 'text/csv;charset=utf-8;' });
        const url = URL.createObjectURL(blob);
        const link = document.createElement('a');
        link.href = url;
        link.download = `卡密列表_${new Date().toISOString().slice(0, 10)}.csv`;
        link.click();
        URL.revokeObjectURL(url);

        toast.success(`已导出 ${codes.length} 条卡密数据`);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '导出失败'));
    }
};
</script>

<template>
    <ModuleDisabledState
        v-if="moduleLoading || moduleDisabled"
        :loading="moduleLoading"
        :disabled="moduleDisabled"
        title="卡密授权模式未启用"
        description="当前应用未开启卡密授权模式。如需使用卡密管理功能，请前往应用配置中启用「卡密」授权方式。"
        @configure="goToAppConfig"
    />

    <!-- 正常内容 -->
    <div v-else class="flex-1 overflow-y-auto p-4 space-y-4 animate-in fade-in duration-300">

        <!-- 页面头部：导出和灯泡 -->
        <Teleport to="#page-header-actions" defer>
            <Button variant="outline" size="sm" class="h-8 text-xs" @click="exportCards" :disabled="cards.length === 0">
                <Download class="w-3.5 h-3.5 mr-1.5" /> 导出
            </Button>
            <Button variant="outline" size="sm" class="h-8 text-xs" @click="refreshCards" :disabled="isRefreshing || !appStore.currentAppId">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
            <Lightbulb @click="showHelp" class="w-4 h-4 text-amber-400/60 hover:text-amber-400 cursor-pointer transition-colors" />
        </Teleport>

        <!-- 非管理模式：底栏显示列表计数 -->
        <Teleport to="#page-footer-actions" defer v-if="!isManageMode">
            <div class="flex items-center gap-3 flex-shrink-0">
                <span class="text-xs text-muted-foreground">
                    {{ statusFilter === 'all' ? '全部' : cardStatusConfig[statusFilter]?.label }} <span class="font-bold text-foreground">{{ total }}</span> 张
                </span>
            </div>
        </Teleport>

        <!-- 管理模式：Teleport 到全局底栏 -->
        <Teleport to="#page-footer-actions" defer v-if="isManageMode">
            <!-- 左侧：列表计数、选择计数、新建、批建和删除 -->
            <div class="flex items-center gap-3 flex-shrink-0">
                <span class="text-xs text-muted-foreground">
                    {{ statusFilter === 'all' ? '全部' : cardStatusConfig[statusFilter]?.label }} <span class="font-bold text-foreground">{{ total }}</span> 张
                </span>
                <span class="text-muted-foreground/30">|</span>
                <span class="text-xs text-muted-foreground">
                    已选 <span class="font-bold text-foreground">{{ selectedCount }}</span> 张
                </span>
                <Button v-if="!isAgent" size="sm" variant="outline" @click="openCreateDialog"
                    class="h-8 text-xs text-primary hover:text-primary hover:bg-primary/10 border-primary/30">
                    <Plus class="w-3.5 h-3.5 mr-1" /> 新建
                </Button>
                <Button v-if="!isAgent" size="sm" variant="outline" @click="generateDialogOpen = true"
                    class="h-8 text-xs text-primary hover:text-primary hover:bg-primary/10 border-primary/30">
                    <Layers class="w-3.5 h-3.5 mr-1" /> 批建
                </Button>
                <Button size="sm" variant="destructive" @click="showConfirm('delete')" :disabled="selectedCount === 0 || isProcessing"
                    class="h-8 text-xs">
                    <Trash2 class="w-3.5 h-3.5 mr-1" /> 删除
                </Button>
            </div>
            <!-- 右侧：操作按钮 -->
            <div class="flex items-center gap-2 ml-auto">
                <Button size="sm" variant="outline" @click="showConfirm('expired')" :disabled="selectedCount === 0 || isProcessing"
                    class="h-8 text-xs text-amber-600 hover:text-amber-700 hover:bg-amber-50 border-amber-200">
                    <Clock class="w-3.5 h-3.5 mr-1" /> 过期
                </Button>
                <Button v-if="statusFilter !== 'disabled'" size="sm" variant="outline" @click="showConfirm('disabled')" :disabled="selectedCount === 0 || isProcessing"
                    class="h-8 text-xs text-red-600 hover:text-red-700 hover:bg-red-50 border-red-200">
                    <Ban class="w-3.5 h-3.5 mr-1" /> 禁用
                </Button>
                <Button v-else size="sm" variant="outline" @click="showConfirm('enable')" :disabled="selectedCount === 0 || isProcessing"
                    class="h-8 text-xs text-green-600 hover:text-green-700 hover:bg-green-50 border-green-200">
                    <Check class="w-3.5 h-3.5 mr-1" /> 启用
                </Button>
                <Button size="sm" @click="exitManageMode"
                    class="h-8 text-xs px-4 font-bold shadow-md bg-primary hover:bg-primary/90">
                    <XCircle class="w-3.5 h-3.5 mr-1" /> 退出
                </Button>
            </div>
        </Teleport>

        <!-- 搜索和筛选 -->
        <ListSearchToolbar
            v-model="searchQuery"
            search-id="card-search"
            search-label="搜索卡密"
            search-placeholder="搜索卡密、类型或使用者..."
            :disabled="!appStore.currentAppId"
        >
            <template #filters>
                <button v-for="opt in statusOptions"
                    :key="opt.v" @click="statusFilter = opt.v"
                    :class="cn('px-3 py-1 text-xs font-medium rounded transition-colors', statusFilter === opt.v ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted')">
                    {{ opt.l }}
                </button>
            </template>
            <template #actions>
                <Button v-if="!isManageMode" variant="outline" size="sm" class="h-8 text-xs" @click="enterManageMode" :disabled="!appStore.currentAppId">
                    <Settings class="w-3.5 h-3.5 mr-1.5" /> 管理
                </Button>
            </template>
        </ListSearchToolbar>

        <!-- 管理模式下的全选操作 -->
        <div v-if="isManageMode && cards.length > 0" class="flex items-center space-x-3 px-1">
            <button @click="isAllSelected ? deselectAll() : selectAll()"
                class="flex items-center space-x-2 text-xs text-muted-foreground hover:text-foreground transition-colors">
                <component :is="isAllSelected ? CheckSquare : Square" class="w-4 h-4" />
                <span>{{ isAllSelected ? '取消全选' : '全选当前页' }}</span>
            </button>
            <span class="text-xs text-muted-foreground">|</span>
            <span class="text-xs text-muted-foreground">点击卡密行进行选择</span>
        </div>

        <!-- 加载状态 -->
        <ListLoadingState v-if="loading" />

        <!-- 无应用时的空状态 -->
        <Card v-else-if="!appStore.currentAppId" class="shadow-none border-muted">
            <CardContent class="p-0">
                <ListEmptyState :icon="AlertTriangle" message="未找到匹配的卡密，请先创建应用" compact />
            </CardContent>
        </Card>

        <ListErrorState
            v-else-if="loadError && cards.length === 0"
            title="卡密列表暂时不可用"
            :message="loadError"
            @retry="loadCards"
        />

        <!-- 卡密列表 -->
        <div v-else class="space-y-4">
            <StaleDataAlert
                v-if="loadError"
                title="当前显示的是上次成功加载的卡密列表"
                :message="loadError"
                @retry="refreshCards"
            />

            <Card class="shadow-none border-muted">
            <CardContent class="p-0">
                <ListEmptyState v-if="cards.length === 0" :icon="CreditCard" message="未找到匹配的卡密" compact />
                <div v-else class="divide-y">
                    <div v-for="card in cards" :key="card.id"
                        @click="isManageMode && toggleSelectCard(card.id)"
                        :class="cn(
                            'p-4 hover:bg-muted/30 hover:scale-[1.002] transition-all duration-200',
                            isManageMode && 'cursor-pointer',
                            isManageMode && isCardSelected(card.id) && 'bg-primary/5 border-l-4 border-l-primary'
                        )">
                        <div class="flex items-center justify-between">
                            <div class="flex items-center space-x-4">
                                <!-- 管理模式下的复选框 -->
                                <div v-if="isManageMode" class="flex items-center justify-center w-6">
                                    <component :is="isCardSelected(card.id) ? CheckSquare : Square"
                                        :class="cn('w-5 h-5 transition-colors', isCardSelected(card.id) ? 'text-primary' : 'text-muted-foreground')" />
                                </div>
                                <div :class="cn('p-2.5 rounded-lg', cardStatusConfig[card.status]?.bg || 'bg-muted')">
                                    <component :is="statusIcons[card.status] || CreditCard" :class="cn('w-5 h-5', cardStatusConfig[card.status]?.color || 'text-muted-foreground')" />
                                </div>
                                <div>
                                    <div class="flex items-center space-x-2">
                                        <code class="font-mono text-sm font-bold">
                                            {{ showCardCode === card.id ? card.code : maskCode(card.code) }}
                                        </code>
                                        <Button variant="ghost" size="icon" :tooltip="showCardCode === card.id ? '隐藏卡密' : '显示卡密'" class="h-6 w-6" @click="showCardCode = showCardCode === card.id ? null : card.id">
                                            <component :is="showCardCode === card.id ? EyeOff : Eye" class="w-3.5 h-3.5" />
                                        </Button>
                                        <Button variant="ghost" size="icon" tooltip="复制卡密" class="h-6 w-6" @click="copyCode(card.code)">
                                            <Copy class="w-3.5 h-3.5" />
                                        </Button>
                                    </div>
                                    <div class="flex items-center space-x-3 mt-1 text-[11px] text-muted-foreground">
                                        <Badge variant="outline" class="h-5 text-[10px]">{{ card.type }}</Badge>
                                        <span class="flex items-center"><Clock class="w-3 h-3 mr-1" /> {{ formatTime(card.time_value, '-') }}</span>
                                        <span v-if="card.points_value > 0" class="flex items-center"><Zap class="w-3 h-3 mr-1" /> {{ card.points_value }} 点</span>
                                    </div>
                                </div>
                            </div>
                            <div class="flex items-center space-x-4">
                                <div class="text-right text-xs">
                                    <Badge :class="cn('text-[10px]', cardStatusConfig[card.status]?.bg, cardStatusConfig[card.status]?.color)">
                                        {{ cardStatusConfig[card.status]?.label || card.status }}
                                    </Badge>
                                    <p v-if="card.used_by_name" class="text-muted-foreground mt-1">
                                        {{ card.used_by_name }} · {{ card.used_at ? formatDateTime(card.used_at) : '-' }}
                                    </p>
                                    <p v-else class="text-muted-foreground mt-1">
                                        有效期至 {{ card.expires_at ? formatDateTime(card.expires_at) : '永久' }}
                                    </p>
                                </div>
                                <Button v-if="card.status === 'unused' && !isManageMode" variant="ghost" size="icon" tooltip="删除卡密" class="h-8 w-8 text-muted-foreground hover:text-destructive" @click="confirmDeleteCard(card)">
                                    <Trash2 class="w-4 h-4" />
                                </Button>
                            </div>
                        </div>
                    </div>
                </div>
            </CardContent>
        </Card>
        </div>

        <!-- 分页 -->
        <div v-if="totalPages > 1" class="flex items-center justify-between text-sm">
            <span class="text-muted-foreground">共 {{ total }} 条记录</span>
            <div class="flex items-center space-x-2">
                <Button variant="outline" size="sm" :disabled="page <= 1" @click="prevPage">
                    <ChevronLeft class="w-4 h-4" />
                </Button>
                <span>{{ page }} / {{ totalPages }}</span>
                <Button variant="outline" size="sm" :disabled="page >= totalPages" @click="nextPage">
                    <ChevronRight class="w-4 h-4" />
                </Button>
            </div>
        </div>
    </div>

    <!-- 生成卡密弹窗 -->
    <Dialog :open="generateDialogOpen" @update:open="v => generateDialogOpen = v">
        <DialogContent class="max-w-[620px]">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <Plus class="w-5 h-5 mr-2 text-primary" /> 批量生成卡密
                </DialogTitle>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <div class="space-y-3">
                        <div class="grid gap-2 sm:grid-cols-2">
                            <div class="space-y-1.5">
                                <Label class="block text-xs font-bold opacity-70 uppercase">卡密类型</Label>
                                <Select v-model="generateForm.type">
                                    <SelectTrigger :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]">
                                        <SelectValue />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="opt in cardTypes" :key="opt.value" :value="opt.value">
                                            {{ opt.label }} ({{ formatTime(opt.time, '-') }}{{ opt.points > 0 ? ` + ${opt.points}点` : '' }})
                                        </SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div class="space-y-1.5">
                                <Label class="block text-xs font-bold opacity-70 uppercase">用途类型</Label>
                                <Select v-model="generateForm.usage_type">
                                    <SelectTrigger :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]">
                                        <SelectValue />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="login">登录卡</SelectItem>
                                        <SelectItem value="recharge">充值卡</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                        </div>
                        <div class="grid gap-2 sm:grid-cols-[132px_minmax(0,1fr)_132px]">
                            <div class="space-y-1.5">
                                <Label class="block text-xs font-bold opacity-70 uppercase">生成数量</Label>
                                <Input type="number" v-model.number="generateForm.count" min="1" max="1000" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <Label class="block text-xs font-bold opacity-70 uppercase">卡密前缀</Label>
                                <Input v-model="generateForm.prefix" :class="['h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <Label class="block text-xs font-bold opacity-70 uppercase">有效期（天）</Label>
                                <Input type="number" v-model.number="generateForm.expires_days" min="1" max="3650" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        批量设置
                    </span>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" @click="generateDialogOpen = false">取消</Button>
                <Button @click="handleGenerate" :disabled="generating">
                    <Loader2 v-if="generating" class="w-4 h-4 mr-2 animate-spin" />
                    生成
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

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
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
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

    <!-- 新建单张卡密弹窗 -->
    <Dialog :open="createDialogOpen" @update:open="v => createDialogOpen = v">
        <DialogContent class="max-w-[620px]">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <Plus class="w-5 h-5 mr-2 text-primary" />
                    新建卡密
                </DialogTitle>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <div class="space-y-3">
                        <div class="space-y-1.5">
                            <Label class="block text-xs font-bold opacity-70 uppercase">卡密码 *</Label>
                            <div class="flex gap-2">
                                <Input v-model="createForm.code" placeholder="请输入卡密码" :class="['h-9 w-full min-w-0 rounded-md font-mono flex-1', dialogInputClass]" />
                                <Button variant="outline" size="sm" class="h-9 px-3" @click="generateCardCode">
                                    <CreditCard class="w-3.5 h-3.5" />
                                </Button>
                            </div>
                            <p class="text-[10px] text-muted-foreground">创建后卡密码将只显示一次，请妥善保存</p>
                        </div>
                        <div class="grid gap-2 sm:grid-cols-2">
                            <div class="space-y-1.5">
                                <Label class="block text-xs font-bold opacity-70 uppercase">卡密类型</Label>
                                <Select v-model="createForm.type">
                                    <SelectTrigger :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]">
                                        <SelectValue />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="opt in cardTypes" :key="opt.value" :value="opt.value">
                                            {{ opt.label }}
                                        </SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div class="space-y-1.5">
                                <Label class="block text-xs font-bold opacity-70 uppercase">用途类型</Label>
                                <Select v-model="createForm.usage_type">
                                    <SelectTrigger :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]">
                                        <SelectValue />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="login">登录卡</SelectItem>
                                        <SelectItem value="recharge">充值卡</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        卡密信息
                    </span>
                </div>

                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <div class="max-w-[180px] space-y-1.5">
                        <Label class="block text-xs font-bold opacity-70 uppercase">有效期（天）</Label>
                        <Input type="number" v-model.number="createForm.expires_days" min="1" max="3650" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                        有效期设置
                    </span>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" @click="createDialogOpen = false">取消</Button>
                <Button @click="handleCreateCard" :disabled="isCreating">
                    <Loader2 v-if="isCreating" class="w-4 h-4 mr-2 animate-spin" />
                    创建
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 创建成功卡密显示弹窗 -->
    <Dialog :open="showCreatedDialog" @update:open="v => { showCreatedDialog = v; if (!v) createdCode = null; }">
        <DialogContent class="max-w-[520px]">
            <DialogHeader>
                <DialogTitle class="flex items-center text-green-600">
                    <CheckCircle2 class="w-5 h-5 mr-2" />
                    卡密创建成功
                </DialogTitle>
            </DialogHeader>
            <div class="space-y-4">
                <div class="rounded-lg border border-green-500/30 bg-green-500/5 p-3">
                    <div class="mb-2 text-xs font-bold uppercase text-green-600 dark:text-green-400">创建结果</div>
                    <p class="text-sm text-muted-foreground">卡密已创建成功，请妥善保存</p>
                </div>
                <div class="rounded-lg border border-amber-200 bg-amber-50 p-4 dark:border-amber-800 dark:bg-amber-950/30 space-y-2">
                    <div class="flex items-center text-amber-600 dark:text-amber-400 text-xs font-bold">
                        <CreditCard class="w-3.5 h-3.5 mr-1.5" />
                        卡密码（仅显示一次）
                    </div>
                    <div class="flex items-center gap-2">
                        <code class="flex-1 font-mono text-lg font-bold text-foreground select-all">{{ createdCode }}</code>
                        <Button variant="outline" size="sm" class="h-8" @click="copy(createdCode || ''); toast.success('卡密已复制')">
                            <Copy class="w-3.5 h-3.5 mr-1" /> 复制
                        </Button>
                    </div>
                </div>
                <p class="text-xs text-muted-foreground/70">
                    关闭此弹窗后将无法再次查看完整卡密码
                </p>
            </div>
            <DialogFooter>
                <Button @click="showCreatedDialog = false; createdCode = null">我已保存，关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 单条卡密删除确认弹窗 -->
    <Dialog :open="singleDeleteDialogOpen" @update:open="v => singleDeleteDialogOpen = v">
        <DialogContent class="max-w-[420px]">
            <DialogHeader>
                <DialogTitle class="flex items-center text-destructive">
                    <Trash2 class="w-5 h-5 mr-2" />
                    确认删除卡密
                </DialogTitle>
                <DialogDescription>删除后卡密将无法恢复，也无法再用于激活或充值。</DialogDescription>
            </DialogHeader>
            <DialogFooter>
                <Button variant="outline" :disabled="deletingCardId !== ''" @click="singleDeleteDialogOpen = false">取消</Button>
                <Button variant="destructive" :disabled="deletingCardId !== ''" @click="deletingCard && deleteCard(deletingCard)">
                    <Loader2 v-if="deletingCardId !== ''" class="w-4 h-4 mr-2 animate-spin" />
                    确认删除
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 批量操作确认弹窗 -->
    <Dialog :open="confirmDialog.open" @update:open="v => confirmDialog.open = v">
        <DialogContent class="max-w-[520px]">
            <DialogHeader>
                <DialogTitle class="flex items-center" :class="confirmDialog.action?.color">
                    <AlertTriangle class="w-5 h-5 mr-2" />
                    确认{{ confirmDialog.action?.label }}
                </DialogTitle>
                <DialogDescription>
                    确定要对 {{ selectedCount }} 张卡密执行{{ confirmDialog.action?.label }}操作
                </DialogDescription>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <p class="text-xs text-muted-foreground/70">
                        {{ confirmDialog.action?.description }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        操作说明
                    </span>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" @click="confirmDialog.open = false">取消</Button>
                <Button
                    :variant="confirmDialog.action?.type === 'delete' ? 'destructive' : 'default'"
                    @click="executeAction"
                    :disabled="isProcessing"
                >
                    <Loader2 v-if="isProcessing" class="w-4 h-4 mr-2 animate-spin" />
                    确认{{ confirmDialog.action?.label }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
