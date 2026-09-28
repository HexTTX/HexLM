/******************************************************************************
 *  File: frontend/src/views/market/ProductList.vue
 *  Description: Vue component 时长卡 for 时长卡, with script setup and template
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
import { ref, computed, nextTick, onMounted, onUnmounted, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import ConfirmDeleteDialog from '@/components/ConfirmDeleteDialog.vue';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import {
    Package, Plus, Edit, Trash2, Eye, EyeOff,
    Clock, Zap, ShoppingCart, Lightbulb, HelpCircle,
    ArrowDown, ArrowUp, CheckSquare, ChevronDown, ChevronLeft, ChevronRight,
    MoreHorizontal, Loader2, RefreshCw, Settings, Square, XCircle
} from 'lucide-vue-next';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { useAppStore } from '@/stores/app';
import { useListViewport } from '@/composables/useListViewport';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import {
    COMPACT_DESKTOP_VIEWPORT_QUERY,
    DESKTOP_PORTRAIT_VIEWPORT_QUERY,
    useAdminViewport,
    WIDE_DESKTOP_VIEWPORT_QUERY,
} from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useUserStore } from '@/stores/user';
import { formatTime } from '@/utils/formatters';
import type { Product, ProductCardUsageType, ProductType } from '@/types';
import { productTypeConfig, productStatusConfig } from '@/types';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import { useModuleGate } from '@/composables/useModuleGate';
import api from '@/lib/axios';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';

const toast = useToast();
const appStore = useAppStore();
const { isDesktopListViewport } = useListViewport();
const { isCompactDesktopViewport, isWideDesktopViewport, isDesktopPortraitViewport } = useAdminViewport();
const productListScrollbarAlignment = useScrollbarContentAlignment();
const userStore = useUserStore();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

// 判断是否为代理商
const isAgent = computed(() => userStore.user?.role === 'agent');

// API 基础路径：管理员用 /market，代理商用 /agent
const apiBase = computed(() => isAgent.value ? '/agent' : '/market');

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.market_enabled,
    configTab: 'trial',
    skipForAgent: true
});

// 数据状态
const products = ref<Product[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
const productDesktopGridContainerRef = ref<HTMLElement | null>(null);
const productDesktopGridStyle = ref<Record<string, string>>({});
let productDesktopGridFrame: number | null = null;
let productDesktopGridObserver: ResizeObserver | null = null;
let productDesktopGridObservedTargets: HTMLElement[] = [];


type ProductStatusFilter = 'all' | Product['status'];
type QueryParamValue = string | number | boolean | null | undefined;
type QueryParams = Record<string, QueryParamValue>;

const searchQuery = ref('');
const statusFilter = ref<ProductStatusFilter>('all');
const statusOptions: Array<{ value: ProductStatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'active', label: '在售' },
    { value: 'inactive', label: '下架' },
    { value: 'soldout', label: '售罄' },
];
const editDialogOpen = ref(false);
const editingProduct = ref<Partial<Product>>({});
const isNewProduct = ref(false);
const saving = ref(false);
const expandedDesktopProductId = ref<string | null>(null);
const isManageMode = ref(false);
const selectedProductIds = ref<Set<string>>(new Set());
const isSorting = ref(false);
const isBatchDeleting = ref(false);
const isPreparingManageMode = ref(false);
let suppressNextFilterReload = false;

const hasProductDesktopGridViewport = () => (
    isCompactDesktopViewport.value
    || isWideDesktopViewport.value
    || isDesktopPortraitViewport.value
    || Boolean(window.matchMedia?.(COMPACT_DESKTOP_VIEWPORT_QUERY).matches)
    || Boolean(window.matchMedia?.(WIDE_DESKTOP_VIEWPORT_QUERY).matches)
    || Boolean(window.matchMedia?.(DESKTOP_PORTRAIT_VIEWPORT_QUERY).matches)
);

const syncProductDesktopGrid = () => {
    if (typeof window === 'undefined' || !hasProductDesktopGridViewport() || !productDesktopGridContainerRef.value) {
        productDesktopGridStyle.value = {};
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    const manageButton = document.querySelector<HTMLElement>('[data-testid="product-desktop-manage-button"]');
    if (!searchField || !filters || !manageButton) return;

    const listRect = productDesktopGridContainerRef.value.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    const manageRect = manageButton.getBoundingClientRect();
    if (listRect.width === 0 || Math.abs(searchRect.top - filterRect.top) > 2 || Math.abs(filterRect.top - manageRect.top) > 2) return;

    const salesDivider = (searchRect.right + filterRect.left) / 2 - listRect.left;
    const actionDivider = (filterRect.right + manageRect.left) / 2 - listRect.left;
    const typeWidth = 72;
    const statusWidth = 72;
    const actionWidth = listRect.width - actionDivider;
    const salesWidth = actionDivider - salesDivider - statusWidth;
    const distributableWidth = salesDivider - typeWidth;
    if (distributableWidth < 420 || salesWidth < 64 || actionWidth < 80) return;

    const gridWidth = (value: number) => Math.round(value * 100) / 100;
    const informationWidth = distributableWidth * 1.6 / 3.1;
    const priceWidth = distributableWidth * 0.7 / 3.1;
    const benefitWidth = distributableWidth - informationWidth - priceWidth;
    productDesktopGridStyle.value = {
        gridTemplateColumns: `${gridWidth(informationWidth)}px ${typeWidth}px ${gridWidth(priceWidth)}px ${gridWidth(benefitWidth)}px ${gridWidth(salesWidth)}px ${statusWidth}px ${gridWidth(actionWidth)}px`
    };
};

const scheduleProductDesktopGridSync = () => {
    if (typeof window === 'undefined' || productDesktopGridFrame !== null) return;
    productDesktopGridFrame = window.requestAnimationFrame(() => {
        productDesktopGridFrame = null;
        syncProductDesktopGrid();
    });
};

const observeProductDesktopGrid = () => {
    if (typeof window === 'undefined' || !hasProductDesktopGridViewport() || typeof ResizeObserver === 'undefined' || !productDesktopGridContainerRef.value) return;
    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    const manageButton = document.querySelector<HTMLElement>('[data-testid="product-desktop-manage-button"]');
    if (!searchField || !filters || !manageButton) return;

    const targets = [productDesktopGridContainerRef.value, searchField, filters, manageButton];
    if (productDesktopGridObserver && targets.every(target => productDesktopGridObservedTargets.includes(target))) return;
    productDesktopGridObserver?.disconnect();
    productDesktopGridObservedTargets = targets;
    productDesktopGridObserver = new ResizeObserver(() => {
        syncProductDesktopGrid();
        scheduleProductDesktopGridSync();
    });
    targets.forEach(target => productDesktopGridObserver?.observe(target));
};

const syncAndObserveProductDesktopGrid = () => {
    observeProductDesktopGrid();
    syncProductDesktopGrid();
    scheduleProductDesktopGridSync();
};

const managementButtonClass = 'app-control-panel h-8 w-full shrink-0 border-primary/30 text-xs text-primary shadow-sm hover:bg-primary/10 hover:text-primary sm:w-20';
const manageActionButtonClass = 'h-8 w-full justify-start text-xs';

// 商品类型图标映射
const typeIcons = { time: Clock, points: Zap, combo: Package, unbind: RefreshCw };

// 商品类型卡片数据
const typeCards = [
    { code: 'time' as ProductType, name: '时长卡', icon: Clock, color: productTypeConfig.time.color, bg: productTypeConfig.time.bg, border: productTypeConfig.time.border, description: '按时长发放权益，适合订阅时长或时段包' },
    { code: 'points' as ProductType, name: '点数卡', icon: Zap, color: productTypeConfig.points.color, bg: productTypeConfig.points.bg, border: productTypeConfig.points.border, description: '按点数发放权益，适合次数、额度或点数消费' },
    { code: 'combo' as ProductType, name: '套餐卡', icon: Package, color: productTypeConfig.combo.color, bg: productTypeConfig.combo.bg, border: productTypeConfig.combo.border, description: '同时发放时长和点数，适合组合套餐商品' },
    { code: 'unbind' as ProductType, name: '换绑卡', icon: RefreshCw, color: productTypeConfig.unbind.color, bg: productTypeConfig.unbind.bg, border: productTypeConfig.unbind.border, description: '发放设备换绑次数，不附带时长或点数权益' },
];

const timeProductPresets = [
    { value: 'day', label: '天卡', minutes: 1440 },
    { value: 'week', label: '周卡', minutes: 10080 },
    { value: 'month', label: '月卡', minutes: 43200 },
    { value: 'quarter', label: '季卡', minutes: 129600 },
    { value: 'year', label: '年卡', minutes: 525600 },
] as const;

const pointsProductPresets = [
    { value: 64, label: '微型' },
    { value: 128, label: '标准' },
    { value: 256, label: '性能' },
    { value: 512, label: '专业' },
    { value: 1024, label: '巅峰' },
] as const;

// 加载商品列表
const loadProducts = async (refresh = false) => {
    if (!appStore.currentAppId) {
        products.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    const hadCachedItems = products.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        products.value = [];
    }
    loadError.value = '';
    try {
        const params: QueryParams = {};
        if (appStore.currentAppId) {
            params.app_id = appStore.currentAppId;
        }
        if (statusFilter.value !== 'all') {
            params.status = statusFilter.value;
        }
        if (searchQuery.value.trim()) {
            params.keyword = searchQuery.value.trim();
        }

        const res = await api.get(`${apiBase.value}/products`, { params });
        products.value = res.data.items || [];
        return true;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '加载商品列表失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
};

const refreshProducts = async () => {
    const loaded = await loadProducts(true);
    if (loaded) {
        toast.success('商品列表已刷新');
    }
};

watch(() => appStore.currentAppId, () => {
    exitManageMode();
    checkModuleStatus();
    loadProducts();
});

// 监听筛选变化
const debouncedLoadProducts = useDebounceFn(() => {
    loadProducts();
}, 300);

watch([statusFilter, searchQuery], () => {
    if (suppressNextFilterReload) {
        suppressNextFilterReload = false;
        return;
    }
    debouncedLoadProducts();
});
watch(products, () => {
    void nextTick(syncAndObserveProductDesktopGrid);
}, { flush: 'post' });
watch([isCompactDesktopViewport, isWideDesktopViewport, isDesktopPortraitViewport], () => {
    void nextTick(syncAndObserveProductDesktopGrid);
}, { flush: 'post' });
watch([moduleLoading, moduleDisabled], ([isLoading, isDisabled]) => {
    if (!isLoading && !isDisabled) {
        void nextTick(syncAndObserveProductDesktopGrid);
    }
});

// 初始加载
onMounted(() => {
    checkModuleStatus();
    loadProducts();
    window.addEventListener('resize', syncAndObserveProductDesktopGrid);
    void nextTick(syncAndObserveProductDesktopGrid);
});
onUnmounted(() => {
    window.removeEventListener('resize', syncAndObserveProductDesktopGrid);
    productDesktopGridObserver?.disconnect();
    productDesktopGridObserver = null;
    productDesktopGridObservedTargets = [];
    if (productDesktopGridFrame !== null) {
        window.cancelAnimationFrame(productDesktopGridFrame);
        productDesktopGridFrame = null;
    }
});

const filteredProducts = computed(() => products.value);
const currentProductType = computed(() => (editingProduct.value.type || 'time') as Product['type']);
const selectedCount = computed(() => selectedProductIds.value.size);
const isAllSelected = computed(() => (
    products.value.length > 0 && products.value.every(product => selectedProductIds.value.has(product.id))
));

const selectProductType = (type: ProductType) => {
    editingProduct.value.type = type;
    if (type === 'unbind') {
        editingProduct.value.card_usage_type = 'unbind';
        editingProduct.value.unbind_quota = Math.max(1, Number(editingProduct.value.unbind_quota || 1));
        editingProduct.value.time_value = 0;
        editingProduct.value.points_value = 0;
    } else {
        if (editingProduct.value.card_usage_type === 'unbind') {
            editingProduct.value.card_usage_type = 'login';
        }
        editingProduct.value.unbind_quota = 0;
    }
    if (type !== 'time' && type !== 'combo') {
        editingProduct.value.is_permanent = false;
    }
    if (type !== 'points' && type !== 'combo') {
        editingProduct.value.is_unlimited_points = false;
    }
};

const timeProductPreset = computed(() => {
    if (editingProduct.value.is_permanent) {
        return 'permanent';
    }
    return timeProductPresets.find(preset => preset.minutes === editingProduct.value.time_value)?.value || 'custom';
});

const selectTimeProductPreset = (value: string) => {
    if (value === 'custom') {
        editingProduct.value.is_permanent = false;
        return;
    }
    if (value === 'permanent') {
        editingProduct.value.is_permanent = true;
        editingProduct.value.time_value = 0;
        if (currentProductType.value === 'combo') {
            editingProduct.value.is_unlimited_points = false;
        }
        return;
    }
    const preset = timeProductPresets.find(item => item.value === value);
    if (preset) {
        editingProduct.value.is_permanent = false;
        editingProduct.value.time_value = preset.minutes;
    }
};

const pointsProductPreset = computed(() => {
    if (editingProduct.value.is_unlimited_points) {
        return 'supreme';
    }
    const preset = pointsProductPresets.find(item => item.value === editingProduct.value.points_value);
    return preset ? String(preset.value) : 'custom';
});

const selectPointsProductPreset = (value: string) => {
    if (value === 'supreme') {
        editingProduct.value.is_unlimited_points = true;
        editingProduct.value.points_value = 0;
        if (currentProductType.value === 'combo') {
            editingProduct.value.is_permanent = false;
        }
        return;
    }
    editingProduct.value.is_unlimited_points = false;
    const preset = pointsProductPresets.find(item => String(item.value) === value);
    if (preset) {
        editingProduct.value.points_value = preset.value;
    }
};

const productBenefitLabel = (product: Pick<Product, 'is_permanent' | 'is_unlimited_points' | 'time_value' | 'points_value' | 'unbind_quota'>) => {
    if ((product.unbind_quota || 0) > 0) return `${product.unbind_quota}次换绑`;
    if (product.is_permanent) return '永久';
    if (product.is_unlimited_points) return '无上';
    if (product.time_value > 0) return formatTime(product.time_value, '-');
    if (product.points_value > 0) return `${product.points_value}点`;
    return '-';
};

const formatPrice = (price: number) => `¥${price.toFixed(2)}`;

const sortProducts = (items: Product[]) => {
    return [...items].sort((left, right) => {
        if (left.sort_order !== right.sort_order) {
            return left.sort_order - right.sort_order;
        }
        return new Date(right.created_at).getTime() - new Date(left.created_at).getTime();
    });
};

const matchesCurrentFilters = (product: Product) => {
    if (appStore.currentAppId && product.app_id !== appStore.currentAppId) {
        return false;
    }
    if (statusFilter.value !== 'all' && product.status !== statusFilter.value) {
        return false;
    }

    const keyword = searchQuery.value.trim().toLowerCase();
    if (keyword && !product.name.toLowerCase().includes(keyword)) {
        return false;
    }

    return true;
};

const materializeProduct = (
    source: Partial<Product> | null | undefined,
    fallback: Partial<Product>,
) => {
    const candidate = { ...fallback, ...source };
    const now = new Date().toISOString();
    const id = typeof candidate.id === 'string' ? candidate.id : '';
    const appId = typeof candidate.app_id === 'string' ? candidate.app_id : appStore.currentAppId || '';
    const name = typeof candidate.name === 'string' ? candidate.name : '';

    if (!id || !appId || !name) {
        return null;
    }

    return {
        id,
        app_id: appId,
        name,
        type: (candidate.type || 'time') as Product['type'],
        price: Number(candidate.price ?? 0),
        original_price: Number(candidate.original_price ?? 0),
        time_value: Number(candidate.time_value ?? 0),
        points_value: Number(candidate.points_value ?? 0),
        is_permanent: Boolean(candidate.is_permanent),
        is_unlimited_points: Boolean(candidate.is_unlimited_points),
        card_usage_type: (candidate.type === 'unbind' ? 'unbind' : candidate.card_usage_type || 'login') as ProductCardUsageType,
        unbind_quota: Number(candidate.unbind_quota ?? 0),
        stock: Number(candidate.stock ?? 0),
        sold: Number(candidate.sold ?? 0),
        status: (candidate.status || 'active') as Product['status'],
        sort_order: Number(candidate.sort_order ?? 0),
        max_quantity_per_order: Math.max(1, Number(candidate.max_quantity_per_order ?? 1)),
        created_at: typeof candidate.created_at === 'string' ? candidate.created_at : now,
        updated_at: typeof candidate.updated_at === 'string' ? candidate.updated_at : now,
        description: typeof candidate.description === 'string' ? candidate.description : '',
    } satisfies Product;
};

const syncProductInList = (product: Product) => {
    const nextProducts = products.value.filter(item => item.id !== product.id);
    if (!matchesCurrentFilters(product)) {
        products.value = sortProducts(nextProducts);
        return;
    }

    nextProducts.unshift(product);
    products.value = sortProducts(nextProducts);
};

const removeProductFromList = (productId: string) => {
    products.value = products.value.filter(item => item.id !== productId);
    if (selectedProductIds.value.has(productId)) {
        const nextSelectedIds = new Set(selectedProductIds.value);
        nextSelectedIds.delete(productId);
        selectedProductIds.value = nextSelectedIds;
    }
};

const clearProductSelection = () => {
    selectedProductIds.value = new Set();
};

const enterManageMode = async () => {
    if (isAgent.value) return;

    isManageMode.value = true;
    expandedDesktopProductId.value = null;
    clearProductSelection();

    const needsUnfilteredList = statusFilter.value !== 'all' || Boolean(searchQuery.value.trim());
    if (!needsUnfilteredList) return;

    suppressNextFilterReload = true;
    statusFilter.value = 'all';
    searchQuery.value = '';
    isPreparingManageMode.value = true;
    const loaded = await loadProducts(true);
    isPreparingManageMode.value = false;

    if (!loaded) {
        isManageMode.value = false;
    }
};

const exitManageMode = () => {
    isManageMode.value = false;
    isPreparingManageMode.value = false;
    clearProductSelection();
};

const toggleManageMode = () => {
    if (isManageMode.value) {
        exitManageMode();
        return;
    }
    void enterManageMode();
};

const toggleSelectProduct = (productId: string) => {
    const nextSelectedIds = new Set(selectedProductIds.value);
    if (nextSelectedIds.has(productId)) {
        nextSelectedIds.delete(productId);
    } else {
        nextSelectedIds.add(productId);
    }
    selectedProductIds.value = nextSelectedIds;
};

const toggleSelectAll = () => {
    if (isAllSelected.value) {
        clearProductSelection();
        return;
    }
    selectedProductIds.value = new Set(products.value.map(product => product.id));
};

const handleDesktopProductClick = (productId: string) => {
    if (isManageMode.value) {
        toggleSelectProduct(productId);
        return;
    }
    toggleDesktopProduct(productId);
};

const handleMobileProductClick = (productId: string) => {
    if (isManageMode.value) {
        toggleSelectProduct(productId);
    }
};

const moveProduct = async (index: number, direction: 'up' | 'down') => {
    if (isSorting.value || isPreparingManageMode.value) return;

    const targetIndex = direction === 'up' ? index - 1 : index + 1;
    if (targetIndex < 0 || targetIndex >= products.value.length) return;

    const reorderedProducts = [...products.value];
    const movedProduct = reorderedProducts[index];
    reorderedProducts[index] = reorderedProducts[targetIndex]!;
    reorderedProducts[targetIndex] = movedProduct!;

    const productsWithSortOrder = reorderedProducts.map((product, sortOrder) => ({
        ...product,
        sort_order: sortOrder,
    }));
    products.value = productsWithSortOrder;
    isSorting.value = true;

    try {
        await Promise.all(productsWithSortOrder.map(product => api.put(
            `${apiBase.value}/products/${product.id}`,
            { sort_order: product.sort_order },
        )));
        toast.success('商品排序已保存');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存商品排序失败'));
        await loadProducts(true);
    } finally {
        isSorting.value = false;
    }
};

const openEditDialog = (product?: Product) => {
    if (product) {
        editingProduct.value = {
            ...product,
            card_usage_type: product.type === 'unbind' ? 'unbind' : product.card_usage_type || 'login',
            unbind_quota: product.type === 'unbind' ? Math.max(1, Number(product.unbind_quota || 1)) : 0,
        };
        isNewProduct.value = false;
    } else {
        editingProduct.value = {
            name: '',
            type: 'time',
            price: 0,
            original_price: 0,
            time_value: 43200,
            points_value: 0,
            is_permanent: false,
            is_unlimited_points: false,
            card_usage_type: 'login',
            unbind_quota: 0,
            stock: 999,
            max_quantity_per_order: 1,
            status: 'active',
            description: ''
        };
        isNewProduct.value = true;
    }
    editDialogOpen.value = true;
};

const toggleDesktopProduct = (productId: string) => {
    expandedDesktopProductId.value = expandedDesktopProductId.value === productId ? null : productId;
};

const resolveCardUsageType = (productType: ProductType, usageType?: ProductCardUsageType): ProductCardUsageType => {
    if (productType === 'unbind') return 'unbind';
    return usageType === 'recharge' ? 'recharge' : 'login';
};

const buildProductPayload = (productType: ProductType, unbindQuota: number) => {
    const product = editingProduct.value;
    const isUnbindProduct = productType === 'unbind';
    const isTimeProduct = productType === 'time' || productType === 'combo';
    const isPointsProduct = productType === 'points' || productType === 'combo';
    const isPermanent = isTimeProduct && Boolean(product.is_permanent);
    const isUnlimitedPoints = isPointsProduct && Boolean(product.is_unlimited_points);
    return {
        ...product,
        card_usage_type: resolveCardUsageType(productType, product.card_usage_type),
        unbind_quota: unbindQuota,
        is_permanent: isPermanent,
        is_unlimited_points: isUnlimitedPoints,
        time_value: productType === 'points' || isUnbindProduct || isPermanent ? 0 : Number(product.time_value || 0),
        points_value: productType === 'time' || isUnbindProduct || isUnlimitedPoints ? 0 : Number(product.points_value || 0),
        stock: Number(product.stock || 0),
        price: Number(product.price || 0),
        original_price: Number(product.original_price || 0),
    };
};

const syncPersistedProduct = (candidate: Partial<Product>, fallback: Partial<Product>) => {
    const product = materializeProduct(candidate, fallback);
    if (product) {
        syncProductInList(product);
        return;
    }
    loadProducts(true).catch(() => undefined);
};

const createProduct = async (payload: ReturnType<typeof buildProductPayload>) => {
    const appId = appStore.currentAppId!;
    const response = await api.post('market/products', { app_id: appId, ...payload });
    syncPersistedProduct(response.data as Partial<Product>, { app_id: appId, ...payload });
    toast.success('商品已创建');
};

const updateProduct = async (payload: ReturnType<typeof buildProductPayload>) => {
    const response = await api.put(`/market/products/${editingProduct.value.id}`, payload);
    syncPersistedProduct(response.data as Partial<Product>, { ...editingProduct.value, ...payload });
    toast.success('商品已更新');
};

const saveProduct = async () => {
    if (!editingProduct.value.name) {
        toast.warning('请输入商品名称');
        return;
    }
    if (!appStore.currentAppId) {
        toast.error('请先选择应用');
        return;
    }

    const productType = currentProductType.value;
    const isUnbindProduct = productType === 'unbind';
    const unbindQuota = isUnbindProduct ? Number(editingProduct.value.unbind_quota || 0) : 0;
    if (isUnbindProduct && (!Number.isFinite(unbindQuota) || unbindQuota < 1)) {
        toast.warning('换绑次数必须大于 0');
        return;
    }
    const payload = buildProductPayload(productType, unbindQuota);

    saving.value = true;
    try {
        if (isNewProduct.value) {
            await createProduct(payload);
        } else {
            await updateProduct(payload);
        }
        editDialogOpen.value = false;
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败'));
    } finally {
        saving.value = false;
    }
};

const togglingProductIds = ref<Set<string>>(new Set());

const toggleStatus = async (product: Product) => {
    if (togglingProductIds.value.has(product.id)) return;
    const newStatus = product.status === 'active' ? 'inactive' : 'active';
    togglingProductIds.value = new Set(togglingProductIds.value).add(product.id);
    try {
        await api.put(`/market/products/${product.id}/status`, { status: newStatus });
        syncProductInList({
            ...product,
            status: newStatus,
            updated_at: new Date().toISOString(),
        });
        newStatus === 'active' ? toast.enabled('商品已上架') : toast.disabled('商品已下架');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败'));
    } finally {
        const next = new Set(togglingProductIds.value);
        next.delete(product.id);
        togglingProductIds.value = next;
    }
};

const deleteProduct = async (product: Product) => {
    try {
        await api.delete(`/market/products/${product.id}`);
        removeProductFromList(product.id);
        toast.deleted('商品已删除');
    } catch (err: unknown) {
        if (getErrorStatus(err) === 404) {
            await loadProducts();
            toast.deleted('商品已不存在，列表已刷新');
            return;
        }
        toast.error(getErrorMessage(err, '删除失败'));
    }
};

// 删除确认弹窗
const deleteDialogOpen = ref(false);
const deletingProduct = ref<Product | null>(null);
const deletingProductId = ref('');
const deleteMode = ref<'single' | 'batch'>('single');
const deleteDialogDescription = computed(() => (
    deleteMode.value === 'batch'
        ? `确定要删除已选 ${selectedCount.value} 个商品吗？`
        : undefined
));

const confirmDelete = (product: Product) => {
    deleteMode.value = 'single';
    deletingProduct.value = product;
    deleteDialogOpen.value = true;
};

const confirmBatchDelete = () => {
    if (selectedCount.value === 0) {
        toast.warning('请先选择商品');
        return;
    }
    deleteMode.value = 'batch';
    deletingProduct.value = null;
    deleteDialogOpen.value = true;
};

const deleteSelectedProducts = async () => {
    if (isBatchDeleting.value || selectedCount.value === 0) return;

    const productIds = Array.from(selectedProductIds.value);
    isBatchDeleting.value = true;
    try {
        const results = await Promise.allSettled(productIds.map(productId => api.delete(
            `${apiBase.value}/products/${productId}`,
        )));
        const failedProductIds = productIds.filter((_, index) => {
            const result = results[index];
            return result?.status === 'rejected' && getErrorStatus(result.reason) !== 404;
        });
        const deletedCount = productIds.length - failedProductIds.length;

        selectedProductIds.value = new Set(failedProductIds);
        await loadProducts(true);

        if (deletedCount > 0) {
            toast.deleted(`已删除 ${deletedCount} 个商品`);
        }
        if (failedProductIds.length > 0) {
            toast.error(`${failedProductIds.length} 个商品删除失败，列表已刷新`);
        }
    } finally {
        isBatchDeleting.value = false;
    }
};

const doDelete = async () => {
    if (deleteMode.value === 'batch') {
        await deleteSelectedProducts();
        deleteDialogOpen.value = false;
        deleteMode.value = 'single';
        return;
    }
    if (!deletingProduct.value || deletingProductId.value) return;
    deletingProductId.value = deletingProduct.value.id;
    await deleteProduct(deletingProduct.value);
    deletingProductId.value = '';
    deleteDialogOpen.value = false;
    deletingProduct.value = null;
    deleteMode.value = 'single';
};

// 帮助信息
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '商品管理说明',
        content: [
            '【商品类型】\n• 时长卡：按使用时间计费\n• 点数卡：按功能次数计费\n• 套餐卡：时长+点数组合\n• 换绑卡：发放设备换绑次数',
            '【定价策略】设置原价和现价，系统自动计算折扣率并展示。',
            '【库存管理】库存为0时自动变为售罄状态，可手动补充库存。',
            '【上下架】下架商品不会在商城展示，但已购买的用户不受影响。'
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
        title="商城功能已禁用"
        description="当前应用的商城功能未启用。如需使用商品管理功能，请前往应用配置中开启「商城」选项。"
        @configure="goToAppConfig"
    />

    <!-- 正常内容 -->
    <div v-else data-testid="product-list-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <Teleport v-if="hasAppFilterActions" to="#app-filter-actions" defer>
            <TooltipButton
                v-if="!isAgent && appStore.currentAppId"
                data-testid="product-mobile-add-button"
                label="添加"
                variant="default"
                size="icon"
                class="h-8 w-8 !flex-none sm:hidden"
                @click="openEditDialog()"
            >
                <Plus class="w-3.5 h-3.5" />
            </TooltipButton>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton label="商品管理说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">商品管理说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="product-list-header-refresh" label="刷新商品列表" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshProducts">
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || !appStore.currentAppId" @click="refreshProducts">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <Teleport to="#page-header-actions" defer>
            <div class="flex items-center gap-2">
                <Button
                    v-if="!isAgent && appStore.currentAppId"
                    data-testid="product-desktop-add-button"
                    size="sm"
                    class="hidden h-8 text-xs sm:inline-flex"
                    @click="openEditDialog()"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 添加
                </Button>
            </div>
        </Teleport>

        <Teleport to="#page-footer-actions" defer>
            <Transition name="manage-footer-fade" mode="out-in">
                <div v-if="isManageMode" key="product-manage-footer" data-testid="product-manage-footer" class="flex min-w-0 shrink-0 items-center gap-3 text-xs text-muted-foreground">
                    已选 <span class="font-bold text-foreground">{{ selectedCount }}</span> 个商品
                </div>
            </Transition>
        </Teleport>

        <Teleport to="body">
            <Transition name="manage-rail-slide" appear>
                <div
                    v-if="isManageMode"
                    class="manage-rail-transition-host manage-rail-slide fixed bottom-20 right-0 z-page-action"
                    data-testid="product-manage-action-rail-transition"
                >
                    <div
                        data-testid="product-manage-action-rail"
                        class="manage-action-rail--peek flex w-24 flex-col gap-1.5 overflow-hidden"
                    >
                        <div class="manage-action-button-shell--peek">
                            <Button
                                size="sm"
                                variant="outline"
                                :class="cn(manageActionButtonClass, 'border-primary/30 text-primary hover:bg-primary/10 hover:text-primary')"
                                :disabled="isPreparingManageMode"
                                @click="toggleSelectAll"
                            >
                                <component :is="isAllSelected ? CheckSquare : Square" class="mr-1 h-3.5 w-3.5 shrink-0" />
                                <span class="manage-action-button-label">{{ isAllSelected ? '取消全选' : '全选' }}</span>
                            </Button>
                        </div>
                        <div class="my-1 h-px bg-border/70" data-testid="product-manage-action-separator" />
                        <div class="manage-action-button-shell--peek">
                            <Button
                                size="sm"
                                variant="destructive"
                                :class="manageActionButtonClass"
                                :disabled="selectedCount === 0 || isBatchDeleting || isPreparingManageMode"
                                @click="confirmBatchDelete"
                            >
                                <Trash2 class="mr-1 h-3.5 w-3.5 shrink-0" />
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
            search-id="product-search"
            search-label="搜索商品"
            search-placeholder="搜索商品名称..."
            :disabled="!appStore.currentAppId"
            filter-variant="tabs"
            mobile-inline-controls
        >
            <template #filters>
                <Label id="product-status-filter-label" for="product-status-filter" class="sr-only">筛选商品状态</Label>
                <Select id="product-status-filter" :model-value="statusFilter" @update:model-value="value => statusFilter = value as ProductStatusFilter">
                    <SelectTrigger
                        id="product-status-filter-trigger"
                        aria-labelledby="product-status-filter-label"
                        data-testid="product-status-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-label="筛选商品状态"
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
                    ariaLabel="筛选商品状态"
                    test-id="product-status-filter-tabs"
                    option-test-id-prefix="product-status-filter-chip"
                    class="hidden sm:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => statusFilter = value as ProductStatusFilter"
                />
                <Button
                    v-if="!isAgent"
                    data-testid="product-mobile-manage-button"
                    variant="outline"
                    size="icon"
                    class="app-control-panel h-9 w-9 shrink-0 border-primary/30 text-primary shadow-sm hover:bg-primary/10 hover:text-primary sm:hidden"
                    :aria-label="isManageMode ? '退出管理模式' : '进入管理模式'"
                    :disabled="!appStore.currentAppId"
                    @click="toggleManageMode"
                >
                    <XCircle v-if="isManageMode" class="h-3.5 w-3.5" />
                    <Settings v-else class="h-3.5 w-3.5" />
                </Button>
            </template>
            <template #actions>
                <Button
                    v-if="!isAgent"
                    data-testid="product-desktop-manage-button"
                    variant="outline"
                    size="sm"
                    :class="cn(managementButtonClass, 'hidden sm:inline-flex')"
                    :disabled="!appStore.currentAppId"
                    @click="toggleManageMode"
                >
                    <XCircle v-if="isManageMode" class="mr-1.5 h-3.5 w-3.5" />
                    <Settings v-else class="mr-1.5 h-3.5 w-3.5" />
                    {{ isManageMode ? '退出' : '管理' }}
                </Button>
            </template>
        </ListSearchToolbar>

        <div
            :ref="productListScrollbarAlignment.setScrollContainer"
            data-testid="product-list-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
        <div :ref="productListScrollbarAlignment.setContentContainer" data-testid="product-list-content" class="space-y-3 md:space-y-4">
        <!-- 加载状态 -->
        <ListLoadingState v-if="loading" />

        <ListEmptyState v-else-if="!appStore.currentAppId" :icon="Package" message="暂无商品，请先创建应用" compact />

        <ListErrorState
            v-else-if="loadError && filteredProducts.length === 0"
            title="商品列表暂时不可用"
            :message="loadError"
            @retry="loadProducts"
        />

        <!-- 商品列表 -->
        <div v-else-if="filteredProducts.length > 0" class="space-y-4">
            <StaleDataAlert
                v-if="loadError"
                title="当前显示的是上次成功加载的商品列表"
                :message="loadError"
                @retry="refreshProducts"
            />

            <Card v-if="isDesktopListViewport" class="app-content-panel hidden border-muted shadow-none sm:block">
                <CardContent class="p-0">
                    <div ref="productDesktopGridContainerRef" data-testid="product-desktop-grid-container" class="divide-y">
                        <div
                            v-for="(product, index) in filteredProducts"
                            :key="product.id"
                            data-testid="product-desktop-row"
                            :style="productDesktopGridStyle"
                            :aria-expanded="!isManageMode && expandedDesktopProductId === product.id"
                            :class="cn(
                                'group hidden cursor-pointer items-center transition-colors hover:bg-muted/30 sm:grid sm:grid-cols-[minmax(0,1.6fr)_72px_minmax(100px,.7fr)_minmax(120px,.8fr)_64px_72px_94px] sm:py-0',
                                product.status === 'inactive' && 'opacity-60',
                                isManageMode && selectedProductIds.has(product.id) && 'border-l-4 border-l-primary bg-primary/5 first:rounded-tl-xl last:rounded-bl-xl'
                            )"
                            @click="handleDesktopProductClick(product.id)"
                        >
                            <div class="min-w-0 px-3 py-2">
                                <div class="flex min-w-0 items-center gap-2">
                                    <p class="truncate text-sm font-semibold text-foreground">{{ product.name }}</p>
                                </div>
                                <p class="mt-0.5 truncate text-[10px] text-muted-foreground">{{ product.description || '未填写商品说明' }}</p>
                            </div>
                            <div data-testid="product-desktop-type" class="flex min-w-0 items-center justify-center border-l border-border/60 px-1 py-2">
                                <Badge :class="cn('h-5 shrink-0 text-[10px]', productTypeConfig[product.type]?.bg, productTypeConfig[product.type]?.color)">
                                    {{ productTypeConfig[product.type]?.label || product.type }}
                                </Badge>
                            </div>
                            <div class="min-w-0 border-l border-border/60 px-1 py-2 text-center">
                                <p class="truncate text-sm font-semibold text-foreground">{{ formatPrice(product.price) }}</p>
                                <p v-if="product.original_price > product.price" class="truncate text-[10px] text-muted-foreground line-through">{{ formatPrice(product.original_price) }}</p>
                            </div>
                            <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center text-xs text-muted-foreground">
                                <p class="truncate">{{ product.type === 'unbind' ? `${product.unbind_quota || 0} 次换绑` : product.is_permanent ? '永久' : product.time_value > 0 ? formatTime(product.time_value, '-') : '-' }}</p>
                                <p class="truncate text-[10px]">{{ product.type === 'unbind' ? '换绑权益' : product.is_unlimited_points ? '无上' : product.points_value > 0 ? `${product.points_value} 点` : '无点数权益' }}</p>
                            </div>
                            <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center">
                                <p class="truncate text-sm font-semibold text-foreground">{{ product.sold || 0 }}</p>
                                <p class="text-[10px] text-muted-foreground">已售</p>
                            </div>
                            <div class="flex min-w-0 items-center justify-center border-l border-border/60 py-2">
                                <Badge :class="cn('h-5 shrink-0 text-[10px]', productStatusConfig[product.status]?.bg, productStatusConfig[product.status]?.color)">
                                    {{ productStatusConfig[product.status]?.label || product.status }}
                                </Badge>
                            </div>
                            <div data-testid="product-desktop-actions" class="flex min-w-0 items-center justify-end gap-1 border-l border-border px-2 py-2" @click.stop>
                                <template v-if="isManageMode">
                                    <TooltipButton
                                        label="上移"
                                        variant="ghost"
                                        size="icon"
                                        class="h-8 w-8"
                                        :disabled="index === 0 || isSorting || isPreparingManageMode"
                                        @click="moveProduct(index, 'up')"
                                    >
                                        <ArrowUp class="h-4 w-4" />
                                    </TooltipButton>
                                    <TooltipButton
                                        label="下移"
                                        variant="ghost"
                                        size="icon"
                                        class="h-8 w-8"
                                        :disabled="index === filteredProducts.length - 1 || isSorting || isPreparingManageMode"
                                        @click="moveProduct(index, 'down')"
                                    >
                                        <ArrowDown class="h-4 w-4" />
                                    </TooltipButton>
                                </template>
                                <template v-else>
                                <DropdownMenu v-if="!isAgent">
                                    <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8 text-muted-foreground hover:text-foreground">
                                        <MoreHorizontal class="w-4 h-4" />
                                    </TooltipDropdownMenuTriggerButton>
                                    <DropdownMenuContent align="end">
                                        <DropdownMenuItem @click="openEditDialog(product)">
                                            <Edit class="w-4 h-4 mr-2" /> 编辑
                                        </DropdownMenuItem>
                                        <DropdownMenuItem :disabled="togglingProductIds.has(product.id)" @click="toggleStatus(product)">
                                            <component :is="product.status === 'active' ? EyeOff : Eye" class="w-4 h-4 mr-2" />
                                            {{ product.status === 'active' ? '下架' : '上架' }}
                                        </DropdownMenuItem>
                                        <DropdownMenuItem @click="confirmDelete(product)" class="text-destructive">
                                            <Trash2 class="w-4 h-4 mr-2" /> 删除
                                        </DropdownMenuItem>
                                    </DropdownMenuContent>
                                </DropdownMenu>
                                <TooltipButton :label="expandedDesktopProductId === product.id ? '收起详情' : '展开详情'" variant="ghost" size="icon" class="h-8 w-8" @click="toggleDesktopProduct(product.id)">
                                    <ChevronDown :class="cn('h-4 w-4 transition-transform', expandedDesktopProductId === product.id && 'rotate-180')" />
                                </TooltipButton>
                                </template>
                            </div>
                            <div
                                v-if="!isManageMode && expandedDesktopProductId === product.id"
                                data-testid="product-desktop-details"
                                :style="productDesktopGridStyle"
                                class="col-span-full hidden border-t border-border/60 bg-muted/10 py-2 text-xs text-muted-foreground sm:grid sm:grid-cols-[minmax(0,1.6fr)_72px_minmax(100px,.7fr)_minmax(120px,.8fr)_64px_72px_94px]"
                            >
                                <p class="min-w-0 truncate px-3"><span class="mr-1 text-muted-foreground/70">商品 ID</span>{{ product.id }}</p>
                                <p class="min-w-0 truncate px-1 text-center"><span class="mr-1 text-muted-foreground/70">类型</span>{{ productTypeConfig[product.type]?.label || product.type }}</p>
                                <p class="min-w-0 truncate px-2 text-center"><span class="mr-1 text-muted-foreground/70">原价</span>{{ product.original_price > 0 ? formatPrice(product.original_price) : '-' }}</p>
                                <p class="min-w-0 truncate px-2 text-center"><span class="mr-1 text-muted-foreground/70">权益</span>{{ productBenefitLabel(product) }}</p>
                                <p class="min-w-0 truncate px-1 text-center"><span class="mr-1 text-muted-foreground/70">库存</span>{{ product.stock }}</p>
                                <p class="min-w-0 truncate px-1 text-center"><span class="mr-1 text-muted-foreground/70">单笔上限</span>{{ product.max_quantity_per_order }}</p>
                                <div aria-hidden="true" />
                            </div>
                        </div>
                    </div>
                </CardContent>
            </Card>

            <div v-if="!isDesktopListViewport" class="grid gap-4 sm:hidden">
            <Card v-for="(product, index) in filteredProducts" :key="product.id"
                data-testid="product-mobile-card"
                :class="cn(
                    'app-content-panel group overflow-hidden border-muted shadow-none transition-all duration-200 cursor-pointer sm:hidden',
                    'hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 hover:scale-[1.01]',
                    product.status === 'inactive' && 'opacity-60',
                    isManageMode && selectedProductIds.has(product.id) && 'border-l-4 border-l-primary bg-primary/5'
                )"
                @click="handleMobileProductClick(product.id)">
                <CardContent data-testid="product-card-content" class="min-w-0 overflow-hidden p-3 sm:p-4">
                    <div class="mb-2 flex items-start justify-between sm:mb-3">
                        <div class="flex min-w-0 items-center space-x-2 flex-1">
                            <div :class="cn('shrink-0 p-2 rounded-lg', productTypeConfig[product.type]?.bg || 'bg-muted')">
                                <component :is="typeIcons[product.type] || Package" :class="cn('w-4 h-4', productTypeConfig[product.type]?.color || 'text-muted-foreground')" />
                            </div>
                            <div class="min-w-0">
                                <div class="flex min-w-0 items-center gap-2"><h3 data-testid="product-card-title" class="truncate font-bold text-sm">{{ product.name }}</h3><Badge :class="cn('h-4 shrink-0 text-[10px] sm:hidden', productTypeConfig[product.type]?.bg, productTypeConfig[product.type]?.color)">
                                    {{ productTypeConfig[product.type]?.label || product.type }}
                                </Badge></div>
                                <Badge :class="cn('mt-0.5 hidden h-4 text-[10px] sm:inline-flex', productTypeConfig[product.type]?.bg, productTypeConfig[product.type]?.color)">{{ productTypeConfig[product.type]?.label || product.type }}</Badge>
                            </div>
                        </div>
                        <div v-if="!isAgent" data-testid="product-card-actions" class="shrink-0" @click.stop>
                            <template v-if="isManageMode">
                                <TooltipButton
                                    label="上移"
                                    variant="ghost"
                                    size="icon"
                                    class="h-7 w-7"
                                    :disabled="index === 0 || isSorting || isPreparingManageMode"
                                    @click="moveProduct(index, 'up')"
                                >
                                    <ArrowUp class="h-3.5 w-3.5" />
                                </TooltipButton>
                                <TooltipButton
                                    label="下移"
                                    variant="ghost"
                                    size="icon"
                                    class="h-7 w-7"
                                    :disabled="index === filteredProducts.length - 1 || isSorting || isPreparingManageMode"
                                    @click="moveProduct(index, 'down')"
                                >
                                    <ArrowDown class="h-3.5 w-3.5" />
                                </TooltipButton>
                            </template>
                            <DropdownMenu v-else>
                                <TooltipDropdownMenuTriggerButton label="更多操作" class="h-7 w-7 opacity-100 transition-opacity sm:opacity-0 sm:group-hover:opacity-100">
                                    <MoreHorizontal class="w-4 h-4" />
                                </TooltipDropdownMenuTriggerButton>
                                <DropdownMenuContent align="end">
                                    <DropdownMenuItem @click="openEditDialog(product)">
                                        <Edit class="w-4 h-4 mr-2" /> 编辑
                                    </DropdownMenuItem>
                                    <DropdownMenuItem :disabled="togglingProductIds.has(product.id)" @click="toggleStatus(product)">
                                        <component :is="product.status === 'active' ? EyeOff : Eye" class="w-4 h-4 mr-2" />
                                        {{ product.status === 'active' ? '下架' : '上架' }}
                                    </DropdownMenuItem>
                                    <DropdownMenuItem @click="confirmDelete(product)" class="text-destructive">
                                        <Trash2 class="w-4 h-4 mr-2" /> 删除
                                    </DropdownMenuItem>
                                </DropdownMenuContent>
                            </DropdownMenu>
                        </div>
                    </div>

                    <div data-testid="product-card-metadata" class="mb-2 flex min-w-0 items-center justify-between gap-2 sm:mb-3"><p class="min-w-0 truncate text-xs text-muted-foreground">{{ product.description }}</p><Badge :class="cn('shrink-0 text-[10px] sm:hidden', productStatusConfig[product.status]?.bg, productStatusConfig[product.status]?.color)">{{ productStatusConfig[product.status]?.label || product.status }}</Badge></div>

                    <div class="mb-2 flex min-w-0 items-center justify-between gap-3 sm:mb-3">
                        <div class="min-w-0 truncate">
                            <span class="text-xl font-black text-primary">{{ formatPrice(product.price) }}</span>
                            <span v-if="product.original_price > product.price" class="text-xs text-muted-foreground line-through ml-2">
                                {{ formatPrice(product.original_price) }}
                            </span>
                        </div>
                        <Badge :class="cn('hidden text-[10px] sm:inline-flex', productStatusConfig[product.status]?.bg, productStatusConfig[product.status]?.color)">
                            {{ productStatusConfig[product.status]?.label || product.status }}
                        </Badge>
                    </div>

                    <div data-testid="product-card-footer" class="flex min-w-0 items-center justify-between gap-3 border-t-0 pt-1 text-xs text-muted-foreground sm:border-t sm:pt-3">
                        <div class="flex min-w-0 items-center space-x-3">
                            <span v-if="product.type === 'unbind'" class="flex min-w-0 items-center truncate">
                                <RefreshCw class="w-3 h-3 mr-1" /> {{ product.unbind_quota || 0 }}次换绑
                            </span>
                            <span v-if="product.is_permanent || product.time_value > 0" class="flex min-w-0 items-center truncate">
                                <Clock class="w-3 h-3 mr-1" /> {{ product.is_permanent ? '永久' : formatTime(product.time_value, '-') }}
                            </span>
                            <span v-if="product.is_unlimited_points || product.points_value > 0" class="flex min-w-0 items-center truncate">
                                <Zap class="w-3 h-3 mr-1" /> {{ product.is_unlimited_points ? '无上' : `${product.points_value}点` }}
                            </span>
                        </div>
                        <span class="flex shrink-0 items-center">
                            <ShoppingCart class="w-3 h-3 mr-1" /> 已售 {{ product.sold || 0 }}
                        </span>
                    </div>
                </CardContent>
            </Card>
            </div>
        </div>

        <!-- 空状态 -->
        <ListEmptyState v-else :icon="Package" message="暂无商品" compact />
        </div>
        </div>
    </div>

    <!-- 编辑商品弹窗 -->
    <Dialog :open="editDialogOpen" @update:open="v => editDialogOpen = v">
        <DialogContent data-testid="market-product-edit-dialog" :show-close="false" class="max-w-[620px] max-sm:grid-rows-[auto_minmax(0,1fr)_auto] max-sm:gap-3 max-sm:overflow-hidden max-sm:p-3 sm:max-w-[680px] sm:gap-3">
            <DialogHeaderRow test-id="market-product-edit" :icon="Package" :title="isNewProduct ? '添加商品' : '编辑商品'" description="配置商品的基本信息、价格和库存" class="pr-1" />
            <div data-testid="market-product-edit-scroll-area" class="max-h-[74vh] min-h-0 space-y-3 overflow-y-auto pr-1 max-sm:max-h-none max-sm:space-y-2 sm:max-h-[60vh] sm:space-y-2">
                <!-- 商品类型 -->
                <div data-testid="market-product-edit-types" class="grid grid-cols-2 gap-2 sm:grid-cols-4">
                    <button v-for="card in typeCards" :key="card.code" type="button" :data-testid="`market-product-type-${card.code}`"
                        @click="selectProductType(card.code)"
                        :class="cn(
                            'flex h-10 items-center justify-center gap-1.5 rounded-lg border px-3 text-sm transition-all cursor-pointer max-sm:h-9 max-sm:gap-1 max-sm:px-2 sm:h-8 sm:rounded-md',
                            currentProductType === card.code
                                ? `${card.border} ${card.bg}`
                                : 'border-transparent bg-muted/40 hover:bg-muted/60'
                        )">
                        <component :is="card.icon" :class="cn('h-4 w-4 shrink-0', card.color)" />
                        <span :class="cn('truncate text-xs font-medium', currentProductType === card.code ? card.color : 'text-foreground')">{{ card.name }}</span>
                    </button>
                </div>

                <div data-testid="market-product-edit-sections" class="space-y-2.5 sm:space-y-2">
                    <div data-testid="market-product-edit-basic-section" class="rounded-lg border border-border/60 bg-muted/10 p-2.5 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-0">
                        <div data-testid="market-product-edit-basic-title" class="mb-2 sm:hidden">
                            <p class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">基础信息</p>
                        </div>
                            <div class="space-y-2 sm:space-y-1.5">
                            <div
                                data-testid="market-product-basic-fields"
                                :class="currentProductType === 'combo'
                                    ? 'grid gap-2 sm:grid-cols-[132px_132px_minmax(0,1fr)_132px]'
                                    : currentProductType === 'time' || currentProductType === 'points'
                                        ? 'grid gap-2 sm:grid-cols-[132px_minmax(0,1fr)_132px]'
                                        : 'grid gap-2 sm:grid-cols-[minmax(0,1fr)_132px]'"
                            >
                                <div v-if="currentProductType === 'combo'" data-testid="market-product-combo-time-preset-field" class="space-y-1.5">
                                    <Label id="market-product-combo-time-preset-label" for="market-product-combo-time-preset" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">时长方案</Label>
                                    <Select id="market-product-combo-time-preset" :model-value="timeProductPreset" @update:model-value="selectTimeProductPreset(String($event))">
                                        <SelectTrigger id="market-product-combo-time-preset-trigger" aria-labelledby="market-product-combo-time-preset-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                        <SelectContent>
                                            <SelectItem v-for="preset in timeProductPresets" :key="`combo-${preset.value}`" :value="preset.value">{{ preset.label }}</SelectItem>
                                            <SelectItem value="permanent">永久</SelectItem>
                                            <SelectItem value="custom">自定义</SelectItem>
                                        </SelectContent>
                                    </Select>
                                </div>
                                <div v-if="currentProductType === 'combo'" data-testid="market-product-combo-points-preset-field" class="space-y-1.5">
                                    <Label id="market-product-combo-points-preset-label" for="market-product-combo-points-preset" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">点数方案</Label>
                                    <Select id="market-product-combo-points-preset" :model-value="pointsProductPreset" @update:model-value="selectPointsProductPreset(String($event))">
                                        <SelectTrigger id="market-product-combo-points-preset-trigger" aria-labelledby="market-product-combo-points-preset-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                        <SelectContent>
                                            <SelectItem v-for="preset in pointsProductPresets" :key="`combo-${preset.value}`" :value="String(preset.value)">{{ preset.label }}</SelectItem>
                                            <SelectItem value="supreme">无上</SelectItem>
                                            <SelectItem value="custom">自定义</SelectItem>
                                        </SelectContent>
                                    </Select>
                                </div>
                                <div v-if="currentProductType === 'time'" class="space-y-1.5">
                                    <Label id="market-product-time-preset-label" for="market-product-time-preset" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">时长方案</Label>
                                    <Select id="market-product-time-preset" :model-value="timeProductPreset" @update:model-value="selectTimeProductPreset(String($event))">
                                        <SelectTrigger id="market-product-time-preset-trigger" aria-labelledby="market-product-time-preset-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                        <SelectContent>
                                            <SelectItem v-for="preset in timeProductPresets" :key="preset.value" :value="preset.value">{{ preset.label }}</SelectItem>
                                            <SelectItem value="permanent">永久</SelectItem>
                                            <SelectItem value="custom">自定义</SelectItem>
                                        </SelectContent>
                                    </Select>
                                </div>
                                <div v-else-if="currentProductType === 'points'" class="space-y-1.5">
                                    <Label id="market-product-points-preset-label" for="market-product-points-preset" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">点数方案</Label>
                                    <Select id="market-product-points-preset" :model-value="pointsProductPreset" @update:model-value="selectPointsProductPreset(String($event))">
                                        <SelectTrigger id="market-product-points-preset-trigger" aria-labelledby="market-product-points-preset-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                        <SelectContent>
                                            <SelectItem v-for="preset in pointsProductPresets" :key="preset.value" :value="String(preset.value)">{{ preset.label }}</SelectItem>
                                            <SelectItem value="supreme">无上</SelectItem>
                                            <SelectItem value="custom">自定义</SelectItem>
                                        </SelectContent>
                                    </Select>
                                </div>
                                <div class="space-y-1.5">
                                    <Label for="market-product-name" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">商品名称</Label>
                                    <Input id="market-product-name" v-model="editingProduct.name" :class="['h-9 w-full min-w-0 rounded-md sm:h-8 font-mono', dialogInputClass]" placeholder="输入商品名称..." />
                                </div>
                                <div class="space-y-1.5">
                                    <Label id="market-product-status-label" for="market-product-status" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">销售状态</Label>
                                    <Select id="market-product-status" v-model="editingProduct.status">
                                    <SelectTrigger id="market-product-status-trigger" aria-labelledby="market-product-status-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                        <SelectContent>
                                            <SelectItem value="active">在售</SelectItem>
                                            <SelectItem value="inactive">下架</SelectItem>
                                            <SelectItem value="soldout">售罄</SelectItem>
                                        </SelectContent>
                                    </Select>
                                </div>
                            </div>
                            <div class="space-y-1.5">
                                <Label for="market-product-description" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">商品描述</Label>
                                <Textarea id="market-product-description" v-model="editingProduct.description" :class="['w-full min-w-0 sm:h-[58px] sm:min-h-[58px]', dialogTextareaClass]" rows="3" placeholder="商品卖点、使用说明..." />
                            </div>
                        </div>
                    </div>

                    <div class="grid gap-2.5 sm:grid-cols-4 sm:gap-3">
                        <div class="rounded-lg border border-border/60 bg-muted/10 p-2.5 sm:col-span-4 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-0">
                            <div data-testid="market-product-edit-sales-title" class="mb-2 sm:hidden">
                                <p class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">销售信息</p>
                            </div>
                            <div data-testid="market-product-sales-fields" class="grid max-w-[368px] grid-cols-2 gap-2 sm:max-w-none sm:grid-cols-4">
                                <div class="space-y-1.5 sm:order-1">
                                    <Label for="market-product-price" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">现价 (¥)</Label>
                                    <Input id="market-product-price" type="number" v-model.number="editingProduct.price" :class="['h-9 w-full min-w-0 rounded-md sm:h-8 font-mono', dialogInputClass]" step="0.01" min="0" placeholder="9.90" />
                                </div>
                                <div class="space-y-1.5 sm:order-3">
                                    <Label for="market-product-stock" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">库存</Label>
                                    <Input id="market-product-stock" type="number" v-model.number="editingProduct.stock" :class="['h-9 w-full min-w-0 rounded-md sm:h-8 font-mono', dialogInputClass]" min="0" placeholder="999" />
                                </div>
                                <div class="space-y-1.5 sm:order-2">
                                    <Label for="market-product-original-price" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">原价 (¥)</Label>
                                    <Input id="market-product-original-price" type="number" v-model.number="editingProduct.original_price" :class="['h-9 w-full min-w-0 rounded-md sm:h-8 font-mono', dialogInputClass]" step="0.01" min="0" placeholder="19.90" />
                                </div>
                                <div class="space-y-1.5 sm:order-4">
                                    <Label for="market-product-max-quantity-per-order" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">单笔最大数量</Label>
                                    <Input id="market-product-max-quantity-per-order" type="number" v-model.number="editingProduct.max_quantity_per_order" :class="['h-9 w-full min-w-0 rounded-md sm:h-8 font-mono', dialogInputClass]" min="1" placeholder="1" />
                                </div>
                            </div>
                        </div>

                    </div>

                    <div data-testid="market-product-edit-benefit-section" class="min-h-[64px] sm:min-h-0 rounded-lg border border-border/60 bg-muted/10 p-2.5 sm:grid sm:grid-cols-4 sm:items-end sm:gap-2 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:border-t sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-2">
                            <div data-testid="market-product-edit-benefit-title" class="mb-2 sm:hidden">
                                <p class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">商品权益</p>
                            </div>
                            <div data-testid="market-product-card-usage-field" class="max-w-[168px] space-y-1.5 max-sm:max-w-none sm:w-full sm:max-w-none">
                                <Label id="market-product-card-usage-type-label" for="market-product-card-usage-type" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">卡密用途</Label>
                                <Select
                                    id="market-product-card-usage-type"
                                    :model-value="editingProduct.card_usage_type || 'login'"
                                    :disabled="currentProductType === 'unbind'"
                                    @update:model-value="editingProduct.card_usage_type = String($event) as ProductCardUsageType"
                                >
                                    <SelectTrigger
                                        id="market-product-card-usage-type-trigger"
                                        aria-labelledby="market-product-card-usage-type-label"
                                        :disabled="currentProductType === 'unbind'"
                                        :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"
                                    >
                                        <SelectValue />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-if="currentProductType === 'unbind'" value="unbind">换绑卡</SelectItem>
                                        <template v-else>
                                            <SelectItem value="login">登录卡</SelectItem>
                                            <SelectItem value="recharge">充值卡</SelectItem>
                                        </template>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div
                                data-testid="market-product-benefit-transition"
                                :class="[
                                    'min-h-[58px] sm:min-h-[54px] sm:min-w-0',
                                    currentProductType === 'combo'
                                        ? 'sm:col-span-2'
                                        : 'sm:col-span-1'
                                ]"
                            >
                                <Transition name="field-fade" mode="out-in">
                                <div v-if="currentProductType === 'combo'" key="combo" data-testid="market-product-benefit-combo" class="grid min-h-[58px] max-w-[168px] sm:min-h-[54px] gap-2 max-sm:grid-cols-2 max-sm:max-w-none sm:w-full sm:max-w-none sm:grid-cols-2">
                                    <div class="space-y-1.5">
                                        <Label for="market-product-combo-time-value" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">{{ editingProduct.is_permanent ? '永久权益' : '时长 (分钟)' }}</Label>
                                        <Input
                                            v-if="editingProduct.is_permanent"
                                            id="market-product-combo-time-value"
                                            type="text"
                                            model-value="∞"
                                            aria-label="永久权益"
                                            disabled
                                            :class="['h-9 w-full min-w-0 rounded-md sm:h-8 text-center text-lg font-semibold', dialogInputClass]"
                                        />
                                        <Input v-else id="market-product-combo-time-value" type="number" v-model.number="editingProduct.time_value" :class="['h-9 w-full min-w-0 rounded-md sm:h-8 font-mono', dialogInputClass]" min="0" placeholder="43200" />
                                    </div>
                                    <div class="space-y-1.5">
                                        <Label for="market-product-combo-points-value" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">{{ editingProduct.is_unlimited_points ? '无限点数' : '点数' }}</Label>
                                        <Input
                                            v-if="editingProduct.is_unlimited_points"
                                            id="market-product-combo-points-value"
                                            type="text"
                                            model-value="∞"
                                            aria-label="无限点数"
                                            disabled
                                            :class="['h-9 w-full min-w-0 rounded-md sm:h-8 text-center text-lg font-semibold', dialogInputClass]"
                                        />
                                        <Input v-else id="market-product-combo-points-value" type="number" v-model.number="editingProduct.points_value" :class="['h-9 w-full min-w-0 rounded-md sm:h-8 font-mono', dialogInputClass]" min="0" placeholder="100" />
                                    </div>
                                </div>
                                <div v-else-if="currentProductType === 'time'" key="time" data-testid="market-product-benefit-time" class="max-w-[168px] space-y-1.5 max-sm:max-w-none sm:w-full sm:max-w-none">
                                    <Label for="market-product-time-only-value" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">{{ editingProduct.is_permanent ? '永久权益' : '时长 (分钟)' }}</Label>
                                    <Input
                                        v-if="editingProduct.is_permanent"
                                        id="market-product-time-only-value"
                                        type="text"
                                        model-value="∞"
                                        aria-label="永久权益"
                                        disabled
                                        :class="['h-9 w-full min-w-0 rounded-md sm:h-8 text-center text-lg font-semibold', dialogInputClass]"
                                    />
                                    <Input v-else id="market-product-time-only-value" type="number" v-model.number="editingProduct.time_value" :class="['h-9 w-full min-w-0 rounded-md sm:h-8 font-mono', dialogInputClass]" min="0" placeholder="43200" />
                                </div>
                                <div v-else-if="currentProductType === 'points'" key="points" data-testid="market-product-benefit-points" class="max-w-[168px] space-y-1.5 max-sm:max-w-none sm:w-full sm:max-w-none">
                                    <Label for="market-product-points-only-value" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">{{ editingProduct.is_unlimited_points ? '无限点数' : '点数' }}</Label>
                                    <Input
                                        v-if="editingProduct.is_unlimited_points"
                                        id="market-product-points-only-value"
                                        type="text"
                                        model-value="∞"
                                        aria-label="无限点数"
                                        disabled
                                        :class="['h-9 w-full min-w-0 rounded-md sm:h-8 text-center text-lg font-semibold', dialogInputClass]"
                                    />
                                    <Input v-else id="market-product-points-only-value" type="number" v-model.number="editingProduct.points_value" :class="['h-9 w-full min-w-0 rounded-md sm:h-8 font-mono', dialogInputClass]" min="0" placeholder="100" />
                                </div>
                                <div v-else key="unbind" data-testid="market-product-benefit-unbind" class="max-w-[168px] space-y-1.5 max-sm:max-w-none sm:w-full sm:max-w-none">
                                    <Label for="market-product-unbind-quota" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">换绑次数</Label>
                                    <Input id="market-product-unbind-quota" type="number" v-model.number="editingProduct.unbind_quota" :class="['h-9 w-full min-w-0 rounded-md sm:h-8 font-mono', dialogInputClass]" min="1" placeholder="1" />
                                </div>
                                </Transition>
                            </div>
                        <div
                            data-testid="market-product-edit-desktop-footer"
                            :class="[
                                'hidden items-center justify-end gap-2 sm:flex',
                                currentProductType === 'combo' ? 'sm:col-span-1' : 'sm:col-span-2'
                            ]"
                        >
                            <Button variant="outline" class="max-sm:order-2 sm:h-8 sm:px-3 sm:py-0" @click="editDialogOpen = false">取消</Button>
                            <Button class="max-sm:order-1 sm:h-8 sm:px-3 sm:py-0" @click="saveProduct" :disabled="saving">
                                <Loader2 v-if="saving" class="w-4 h-4 mr-2 animate-spin" />
                                保存
                            </Button>
                        </div>
                    </div>
                </div>
            </div>
            <DialogFooter data-testid="market-product-edit-footer" class="shrink-0 max-sm:flex-row max-sm:justify-between max-sm:gap-3 sm:hidden">
                <Button variant="outline" class="max-sm:order-2 max-sm:flex-1" @click="editDialogOpen = false">取消</Button>
                <Button class="max-sm:order-1 max-sm:flex-1" @click="saveProduct" :disabled="saving">
                    <Loader2 v-if="saving" class="w-4 h-4 mr-2 animate-spin" />
                    保存
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 帮助弹窗 -->
    <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
        <DialogContent data-testid="market-product-help-dialog" class="max-w-[620px] sm:max-w-[500px] sm:gap-4">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ infoDialog.title }}
                    <span v-if="infoDialog.paged" class="ml-2 text-xs text-muted-foreground font-normal">
                        ({{ infoDialog.currentIndex + 1 }}/{{ infoDialog.content.length }})
                    </span>
                </DialogTitle>
                <DialogDescription class="sr-only">查看商品管理功能说明</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground sm:space-y-3">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-0">
                    <p class="min-h-[80px] whitespace-pre-line leading-relaxed sm:min-h-0">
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

    <!-- 删除确认弹窗 -->
    <ConfirmDeleteDialog
        :open="deleteDialogOpen"
        :object-name="deletingProduct?.name ?? ''"
        object-label="商品"
        :description="deleteDialogDescription"
        :is-processing="deletingProductId !== '' || isBatchDeleting"
        @update:open="v => {
            deleteDialogOpen = v;
            if (!v) deleteMode = 'single';
        }"
        @confirm="doDelete"
    />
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

.field-fade-enter-active,
.field-fade-leave-active {
    transition: opacity 0.15s ease;
}
.field-fade-enter-from {
    opacity: 0;
}
.field-fade-leave-to {
    opacity: 0;
}
</style>
