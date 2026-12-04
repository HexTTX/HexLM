<script setup lang="ts">
// OrderPage: one order, opened by its address, which is the buyer's key to the cards.
// While it waits it shows how to pay and checks every few seconds; once the cards are issued it
// lists them, and only cards that can still be redeemed show their numbers. A busy network answers
// a picture check before the order opens; the seller's contact sits under the card.
// Once the cards are out the buyer may ask for a refund and follow the ask here.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { AlertTriangle, ArrowLeft, CheckCircle2, Clock, Copy, Loader2, ShieldCheck, Undo2, XCircle } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useToast } from '@/composables/useToast';
import { publicApi } from '@/lib/axios';
import {
    STORE_CARD_STATE_LABELS, STORE_PAY_UNAVAILABLE, STORE_RATE_LIMITED, STORE_WALLET_LABELS, detectPayMode, formatYuan,
    storeItemTitle, storeRequestError, type StoreOrderView, type StorePayEntry, type StorePayMode,
} from '@/types/store';
import type { StoreNoticeContact, StoreNoticeView } from '@/types/storeNotice';
import { formatDateTime } from '@/utils/formatters';
import StoreContactButton from './components/StoreContactButton.vue';
import StoreHumanDialog from './components/StoreHumanDialog.vue';
import StoreQrImage from './components/StoreQrImage.vue';
import StoreRefundBlock from './components/StoreRefundBlock.vue';
import StoreShell from './components/StoreShell.vue';
import StoreWalletPicker from './components/StoreWalletPicker.vue';
import { StoreHumanCheckClosed, humanProofHeaders, useStoreGuard } from './useStoreGuard';

// How often a waiting order is checked while the page is in view.
const POLL_MS = 3000;

const route = useRoute();
const toast = useToast();
const { setSafeInterval } = useSafeTimers();

const purchaseId = computed(() => String(route.params.purchaseId ?? ''));
const order = ref<StoreOrderView | null>(null);
const loading = ref(true);
const loadError = ref<'' | 'missing' | 'failed' | 'limited' | 'unchecked'>('');
const wallet = ref('');
const paying = ref(false);
const payError = ref(route.query.pay === 'unavailable' ? '这种付款方式暂时用不了，换一种再试' : '');
const now = ref(Date.now());
const userAgent = typeof navigator === 'undefined' ? '' : navigator.userAgent;
const mode = ref<StorePayMode>(detectPayMode(userAgent));
const guard = useStoreGuard();
const contact = ref<StoreNoticeContact | null>(null);
const asking = ref(false);
const askError = ref('');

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
const loadErrorWords = computed(() => {
    switch (loadError.value) {
        case 'missing': return '订单不存在，请检查链接';
        case 'limited': return guard.coolingDown.value ? `查得太频繁，${guard.cooldown.value} 秒后再试` : '可以再试了，请重新加载';
        case 'unchecked': return '回答验证码后才能看订单';
        default: return '订单暂时读不到，请刷新重试';
    }
});
const shownPayError = computed(() => (guard.coolingDown.value ? `操作太频繁，${guard.cooldown.value} 秒后再试` : payError.value));
const statusWords: Record<string, string> = { Created: '待支付', Paid: '已收款', Fulfilled: '已发卡', Closed: '已关闭', Refunded: '已退款' };

// The seller's contact comes from the store's notice; a closed store has none to show.
async function loadContact(storeId: string) {
    try {
        const response = await publicApi.get<StoreNoticeView>(`/api/store/${encodeURIComponent(storeId)}/notice`);
        contact.value = response.data?.contact ?? null;
    } catch {
        contact.value = null;
    }
}

