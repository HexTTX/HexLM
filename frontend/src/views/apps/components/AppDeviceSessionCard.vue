<script setup lang="ts">
// AppDeviceSessionCard: session timing, offline grace, certificate pinning and personal device limits of one line, in a single card.
import { computed, ref, watch } from 'vue';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { TooltipButton } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import HoverTooltip from '@/components/HoverTooltip.vue';
import SegmentedSlider, { type SegmentedSliderOption } from '@/components/SegmentedSlider.vue';
import { cn } from '@/lib/utils';
import { Lightbulb, Smartphone } from 'lucide-vue-next';
import type {
    LineDeviceSessionKey,
    LineDeviceSessionLimits,
    LineDeviceSessionSettings,
    LineDeviceOverflow,
    LineDeviceSwitchUnit,
    LinePinPolicy,
    LineRebindOverflow,
    LineRebindResetUnit,
    LineRebindStrategy,
} from '@/types/line';

const props = defineProps<{
    settings: LineDeviceSessionSettings;
    limits: LineDeviceSessionLimits | null;
    supportsGraceWindow: boolean;
    // App billing mode ('time' | 'points', as the server stores it); decides whether a paid rebind deducts points or duration.
    billingMode: string;
}>();

const emit = defineEmits<{
    'update:field': [key: LineDeviceSessionKey, value: LineDeviceSessionSettings[LineDeviceSessionKey]];
    'show-help': [];
}>();

const MINUTE = 60;
const HOUR = 3600;
const DAY = 86400;

interface DurationUnit {
    value: number;
    label: string;
}

const REISSUE_UNITS: DurationUnit[] = [
    { value: HOUR, label: '小时' },
    { value: DAY, label: '天' },
];

// Offline grace tops out at 30 days, so a month is the largest unit.
const GRACE_UNITS: DurationUnit[] = [
    { value: DAY, label: '天' },
    { value: 7 * DAY, label: '周' },
    { value: 30 * DAY, label: '月' },
];

const SHORT_UNITS: DurationUnit[] = [
    { value: MINUTE, label: '分钟' },
    { value: HOUR, label: '小时' },
    { value: DAY, label: '天' },
];

const PIN_OPTIONS: SegmentedSliderOption<LinePinPolicy>[] = [
    { value: 'strict', label: '严格' },
    { value: 'permit', label: '宽松' },
];

type PersonalDeviceMode = 'single' | 'multi';

const PERSONAL_OPTIONS: SegmentedSliderOption<PersonalDeviceMode>[] = [
    { value: 'single', label: '单机' },
    { value: 'multi', label: '多机' },
];

const RESET_UNITS: { value: LineRebindResetUnit; label: string }[] = [
    { value: 'month', label: '月' },
    { value: 'quarter', label: '季' },
    { value: 'year', label: '年' },
];

const STRATEGY_OPTIONS: { value: LineRebindStrategy; label: string }[] = [
    { value: 'free', label: '免费（限次，超出拒绝）' },
    { value: 'paid', label: '付费（每次换机付费）' },
    { value: 'mixed', label: '混合（先免费，超出付费）' },
];

const OVERFLOW_OPTIONS: { value: LineRebindOverflow; label: string }[] = [
    { value: 'deduct', label: '扣费转绑' },
    { value: 'purchase', label: '买卡转绑' },
];

const DEVICE_OVERFLOW_OPTIONS: { value: LineDeviceOverflow; label: string }[] = [
    { value: 'reject', label: '拒绝新机' },
    { value: 'evict', label: '踢旧迎新' },
];

const SWITCH_UNITS: { value: LineDeviceSwitchUnit; label: string }[] = [
    { value: 'day', label: '天' },
    { value: 'week', label: '周' },
    { value: 'month', label: '月' },
];

const MIN_MULTI_DEVICES = 2;

// Largest unit that divides the stored seconds evenly, so 172800 shows as "2 天".
function pickUnit(seconds: number | null, units: DurationUnit[]): number {
    const largestFirst = [...units].reverse();
    if (!seconds) return largestFirst[0]?.value ?? 1;
    return largestFirst.find(unit => seconds % unit.value === 0)?.value ?? units[0]?.value ?? 1;
}

