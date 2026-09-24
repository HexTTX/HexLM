<script setup lang="ts">
// AppUserTierCard: user tier settings of one line: tier count and threshold curve, feature monitoring,
// point rewards for tasks, payments, renewals, seniority and activity, and a cap on rewarded points.
import { computed, ref, type WritableComputedRef } from 'vue';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import { cn } from '@/lib/utils';
import { tileBase, tileOff, tileOn } from './tileStyles';
import { TIER_COUNT_MAX, TIER_COUNT_MIN, normalizeTierCount } from './tierLevels';
import { DEFAULT_LINE_LEVEL, type LineLevelPolicy, type LineLevelStrategy } from '@/types/linePolicy';
import { Activity, RotateCcw, Users } from 'lucide-vue-next';

// Reward fields a strategy switch resets; the tier count and lifecycle fields are kept.
type PresetKey = 'normal_points' | 'normal_monthly_cap' | 'advanced_points' | 'advanced_monthly_cap'
    | 'yuan_per_point' | 'renewal_points' | 'seniority_months' | 'seniority_points' | 'points_cap'
    | 'daily_active_points' | 'weekly_active_points' | 'active_monthly_cap';
type TierPreset = Pick<LineLevelPolicy, PresetKey>;

// Each strategy maps a tier's position (0 = lowest, 1 = highest) to its share of the bonus cap,
// and brings reward defaults sized so a typical user reaches the top tier in about a year.
const TIER_STRATEGIES: { value: LineLevelStrategy; label: string; curve: (x: number) => number; preset: TierPreset }[] = [
    {
        // Equal steps between tiers, conservative rewards.
        value: 'step',
        label: '步进',
        curve: x => x,
        preset: {
            normal_points: 1, normal_monthly_cap: 60,
            advanced_points: 3, advanced_monthly_cap: 60,
            yuan_per_point: 1, renewal_points: 50,
            seniority_months: 3, seniority_points: 60, points_cap: 2000,
            daily_active_points: 1, weekly_active_points: 5, active_monthly_cap: 60,
        },
    },
    {
        // Steps grow gently, balanced rewards.
        value: 'gentle',
        label: '平缓',
        curve: x => x ** 1.5,
        preset: {
            normal_points: 2, normal_monthly_cap: 100,
            advanced_points: 5, advanced_monthly_cap: 100,
            yuan_per_point: 1, renewal_points: 80,
            seniority_months: 3, seniority_points: 100, points_cap: 3000,
            daily_active_points: 2, weekly_active_points: 10, active_monthly_cap: 100,
        },
    },
    {
        // Early tiers come fast and the top gets steep, generous rewards.
        value: 'accelerate',
        label: '加速',
        curve: x => x * x,
        preset: {
            normal_points: 3, normal_monthly_cap: 150,
            advanced_points: 8, advanced_monthly_cap: 150,
            yuan_per_point: 1, renewal_points: 120,
            seniority_months: 3, seniority_points: 150, points_cap: 6000,
            daily_active_points: 3, weekly_active_points: 15, active_monthly_cap: 150,
        },
    },
];

const strategyOf = (value: LineLevelStrategy) => TIER_STRATEGIES.find(strategy => strategy.value === value) ?? TIER_STRATEGIES[1]!;

// Stored per line; the page binds the loaded row, and without a binding the card keeps its own copy.
const level = defineModel<LineLevelPolicy>('level', { default: () => ({ ...DEFAULT_LINE_LEVEL }) });
const setLevel = (patch: Partial<LineLevelPolicy>) => {
    level.value = { ...level.value, ...patch };
};

// Number inputs: a cleared box stays empty while typing instead of snapping to 0.
const numberField = (key: keyof LineLevelPolicy): WritableComputedRef<string | number> => computed({
    get: () => level.value[key] as number,
    set: value => setLevel({ [key]: value === '' ? value : Number(value) } as Partial<LineLevelPolicy>),
});

const tierCount = numberField('level_count');
const tierStrategy = computed(() => level.value.strategy);
// Without feature tracking there is nothing to count normal and advanced uses from.
const featureMonitoring = computed({
    get: () => level.value.telemetry_scoring,
    set: value => setLevel({ telemetry_scoring: value }),
});
// Tier lifecycle, kept out of the strategy presets: seniority restarts after a lapse of N days,
// idle users lose a share of their points each month, and a reached tier holds for N days before it can drop.
const lapseResetDays = numberField('lapse_reset_days');
const tierHoldDays = numberField('hold_days');
const idleDecayDays = numberField('idle_decay_days');
const idleDecayPercent = numberField('idle_decay_percent');

