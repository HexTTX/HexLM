<script setup lang="ts">
// AppProductLineCard: splits one app into ranked product lines (e.g. basic / pro / ultimate). The main line is the
// base, with quotas from the device session card; each higher line adds device, session and rebind bonuses on top
// and unlocks feature keys, inheriting the keys of every lower line. A user holding several lines gets only the
// highest one. Every sale line can be bought by anyone; user tiers only add perks (discounts, upgrade offers,
// trials). Only beta lines take a tier threshold.
import { computed, ref, watch } from 'vue';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Button, TooltipButton } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import SegmentedSlider, { type SegmentedSliderOption } from '@/components/SegmentedSlider.vue';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { cn } from '@/lib/utils';
import { tileBase, tileOff, tileOn } from './tileStyles';
import { TIER_COUNT_DEFAULT, normalizeTierCount } from './tierLevels';
import { AlertTriangle, ChevronDown, ChevronUp, Plus, Split, Trash2, X } from 'lucide-vue-next';
import { DEFAULT_LINE_EDITIONS, type LineEdition, type LineEditionSet } from '@/types/linePolicy';

type LineKind = 'sale' | 'beta';

interface ProductLine {
    id: number;
    // Server id of a saved edition; empty for the main line and for new lines.
    editionId: string;
    main: boolean;
    name: string;
    code: string;
    kind: LineKind;
    // Added on top of the main line's quotas; only the highest line a user holds counts.
    deviceBonus: string | number;
    sessionBonus: string | number;
    rebindBonus: string | number;
    // Own feature keys; keys of lower lines are inherited.
    features: string[];
    // Tier selects hold '0' for off, otherwise the lowest tier number that qualifies.
    discountTier: string;
    discountRate: string | number;
    upgradeTier: string;
    upgradeRate: string | number;
    trialTier: string;
    trialDays: string | number;
    betaTier: string;
}

const props = withDefaults(defineProps<{
    tierCount?: string | number;
}>(), {
    tierCount: TIER_COUNT_DEFAULT,
});

const MAX_LINES = 8;
const LINE_CODE_PATTERN = /^[a-z][a-z0-9-]{1,31}$/;
const FEATURE_KEY_PATTERN = /^[a-z][a-z0-9_-]{0,31}$/;
const MAX_FEATURES = 20;

const KIND_OPTIONS: SegmentedSliderOption<LineKind>[] = [
    { value: 'sale', label: '售卖' },
    { value: 'beta', label: '内测' },
];

const DELETE_NOTICE = '删除后，这条线路的配置会被移除，绑定到它的商品需要重新指定线路。';

let nextId = 1;
const createLine = (overrides: Partial<ProductLine>): ProductLine => ({
    id: nextId++,
    editionId: '',
    main: false,
    name: '',
    code: '',
    kind: 'sale',
    deviceBonus: 1,
    sessionBonus: 0,
    rebindBonus: 1,
    features: [],
    discountTier: '3',
    discountRate: 95,
    upgradeTier: '2',
    upgradeRate: 90,
    trialTier: '3',
    trialDays: 3,
    betaTier: '3',
    ...overrides,
});

// Stored per line: the editions and the main line's features in one set, the main line's level
// discount with the user level settings. Without bindings the card keeps its own copies.
const editionSet = defineModel<LineEditionSet>('editions', { default: () => structuredClone(DEFAULT_LINE_EDITIONS) });
const mainDiscountLevel = defineModel<number>('mainDiscountLevel', { default: 3 });
const mainDiscountRate = defineModel<number>('mainDiscountRate', { default: 95 });

// A cleared number box saves as-is so the server can name the field; everything else is a number.
const toNumber = (value: string | number) => (value === '' ? value : Number(value)) as number;

// The main line is the app itself: always on sale, never deleted, and its name is fixed.
const toLines = (set: LineEditionSet, discountLevel: number, discountRate: number): ProductLine[] => [
    createLine({
        main: true, name: '主线', code: 'main', deviceBonus: 0, rebindBonus: 0, upgradeTier: '0', trialTier: '0',
        features: [...set.base_feat_codes], discountTier: String(discountLevel), discountRate,
    }),
    ...set.editions.map(edition => createLine({
        editionId: edition.edition_id, name: edition.name, code: edition.code, kind: edition.kind,
        deviceBonus: edition.device_bonus, sessionBonus: edition.session_bonus, rebindBonus: edition.rebind_bonus,
        features: [...edition.feat_codes],
        discountTier: String(edition.discount_level), discountRate: edition.discount_rate,
        upgradeTier: String(edition.upgrade_level), upgradeRate: edition.upgrade_rate,
        trialTier: String(edition.trial_level), trialDays: edition.trial_days,
        betaTier: String(edition.beta_min_level),
    })),
];