// A quiet check only reads: once the order has opened, this network found it and is not asked.
async function load(quiet = false) {
    if (!quiet) loading.value = true;
    const path = `/api/order/${encodeURIComponent(purchaseId.value)}`;
    try {
        const response = quiet
            ? await publicApi.get<StoreOrderView>(path)
            : await guard.guarded(proof => publicApi.get<StoreOrderView>(path, { headers: humanProofHeaders(proof) }));
        const firstStore = !order.value && response.data.store_id;
        order.value = response.data;
        loadError.value = '';
        document.title = response.data.line_name || '订单';
        const wallets = response.data.wallets ?? [];
        if (!wallets.includes(wallet.value)) wallet.value = wallets[0] ?? '';
        if (firstStore) void loadContact(response.data.store_id ?? '');
    } catch (err: unknown) {
        if (quiet && order.value) return;
        const failure = storeRequestError(err);
        if (err instanceof StoreHumanCheckClosed) {
            loadError.value = 'unchecked';
        } else if (failure.code === STORE_RATE_LIMITED) {
            loadError.value = 'limited';
            guard.coolDown(failure.retryAfter);
        } else {
            loadError.value = failure.status === 404 ? 'missing' : 'failed';
        }
    } finally {
        loading.value = false;
    }
}

async function pay() {
    if (!wallet.value || paying.value) return;
    paying.value = true;
    payError.value = '';
    try {
        const response = await guard.guarded(proof => publicApi.post<StorePayEntry>(
            `/api/order/${encodeURIComponent(purchaseId.value)}/pay`, { wallet: wallet.value, mode: mode.value }, { headers: humanProofHeaders(proof) },
        ));
        if (response.data.kind === 'url') {
            window.location.assign(response.data.content);
            return;
        }
        await load(true);
    } catch (err: unknown) {
        if (err instanceof StoreHumanCheckClosed) return;
        const failure = storeRequestError(err);
        if (failure.code === STORE_RATE_LIMITED) {
            guard.coolDown(failure.retryAfter);
            return;
        }
        payError.value = failure.code === STORE_PAY_UNAVAILABLE ? '这种付款方式暂时用不了，换一种再试' : failure.message || '付款没发起成功，请稍后再试';
        await load(true);
    } finally {
        paying.value = false;
    }
}

