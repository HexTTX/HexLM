<script setup lang="ts">
// PriceFormDialog: creates a price row or changes its price and sale entries. Type, grant and
// edition are the row's key: they are only chosen on creation and read-only afterwards.
import { computed, reactive, watch } from 'vue';
import { useMediaQuery } from '@vueuse/core';
import { Loader2, Pencil, Tag } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import SegmentedSlider, { type SegmentedSliderOption } from '@/components/SegmentedSlider.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useToast } from '@/composables/useToast';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { cn } from '@/lib/utils';
import {
    COIN_TIERS,
    COIN_TIER_NAMES,
    DEFAULT_PRICE_CHANNELS,
    PRICE_AD_DAYS_MAX,
    PRICE_CHANNELS,
    PRICE_COINS_MAX,
    PRICE_CUSTOM_MINUTES_MAX,
    PRICE_FREEZE_DAYS_MAX,
    PRICE_ITEM_TYPE_LABELS,
    PRICE_REBIND_MAX,
    PRICE_SEAT_DAYS_MAX,
    PRICE_TIME_TIERS,
    TIME_CUSTOM_TIER,
    TIME_LIFE_TIER,
    TIME_TIER_MINUTES,
    TIME_TIER_NAMES,
    buildPriceItemCode,
    featCodeValid,
    fenToYuanText,
    parseCount,
    parseYuanToFen,
    priceAmountValid,
    priceChannelsFor,
    priceEditionName,
    priceGrant,
    priceTypeDirectOnly,
    priceTypeTakesEdition,
    type PriceEdition,
    type PriceItemType,
    type PriceRow,
} from '@/types/pricing';
import { formatMinutes } from '@/types/cardBatch';

export interface PriceFormPayload {
    item_type: string;
    item_code: string;
    edition_id: string;
    amount_minor: number;  // Unit: fen
    channels: string[];
}

// The select needs a value for "no edition"; the empty string is what the server stores.
const NO_EDITION = '__all__';

const props = defineProps<{
    open: boolean;
    // The row being edited; null creates a new one.
    row: PriceRow | null;
    itemTypes: string[];
    editions: PriceEdition[];
    // Feature codes the line already uses, offered for a feature sale.
    featCodes: string[];
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: PriceFormPayload];
}>();

const toast = useToast();
const form = reactive({
    type: '',
    timeTier: 'Mont',
    minutes: '',
    coinTier: 'King',
    coins: '',
    count: '1',
    days: '',
    feat: '',
    edition: NO_EDITION,
    price: '',
    channels: [] as string[],
});
const editing = computed(() => Boolean(props.row));
const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];
const selectClass = ['app-control-panel h-9 w-full sm:h-8', dialogSelectTriggerClass];
// Read-only key fields of an existing row, the same height as the inputs beside them.
const readonlyClass = 'flex h-9 min-w-0 items-center gap-2 rounded-md border border-dashed border-border/60 bg-background/40 px-3 text-sm text-muted-foreground sm:h-8';

// Up to six types share a phone-wide row, so the longer ones go by two characters there.
const isPhone = useMediaQuery('(max-width: 639px)');
const PHONE_TYPE_LABELS: Partial<Record<PriceItemType, string>> = { FeatCode: '买断', BizAd: '广告', SeatPack: '席位' };
const typeOptions = computed<SegmentedSliderOption<string>[]>(() => props.itemTypes.map(type => ({
    value: type,
    label: (isPhone.value ? PHONE_TYPE_LABELS[type as PriceItemType] : undefined) ?? PRICE_ITEM_TYPE_LABELS[type as PriceItemType] ?? type,
})));
const rowType = computed(() => (editing.value ? props.row!.item_type : form.type));
const takesEdition = computed(() => priceTypeTakesEdition(rowType.value));
// Ads and seat packs may only be booked on console orders; their other entries stay greyed out.
const allowedChannels = computed(() => priceChannelsFor(rowType.value) as string[]);
const DAYS_FIELDS: Partial<Record<PriceItemType, { label: string; max: number }>> = {
    Freeze: { label: '冻结天数', max: PRICE_FREEZE_DAYS_MAX },
    BizAd: { label: '投放天数', max: PRICE_AD_DAYS_MAX },
    SeatPack: { label: '周期天数', max: PRICE_SEAT_DAYS_MAX },
};
const daysField = computed(() => DAYS_FIELDS[form.type as PriceItemType] ?? null);
const daysMax = computed(() => daysField.value?.max ?? PRICE_FREEZE_DAYS_MAX);
const directOnlyNote = computed(() => {
    if (rowType.value === 'BizAd') return '企业广告只能后台开单';
    if (rowType.value === 'SeatPack') return '席位包只能后台开单';
    return '';
});
const fixedLength = computed(() => {
    if (form.timeTier === TIME_LIFE_TIER) return '永久';
    const minutes = TIME_TIER_MINUTES[form.timeTier];
    return minutes ? formatMinutes(minutes) : '';
});
const existing = computed(() => {
    const row = props.row;
    if (!row) return null;
    return {
        type: PRICE_ITEM_TYPE_LABELS[row.item_type as PriceItemType] ?? row.item_type,
        grant: priceGrant(row.item_type, row.item_code).words,
        edition: priceEditionName(row.edition_id, props.editions) || '不分版本',
    };
});

