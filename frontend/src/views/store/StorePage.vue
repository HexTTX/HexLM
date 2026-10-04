<script setup lang="ts">
// StorePage: a line's public store (FD 26.2). The buyer picks one item and a wallet, may leave an
// email, and pays: the order is placed first and paid second, so a wallet that cannot be used
// right now leaves the order on its page to try the other wallet. The seller's notice sits under
// the line name (FD 26.8); a busy network answers a picture check before it may order again. Items
// on a running sale sell at their sale price; while the line runs a coupon, the buyer may type its
// code, see what it takes off and order with it (FD 26.2, 三十六).
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { AlertTriangle, Loader2, Smartphone, Store, QrCode } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { publicApi } from '@/lib/axios';
import { momentWords } from '@/types/promotion';
import {
    STORE_COUPON_CODE_MAX, STORE_COUPON_INVALID, STORE_PAY_UNAVAILABLE, STORE_RATE_LIMITED, detectPayMode, formatYuan, groupStoreItems,
    inAppBrowser, storeItemKey, storeItemTitle, storeRequestError, type StoreItem, type StorePayEntry, type StorePayMode, type StoreQuote,
    type StoreView,
} from '@/types/store';
import type { StoreNoticeView } from '@/types/storeNotice';
import StoreHumanDialog from './components/StoreHumanDialog.vue';
import StoreItemCard from './components/StoreItemCard.vue';
import StoreNoticeCard from './components/StoreNoticeCard.vue';
import StoreShell from './components/StoreShell.vue';
import StoreWalletPicker from './components/StoreWalletPicker.vue';
import { StoreHumanCheckClosed, humanProofHeaders, useStoreGuard } from './useStoreGuard';

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

const route = useRoute();
const router = useRouter();

const storeId = computed(() => String(route.params.storeId ?? ''));
const view = ref<StoreView | null>(null);
const loading = ref(true);
const loadError = ref<'' | 'missing' | 'failed'>('');
const selectedKey = ref('');
const wallet = ref('');
const email = ref('');
const emailError = ref('');
const submitting = ref(false);
const submitError = ref('');
const userAgent = typeof navigator === 'undefined' ? '' : navigator.userAgent;
const isPhone = detectPayMode(userAgent) === 'mobile';
const mode = ref<StorePayMode>(isPhone ? 'mobile' : 'scan');
const chatApp = inAppBrowser(userAgent);
const notice = ref<StoreNoticeView>({});
const guard = useStoreGuard();
// The coupon typed, the code it was applied with and what the server quoted for it.
const couponCode = ref('');
const appliedCode = ref('');
const quote = ref<StoreQuote | null>(null);
const couponError = ref('');
const applying = ref(false);

const groups = computed(() => (view.value ? groupStoreItems(view.value.items) : []));
const selected = computed(() => view.value?.items.find(item => storeItemKey(item) === selectedKey.value) ?? null);
const canPay = computed(() => Boolean(selected.value && wallet.value) && !submitting.value && !chatApp && !guard.coolingDown.value);
const hasNotice = computed(() => Boolean(notice.value.content || notice.value.contact));
const shownError = computed(() => (guard.coolingDown.value ? `操作太频繁，${guard.cooldown.value} 秒后再试` : submitError.value));
// An item on sale takes no coupon; the field shows for the others while the line runs one.
const takesCoupon = computed(() => Boolean(view.value?.coupons && selected.value && !selected.value.sale_ends_at));
const total = computed(() => {
    if (!selected.value) return null;
    return appliedCode.value && quote.value ? quote.value.amount_minor : selected.value.amount_minor;
});

// The notice is extra: a store whose notice cannot be read still sells.
async function loadNotice() {
    try {
        const response = await publicApi.get<StoreNoticeView>(`/api/store/${encodeURIComponent(storeId.value)}/notice`);
        notice.value = response.data ?? {};
    } catch {
        notice.value = {};
    }
}

