<script setup lang="ts">
// OrderCreateDialog: makes a console order. A personal order goes to an identity found
// on the line by user name, email or phone; an ad order goes to an advertiser by name; a seat order
// renews an organization of the line or adds seats to it. The amount comes from the price list and
// nothing goes out until the offline payment is booked.
import { computed, reactive, ref, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { FilePlus2, Loader2, Search } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import SegmentedSlider, { type SegmentedSliderOption } from '@/components/SegmentedSlider.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import api from '@/lib/axios';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { cn } from '@/lib/utils';
import { useAppStore } from '@/stores/app';
import type { CardRedeemer } from '@/types/cardBatch';
import type { Enterprise } from '@/types/enterprise';
import { endUserDisplayName } from '@/types/endUser';
import {
    ORDER_ADVERTISER_MAX,
    ORDER_NOTE_MAX,
    ORDER_USER_ITEM_TYPES,
    SEAT_ORDER_SEATS_MAX,
    orderItemKey,
    orderItemWords,
    parseSeatOrderCode,
    seatOrderAmount,
    seatRemainingDays,
    type OrderBuyerKind,
    type OrderItem,
    type SeatAction,
} from '@/types/order';
import { formatFen, parseCount } from '@/types/pricing';
import { getErrorMessage } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';

export interface OrderCreatePayload {
    app_id: string;
    buyer: OrderBuyerKind;
    end_user_id: string;
    advertiser: string;
    organization_id: string;
    seat_action: string;
    seats: number;
    item_type: string;
    item_code: string;
    edition: string;
    note: string;
}

/** A seat order started from the enterprise page: line, organization and action already chosen. */
export interface OrderCreatePrefill {
    appId: string;
    organizationId: string;
    seatAction: SeatAction;
}

const props = defineProps<{
    open: boolean;
    submitting: boolean;
    // The line picked at the top of the console, offered first.
    defaultAppId: string | null;
    prefill?: OrderCreatePrefill | null;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: OrderCreatePayload];
}>();

const appStore = useAppStore();

const form = reactive({
    appId: '',
    buyer: 'user' as OrderBuyerKind,
    keyword: '',
    endUserId: '',
    advertiser: '',
    organizationId: '',
    seatAction: 'renew' as SeatAction,
    seats: '',
    item: '',
    note: '',
});
const items = ref<OrderItem[]>([]);
const itemsLoading = ref(false);
const itemsError = ref('');
const candidates = ref<CardRedeemer[]>([]);
const searching = ref(false);
const searched = ref('');
const searchError = ref('');
// The line's enabled organizations, and whether the line takes enterprises at all.
const organizations = ref<Enterprise[]>([]);
const organizationsOpen = ref(false);
const organizationsLoading = ref(false);
const organizationsError = ref('');

const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];
const selectClass = ['app-control-panel h-9 w-full sm:h-8', dialogSelectTriggerClass];

// Organizations buy on lines that take them; one already picked keeps its option while the line loads.
const buyerOptions = computed<SegmentedSliderOption<OrderBuyerKind>[]>(() => [
    { value: 'user', label: '个人' },
    { value: 'ad', label: '广告主' },
    ...(organizationsOpen.value || form.buyer === 'org' ? [{ value: 'org' as const, label: '企业' }] : []),
]);

// Ads go to advertisers, seat packs to organizations, and neither buys anything else.
const offered = computed(() => items.value.filter(item => {
    if (form.buyer === 'ad') return item.item_type === 'BizAd';
    if (form.buyer === 'org') return item.item_type === 'SeatPack';
    return ORDER_USER_ITEM_TYPES.includes(item.item_type);
}));
const pickedItem = computed(() => offered.value.find(item => orderItemKey(item) === form.item) ?? null);
const advertiser = computed(() => form.advertiser.trim());
const advertiserInvalid = computed(() => [...advertiser.value].length > ORDER_ADVERTISER_MAX);
const note = computed(() => form.note.trim());
const noteInvalid = computed(() => [...note.value].length > ORDER_NOTE_MAX);

