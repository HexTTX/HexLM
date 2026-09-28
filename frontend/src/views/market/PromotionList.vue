/******************************************************************************
 *  File: frontend/src/views/market/PromotionList.vue
 *  Description: Vue component PromotionList for PromotionList, with script setup and template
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
import { ref, computed, nextTick, watch, onMounted, onUnmounted, type Component } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import ConfirmDeleteDialog from '@/components/ConfirmDeleteDialog.vue';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import {
    Tag, Plus, Edit, Trash2, Gift, Percent, Ticket,
    ChevronDown, Pause, Play, MoreHorizontal,
    Lightbulb, HelpCircle, ChevronLeft, ChevronRight, Package,
    RefreshCw, Copy, Shuffle
} from 'lucide-vue-next';
import { DropdownMenu, DropdownMenuCheckboxItem, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import type { Product } from '@/types/product';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import { useModuleGate } from '@/composables/useModuleGate';
import { useAdminViewport, WIDE_DESKTOP_VIEWPORT_QUERY } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';

const toast = useToast();
const appStore = useAppStore();
const { isWideDesktopViewport } = useAdminViewport();
const promotionListScrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.market_enabled || !app.promotion_enabled,
    configTab: 'trial'
});

interface Promotion {
    channel_id: string;
    app_id: string;
    name: string;
    description: string;
    banner: string;
    code: string;
    type: PromotionType;
    discount_type: DiscountType;
    discount_value: number;
    gift_time: number;
    gift_points: number;
    min_purchase: number;
    max_usage_total: number;
    max_usage_user: number;
    apply_to_products: string;
    apply_to_users: string;
    start_at: string;
    end_at: string;
    status: PromotionStatus;
    usage_count: number;
    total_saving: number;
    created_at: string;
    updated_at?: string;
}

const promotions = ref<Promotion[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);

const searchQuery = ref('');

type PromotionType = 'discount' | 'gift' | 'coupon' | 'bundle';
type PromotionStatus = 'draft' | 'active' | 'paused' | 'ended';
type DiscountType = '' | 'percent' | 'fixed';
type PromotionStatusFilter = 'all' | PromotionStatus;
type QueryParamValue = string | number | boolean | null | undefined;
type QueryParams = Record<string, QueryParamValue>;

const promotionCodeAlphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789';

const randomPromotionCodeIndex = (length: number): number => {
    const crypto = globalThis.crypto;
    if (!crypto?.getRandomValues) {
        throw new Error('安全随机源不可用');
    }

    const limit = Math.floor(256 / length) * length;
    const bytes = new Uint8Array(1);
    do {
        crypto.getRandomValues(bytes);
    } while (bytes[0]! >= limit);
    return bytes[0]! % length;
};

const pickPromotionCodeCharacter = (): string =>
    promotionCodeAlphabet.charAt(randomPromotionCodeIndex(promotionCodeAlphabet.length));

const statusFilter = ref<PromotionStatusFilter>('all');
const expandedMobilePromotionId = ref<string | null>(null);
const promotionDesktopGridContainerRef = ref<HTMLElement | null>(null);
const promotionDesktopGridStyle = ref<Record<string, string>>({});
let promotionDesktopGridObserver: ResizeObserver | null = null;
let promotionDesktopGridObservedTargets: HTMLElement[] = [];
let promotionDesktopGridFrame: number | null = null;

const hasWidePromotionDesktopViewport = () => isWideDesktopViewport.value || Boolean(window.matchMedia?.(WIDE_DESKTOP_VIEWPORT_QUERY).matches);

const toggleMobilePromotion = (promotionId: string) => {
    expandedMobilePromotionId.value = expandedMobilePromotionId.value === promotionId ? null : promotionId;
};

const isMobilePromotionExpanded = (promotionId: string) => expandedMobilePromotionId.value === promotionId;
const statusOptions: Array<{ value: PromotionStatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'active', label: '进行中' },
    { value: 'draft', label: '草稿' },
    { value: 'paused', label: '已暂停' },
    { value: 'ended', label: '已结束' },
];

const typeConfig: Record<PromotionType, { label: string; icon: Component; color: string; bg: string }> = {
    discount: { label: '限时折扣', icon: Percent, color: 'text-green-500', bg: 'bg-green-500/10' },
    gift: { label: '赠送活动', icon: Gift, color: 'text-blue-500', bg: 'bg-blue-500/10' },
    coupon: { label: '优惠代码', icon: Ticket, color: 'text-violet-500', bg: 'bg-violet-500/10' },
    bundle: { label: '组合活动', icon: Package, color: 'text-orange-500', bg: 'bg-orange-500/10' }
};

const promotionScopeConfig = (promotion: Promotion) => {
    const scope = promotion.apply_to_products?.trim();
    return !scope || scope === 'all'
        ? { label: '全场狂欢', color: 'text-[#c21f30]' }
        : { label: '部分商品', color: 'text-[#ed5126]' };
};

type PromotionProductScope = 'all' | 'partial';
const promotionProductScope = computed<PromotionProductScope>({
    get: () => {
        const scope = editingPromotion.value.apply_to_products?.trim();
        return !scope || scope === 'all' ? 'all' : 'partial';
    },
    set: scope => {
        if (scope === 'all') {
            editingPromotion.value.apply_to_products = 'all';
            return;
        }

        const currentScope = editingPromotion.value.apply_to_products?.trim();
        if (!currentScope || currentScope === 'all') {
            editingPromotion.value.apply_to_products = '[]';
        }
    }
});

const promotionProducts = ref<Product[]>([]);
const promotionProductsLoading = ref(false);
const promotionProductsError = ref('');
let promotionProductsLoadedAppId = '';

const parsePromotionProductIds = (value?: string) => {
    const scope = value?.trim();
    if (!scope || scope === 'all') return [];

    try {
        const parsed: unknown = JSON.parse(scope);
        return Array.isArray(parsed)
            ? parsed.filter((id): id is string => typeof id === 'string' && id.trim().length > 0)
            : [];
    } catch {
        return [];
    }
};

const selectedPromotionProductIds = computed<string[]>({
    get: () => parsePromotionProductIds(editingPromotion.value.apply_to_products),
    set: ids => {
        editingPromotion.value.apply_to_products = JSON.stringify(Array.from(new Set(ids)));
    }
});

const selectedPromotionProductNames = computed(() => {
    const productNames = new Map(promotionProducts.value.map(product => [product.id, product.name]));
    return selectedPromotionProductIds.value.map(id => productNames.get(id) || id);
});

const promotionProductSelectionLabel = computed(() => {
    const selectedIds = selectedPromotionProductIds.value;
    if (promotionProductsLoading.value) return '正在加载商品...';
    if (selectedIds.length === 0) return promotionProductsError.value ? '商品加载失败' : '请选择活动商品';

    const names = selectedPromotionProductNames.value;
    if (names.length <= 2) return names.join('、');
    return `${names.slice(0, 2).join('、')} 等 ${names.length} 个商品`;
});

const promotionProductLabel = (promotion: Promotion) => {
    const scope = promotion.apply_to_products?.trim();
    if (!scope || scope === 'all') return '全部商品';

    const ids = parsePromotionProductIds(scope);
    if (ids.length === 0) return '未选择商品';

    const productNames = new Map(promotionProducts.value.map(product => [product.id, product.name]));
    return ids.map(id => productNames.get(id) || id).join('#');
};

const statusConfig: Record<PromotionStatus, { label: string; color: string; bg: string }> = {
    draft: { label: '草稿', color: 'text-blue-500', bg: 'bg-blue-500/10' },
    active: { label: '进行中', color: 'text-green-500', bg: 'bg-green-500/10' },
    ended: { label: '已结束', color: 'text-muted-foreground', bg: 'bg-muted' },
    paused: { label: '已暂停', color: 'text-amber-500', bg: 'bg-amber-500/10' }
};

const filteredPromotions = computed(() => promotions.value);

const syncPromotionDesktopGrid = () => {
    if (typeof window === 'undefined' || !hasWidePromotionDesktopViewport() || !promotionDesktopGridContainerRef.value) {
        promotionDesktopGridStyle.value = {};
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) return;

    const listRect = promotionDesktopGridContainerRef.value.getBoundingClientRect();
    const firstDesktopCard = promotionDesktopGridContainerRef.value.querySelector<HTMLElement>('[data-testid="promotion-desktop-card"]');
    const gridRect = firstDesktopCard?.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    const controlsShareARow = Math.abs(searchRect.top - filterRect.top) <= 2;
    const contentRect = gridRect && gridRect.width > 0 ? gridRect : listRect;
    if (!controlsShareARow || contentRect.width === 0) return;

    const amountDivider = (searchRect.right + filterRect.left) / 2 - contentRect.left;
    const scopeWidth = 80;
    const typeWidth = 72;
    const ruleWidth = 150;
    const periodWidth = 190;
    const usageWidth = 84;
    const amountWidth = 104;
    const statusWidth = 76;
    const primaryWidth = amountDivider - scopeWidth - typeWidth - ruleWidth - periodWidth - usageWidth;
    const actionsWidth = contentRect.width - amountDivider - amountWidth - statusWidth;
    if (primaryWidth < 180 || actionsWidth < 84) return;

    const roundWidth = (width: number) => Math.round(width * 100) / 100;
    promotionDesktopGridStyle.value = {
        gridTemplateColumns: `${roundWidth(primaryWidth)}px ${scopeWidth}px ${typeWidth}px ${ruleWidth}px ${periodWidth}px ${usageWidth}px ${amountWidth}px ${statusWidth}px ${roundWidth(actionsWidth)}px`
    };
};

const schedulePromotionDesktopGridSync = () => {
    if (typeof window === 'undefined' || promotionDesktopGridFrame !== null) return;

    promotionDesktopGridFrame = window.requestAnimationFrame(() => {
        promotionDesktopGridFrame = null;
        syncPromotionDesktopGrid();
    });
};

const observePromotionDesktopGrid = () => {
    if (typeof window === 'undefined' || !hasWidePromotionDesktopViewport() || typeof ResizeObserver === 'undefined' || !promotionDesktopGridContainerRef.value) return;

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) return;

    const targets = [promotionDesktopGridContainerRef.value, searchField, filters];
    if (promotionDesktopGridObserver && targets.every(target => promotionDesktopGridObservedTargets.includes(target))) return;

    promotionDesktopGridObserver?.disconnect();
    promotionDesktopGridObservedTargets = targets;
    promotionDesktopGridObserver = new ResizeObserver(() => {
        syncPromotionDesktopGrid();
        schedulePromotionDesktopGridSync();
    });
    targets.forEach(target => promotionDesktopGridObserver?.observe(target));
};

const syncAndObservePromotionDesktopGrid = () => {
    observePromotionDesktopGrid();
    syncPromotionDesktopGrid();
    schedulePromotionDesktopGridSync();
};

const sortPromotions = (items: Promotion[]) => {
    return [...items].sort((left, right) => {
        return new Date(right.created_at).getTime() - new Date(left.created_at).getTime();
    });
};

const matchesCurrentFilters = (promotion: Promotion) => {
    if (appStore.currentAppId && promotion.app_id !== appStore.currentAppId) {
        return false;
    }
    if (statusFilter.value !== 'all' && promotion.status !== statusFilter.value) {
        return false;
    }

    const keyword = searchQuery.value.trim().toLowerCase();
    if (!keyword) {
        return true;
    }

    return [
        promotion.channel_id,
        promotion.name,
        promotion.description
    ].some(value => value.toLowerCase().includes(keyword));
};

const materializePromotion = (
    source: Partial<Promotion> | null | undefined,
    fallback: Partial<Promotion>,
) => {
    const candidate = { ...fallback, ...source };
    const now = new Date().toISOString();
    const channelId = typeof candidate.channel_id === 'string' ? candidate.channel_id : '';
    const appId = typeof candidate.app_id === 'string' ? candidate.app_id : appStore.currentAppId || '';
    const name = typeof candidate.name === 'string' ? candidate.name : '';

    if (!channelId || !appId || !name) {
        return null;
    }

    return {
        channel_id: channelId,
        app_id: appId,
        name,
        description: typeof candidate.description === 'string' ? candidate.description : '',
        banner: typeof candidate.banner === 'string' ? candidate.banner : '',
        code: typeof candidate.code === 'string' ? candidate.code : '',
        type: (candidate.type || 'discount') as PromotionType,
        discount_type: (candidate.discount_type || '') as DiscountType,
        discount_value: Number(candidate.discount_value || 0),
        gift_time: Number(candidate.gift_time || 0),
        gift_points: Number(candidate.gift_points || 0),
        min_purchase: Number(candidate.min_purchase || 0),
        max_usage_total: Number(candidate.max_usage_total || 0),
        max_usage_user: Number(candidate.max_usage_user || 0),
        apply_to_products: typeof candidate.apply_to_products === 'string' ? candidate.apply_to_products : 'all',
        apply_to_users: typeof candidate.apply_to_users === 'string' ? candidate.apply_to_users : 'all',
        start_at: typeof candidate.start_at === 'string' ? candidate.start_at : '',
        end_at: typeof candidate.end_at === 'string' ? candidate.end_at : '',
        status: (candidate.status || 'draft') as PromotionStatus,
        usage_count: Number(candidate.usage_count || 0),
        total_saving: Number(candidate.total_saving || 0),
        created_at: typeof candidate.created_at === 'string' ? candidate.created_at : now,
        updated_at: typeof candidate.updated_at === 'string' ? candidate.updated_at : now,
    } satisfies Promotion;
};

const syncPromotionInList = (promotion: Promotion) => {
    const existingIndex = promotions.value.findIndex(item => item.channel_id === promotion.channel_id);
    const nextPromotions = promotions.value.filter(item => item.channel_id !== promotion.channel_id);

    if (!matchesCurrentFilters(promotion)) {
        promotions.value = sortPromotions(nextPromotions);
        return;
    }

    if (existingIndex >= 0) {
        nextPromotions.splice(existingIndex, 0, promotion);
        promotions.value = nextPromotions;
        return;
    }

    promotions.value = sortPromotions([promotion, ...nextPromotions]);
};

const removePromotionFromList = (promotionId: string) => {
    promotions.value = promotions.value.filter(item => item.channel_id !== promotionId);
};






const loadPromotions = async (refresh = false) => {
    if (!appStore.currentAppId) {
        promotions.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    const hadCachedItems = promotions.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        promotions.value = [];
    }
    loadError.value = '';
    try {
        const params: QueryParams = { app_id: appStore.currentAppId };
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value;
        const res = await api.get('promotions', { params });
        promotions.value = res.data.items || res.data.data || [];
        return true;
    } catch (error: unknown) {
        loadError.value = getErrorMessage(error, '加载优惠活动失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
};


const refreshPromotions = async () => {
    const loaded = await loadPromotions(true);
    if (loaded) {
        toast.success('优惠活动已刷新');
    }
};

const loadPromotionProducts = async () => {
    const appId = appStore.currentAppId;
    if (!appId || promotionProductsLoading.value || promotionProductsLoadedAppId === appId) return;

    promotionProductsLoading.value = true;
    promotionProductsError.value = '';
    try {
        const pageSize = 100;
        const firstResponse = await api.get('/market/products', { params: { app_id: appId, page_size: pageSize } });
        const firstItems = Array.isArray(firstResponse.data?.items) ? firstResponse.data.items as Product[] : [];
        const reportedTotal = Number(firstResponse.data?.total);
        const total = Number.isFinite(reportedTotal) ? Math.max(reportedTotal, firstItems.length) : firstItems.length;
        const pageCount = Math.max(1, Math.ceil(total / pageSize));

        const remainingResponses = pageCount > 1
            ? await Promise.all(
                Array.from({ length: pageCount - 1 }, (_, index) => api.get('/market/products', {
                    params: { app_id: appId, page: index + 2, page_size: pageSize }
                }))
            )
            : [];
        promotionProducts.value = firstItems.concat(
            ...remainingResponses.map(response => Array.isArray(response.data?.items) ? response.data.items as Product[] : [])
        );
        promotionProductsLoadedAppId = appId;
    } catch (error: unknown) {
        promotionProducts.value = [];
        promotionProductsError.value = getErrorMessage(error, '加载商品列表失败，请稍后重试');
        toast.error(promotionProductsError.value);
    } finally {
        promotionProductsLoading.value = false;
    }
};

watch(() => appStore.currentAppId, () => {
    promotionProducts.value = [];
    promotionProductsError.value = '';
    promotionProductsLoadedAppId = '';
    checkModuleStatus();
    loadPromotions();
});

const debouncedLoadPromotions = useDebounceFn(() => {
    loadPromotions();
}, 300);

watch([statusFilter, searchQuery], () => {
    debouncedLoadPromotions();
});

watch(promotions, () => {
    void nextTick(syncAndObservePromotionDesktopGrid);
}, { flush: 'post' });

watch(isWideDesktopViewport, () => {
    void nextTick(syncAndObservePromotionDesktopGrid);
}, { flush: 'post' });

watch([moduleLoading, moduleDisabled], ([isLoading, isDisabled]) => {
    if (!isLoading && !isDisabled) {
        void nextTick(syncAndObservePromotionDesktopGrid);
    }
});

onMounted(() => {
    checkModuleStatus();
    loadPromotions();
    window.addEventListener('resize', syncAndObservePromotionDesktopGrid);
    void nextTick(syncAndObservePromotionDesktopGrid);
});

onUnmounted(() => {
    window.removeEventListener('resize', syncAndObservePromotionDesktopGrid);
    promotionDesktopGridObserver?.disconnect();
    promotionDesktopGridObserver = null;
    promotionDesktopGridObservedTargets = [];
    if (promotionDesktopGridFrame !== null) {
        window.cancelAnimationFrame(promotionDesktopGridFrame);
        promotionDesktopGridFrame = null;
    }
});

// 编辑弹窗
const editDialogOpen = ref(false);
const isNewPromotion = ref(false);
const editingPromotion = ref<Partial<Promotion>>({});
const expandedDesktopPromotionId = ref<string | null>(null);

watch([promotionProductScope, editDialogOpen], ([scope, open]) => {
    if (open && scope === 'partial') {
        void loadPromotionProducts();
    }
});

const handlePromotionProductMenuOpen = (open: boolean) => {
    if (open) {
        void loadPromotionProducts();
    }
};

const keepPromotionProductMenuOpen = (event: Event) => {
    event.preventDefault();
};

const togglePromotionProduct = (productId: string, checked: boolean) => {
    const nextIds = new Set(selectedPromotionProductIds.value);
    if (checked) {
        nextIds.add(productId);
    } else {
        nextIds.delete(productId);
    }
    selectedPromotionProductIds.value = Array.from(nextIds);
};

const handlePromotionProductChecked = (productId: string, checked: unknown) => {
    togglePromotionProduct(productId, checked === true);
};

const generatePromotionCode = () => {
    editingPromotion.value.code = Array.from({ length: 3 }, () =>
        Array.from({ length: 4 }, pickPromotionCodeCharacter).join('')
    ).join('-');
};

const copyPromotionCode = async () => {
    const code = editingPromotion.value.code?.trim();
    if (!code) return;

    try {
        await navigator.clipboard.writeText(code);
        toast.success('优惠代码已复制');
    } catch {
        toast.error('复制优惠代码失败');
    }
};

const toDateInputValue = (value?: string | null) => value ? value.slice(0, 10) : '';
const formatDateRange = (promotion: Promotion) => {
    const start = toDateInputValue(promotion.start_at) || '未设置';
    const end = toDateInputValue(promotion.end_at) || '不限';
    return `${start} ~ ${end}`;
};

const defaultPromotion = (): Partial<Promotion> => ({
    name: '',
    type: 'discount',
    status: 'draft',
    discount_type: 'percent',
    discount_value: 10,
    gift_time: 0,
    gift_points: 0,
    min_purchase: 0,
    max_usage_total: 0,
    max_usage_user: 1,
    apply_to_products: 'all',
    apply_to_users: 'all',
    start_at: new Date().toISOString().slice(0, 10),
    end_at: new Date(Date.now() + 30 * 24 * 60 * 60 * 1000).toISOString().slice(0, 10),
    description: '',
    banner: '',
    code: ''
});

const openEditDialog = (promotion?: Promotion) => {
    if (promotion) {
        editingPromotion.value = {
            ...JSON.parse(JSON.stringify(promotion)),
            start_at: toDateInputValue(promotion.start_at),
            end_at: toDateInputValue(promotion.end_at)
        };
        isNewPromotion.value = false;
    } else {
        editingPromotion.value = defaultPromotion();
        isNewPromotion.value = true;
    }
    editDialogOpen.value = true;
};

const toggleDesktopPromotion = (promotionId: string) => {
    const isExpanding = expandedDesktopPromotionId.value !== promotionId;
    expandedDesktopPromotionId.value = isExpanding ? promotionId : null;

    if (isExpanding) {
        const promotion = promotions.value.find(item => item.channel_id === promotionId);
        const scope = promotion?.apply_to_products?.trim();
        if (scope && scope !== 'all') {
            void loadPromotionProducts();
        }
    }
};

const buildPromotionPayload = (): Partial<Promotion> => ({
    app_id: appStore.currentAppId || '',
    name: editingPromotion.value.name || '',
    description: editingPromotion.value.description || '',
    banner: editingPromotion.value.banner || '',
    code: editingPromotion.value.type === 'coupon' ? (editingPromotion.value.code || '').trim() : '',
    type: (editingPromotion.value.type || 'discount') as PromotionType,
    discount_type: (editingPromotion.value.discount_type || '') as DiscountType,
    discount_value: Number(editingPromotion.value.discount_value || 0),
    gift_time: Number(editingPromotion.value.gift_time || 0),
    gift_points: Number(editingPromotion.value.gift_points || 0),
    min_purchase: Number(editingPromotion.value.min_purchase || 0),
    max_usage_total: Number(editingPromotion.value.max_usage_total || 0),
    max_usage_user: Number(editingPromotion.value.max_usage_user || 0),
    apply_to_products: editingPromotion.value.apply_to_products || 'all',
    apply_to_users: editingPromotion.value.apply_to_users || 'all',
    start_at: editingPromotion.value.start_at || '',
    end_at: editingPromotion.value.end_at || '',
    status: editingPromotion.value.status || 'draft'
});

const savePromotion = async () => {
    if (!editingPromotion.value.name) {
        toast.warning('请输入活动名称');
        return;
    }
    if (promotionProductScope.value === 'partial' && selectedPromotionProductIds.value.length === 0) {
        toast.warning('请选择至少一个活动商品');
        return;
    }
    try {
        const payload = buildPromotionPayload();
        if (isNewPromotion.value) {
            const res = await api.post('promotions', payload);
            const createdPromotion = materializePromotion(res.data as Partial<Promotion>, payload);
            if (createdPromotion) {
                syncPromotionInList(createdPromotion);
            } else {
                await loadPromotions(true);
            }
            toast.success('活动已创建');
        } else {
            // app_id identifies the target app for creation; the update endpoint
            // derives ownership from the authenticated promotion and rejects it.
            delete payload.app_id;
            const res = await api.put(`/promotions/${editingPromotion.value.channel_id}`, payload);
            const updatedPromotion = materializePromotion(res.data as Partial<Promotion>, {
                ...editingPromotion.value,
                ...payload
            });
            if (updatedPromotion) {
                syncPromotionInList(updatedPromotion);
            } else {
                await loadPromotions(true);
            }
            toast.success('活动已更新');
        }
        editDialogOpen.value = false;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '保存失败'));
    }
};

const togglingPromotionIds = ref<Set<string>>(new Set());

const toggleStatus = async (promotion: Promotion) => {
    if (togglingPromotionIds.value.has(promotion.channel_id)) return;
    togglingPromotionIds.value = new Set(togglingPromotionIds.value).add(promotion.channel_id);
    try {
        let newStatus = promotion.status;
        if (promotion.status === 'active') newStatus = 'paused';
        else if (promotion.status === 'paused') newStatus = 'active';
        else if (promotion.status === 'draft') newStatus = 'active';

        await api.put(`/promotions/${promotion.channel_id}/status`, { status: newStatus });
        syncPromotionInList({
            ...promotion,
            status: newStatus,
            updated_at: new Date().toISOString()
        });
        newStatus === 'active' ? toast.enabled('活动已启动') : toast.paused('活动已暂停');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '操作失败'));
    } finally {
        const next = new Set(togglingPromotionIds.value);
        next.delete(promotion.channel_id);
        togglingPromotionIds.value = next;
    }
};

const deletePromotion = async (promotion: Promotion) => {
    try {
        await api.delete(`/promotions/${promotion.channel_id}`);
        removePromotionFromList(promotion.channel_id);
        toast.deleted('活动已删除');
    } catch (error: unknown) {
        if (getErrorStatus(error) === 404) {
            await loadPromotions();
            toast.deleted('活动已不存在，列表已刷新');
            return;
        }
        toast.error(getErrorMessage(error, '删除失败'));
    }
};

// 删除确认弹窗
const deleteDialogOpen = ref(false);
const deletingPromotion = ref<Promotion | null>(null);
const deletingPromotionId = ref('');

const confirmDelete = (promotion: Promotion) => {
    deletingPromotion.value = promotion;
    deleteDialogOpen.value = true;
};

const doDelete = async () => {
    if (!deletingPromotion.value || deletingPromotionId.value) return;
    deletingPromotionId.value = deletingPromotion.value.channel_id;
    await deletePromotion(deletingPromotion.value);
    deletingPromotionId.value = '';
    deleteDialogOpen.value = false;
    deletingPromotion.value = null;
};

const formatMoney = (amount: number) => {
    if (amount >= 10000) return `¥${(amount / 10000).toFixed(1)}万`;
    return `¥${amount.toLocaleString()}`;
};

const getRuleText = (promotion: Promotion) => {
    switch (promotion.type) {
        case 'discount':
            if (promotion.discount_type === 'percent') {
                return promotion.min_purchase ? `满¥${promotion.min_purchase}减${promotion.discount_value}%` : `全场减${promotion.discount_value}%`;
            }
            if (promotion.discount_type === 'fixed') {
                return promotion.min_purchase ? `满¥${promotion.min_purchase}减¥${promotion.discount_value}` : `立减¥${promotion.discount_value}`;
            }
            return '折扣规则未配置';
        case 'coupon':
            return promotion.min_purchase ? `满¥${promotion.min_purchase}使用优惠代码` : '无门槛优惠代码';
        case 'gift':
            return `赠送 ${promotion.gift_time || 0} 分钟 / ${promotion.gift_points || 0} 点`;
        case 'bundle':
            return promotion.min_purchase ? `组合满¥${promotion.min_purchase}可用` : '组合商品优惠';
        default:
            return '';
    }
};

// 帮助信息
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '优惠活动说明',
        content: [
            '【限时折扣】\n设置特定时间段内的商品折扣，可设置最低消费门槛。',
            '【赠送活动】\n按消费门槛赠送时长或点数，适合提升用户充值意愿。',
            '【优惠代码】\n配置固定金额或百分比优惠，可限制总使用次数和单用户次数。',
            '【组合活动】\n用于组合商品促销，可设置最低消费门槛和优惠值。'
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
        title="优惠活动已禁用"
        description="当前应用的优惠活动功能未启用。如需使用此功能，请前往应用配置中开启「商城」和「优惠活动」选项。"
        @configure="goToAppConfig"
    />

    <!-- 正常内容 -->
    <div v-else data-testid="promotion-list-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <Teleport v-if="hasAppFilterActions" to="#app-filter-actions" defer>
            <TooltipButton
                v-if="appStore.currentAppId"
                data-testid="promotion-mobile-create-button"
                label="创建"
                variant="default"
                size="icon"
                class="h-8 w-8 !flex-none sm:hidden"
                @click="openEditDialog()"
            >
                <Plus class="w-3.5 h-3.5" />
            </TooltipButton>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton label="优惠活动说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">优惠活动说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="promotion-list-header-refresh" label="刷新优惠活动" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshPromotions">
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || !appStore.currentAppId" @click="refreshPromotions">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <Teleport to="#page-header-actions" defer>
            <div class="flex items-center gap-2">
                <Button
                    v-if="appStore.currentAppId"
                    data-testid="promotion-desktop-create-button"
                    size="sm"
                    class="hidden h-8 text-xs sm:inline-flex"
                    @click="openEditDialog()"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 创建
                </Button>
            </div>
        </Teleport>

        <!-- 搜索和筛选 -->
        <ListSearchToolbar
            v-model="searchQuery"
            search-id="promotion-search"
            search-label="搜索促销活动"
            search-placeholder="搜索活动名称、描述或活动ID..."
            :disabled="!appStore.currentAppId"
            filter-variant="tabs"
            mobile-inline-controls
        >
            <template #filters>
                <Label id="promotion-status-filter-label" for="promotion-status-filter" class="sr-only">筛选活动状态</Label>
                <Select id="promotion-status-filter" :model-value="statusFilter" @update:model-value="value => statusFilter = value as PromotionStatusFilter">
                    <SelectTrigger
                        id="promotion-status-filter-trigger"
                        aria-labelledby="promotion-status-filter-label"
                        data-testid="promotion-status-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-label="筛选活动状态"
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
                    ariaLabel="筛选活动状态"
                    test-id="promotion-status-filter-tabs"
                    option-test-id-prefix="promotion-status-filter-chip"
                    class="hidden sm:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => statusFilter = value as PromotionStatusFilter"
                />
            </template>
        </ListSearchToolbar>

        <div
            :ref="promotionListScrollbarAlignment.setScrollContainer"
            data-testid="promotion-list-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
        <div :ref="promotionListScrollbarAlignment.setContentContainer" data-testid="promotion-list-content" class="space-y-3 md:space-y-4">
        <ListLoadingState v-if="loading" />

        <ListEmptyState v-else-if="!appStore.currentAppId" :icon="Tag" message="暂无优惠活动，请先创建应用" compact />

        <ListErrorState
            v-else-if="loadError && filteredPromotions.length === 0"
            title="优惠活动暂时不可用"
            :message="loadError"
            @retry="loadPromotions"
        />

        <!-- 活动列表 -->
        <div v-else-if="filteredPromotions.length > 0" class="space-y-4">
            <StaleDataAlert
                v-if="loadError"
                title="当前显示的是上次成功加载的优惠活动"
                :message="loadError"
                @retry="refreshPromotions"
            />

            <div ref="promotionDesktopGridContainerRef" data-testid="promotion-desktop-grid-container" class="space-y-3">
            <Card v-for="promotion in filteredPromotions" :key="promotion.channel_id"
                data-testid="promotion-mobile-card"
                :class="cn(
                    'app-content-panel overflow-hidden shadow-none border-muted transition-all duration-200 cursor-pointer',
                    'hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 hover:scale-[1.005]',
                    promotion.status === 'ended' && 'opacity-50'
                )"
                :aria-expanded="isMobilePromotionExpanded(promotion.channel_id)"
                @click="toggleMobilePromotion(promotion.channel_id)">
                <CardContent class="p-4 sm:px-4 sm:py-3">
                    <div class="space-y-3 sm:hidden">
                        <div class="flex min-w-0 items-start gap-3">
                            <div :class="cn('shrink-0 p-2 rounded-lg', typeConfig[promotion.type].bg)">
                                <component :is="typeConfig[promotion.type].icon" :class="cn('w-5 h-5', typeConfig[promotion.type].color)" />
                            </div>
                            <div class="min-w-0 flex-1">
                                <div class="flex min-w-0 items-center gap-2">
                                    <h3 class="min-w-0 truncate font-bold">{{ promotion.name }}</h3>
                                    <Badge :class="cn('h-5 shrink-0 text-[10px]', statusConfig[promotion.status].bg, statusConfig[promotion.status].color)">{{ statusConfig[promotion.status].label }}</Badge>
                                </div>
                                <p class="mt-1 truncate text-xs text-muted-foreground">{{ promotion.description }}</p>
                            </div>
                            <div data-testid="promotion-mobile-actions" class="shrink-0" @click.stop>
                                <DropdownMenu>
                                    <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8"><MoreHorizontal class="w-4 h-4" /></TooltipDropdownMenuTriggerButton>
                                    <DropdownMenuContent align="end">
                                        <DropdownMenuItem @click="openEditDialog(promotion)"><Edit class="w-4 h-4 mr-2" /> 编辑</DropdownMenuItem>
                                        <DropdownMenuItem v-if="promotion.status !== 'ended'" :disabled="togglingPromotionIds.has(promotion.channel_id)" @click="toggleStatus(promotion)"><component :is="promotion.status === 'active' ? Pause : Play" class="w-4 h-4 mr-2" /> {{ promotion.status === 'active' ? '暂停' : '启动' }}</DropdownMenuItem>
                                        <DropdownMenuItem @click="confirmDelete(promotion)" class="text-destructive"><Trash2 class="w-4 h-4 mr-2" /> 删除</DropdownMenuItem>
                                    </DropdownMenuContent>
                                </DropdownMenu>
                            </div>
                        </div>
                        <div data-testid="promotion-mobile-summary" class="space-y-2 rounded-md border border-border/50 bg-background/70 p-2.5 text-xs">
                            <div class="flex items-center justify-between gap-2"><Badge :class="cn('h-5 text-[10px]', typeConfig[promotion.type].bg, typeConfig[promotion.type].color)">{{ typeConfig[promotion.type].label }}</Badge><span class="min-w-0 truncate text-right font-medium text-primary">{{ getRuleText(promotion) }}</span></div>
                            <div class="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)] gap-3 text-muted-foreground"><span class="flex min-w-0 justify-between gap-2"><span class="truncate">使用次数</span><b class="shrink-0 text-foreground">{{ (promotion.usage_count || 0).toLocaleString() }}</b></span><span class="flex min-w-0 justify-between gap-2"><span class="truncate">优惠金额</span><b class="shrink-0 text-amber-600">{{ formatMoney(promotion.total_saving || 0) }}</b></span></div>
                        </div>
                        <div v-if="isMobilePromotionExpanded(promotion.channel_id)" data-testid="promotion-mobile-details" class="space-y-1.5 rounded-md bg-background/35 px-2.5 py-2 text-xs text-muted-foreground"><p class="break-words">{{ promotion.description }}</p><p class="truncate">时间 {{ formatDateRange(promotion) }}</p><p>总次数 {{ promotion.max_usage_total || '不限' }}</p></div>
                    </div>
                    <div
                        data-testid="promotion-desktop-card"
                        :aria-expanded="expandedDesktopPromotionId === promotion.channel_id"
                        :style="promotionDesktopGridStyle"
                        :class="cn('group hidden cursor-pointer items-center transition-colors hover:bg-muted/30 sm:grid sm:grid-cols-[minmax(0,1.5fr)_80px_72px_minmax(150px,.85fr)_minmax(190px,.9fr)_84px_104px_76px_112px] sm:rounded-lg sm:py-0', promotion.status === 'ended' && 'opacity-50')"
                        @click.stop="toggleDesktopPromotion(promotion.channel_id)"
                    >
                        <div data-testid="promotion-desktop-primary" class="min-w-0 px-3 py-2">
                            <div class="flex min-w-0 items-center gap-2">
                                <p class="truncate text-sm font-semibold text-foreground">{{ promotion.name }}</p>
                            </div>
                            <p class="mt-0.5 truncate text-[10px] text-muted-foreground">{{ promotion.description || '未填写活动说明' }}</p>
                        </div>
                        <div data-testid="promotion-desktop-scope" class="flex min-w-0 self-stretch items-center justify-center border-l border-border/60 px-1 py-2 text-center">
                            <span :class="cn('truncate text-[10px] font-semibold', promotionScopeConfig(promotion).color)">{{ promotionScopeConfig(promotion).label }}</span>
                        </div>
                        <div data-testid="promotion-desktop-type" class="flex min-w-0 items-center justify-center border-l border-border/60 px-1 py-2 text-center">
                            <Badge :class="cn('h-5 max-w-full truncate px-1.5 text-[10px]', typeConfig[promotion.type].bg, typeConfig[promotion.type].color)">{{ typeConfig[promotion.type].label }}</Badge>
                        </div>
                        <div data-testid="promotion-desktop-rule" class="min-w-0 border-l border-border/60 px-2 py-2 text-center text-xs text-muted-foreground">
                            <p class="truncate font-medium text-foreground">{{ getRuleText(promotion) }}</p>
                            <p class="mt-0.5 truncate text-[10px]">{{ typeConfig[promotion.type].label }}</p>
                        </div>
                        <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center text-xs text-muted-foreground">
                            <p class="truncate">{{ formatDateRange(promotion) }}</p>
                            <p class="mt-0.5 text-[10px]">活动周期</p>
                        </div>
                        <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center">
                            <p class="truncate text-sm font-semibold text-foreground">{{ (promotion.usage_count || 0).toLocaleString() }}</p>
                            <p class="truncate text-[10px] text-muted-foreground">上限 {{ promotion.max_usage_total || '不限' }}</p>
                        </div>
                        <div data-testid="promotion-desktop-amount" class="min-w-0 border-l border-border/60 px-2 py-2 text-center">
                            <p class="truncate text-sm font-semibold text-foreground">{{ formatMoney(promotion.total_saving || 0) }}</p>
                            <p class="text-[10px] text-muted-foreground">优惠金额</p>
                        </div>
                        <div class="flex min-w-0 items-center justify-center border-l border-border/60 py-2">
                            <Badge :class="cn('h-5 shrink-0 text-[10px]', statusConfig[promotion.status].bg, statusConfig[promotion.status].color)">{{ statusConfig[promotion.status].label }}</Badge>
                        </div>
                        <div data-testid="promotion-desktop-actions" class="flex shrink-0 items-center justify-end gap-1 border-l border-border px-2 py-2" @click.stop>
                                <DropdownMenu>
                                    <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8">
                                        <MoreHorizontal class="w-4 h-4" />
                                    </TooltipDropdownMenuTriggerButton>
                                    <DropdownMenuContent align="end">
                                        <DropdownMenuItem @click="openEditDialog(promotion)">
                                            <Edit class="w-4 h-4 mr-2" /> 编辑
                                        </DropdownMenuItem>
                                        <DropdownMenuItem v-if="promotion.status !== 'ended'" :disabled="togglingPromotionIds.has(promotion.channel_id)" @click="toggleStatus(promotion)">
                                            <component :is="promotion.status === 'active' ? Pause : Play" class="w-4 h-4 mr-2" />
                                            {{ promotion.status === 'active' ? '暂停' : '启动' }}
                                        </DropdownMenuItem>
                                        <DropdownMenuItem @click="confirmDelete(promotion)" class="text-destructive">
                                            <Trash2 class="w-4 h-4 mr-2" /> 删除
                                        </DropdownMenuItem>
                                    </DropdownMenuContent>
                                </DropdownMenu>
                            <TooltipButton :label="expandedDesktopPromotionId === promotion.channel_id ? '收起详情' : '展开详情'" variant="ghost" size="icon" class="h-8 w-8" @click="toggleDesktopPromotion(promotion.channel_id)">
                                <ChevronDown :class="cn('h-4 w-4 transition-transform', expandedDesktopPromotionId === promotion.channel_id && 'rotate-180')" />
                            </TooltipButton>
                        </div>
                        <div v-if="expandedDesktopPromotionId === promotion.channel_id" data-testid="promotion-desktop-details" :style="promotionDesktopGridStyle" class="col-span-full hidden border-t border-border/60 bg-muted/10 py-2 text-xs text-muted-foreground sm:grid sm:grid-cols-[minmax(0,1.5fr)_80px_72px_minmax(150px,.85fr)_minmax(190px,.9fr)_84px_104px_76px_112px]">
                            <p class="min-w-0 truncate px-3"><span class="mr-1 text-muted-foreground/70">活动 ID</span>{{ promotion.channel_id }}</p>
                            <p data-testid="promotion-desktop-min-purchase" class="col-span-2 min-w-0 truncate px-2 text-center"><span class="mr-1 text-muted-foreground/70">最低消费</span>{{ formatMoney(promotion.min_purchase || 0) }}</p>
                            <p class="min-w-0 truncate px-2 text-center"><span class="mr-1 text-muted-foreground/70">总次数</span>{{ promotion.max_usage_total || '不限' }}</p>
                            <p class="min-w-0 truncate px-2 text-center"><span class="mr-1 text-muted-foreground/70">每人</span>{{ promotion.max_usage_user || '不限' }}</p>
                            <p data-testid="promotion-desktop-products" class="col-span-3 min-w-0 truncate px-2 text-center">{{ promotionProductLabel(promotion) }}</p>
                            <div aria-hidden="true" />
                        </div>
                    </div>
                </CardContent>
            </Card>
            </div>
        </div>

        <!-- 空状态 -->
        <ListEmptyState v-else :icon="Tag" message="暂无优惠活动" compact />
        </div>
        </div>
    </div>

    <!-- 编辑活动弹窗 -->
    <Dialog :open="editDialogOpen" @update:open="v => editDialogOpen = v">
        <DialogContent data-testid="market-promotion-edit-dialog" :show-close="false" class="max-w-[620px] max-sm:grid-rows-[auto_minmax(0,1fr)_auto] max-sm:gap-3 max-sm:overflow-hidden max-sm:p-3 sm:max-w-[580px] sm:gap-4">
            <DialogHeaderRow test-id="market-promotion-edit" :icon="Tag" :title="isNewPromotion ? '创建活动' : '编辑活动'" description="设置活动商品、优惠规则和起止时间" class="pr-1" />
            <div data-testid="market-promotion-edit-scroll-area" class="max-h-[72vh] min-h-0 space-y-3 overflow-y-auto pr-1 max-sm:max-h-none max-sm:space-y-2 sm:max-h-[66vh]">
                <div data-testid="market-promotion-edit-basic-panel" class="rounded-lg border border-border/60 bg-muted/10 p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-0">
                    <div class="space-y-3">
                        <div data-testid="market-promotion-edit-header-fields" class="grid grid-cols-1 gap-2 sm:grid-cols-[minmax(0,1fr)_140px_140px]">
                            <div class="space-y-1.5">
                                <Label for="market-promotion-name" class="block text-xs font-bold opacity-70 uppercase">活动名称</Label>
                                <Input id="market-promotion-name" v-model="editingPromotion.name" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" placeholder="输入活动名称..." />
                            </div>
                            <div class="space-y-1.5">
                                <Label id="market-promotion-apply-products-label" for="market-promotion-apply-products" class="block text-xs font-bold opacity-70 uppercase">活动商品</Label>
                                <Select id="market-promotion-apply-products" v-model="promotionProductScope">
                                    <SelectTrigger id="market-promotion-apply-products-trigger" aria-labelledby="market-promotion-apply-products-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="all">全场狂欢</SelectItem>
                                        <SelectItem value="partial">部分商品</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div class="space-y-1.5">
                                <Label id="market-promotion-type-label" for="market-promotion-type" class="block text-xs font-bold opacity-70 uppercase">活动类型</Label>
                                <Select id="market-promotion-type" v-model="editingPromotion.type">
                                    <SelectTrigger id="market-promotion-type-trigger" aria-labelledby="market-promotion-type-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="discount">限时折扣</SelectItem>
                                        <SelectItem value="gift">赠送活动</SelectItem>
                                        <SelectItem value="coupon">优惠代码</SelectItem>
                                        <SelectItem value="bundle">组合活动</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                        </div>
                        <div data-testid="market-promotion-edit-basic-fields" class="space-y-2">
                            <div data-testid="market-promotion-edit-usage-fields" :class="['grid grid-cols-1 gap-2', promotionProductScope === 'partial' ? 'sm:grid-cols-3' : 'sm:grid-cols-2']">
                                <div class="space-y-1.5">
                                    <Label for="market-promotion-max-usage-total" class="block text-xs font-bold opacity-70 uppercase">总次数</Label>
                                    <Input id="market-promotion-max-usage-total" type="number" v-model.number="editingPromotion.max_usage_total" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" placeholder="0为不限" />
                                </div>
                                <div class="space-y-1.5">
                                    <Label for="market-promotion-max-usage-user" class="block text-xs font-bold opacity-70 uppercase">每人次数</Label>
                                    <Input id="market-promotion-max-usage-user" type="number" v-model.number="editingPromotion.max_usage_user" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" placeholder="0为不限" />
                                </div>
                                <div v-if="promotionProductScope === 'partial'" class="space-y-1.5">
                                    <Label id="market-promotion-selected-products-label" for="market-promotion-selected-products" class="block text-xs font-bold opacity-70 uppercase">活动商品</Label>
                                    <DropdownMenu @update:open="handlePromotionProductMenuOpen">
                                        <DropdownMenuTrigger as-child>
                                            <button id="market-promotion-selected-products" type="button" :aria-labelledby="'market-promotion-selected-products-label'" :class="['flex h-9 w-full min-w-0 items-center justify-between gap-2 rounded-md border px-3 text-left text-sm sm:h-8', dialogSelectTriggerClass]">
                                                <span class="min-w-0 truncate">{{ promotionProductSelectionLabel }}</span>
                                                <ChevronDown class="h-4 w-4 shrink-0 opacity-60" />
                                            </button>
                                        </DropdownMenuTrigger>
                                        <DropdownMenuContent data-testid="market-promotion-selected-products-menu" align="start" class="max-h-64 min-w-0 w-[--reka-dropdown-menu-trigger-width] max-w-[calc(100vw-2rem)] overflow-y-auto">
                                            <div v-if="promotionProductsLoading" class="px-3 py-2 text-xs text-muted-foreground">正在加载商品...</div>
                                            <div v-else-if="promotionProductsError" class="px-3 py-2 text-xs text-destructive">{{ promotionProductsError }}</div>
                                            <div v-else-if="promotionProducts.length === 0" class="px-3 py-2 text-xs text-muted-foreground">暂无可选商品</div>
                                            <template v-else>
                                                <DropdownMenuCheckboxItem
                                                    v-for="product in promotionProducts"
                                                    :key="product.id"
                                                    :model-value="selectedPromotionProductIds.includes(product.id)"
                                                    class="min-w-0"
                                                    @select="keepPromotionProductMenuOpen"
                                                    @update:model-value="handlePromotionProductChecked(product.id, $event)"
                                                >
                                                    <span class="min-w-0 truncate">{{ product.name }}</span>
                                                </DropdownMenuCheckboxItem>
                                            </template>
                                        </DropdownMenuContent>
                                    </DropdownMenu>
                                </div>
                            </div>
                        </div>
                    </div>
                </div>

                <div data-testid="market-promotion-edit-rules-panel" class="rounded-lg border border-border/60 bg-muted/10 p-3 sm:rounded-none sm:border-t-0 sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0">

                    <div v-if="editingPromotion.type === 'discount' || editingPromotion.type === 'coupon' || editingPromotion.type === 'bundle'" data-testid="market-promotion-edit-rules" class="grid grid-cols-2 gap-2 sm:grid-cols-3">
                        <div v-if="editingPromotion.type === 'coupon'" class="col-span-2 space-y-1.5 sm:col-span-3">
                            <Label for="market-promotion-code" class="block text-xs font-bold uppercase opacity-70">商城优惠代码</Label>
                            <div class="flex items-center gap-2">
                                <Input id="market-promotion-code" v-model="editingPromotion.code" class="h-9 min-w-0 flex-1 rounded-md font-mono sm:h-8" placeholder="游客结算时可输入的代码" maxlength="64" autocomplete="off" />
                                <TooltipButton
                                    data-testid="market-promotion-code-randomize"
                                    label="随机生成"
                                    variant="outline"
                                    size="icon"
                                    class="h-9 w-9 shrink-0 sm:h-8 sm:w-8"
                                    @click="generatePromotionCode"
                                >
                                    <Shuffle class="h-4 w-4" />
                                </TooltipButton>
                                <TooltipButton
                                    data-testid="market-promotion-code-copy"
                                    label="复制优惠代码"
                                    variant="outline"
                                    size="icon"
                                    class="h-9 w-9 shrink-0 sm:h-8 sm:w-8"
                                    :disabled="!editingPromotion.code?.trim()"
                                    @click="copyPromotionCode"
                                >
                                    <Copy class="h-4 w-4" />
                                </TooltipButton>
                            </div>
                        </div>
                        <div class="space-y-1.5">
                            <Label id="market-promotion-discount-type-label" for="market-promotion-discount-type" class="block text-xs font-bold opacity-70 uppercase">优惠类型</Label>
                            <Select id="market-promotion-discount-type" v-model="editingPromotion.discount_type">
                                <SelectTrigger id="market-promotion-discount-type-trigger" aria-labelledby="market-promotion-discount-type-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="percent">百分比</SelectItem>
                                    <SelectItem value="fixed">固定金额</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <div class="space-y-1.5">
                            <Label for="market-promotion-discount-value" class="block text-xs font-bold opacity-70 uppercase">优惠值</Label>
                            <Input id="market-promotion-discount-value" type="number" v-model.number="editingPromotion.discount_value" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" placeholder="百分比或金额" />
                        </div>
                        <div class="space-y-1.5 max-sm:col-span-2">
                            <Label for="market-promotion-discount-min-purchase" class="block text-xs font-bold opacity-70 uppercase">最低消费 (¥)</Label>
                            <Input id="market-promotion-discount-min-purchase" type="number" v-model.number="editingPromotion.min_purchase" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" placeholder="0为不限" />
                        </div>
                    </div>

                    <div v-else data-testid="market-promotion-edit-rules" class="grid grid-cols-2 gap-2 sm:grid-cols-3">
                        <div class="space-y-1.5">
                            <Label for="market-promotion-gift-time" class="block text-xs font-bold opacity-70 uppercase">赠送分钟</Label>
                            <Input id="market-promotion-gift-time" type="number" v-model.number="editingPromotion.gift_time" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="market-promotion-gift-points" class="block text-xs font-bold opacity-70 uppercase">赠送点数</Label>
                            <Input id="market-promotion-gift-points" type="number" v-model.number="editingPromotion.gift_points" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5 max-sm:col-span-2">
                            <Label for="market-promotion-gift-min-purchase" class="block text-xs font-bold opacity-70 uppercase">最低消费 (¥)</Label>
                            <Input id="market-promotion-gift-min-purchase" type="number" v-model.number="editingPromotion.min_purchase" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" placeholder="0为不限" />
                        </div>
                    </div>

                    <div data-testid="market-promotion-edit-date-fields" class="mt-2 grid grid-cols-2 gap-2 border-t border-border/60 pt-3 sm:pt-2">
                        <div class="space-y-1.5">
                            <Label for="market-promotion-start-at" class="block text-xs font-bold opacity-70 uppercase">开始时间</Label>
                            <Input id="market-promotion-start-at" type="date" v-model="editingPromotion.start_at" :class="['promotion-date-input h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="market-promotion-end-at" class="block text-xs font-bold opacity-70 uppercase">结束时间</Label>
                            <Input id="market-promotion-end-at" type="date" v-model="editingPromotion.end_at" :class="['promotion-date-input h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" />
                        </div>
                    </div>
                </div>

                <div data-testid="market-promotion-edit-description-panel" class="rounded-lg border border-border/60 bg-muted/10 p-3 sm:rounded-none sm:border-t-0 sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-3">
                    <Label for="market-promotion-description" class="sr-only">活动描述</Label>
                    <Textarea id="market-promotion-description" v-model="editingPromotion.description" rows="3" :class="['w-full min-w-0 rounded-md', dialogTextareaClass]" placeholder="简短描述活动内容..." />
                </div>
            </div>
            <DialogFooter data-testid="market-promotion-edit-footer" class="shrink-0 max-sm:flex-row max-sm:justify-between max-sm:gap-3">
                <Button variant="outline" class="max-sm:order-2 max-sm:flex-1 sm:h-8 sm:px-3 sm:py-0" @click="editDialogOpen = false">取消</Button>
                <Button class="max-sm:order-1 max-sm:flex-1 sm:h-8 sm:px-3 sm:py-0" @click="savePromotion">保存</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 删除确认弹窗 -->
    <ConfirmDeleteDialog
        :open="deleteDialogOpen"
        :object-name="deletingPromotion?.name ?? ''"
        object-label="活动"
        :is-processing="deletingPromotionId !== ''"
        @update:open="v => deleteDialogOpen = v"
        @confirm="doDelete"
    />

    <!-- 帮助弹窗 -->
    <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
        <DialogContent class="max-w-[620px] sm:max-w-[500px] sm:gap-4">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ infoDialog.title }}
                    <span v-if="infoDialog.paged" class="ml-2 text-xs text-muted-foreground font-normal">
                        ({{ infoDialog.currentIndex + 1 }}/{{ infoDialog.content.length }})
                    </span>
                </DialogTitle>
                <DialogDescription class="sr-only">查看优惠活动功能说明</DialogDescription>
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
</template>


<style>
input.promotion-date-input[type="date"] {
    color-scheme: light dark;
}

input.promotion-date-input[type="date"]::-webkit-calendar-picker-indicator {
    cursor: pointer;
    opacity: 0.72;
}

input.promotion-date-input[type="date"]::-webkit-calendar-picker-indicator:hover {
    opacity: 1;
}
</style>