async function load() {
    loading.value = true;
    loadError.value = '';
    try {
        const reading = publicApi.get<StoreView>(`/api/store/${encodeURIComponent(storeId.value)}`);
        void loadNotice();
        const response = await reading;
        view.value = response.data;
        document.title = response.data.line_name || '网店';
        if (!response.data.items.some(item => storeItemKey(item) === selectedKey.value)) selectedKey.value = '';
        if (!response.data.wallets.includes(wallet.value)) wallet.value = response.data.wallets[0] ?? '';
    } catch (err: unknown) {
        loadError.value = storeRequestError(err).status === 404 ? 'missing' : 'failed';
    } finally {
        loading.value = false;
    }
}

function pick(item: StoreItem) {
    selectedKey.value = storeItemKey(item);
    submitError.value = '';
}

function dropCoupon() {
    appliedCode.value = '';
    quote.value = null;
}

// Asks the server what the coupon takes off the item picked; nothing is held until the order.
async function applyCoupon(code = couponCode.value.trim()) {
    const item = selected.value;
    couponError.value = '';
    if (!item || !code) {
        dropCoupon();
        return;
    }
    applying.value = true;
    try {
        const response = await publicApi.post<StoreQuote>(`/api/store/${encodeURIComponent(storeId.value)}/quote`, {
            item_type: item.item_type, item_code: item.item_code, ...(item.edition ? { edition: item.edition } : {}), coupon_code: code,
        });
        if (storeItemKey(item) !== selectedKey.value) return;
        quote.value = response.data;
        appliedCode.value = code;
    } catch (err: unknown) {
        dropCoupon();
        const failure = storeRequestError(err);
        couponError.value = failure.code === STORE_COUPON_INVALID ? '这个券码用不了' : failure.message || '暂时算不了，请稍后再试';
    } finally {
        applying.value = false;
    }
}

// Another item is priced again with the coupon applied; an item on sale drops it.
watch(selectedKey, () => {
    if (!appliedCode.value) return;
    if (takesCoupon.value) void applyCoupon(appliedCode.value);
    else dropCoupon();
});
watch(couponCode, value => {
    couponError.value = '';
    if (value.trim() !== appliedCode.value) dropCoupon();
});

watch(email, () => { emailError.value = ''; });

async function pay() {
    const item = selected.value;
    if (!item || !canPay.value) return;
    const typed = email.value.trim();
    if (typed && !EMAIL_PATTERN.test(typed)) {
        emailError.value = '邮箱格式不对';
        return;
    }
    submitting.value = true;
    submitError.value = '';
    let purchaseId = '';
    try {
        const body = {
            item_type: item.item_type, item_code: item.item_code, ...(item.edition ? { edition: item.edition } : {}),
            email: view.value?.email_enabled ? typed : '',
            ...(appliedCode.value && takesCoupon.value ? { coupon_code: appliedCode.value } : {}),
        };
        const created = await guard.guarded(proof => publicApi.post<{ purchase_id: string }>(
            `/api/store/${encodeURIComponent(storeId.value)}/orders`, body, { headers: humanProofHeaders(proof) },
        ));
        purchaseId = created.data.purchase_id;
    } catch (err: unknown) {
        submitting.value = false;
        if (err instanceof StoreHumanCheckClosed) return;
        const failure = storeRequestError(err);
        if (failure.code === STORE_RATE_LIMITED) {
            guard.coolDown(failure.retryAfter);
            return;
        }
        if (failure.code === STORE_COUPON_INVALID) {
            dropCoupon();
            couponError.value = '这个券码用不了';
            return;
        }
        submitError.value = failure.message || '下单失败，请稍后再试';
        if (failure.code === 54) void load();
        return;
    }
    try {
        const paid = await guard.guarded(proof => publicApi.post<StorePayEntry>(
            `/api/order/${encodeURIComponent(purchaseId)}/pay`, { wallet: wallet.value, mode: mode.value }, { headers: humanProofHeaders(proof) },
        ));
        if (paid.data.kind === 'url') {
            window.location.assign(paid.data.content);
            return;
        }
        await router.push(`/order/${purchaseId}`);
    } catch (err: unknown) {
        // The order is placed either way; its page lets the buyer try the other wallet.
        const query = storeRequestError(err).code === STORE_PAY_UNAVAILABLE ? { pay: 'unavailable' } : {};
        await router.push({ path: `/order/${purchaseId}`, query });
    } finally {
        submitting.value = false;
    }
}