const reissueUnit = ref(pickUnit(props.settings.reissue_ttl_seconds, REISSUE_UNITS));
const graceUnit = ref(pickUnit(props.settings.grace_window_seconds, GRACE_UNITS));
const costUnit = ref(pickUnit(props.settings.rebind_cost_seconds, SHORT_UNITS));

// Re-derive units when the server snapshot is reloaded (discard / save).
watch(() => props.settings.reissue_ttl_seconds, seconds => {
    if (seconds !== null && seconds % reissueUnit.value !== 0) reissueUnit.value = pickUnit(seconds, REISSUE_UNITS);
});
watch(() => props.settings.grace_window_seconds, seconds => {
    if (seconds % graceUnit.value !== 0) graceUnit.value = pickUnit(seconds, GRACE_UNITS);
});
watch(() => props.settings.rebind_cost_seconds, seconds => {
    if (seconds % costUnit.value !== 0) costUnit.value = pickUnit(seconds, SHORT_UNITS);
});

function parseWholeNumber(raw: string | number): number | null {
    if (raw === '' || raw === null) return null;
    const value = Math.floor(Number(raw));
    return Number.isFinite(value) ? value : null;
}

function inUnit(seconds: number | null, unit: number): string {
    if (seconds === null) return '';
    return String(seconds / unit);
}

const updateRateLimit = (raw: string | number) => {
    emit('update:field', 'rate_limit_rate', parseWholeNumber(raw));
};

const updateReissue = (raw: string | number) => {
    const value = parseWholeNumber(raw);
    emit('update:field', 'reissue_ttl_seconds', value === null ? null : value * reissueUnit.value);
};

const changeReissueUnit = (unit: unknown) => {
    const next = Number(unit);
    const current = props.settings.reissue_ttl_seconds;
    const amount = current === null ? null : current / reissueUnit.value;
    reissueUnit.value = next;
    if (amount !== null) emit('update:field', 'reissue_ttl_seconds', Math.round(amount * next));
};

const updateGrace = (raw: string | number) => {
    emit('update:field', 'grace_window_seconds', (parseWholeNumber(raw) ?? 0) * graceUnit.value);
};

const changeGraceUnit = (unit: unknown) => {
    const next = Number(unit);
    const amount = props.settings.grace_window_seconds / graceUnit.value;
    graceUnit.value = next;
    if (amount) emit('update:field', 'grace_window_seconds', Math.round(amount * next));
};

// A device quota above one means the line lets one person bind several devices.
const personalMode = computed<PersonalDeviceMode>(() => props.settings.device_quota > 1 ? 'multi' : 'single');
// Last multi-device cap, restored when switching back from single.
const lastMultiQuota = ref(Math.max(MIN_MULTI_DEVICES, props.settings.device_quota));
// Raw text of the cap input, so typing "1" on the way to "10" does not flip the mode.
const maxDevicesText = ref(String(props.settings.device_quota));

watch(() => props.settings.device_quota, quota => {
    if (quota > 1) lastMultiQuota.value = quota;
    if (parseWholeNumber(maxDevicesText.value) !== quota) maxDevicesText.value = String(quota);
});

const changePersonalMode = (mode: PersonalDeviceMode) => {
    emit('update:field', 'device_quota', mode === 'multi' ? lastMultiQuota.value : 1);
    // A stored evict policy only bites in multi mode; drop it rather than the paid strategy.
    if (mode === 'multi' && props.settings.device_overflow === 'evict' && props.settings.rebind_strategy !== 'free') {
        emit('update:field', 'device_overflow', 'reject');
    }
};

const updateMaxDevices = (raw: string | number) => {
    maxDevicesText.value = String(raw);
    const value = parseWholeNumber(raw);
    if (value !== null && value >= MIN_MULTI_DEVICES) emit('update:field', 'device_quota', value);
};

// Drop an unfinished or too-small cap when the input loses focus.
const settleMaxDevices = () => {
    maxDevicesText.value = String(props.settings.device_quota);
};