// Normal tasks (left half) and advanced features (right half) each get points per use and a monthly cap.
const normalTaskCost = numberField('normal_points');
const normalTaskMonthlyCap = numberField('normal_monthly_cap');
const advancedFeatureCost = numberField('advanced_points');
const advancedFeatureMonthlyCap = numberField('advanced_monthly_cap');
// Points earned: one point per N yuan paid (left), and a flat bonus per renewal (right).
const amountBonus = numberField('yuan_per_point');
const renewalBonus = numberField('renewal_points');
// Seniority reward: every N months subscribed earns M points; then the total cap on rewarded points.
const fullTermBonus = numberField('seniority_months');
const fullTermPoints = numberField('seniority_points');
const bonusCap = numberField('points_cap');
// Activity rewards: points per active day, a bonus per active week, and a monthly cap on both.
const activeDailyBonus = numberField('daily_active_points');
const activeWeeklyBonus = numberField('weekly_active_points');
const activeMonthlyCap = numberField('active_monthly_cap');

const STRATEGY_SWITCH_NOTICE = '切换后，普通、高级、金额、续费、资历、活跃加分及总上限将重置为该策略的默认值，手动修改过的数值会被覆盖。';

// A picked strategy waits here until the switch is confirmed, since switching overwrites manual edits.
const pendingStrategy = ref<LineLevelStrategy | null>(null);

const requestStrategy = (value: unknown) => {
    const next = TIER_STRATEGIES.find(strategy => strategy.value === value)?.value;
    if (next && next !== tierStrategy.value) {
        pendingStrategy.value = next;
    }
};

// Switching strategy resets every reward and the cap to that strategy's defaults. It happens only
// here, on a confirmed switch, so loading a saved row never overwrites its values.
const confirmStrategy = () => {
    if (pendingStrategy.value) {
        setLevel({ strategy: pendingStrategy.value, ...strategyOf(pendingStrategy.value).preset });
    }
    pendingStrategy.value = null;
};

const closeStrategyDialog = (open: boolean) => {
    if (!open) {
        pendingStrategy.value = null;
    }
};

// Points needed to reach each tier, rounded to tens.
const tierThresholds = computed(() => {
    const count = normalizeTierCount(tierCount.value);
    const cap = Math.max(Number(bonusCap.value) || 0, 0);
    const curve = strategyOf(tierStrategy.value).curve;
    return Array.from({ length: count }, (_, index) => ({
        name: `V${index + 1}`,
        points: Math.round((cap * curve(index / (count - 1))) / 10) * 10,
    }));
});
const tierThresholdText = computed(() => tierThresholds.value.map(tier => `${tier.name} ${tier.points}`).join(' · '));
// Same header style as the other config cards' field labels.
const labelClass = 'block text-[10px] leading-4 font-bold text-muted-foreground uppercase tracking-wider';
</script>