const pickedOrganization = computed(() => organizations.value.find(org => org.organization_id === form.organizationId) ?? null);
// An add-on fills up to the end date, so an organization without one, or past it, renews first.
const addBlocked = computed(() => {
    const org = pickedOrganization.value;
    return org !== null && seatRemainingDays(org.expires_at) === 0;
});
const seatActionOptions = computed<SegmentedSliderOption<SeatAction>[]>(() => [
    { value: 'renew', label: '续期' },
    { value: 'add', label: '加购', disabled: addBlocked.value },
]);
const seats = computed(() => parseCount(form.seats, SEAT_ORDER_SEATS_MAX));
const seatsInvalid = computed(() => form.seats.trim() !== '' && seats.value === null);
// How the amount comes about, the way the server prices it.
const seatQuote = computed(() => {
    const item = pickedItem.value;
    const org = pickedOrganization.value;
    const count = seats.value;
    const terms = item ? parseSeatOrderCode(item.item_code) : null;
    if (!item || !org || !count || !terms) return null;
    const unit = formatFen(item.amount_minor);
    if (form.seatAction === 'renew') {
        return { formula: `${unit} × ${count} 席`, total: formatFen(seatOrderAmount(item.amount_minor, count, terms.periodDays, null)) };
    }
    const remaining = seatRemainingDays(org.expires_at);
    if (remaining === 0) return null;
    return {
        formula: `${unit} × ${count} 席 × 剩余 ${remaining} 天 ÷ ${terms.periodDays} 天`,
        total: formatFen(seatOrderAmount(item.amount_minor, count, terms.periodDays, remaining)),
    };
});

const buyerReady = computed(() => {
    if (form.buyer === 'user') return form.endUserId !== '';
    if (form.buyer === 'ad') return advertiser.value !== '' && !advertiserInvalid.value;
    return pickedOrganization.value !== null && seats.value !== null && !(form.seatAction === 'add' && addBlocked.value);
});
const canSubmit = computed(() => form.appId !== '' && buyerReady.value && pickedItem.value !== null && !noteInvalid.value && !props.submitting);

const itemsNoneWords = computed(() => {
    if (form.buyer === 'ad') return { full: '这条线还没有企业广告的价目，先到商品定价新建', short: '还没有企业广告的价目' };
    if (form.buyer === 'org') return { full: '这条线还没有席位包的价目，先到商品定价新建', short: '还没有席位包的价目' };
    return { full: '这条线还没有勾后台开单的价目，先到商品定价勾上', short: '还没有能后台开单的价目' };
});

let itemsRequest = 0;
let itemsFor = '';
async function loadItems(appId: string) {
    const request = ++itemsRequest;
    itemsFor = appId;
    items.value = [];
    itemsError.value = '';
    if (!appId) return;
    itemsLoading.value = true;
    try {
        const response = await api.get<{ items: OrderItem[] }>('/market/orders/items', { params: { app_id: appId } });
        if (request === itemsRequest) items.value = response.data.items ?? [];
    } catch (err: unknown) {
        if (request === itemsRequest) itemsError.value = getErrorMessage(err, '价目暂时读不到，请稍后再试');
    } finally {
        if (request === itemsRequest) itemsLoading.value = false;
    }
}

let organizationsRequest = 0;
async function loadOrganizations(appId: string) {
    const request = ++organizationsRequest;
    organizations.value = [];
    organizationsOpen.value = false;
    organizationsError.value = '';
    if (!appId) return;
    organizationsLoading.value = true;
    try {
        const response = await api.get<{ items: Enterprise[]; enterprise_enabled?: boolean }>('/license/enterprises', { params: { app_id: appId } });
        if (request !== organizationsRequest) return;
        organizations.value = (response.data.items ?? []).filter(org => org.status === 'active');
        organizationsOpen.value = response.data.enterprise_enabled !== false;
    } catch (err: unknown) {
        if (request === organizationsRequest) organizationsError.value = getErrorMessage(err, '企业暂时读不到，请稍后再试');
    } finally {
        if (request !== organizationsRequest) return;
        organizationsLoading.value = false;
        // A line that turned out to take no enterprises sells to people and advertisers only.
        if (!organizationsOpen.value && !organizationsError.value && form.buyer === 'org') form.buyer = 'user';
    }
}

function loadLine(appId: string) {
    void loadItems(appId);
    void loadOrganizations(appId);
}