const updateCount = (
    key: 'free_rebind_quota' | 'rebind_reset_count' | 'rebind_cost_points' | 'device_switch_count',
    raw: string | number,
) => {
    emit('update:field', key, parseWholeNumber(raw) ?? 0);
};

const updateResetUnit = (unit: unknown) => {
    emit('update:field', 'rebind_reset_unit', unit as LineRebindResetUnit);
};

const updateOverflow = (mode: unknown) => {
    emit('update:field', 'rebind_overflow', mode as LineRebindOverflow);
};

const updateSwitchUnit = (unit: unknown) => {
    emit('update:field', 'device_switch_unit', unit as LineDeviceSwitchUnit);
};

const updateDeviceOverflow = (mode: unknown) => {
    emit('update:field', 'device_overflow', mode as LineDeviceOverflow);
    // Evicting is automatic, so it only goes with free switches.
    if (mode === 'evict' && props.settings.rebind_strategy !== 'free') updateStrategy('free');
};

const updateStrategy = (value: unknown) => {
    const strategy = value as LineRebindStrategy;
    emit('update:field', 'rebind_strategy', strategy);
    // Strategies with free switches need at least one.
    if (strategy !== 'paid' && props.settings.free_rebind_quota < 1) emit('update:field', 'free_rebind_quota', 1);
};

const updateCostSeconds = (raw: string | number) => {
    emit('update:field', 'rebind_cost_seconds', (parseWholeNumber(raw) ?? 0) * costUnit.value);
};

const changeCostUnit = (unit: unknown) => {
    const next = Number(unit);
    const amount = props.settings.rebind_cost_seconds / costUnit.value;
    costUnit.value = next;
    if (amount) emit('update:field', 'rebind_cost_seconds', Math.round(amount * next));
};

const deductsPoints = computed(() => props.billingMode === 'points');

// Approximate day counts; reset periods follow the calendar (month = 30 days here).
const PERIOD_DAYS: Record<LineRebindResetUnit, number> = { month: 30, quarter: 90, year: 365 };
const SWITCH_UNIT_DAYS: Record<LineDeviceSwitchUnit, number> = { day: 1, week: 7, month: 30 };

const usesFreeSwitches = computed(() => props.settings.rebind_strategy !== 'paid');
const usesPaidSwitches = computed(() => props.settings.rebind_strategy !== 'free');

// Longest interval that still lets every free switch of a period be used.
const maxSwitchDays = computed(() => {
    const quota = props.settings.free_rebind_quota;
    if (quota <= 0) return null;
    return Math.floor(props.settings.rebind_reset_count * PERIOD_DAYS[props.settings.rebind_reset_unit] / quota);
});

const switchIntervalTooLong = computed(() => maxSwitchDays.value !== null
    && props.settings.device_switch_count * SWITCH_UNIT_DAYS[props.settings.device_switch_unit] > maxSwitchDays.value);

// Evicting the oldest device is automatic, so charging for it makes no sense:
// an evict line only offers the free strategy.
const allowsPaidRebind = computed(() => !(personalMode.value === 'multi' && props.settings.device_overflow === 'evict'));

// Block with a fixed line height so every field header is equally tall, whether it holds
// a bare label or a label plus hint; otherwise inputs in one row sit at different heights.
const labelClass = 'block text-[10px] leading-4 font-bold text-muted-foreground uppercase tracking-wider';
const inputClass = 'h-9 text-sm font-mono';
</script>

