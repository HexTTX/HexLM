<script setup lang="ts">
// OrderPage: one order, opened by its address, which is the buyer's key to the cards (FD 26.3).
// While it waits it shows how to pay and checks every few seconds; once the cards are issued it
// lists them, and only cards that can still be redeemed show their numbers.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { AlertTriangle, ArrowLeft, CheckCircle2, Clock, Copy, Loader2, Undo2, XCircle } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useToast } from '@/composables/useToast';
import { publicApi } from '@/lib/axios';
import {
    STORE_CARD_STATE_LABELS, STORE_PAY_UNAVAILABLE, STORE_WALLET_LABELS, detectPayMode, formatYuan, storeItemWords,
    storeRequestError, type StoreOrderView, type StorePayEntry, type StorePayMode,
} from '@/types/store';
import { formatDateTime } from '@/utils/formatters';
import StoreQrImage from './components/StoreQrImage.vue';
import StoreShell from './components/StoreShell.vue';
import StoreWalletPicker from './components/StoreWalletPicker.vue';

// How often a waiting order is checked while the page is in view.
const POLL_MS = 3000;

const route = useRoute();
const toast = useToast();
const { setSafeInterval } = useSafeTimers();

const purchaseId = computed(() => String(route.params.purchaseId ?? ''));
const order = ref<StoreOrderView | null>(null);
const loading = ref(true);
const loadError = ref<'' | 'missing' | 'failed'>('');
const wallet = ref('');
const paying = ref(false);
const payError = ref(route.query.pay === 'unavailable' ? '这种付款方式暂时用不了，换一种再试' : '');
const now = ref(Date.now());
const userAgent = typeof navigator === 'undefined' ? '' : navigator.userAgent;
const mode = ref<StorePayMode>(detectPayMode(userAgent));

const waiting = computed(() => order.value?.status === 'Created' || order.value?.status === 'Paid');
const deadline = computed(() => {
    const value = order.value?.pay?.expires_at ?? order.value?.pay_deadline;
    return value ? new Date(value).getTime() : 0;
});
const remaining = computed(() => {
    const seconds = Math.max(0, Math.floor((deadline.value - now.value) / 1000));
    return `${String(Math.floor(seconds / 60)).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`;
});
const walletLabel = computed(() => STORE_WALLET_LABELS[order.value?.pay?.wallet ?? ''] ?? '');
const storeLink = computed(() => (order.value?.store_id ? `/store/${order.value.store_id}` : ''));
const statusWords: Record<string, string> = { Created: '待支付', Paid: '已收款', Fulfilled: '已发卡', Closed: '已关闭', Refunded: '已退款' };

async function load(quiet = false) {
    if (!quiet) loading.value = true;
    try {
        const response = await publicApi.get<StoreOrderView>(`/api/order/${encodeURIComponent(purchaseId.value)}`);
        order.value = response.data;
        loadError.value = '';
        document.title = response.data.line_name || '订单';
        const wallets = response.data.wallets ?? [];
        if (!wallets.includes(wallet.value)) wallet.value = wallets[0] ?? '';
    } catch (err: unknown) {
        if (!quiet || !order.value) loadError.value = storeRequestError(err).status === 404 ? 'missing' : 'failed';
    } finally {
        loading.value = false;
    }
}

async function pay() {
    if (!wallet.value || paying.value) return;
    paying.value = true;
    payError.value = '';
    try {
        const response = await publicApi.post<StorePayEntry>(`/api/order/${encodeURIComponent(purchaseId.value)}/pay`, { wallet: wallet.value, mode: mode.value });
        if (response.data.kind === 'url') {
            window.location.assign(response.data.content);
            return;
        }
        await load(true);
    } catch (err: unknown) {
        const failure = storeRequestError(err);
        payError.value = failure.code === STORE_PAY_UNAVAILABLE ? '这种付款方式暂时用不了，换一种再试' : failure.message || '付款没发起成功，请稍后再试';
        await load(true);
    } finally {
        paying.value = false;
    }
}

async function copy(text: string) {
    try {
        await navigator.clipboard.writeText(text);
        toast.success('已复制');
    } catch {
        toast.error('复制失败，请手动选中');
    }
}