const fromLines = (list: ProductLine[]) => {
    const [main, ...rest] = list;
    return {
        set: {
            base_feat_codes: [...(main?.features ?? [])],
            editions: rest.map((line): LineEdition => ({
                edition_id: line.editionId, code: line.code, name: line.name, kind: line.kind,
                device_bonus: toNumber(line.deviceBonus), session_bonus: toNumber(line.sessionBonus),
                rebind_bonus: toNumber(line.rebindBonus), feat_codes: [...line.features],
                discount_level: Number(line.discountTier), discount_rate: toNumber(line.discountRate),
                upgrade_level: Number(line.upgradeTier), upgrade_rate: toNumber(line.upgradeRate),
                trial_level: Number(line.trialTier), trial_days: toNumber(line.trialDays),
                beta_min_level: Number(line.betaTier),
            })),
        },
        discountLevel: Number(main?.discountTier ?? 0),
        discountRate: toNumber(main?.discountRate ?? 95),
    };
};

const lines = ref<ProductLine[]>(toLines(editionSet.value, mainDiscountLevel.value, mainDiscountRate.value));
const selectedId = ref(lines.value[0]!.id);

// Two-way sync: edits here go out as whole values, each model only when its part changed; values
// coming in (load, discard, save) rebuild the list. Both sides compare a canonical form, so an echo
// of our own edit never rebuilds.
const canonical = (list: ProductLine[]) => JSON.stringify(fromLines(list));
let synced = canonical(lines.value);
watch(lines, list => {
    const next = canonical(list);
    if (next === synced) return;
    const before = JSON.parse(synced) as ReturnType<typeof fromLines>;
    synced = next;
    const out = fromLines(list);
    if (JSON.stringify(out.set) !== JSON.stringify(before.set)) editionSet.value = out.set;
    if (out.discountLevel !== before.discountLevel) mainDiscountLevel.value = out.discountLevel;
    if (out.discountRate !== before.discountRate) mainDiscountRate.value = out.discountRate;
}, { deep: true });
watch([editionSet, mainDiscountLevel, mainDiscountRate], ([set, level, rate]) => {
    const incoming = toLines(set, level, rate);
    const next = canonical(incoming);
    if (next === synced) return;
    synced = next;
    const keepIndex = selectedIndex.value;
    lines.value = incoming;
    selectedId.value = incoming[Math.min(keepIndex, incoming.length - 1)]!.id;
}, { deep: true });
const selected = computed(() => lines.value.find(line => line.id === selectedId.value) ?? lines.value[0]!);
// List order is the rank: the main line is always first (lowest), later lines rank higher.
const selectedIndex = computed(() => Math.max(0, lines.value.findIndex(line => line.id === selected.value.id)));

const moveLine = (delta: number) => {
    const from = selectedIndex.value;
    const to = from + delta;
    if (selected.value.main || to < 1 || to >= lines.value.length) return;
    const next = [...lines.value];
    [next[from], next[to]] = [next[to]!, next[from]!];
    lines.value = next;
};

// Keys unlocked by lower lines, shown on the selected line as inherited.
const inheritedFeatures = computed(() => {
    const seen = new Set(selected.value.features);
    const inherited: { key: string; from: string }[] = [];
    for (const line of lines.value.slice(0, selectedIndex.value)) {
        for (const key of line.features) {
            if (!seen.has(key)) {
                seen.add(key);
                inherited.push({ key, from: line.name || line.code });
            }
        }
    }
    return inherited;
});

const featureDraft = ref('');
const featureError = ref('');

const addFeature = () => {
    const key = featureDraft.value.trim();
    if (!key) return;
    if (!FEATURE_KEY_PATTERN.test(key)) {
        featureError.value = '小写字母开头，最多 32 位';
    } else if (selected.value.features.includes(key) || inheritedFeatures.value.some(item => item.key === key)) {
        featureError.value = '已包含该标识';
    } else if (selected.value.features.length >= MAX_FEATURES) {
        featureError.value = `每条线路最多 ${MAX_FEATURES} 个`;
    } else {
        selected.value.features.push(key);
        featureDraft.value = '';
        featureError.value = '';
    }
};