let buyersRequest = 0;
async function searchBuyers() {
    const request = ++buyersRequest;
    const keyword = form.keyword.trim();
    if (!keyword || !form.appId) {
        candidates.value = [];
        searched.value = searchError.value = '';
        return;
    }
    searching.value = true;
    try {
        const response = await api.get<{ items: CardRedeemer[] }>('/market/orders/buyers', { params: { app_id: form.appId, q: keyword } });
        if (request !== buyersRequest) return;
        candidates.value = response.data.items ?? [];
        searched.value = keyword;
        searchError.value = '';
        if (!candidates.value.some(candidate => candidate.id === form.endUserId)) form.endUserId = candidates.value.length === 1 ? candidates.value[0]!.id : '';
    } catch (err: unknown) {
        if (request === buyersRequest) searchError.value = getErrorMessage(err, '暂时找不到买家，请稍后再试');
    } finally {
        if (request === buyersRequest) searching.value = false;
    }
}
const searchLater = useDebounceFn(searchBuyers, 300);

watch(() => props.open, open => {
    if (!open) return;
    const known = (appId: string | null | undefined) => Boolean(appId) && appStore.apps.some(app => app.app_id === appId);
    const prefill = props.prefill && known(props.prefill.appId) ? props.prefill : null;
    const line = prefill?.appId ?? (known(props.defaultAppId) ? props.defaultAppId! : appStore.apps[0]?.app_id ?? '');
    Object.assign(form, {
        appId: line,
        buyer: prefill ? 'org' : 'user',
        keyword: '',
        endUserId: '',
        advertiser: '',
        organizationId: prefill?.organizationId ?? '',
        seatAction: prefill?.seatAction ?? 'renew',
        seats: '',
        item: '',
        note: '',
    });
    candidates.value = [];
    searched.value = searchError.value = '';
    loadLine(line);
}, { immediate: true });

// Another line has other identities, organizations and price rows.
watch(() => form.appId, line => {
    if (!props.open || line === itemsFor) return;
    form.endUserId = form.keyword = form.item = form.organizationId = '';
    candidates.value = [];
    searched.value = '';
    loadLine(line);
});
watch(() => form.buyer, () => {
    if (!pickedItem.value) form.item = '';
});
watch(() => form.keyword, () => { void searchLater(); });

// A renewal starts from the organization's seats, an add-on from none; an organization that
// cannot take an add-on renews first.
watch([pickedOrganization, () => form.seatAction, addBlocked], ([org, action, blocked]) => {
    if (action === 'add' && blocked) {
        form.seatAction = 'renew';
        return;
    }
    form.seats = action === 'renew' && org && org.seat_cap > 0 ? String(org.seat_cap) : '';
});

function focusFirst(event: Event) {
    event.preventDefault();
    document.querySelector<HTMLElement>('[data-testid="order-create-app"]')?.focus();
}

function submit() {
    const item = pickedItem.value;
    if (!canSubmit.value || !item) return;
    const org = form.buyer === 'org';
    emit('submit', {
        app_id: form.appId,
        buyer: form.buyer,
        end_user_id: form.buyer === 'user' ? form.endUserId : '',
        advertiser: form.buyer === 'ad' ? advertiser.value : '',
        organization_id: org ? form.organizationId : '',
        seat_action: org ? form.seatAction : '',
        seats: org ? seats.value ?? 0 : 0,
        item_type: item.item_type,
        item_code: item.item_code,
        edition: item.edition ?? '',
        note: note.value,
    });
}

function contactWords(candidate: CardRedeemer): string {
    return [candidate.email_masked, candidate.phone_masked].filter(Boolean).join(' · ');
}

// Each organization with its seats and its end, the way the enterprise list writes them.
function organizationWords(org: Enterprise): string {
    if (org.seat_cap === 0) return '未开通';
    if (!org.expires_at) return `${org.seat_cap} 席 · 不到期`;
    if (seatRemainingDays(org.expires_at) === 0) return `${org.seat_cap} 席 · 已到期`;
    return `${org.seat_cap} 席 · 到期 ${formatDateTime(org.expires_at, 'date')}`;
}