function onVisibility() {
    if (document.visibilityState === 'visible' && waiting.value) void load(true);
}

function startTimers() {
    setSafeInterval(() => {
        if (document.visibilityState === 'visible' && waiting.value) void load(true);
    }, POLL_MS);
    setSafeInterval(() => {
        now.value = Date.now();
    }, 1000);
}

// A lapsed deadline is worth a look at once: the sweep may already have closed the order.
watch(remaining, (value, previous) => {
    if (value === '00:00' && previous !== '00:00' && order.value?.status === 'Created') void load(true);
});

onMounted(() => {
    void load();
    startTimers();
    document.addEventListener('visibilitychange', onVisibility);
});

onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', onVisibility);
});
</script>

<template>
    <StoreShell :line-name="order?.line_name ?? ''" :line-icon="order?.line_icon ?? ''">
        <template #actions>
            <RouterLink v-if="storeLink" data-testid="order-back" :to="storeLink" class="flex shrink-0 items-center gap-1 text-sm text-primary">
                <ArrowLeft class="h-4 w-4" /> 回到网店
            </RouterLink>
        </template>

        <div v-if="loading" data-testid="order-loading" class="flex h-48 items-center justify-center text-sm text-muted-foreground">
            <Loader2 class="mr-2 h-4 w-4 animate-spin" /> 正在读取订单
        </div>

        <div v-else-if="loadError" data-testid="order-error" class="flex flex-col items-center gap-3 py-16 text-center">
            <AlertTriangle class="h-8 w-8 text-warning" />
            <p class="text-sm text-muted-foreground">{{ loadError === 'missing' ? '订单不存在，请检查链接' : '订单暂时读不到，请刷新重试' }}</p>
            <Button v-if="loadError === 'failed'" data-testid="order-retry" variant="outline" size="sm" @click="load()">重新加载</Button>
        </div>

        <section v-else-if="order" data-testid="order-card" class="mx-auto max-w-md rounded-lg border border-border bg-card p-4 sm:p-6">
            <h2 data-testid="order-status" class="flex items-center gap-2 text-lg font-semibold">
                <Clock v-if="order.status === 'Created'" class="h-5 w-5 text-primary" />
                <Loader2 v-else-if="order.status === 'Paid'" class="h-5 w-5 animate-spin text-primary" />
                <CheckCircle2 v-else-if="order.status === 'Fulfilled'" class="h-5 w-5 text-success" />
                <XCircle v-else-if="order.status === 'Closed'" class="h-5 w-5 text-muted-foreground" />
                <Undo2 v-else class="h-5 w-5 text-muted-foreground" />
                {{ statusWords[order.status] ?? order.status }}
            </h2>

            <dl data-testid="order-facts" class="mt-3 grid grid-cols-[4rem_minmax(0,1fr)] gap-x-3 gap-y-1.5 text-sm">
                <dt class="text-muted-foreground">商品</dt>
                <dd data-testid="order-item" class="truncate">{{ storeItemWords(order.item_type, order.item_code) }}</dd>
                <dt class="text-muted-foreground">金额</dt>
                <dd data-testid="order-amount" class="font-mono">{{ formatYuan(order.amount_minor) }}</dd>
                <dt class="text-muted-foreground">订单号</dt>
                <dd class="flex items-center gap-1">
                    <span data-testid="order-code" class="font-mono">{{ order.display_code }}</span>
                    <TooltipButton data-testid="order-code-copy" label="复制订单号" variant="ghost" size="icon" class="h-6 w-6" @click="copy(order.display_code)">
                        <Copy class="h-3.5 w-3.5" />
                    </TooltipButton>
                </dd>
                <dt class="text-muted-foreground">下单</dt>
                <dd data-testid="order-time">{{ formatDateTime(order.purchased_at, 'datetime') }}</dd>
            </dl>

            <div data-testid="order-state" class="mt-4 border-t border-border/60 pt-4">
                <template v-if="order.status === 'Created'">
                    <p data-testid="order-remaining" class="mb-3 text-sm text-muted-foreground">剩余 <span class="font-mono font-semibold text-foreground">{{ remaining }}</span>，到时自动关闭</p>

                    <div v-if="order.pay" class="flex flex-col items-center gap-3">
                        <template v-if="order.pay.kind === 'qr'">
                            <StoreQrImage :content="order.pay.content" />
                            <p data-testid="order-scan-hint" class="text-sm text-muted-foreground">用{{ walletLabel }}扫一扫</p>
                        </template>
                        <a v-else data-testid="order-open-wallet" :href="order.pay.content" rel="noreferrer" class="inline-flex h-10 w-full items-center justify-center rounded-md bg-primary text-sm font-semibold text-primary-foreground">
                            去{{ walletLabel }}付款
                        </a>
                    </div>

                    <p v-else-if="order.pay_lapsed" data-testid="order-lapsed" class="text-sm text-muted-foreground">
                        <span class="hidden sm:inline">这一单没能下到付款渠道，请回网店重新下单</span>
                        <span class="sm:hidden">没能下单，请回网店重下</span>
                    </p>

                    <div v-else class="space-y-3">
                        <StoreWalletPicker v-model="wallet" :wallets="order.wallets ?? []" :disabled="paying" />
                        <Button v-if="(order.wallets ?? []).length > 0" data-testid="order-pay" class="w-full" :disabled="!wallet || paying" @click="pay">
                            <Loader2 v-if="paying" class="mr-2 h-4 w-4 animate-spin" />
                            去付款
                        </Button>
                    </div>
                    <!-- Only while a wallet can still be picked; a lapsed order says what to do itself. -->
                    <p v-if="payError && !order.pay && !order.pay_lapsed" data-testid="order-pay-error" class="mt-3 text-sm text-destructive">{{ payError }}</p>

                    <RouterLink v-if="storeLink && (order.pay || order.pay_lapsed)" data-testid="order-switch" :to="storeLink" class="mt-4 block text-center text-xs text-primary">
                        换一种付款方式
                    </RouterLink>
                </template>

                <template v-else-if="order.status === 'Paid'">
                    <p v-if="order.stuck" data-testid="order-stuck" class="text-sm text-warning">
                        <span class="hidden sm:inline">已收款，卡号正在处理，请记下订单号联系卖家</span>
                        <span class="sm:hidden">卡号正在处理，请记下订单号找卖家</span>
                    </p>
                    <p v-else data-testid="order-issuing" class="text-sm text-muted-foreground">已收款，正在发卡</p>
                </template>

                <template v-else-if="order.status === 'Fulfilled'">
                    <ul data-testid="order-cards" class="space-y-2">
                        <li v-for="(card, index) in order.cards ?? []" :key="index" data-testid="order-card-row" class="flex items-center justify-between gap-2 rounded-md border border-border/60 px-3 py-2">
                            <span v-if="card.code" data-testid="order-card-code" class="select-all font-mono text-sm tracking-wide">{{ card.code }}</span>
                            <span v-else data-testid="order-card-state" class="text-sm text-muted-foreground">{{ STORE_CARD_STATE_LABELS[card.state] }}</span>
                            <TooltipButton v-if="card.code" data-testid="order-card-copy" label="复制卡号" variant="ghost" size="icon" class="h-7 w-7 shrink-0" @click="copy(card.code)">
                                <Copy class="h-3.5 w-3.5" />
                            </TooltipButton>
                        </li>
                    </ul>
                    <p v-if="(order.cards ?? []).some(card => card.code)" data-testid="order-redeem-hint" class="mt-3 text-xs text-muted-foreground">
                        兑换期限到
                        <HoverTooltip content="过期作废">
                            <span class="font-medium text-foreground">{{ formatDateTime(order.cards?.[0]?.expires_at, 'datetime') }}</span>
                        </HoverTooltip>，请在软件里兑换
                    </p>
                </template>

                <div v-else-if="order.status === 'Closed'" class="space-y-3">
                    <p data-testid="order-closed" class="text-sm text-muted-foreground">订单已关闭，没有扣款</p>
                    <RouterLink v-if="storeLink" data-testid="order-closed-back" :to="storeLink" class="inline-flex h-9 items-center rounded-md border border-border px-3 text-sm">回到网店</RouterLink>
                </div>

                <p v-else data-testid="order-refunded" class="text-sm text-muted-foreground">这一单已退款，卡号已作废</p>
            </div>
        </section>
    </StoreShell>
</template>