const removeFeature = (key: string) => {
    selected.value.features = selected.value.features.filter(feature => feature !== key);
};

watch(selectedId, () => {
    featureDraft.value = '';
    featureError.value = '';
});

const tierLimit = computed(() => normalizeTierCount(props.tierCount));
const tierOptions = computed(() => Array.from({ length: tierLimit.value - 1 }, (_, index) => ({
    value: String(index + 2),
    label: `V${index + 2} 起`,
})));

// Shrinking the tier count pulls every chosen tier back inside the new range.
watch(tierLimit, limit => {
    for (const line of lines.value) {
        for (const key of ['discountTier', 'upgradeTier', 'trialTier', 'betaTier'] as const) {
            if (Number(line[key]) > limit) line[key] = String(limit);
        }
    }
});

const addLine = () => {
    if (lines.value.length >= MAX_LINES) return;
    let index = lines.value.length;
    while (lines.value.some(line => line.code === `line-${index}`)) index++;
    const line = createLine({ name: `新线路${index}`, code: `line-${index}` });
    lines.value.push(line);
    selectedId.value = line.id;
};

const codeError = computed(() => {
    const line = selected.value;
    if (!LINE_CODE_PATTERN.test(line.code)) return '小写字母开头，2-32 位';
    if (lines.value.some(other => other.id !== line.id && other.code === line.code)) return '标识重复';
    return '';
});

const deleteTarget = ref<ProductLine | null>(null);

const confirmDelete = () => {
    const target = deleteTarget.value;
    if (target && !target.main) {
        lines.value = lines.value.filter(line => line.id !== target.id);
        if (selectedId.value === target.id) selectedId.value = lines.value[0]!.id;
    }
    deleteTarget.value = null;
};

const closeDeleteDialog = (open: boolean) => {
    if (!open) deleteTarget.value = null;
};

// Same header style as the other config cards' field labels.
const labelClass = 'block text-[10px] leading-4 font-bold text-muted-foreground uppercase tracking-wider';
const suffixClass = 'pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground';
const prefixClass = 'pointer-events-none absolute inset-y-0 left-3 flex items-center text-xs text-muted-foreground';
</script>