<template>
    <Card data-testid="device-session-card" class="app-content-panel min-w-0 shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center justify-between">
                <span class="flex items-center">
                    <Smartphone class="w-5 h-5 mr-2 text-primary" /> 设备会话
                </span>
                <TooltipButton label="设备会话说明" variant="ghost" size="icon" class="h-7 w-7 text-warning/70 hover:text-warning" @click="emit('show-help')">
                    <Lightbulb class="w-4 h-4" />
                </TooltipButton>
            </CardTitle>
        </CardHeader>
        <CardContent class="pt-1">
            <div data-testid="device-session-fields" class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div class="min-w-0 space-y-1.5">
                    <Label for="device-session-rate-limit" :class="labelClass">会话限速 (次/分钟)</Label>
                    <Input
                        id="device-session-rate-limit"
                        data-testid="device-session-rate-limit"
                        type="number"
                        min="1"
                        :max="props.limits?.rate_limit_rate_max"
                        :placeholder="props.limits ? `默认 ${props.limits.rate_limit_rate_default}` : '平台默认'"
                        :class="inputClass"
                        :model-value="props.settings.rate_limit_rate ?? ''"
                        @update:model-value="updateRateLimit"
                    />
                </div>
                <div class="min-w-0 space-y-1.5">
                    <Label for="device-session-reissue-ttl" :class="labelClass">绝对超时</Label>
                    <div class="flex items-center gap-2">
                        <Input
                            id="device-session-reissue-ttl"
                            data-testid="device-session-reissue-ttl"
                            type="number"
                            min="1"
                            placeholder="平台默认"
                            :class="cn(inputClass, 'min-w-0 flex-1')"
                            :model-value="inUnit(props.settings.reissue_ttl_seconds, reissueUnit)"
                            @update:model-value="updateReissue"
                        />
                        <Select :model-value="String(reissueUnit)" @update:model-value="changeReissueUnit">
                            <SelectTrigger data-testid="device-session-reissue-unit" aria-label="绝对超时单位" class="h-9 w-20 shrink-0 text-xs">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem v-for="unit in REISSUE_UNITS" :key="unit.value" :value="String(unit.value)">{{ unit.label }}</SelectItem>
                            </SelectContent>
                        </Select>
                    </div>
                </div>

                <div class="min-w-0 space-y-1.5">
                    <span id="device-session-pin-label" :class="labelClass">证书锁定</span>
                    <SegmentedSlider
                        :model-value="props.settings.pin_policy"
                        :options="PIN_OPTIONS"
                        aria-labelledby="device-session-pin-label"
                        data-test-id="device-session-pin"
                        @update:model-value="emit('update:field', 'pin_policy', $event)"
                    />
                </div>
                <div class="min-w-0 space-y-1.5">
                    <Label for="device-session-grace-window" :class="labelClass">硬件-离线宽限</Label>
                    <HoverTooltip :disabled="props.supportsGraceWindow" content="仅开启硬件授权后可设置">
                        <div data-testid="device-session-grace-row" class="flex items-center gap-2">
                            <Input
                                id="device-session-grace-window"
                                data-testid="device-session-grace-window"
                                type="number"
                                min="0"
                                :disabled="!props.supportsGraceWindow"
                                :class="cn(inputClass, 'min-w-0 flex-1')"
                                :model-value="inUnit(props.settings.grace_window_seconds, graceUnit)"
                                @update:model-value="updateGrace"
                            />
                            <Select :model-value="String(graceUnit)" :disabled="!props.supportsGraceWindow" @update:model-value="changeGraceUnit">
                                <SelectTrigger data-testid="device-session-grace-unit" aria-label="硬件-离线宽限单位" class="h-9 w-20 shrink-0 text-xs">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="unit in GRACE_UNITS" :key="unit.value" :value="String(unit.value)">{{ unit.label }}</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                    </HoverTooltip>
                </div>

                <div data-testid="device-session-personal-section" class="col-span-full space-y-3 rounded-lg border bg-muted/10 p-3">
                    <div class="grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-2">
                        <div class="min-w-0 space-y-1.5">
                            <span id="device-session-personal-label" :class="labelClass">个人-设备限制</span>
                            <SegmentedSlider
                                :model-value="personalMode"
                                :options="PERSONAL_OPTIONS"
                                aria-labelledby="device-session-personal-label"
                                data-test-id="device-session-personal"
                                @update:model-value="changePersonalMode"
                            />
                        </div>
                        <div data-testid="device-session-strategy-cell" class="min-w-0 space-y-1.5">
                            <div class="flex h-4 items-center justify-between gap-2">
                                <span :class="labelClass">换机策略</span>
                                <span v-if="!allowsPaidRebind" data-testid="device-session-strategy-hint" class="truncate text-[10px] leading-4 text-muted-foreground">踢旧迎新仅支持免费</span>
                            </div>
                            <Select :model-value="props.settings.rebind_strategy" @update:model-value="updateStrategy">
                                <SelectTrigger data-testid="device-session-strategy" aria-label="换机策略" class="h-9 w-full text-xs">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem
                                        v-for="option in STRATEGY_OPTIONS"
                                        :key="option.value"
                                        :value="option.value"
                                        :disabled="option.value !== 'free' && !allowsPaidRebind"
                                    >
                                        {{ option.label }}
                                    </SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                    </div>

                    <!-- Multi-device: cap and overflow policy on the left, paid settings paired on the right, all in quarters.
                         Single device: the paid settings spread over both halves (payment left, deduction right).
                         Either way every edge lines up with the rows around them. -->
                    <div v-if="personalMode === 'multi' || usesPaidSwitches" data-testid="device-session-limit-row" class="grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-2">
                        <div v-if="personalMode === 'multi'" data-testid="device-session-personal-detail" class="grid min-w-0 grid-cols-2 gap-2">
                            <div class="min-w-0 space-y-1.5">
                                <Label for="device-session-max-devices" :class="labelClass">多机上限 (台)</Label>
                                <Input
                                    id="device-session-max-devices"
                                    data-testid="device-session-max-devices"
                                    type="number"
                                    :min="MIN_MULTI_DEVICES"
                                    max="1000"
                                    :class="inputClass"
                                    :model-value="maxDevicesText"
                                    @update:model-value="updateMaxDevices"
                                    @blur="settleMaxDevices"
                                />
                            </div>
                            <div class="min-w-0 space-y-1.5">
                                <span :class="labelClass">超出机制</span>
                                <Select :model-value="props.settings.device_overflow" @update:model-value="updateDeviceOverflow">
                                    <SelectTrigger data-testid="device-session-device-overflow" aria-label="超出机制" class="h-9 w-full text-xs">
                                        <SelectValue />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="option in DEVICE_OVERFLOW_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                        </div>
                        <div
                            v-if="usesPaidSwitches"
                            data-testid="device-session-paid-pair"
                            :class="personalMode === 'multi' ? 'grid min-w-0 grid-cols-[minmax(0,40fr)_minmax(0,60fr)] gap-2' : 'contents'"
                        >
                            <div class="min-w-0 space-y-1.5">
                                <span :class="labelClass">付费方式</span>
                                <Select :model-value="props.settings.rebind_overflow" @update:model-value="updateOverflow">
                                    <SelectTrigger data-testid="device-session-overflow" aria-label="付费方式" class="h-9 w-full text-xs">
                                        <SelectValue />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="option in OVERFLOW_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <template v-if="props.settings.rebind_overflow === 'deduct'">
                                <div v-if="deductsPoints" class="min-w-0 space-y-1.5">
                                    <Label for="device-session-cost-points" :class="labelClass">扣除点数</Label>
                                    <Input
                                        id="device-session-cost-points"
                                        data-testid="device-session-cost-points"
                                        type="number"
                                        min="0"
                                        :class="inputClass"
                                        :model-value="props.settings.rebind_cost_points"
                                        @update:model-value="updateCount('rebind_cost_points', $event)"
                                    />
                                </div>
                                <div v-else class="min-w-0 space-y-1.5">
                                    <Label for="device-session-cost-seconds" :class="labelClass">扣除时长</Label>
                                    <div class="flex items-center gap-2">
                                        <Input
                                            id="device-session-cost-seconds"
                                            data-testid="device-session-cost-seconds"
                                            type="number"
                                            min="0"
                                            :class="cn(inputClass, 'min-w-0 flex-1')"
                                            :model-value="inUnit(props.settings.rebind_cost_seconds, costUnit)"
                                            @update:model-value="updateCostSeconds"
                                        />
                                        <Select :model-value="String(costUnit)" @update:model-value="changeCostUnit">
                                            <SelectTrigger data-testid="device-session-cost-unit" aria-label="扣除时长单位" class="h-9 w-20 shrink-0 text-xs">
                                                <SelectValue />
                                            </SelectTrigger>
                                            <SelectContent>
                                                <SelectItem v-for="unit in SHORT_UNITS" :key="unit.value" :value="String(unit.value)">{{ unit.label }}</SelectItem>
                                            </SelectContent>
                                        </Select>
                                    </div>
                                </div>
                            </template>
                        </div>
                    </div>

                    <!-- Free switches read as one rule: every period, N free switches, at least this far apart.
                         Split like the rows above so every column edge lines up with them. -->
                    <div v-if="usesFreeSwitches" data-testid="device-session-free-rebind-group" class="grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-2">
                        <div class="min-w-0 space-y-1.5">
                            <Label for="device-session-reset-count" :class="labelClass">重置周期</Label>
                            <div class="flex items-center gap-2">
                                <Input
                                    id="device-session-reset-count"
                                    data-testid="device-session-reset-count"
                                    type="number"
                                    min="1"
                                    :class="cn(inputClass, 'min-w-0 flex-1')"
                                    :model-value="props.settings.rebind_reset_count"
                                    @update:model-value="updateCount('rebind_reset_count', $event)"
                                />
                                <Select :model-value="props.settings.rebind_reset_unit" @update:model-value="updateResetUnit">
                                    <SelectTrigger data-testid="device-session-reset-unit" aria-label="重置周期单位" class="h-9 w-20 shrink-0 text-xs">
                                        <SelectValue />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="unit in RESET_UNITS" :key="unit.value" :value="unit.value">{{ unit.label }}</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                        </div>
                        <div data-testid="device-session-free-rebind-pair" class="grid min-w-0 grid-cols-[minmax(0,40fr)_minmax(0,60fr)] gap-2">
                            <div class="min-w-0 space-y-1.5">
                                <Label for="device-session-free-rebind" :class="labelClass">免费次数</Label>
                                <Input
                                    id="device-session-free-rebind"
                                    data-testid="device-session-free-rebind"
                                    type="number"
                                    min="1"
                                    :class="inputClass"
                                    :model-value="props.settings.free_rebind_quota"
                                    @update:model-value="updateCount('free_rebind_quota', $event)"
                                />
                            </div>
                            <div data-testid="device-session-switch-row" class="min-w-0 space-y-1.5">
                                <div class="flex h-4 items-center justify-between gap-2">
                                    <Label for="device-session-switch-count" :class="labelClass">换机间隔</Label>
                                    <span v-if="switchIntervalTooLong" data-testid="device-session-switch-hint" class="truncate text-[10px] leading-4 text-destructive">
                                        ≤ {{ maxSwitchDays }} 天
                                    </span>
                                </div>
                                <HoverTooltip :disabled="!switchIntervalTooLong" :content="`换机间隔不能超过 ${maxSwitchDays} 天，否则周期内的免费次数用不完`">
                                    <div data-testid="device-session-switch-inputs" class="flex items-center gap-2">
                                        <Input
                                            id="device-session-switch-count"
                                            data-testid="device-session-switch-count"
                                            type="number"
                                            min="0"
                                            max="365"
                                            :aria-invalid="switchIntervalTooLong || undefined"
                                            :class="cn(inputClass, 'min-w-0 flex-1', switchIntervalTooLong && 'border-destructive focus-visible:ring-destructive')"
                                            :model-value="props.settings.device_switch_count"
                                            @update:model-value="updateCount('device_switch_count', $event)"
                                        />
                                        <Select :model-value="props.settings.device_switch_unit" @update:model-value="updateSwitchUnit">
                                            <SelectTrigger data-testid="device-session-switch-unit" aria-label="换机间隔单位" class="h-9 w-20 shrink-0 text-xs">
                                                <SelectValue />
                                            </SelectTrigger>
                                            <SelectContent>
                                                <SelectItem v-for="unit in SWITCH_UNITS" :key="unit.value" :value="unit.value">{{ unit.label }}</SelectItem>
                                            </SelectContent>
                                        </Select>
                                    </div>
                                </HoverTooltip>
                            </div>
                        </div>
                    </div>
                </div>
            </div>
        </CardContent>
    </Card>
</template>