<template>
    <Card class="app-content-panel min-w-0 shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center">
                <Users class="w-5 h-5 mr-2 text-primary" /> 用户分级
            </CardTitle>
        </CardHeader>
        <CardContent class="pt-1">
            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <!-- Top row, left half: how many tiers and how their thresholds grow. -->
                <div data-testid="app-user-tier-level-inputs" class="grid min-w-0 grid-cols-2 gap-x-2">
                    <div data-testid="app-user-tier-count-group" class="min-w-0 space-y-1.5">
                        <label for="app-user-tier-count" :class="labelClass">等级数量</label>
                        <div class="relative min-w-0">
                            <Input
                                id="app-user-tier-count"
                                v-model="tierCount"
                                data-testid="app-user-tier-count"
                                type="number"
                                :min="TIER_COUNT_MIN"
                                :max="TIER_COUNT_MAX"
                                class="h-9 pr-8 text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">级</span>
                        </div>
                    </div>
                    <div data-testid="app-user-tier-strategy-group" class="min-w-0 space-y-1.5">
                        <span id="app-user-tier-strategy-label" :class="labelClass">分级策略</span>
                        <Select :model-value="tierStrategy" @update:model-value="requestStrategy">
                            <SelectTrigger data-testid="app-user-tier-strategy" aria-labelledby="app-user-tier-strategy-label" class="h-9 w-full text-sm">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem v-for="strategy in TIER_STRATEGIES" :key="strategy.value" :value="strategy.value">{{ strategy.label }}</SelectItem>
                            </SelectContent>
                        </Select>
                    </div>
                </div>
                <!-- Top row, right half: feature monitoring gates the normal and advanced task rewards. -->
                <div data-testid="app-user-tier-monitoring-inputs" class="min-w-0 space-y-1.5">
                    <!-- No visible header: the tile names itself; the spacer keeps it level. -->
                    <span aria-hidden="true" class="block h-4"></span>
                    <button
                        type="button"
                        data-testid="app-user-tier-monitoring"
                        :aria-pressed="featureMonitoring"
                        :class="cn(tileBase, featureMonitoring ? tileOn : tileOff)"
                        @click="featureMonitoring = !featureMonitoring"
                    >
                        <Activity class="w-3.5 h-3.5" /> 功能监控
                    </button>
                </div>

                <!-- Left half: normal-task cost and monthly cap, splitting the width evenly. -->
                <div data-testid="app-user-tier-normal-task-inputs" :class="cn('grid min-w-0 grid-cols-2 gap-x-2 gap-y-1.5 transition-opacity', !featureMonitoring && 'opacity-50')">
                    <span id="app-user-tier-normal-task-label" data-testid="app-user-tier-normal-task-label" :class="['col-span-2', labelClass]">普通加分</span>
                    <div class="relative min-w-0">
                        <Input
                            v-model="normalTaskCost"
                            :disabled="!featureMonitoring"
                            data-testid="app-user-tier-normal-task-cost"
                            type="number"
                            min="0"
                            aria-label="普通加分每次扣分"
                            class="h-9 pr-14 text-sm font-mono"
                        />
                        <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">分一次</span>
                    </div>
                    <div class="relative min-w-0">
                        <span class="pointer-events-none absolute inset-y-0 left-3 flex items-center text-xs text-muted-foreground">月上限</span>
                        <Input
                            v-model="normalTaskMonthlyCap"
                            :disabled="!featureMonitoring"
                            data-testid="app-user-tier-normal-task-monthly-cap"
                            type="number"
                            min="0"
                            aria-label="普通加分月上限"
                            class="h-9 pl-14 pr-8 text-sm font-mono"
                        />
                        <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">分</span>
                    </div>
                </div>
                <!-- Right half: advanced-feature cost and monthly cap, splitting the width evenly. -->
                <div data-testid="app-user-tier-advanced-feature-inputs" :class="cn('grid min-w-0 grid-cols-2 gap-x-2 gap-y-1.5 transition-opacity', !featureMonitoring && 'opacity-50')">
                    <span id="app-user-tier-advanced-feature-label" data-testid="app-user-tier-advanced-feature-label" :class="['col-span-2', labelClass]">高级加分</span>
                    <div class="relative min-w-0">
                        <Input
                            v-model="advancedFeatureCost"
                            :disabled="!featureMonitoring"
                            data-testid="app-user-tier-advanced-feature-cost"
                            type="number"
                            min="0"
                            aria-label="高级加分每次扣分"
                            class="h-9 pr-14 text-sm font-mono"
                        />
                        <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">分一次</span>
                    </div>
                    <div class="relative min-w-0">
                        <span class="pointer-events-none absolute inset-y-0 left-3 flex items-center text-xs text-muted-foreground">月上限</span>
                        <Input
                            v-model="advancedFeatureMonthlyCap"
                            :disabled="!featureMonitoring"
                            data-testid="app-user-tier-advanced-feature-monthly-cap"
                            type="number"
                            min="0"
                            aria-label="高级加分月上限"
                            class="h-9 pl-14 pr-8 text-sm font-mono"
                        />
                        <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">分</span>
                    </div>
                </div>

                <!-- Second row, left half: points earned from spending and from renewing. -->
                <div data-testid="app-user-tier-reward-inputs" class="grid min-w-0 grid-cols-2 gap-x-2">
                    <div data-testid="app-user-tier-amount-bonus-group" class="min-w-0 space-y-1.5">
                        <label for="app-user-tier-amount-bonus" :class="labelClass">金额加分</label>
                        <div class="relative min-w-0">
                            <Input
                                id="app-user-tier-amount-bonus"
                                v-model="amountBonus"
                                data-testid="app-user-tier-amount-bonus"
                                type="number"
                                min="0"
                                class="h-9 pr-14 text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">元一分</span>
                        </div>
                    </div>
                    <div data-testid="app-user-tier-renewal-bonus-group" class="min-w-0 space-y-1.5">
                        <!-- No visible header: the inline 续费加 names it; the spacer keeps it level with 金额加分. -->
                        <span aria-hidden="true" class="block h-4"></span>
                        <div class="relative min-w-0">
                            <span class="pointer-events-none absolute inset-y-0 left-3 flex items-center text-xs text-muted-foreground">续费加</span>
                            <Input
                                id="app-user-tier-renewal-bonus"
                                v-model="renewalBonus"
                                data-testid="app-user-tier-renewal-bonus"
                                type="number"
                                min="0"
                                aria-label="续费加分"
                                class="h-9 pl-14 pr-8 text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">分</span>
                        </div>
                    </div>
                </div>
                <!-- Second row, right half: seniority period and its points, then the total cap on rewarded points. -->
                <div data-testid="app-user-tier-term-inputs" class="grid min-w-0 grid-cols-[minmax(0,30fr)_minmax(0,30fr)_minmax(0,40fr)] gap-x-2">
                    <div data-testid="app-user-tier-full-term-bonus-group" class="min-w-0 space-y-1.5">
                        <label for="app-user-tier-full-term-bonus" :class="labelClass">资历加分</label>
                        <div class="relative min-w-0">
                            <Input
                                id="app-user-tier-full-term-bonus"
                                v-model="fullTermBonus"
                                data-testid="app-user-tier-full-term-bonus"
                                type="number"
                                min="0"
                                class="h-9 pr-14 text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">月一次</span>
                        </div>
                    </div>
                    <div data-testid="app-user-tier-full-term-points-group" class="min-w-0 space-y-1.5">
                        <!-- No visible header: it belongs to 资历加分; the spacer keeps it level. -->
                        <span aria-hidden="true" class="block h-4"></span>
                        <div class="relative min-w-0">
                            <Input
                                id="app-user-tier-full-term-points"
                                v-model="fullTermPoints"
                                data-testid="app-user-tier-full-term-points"
                                type="number"
                                min="0"
                                aria-label="资历加分每次分值"
                                class="h-9 pr-8 text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">分</span>
                        </div>
                    </div>
                    <div data-testid="app-user-tier-bonus-cap-group" class="min-w-0 space-y-1.5">
                        <!-- No visible header: the inline 总上限 names it; the spacer keeps it level with 资历加分. -->
                        <span aria-hidden="true" class="block h-4"></span>
                        <div class="relative min-w-0">
                            <span class="pointer-events-none absolute inset-y-0 left-3 flex items-center text-xs text-muted-foreground">总上限</span>
                            <Input
                                id="app-user-tier-bonus-cap"
                                v-model="bonusCap"
                                data-testid="app-user-tier-bonus-cap"
                                type="number"
                                min="0"
                                aria-label="加分上限"
                                class="h-9 pl-14 pr-8 text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">分</span>
                        </div>
                    </div>
                </div>

                <!-- Third row, left half: daily activity reward, weekly activity bonus and their monthly cap; the first is narrower so the prefixed two have room,
                     and the inline-text padding is trimmed to the text so three-digit values still fit. -->
                <div data-testid="app-user-tier-active-inputs" class="grid min-w-0 grid-cols-[minmax(0,28fr)_minmax(0,36fr)_minmax(0,36fr)] gap-x-2">
                    <div data-testid="app-user-tier-active-daily-group" class="min-w-0 space-y-1.5">
                        <label for="app-user-tier-active-daily" :class="labelClass">活跃加分</label>
                        <div class="relative min-w-0">
                            <Input
                                id="app-user-tier-active-daily"
                                v-model="activeDailyBonus"
                                data-testid="app-user-tier-active-daily"
                                type="number"
                                min="0"
                                class="h-9 pr-[3.25rem] text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">分一天</span>
                        </div>
                    </div>
                    <div data-testid="app-user-tier-active-weekly-group" class="min-w-0 space-y-1.5">
                        <!-- No visible header: the inline 活跃周 names it; the spacer keeps it level with 活跃加分. -->
                        <span aria-hidden="true" class="block h-4"></span>
                        <div class="relative min-w-0">
                            <span class="pointer-events-none absolute inset-y-0 left-3 flex items-center text-xs text-muted-foreground">活跃周</span>
                            <Input
                                id="app-user-tier-active-weekly"
                                v-model="activeWeeklyBonus"
                                data-testid="app-user-tier-active-weekly"
                                type="number"
                                min="0"
                                aria-label="活跃周加分"
                                class="h-9 pl-[3.25rem] pr-7 text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">分</span>
                        </div>
                    </div>
                    <div data-testid="app-user-tier-active-cap-group" class="min-w-0 space-y-1.5">
                        <!-- No visible header: the inline 月上限 names it; the spacer keeps it level with 活跃加分. -->
                        <span aria-hidden="true" class="block h-4"></span>
                        <div class="relative min-w-0">
                            <span class="pointer-events-none absolute inset-y-0 left-3 flex items-center text-xs text-muted-foreground">月上限</span>
                            <Input
                                id="app-user-tier-active-cap"
                                v-model="activeMonthlyCap"
                                data-testid="app-user-tier-active-cap"
                                type="number"
                                min="0"
                                aria-label="活跃加分月上限"
                                class="h-9 pl-[3.25rem] pr-7 text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">分</span>
                        </div>
                    </div>
                </div>
                <!-- Third row, right half: points needed for each tier under the chosen strategy and the total cap. -->
                <div data-testid="app-user-tier-threshold-group" class="min-w-0 space-y-1.5">
                    <span :class="labelClass">等级门槛</span>
                    <HoverTooltip :content="tierThresholdText" content-class="font-mono">
                        <p
                            data-testid="app-user-tier-thresholds"
                            class="flex h-9 items-center truncate rounded-md border border-dashed border-border/60 bg-background/40 px-3 font-mono text-xs text-muted-foreground"
                        >{{ tierThresholdText }}</p>
                    </HoverTooltip>
                </div>

                <!-- Fourth row, left half: when seniority restarts after a lapse, and how long a reached tier holds. -->
                <div data-testid="app-user-tier-retention-inputs" class="grid min-w-0 grid-cols-2 gap-x-2">
                    <div data-testid="app-user-tier-lapse-reset-group" class="min-w-0 space-y-1.5">
                        <label for="app-user-tier-lapse-reset" :class="labelClass">断档清零</label>
                        <div class="relative min-w-0">
                            <Input
                                id="app-user-tier-lapse-reset"
                                v-model="lapseResetDays"
                                data-testid="app-user-tier-lapse-reset"
                                type="number"
                                min="0"
                                class="h-9 pr-16 text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">天未续费</span>
                        </div>
                    </div>
                    <div data-testid="app-user-tier-hold-days-group" class="min-w-0 space-y-1.5">
                        <label for="app-user-tier-hold-days" :class="labelClass">保级周期</label>
                        <div class="relative min-w-0">
                            <Input
                                id="app-user-tier-hold-days"
                                v-model="tierHoldDays"
                                data-testid="app-user-tier-hold-days"
                                type="number"
                                min="0"
                                class="h-9 pr-16 text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">天不降级</span>
                        </div>
                    </div>
                </div>
                <!-- Fourth row, right half: idle days before decay starts, and the share of points lost each month. -->
                <div data-testid="app-user-tier-decay-inputs" class="grid min-w-0 grid-cols-2 gap-x-2">
                    <div data-testid="app-user-tier-idle-days-group" class="min-w-0 space-y-1.5">
                        <label for="app-user-tier-idle-days" :class="labelClass">闲置衰减</label>
                        <div class="relative min-w-0">
                            <Input
                                id="app-user-tier-idle-days"
                                v-model="idleDecayDays"
                                data-testid="app-user-tier-idle-days"
                                type="number"
                                min="0"
                                class="h-9 pr-16 text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">天未登录</span>
                        </div>
                    </div>
                    <div data-testid="app-user-tier-idle-percent-group" class="min-w-0 space-y-1.5">
                        <!-- No visible header: the inline 每月扣 names it; the spacer keeps it level. -->
                        <span aria-hidden="true" class="block h-4"></span>
                        <div class="relative min-w-0">
                            <span class="pointer-events-none absolute inset-y-0 left-3 flex items-center text-xs text-muted-foreground">每月扣</span>
                            <Input
                                id="app-user-tier-idle-percent"
                                v-model="idleDecayPercent"
                                data-testid="app-user-tier-idle-percent"
                                type="number"
                                min="0"
                                max="100"
                                aria-label="闲置衰减每月扣除比例"
                                class="h-9 pl-14 pr-8 text-sm font-mono"
                            />
                            <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">%</span>
                        </div>
                    </div>
                </div>
            </div>
        </CardContent>

        <ActionConfirmDialog
            v-if="pendingStrategy"
            :open="true"
            title="确认切换"
            :description="`确定要将分级策略切换为「${strategyOf(pendingStrategy).label}」`"
            :notice="STRATEGY_SWITCH_NOTICE"
            confirm-text="确认切换"
            :icon="RotateCcw"
            icon-class="text-primary"
            data-test-id="app-user-tier-strategy-confirm"
            @update:open="closeStrategyDialog"
            @confirm="confirmStrategy"
        >
            <template #aside>
                当前 <span class="font-bold text-foreground">{{ strategyOf(tierStrategy).label }}</span>
            </template>
        </ActionConfirmDialog>
    </Card>
</template>
