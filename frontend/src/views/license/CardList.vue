<script setup lang="ts">
import { ref, computed, nextTick, onMounted, onUnmounted, watch, shallowRef, type Component } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription, DialogFooter } from '@/components/ui/dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import {
    CreditCard, Plus, Copy, Download, Eye,
    Clock, Zap, Lightbulb, HelpCircle, ChevronLeft, ChevronRight,
    CheckCircle2, XCircle, Timer, Trash2, Loader2, AlertTriangle,
    Square, CheckSquare, Layers, Ban, Check, RefreshCw, Settings, MoreHorizontal
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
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
import { getCardTypeLabel } from '@/utils/displayLabels';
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

const hasAppHeaderActions = typeof document !== 'undefined' && document.getElementById('app-header-actions') !== null;
const hasAppFilterActions = typeof document !== 'undefined' && document.getElementById('app-filter-actions') !== null;
const managementButtonClass = 'h-8 w-full sm:w-20 shrink-0 border-primary/30 bg-primary/5 text-xs text-primary shadow-sm hover:bg-primary/10 hover:text-primary';
const manageActionButtonClass = 'h-8 w-full justify-start text-xs';
const cardDesktopGridClass = 'sm:grid-cols-[minmax(260px,1.45fr)_minmax(150px,0.8fr)_minmax(160px,0.85fr)_minmax(200px,1fr)_40px]';
const cardListRowsRef = ref<HTMLElement | null>(null);
const cardDesktopGridStyle = ref<Record<string, string>>({});
const dialogFieldLabelClass = 'block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100 sm:text-muted-foreground';
const generateDialogOpen = ref(false);
const generating = ref(false);
const generateForm = ref({
    type: 'month',
    usage_type: 'login', // 登录卡或充值卡
    count: 10,
    prefix: 'HEXLM',
    expires_days: 365
});

const syncCardDesktopGrid = () => {
    if (typeof window === 'undefined' || window.innerWidth < 1024 || !cardListRowsRef.value) {
        cardDesktopGridStyle.value = {};
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    const manageButton = document.querySelector<HTMLElement>('[data-testid="card-desktop-manage-button"]');
    if (!searchField || !filters || !manageButton) return;

    const listRect = cardListRowsRef.value.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    const manageRect = manageButton.getBoundingClientRect();
    const controlsShareARow = Math.abs(searchRect.top - filterRect.top) < 2 && Math.abs(filterRect.top - manageRect.top) < 2;
    if (!controlsShareARow || listRect.width === 0) {
        cardDesktopGridStyle.value = {};
        return;
    }

    const statusDivider = (searchRect.right + filterRect.left) / 2 - listRect.left;
    const actionDivider = (filterRect.right + manageRect.left) / 2 - listRect.left;
    const statusWidth = 72;
    const variableWidth = statusDivider - statusWidth;
    if (variableWidth < 380 || actionDivider <= statusDivider || listRect.right <= listRect.left + actionDivider) {
        cardDesktopGridStyle.value = {};
        return;
    }

    const identityWidth = Math.round(variableWidth * (1.45 / 2.25));
    const benefitWidth = variableWidth - identityWidth;
    const lifecycleWidth = actionDivider - statusDivider;
    const actionsWidth = listRect.width - actionDivider;
    cardDesktopGridStyle.value = {
        gridTemplateColumns: `${identityWidth}px ${benefitWidth}px ${statusWidth}px ${lifecycleWidth}px ${actionsWidth}px`
    };
};

// 管理模式
const isManageMode = ref(false);
const selectedCardIds = shallowRef<Set<string>>(new Set());
const selectedCount = ref(0); // 追踪选中数量，避免频繁访问 Set.size
const isProcessing = ref(false);
const expandedCardIds = shallowRef<Set<string>>(new Set());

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

// 卡密详情弹窗
const detailDialogOpen = ref(false);
const detailCard = ref<CardItem | null>(null);
const isDetailEditMode = ref(false);
const isDetailSaving = ref(false);
const detailEditForm = ref({
    code: '',
    type: '',
    usage_type: 'login',
    time_value: 0,
    points_value: 0,
    unbind_quota: 0,
    expires_at: '',
    remark: ''
});

const cardDateValue = (value?: string) => {
    if (!value) return '';
    return value.slice(0, 10);
};

const canEditCard = (card: CardItem | null) => {
    return !isAgent.value && !!card && (card.status === 'unused' || card.status === 'disabled');
};

const syncDetailEditForm = (card: CardItem) => {
    detailEditForm.value = {
        code: card.code,
        type: card.type,
        usage_type: card.usage_type || 'login',
        time_value: card.time_value || 0,
        points_value: card.points_value || 0,
        unbind_quota: card.unbind_quota || 0,
        expires_at: cardDateValue(card.expires_at),
        remark: card.remark || ''
    };
};

const openCardDetail = (card: CardItem) => {
    detailCard.value = card;
    isDetailEditMode.value = false;
    syncDetailEditForm(card);
    detailDialogOpen.value = true;
};

const handleDetailDialogOpenChange = (open: boolean) => {
    detailDialogOpen.value = open;
    if (!open) {
        detailCard.value = null;
        isDetailEditMode.value = false;
    }
};

const enterDetailEditMode = () => {
    if (!detailCard.value || !canEditCard(detailCard.value)) return;
    syncDetailEditForm(detailCard.value);
    isDetailEditMode.value = true;
};

const cancelDetailEdit = () => {
    if (detailCard.value) {
        syncDetailEditForm(detailCard.value);
    }
    isDetailEditMode.value = false;
};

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
    window.addEventListener('resize', syncCardDesktopGrid);
    void nextTick(syncCardDesktopGrid);
});