// The ask goes through the same check as reading the order: a busy network answers a picture first.
async function askRefund(reason: string) {
    if (asking.value) return;
    asking.value = true;
    askError.value = '';
    try {
        await guard.guarded(proof => publicApi.post(
            `/api/order/${encodeURIComponent(purchaseId.value)}/refund`, { reason }, { headers: humanProofHeaders(proof) },
        ));
        toast.success('退款申请已提交，等待卖家处理');
        await load(true);
    } catch (err: unknown) {
        if (err instanceof StoreHumanCheckClosed) {
            askError.value = '回答验证码后才能提交';
            return;
        }
        const failure = storeRequestError(err);
        if (failure.code === STORE_RATE_LIMITED) {
            guard.coolDown(failure.retryAfter);
            askError.value = '操作太频繁，请稍后再试';
            return;
        }
        askError.value = failure.message || '申请没有提交成功，请稍后再试';
        await load(true);
    } finally {
        asking.value = false;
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
            <RouterLink v-if="storeLink" data-testid="order-back" :to="storeLink" class="inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg border border-border/80 bg-background/70 px-3 text-xs font-medium text-foreground transition-colors hover:border-primary/40 hover:text-primary">
                <ArrowLeft class="h-3.5 w-3.5" /> 回到网店
            </RouterLink>
        </template>

        <div v-if="loading" data-testid="order-loading" class="flex h-48 items-center justify-center text-sm text-muted-foreground">
            <Loader2 class="mr-2 h-4 w-4 animate-spin" /> 正在读取订单
        </div>

        <div v-else-if="loadError" data-testid="order-error" class="flex flex-col items-center gap-3 py-16 text-center">
            <AlertTriangle class="h-8 w-8 text-warning" />
            <p data-testid="order-error-text" class="text-sm text-muted-foreground">{{ loadErrorWords }}</p>
            <Button v-if="loadError === 'failed' || loadError === 'limited'" data-testid="order-retry" variant="outline" size="sm" :disabled="guard.coolingDown.value" @click="load()">重新加载</Button>
            <Button v-else-if="loadError === 'unchecked'" data-testid="order-recheck" variant="outline" size="sm" @click="load()">
                <ShieldCheck class="mr-1.5 h-4 w-4" /> 重新验证
            </Button>
        </div>

        <section v-else-if="order" data-testid="order-card" class="mx-auto max-w-lg overflow-hidden rounded-xl border border-border/80 bg-card shadow-sm">
            <div class="border-b border-border/60 bg-muted/20 px-5 py-4 sm:px-6">
                <h2 data-testid="order-status" class="flex items-center gap-2 text-base font-semibold">
                    <Clock v-if="order.status === 'Created'" class="h-5 w-5 text-primary" />
                    <Loader2 v-else-if="order.status === 'Paid'" class="h-5 w-5 animate-spin text-primary" />
                    <CheckCircle2 v-else-if="order.status === 'Fulfilled'" class="h-5 w-5 text-success" />
                    <XCircle v-else-if="order.status === 'Closed'" class="h-5 w-5 text-muted-foreground" />
                    <Undo2 v-else class="h-5 w-5 text-muted-foreground" />
                    {{ statusWords[order.status] ?? order.status }}
                </h2>
            </div>

            <div class="p-5 sm:p-6">
                <dl data-testid="order-facts" class="grid grid-cols-[4rem_minmax(0,1fr)] gap-x-3 gap-y-2 rounded-lg border border-border/60 bg-muted/15 p-3.5 text-sm">
                    <dt class="text-xs leading-5 text-muted-foreground">商品</dt>
                    <dd data-testid="order-item" class="truncate font-medium text-foreground">{{ storeItemTitle(order) }}</dd>
                    <dt class="text-xs leading-5 text-muted-foreground">金额</dt>
                    <dd data-testid="order-amount" class="font-mono font-semibold tabular-nums text-foreground">
                        {{ formatYuan(order.amount_minor) }}
                        <span v-if="order.discount_minor" data-testid="order-discount" class="ml-1.5 font-sans text-xs font-normal text-primary">已优惠 {{ formatYuan(order.discount_minor) }}</span>
                    </dd>
                    <dt class="text-xs leading-5 text-muted-foreground">订单号</dt>
                    <dd class="flex items-center gap-1">
                        <span data-testid="order-code" class="font-mono text-xs tabular-nums">{{ order.display_code }}</span>
                        <TooltipButton data-testid="order-code-copy" label="复制订单号" variant="ghost" size="icon" class="h-6 w-6 text-muted-foreground hover:text-foreground" @click="copy(order.display_code)">
                            <Copy class="h-3.5 w-3.5" />
                        </TooltipButton>
                    </dd>
                    <dt class="text-xs leading-5 text-muted-foreground">下单</dt>
                    <dd data-testid="order-time" class="font-mono text-xs leading-5 tabular-nums text-muted-foreground">{{ formatDateTime(order.purchased_at, 'datetime') }}</dd>
                </dl>

                <div data-testid="order-state" class="mt-5 border-t border-border/60 pt-5">
                    <template v-if="order.status === 'Created'">
                        <p data-testid="order-remaining" class="mb-4 text-center text-sm text-muted-foreground">剩余 <span class="font-mono font-semibold tabular-nums text-foreground">{{ remaining }}</span>，到时自动关闭</p>

                        <div v-if="order.pay" class="flex flex-col items-center gap-3">
                            <template v-if="order.pay.kind === 'qr'">
                                <StoreQrImage :content="order.pay.content" />
                                <p data-testid="order-scan-hint" class="text-sm text-muted-foreground">用{{ walletLabel }}扫一扫</p>
                            </template>
                            <a v-else data-testid="order-open-wallet" :href="order.pay.content" rel="noreferrer" class="inline-flex h-11 w-full items-center justify-center rounded-lg bg-primary text-sm font-semibold text-primary-foreground transition-colors hover:bg-primary/90">
                                去{{ walletLabel }}付款
                            </a>
                        </div>

                        <p v-else-if="order.pay_lapsed" data-testid="order-lapsed" class="text-center text-sm text-muted-foreground">
                            <span class="hidden sm:inline">这一单没能下到付款渠道，请回网店重新下单</span>
                            <span class="sm:hidden">没能下单，请回网店重下</span>
                        </p>

                        <div v-else class="space-y-3">
                            <StoreWalletPicker v-model="wallet" :wallets="order.wallets ?? []" :disabled="paying" />
                            <Button v-if="(order.wallets ?? []).length > 0" data-testid="order-pay" class="h-11 w-full rounded-lg text-sm font-semibold" :disabled="!wallet || paying || guard.coolingDown.value" @click="pay">
                                <Loader2 v-if="paying" class="mr-2 h-4 w-4 animate-spin" />
                                去付款
                            </Button>
                        </div>
                        <!-- Only while a wallet can still be picked; a lapsed order says what to do itself. -->
                        <p v-if="shownPayError && !order.pay && !order.pay_lapsed" data-testid="order-pay-error" class="mt-3 rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">{{ shownPayError }}</p>

                        <RouterLink v-if="storeLink && (order.pay || order.pay_lapsed)" data-testid="order-switch" :to="storeLink" class="mt-4 block text-center text-xs font-medium text-primary hover:underline">
                            换一种付款方式
                        </RouterLink>
                    </template>

                    <template v-else-if="order.status === 'Paid'">
                        <p v-if="order.stuck" data-testid="order-stuck" class="rounded-lg border border-warning/30 bg-warning/10 px-3.5 py-2.5 text-sm text-warning">
                            <span class="hidden sm:inline">已收款，卡号正在处理，请记下订单号联系卖家</span>
                            <span class="sm:hidden">卡号正在处理，请记下订单号找卖家</span>
                        </p>
                        <p v-else data-testid="order-issuing" class="text-center text-sm text-muted-foreground">已收款，正在发卡</p>
                    </template>

                    <template v-else-if="order.status === 'Fulfilled'">
                        <ul data-testid="order-cards" class="space-y-2">
                            <li v-for="(card, index) in order.cards ?? []" :key="index" data-testid="order-card-row" class="flex items-center justify-between gap-2 rounded-lg border border-border/70 bg-muted/20 px-3.5 py-2.5 transition-colors hover:bg-muted/35">
                                <span v-if="card.code" data-testid="order-card-code" class="select-all font-mono text-sm font-medium tracking-wide text-foreground">{{ card.code }}</span>
                                <span v-else data-testid="order-card-state" class="text-sm text-muted-foreground">{{ STORE_CARD_STATE_LABELS[card.state] }}</span>
                                <TooltipButton v-if="card.code" data-testid="order-card-copy" label="复制卡号" variant="ghost" size="icon" class="h-7 w-7 shrink-0 text-muted-foreground hover:text-foreground" @click="copy(card.code)">
                                    <Copy class="h-3.5 w-3.5" />
                                </TooltipButton>
                            </li>
                        </ul>
                        <p v-if="(order.cards ?? []).some(card => card.code)" data-testid="order-redeem-hint" class="mt-3 text-xs text-muted-foreground">
                            兑换期限到
                            <HoverTooltip content="过期作废">
                                <span class="font-mono font-medium tabular-nums text-foreground">{{ formatDateTime(order.cards?.[0]?.expires_at, 'datetime') }}</span>
                            </HoverTooltip>，请在软件里兑换
                        </p>
                    </template>

                    <div v-else-if="order.status === 'Closed'" class="space-y-3">
                        <p data-testid="order-closed" class="text-sm text-muted-foreground">订单已关闭，没有扣款</p>
                        <RouterLink v-if="storeLink" data-testid="order-closed-back" :to="storeLink" class="inline-flex h-9 items-center rounded-lg border border-border px-3.5 text-sm font-medium transition-colors hover:border-primary/40 hover:text-primary">回到网店</RouterLink>
                    </div>

                    <p v-else data-testid="order-refunded" class="text-sm text-muted-foreground">这一单已退款，钱已原路退回，卡号已作废</p>
                </div>

                <StoreRefundBlock
                    v-if="order.refund && (order.refund.can_ask || (order.refund.status && order.refund.status !== 'Refunded'))"
                    :refund="order.refund"
                    :submitting="asking"
                    :error="askError"
                    @ask="askRefund"
                />
            </div>
        </section>

        <div v-if="order && !loadError && contact" data-testid="order-contact" class="mx-auto mt-4 flex max-w-lg items-center justify-between gap-3 rounded-xl border border-border/80 bg-card px-5 py-3.5 shadow-sm">
            <p class="text-xs text-muted-foreground">有问题报订单号找卖家</p>
            <StoreContactButton :contact="contact" />
        </div>

        <StoreHumanDialog :question="guard.question.value" @answer="guard.answer" @another="guard.another" @close="guard.close" />
    </StoreShell>
</template>
