<script setup lang="ts">
import { ref, computed, onMounted } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { publicApi } from '@/lib/axios';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import {
    CheckCircle, XCircle, Loader2, Hexagon, Home, RefreshCw
} from 'lucide-vue-next';
import { useThemePalette, type ThemeSurface } from '@/composables/useThemePalette';

interface ShopOrderResult {
    order_no: string;
    product_name?: string;
    total_amount: number;
    status: 'pending' | 'paid' | 'completed' | 'cancelled';
}

const route = useRoute();
const router = useRouter();
const shopSurface: ThemeSurface = route.query.from === 'agent' ? 'agent-shop' : 'admin-shop';
useThemePalette(shopSurface);

// 浮动图形
const shapes = ref<Array<{ id: number; x: number; y: number; size: number; delay: number; duration: number; rotation: number }>>([]);

const loading = ref(true);
const orderInfo = ref<ShopOrderResult | null>(null);
const status = computed(() => route.query.status as string);

const isSuccess = computed(() => status.value === 'success' || orderInfo.value?.status === 'paid' || orderInfo.value?.status === 'completed');
const isPending = computed(() => orderInfo.value?.status === 'pending');

// 获取订单信息
const loadOrder = async () => {
    const orderNo = route.query.order_no as string;
    if (!orderNo) {
        loading.value = false;
        return;
    }

    try {
        const res = await publicApi.get<ShopOrderResult>(`/shop/orders/${orderNo}`);
        orderInfo.value = res.data;
    } catch (error) {
        console.error('获取订单信息失败', error);
    } finally {
        loading.value = false;
    }
};

// 继续购买
const continueShopping = () => {
    const appId = route.query.app_id as string;
    const from = route.query.from as string | undefined;
    const query: Record<string, string> = {};
    if (appId) query.app_id = appId;
    if (from) query.from = from;
    router.push({ path: '/shop', query });
};

// 返回首页
const goHome = () => {
    router.push('/');
};

onMounted(() => {
    // 生成浮动图形
    for (let i = 0; i < 10; i++) {
        shapes.value.push({
            id: i,
            x: Math.random() * 100,
            y: Math.random() * 100,
            size: Math.random() * 50 + 20,
            delay: Math.random() * 5,
            duration: Math.random() * 10 + 15,
            rotation: Math.random() * 360,
        });
    }

    loadOrder();
});
</script>

<template>
    <div class="min-h-screen relative overflow-hidden">
        <!-- 动态渐变背景 -->
        <div class="absolute inset-0 bg-gradient-to-br from-slate-950 via-slate-900 to-slate-950">
            <div class="absolute top-0 left-1/4 w-96 h-96 bg-primary/20 rounded-full blur-3xl animate-pulse"></div>
            <div class="absolute bottom-0 right-1/4 w-96 h-96 bg-primary/10 rounded-full blur-3xl animate-pulse" style="animation-delay: 1s;"></div>
        </div>

        <!-- 浮动几何图形 -->
        <div class="absolute inset-0 overflow-hidden pointer-events-none">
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
                }"
            >
                <Hexagon class="w-full h-full text-white" />
            </div>
        </div>

        <!-- 主内容 -->
        <div class="relative z-10 min-h-screen flex items-center justify-center p-4">
            <Card class="w-full max-w-md bg-white/10 backdrop-blur-md border-white/20">
                <CardContent class="p-8 text-center">
                    <!-- 加载中 -->
                    <div v-if="loading" class="py-8">
                        <Loader2 class="w-12 h-12 text-white animate-spin mx-auto mb-4" />
                        <p class="text-white/60">查询订单中...</p>
                    </div>

                    <!-- 成功状态 -->
                    <div v-else-if="isSuccess" class="py-4">
                        <div class="w-20 h-20 rounded-full bg-green-500/20 flex items-center justify-center mx-auto mb-6">
                            <CheckCircle class="w-10 h-10 text-green-400" />
                        </div>
                        <h2 class="text-2xl font-bold text-white mb-2">支付成功</h2>
                        <p class="text-white/60 mb-6">您的订单已支付成功，商品已自动发放</p>

                        <!-- 订单信息 -->
                        <div v-if="orderInfo" class="bg-white/5 rounded-lg p-4 mb-6 text-left">
                            <div class="flex justify-between text-sm mb-2">
                                <span class="text-white/60">商品名称</span>
                                <span class="text-white">{{ orderInfo.product_name }}</span>
                            </div>
                            <div class="flex justify-between text-sm mb-2">
                                <span class="text-white/60">订单金额</span>
                                <span class="text-white font-bold">¥{{ orderInfo.total_amount }}</span>
                            </div>
                            <div class="flex justify-between text-sm">
                                <span class="text-white/60">订单号</span>
                                <span class="text-white/80 text-xs">{{ orderInfo.order_no }}</span>
                            </div>
                        </div>

                        <div class="flex gap-3">
                            <Button variant="outline" class="flex-1 border-white/20 text-white hover:bg-white/10" @click="goHome">
                                <Home class="w-4 h-4 mr-2" /> 返回首页
                            </Button>
                            <Button class="flex-1" @click="continueShopping">
                                继续购买
                            </Button>
                        </div>
                    </div>

                    <!-- 等待支付 -->
                    <div v-else-if="isPending" class="py-4">
                        <div class="w-20 h-20 rounded-full bg-amber-500/20 flex items-center justify-center mx-auto mb-6">
                            <Loader2 class="w-10 h-10 text-amber-400 animate-spin" />
                        </div>
                        <h2 class="text-2xl font-bold text-white mb-2">等待支付</h2>
                        <p class="text-white/60 mb-6">订单已创建，请尽快完成支付</p>

                        <div v-if="orderInfo" class="bg-white/5 rounded-lg p-4 mb-6 text-left">
                            <div class="flex justify-between text-sm mb-2">
                                <span class="text-white/60">订单金额</span>
                                <span class="text-white font-bold text-lg">¥{{ orderInfo.total_amount }}</span>
                            </div>
                            <div class="flex justify-between text-sm">
                                <span class="text-white/60">订单号</span>
                                <span class="text-white/80 text-xs">{{ orderInfo.order_no }}</span>
                            </div>
                        </div>

                        <Button class="w-full" @click="continueShopping">
                            <RefreshCw class="w-4 h-4 mr-2" /> 重新购买
                        </Button>
                    </div>

                    <!-- 失败状态 -->
                    <div v-else class="py-4">
                        <div class="w-20 h-20 rounded-full bg-red-500/20 flex items-center justify-center mx-auto mb-6">
                            <XCircle class="w-10 h-10 text-red-400" />
                        </div>
                        <h2 class="text-2xl font-bold text-white mb-2">支付失败</h2>
                        <p class="text-white/60 mb-6">支付遇到问题，请重新尝试</p>

                        <div class="flex gap-3">
                            <Button variant="outline" class="flex-1 border-white/20 text-white hover:bg-white/10" @click="goHome">
                                <Home class="w-4 h-4 mr-2" /> 返回首页
                            </Button>
                            <Button class="flex-1" @click="continueShopping">
                                重新购买
                            </Button>
                        </div>
                    </div>
                </CardContent>
            </Card>
        </div>
    </div>
</template>

<style scoped>
@keyframes float {
    0%, 100% {
        transform: translateY(0);
    }
    50% {
        transform: translateY(-20px);
    }
}
</style>