// Inline hints for a value typed but not valid; empty fields are caught on saving.
const invalid = computed(() => ({
    minutes: form.minutes.trim() !== '' && parseCount(form.minutes, PRICE_CUSTOM_MINUTES_MAX) === null,
    coins: form.coins.trim() !== '' && parseCount(form.coins, PRICE_COINS_MAX) === null,
    count: form.count.trim() !== '' && parseCount(form.count, PRICE_REBIND_MAX) === null,
    days: form.days.trim() !== '' && parseCount(form.days, daysMax.value) === null,
    feat: form.feat.trim() !== '' && !featCodeValid(form.feat.trim()),
    price: form.price.trim() !== '' && !priceAmountValid(parseYuanToFen(form.price) ?? 0),
}));

watch(() => props.open, open => {
    if (!open) return;
    const current = props.row;
    Object.assign(form, {
        type: current?.item_type ?? props.itemTypes[0] ?? '',
        timeTier: 'Mont',
        minutes: '',
        coinTier: 'King',
        coins: '',
        count: '1',
        days: '',
        feat: '',
        edition: NO_EDITION,
        price: current ? fenToYuanText(current.amount_minor) : '',
        channels: current ? [...current.channels] : [...DEFAULT_PRICE_CHANNELS],
    });
}, { immediate: true });

// An edition belongs to TIME and COIN rows only; switching away drops it. An ad or a seat pack
// starts on the console entry it is limited to, and leaving it goes back to the usual default.
watch(() => form.type, (type, before) => {
    if (!priceTypeTakesEdition(type)) form.edition = NO_EDITION;
    if (editing.value) return;
    if (priceTypeDirectOnly(type)) form.channels = priceChannelsFor(type);
    else if (before && priceTypeDirectOnly(before)) form.channels = [...DEFAULT_PRICE_CHANNELS];
});

function focusFirstField(event: Event) {
    event.preventDefault();
    const first = editing.value
        ? document.getElementById('price-form-price')
        : document.querySelector<HTMLElement>(`[data-testid="price-form-type-${form.type}"]`);
    first?.focus();
}

function toggleChannel(value: string, checked: boolean) {
    if (!allowedChannels.value.includes(value)) return;
    const next = new Set(form.channels);
    if (checked) next.add(value);
    else next.delete(value);
    form.channels = PRICE_CHANNELS.map(channel => channel.value).filter(channel => next.has(channel));
}