<template>
    <Card class="app-content-panel min-w-0 shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center justify-between">
                <span class="flex items-center">
                    <Split class="w-5 h-5 mr-2 text-primary" /> 产品分线
                </span>
                <TooltipButton
                    data-testid="app-product-line-add"
                    :label="lines.length >= MAX_LINES ? `最多 ${MAX_LINES} 条线路` : '新增线路'"
                    variant="ghost"
                    size="icon"
                    class="h-7 w-7 text-primary"
                    :disabled="lines.length >= MAX_LINES"
                    @click="addLine"
                >
                    <Plus class="w-4 h-4" />
                </TooltipButton>
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-3 pt-1">
            <!-- Line list: pick a line to edit it below. -->
            <div data-testid="app-product-line-list" class="grid grid-cols-1 gap-2 sm:grid-cols-2">
                <div v-for="line in lines" :key="line.id" data-testid="app-product-line-item" class="flex min-w-0 items-center gap-1">
                    <button
                        type="button"
                        data-testid="app-product-line-select"
                        :aria-pressed="line.id === selectedId"
                        :class="cn(tileBase, 'min-w-0 flex-1 justify-start', line.id === selectedId ? tileOn : tileOff)"
                        @click="selectedId = line.id"
                    >
                        <span class="min-w-0 truncate">{{ line.name || '未命名' }}</span>
                        <span class="shrink-0 font-mono text-[10px] font-normal opacity-70">{{ line.code }}</span>
                        <span
                            v-if="line.main || line.kind === 'beta'"
                            data-testid="app-product-line-badge"
                            class="ml-auto shrink-0 rounded bg-muted px-1.5 text-[10px] font-bold text-muted-foreground"
                        >{{ line.main ? '主线' : '内测' }}</span>
                    </button>
                    <TooltipButton
                        v-if="!line.main"
                        data-testid="app-product-line-delete"
                        label="删除线路"
                        variant="ghost"
                        size="icon"
                        class="h-9 w-9 shrink-0 text-muted-foreground hover:text-destructive"
                        @click="deleteTarget = line"
                    >
                        <Trash2 class="w-4 h-4" />
                    </TooltipButton>
                </div>
            </div>

            <!-- Settings of the selected line. -->
            <div data-testid="app-product-line-detail" class="grid grid-cols-1 gap-3 rounded-lg border bg-muted/10 p-3 sm:grid-cols-2">
                <div data-testid="app-product-line-rank" class="col-span-full flex h-7 items-center justify-between gap-2">
                    <span class="min-w-0 truncate text-xs text-muted-foreground">
                        第 <span data-testid="app-product-line-rank-number" class="font-mono font-bold text-foreground">{{ selectedIndex + 1 }}</span> 档 ·
                        {{ selected.main ? '基础档，额度按设备会话设置' : '同时持有多个版本时只按最高档生效' }}
                    </span>
                    <div v-if="!selected.main" class="flex shrink-0 items-center gap-1">
                        <TooltipButton
                            data-testid="app-product-line-rank-down"
                            label="降一档"
                            variant="ghost"
                            size="icon"
                            class="h-7 w-7"
                            :disabled="selectedIndex <= 1"
                            @click="moveLine(-1)"
                        >
                            <ChevronDown class="w-4 h-4" />
                        </TooltipButton>
                        <TooltipButton
                            data-testid="app-product-line-rank-up"
                            label="升一档"
                            variant="ghost"
                            size="icon"
                            class="h-7 w-7"
                            :disabled="selectedIndex >= lines.length - 1"
                            @click="moveLine(1)"
                        >
                            <ChevronUp class="w-4 h-4" />
                        </TooltipButton>
                    </div>
                </div>

                <div class="min-w-0 space-y-1.5">
                    <label for="app-product-line-name" :class="labelClass">线路名称</label>
                    <Input id="app-product-line-name" v-model="selected.name" data-testid="app-product-line-name" maxlength="20" :disabled="selected.main" class="h-9 text-sm" />
                </div>
                <div class="min-w-0 space-y-1.5">
                    <div class="flex h-4 items-center justify-between gap-2">
                        <label for="app-product-line-code" :class="labelClass">线路标识</label>
                        <span v-if="codeError" data-testid="app-product-line-code-hint" class="truncate text-[10px] leading-4 text-destructive">{{ codeError }}</span>
                    </div>
                    <Input
                        id="app-product-line-code"
                        v-model="selected.code"
                        data-testid="app-product-line-code"
                        :disabled="selected.main"
                        :aria-invalid="codeError ? true : undefined"
                        :class="cn('h-9 text-sm font-mono', codeError && 'border-destructive focus-visible:ring-destructive')"
                    />
                </div>

                <div class="min-w-0 space-y-1.5">
                    <span id="app-product-line-kind-label" :class="labelClass">线路类型</span>
                    <output
                        v-if="selected.main"
                        data-testid="app-product-line-kind-main"
                        class="flex h-9 items-center rounded-md border border-dashed border-border/60 bg-background/40 px-3 text-sm text-muted-foreground"
                    >主线 · 售卖</output>
                    <SegmentedSlider
                        v-else
                        v-model="selected.kind"
                        :options="KIND_OPTIONS"
                        aria-labelledby="app-product-line-kind-label"
                        data-test-id="app-product-line-kind"
                    />
                </div>
                <!-- Sale lines: a tier discount for everyone buying it; beta lines: the lowest tier allowed in. -->
                <div v-if="selected.kind === 'sale'" data-testid="app-product-line-discount-group" class="min-w-0 space-y-1.5">
                    <span id="app-product-line-discount-label" :class="labelClass">等级折扣</span>
                    <div class="flex items-center gap-2">
                        <Select v-model="selected.discountTier">
                            <SelectTrigger data-testid="app-product-line-discount-tier" aria-labelledby="app-product-line-discount-label" class="h-9 w-24 shrink-0 text-xs">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem value="0">不启用</SelectItem>
                                <SelectItem v-for="tier in tierOptions" :key="tier.value" :value="tier.value">{{ tier.label }}</SelectItem>
                            </SelectContent>
                        </Select>
                        <div class="relative min-w-0 flex-1">
                            <Input
                                v-model="selected.discountRate"
                                data-testid="app-product-line-discount-rate"
                                type="number"
                                min="50"
                                max="100"
                                aria-label="等级折扣"
                                :disabled="selected.discountTier === '0'"
                                class="h-9 pr-8 text-sm font-mono"
                            />
                            <span :class="suffixClass">折</span>
                        </div>
                    </div>
                </div>
                <div v-else data-testid="app-product-line-beta-group" class="min-w-0 space-y-1.5">
                    <span id="app-product-line-beta-label" :class="labelClass">等级门槛</span>
                    <Select v-model="selected.betaTier">
                        <SelectTrigger data-testid="app-product-line-beta-tier" aria-labelledby="app-product-line-beta-label" class="h-9 w-full text-sm">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem value="0">不限</SelectItem>
                            <SelectItem v-for="tier in tierOptions" :key="tier.value" :value="tier.value">{{ tier.label }}</SelectItem>
                        </SelectContent>
                    </Select>
                </div>

                <!-- Higher lines: quotas added on top of the main line's device session settings. -->
                <div v-if="!selected.main" data-testid="app-product-line-bonus-inputs" class="col-span-full grid min-w-0 grid-cols-3 gap-x-2">
                    <div data-testid="app-product-line-device-bonus-group" class="min-w-0 space-y-1.5">
                        <label for="app-product-line-device-bonus" :class="labelClass">设备加成</label>
                        <div class="relative min-w-0">
                            <span :class="prefixClass">+</span>
                            <Input
                                id="app-product-line-device-bonus"
                                v-model="selected.deviceBonus"
                                data-testid="app-product-line-device-bonus"
                                type="number"
                                min="0"
                                aria-label="设备加成台数"
                                class="h-9 pl-7 pr-8 text-sm font-mono"
                            />
                            <span :class="suffixClass">台</span>
                        </div>
                    </div>
                    <div data-testid="app-product-line-session-bonus-group" class="min-w-0 space-y-1.5">
                        <label for="app-product-line-session-bonus" :class="labelClass">多开加成</label>
                        <div class="relative min-w-0">
                            <span :class="prefixClass">+</span>
                            <Input
                                id="app-product-line-session-bonus"
                                v-model="selected.sessionBonus"
                                data-testid="app-product-line-session-bonus"
                                type="number"
                                min="0"
                                aria-label="多开加成数量"
                                class="h-9 pl-7 pr-8 text-sm font-mono"
                            />
                            <span :class="suffixClass">开</span>
                        </div>
                    </div>
                    <div data-testid="app-product-line-rebind-bonus-group" class="min-w-0 space-y-1.5">
                        <label for="app-product-line-rebind-bonus" :class="labelClass">换绑加成</label>
                        <div class="relative min-w-0">
                            <span :class="prefixClass">+</span>
                            <Input
                                id="app-product-line-rebind-bonus"
                                v-model="selected.rebindBonus"
                                data-testid="app-product-line-rebind-bonus"
                                type="number"
                                min="0"
                                aria-label="每周期换绑加成次数"
                                class="h-9 pl-7 pr-8 text-sm font-mono"
                            />
                            <span :class="suffixClass">次</span>
                        </div>
                    </div>
                </div>

                <!-- Higher sale lines: a discount on the price difference when upgrading, and a free trial for qualifying tiers. -->
                <template v-if="!selected.main && selected.kind === 'sale'">
                    <div data-testid="app-product-line-upgrade-group" class="min-w-0 space-y-1.5">
                        <span id="app-product-line-upgrade-label" :class="labelClass">升级优惠</span>
                        <div class="flex items-center gap-2">
                            <Select v-model="selected.upgradeTier">
                                <SelectTrigger data-testid="app-product-line-upgrade-tier" aria-labelledby="app-product-line-upgrade-label" class="h-9 w-24 shrink-0 text-xs">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="0">不启用</SelectItem>
                                    <SelectItem v-for="tier in tierOptions" :key="tier.value" :value="tier.value">{{ tier.label }}</SelectItem>
                                </SelectContent>
                            </Select>
                            <div class="relative min-w-0 flex-1">
                                <span :class="prefixClass">补差</span>
                                <Input
                                    v-model="selected.upgradeRate"
                                    data-testid="app-product-line-upgrade-rate"
                                    type="number"
                                    min="50"
                                    max="100"
                                    aria-label="升级补差折扣"
                                    :disabled="selected.upgradeTier === '0'"
                                    class="h-9 pl-11 pr-8 text-sm font-mono"
                                />
                                <span :class="suffixClass">折</span>
                            </div>
                        </div>
                    </div>
                    <div data-testid="app-product-line-trial-group" class="min-w-0 space-y-1.5">
                        <span id="app-product-line-trial-label" :class="labelClass">高线试用</span>
                        <div class="flex items-center gap-2">
                            <Select v-model="selected.trialTier">
                                <SelectTrigger data-testid="app-product-line-trial-tier" aria-labelledby="app-product-line-trial-label" class="h-9 w-24 shrink-0 text-xs">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="0">不启用</SelectItem>
                                    <SelectItem v-for="tier in tierOptions" :key="tier.value" :value="tier.value">{{ tier.label }}</SelectItem>
                                </SelectContent>
                            </Select>
                            <div class="relative min-w-0 flex-1">
                                <Input
                                    v-model="selected.trialDays"
                                    data-testid="app-product-line-trial-days"
                                    type="number"
                                    min="1"
                                    max="30"
                                    aria-label="高线试用天数"
                                    :disabled="selected.trialTier === '0'"
                                    class="h-9 pr-8 text-sm font-mono"
                                />
                                <span :class="suffixClass">天</span>
                            </div>
                        </div>
                    </div>
                </template>

                <!-- Feature keys the server allows for this line; lower lines' keys come along. The list is never sent to the client. -->
                <div data-testid="app-product-line-feature-group" class="col-span-full min-w-0 space-y-1.5">
                    <div class="flex h-4 items-center justify-between gap-2">
                        <label for="app-product-line-feature-input" :class="labelClass">功能标识</label>
                        <span v-if="featureError" data-testid="app-product-line-feature-hint" class="truncate text-[10px] leading-4 text-destructive">{{ featureError }}</span>
                    </div>
                    <div class="flex items-center gap-2">
                        <Input
                            id="app-product-line-feature-input"
                            v-model="featureDraft"
                            data-testid="app-product-line-feature-input"
                            placeholder="输入标识后回车，如 export"
                            :aria-invalid="featureError ? true : undefined"
                            :class="cn('h-9 min-w-0 flex-1 text-sm font-mono', featureError && 'border-destructive focus-visible:ring-destructive')"
                            @keydown.enter.prevent="addFeature"
                        />
                        <Button data-testid="app-product-line-feature-add" variant="outline" class="h-9 shrink-0" @click="addFeature">添加</Button>
                    </div>
                    <div v-if="inheritedFeatures.length || selected.features.length" data-testid="app-product-line-feature-list" class="flex flex-wrap gap-1.5">
                        <HoverTooltip v-for="item in inheritedFeatures" :key="`inherited-${item.key}`" :content="`继承自「${item.from}」`">
                            <span
                                data-testid="app-product-line-feature-inherited"
                                class="inline-flex h-6 items-center rounded-md border border-dashed border-border/60 px-2 font-mono text-[11px] text-muted-foreground"
                            >{{ item.key }}</span>
                        </HoverTooltip>
                        <span
                            v-for="key in selected.features"
                            :key="key"
                            data-testid="app-product-line-feature-chip"
                            class="inline-flex h-6 items-center gap-1 rounded-md border border-primary/40 bg-primary/10 pl-2 pr-1 font-mono text-[11px] text-primary"
                        >
                            {{ key }}
                            <button type="button" :aria-label="`移除 ${key}`" class="rounded p-0.5 hover:bg-primary/20" @click="removeFeature(key)">
                                <X class="h-3 w-3" />
                            </button>
                        </span>
                    </div>
                    <p v-else data-testid="app-product-line-feature-empty" class="text-[10px] text-muted-foreground">还没有功能标识，服务端按标识放行功能</p>
                </div>
            </div>
        </CardContent>

        <ActionConfirmDialog
            v-if="deleteTarget"
            :open="true"
            title="确认删除"
            :description="`确定要对「${deleteTarget.name || deleteTarget.code}」执行删除操作`"
            :notice="DELETE_NOTICE"
            confirm-text="确认删除"
            confirm-variant="destructive"
            :icon="AlertTriangle"
            icon-class="text-destructive"
            data-test-id="app-product-line-delete-confirm"
            @update:open="closeDeleteDialog"
            @confirm="confirmDelete"
        >
            <template #aside>
                标识 <span class="font-mono font-bold text-foreground">{{ deleteTarget.code }}</span>
            </template>
        </ActionConfirmDialog>
    </Card>
</template>