function itemPriceWords(item: OrderItem): string {
    return item.item_type === 'SeatPack' ? `${formatFen(item.amount_minor)} / 席` : formatFen(item.amount_minor);
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="order-create-dialog" :show-close="false" class="max-w-[640px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirst">
            <DialogHeaderRow test-id="order-create" :icon="FilePlus2" title="后台开单" description="线下收款，登记收款后才发放" />
            <div data-testid="order-create-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <div class="grid gap-3 sm:grid-cols-2">
                    <div class="space-y-1.5">
                        <Label id="order-create-app-label" class="block text-xs font-medium text-muted-foreground">软件线</Label>
                        <Select v-model="form.appId">
                            <SelectTrigger data-testid="order-create-app" aria-labelledby="order-create-app-label" :class="selectClass">
                                <SelectValue placeholder="选择软件线" />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem v-for="app in appStore.apps" :key="app.app_id" :value="app.app_id">{{ app.name }}</SelectItem>
                            </SelectContent>
                        </Select>
                    </div>
                    <div class="space-y-1.5">
                        <span id="order-create-buyer-label" class="block text-xs font-medium text-muted-foreground">买家</span>
                        <SegmentedSlider
                            v-model="form.buyer"
                            :options="buyerOptions"
                            aria-labelledby="order-create-buyer-label"
                            data-test-id="order-create-buyer"
                            class="sm:h-8"
                        />
                    </div>
                </div>

                <div v-if="form.buyer === 'user'" class="space-y-1.5">
                    <Label for="order-create-keyword" class="block text-xs font-medium text-muted-foreground">用户</Label>
                    <div class="relative">
                        <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                        <Input
                            id="order-create-keyword"
                            v-model="form.keyword"
                            data-testid="order-create-keyword"
                            autocomplete="off"
                            spellcheck="false"
                            placeholder="用户名、邮箱或手机号"
                            :class="[...inputClass, 'pl-9']"
                        />
                    </div>
                    <p v-if="searchError" data-testid="order-create-buyers-error" class="truncate text-[11px] text-destructive">{{ searchError }}</p>
                    <p v-else-if="searching && candidates.length === 0" class="text-[11px] text-muted-foreground">正在查找</p>
                    <p v-else-if="searched && candidates.length === 0" data-testid="order-create-buyers-none" class="truncate text-[11px] text-muted-foreground">
                        这条线上没找到；企业身份不在这里开单
                    </p>
                    <div v-if="candidates.length > 0" data-testid="order-create-buyers" role="radiogroup" aria-label="选择买家" class="max-h-36 space-y-1 overflow-y-auto">
                        <label
                            v-for="candidate in candidates"
                            :key="candidate.id"
                            data-testid="order-create-buyer-option"
                            :class="cn(
                                'flex h-9 cursor-pointer items-center gap-2.5 rounded-md border px-3 text-xs sm:h-8',
                                form.endUserId === candidate.id ? 'border-primary bg-primary/5' : 'border-border/70 hover:border-primary/40',
                            )"
                        >
                            <input v-model="form.endUserId" type="radio" name="order-create-buyer" class="accent-primary" :value="candidate.id" />
                            <span class="min-w-0 truncate font-medium text-foreground">{{ endUserDisplayName(candidate) }}</span>
                            <span class="ml-auto min-w-0 truncate text-muted-foreground">{{ contactWords(candidate) }}</span>
                        </label>
                    </div>
                </div>

                <div v-else-if="form.buyer === 'ad'" class="space-y-1.5">
                    <div class="flex items-center justify-between">
                        <Label for="order-create-advertiser" class="text-xs font-medium text-muted-foreground">广告主</Label>
                        <span :class="['font-mono text-[11px] tabular-nums', advertiserInvalid ? 'text-destructive' : 'text-muted-foreground']">{{ [...advertiser].length }} / {{ ORDER_ADVERTISER_MAX }}</span>
                    </div>
                    <Input
                        id="order-create-advertiser"
                        v-model="form.advertiser"
                        data-testid="order-create-advertiser"
                        autocomplete="off"
                        placeholder="公司或品牌名称"
                        :class="inputClass"
                    />
                </div>

                <div v-else class="space-y-1.5">
                    <Label id="order-create-org-label" class="block text-xs font-medium text-muted-foreground">企业</Label>
                    <Select v-model="form.organizationId" :disabled="organizations.length === 0">
                        <SelectTrigger data-testid="order-create-org" aria-labelledby="order-create-org-label" :class="selectClass">
                            <SelectValue :placeholder="organizationsLoading ? '正在读取企业' : '选择这条线上的企业'" />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem v-for="org in organizations" :key="org.organization_id" :value="org.organization_id">
                                {{ org.name }} · {{ organizationWords(org) }}
                            </SelectItem>
                        </SelectContent>
                    </Select>
                    <p v-if="organizationsError" data-testid="order-create-orgs-error" class="truncate text-[11px] text-destructive">{{ organizationsError }}</p>
                    <p v-else-if="!organizationsLoading && organizations.length === 0" data-testid="order-create-orgs-none" class="truncate text-[11px] text-muted-foreground">
                        <span class="max-sm:hidden">这条线还没有启用着的企业，先到企业用户新建</span>
                        <span class="sm:hidden">还没有启用着的企业</span>
                    </p>
                </div>

                <div class="space-y-1.5">
                    <Label id="order-create-item-label" class="block text-xs font-medium text-muted-foreground">商品</Label>
                    <Select v-model="form.item" :disabled="offered.length === 0">
                        <SelectTrigger data-testid="order-create-item" aria-labelledby="order-create-item-label" :class="selectClass">
                            <SelectValue :placeholder="itemsLoading ? '正在读取价目' : '选择这一单卖什么'" />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem v-for="item in offered" :key="orderItemKey(item)" :value="orderItemKey(item)">
                                {{ orderItemWords(item) }} · {{ itemPriceWords(item) }}
                            </SelectItem>
                        </SelectContent>
                    </Select>
                    <p v-if="itemsError" data-testid="order-create-items-error" class="truncate text-[11px] text-destructive">{{ itemsError }}</p>
                    <p v-else-if="!itemsLoading && form.appId && offered.length === 0" data-testid="order-create-items-none" class="truncate text-[11px] text-muted-foreground">
                        <span class="max-sm:hidden">{{ itemsNoneWords.full }}</span>
                        <span class="sm:hidden">{{ itemsNoneWords.short }}</span>
                    </p>
                </div>

                <div v-if="form.buyer === 'org'" data-testid="order-create-seat" class="space-y-1.5">
                    <div class="grid gap-3 sm:grid-cols-2">
                        <div class="space-y-1.5">
                            <div class="flex items-center justify-between gap-2">
                                <span id="order-create-seat-action-label" class="block text-xs font-medium text-muted-foreground">席位单</span>
                                <span v-if="addBlocked" data-testid="order-create-renew-first" class="truncate text-[11px] text-muted-foreground">先续期才能加购</span>
                            </div>
                            <SegmentedSlider
                                v-model="form.seatAction"
                                :options="seatActionOptions"
                                aria-labelledby="order-create-seat-action-label"
                                data-test-id="order-create-seat-action"
                                class="sm:h-8"
                            />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="order-create-seats" class="block text-xs font-medium text-muted-foreground">{{ form.seatAction === 'add' ? '加几席' : '席位数' }}</Label>
                            <Input
                                id="order-create-seats"
                                v-model="form.seats"
                                data-testid="order-create-seats"
                                inputmode="numeric"
                                autocomplete="off"
                                :placeholder="`1 到 ${SEAT_ORDER_SEATS_MAX}`"
                                :class="[...inputClass, 'font-mono tabular-nums']"
                            />
                        </div>
                    </div>
                    <p v-if="seatsInvalid" data-testid="order-create-seats-invalid" class="truncate text-[11px] text-warning">席位数要是 1 到 {{ SEAT_ORDER_SEATS_MAX }} 的整数</p>
                    <p v-else-if="seatQuote" data-testid="order-create-seat-quote" class="flex min-w-0 items-center gap-2 text-[11px] text-muted-foreground">
                        <span class="min-w-0 truncate">{{ seatQuote.formula }}</span>
                        <span class="ml-auto shrink-0 font-mono font-medium tabular-nums text-foreground">{{ seatQuote.total }}</span>
                    </p>
                </div>

                <div class="space-y-1.5">
                    <div class="flex items-center justify-between">
                        <Label for="order-create-note" class="text-xs font-medium text-muted-foreground">备注</Label>
                        <span :class="['font-mono text-[11px] tabular-nums', noteInvalid ? 'text-destructive' : 'text-muted-foreground']">{{ [...note].length }} / {{ ORDER_NOTE_MAX }}</span>
                    </div>
                    <Textarea
                        id="order-create-note"
                        v-model="form.note"
                        data-testid="order-create-note"
                        rows="2"
                        placeholder="选填，只给后台看"
                        :class="cn('app-control-panel', dialogTextareaClass, 'min-h-[60px] resize-none text-sm')"
                    />
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="order-create-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="!canSubmit" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    开单
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