onUnmounted(() => {
    window.removeEventListener('resize', syncCardDesktopGrid);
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

const usageTypeLabel = (usageType?: string) => {
    if (usageType === 'recharge') return '充值卡';
    if (usageType === 'unbind') return '解绑卡';
    return '登录卡';
};

const cardBenefitLabel = (card: CardItem) => {
    const parts: string[] = [];
    const timeLabel = formatTime(card.time_value, '');
    if (timeLabel) parts.push(timeLabel);
    if (card.points_value > 0) parts.push(`${card.points_value} 点`);
    return parts.length > 0 ? parts.join(' · ') : '-';
};

const mobileCardTypeLabel = (card: CardItem) => {
    if (card.points_value > 0 && card.time_value <= 0) return '点卡';
    return '时卡';
};

const cardTargetLabel = (card: CardItem) => {
    if (card.used_by_name) {
        return `${card.used_by_name} · ${card.used_at ? formatDateTime(card.used_at) : '-'}`;
    }
    return `有效期至 ${card.expires_at ? formatDateTime(card.expires_at) : '永久'}`;
};

const saveDetailEdit = async () => {
    if (!detailCard.value || isDetailSaving.value) return;
    if (!detailEditForm.value.code.trim()) {
        toast.warning('请输入卡密码');
        return;
    }

    const payload = {
        code: detailEditForm.value.code.trim(),
        type: detailEditForm.value.type.trim(),
        usage_type: detailEditForm.value.usage_type,
        time_value: detailEditForm.value.time_value,
        points_value: detailEditForm.value.points_value,
        unbind_quota: detailEditForm.value.unbind_quota,
        expires_at: detailEditForm.value.expires_at,
        remark: detailEditForm.value.remark.trim()
    };

    isDetailSaving.value = true;
    try {
        const res = await api.put(`${apiBase.value}/${detailCard.value.id}`, payload);
        const updatedCard = res.data?.card || { ...detailCard.value, ...payload };
        detailCard.value = updatedCard;
        syncDetailEditForm(updatedCard);
        const idx = cards.value.findIndex(card => card.id === updatedCard.id);
        if (idx !== -1) {
            cards.value[idx] = updatedCard;
        }
        isDetailEditMode.value = false;
        toast.success('卡密信息已更新');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败'));
    } finally {
        isDetailSaving.value = false;
    }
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

const updateSingleCardStatus = async (card: CardItem) => {
    const nextAction = card.status === 'disabled' ? 'enable' : 'disable';
    const nextLabel = card.status === 'disabled' ? '已启用' : '已禁用';
    try {
        if (isAgent.value) {
            await api.put(`${apiBase.value}/${card.id}/status`, {
                status: card.status === 'disabled' ? 'unused' : 'disabled'
            });
        } else {
            await api.post(`${apiBase.value}/batch`, {
                action: nextAction,
                card_ids: [card.id]
            });
        }
        if (nextAction === 'enable') {
            toast.enabled(`${nextLabel} 1 张卡密`);
        } else {
            toast.disabled(`${nextLabel} 1 张卡密`);
        }
        loadCards();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败'));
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
    selectedCardIds.value = new Set();
    selectedCount.value = 0;
};

const exitManageMode = () => {
    isManageMode.value = false;
    selectedCardIds.value = new Set();
    selectedCount.value = 0;
};

const toggleManageMode = () => {
    if (isManageMode.value) {
        exitManageMode();
        return;
    }
    enterManageMode();
};

const toggleSelectCard = (cardId: string) => {
    const next = new Set(selectedCardIds.value);
    if (next.has(cardId)) {
        next.delete(cardId);
    } else {
        next.add(cardId);
    }
    selectedCardIds.value = next;
    selectedCount.value = next.size;
};

const isCardSelected = (cardId: string) => selectedCardIds.value.has(cardId);

const isMobileViewport = () => typeof window !== 'undefined'
    && typeof window.matchMedia === 'function'
    && window.matchMedia('(max-width: 639px)').matches;

const isCardMobileSummaryExpanded = (cardId: string) => expandedCardIds.value.has(cardId);

const toggleCardMobileSummary = (cardId: string) => {
    if (!isMobileViewport()) return;
    expandedCardIds.value = expandedCardIds.value.has(cardId) ? new Set() : new Set([cardId]);
};

const handleCardRowClick = (card: CardItem) => {
    if (isManageMode.value) {
        toggleSelectCard(card.id);
        return;
    }
    toggleCardMobileSummary(card.id);
};

const selectAll = () => {
    const next = new Set(selectedCardIds.value);
    cards.value.forEach(card => next.add(card.id));
    selectedCardIds.value = next;
    selectedCount.value = next.size;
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

watch(cards, () => {
    void nextTick(syncCardDesktopGrid);
}, { flush: 'post' });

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
        selectedCardIds.value = new Set();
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
    <div v-else data-testid="license-card-page" class="flex-1 overflow-y-auto p-3 md:p-4 space-y-3 md:space-y-4 animate-in fade-in duration-300">

        <!-- 页面头部：导出和刷新 -->
        <Teleport to="#page-header-actions" defer>
            <Button variant="outline" size="sm" class="hidden h-8 text-xs sm:inline-flex" @click="exportCards" :disabled="cards.length === 0">
                <Download class="w-3.5 h-3.5 mr-1.5" /> 导出
            </Button>
            <Button variant="outline" size="sm" class="hidden h-8 text-xs sm:inline-flex" @click="refreshCards" :disabled="isRefreshing || !appStore.currentAppId">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </Teleport>

        <Teleport v-if="hasAppFilterActions" to="#app-filter-actions" defer>
            <Button
                data-testid="card-mobile-export-button"
                variant="outline"
                size="icon"
                class="h-8 w-8 !flex-none sm:hidden"
                aria-label="导出卡密"
                :disabled="cards.length === 0"
                @click="exportCards"
            >
                <Download class="w-3.5 h-3.5" />
            </Button>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton
                label="卡密管理说明"
                variant="ghost"
                size="icon"
                class="h-9 w-9 text-amber-400/70 hover:text-amber-400"
                @click="showHelp"
            >
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">卡密管理说明</span>
            </TooltipButton>
        </Teleport>

        <Teleport to="#page-footer-actions" defer>
            <Transition name="manage-footer-fade" mode="out-in">
                <div v-if="!isManageMode" key="card-normal-footer" class="flex items-center gap-3 flex-shrink-0">
                    <span class="text-xs text-muted-foreground">
                        {{ statusFilter === 'all' ? '全部' : cardStatusConfig[statusFilter]?.label }} <span class="font-bold text-foreground">{{ total }}</span> 张
                    </span>
                </div>
                <div v-else key="card-manage-footer" data-testid="card-manage-footer" class="flex w-full min-w-0 flex-shrink-0 items-center justify-between gap-3 sm:w-auto sm:justify-start">
                    <span class="text-xs text-muted-foreground">
                        {{ statusFilter === 'all' ? '全部' : cardStatusConfig[statusFilter]?.label }} <span class="font-bold text-foreground">{{ total }}</span> 张
                    </span>
                    <span class="text-muted-foreground/30">|</span>
                    <span class="text-xs text-muted-foreground">
                        已选 <span class="font-bold text-foreground">{{ selectedCount }}</span> 张
                    </span>
                </div>
            </Transition>
        </Teleport>

        <Teleport to="body">
            <Transition name="manage-rail-slide" appear>
                <div
                    v-if="isManageMode"
                    class="manage-rail-transition-host manage-rail-slide fixed bottom-20 right-0 z-40 sm:hidden"
                    data-testid="card-manage-action-rail-transition"
                >
                    <div
                        class="manage-action-rail--peek flex w-24 flex-col gap-1.5"
                        data-testid="card-manage-action-rail"
                    >
                        <template v-if="!isAgent">
                            <div class="manage-action-button-shell--peek">
                                <Button
                                    size="sm"
                                    variant="outline"
                                    :class="cn(manageActionButtonClass, 'text-primary hover:text-primary hover:bg-primary/10 border-primary/30')"
                                    @click="openCreateDialog"
                                >
                                    <Plus class="w-3.5 h-3.5 mr-1 shrink-0" />
                                    <span class="manage-action-button-label">新建</span>
                                </Button>
                            </div>
                            <div class="manage-action-button-shell--peek">
                                <Button
                                    size="sm"
                                    variant="outline"
                                    :class="cn(manageActionButtonClass, 'text-primary hover:text-primary hover:bg-primary/10 border-primary/30')"
                                    @click="generateDialogOpen = true"
                                >
                                    <Layers class="w-3.5 h-3.5 mr-1 shrink-0" />
                                    <span class="manage-action-button-label">批建</span>
                                </Button>
                            </div>

                            <div class="my-1 h-px bg-border/70" data-testid="card-manage-action-separator" />
                        </template>

                        <div class="manage-action-button-shell--peek">
                            <Button
                                size="sm"
                                variant="outline"
                                :class="cn(manageActionButtonClass, 'text-amber-600 hover:text-amber-700 hover:bg-amber-50 border-amber-200')"
                                :disabled="selectedCount === 0 || isProcessing"
                                @click="showConfirm('expired')"
                            >
                                <Clock class="w-3.5 h-3.5 mr-1 shrink-0" />
                                <span class="manage-action-button-label">过期</span>
                            </Button>
                        </div>
                        <div v-if="statusFilter !== 'disabled'" class="manage-action-button-shell--peek">
                            <Button
                                size="sm"
                                variant="outline"
                                :class="cn(manageActionButtonClass, 'text-red-600 hover:text-red-700 hover:bg-red-50 border-red-200')"
                                :disabled="selectedCount === 0 || isProcessing"
                                @click="showConfirm('disabled')"
                            >
                                <Ban class="w-3.5 h-3.5 mr-1 shrink-0" />
                                <span class="manage-action-button-label">禁用</span>
                            </Button>
                        </div>
                        <div v-else class="manage-action-button-shell--peek">
                            <Button
                                size="sm"
                                variant="outline"
                                :class="cn(manageActionButtonClass, 'text-green-600 hover:text-green-700 hover:bg-green-50 border-green-200')"
                                :disabled="selectedCount === 0 || isProcessing"
                                @click="showConfirm('enable')"
                            >
                                <Check class="w-3.5 h-3.5 mr-1 shrink-0" />
                                <span class="manage-action-button-label">启用</span>
                            </Button>
                        </div>
                        <div class="manage-action-button-shell--peek">
                            <Button
                                size="sm"
                                variant="destructive"
                                :class="manageActionButtonClass"
                                :disabled="selectedCount === 0 || isProcessing"
                                @click="showConfirm('delete')"
                            >
                                <Trash2 class="w-3.5 h-3.5 mr-1 shrink-0" />
                                <span class="manage-action-button-label">删除</span>
                            </Button>
                        </div>
                    </div>
                </div>
            </Transition>
        </Teleport>

        <!-- 搜索和筛选 -->
        <ListSearchToolbar
            v-model="searchQuery"
            search-id="card-search"
            search-label="搜索卡密"
            search-placeholder="搜索卡密、类型或使用者..."
            :disabled="!appStore.currentAppId"
            filter-variant="chips"
            mobile-inline-controls
        >
            <template #filters>
                <Select :model-value="statusFilter" @update:model-value="value => statusFilter = value as CardStatusFilter">
                    <SelectTrigger
                        data-testid="card-status-filter-select"
                        class="h-9 w-24 shrink-0 border-muted/70 bg-muted/30 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-label="筛选卡密状态"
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
                    :key="opt.v" :data-testid="`card-status-filter-chip-${opt.v}`" @click="statusFilter = opt.v"
                    :class="cn('hidden shrink-0 rounded px-3 py-1 text-xs font-medium transition-colors sm:inline-flex sm:items-center', statusFilter === opt.v ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted')">
                    {{ opt.l }}
                </button>
                <Button
                    data-testid="card-mobile-manage-button"
                    variant="outline"
                    size="icon"
                    class="h-9 w-9 shrink-0 border-primary/30 bg-primary/5 text-primary shadow-sm hover:bg-primary/10 hover:text-primary sm:hidden"
                    :aria-label="isManageMode ? '退出管理模式' : '进入管理模式'"
                    :disabled="!appStore.currentAppId"
                    @click="toggleManageMode"
                >
                    <XCircle v-if="isManageMode" class="w-3.5 h-3.5" />
                    <Settings v-else class="w-3.5 h-3.5" />
                </Button>
            </template>
            <template #actions>
                <Button
                    data-testid="card-desktop-manage-button"
                    variant="outline"
                    size="sm"
                    :class="cn(managementButtonClass, 'hidden sm:inline-flex')"
                    :disabled="!appStore.currentAppId"
                    @click="toggleManageMode"
                >
                    <XCircle v-if="isManageMode" class="w-3.5 h-3.5 mr-1.5" />
                    <Settings v-else class="w-3.5 h-3.5 mr-1.5" />
                    {{ isManageMode ? '退出' : '管理' }}
                </Button>
            </template>
        </ListSearchToolbar>

        <Transition name="list-manage-fade">
            <div
                v-if="isManageMode"
                data-testid="card-desktop-manage-actions"
                class="hidden items-center gap-2 border-y border-border/60 py-2 sm:flex"
            >
                <button @click="isAllSelected ? deselectAll() : selectAll()" class="flex items-center gap-2 px-1 text-xs text-muted-foreground hover:text-foreground transition-colors">
                    <component :is="isAllSelected ? CheckSquare : Square" class="h-4 w-4" />
                    <span>{{ isAllSelected ? '取消全选' : '全选当前页' }}</span>
                </button>
                <span class="text-xs text-muted-foreground/40">|</span>
                <span class="text-xs text-muted-foreground">已选 <span class="font-medium text-foreground tabular-nums">{{ selectedCount }}</span> 张</span>
                <div class="ml-auto flex items-center gap-1">
                    <template v-if="!isAgent">
                        <Button size="sm" variant="outline" class="h-8 px-2.5 text-xs" @click="openCreateDialog"><Plus class="mr-1 h-3.5 w-3.5" />新建</Button>
                        <Button size="sm" variant="outline" class="h-8 px-2.5 text-xs" @click="generateDialogOpen = true"><Layers class="mr-1 h-3.5 w-3.5" />批建</Button>
                        <span class="mx-1 h-5 w-px bg-border/70" />
                    </template>
                    <Button size="sm" variant="outline" class="h-8 px-2.5 text-xs" :disabled="selectedCount === 0 || isProcessing" @click="showConfirm('expired')"><Clock class="mr-1 h-3.5 w-3.5" />过期</Button>
                    <Button v-if="statusFilter !== 'disabled'" size="sm" variant="outline" class="h-8 px-2.5 text-xs" :disabled="selectedCount === 0 || isProcessing" @click="showConfirm('disabled')"><Ban class="mr-1 h-3.5 w-3.5" />禁用</Button>
                    <Button v-else size="sm" variant="outline" class="h-8 px-2.5 text-xs" :disabled="selectedCount === 0 || isProcessing" @click="showConfirm('enable')"><Check class="mr-1 h-3.5 w-3.5" />启用</Button>
                    <Button size="sm" variant="destructive" class="h-8 px-2.5 text-xs" :disabled="selectedCount === 0 || isProcessing" @click="showConfirm('delete')"><Trash2 class="mr-1 h-3.5 w-3.5" />删除</Button>
                </div>
            </div>
        </Transition>

        <!-- 管理模式下的全选操作 -->
        <Transition name="list-manage-fade">
            <div
                v-if="isManageMode && cards.length > 0"
                class="list-manage-hint-transition list-manage-fade flex items-center space-x-3 px-1 sm:hidden"
                data-testid="card-manage-selection-hint-transition"
            >
                <button @click="isAllSelected ? deselectAll() : selectAll()"
                    class="flex items-center space-x-2 text-xs text-muted-foreground hover:text-foreground transition-colors">
                    <component :is="isAllSelected ? CheckSquare : Square" class="w-4 h-4" />
                    <span>{{ isAllSelected ? '取消全选' : '全选当前页' }}</span>
                </button>
                <span class="text-xs text-muted-foreground">|</span>
                <span class="text-xs text-muted-foreground">点击卡密行进行选择</span>
            </div>
        </Transition>

        <!-- 加载状态 -->
        <ListLoadingState v-if="loading" />

        <!-- 无应用时的空状态 -->
        <ListEmptyState v-else-if="!appStore.currentAppId" :icon="AlertTriangle" message="未找到匹配的卡密，请先创建应用" compact />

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
                <div v-else ref="cardListRowsRef" data-testid="card-list-rows" class="divide-y">
                    <div v-for="card in cards" :key="card.id"
                        data-testid="license-card-row"
                        @click="handleCardRowClick(card)"
                        :aria-expanded="isCardMobileSummaryExpanded(card.id)"
                        :class="cn(
                            'px-3 py-2.5 hover:bg-muted/30 transition-colors sm:px-0 sm:py-0',
                            isManageMode && 'cursor-pointer',
                            !isManageMode && 'max-sm:cursor-pointer',
                            isManageMode && isCardSelected(card.id) && 'bg-primary/5 border-l-4 border-l-primary'
                        )">
                        <div data-testid="card-row-grid" :style="cardDesktopGridStyle" :class="cn('grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-3 text-sm sm:divide-x sm:divide-border/60 sm:gap-0 max-sm:items-start max-sm:gap-y-2', cardDesktopGridClass)">
                            <div data-testid="card-desktop-identity" class="hidden min-w-0 items-center gap-2 p-3 sm:flex sm:py-[5px]">
                                <span v-if="isManageMode" class="flex h-6 w-5 shrink-0 items-center justify-center"><component :is="isCardSelected(card.id) ? CheckSquare : Square" :class="cn('h-5 w-5', isCardSelected(card.id) ? 'text-primary' : 'text-muted-foreground')" /></span>
                                <div :class="cn('flex h-8 w-8 shrink-0 items-center justify-center rounded-md', cardStatusConfig[card.status]?.bg || 'bg-muted')">
                                    <component :is="statusIcons[card.status] || CreditCard" :class="cn('w-4 h-4', cardStatusConfig[card.status]?.color || 'text-muted-foreground')" />
                                </div>
                                <div class="min-w-0"><code class="block truncate font-mono text-sm font-semibold">{{ card.code }}</code><p class="mt-0.5 truncate text-xs text-muted-foreground">{{ usageTypeLabel(card.usage_type) }}</p></div>
                            </div>
                            <div data-testid="card-desktop-benefit" class="hidden min-w-0 space-y-1 p-3 sm:flex sm:items-center sm:justify-between sm:space-y-0 sm:py-[5px]"><Badge variant="outline" class="h-5 text-[10px]">{{ mobileCardTypeLabel(card) }}</Badge><p class="shrink-0 truncate text-xs text-primary sm:leading-[14px] sm:text-foreground">{{ cardBenefitLabel(card) }}</p></div>
                            <div data-testid="card-desktop-status" class="hidden min-w-0 space-y-1 p-3 sm:flex sm:items-center sm:justify-center sm:space-y-0 sm:px-2 sm:py-[5px]"><Badge :class="cn('h-5 text-[10px]', cardStatusConfig[card.status]?.bg, cardStatusConfig[card.status]?.color)">{{ cardStatusConfig[card.status]?.label || card.status }}</Badge></div>
                            <div data-testid="card-desktop-lifecycle" class="hidden min-w-0 space-y-1 p-3 sm:block sm:space-y-0.5 sm:py-[5px]"><p class="truncate text-xs text-muted-foreground sm:leading-[14px]">{{ card.used_by_name ? `使用者 ${card.used_by_name}` : '未使用' }}</p><p class="truncate text-xs text-muted-foreground sm:leading-[14px]">{{ card.expires_at ? `有效期至 ${formatDateTime(card.expires_at)}` : '无到期时间' }}</p></div>

                            <div data-testid="card-code-cell" class="flex min-w-0 items-center gap-2 max-sm:col-span-2 sm:hidden">
                                <Transition name="list-row-select-fade">
                                    <div
                                        v-if="isManageMode"
                                        class="list-row-select-transition list-row-select-fade flex h-8 w-6 items-center justify-center"
                                        :data-testid="`card-row-select-transition-${card.id}`"
                                    >
                                        <span
                                            :key="isCardSelected(card.id) ? 'selected' : 'unselected'"
                                            :data-testid="`card-selection-icon-${card.id}`"
                                            class="card-selection-icon-transition card-selection-icon-fade card-selection-icon-pop flex h-5 w-5 items-center justify-center"
                                        >
                                            <component
                                                :is="isCardSelected(card.id) ? CheckSquare : Square"
                                                :class="cn('h-5 w-5', isCardSelected(card.id) ? 'text-primary' : 'text-muted-foreground')"
                                            />
                                        </span>
                                    </div>
                                </Transition>
                                <div :class="cn('flex h-8 w-8 shrink-0 items-center justify-center rounded-md', cardStatusConfig[card.status]?.bg || 'bg-muted')">
                                    <component :is="statusIcons[card.status] || CreditCard" :class="cn('w-4 h-4', cardStatusConfig[card.status]?.color || 'text-muted-foreground')" />
                                </div>
                                <div class="min-w-0">
                                    <code class="block truncate font-mono text-sm font-semibold">
                                        {{ card.code }}
                                    </code>
                                </div>
                            </div>

                            <div data-testid="card-type-cell" class="sm:hidden max-sm:col-span-2 max-sm:row-start-2 max-sm:flex max-sm:min-w-0 max-sm:items-center max-sm:gap-2">
                                <Badge variant="outline" class="h-5 text-[10px]">
                                    <span data-testid="card-mobile-type-label">{{ mobileCardTypeLabel(card) }}</span>
                                </Badge>
                                <span data-testid="card-mobile-benefit-cell" class="hidden min-w-0 truncate text-xs font-medium text-primary max-sm:inline-flex">
                                    {{ cardBenefitLabel(card) }}
                                </span>
                            </div>

                            <div data-testid="card-usage-cell" class="text-xs text-muted-foreground sm:hidden">
                                {{ usageTypeLabel(card.usage_type) }}
                            </div>

                            <div data-testid="card-status-cell" class="sm:hidden max-sm:col-start-3 max-sm:row-start-2 max-sm:justify-self-end">
                                <Badge :class="cn('h-5 text-[10px]', cardStatusConfig[card.status]?.bg, cardStatusConfig[card.status]?.color)">
                                    {{ cardStatusConfig[card.status]?.label || card.status }}
                                </Badge>
                            </div>

                            <div data-testid="card-time-cell" class="flex items-center text-blue-600 sm:hidden">
                                <Clock class="mr-1 h-3.5 w-3.5 shrink-0" />
                                <span class="truncate">{{ formatTime(card.time_value, '-') }}</span>
                            </div>

                            <div data-testid="card-points-cell" class="flex items-center text-green-600 sm:hidden">
                                <Zap class="mr-1 h-3.5 w-3.5 shrink-0" />
                                <span class="truncate">{{ card.points_value > 0 ? `${card.points_value} 点` : '-' }}</span>
                            </div>

                            <div data-testid="card-target-cell" class="truncate text-xs text-muted-foreground sm:hidden">
                                {{ cardTargetLabel(card) }}
                            </div>

                            <div data-testid="card-actions-cell" class="flex justify-end sm:w-full sm:justify-self-stretch sm:p-3 sm:py-[5px] max-sm:col-start-3 max-sm:row-start-1" @click.stop>
                                <Transition name="list-row-actions-fade" mode="out-in">
                                    <div
                                        v-if="isManageMode"
                                        key="manage-actions-placeholder"
                                        class="list-row-actions-transition list-row-actions-fade h-8 w-8"
                                        :data-testid="`card-row-actions-transition-${card.id}`"
                                        aria-hidden="true"
                                    />
                                    <div
                                        v-else
                                        key="row-actions-menu"
                                        class="list-row-actions-transition list-row-actions-fade"
                                        :data-testid="`card-row-actions-transition-${card.id}`"
                                    >
                                        <DropdownMenu>
                                            <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8">
                                                <MoreHorizontal class="w-4 h-4" />
                                            </TooltipDropdownMenuTriggerButton>
                                            <DropdownMenuContent align="end">
                                                <DropdownMenuItem @click="openCardDetail(card)">
                                                    <Eye class="w-4 h-4 mr-2" /> 查看详情
                                                </DropdownMenuItem>
                                                <DropdownMenuItem @click="updateSingleCardStatus(card)" :class="card.status === 'disabled' ? 'text-green-600' : 'text-destructive'">
                                                    <Ban class="w-4 h-4 mr-2" /> {{ card.status === 'disabled' ? '启用卡密' : '禁用卡密' }}
                                                </DropdownMenuItem>
                                                <DropdownMenuItem v-if="card.status === 'unused'" class="text-destructive" @click="confirmDeleteCard(card)">
                                                    <Trash2 class="w-4 h-4 mr-2" /> 删除卡密
                                                </DropdownMenuItem>
                                            </DropdownMenuContent>
                                        </DropdownMenu>
                                    </div>
                                </Transition>
                            </div>

                            <Transition name="list-row-mobile-summary">
                                <div v-if="isCardMobileSummaryExpanded(card.id)" data-testid="card-mobile-summary-panel" class="hidden border-t border-border/50 pt-2 max-sm:col-span-3 max-sm:block">
                                    <div class="grid grid-cols-2 gap-x-4 gap-y-1.5 text-xs">
                                        <div data-testid="card-mobile-summary-usage" class="flex min-w-0 items-center justify-between gap-2">
                                            <span class="shrink-0 text-muted-foreground">用途</span>
                                            <span class="truncate">{{ usageTypeLabel(card.usage_type) }}</span>
                                        </div>
                                        <div v-if="card.points_value > 0 && card.time_value <= 0" data-testid="card-mobile-summary-benefit" class="flex min-w-0 items-center justify-between gap-2">
                                            <span class="shrink-0 text-muted-foreground">点数</span>
                                            <span class="flex min-w-0 items-center text-green-600">
                                                <Zap class="mr-1 h-3.5 w-3.5 shrink-0" />
                                                <span class="truncate">{{ card.points_value }} 点</span>
                                            </span>
                                        </div>
                                        <div v-else data-testid="card-mobile-summary-benefit" class="flex min-w-0 items-center justify-between gap-2">
                                            <span class="shrink-0 text-muted-foreground">时长</span>
                                            <span class="flex min-w-0 items-center text-blue-600">
                                                <Clock class="mr-1 h-3.5 w-3.5 shrink-0" />
                                                <span class="truncate">{{ formatTime(card.time_value, '-') }}</span>
                                            </span>
                                        </div>
                                        <div data-testid="card-mobile-summary-target" class="col-span-2 min-w-0 truncate text-muted-foreground">
                                            {{ cardTargetLabel(card) }}
                                        </div>
                                    </div>
                                </div>
                            </Transition>
                        </div>
                    </div>
                </div>
            </CardContent>
        </Card>
        </div>

        <!-- 分页 -->
        <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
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
        <DialogContent data-testid="card-batch-generate-dialog" class="max-w-[620px] sm:max-w-[680px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <Plus class="w-5 h-5 mr-2 text-primary" /> 批量生成卡密
                </DialogTitle>
                <DialogDescription class="hidden sm:block">按统一规则一次性生成多张卡密。</DialogDescription>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 sm:space-y-5">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">批量设置</p>
                    <div class="space-y-3">
                        <div class="grid gap-2 sm:grid-cols-2">
                            <div class="space-y-1.5">
                                <Label :class="dialogFieldLabelClass">卡密类型</Label>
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
                                <Label :class="dialogFieldLabelClass">用途类型</Label>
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
                                <Label :class="dialogFieldLabelClass">生成数量</Label>
                                <Input type="number" v-model.number="generateForm.count" min="1" max="1000" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <Label :class="dialogFieldLabelClass">卡密前缀</Label>
                                <Input v-model="generateForm.prefix" :class="['h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <Label :class="dialogFieldLabelClass">有效期（天）</Label>
                                <Input type="number" v-model.number="generateForm.expires_days" min="1" max="3650" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        批量设置
                    </span>
                </div>
            </div>
            <DialogFooter class="sm:border-t sm:pt-4">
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
        <DialogContent data-testid="card-help-dialog" class="max-w-[620px] sm:max-w-[640px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ infoDialog.title }}
                    <span v-if="infoDialog.paged" class="ml-2 text-xs text-muted-foreground font-normal">
                        ({{ infoDialog.currentIndex + 1 }}/{{ infoDialog.content.length }})
                    </span>
                </DialogTitle>
                <DialogDescription class="hidden sm:block">按主题查看卡密类型、状态与管理规则。</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground sm:space-y-5">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">功能说明</p>
                    <p class="min-h-[80px] whitespace-pre-line leading-relaxed">
                        {{ infoDialog.content[infoDialog.currentIndex] }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        功能说明
                    </span>
                </div>
                <div v-if="infoDialog.paged && infoDialog.content.length > 1" class="flex items-center justify-between border-t pt-4 sm:pt-3">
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
        <DialogContent data-testid="card-create-dialog" class="max-w-[620px] sm:max-w-[680px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <Plus class="w-5 h-5 mr-2 text-primary" />
                    新建卡密
                </DialogTitle>
                <DialogDescription class="hidden sm:block">创建单张卡密并配置其权益与有效期。</DialogDescription>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 sm:space-y-5">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">卡密信息</p>
                    <div class="space-y-3">
                        <div class="space-y-1.5">
                            <Label :class="dialogFieldLabelClass">卡密码 *</Label>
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
                                <Label :class="dialogFieldLabelClass">卡密类型</Label>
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
                                <Label :class="dialogFieldLabelClass">用途类型</Label>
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
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        卡密信息
                    </span>
                </div>

                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:border-t sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">有效期设置</p>
                    <div class="max-w-[180px] space-y-1.5">
                        <Label :class="dialogFieldLabelClass">有效期（天）</Label>
                        <Input type="number" v-model.number="createForm.expires_days" min="1" max="3650" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400 sm:hidden">
                        有效期设置
                    </span>
                </div>
            </div>
            <DialogFooter class="sm:border-t sm:pt-4">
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
        <DialogContent data-testid="card-created-result-dialog" class="max-w-[520px] sm:max-w-[560px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center text-green-600 sm:text-foreground">
                    <CheckCircle2 class="w-5 h-5 mr-2" />
                    卡密创建成功
                </DialogTitle>
                <DialogDescription class="hidden sm:block">请在关闭前安全保存本次生成的卡密码。</DialogDescription>
            </DialogHeader>
            <div class="space-y-4">
                <div data-testid="card-created-result-panel" class="rounded-lg border border-green-500/30 bg-green-500/5 p-3 sm:rounded-md sm:border-border/60 sm:bg-muted/20">
                    <div class="mb-2 text-xs font-bold uppercase text-green-600 dark:text-green-400 sm:font-medium sm:normal-case sm:text-foreground sm:dark:text-foreground">创建结果</div>
                    <p class="text-sm text-muted-foreground">卡密已创建成功，请妥善保存</p>
                </div>
                <div class="rounded-lg border border-amber-200 bg-amber-50 p-4 space-y-2 dark:border-amber-800 dark:bg-amber-950/30 sm:rounded-md sm:border-border/60 sm:bg-transparent sm:dark:border-border/60 sm:dark:bg-transparent">
                    <div class="flex items-center text-xs font-bold text-amber-600 dark:text-amber-400 sm:font-medium sm:text-muted-foreground sm:dark:text-muted-foreground">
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
            <DialogFooter class="sm:border-t sm:pt-4">
                <Button @click="showCreatedDialog = false; createdCode = null">我已保存，关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 卡密详情弹窗 -->
    <Dialog :open="detailDialogOpen" @update:open="handleDetailDialogOpenChange">
        <DialogContent data-testid="card-detail-content" class="max-w-[520px] sm:max-w-[640px] sm:px-5 sm:py-5 max-sm:grid-rows-[auto_minmax(0,1fr)_auto] max-sm:gap-3 max-sm:overflow-hidden max-sm:p-3">
            <DialogHeader class="max-sm:-mb-1 sm:border-b sm:pb-3">
                <DialogTitle class="flex items-center">
                    <CreditCard class="w-5 h-5 mr-2 text-primary" />
                    {{ isDetailEditMode ? '编辑卡密' : '卡密详情' }}
                </DialogTitle>
                <DialogDescription data-testid="card-detail-description" class="max-sm:hidden">{{ isDetailEditMode ? '编辑当前卡密的权益和有效期。' : '查看当前卡密的状态、权益和使用信息。' }}</DialogDescription>
            </DialogHeader>
            <div v-if="detailCard" data-testid="card-detail-scroll-area" class="min-h-0 space-y-3 text-sm max-sm:overflow-y-auto max-sm:pr-1 max-sm:space-y-2 sm:space-y-2.5">
                <Transition name="detail-mode-fade" mode="out-in">
                    <div
                        v-if="!isDetailEditMode"
                        key="card-detail-view"
                        class="detail-mode-transition detail-mode-fade space-y-3 sm:space-y-2.5"
                        data-testid="card-detail-mode-transition"
                    >
                        <div data-testid="card-detail-code-row" class="flex min-w-0 items-baseline justify-between gap-2 rounded-lg border border-border/60 bg-muted/10 p-3 max-sm:p-2.5 sm:flex sm:items-center sm:rounded-none sm:border-x-0 sm:border-t-0 sm:border-b sm:bg-transparent sm:px-0 sm:py-2">
                            <div class="shrink-0 text-xs font-bold uppercase text-muted-foreground">卡密码</div>
                            <code class="min-w-0 truncate text-right font-mono text-base font-semibold text-foreground sm:ml-auto sm:block sm:break-all sm:overflow-visible sm:text-clip sm:text-right sm:whitespace-normal">
                                {{ detailCard.code }}
                            </code>
                        </div>

                        <div data-testid="card-detail-summary-grid" class="grid grid-cols-2 gap-2 max-sm:gap-2 sm:grid-cols-3 sm:gap-0 sm:border-y sm:border-border/60">
                            <div data-testid="card-detail-summary-item" class="flex min-w-0 items-center justify-between gap-2 rounded-md border border-border/60 p-3 max-sm:px-2.5 max-sm:py-2 sm:flex sm:justify-between sm:gap-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-3 sm:py-2">
                                <div class="min-w-0 text-xs text-muted-foreground sm:pr-3">类型</div>
                                <div data-testid="card-detail-type-value" class="shrink-0 text-right font-medium">{{ getCardTypeLabel(detailCard.type) }}</div>
                            </div>
                            <div data-testid="card-detail-summary-item" class="flex min-w-0 items-center justify-between gap-2 rounded-md border border-border/60 p-3 max-sm:px-2.5 max-sm:py-2 sm:flex sm:justify-between sm:gap-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-3 sm:py-2">
                                <div class="min-w-0 text-xs text-muted-foreground sm:pr-3">用途</div>
                                <div class="shrink-0 text-right font-medium">{{ usageTypeLabel(detailCard.usage_type) }}</div>
                            </div>
                            <div data-testid="card-detail-summary-item" class="flex min-w-0 items-center justify-between gap-2 rounded-md border border-border/60 p-3 max-sm:px-2.5 max-sm:py-2 sm:flex sm:justify-between sm:gap-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-3 sm:py-2">
                                <div class="min-w-0 text-xs text-muted-foreground sm:pr-3">状态</div>
                                <Badge :class="cn('h-5 shrink-0 text-[10px]', cardStatusConfig[detailCard.status]?.bg, cardStatusConfig[detailCard.status]?.color)">
                                    {{ cardStatusConfig[detailCard.status]?.label || detailCard.status }}
                                </Badge>
                            </div>
                            <div data-testid="card-detail-summary-item" class="flex min-w-0 items-center justify-between gap-2 rounded-md border border-border/60 p-3 max-sm:px-2.5 max-sm:py-2 sm:flex sm:justify-between sm:gap-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-3 sm:py-2">
                                <div class="min-w-0 text-xs text-muted-foreground sm:pr-3">时长</div>
                                <div class="shrink-0 text-right font-medium">{{ formatTime(detailCard.time_value, '-') }}</div>
                            </div>
                            <div data-testid="card-detail-summary-item" class="flex min-w-0 items-center justify-between gap-2 rounded-md border border-border/60 p-3 max-sm:px-2.5 max-sm:py-2 sm:flex sm:justify-between sm:gap-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-3 sm:py-2">
                                <div class="min-w-0 text-xs text-muted-foreground sm:pr-3">点数</div>
                                <div class="shrink-0 text-right font-medium">{{ detailCard.points_value > 0 ? `${detailCard.points_value} 点` : '-' }}</div>
                            </div>
                            <div data-testid="card-detail-summary-item" class="flex min-w-0 items-center justify-between gap-2 rounded-md border border-border/60 p-3 max-sm:px-2.5 max-sm:py-2 sm:flex sm:justify-between sm:gap-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-3 sm:py-2">
                                <div class="min-w-0 text-xs text-muted-foreground sm:pr-3">解绑配额</div>
                                <div class="shrink-0 text-right font-medium">{{ detailCard.unbind_quota || 0 }} 次</div>
                            </div>
                        </div>

                        <div data-testid="card-detail-target-row" class="flex min-w-0 items-baseline justify-between gap-2 rounded-md border border-border/60 p-3 max-sm:px-2.5 max-sm:py-2 sm:flex sm:items-baseline sm:justify-between sm:rounded-none sm:border-x-0 sm:border-b-0 sm:border-t sm:border-border/60 sm:bg-transparent sm:px-0 sm:pt-2.5 sm:pb-0">
                            <div class="shrink-0 text-xs text-muted-foreground sm:pr-3">{{ detailCard.used_by_name ? '使用信息' : '有效期' }}</div>
                            <div class="min-w-0 truncate text-right font-medium max-sm:mt-0 sm:mt-0 sm:text-right">
                                <template v-if="detailCard.used_by_name">
                                    {{ detailCard.used_by_name }} · {{ detailCard.used_at ? formatDateTime(detailCard.used_at) : '-' }}
                                </template>
                                <template v-else>
                                    {{ detailCard.expires_at ? formatDateTime(detailCard.expires_at) : '永久' }}
                                </template>
                            </div>
                        </div>
                    </div>

                    <div
                        v-else
                        key="card-detail-edit"
                        class="detail-mode-transition detail-mode-fade relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-2.5 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-0"
                        data-testid="card-detail-mode-transition"
                    >
                        <p class="hidden text-xs font-semibold text-muted-foreground sm:block">编辑信息</p>
                        <div data-testid="card-detail-edit-grid" class="grid grid-cols-1 gap-3 sm:grid-cols-3 sm:gap-x-4 sm:gap-y-3">
                            <div class="space-y-1.5 sm:col-span-3">
                                <Label :class="dialogFieldLabelClass">卡密码</Label>
                                <Input v-model="detailEditForm.code" placeholder="请输入卡密码" :class="['h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <Label :class="dialogFieldLabelClass">卡密类型</Label>
                                <Input v-model="detailEditForm.type" placeholder="卡密类型" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <Label :class="dialogFieldLabelClass">用途类型</Label>
                                <Select v-model="detailEditForm.usage_type">
                                    <SelectTrigger :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]">
                                        <SelectValue />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="login">登录卡</SelectItem>
                                        <SelectItem value="recharge">充值卡</SelectItem>
                                        <SelectItem value="unbind">解绑卡</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div class="space-y-1.5">
                                <Label :class="dialogFieldLabelClass">时长（分钟）</Label>
                                <Input type="number" v-model.number="detailEditForm.time_value" min="0" placeholder="0 分钟" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <Label :class="dialogFieldLabelClass">点数</Label>
                                <Input type="number" v-model.number="detailEditForm.points_value" min="0" placeholder="0 点" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <Label :class="dialogFieldLabelClass">解绑配额</Label>
                                <Input type="number" v-model.number="detailEditForm.unbind_quota" min="0" placeholder="0 次" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <Label :class="dialogFieldLabelClass">有效期</Label>
                                <Input type="date" v-model="detailEditForm.expires_at" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5 sm:col-span-3">
                                <Label :class="dialogFieldLabelClass">备注</Label>
                                <Textarea v-model="detailEditForm.remark" rows="3" placeholder="备注" :class="['w-full min-w-0 rounded-md sm:h-[60px]', dialogTextareaClass]" />
                            </div>
                        </div>
                        <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400 sm:hidden">
                            编辑信息
                        </span>
                    </div>
                </Transition>
            </div>
            <DialogFooter data-testid="card-detail-footer" class="shrink-0 sm:border-t sm:pt-3">
                <Transition name="detail-mode-fade" mode="out-in">
                    <div
                        v-if="isDetailEditMode"
                        key="card-detail-edit-footer"
                        class="detail-footer-transition detail-mode-fade flex flex-row-reverse justify-start gap-2 sm:flex-row sm:justify-end"
                        data-testid="card-detail-footer-transition"
                    >
                        <Button variant="outline" :disabled="isDetailSaving" @click="cancelDetailEdit">取消</Button>
                        <Button :disabled="isDetailSaving" @click="saveDetailEdit">
                            <Loader2 v-if="isDetailSaving" class="w-4 h-4 mr-2 animate-spin" />
                            保存
                        </Button>
                    </div>
                    <div
                        v-else
                        key="card-detail-view-footer"
                        class="detail-footer-transition detail-mode-fade flex flex-row justify-start gap-2 sm:justify-end"
                        data-testid="card-detail-footer-transition"
                    >
                        <Button v-if="canEditCard(detailCard)" variant="outline" @click="enterDetailEditMode">编辑</Button>
                        <Button @click="handleDetailDialogOpenChange(false)">关闭</Button>
                    </div>
                </Transition>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 单条卡密删除确认弹窗 -->
    <Dialog :open="singleDeleteDialogOpen" @update:open="v => singleDeleteDialogOpen = v">
        <DialogContent data-testid="card-delete-confirm-dialog" class="max-w-[420px] sm:max-w-[460px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle data-testid="card-delete-confirm-title" class="flex items-center text-destructive sm:text-foreground">
                    <Trash2 class="w-5 h-5 mr-2" />
                    确认删除卡密
                </DialogTitle>
                <DialogDescription class="sm:block">删除后卡密将无法恢复，也无法再用于激活或充值。</DialogDescription>
            </DialogHeader>
            <DialogFooter class="sm:border-t sm:pt-4">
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
        <DialogContent data-testid="card-batch-confirm-dialog" class="max-w-[520px] sm:max-w-[560px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle data-testid="card-batch-confirm-title" class="flex items-center" :class="cn(confirmDialog.action?.color, 'sm:text-foreground')">
                    <AlertTriangle class="w-5 h-5 mr-2" />
                    确认{{ confirmDialog.action?.label }}
                </DialogTitle>
                <DialogDescription>
                    确定要对 {{ selectedCount }} 张卡密执行{{ confirmDialog.action?.label }}操作
                </DialogDescription>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground sm:space-y-5">
                <div data-testid="card-batch-confirm-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-2 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:border-t sm:border-border/60 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-3">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">操作说明</p>
                    <p class="text-xs text-muted-foreground/70">
                        {{ confirmDialog.action?.description }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        操作说明
                    </span>
                </div>
            </div>
            <DialogFooter class="sm:border-t sm:pt-4">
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

<style scoped>
.manage-rail-slide-enter-active,
.manage-rail-slide-leave-active {
    transition: opacity 200ms ease, transform 200ms ease;
}

.manage-rail-slide-enter-from,
.manage-rail-slide-leave-to {
    opacity: 0;
    transform: translateX(14px);
}

.manage-footer-fade-enter-active,
.manage-footer-fade-leave-active {
    transition: opacity 180ms ease, transform 180ms ease;
}

.manage-footer-fade-enter-from,
.manage-footer-fade-leave-to {
    opacity: 0;
    transform: translateY(4px);
}

.list-manage-fade-enter-active,
.list-manage-fade-leave-active {
    transition: opacity 180ms ease, transform 180ms ease;
}

.list-manage-fade-enter-from,
.list-manage-fade-leave-to {
    opacity: 0;
    transform: translateY(-4px);
}

.list-row-select-fade-enter-active,
.list-row-select-fade-leave-active,
.list-row-actions-fade-enter-active,
.list-row-actions-fade-leave-active,
.list-row-mobile-summary-enter-active,
.list-row-mobile-summary-leave-active {
    transition: opacity 160ms ease, transform 160ms ease;
}

.list-row-select-fade-enter-from,
.list-row-select-fade-leave-to {
    opacity: 0;
    transform: translateX(-6px);
}

.card-selection-icon-pop {
    animation: card-selection-icon-pop 220ms cubic-bezier(0.2, 0.9, 0.25, 1.15);
    transform-origin: center;
}

@keyframes card-selection-icon-pop {
    0% {
        opacity: 0;
        transform: scale(0.55);
    }

    65% {
        opacity: 1;
        transform: scale(1.16);
    }

    100% {
        opacity: 1;
        transform: scale(1);
    }
}

.list-row-actions-fade-enter-from,
.list-row-actions-fade-leave-to {
    opacity: 0;
    transform: translateX(6px);
}

.list-row-mobile-summary-enter-from,
.list-row-mobile-summary-leave-to {
    opacity: 0;
    transform: translateY(-4px);
}

.detail-mode-fade-enter-active,
.detail-mode-fade-leave-active {
    transition: opacity 180ms ease, transform 180ms ease;
}

.detail-mode-fade-enter-from,
.detail-mode-fade-leave-to {
    opacity: 0;
    transform: translateY(4px);
}
</style>