onMounted(load);
watch(storeId, load);
</script>

<template>
    <StoreShell :line-name="view?.line_name ?? ''" :line-icon="view?.line_icon ?? ''">
        <!-- Right under the line name, above whatever the store shows. -->
        <StoreNoticeCard v-if="!loading && !loadError && view?.open && hasNotice" class="mb-4" :notice="notice" />

        <div v-if="loading" data-testid="store-loading" class="flex h-48 items-center justify-center text-sm text-muted-foreground">
            <Loader2 class="mr-2 h-4 w-4 animate-spin" /> 正在打开网店
        </div>

        <div v-else-if="loadError" data-testid="store-error" class="flex flex-col items-center gap-3 py-16 text-center">
            <AlertTriangle class="h-8 w-8 text-warning" />
            <p class="text-sm text-muted-foreground">
                <template v-if="loadError === 'missing'">
                    <span class="hidden sm:inline">这家店不存在，请向卖家要新的链接</span>
                    <span class="sm:hidden">这家店不存在，请向卖家要新链接</span>
                </template>
                <template v-else>网店暂时打不开，请刷新重试</template>
            </p>
            <Button v-if="loadError === 'failed'" data-testid="store-retry" variant="outline" size="sm" @click="load">重新加载</Button>
        </div>

        <div v-else-if="view && !view.open" data-testid="store-closed" class="flex flex-col items-center gap-3 py-16 text-center">
            <Store class="h-8 w-8 text-muted-foreground" />
            <p class="text-sm text-muted-foreground">这家店暂停营业，请稍后再来</p>
        </div>

        <div v-else-if="view && view.items.length === 0" data-testid="store-empty" class="flex flex-col items-center gap-3 py-16 text-center">
            <Store class="h-8 w-8 text-muted-foreground" />
            <p class="text-sm text-muted-foreground">店里还没有上架商品</p>
        </div>

        <template v-else-if="view">
            <p v-if="chatApp" data-testid="store-in-app" class="mb-4 flex items-center gap-2 rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm text-warning">
                <AlertTriangle class="h-4 w-4 shrink-0" />
                点右上角，用浏览器打开才能付款
            </p>

            <div data-testid="store-layout" class="grid gap-4 pb-24 lg:grid-cols-[minmax(0,1fr)_320px] lg:items-start lg:pb-0">
                <section data-testid="store-items" class="space-y-4" aria-label="商品">
                    <div v-for="group in groups" :key="group.type" data-testid="store-group" role="radiogroup" :aria-label="group.label">
                        <h2 v-if="groups.length > 1" data-testid="store-group-label" class="mb-2 text-sm font-semibold text-muted-foreground">{{ group.label }}</h2>
                        <div class="grid grid-cols-2 gap-2 sm:grid-cols-3">
                            <StoreItemCard
                                v-for="item in group.items"
                                :key="storeItemKey(item)"
                                :item="item"
                                :selected="storeItemKey(item) === selectedKey"
                                @select="pick"
                            />
                        </div>
                    </div>
                </section>

                <section data-testid="store-pay-card" class="space-y-3 rounded-lg border border-border bg-card p-4 lg:sticky lg:top-4" aria-label="付款">
                    <div class="flex items-baseline justify-between gap-2">
                        <h2 class="text-sm font-semibold">付款</h2>
                        <span data-testid="store-pay-item" class="min-w-0 truncate text-sm text-muted-foreground">{{ selected ? storeItemTitle(selected) : '先选一件商品' }}</span>
                    </div>
                    <StoreWalletPicker v-model="wallet" :wallets="view.wallets" :disabled="submitting" />
                    <button
                        v-if="isPhone && view.wallets.length > 0"
                        type="button"
                        data-testid="store-mode-toggle"
                        class="flex items-center gap-1 text-xs text-primary"
                        @click="mode = mode === 'mobile' ? 'scan' : 'mobile'"
                    >
                        <QrCode v-if="mode === 'mobile'" class="h-3.5 w-3.5" />
                        <Smartphone v-else class="h-3.5 w-3.5" />
                        {{ mode === 'mobile' ? '改用扫码' : '改用手机付款' }}
                    </button>
                    <div v-if="view.email_enabled" class="space-y-1.5">
                        <Label for="store-email" class="text-xs text-muted-foreground">邮箱（选填，卡号也发一份过去）</Label>
                        <Input id="store-email" v-model="email" data-testid="store-email" type="email" inputmode="email" autocomplete="email" maxlength="128" placeholder="name@example.com" class="h-10" />
                        <p v-if="emailError" data-testid="store-email-error" class="text-xs text-destructive">{{ emailError }}</p>
                    </div>
                    <p v-if="selected?.sale_ends_at" data-testid="store-sale-until" class="text-xs text-primary">限时折扣至 {{ momentWords(selected.sale_ends_at) }}</p>
                    <div v-if="takesCoupon" class="space-y-1.5">
                        <Label for="store-coupon" class="text-xs text-muted-foreground">优惠券码（选填）</Label>
                        <div class="flex gap-2">
                            <Input
                                id="store-coupon"
                                v-model="couponCode"
                                data-testid="store-coupon"
                                :maxlength="STORE_COUPON_CODE_MAX"
                                autocomplete="off"
                                spellcheck="false"
                                placeholder="有券码就填"
                                class="h-10 min-w-0 flex-1 font-mono uppercase"
                            />
                            <Button data-testid="store-coupon-apply" variant="outline" class="h-10 shrink-0" :disabled="applying || !couponCode.trim() || submitting" @click="applyCoupon()">
                                <Loader2 v-if="applying" class="mr-1.5 h-4 w-4 animate-spin" />
                                使用
                            </Button>
                        </div>
                        <p v-if="couponError" data-testid="store-coupon-error" class="text-xs text-destructive">{{ couponError }}</p>
                        <p v-else-if="appliedCode && quote" data-testid="store-coupon-off" class="text-xs text-primary">券已减 {{ formatYuan(quote.discount_minor) }}</p>
                    </div>
                    <div class="hidden items-center justify-between gap-3 lg:flex">
                        <span class="text-sm text-muted-foreground">合计 <span data-testid="store-total" class="font-mono text-lg font-bold text-foreground">{{ total !== null ? formatYuan(total) : '—' }}</span></span>
                        <Button data-testid="store-pay" :disabled="!canPay" class="min-w-[112px]" @click="pay">
                            <Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />
                            去付款
                        </Button>
                    </div>
                    <p v-if="shownError" data-testid="store-submit-error" class="text-sm text-destructive">{{ shownError }}</p>
                    <p data-testid="store-pay-note" class="text-xs text-muted-foreground">
                        <span class="hidden sm:inline">付款后卡号显示在订单页（留了邮箱也会发过去），请在软件里兑换</span>
                        <span class="sm:hidden">付款后卡号在订单页，请在软件里兑换</span>
                    </p>
                </section>
            </div>

            <!-- Phones keep the total and the pay button in reach at the bottom. -->
            <div data-testid="store-pay-bar" class="fixed inset-x-0 bottom-0 z-10 border-t border-border bg-card px-4 py-3 lg:hidden">
                <div class="mx-auto flex max-w-5xl items-center justify-between gap-3">
                    <span class="text-sm text-muted-foreground">合计 <span data-testid="store-total-phone" class="font-mono text-lg font-bold text-foreground">{{ total !== null ? formatYuan(total) : '—' }}</span></span>
                    <Button data-testid="store-pay-phone" :disabled="!canPay" class="min-w-[112px]" @click="pay">
                        <Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />
                        去付款
                    </Button>
                </div>
            </div>
        </template>

        <StoreHumanDialog :question="guard.question.value" @answer="guard.answer" @another="guard.another" @close="guard.close" />
    </StoreShell>
</template>
