<script setup lang="ts">
import { ref, computed, onMounted } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { publicApi } from '@/lib/axios';
import { useSafeTimers, type SafeIntervalHandle } from '@/composables/useSafeTimers';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from '@/components/ui/dialog';
import {
    Hexagon, Loader2, CreditCard, Wallet, QrCode, CheckCircle,
    Clock, Tag, Zap, Shield, Gift, Sparkles, AlertCircle
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import { useThemePalette, type ThemeSurface } from '@/composables/useThemePalette';
import { useAppearancePreferences } from '@/composables/useAppearancePreferences';
import type { Component } from 'vue';

interface ShopProduct {
    id: string;
    name: string;
    description?: string;
    price: number;
    original_price: number;
    time_value: number;
    points_value: number;
    sold: number;
    has_discount?: boolean;
}

interface PaymentChannel {
    id: string;
    code: string;
    name: string;
    latency_ms: number;
    min_amount?: string;
    max_amount?: string;
    daily_limit?: string;
}

interface ShopPromotion {
    id: string;
    name: string;
    description?: string;
    min_purchase: number;
    discount_type: 'percent' | 'amount';
    discount_value: number;
    end_at?: string;
}

interface ShopOrderInfo {
    order_no: string;
    status?: 'pending' | 'paid' | 'completed' | 'cancelled';
    total_amount: number;
    qr_code?: string;
    pay_url?: string;
}

interface ShopProductsResponse {
    app_name?: string;
    products?: ShopProduct[];
}

interface ShopChannelsResponse {
    channels?: PaymentChannel[];
}

interface ShopPromotionsResponse {
    promotions?: ShopPromotion[];
}

const route = useRoute();
const router = useRouter();
const shopSurface: ThemeSurface = 'admin-shop';
useThemePalette(shopSurface);
useAppearancePreferences(shopSurface);
const { setSafeInterval, clearSafeInterval } = useSafeTimers();

// 浮动几何图形
const shapes = ref<Array<{ id: number; x: number; y: number; size: number; delay: number; duration: number; rotation: number }>>([]);

// 状态
const loading = ref(true);
const error = ref('');
const appInfo = ref<{ name: string } | null>(null);
const products = ref<ShopProduct[]>([]);
const channels = ref<PaymentChannel[]>([]);
const promotions = ref<ShopPromotion[]>([]);

// 选中的商品和支付方式
const selectedProduct = ref<ShopProduct | null>(null);
const selectedChannel = ref<PaymentChannel | null>(null);
const selectedPromotion = ref<ShopPromotion | null>(null);

// 订单创建
const creating = ref(false);
const orderDialogOpen = ref(false);
const orderInfo = ref<ShopOrderInfo | null>(null);
const qrCodeUrl = ref('');

// 轮询订单状态
let pollingTimer: SafeIntervalHandle | null = null;
let countdownTimer: SafeIntervalHandle | null = null;

const shopKey = computed(() => route.params.shopKey as string || route.query.shop_key as string || '');
const legacyAppId = computed(() => route.query.app_id as string || route.params.appId as string || '');
const shopQuery = computed(() => {
    if (shopKey.value) return `shop_key=${encodeURIComponent(shopKey.value)}`;
    if (legacyAppId.value) return `app_id=${encodeURIComponent(legacyAppId.value)}`;
    return '';
});

// 是否可以购买
const canPurchase = computed(() => Boolean(selectedProduct.value && selectedChannel.value));

// 加载数据
const loadData = async () => {
    if (!shopQuery.value) {
        error.value = '缺少应用参数';
        loading.value = false;
        return;
    }

    try {
        // 并行加载商品、支付渠道、优惠活动
        const [productsRes, channelsRes, promotionsRes] = await Promise.all([
            publicApi.get<ShopProductsResponse>(`/api/shop/products?${shopQuery.value}`, { timeout: 15000 }),
            publicApi.get<ShopChannelsResponse>(`/api/shop/channels?${shopQuery.value}`, { timeout: 15000 }),
            publicApi.get<ShopPromotionsResponse>(`/api/shop/promotions?${shopQuery.value}`, { timeout: 15000 }),
        ]);

        appInfo.value = { name: productsRes.data.app_name || '商品购买' };
        products.value = productsRes.data.products || [];
        channels.value = channelsRes.data.channels || [];
        promotions.value = promotionsRes.data.promotions || [];

        // 默认选中第一个商品
        const firstProduct = products.value[0];
        if (firstProduct) {
            selectProduct(firstProduct);
        }

        // 默认选中第一个支付渠道
        const firstChannel = channels.value[0];
        if (firstChannel) {
            selectChannel(firstChannel);
        }
    } catch (err: unknown) {
        console.error('加载数据失败', err);
        const status = getErrorStatus(err);
        if (status === 403) {
            error.value = getErrorMessage(err, '商城功能未启用');
        } else if (status === 404) {
            error.value = '应用不存在';
        } else {
            error.value = '加载失败，请稍后重试';
        }
    } finally {
        loading.value = false;
    }
};

// 选择商品
const selectProduct = (product: ShopProduct) => {
    selectedProduct.value = product;
    
    // 检查是否有适用的优惠活动
    const applicablePromo = promotions.value.find((p) => {
        if (p.min_purchase > 0 && product.price < p.min_purchase) return false;
        return true;
    });
    selectedPromotion.value = applicablePromo || null;
};

// 选择支付渠道
const selectChannel = (channel: PaymentChannel) => {
    selectedChannel.value = channel;
};

// 创建订单
const createOrder = async () => {
    if (!canPurchase.value || creating.value) return;
    const product = selectedProduct.value;
    const channel = selectedChannel.value;
    if (!product || !channel) return;

    creating.value = true;
    try {
        const res = await publicApi.post<ShopOrderInfo>('/api/shop/orders', {
            ...(shopKey.value ? { shop_key: shopKey.value } : { app_id: legacyAppId.value }),
            product_id: product.id,
            payment_code: channel.id,
            promotion_id: selectedPromotion.value?.id || '',
            return_url: window.location.origin + '/shop/result',
        }, { timeout: 15000 });

        orderInfo.value = res.data;
        
        // 如果有二维码，显示支付弹窗
        if (res.data.qr_code) {
            qrCodeUrl.value = res.data.qr_code;
            orderDialogOpen.value = true;
            startPolling(res.data.order_no);
        } else if (res.data.pay_url) {
            // H5支付，跳转
            window.location.href = res.data.pay_url;
        }
    } catch (error: unknown) {
        alert(getErrorMessage(error, '创建订单失败'));
    } finally {
        creating.value = false;
    }
};

// 轮询订单状态
const startPolling = (orderNo: string) => {
    stopPolling();
    pollingTimer = setSafeInterval(async () => {
        try {
            const res = await publicApi.get<ShopOrderInfo>(`/api/shop/orders/${orderNo}`, { timeout: 15000 });
            if (res.data.status === 'paid' || res.data.status === 'completed') {
                stopPolling();
                orderDialogOpen.value = false;
                router.push({
                    path: '/shop/result',
                    query: { order_no: orderNo, status: 'success' }
                });
            } else if (res.data.status === 'cancelled') {
                stopPolling();
                orderDialogOpen.value = false;
            }
        } catch (error) {
            console.error('查询订单状态失败', error);
        }
    }, 3000);
};

const stopPolling = () => {
    if (pollingTimer) {
        clearSafeInterval(pollingTimer);
        pollingTimer = null;
    }
};

const stopCountdown = () => {
    if (countdownTimer) {
        clearSafeInterval(countdownTimer);
        countdownTimer = null;
    }
};

// 格式化金额
const formatMoney = (amount: number) => {
    return '¥' + amount.toFixed(2);
};

// 图标映射
const channelIcons: Record<string, Component> = {
    alipay: Wallet,
    wxpay: QrCode,
    wechat: QrCode,
    card: CreditCard,
};

const channelColors: Record<string, string> = {
    alipay: 'text-blue-500 bg-blue-500/10 border-blue-500/30',
    wxpay: 'text-green-500 bg-green-500/10 border-green-500/30',
    wechat: 'text-green-500 bg-green-500/10 border-green-500/30',
    card: 'text-purple-500 bg-purple-500/10 border-purple-500/30',
};

// 倒计时
const countdown = ref('');
const updateCountdown = () => {
    if (!selectedPromotion.value?.end_at) return;
    const end = new Date(selectedPromotion.value.end_at).getTime();
    const now = Date.now();
    const diff = end - now;
    
    if (diff <= 0) {
        countdown.value = '已结束';
        return;
    }
    
    const hours = Math.floor(diff / (1000 * 60 * 60));
    const minutes = Math.floor((diff % (1000 * 60 * 60)) / (1000 * 60));
    const seconds = Math.floor((diff % (1000 * 60)) / 1000);
    
    countdown.value = `${hours}时${minutes}分${seconds}秒`;
};

onMounted(() => {
    // 生成浮动图形
    for (let i = 0; i < 12; i++) {
        shapes.value.push({
            id: i,
            x: Math.random() * 100,
            y: Math.random() * 100,
            size: Math.random() * 60 + 20,
            delay: Math.random() * 5,
            duration: Math.random() * 10 + 15,
            rotation: Math.random() * 360,
        });
    }

    loadData();
    
    // 更新倒计时
    stopCountdown();
    countdownTimer = setSafeInterval(updateCountdown, 1000);
});
</script>

<template>
    <div data-testid="shop-page" class="shop-page app-shell public-entry-viewport relative overflow-hidden">
        <!-- 动态渐变背景 -->
        <div aria-hidden="true" class="shop-visual-backdrop absolute inset-0 bg-gradient-to-br from-slate-950 via-slate-900 to-slate-950">
            <div class="absolute top-0 left-1/4 w-96 h-96 bg-primary/20 rounded-full blur-3xl animate-pulse"></div>
            <div class="absolute bottom-0 right-1/4 w-96 h-96 bg-primary/10 rounded-full blur-3xl animate-pulse" style="animation-delay: 1s;"></div>
            <div class="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[600px] h-[600px] bg-primary/5 rounded-full blur-3xl"></div>
        </div>

        <!-- 浮动几何图形 -->
        <div aria-hidden="true" class="shop-visual-decorations absolute inset-0 overflow-hidden pointer-events-none">
            <div
                v-for="shape in shapes"
                :key="shape.id"
                class="absolute opacity-10"
                :style="{
                    left: shape.x + '%',
                    top: shape.y + '%',
                    width: shape.size + 'px',
                    height: shape.size + 'px',
                    animation: `float ${shape.duration}s ease-in-out infinite`,
                    animationDelay: shape.delay + 's',
                    transform: `rotate(${shape.rotation}deg)`,
                }"
            >
                <Hexagon class="w-full h-full text-white" />
            </div>
        </div>

        <!-- 主内容 -->
        <div class="relative z-10 min-h-full flex items-center justify-center p-4 md:p-6">
            <div class="w-full max-w-4xl">
                <!-- 标题 -->
                <div class="mb-6 text-center md:mb-8">
                    <div class="mb-3 inline-flex items-center gap-2 rounded-full border border-white/20 bg-white/10 px-3 py-1.5 backdrop-blur-sm md:mb-4 md:px-4 md:py-2">
                        <Sparkles class="w-4 h-4 text-amber-400" />
                        <span class="text-xs text-white/80 md:text-sm">安全支付 · 即时到账</span>
                    </div>
                    <h1 class="mb-1 text-2xl font-bold text-white md:mb-2 md:text-4xl">
                        {{ appInfo?.name || '商品购买' }}
                    </h1>
                    <p class="text-sm text-white/60 md:text-base">选择商品，完成支付，立即激活</p>
                </div>

                <!-- 加载中 -->
                <div v-if="loading" class="flex justify-center py-20">
                    <Loader2 class="w-8 h-8 text-white animate-spin" />
                </div>

                <!-- 页面不存在（商城未启用或应用不存在） -->
                <div v-else-if="error" class="text-center py-20">
                    <div class="text-8xl font-bold text-white/20 mb-4">404</div>
                    <p class="text-white/60 text-lg">页面不存在</p>
                </div>

                <!-- 无数据 -->
                <div v-else-if="products.length === 0" class="text-center py-20">
                    <AlertCircle class="w-12 h-12 text-white/30 mx-auto mb-4" />
                    <p class="text-white/60">暂无可购买的商品</p>
                </div>

                <!-- 商品列表 -->
                <div v-else data-testid="shop-products" class="mb-5 grid grid-cols-1 gap-3 md:mb-6 md:grid-cols-3 md:gap-4">
                    <Card
                        v-for="product in products"
                        :key="product.id"
                        data-testid="shop-product-card"
                        :class="cn(
                            'min-w-0 cursor-pointer border-2 bg-white/10 backdrop-blur-md transition-all duration-300',
                            selectedProduct?.id === product.id
                                ? 'border-primary ring-2 ring-primary/50'
                                : 'border-white/20 hover:border-white/40'
                        )"
                        @click="selectProduct(product)"
                    >
                        <CardContent data-testid="shop-product-card-content" class="p-3 md:p-4">
                            <div class="mb-1.5 flex items-center justify-between gap-2 md:mb-2">
                                <h3 class="min-w-0 truncate text-base font-bold text-white md:text-lg">{{ product.name }}</h3>
                                <Badge v-if="product.has_discount" class="bg-red-500/20 text-red-400 border-red-500/30">
                                    <Tag class="w-3 h-3 mr-1" /> 优惠
                                </Badge>
                            </div>
                            
                            <div data-testid="shop-product-summary-row" class="mb-2 flex items-center justify-between gap-3 md:block">
                                <p data-testid="shop-product-description" class="min-w-0 flex-1 line-clamp-1 text-sm text-white/60 md:mb-3 md:line-clamp-2">{{ product.description || '精品套餐' }}</p>

                                <div class="flex shrink-0 items-baseline gap-2 md:mb-3">
                                    <span class="text-xl font-bold text-white md:text-2xl">{{ formatMoney(product.price) }}</span>
                                    <span v-if="product.original_price > product.price" class="text-sm text-white/40 line-through">
                                        {{ formatMoney(product.original_price) }}
                                    </span>
                                </div>
                            </div>

                            <div data-testid="shop-product-meta-row" class="flex items-center justify-between gap-3 text-xs md:block">
                                <div class="flex min-w-0 gap-3 text-white/60">
                                    <span v-if="product.time_value > 0" class="flex items-center gap-1">
                                        <Clock class="w-3 h-3" /> {{ product.time_value }}天
                                    </span>
                                    <span v-if="product.points_value > 0" class="flex items-center gap-1">
                                        <Zap class="w-3 h-3" /> {{ product.points_value }}积分
                                    </span>
                                </div>
                                <div class="shrink-0 text-white/40 md:mt-2">
                                    已售 {{ product.sold }} 件
                                </div>
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <!-- 优惠活动提示 -->
                <div v-if="selectedPromotion" class="mb-5 md:mb-6">
                    <Card class="bg-gradient-to-r from-amber-500/20 to-orange-500/20 border-amber-500/30">
                        <CardContent class="flex items-center justify-between gap-3 p-3 md:p-4">
                            <div class="flex min-w-0 items-center gap-2.5 md:gap-3">
                                <Gift class="h-5 w-5 shrink-0 text-amber-400 md:h-6 md:w-6" />
                                <div class="min-w-0">
                                    <p class="text-white font-medium">{{ selectedPromotion.name }}</p>
                                    <p class="truncate text-sm text-white/60">{{ selectedPromotion.description }}</p>
                                </div>
                            </div>
                            <div class="text-right">
                                <div class="text-amber-400 font-bold">
                                    -{{ selectedPromotion.discount_type === 'percent' ? selectedPromotion.discount_value + '%' : '¥' + selectedPromotion.discount_value }}
                                </div>
                                <div class="text-xs text-white/40">
                                    剩余 {{ countdown }}
                                </div>
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <!-- 支付渠道 -->
                <div v-if="channels.length > 0" class="mb-5 md:mb-6">
                    <h3 class="mb-2 text-sm text-white/60 md:mb-3">选择支付方式</h3>
                    <div
                        data-testid="shop-payment-channels"
                        :class="cn('grid gap-2.5 md:flex md:flex-wrap md:gap-3', channels.length === 1 ? 'grid-cols-1' : 'grid-cols-2')"
                    >
                        <Card
                            v-for="channel in channels"
                            :key="channel.id"
                            data-testid="shop-payment-channel-card"
                            :class="cn(
                                'min-w-0 cursor-pointer border-2 bg-white/10 backdrop-blur-md transition-all duration-300 md:min-w-[140px] md:flex-1',
                                selectedChannel?.id === channel.id
                                    ? 'border-primary ring-2 ring-primary/50'
                                    : 'border-white/20 hover:border-white/40'
                            )"
                            @click="selectChannel(channel)"
                        >
                            <CardContent class="flex items-center gap-2 p-2.5 md:p-3">
                                <div :class="cn('shrink-0 rounded-lg p-1.5 md:p-2', channelColors[channel.code] || 'bg-white/10')">
                                    <component :is="channelIcons[channel.code] || CreditCard" class="h-4 w-4 md:h-5 md:w-5" />
                                </div>
                                <div class="min-w-0">
                                    <p class="truncate text-sm font-medium text-white">{{ channel.name }}</p>
                                    <div class="flex items-center gap-1 text-xs text-white/40">
                                        <span class="w-1.5 h-1.5 rounded-full bg-green-400"></span>
                                        {{ channel.latency_ms }}ms
                                    </div>
                                    <p class="hidden text-[11px] text-white/40 md:block">
                                        单笔 {{ channel.min_amount || '不限' }} - {{ channel.max_amount || '不限' }}
                                    </p>
                                    <p class="hidden text-[11px] text-white/40 md:block">每日 {{ channel.daily_limit || '不限' }}</p>
                                </div>
                            </CardContent>
                        </Card>
                    </div>
                </div>
                <Card v-else class="mb-6 bg-amber-500/10 backdrop-blur-md border-amber-400/30">
                    <CardContent class="p-4">
                        <p class="text-sm font-medium text-amber-100">暂无可用支付方式</p>
                        <p class="mt-1 text-xs text-amber-100/70">请联系管理员启用支付渠道后再购买。</p>
                    </CardContent>
                </Card>

                <!-- 购买按钮 -->
                <div class="flex flex-col items-center gap-3 md:gap-4">
                    <Button
                        size="lg"
                        class="h-12 w-full px-6 text-lg font-bold bg-primary hover:bg-primary/90 md:w-auto md:px-12"
                        :disabled="!canPurchase"
                        @click="createOrder"
                    >
                        <Loader2 v-if="creating" class="w-5 h-5 mr-2 animate-spin" />
                        <Shield v-else class="w-5 h-5 mr-2" />
                        {{ creating ? '创建订单中...' : channels.length === 0 ? '暂无可用支付方式' : '立即购买' }}
                    </Button>

                    <div class="flex flex-wrap items-center justify-center gap-x-3 gap-y-1.5 text-xs text-white/40 md:gap-4">
                        <span class="flex items-center gap-1">
                            <CheckCircle class="w-3 h-3" /> 安全支付
                        </span>
                        <span class="flex items-center gap-1">
                            <Zap class="w-3 h-3" /> 即时到账
                        </span>
                        <span class="flex items-center gap-1">
                            <Shield class="w-3 h-3" /> 隐私保护
                        </span>
                    </div>
                </div>
            </div>
        </div>

        <!-- 支付弹窗 -->
        <Dialog v-model:open="orderDialogOpen">
            <DialogContent class="w-[calc(100vw-2rem)] max-w-sm border-white/20 bg-slate-900">
                <DialogHeader>
                    <DialogTitle class="text-white text-center">扫码支付</DialogTitle>
                    <DialogDescription class="text-white/60 text-center">
                        订单金额: <span class="text-xl font-bold text-white">{{ orderInfo?.total_amount }}</span> 元
                    </DialogDescription>
                </DialogHeader>

                <div class="flex flex-col items-center py-4">
                    <!-- 二维码 -->
                    <div class="bg-white p-4 rounded-xl mb-4">
                        <img v-if="qrCodeUrl" :src="qrCodeUrl" alt="支付二维码" class="w-48 h-48" />
                        <div v-else class="w-48 h-48 flex items-center justify-center">
                            <Loader2 class="w-8 h-8 animate-spin text-gray-400" />
                        </div>
                    </div>

                    <p class="text-sm text-white/60 text-center">
                        请使用{{ selectedChannel?.name || '微信/支付宝' }}扫码支付
                    </p>

                    <div class="mt-4 flex items-center gap-2 text-sm text-white/40">
                        <Clock class="w-4 h-4" />
                        <span>订单有效期 30 分钟</span>
                    </div>
                </div>
            </DialogContent>
        </Dialog>
    </div>
</template>

<style scoped>
@keyframes float {
    0%, 100% {
        transform: translateY(0) rotate(var(--rotation, 0deg));
    }
    50% {
        transform: translateY(-20px) rotate(calc(var(--rotation, 0deg) + 180deg));
    }
}

.line-clamp-2 {
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
}
</style>
