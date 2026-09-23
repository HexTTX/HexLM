<script setup lang="ts">
// AppDeviceSessionPanel: the "设备会话" tab of the app config page (device quota, session rhythm, network).
import { ref, watch } from 'vue';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { TooltipButton } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';
import { Info, Lightbulb, ShieldCheck, Smartphone, Timer } from 'lucide-vue-next';
import type { LineDeviceSessionKey, LineDeviceSessionLimits, LineDeviceSessionSettings, LinePinPolicy } from '@/types/line';

const props = defineProps<{
    settings: LineDeviceSessionSettings;
    limits: LineDeviceSessionLimits | null;
    enforced: boolean;
    supportsGraceWindow: boolean;
}>();

const emit = defineEmits<{
    'update:field': [key: LineDeviceSessionKey, value: LineDeviceSessionSettings[LineDeviceSessionKey]];
    'show-help': [pageIndex: number];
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

const GRACE_UNITS: DurationUnit[] = [
    { value: MINUTE, label: '分钟' },
    { value: HOUR, label: '小时' },
    { value: DAY, label: '天' },
];

// Largest unit that divides the stored seconds evenly, so 172800 shows as "2 天".
function pickUnit(seconds: number | null, units: DurationUnit[]): number {
    const largestFirst = [...units].reverse();
    if (!seconds) return largestFirst[0]?.value ?? 1;
    return largestFirst.find(unit => seconds % unit.value === 0)?.value ?? units[0]?.value ?? 1;
}

const reissueUnit = ref(pickUnit(props.settings.reissue_ttl_seconds, REISSUE_UNITS));
const graceUnit = ref(pickUnit(props.settings.grace_window_seconds, GRACE_UNITS));

// Re-derive units when the server snapshot is reloaded (discard / save).
watch(() => props.settings.reissue_ttl_seconds, seconds => {
    if (seconds !== null && seconds % reissueUnit.value !== 0) reissueUnit.value = pickUnit(seconds, REISSUE_UNITS);
});
watch(() => props.settings.grace_window_seconds, seconds => {
    if (seconds % graceUnit.value !== 0) graceUnit.value = pickUnit(seconds, GRACE_UNITS);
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

const updateDeviceQuota = (raw: string | number) => {
    emit('update:field', 'device_quota', parseWholeNumber(raw) ?? 1);
};

const updateSessionQuota = (raw: string | number) => {
    emit('update:field', 'session_quota', parseWholeNumber(raw));
};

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

const PIN_OPTIONS: { value: LinePinPolicy; label: string }[] = [
    { value: 'strict', label: '严格' },
    { value: 'permit', label: '宽松' },
];

const cardClass = 'app-content-panel min-w-0 shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200';
const labelClass = 'text-[10px] font-bold text-muted-foreground uppercase';
const hintClass = 'text-[10px] leading-relaxed text-muted-foreground';
const inputClass = 'h-8 text-sm font-mono';
</script>

<template>
    <div data-testid="device-session-panel" class="space-y-4">
        <div
            v-if="!props.enforced"
            data-testid="device-session-not-enforced"
            role="status"
            class="flex items-start gap-2 rounded-lg border border-warning/30 bg-warning/10 px-3 py-2 text-xs text-warning"
        >
            <Info class="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <span>以下设置会保存，但暂未生效：当前客户端仍按旧版规则校验设备与会话，新协议上线后自动生效。</span>
        </div>

        <div data-testid="device-session-grid" class="grid items-start gap-4 lg:grid-cols-2">
            <Card data-testid="device-session-quota-card" :class="cardClass">
                <CardHeader class="pb-2">
                    <CardTitle class="text-lg font-bold flex items-center justify-between">
                        <span class="flex items-center">
                            <Smartphone class="w-5 h-5 mr-2 text-primary" /> 设备名额
                        </span>
                        <TooltipButton label="设备名额说明" variant="ghost" size="icon" class="h-7 w-7 text-warning/70 hover:text-warning" @click="emit('show-help', 0)">
                            <Lightbulb class="w-4 h-4" />
                        </TooltipButton>
                    </CardTitle>
                </CardHeader>
                <CardContent class="pt-1">
                    <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                        <div class="min-w-0 space-y-1">
                            <Label for="device-session-device-quota" :class="labelClass">可绑设备数 (台)</Label>
                            <Input
                                id="device-session-device-quota"
                                data-testid="device-session-device-quota"
                                type="number"
                                min="1"
                                :class="inputClass"
                                :model-value="props.settings.device_quota"
                                @update:model-value="updateDeviceQuota"
                            />
                            <p :class="hintClass">按服务端签发的设备链计；企业身份不受此限</p>
                        </div>
                        <div class="min-w-0 space-y-1">
                            <Label for="device-session-session-quota" :class="labelClass">同时在线数 (台)</Label>
                            <Input
                                id="device-session-session-quota"
                                data-testid="device-session-session-quota"
                                type="number"
                                min="1"
                                placeholder="不限"
                                :class="inputClass"
                                :model-value="props.settings.session_quota ?? ''"
                                @update:model-value="updateSessionQuota"
                            />
                            <p
                                data-testid="device-session-session-quota-hint"
                                :class="cn(hintClass, props.settings.session_quota === 1 && 'text-primary')"
                            >
                                {{ props.settings.session_quota === 1 ? '新登录会顶掉旧的，不是拒绝新登录' : '留空即不设硬性上限' }}
                            </p>
                        </div>
                    </div>
                </CardContent>
            </Card>

            <Card data-testid="device-session-rhythm-card" :class="cn(cardClass, 'lg:row-span-2')">
                <CardHeader class="pb-2">
                    <CardTitle class="text-lg font-bold flex items-center justify-between">
                        <span class="flex items-center">
                            <Timer class="w-5 h-5 mr-2 text-primary" /> 会话节奏
                        </span>
                        <TooltipButton label="会话节奏说明" variant="ghost" size="icon" class="h-7 w-7 text-warning/70 hover:text-warning" @click="emit('show-help', 1)">
                            <Lightbulb class="w-4 h-4" />
                        </TooltipButton>
                    </CardTitle>
                </CardHeader>
                <CardContent class="space-y-4 pt-1">
                    <div class="min-w-0 space-y-1">
                        <Label for="device-session-reissue-ttl" :class="labelClass">重输口令间隔</Label>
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
                                <SelectTrigger data-testid="device-session-reissue-unit" aria-label="重输口令间隔单位" class="h-8 w-20 shrink-0 text-xs">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="unit in REISSUE_UNITS" :key="unit.value" :value="String(unit.value)">{{ unit.label }}</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <p :class="hintClass">到期后用户需重新输入口令；留空使用平台默认，不能设为无限</p>
                    </div>

                    <div class="min-w-0 space-y-1">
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
                        <p :class="hintClass">
                            每个会话每分钟的日常请求数，心跳不计<template v-if="props.limits">；上限 {{ props.limits.rate_limit_rate_max }}</template>
                        </p>
                    </div>

                    <div class="min-w-0 space-y-1">
                        <Label for="device-session-grace-window" :class="labelClass">离线宽限</Label>
                        <div class="flex items-center gap-2">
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
                                <SelectTrigger data-testid="device-session-grace-unit" aria-label="离线宽限单位" class="h-8 w-20 shrink-0 text-xs">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="unit in GRACE_UNITS" :key="unit.value" :value="String(unit.value)">{{ unit.label }}</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <p data-testid="device-session-grace-hint" :class="hintClass">
                            {{ props.supportsGraceWindow ? '断网后还能继续使用多久，最长 30 天；改小后下次握手即生效' : '仅硬件狗登录适用，当前软件线未开启硬件狗登录' }}
                        </p>
                    </div>
                </CardContent>
            </Card>

            <Card data-testid="device-session-network-card" :class="cardClass">
                <CardHeader class="pb-2">
                    <CardTitle class="text-lg font-bold flex items-center justify-between">
                        <span class="flex items-center">
                            <ShieldCheck class="w-5 h-5 mr-2 text-primary" /> 网络
                        </span>
                        <TooltipButton label="网络说明" variant="ghost" size="icon" class="h-7 w-7 text-warning/70 hover:text-warning" @click="emit('show-help', 2)">
                            <Lightbulb class="w-4 h-4" />
                        </TooltipButton>
                    </CardTitle>
                </CardHeader>
                <CardContent class="space-y-1 pt-1">
                    <span id="device-session-pin-label" :class="labelClass">证书锁定</span>
                    <div role="radiogroup" aria-labelledby="device-session-pin-label" class="grid grid-cols-2 gap-2">
                        <button
                            v-for="option in PIN_OPTIONS"
                            :key="option.value"
                            type="button"
                            role="radio"
                            :aria-checked="props.settings.pin_policy === option.value"
                            :data-testid="`device-session-pin-${option.value}`"
                            :class="cn(
                                'flex h-9 items-center justify-center rounded-md border-2 px-2 text-xs font-bold transition-all',
                                props.settings.pin_policy === option.value
                                    ? 'border-primary bg-primary/10 text-primary'
                                    : 'border-border/50 bg-background/70 text-muted-foreground hover:border-primary/20 hover:bg-background/90'
                            )"
                            @click="emit('update:field', 'pin_policy', option.value)"
                        >
                            {{ option.label }}
                        </button>
                    </div>
                    <p data-testid="device-session-pin-hint" :class="cn(hintClass, props.settings.pin_policy === 'permit' && 'text-warning')">
                        {{ props.settings.pin_policy === 'permit' ? '仅在客户网络有证书代理等特殊环境时使用' : '客户端只接受预期的服务端证书' }}
                    </p>
                </CardContent>
            </Card>
        </div>
    </div>
</template>