function submit() {
    let itemCode = props.row?.item_code ?? '';
    if (!editing.value) {
        const built = buildPriceItemCode(form.type, form);
        if ('error' in built) {
            toast.warning(built.error);
            return;
        }
        itemCode = built.code;
    }
    const fen = parseYuanToFen(form.price);
    if (fen === null) {
        toast.warning('价格以元填，最多两位小数');
        return;
    }
    if (!priceAmountValid(fen)) {
        toast.warning('价格要在 0.01 到 1000000 元之间');
        return;
    }
    emit('submit', {
        item_type: props.row?.item_type ?? form.type,
        item_code: itemCode,
        edition_id: props.row?.edition_id ?? (takesEdition.value && form.edition !== NO_EDITION ? form.edition : ''),
        amount_minor: fen,
        channels: [...form.channels],
    });
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="price-form-dialog" :show-close="false" class="max-w-[640px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirstField">
            <DialogHeaderRow
                test-id="price-form"
                :icon="editing ? Pencil : Tag"
                :title="editing ? '编辑价目' : '新建价目'"
                :description="editing ? '只改价格与销售入口，已成交的单不变' : '网店与端内都按这一行现算价格'"
            />
            <div data-testid="price-form-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <!-- An existing row shows its key read-only; only the price and the entries change. -->
                <div v-if="existing" class="grid gap-3 sm:grid-cols-2">
                    <div class="space-y-1.5">
                        <span class="block text-xs font-medium text-muted-foreground">类别</span>
                        <output data-testid="price-form-type-readonly" :class="readonlyClass">{{ existing.type }}</output>
                    </div>
                    <div class="space-y-1.5">
                        <span class="block text-xs font-medium text-muted-foreground">发放内容</span>
                        <output data-testid="price-form-grant-readonly" :class="readonlyClass">
                            <span class="truncate text-foreground">{{ existing.grant }}</span>
                            <span class="ml-auto shrink-0 font-mono text-[11px]">{{ row!.item_code }}</span>
                        </output>
                    </div>
                </div>

                <div v-else class="space-y-1.5">
                    <span id="price-form-type-label" class="block text-xs font-medium text-muted-foreground">类别</span>
                    <SegmentedSlider
                        v-model="form.type"
                        :options="typeOptions"
                        aria-labelledby="price-form-type-label"
                        data-test-id="price-form-type"
                        class="sm:h-8"
                    />
                </div>

                <div class="grid gap-3 sm:grid-cols-2">
                    <template v-if="!editing && form.type === 'TIME'">
                        <div class="space-y-1.5">
                            <Label id="price-form-time-tier-label" class="block text-xs font-medium text-muted-foreground">档位</Label>
                            <Select v-model="form.timeTier">
                                <SelectTrigger data-testid="price-form-time-tier" aria-labelledby="price-form-time-tier-label" :class="selectClass">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="tier in PRICE_TIME_TIERS" :key="tier" :value="tier">{{ TIME_TIER_NAMES[tier] }}</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <div v-if="form.timeTier === TIME_CUSTOM_TIER" class="space-y-1.5">
                            <Label for="price-form-minutes" class="block text-xs font-medium text-muted-foreground">分钟数</Label>
                            <Input
                                id="price-form-minutes"
                                v-model="form.minutes"
                                data-testid="price-form-minutes"
                                inputmode="numeric"
                                autocomplete="off"
                                :placeholder="`1 到 ${PRICE_CUSTOM_MINUTES_MAX}`"
                                :class="[...inputClass, 'font-mono tabular-nums']"
                            />
                            <p v-if="invalid.minutes" data-testid="price-form-minutes-invalid" class="truncate text-[11px] text-warning">要是 1 到 {{ PRICE_CUSTOM_MINUTES_MAX }} 的整数</p>
                        </div>
                        <div v-else class="space-y-1.5">
                            <span class="block text-xs font-medium text-muted-foreground">时长</span>
                            <output data-testid="price-form-length" :class="readonlyClass">{{ fixedLength }}</output>
                        </div>
                    </template>

                    <template v-else-if="!editing && form.type === 'COIN'">
                        <div class="space-y-1.5">
                            <Label id="price-form-coin-tier-label" class="block text-xs font-medium text-muted-foreground">档名</Label>
                            <Select v-model="form.coinTier">
                                <SelectTrigger data-testid="price-form-coin-tier" aria-labelledby="price-form-coin-tier-label" :class="selectClass">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="tier in COIN_TIERS" :key="tier" :value="tier">{{ COIN_TIER_NAMES[tier] }}</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <div class="space-y-1.5">
                            <Label for="price-form-coins" class="block text-xs font-medium text-muted-foreground">点数</Label>
                            <Input
                                id="price-form-coins"
                                v-model="form.coins"
                                data-testid="price-form-coins"
                                inputmode="numeric"
                                autocomplete="off"
                                placeholder="1 到 10 亿"
                                :class="[...inputClass, 'font-mono tabular-nums']"
                            />
                            <p v-if="invalid.coins" data-testid="price-form-coins-invalid" class="truncate text-[11px] text-warning">要是 1 到 10 亿的整数</p>
                        </div>
                    </template>

                    <div v-else-if="!editing && form.type === 'ReBind'" class="space-y-1.5">
                        <Label for="price-form-count" class="block text-xs font-medium text-muted-foreground">张数</Label>
                        <Input
                            id="price-form-count"
                            v-model="form.count"
                            data-testid="price-form-count"
                            inputmode="numeric"
                            autocomplete="off"
                            :placeholder="`1 到 ${PRICE_REBIND_MAX}，一张换一次机`"
                            :class="[...inputClass, 'font-mono tabular-nums']"
                        />
                        <p v-if="invalid.count" data-testid="price-form-count-invalid" class="truncate text-[11px] text-warning">要是 1 到 {{ PRICE_REBIND_MAX }} 的整数</p>
                    </div>

                    <div v-else-if="!editing && daysField" class="space-y-1.5">
                        <Label for="price-form-days" class="block text-xs font-medium text-muted-foreground">{{ daysField.label }}</Label>
                        <Input
                            id="price-form-days"
                            v-model="form.days"
                            data-testid="price-form-days"
                            inputmode="numeric"
                            autocomplete="off"
                            :placeholder="`1 到 ${daysMax}`"
                            :class="[...inputClass, 'font-mono tabular-nums']"
                        />
                        <p v-if="invalid.days" data-testid="price-form-days-invalid" class="truncate text-[11px] text-warning">要是 1 到 {{ daysMax }} 的整数</p>
                    </div>

                    <div v-else-if="!editing && form.type === 'FeatCode'" class="min-w-0 space-y-1.5">
                        <Label for="price-form-feat" class="block text-xs font-medium text-muted-foreground">功能码</Label>
                        <Input
                            id="price-form-feat"
                            v-model="form.feat"
                            data-testid="price-form-feat"
                            autocomplete="off"
                            spellcheck="false"
                            maxlength="32"
                            placeholder="如 export_pdf"
                            :class="[...inputClass, 'font-mono']"
                        />
                        <p v-if="invalid.feat" data-testid="price-form-feat-invalid" class="truncate text-[11px] text-warning">小写字母开头，最多 32 位</p>
                        <div v-if="featCodes.length" data-testid="price-form-feat-codes" class="flex flex-wrap gap-1.5">
                            <button
                                v-for="code in featCodes"
                                :key="code"
                                type="button"
                                data-testid="price-form-feat-code"
                                :aria-pressed="form.feat.trim() === code"
                                :class="cn(
                                    'inline-flex h-6 items-center rounded-md border px-2 font-mono text-[11px] transition-colors',
                                    form.feat.trim() === code ? 'border-primary/40 bg-primary/10 text-primary' : 'border-dashed border-border/70 text-muted-foreground hover:border-primary/30 hover:text-foreground',
                                )"
                                @click="form.feat = code"
                            >{{ code }}</button>
                        </div>
                    </div>

                    <div v-if="takesEdition" class="space-y-1.5">
                        <span id="price-form-edition-label" class="block text-xs font-medium text-muted-foreground">版本</span>
                        <output v-if="existing" data-testid="price-form-edition-readonly" :class="readonlyClass">{{ existing.edition }}</output>
                        <Select v-else v-model="form.edition">
                            <SelectTrigger data-testid="price-form-edition" aria-labelledby="price-form-edition-label" :class="selectClass">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem :value="NO_EDITION">不分版本</SelectItem>
                                <SelectItem v-for="edition in editions" :key="edition.edition_id" :value="edition.edition_id">{{ edition.name }}</SelectItem>
                            </SelectContent>
                        </Select>
                    </div>

                    <div class="space-y-1.5">
                        <Label for="price-form-price" class="block text-xs font-medium text-muted-foreground">价格</Label>
                        <div class="relative">
                            <span class="pointer-events-none absolute inset-y-0 left-3 flex items-center text-xs text-muted-foreground">¥</span>
                            <Input
                                id="price-form-price"
                                v-model="form.price"
                                data-testid="price-form-price"
                                inputmode="decimal"
                                autocomplete="off"
                                placeholder="0.01 到 1000000"
                                :class="[...inputClass, 'pl-7 font-mono tabular-nums']"
                            />
                        </div>
                        <p v-if="invalid.price" data-testid="price-form-price-invalid" class="truncate text-[11px] text-warning">以元填，最多两位小数</p>
                    </div>
                </div>

                <div class="space-y-1.5">
                    <div class="flex items-center justify-between gap-2">
                        <span id="price-form-channels-label" class="block text-xs font-medium text-muted-foreground">销售入口</span>
                        <span v-if="form.channels.length === 0" data-testid="price-form-off-sale" class="truncate text-[11px] text-muted-foreground">都不勾即暂不销售</span>
                        <span v-else-if="directOnlyNote" data-testid="price-form-ad-direct" class="truncate text-[11px] text-muted-foreground">{{ directOnlyNote }}</span>
                    </div>
                    <div role="group" aria-labelledby="price-form-channels-label" class="grid grid-cols-2 gap-2 sm:grid-cols-4">
                        <label
                            v-for="channel in PRICE_CHANNELS"
                            :key="channel.value"
                            :data-testid="`price-form-channel-tile-${channel.value}`"
                            :class="cn(
                                'flex h-9 items-center gap-2 rounded-md border px-3 text-xs transition-colors sm:h-8',
                                !allowedChannels.includes(channel.value)
                                    ? 'cursor-not-allowed border-muted/60 bg-muted/20 text-muted-foreground opacity-50'
                                    : form.channels.includes(channel.value)
                                        ? 'cursor-pointer border-primary/40 bg-primary/10 text-primary'
                                        : 'cursor-pointer border-muted/60 bg-muted/30 text-muted-foreground hover:border-primary/30 dark:bg-muted/20',
                            )"
                        >
                            <input
                                type="checkbox"
                                :data-testid="`price-form-channel-${channel.value}`"
                                :checked="form.channels.includes(channel.value)"
                                :disabled="!allowedChannels.includes(channel.value)"
                                class="h-3.5 w-3.5 shrink-0 accent-primary"
                                @change="toggleChannel(channel.value, ($event.target as HTMLInputElement).checked)"
                            >
                            <span class="truncate">{{ channel.label }}</span>
                        </label>
                    </div>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="price-form-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    {{ editing ? '保存' : '创建' }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
