/******************************************************************************
 *  File: frontend/src/views/apps/components/AppTrialConfigCard.vue
 *  Description: Vue component AppTrialConfigCard for AppTrialConfigCard, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useClipboard } from '@vueuse/core';
import { TooltipButton } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';
import { useToast } from '@/composables/useToast';
import SegmentedSlider, { type SegmentedSliderOption } from '@/components/SegmentedSlider.vue';
import { tileBase, tileOff, tileOn } from './tileStyles';
import { ClipboardPaste, Copy, Gift, Lightbulb, PartyPopper, UserPlus } from 'lucide-vue-next';
import { DEFAULT_LINE_SIGNUP, type LineSignupPolicy } from '@/types/linePolicy';
import { OAUTH_ISSUER_LABELS, type OAuthAppView } from '@/types/oauthApp';
import type { SenderConfigView } from '@/types/senderConfig';

type SweepAnimation = 'none' | 'enabled' | 'disabled';

interface Props {
    allowRegister: boolean;
    allowTrial: boolean;
    // App billing mode as the server stores it ('time' | 'points'); only the matching gift is shown and granted.
    billingMode?: string;
    trialTime?: number;
    trialPoints?: number;
    allowTrialAnimation: SweepAnimation;
    // The owner's sign-in apps; left out when they could not be read, and then no status is shown.
    oauthApps?: OAuthAppView[];
    // The owner's sending services, read the same way: an account kind needs one enabled on its channel.
    senderConfigs?: SenderConfigView[];
}

interface Emits {
    (e: 'show-help'): void;
    (e: 'toggle-allow-register', value: boolean): void;
    (e: 'toggle-allow-trial', value: boolean): void;
    (e: 'update:trialTime', value: number): void;
    (e: 'update:trialPoints', value: number): void;
    (e: 'configure-oauth'): void;
    (e: 'configure-sender'): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();

type SignupMode = 'scan' | 'account' | 'mixed';
type ScanPlatform = 'wechat' | 'qq' | 'douyin';
type AccountKind = 'email' | 'phone';

const SIGNUP_MODES: SegmentedSliderOption<SignupMode>[] = [
    { value: 'scan', label: '扫码注册' },
    { value: 'account', label: '账号注册' },
    { value: 'mixed', label: '混合注册' },
];

const SCAN_PLATFORMS: { value: ScanPlatform; label: string }[] = [
    { value: 'wechat', label: '微信' },
    { value: 'qq', label: 'QQ' },
    { value: 'douyin', label: '抖音' },
];

const ACCOUNT_KINDS: { value: AccountKind; label: string }[] = [
    { value: 'email', label: '邮箱' },
    { value: 'phone', label: '手机' },
];

// Stored per line; the page binds the loaded row, and without a binding the card keeps its own copy.
// Mixed offers both ways; the client shows scan sign-up first.
const signup = defineModel<LineSignupPolicy>('signup', { default: () => ({ ...DEFAULT_LINE_SIGNUP }) });
const setSignup = <K extends keyof LineSignupPolicy>(key: K, value: LineSignupPolicy[K]) => {
    signup.value = { ...signup.value, [key]: value };
};

// Lists are stored comma-separated in a fixed order.
const splitList = <T extends string>(raw: string) => raw.split(',').filter(Boolean) as T[];
const joinInOrder = <T extends string>(picked: T[], order: { value: T }[]) =>
    order.map(option => option.value).filter(value => picked.includes(value)).join(',');

const signupMode = computed<SignupMode>({
    get: () => signup.value.signup_mode,
    set: value => setSignup('signup_mode', value),
});
const scanPlatforms = computed<ScanPlatform[]>({
    get: () => splitList<ScanPlatform>(signup.value.scan_issuers),
    set: value => setSignup('scan_issuers', joinInOrder(value, SCAN_PLATFORMS)),
});
// Ticked scan platforms whose sign-in app is missing or switched off in 系统设置.
const scanPlatformsNotReady = computed(() => {
    if (!props.oauthApps) return [];
    return scanPlatforms.value
        .filter(platform => !props.oauthApps!.some(app => app.issuer === platform && app.configured && app.enabled))
        .map(platform => OAUTH_ISSUER_LABELS[platform]);
});

const accountKinds = computed<AccountKind[]>({
    get: () => splitList<AccountKind>(signup.value.account_kinds),
    set: value => setSignup('account_kinds', joinInOrder(value, ACCOUNT_KINDS)),
});
// Ticked account kinds with no enabled sending service on their channel: the client does not offer
// them, since no code could reach the user.
const ACCOUNT_KIND_CHANNELS: Record<AccountKind, string> = { email: 'email', phone: 'sms' };
const accountKindsNotReady = computed(() => {
    if (!props.senderConfigs) return [];
    return ACCOUNT_KINDS
        .filter(kind => accountKinds.value.includes(kind.value))
        .filter(kind => !props.senderConfigs!.some(config => config.channel === ACCOUNT_KIND_CHANNELS[kind.value] && config.enabled))
        .map(kind => kind.label);
});

// Each group keeps at least one choice, so the last active tile cannot be turned off.
const toggleChoice = <T>(list: T[], value: T): T[] => {
    if (!list.includes(value)) return [...list, value];
    return list.length > 1 ? list.filter(item => item !== value) : list;
};

const toast = useToast();
const { copy } = useClipboard();

// Idle cleanup removes never-paid accounts that stayed inactive for the chosen span; 0 days means off.
const IDLE_CLEANUP_OPTIONS: { value: string; label: string }[] = [
    { value: 'off', label: '关闭' },
    { value: '90', label: '一季' },
    { value: '365', label: '一年' },
    { value: '730', label: '两年' },
];
const idleCleanup = computed<string>({
    get: () => (signup.value.idle_purge_days ? String(signup.value.idle_purge_days) : 'off'),
    set: value => setSignup('idle_purge_days', value === 'off' ? 0 : Number(value)),
});

// The admin's own user agreement link, shown on the client sign-up page.
const agreementUrl = computed<string>({
    get: () => signup.value.agreement_url,
    set: value => setSignup('agreement_url', value),
});
const agreementInvalid = computed(() => agreementUrl.value.trim() !== '' && !/^https?:\/\/\S+$/i.test(agreementUrl.value.trim()));

const pasteAgreement = async () => {
    try {
        const text = (await navigator.clipboard.readText()).trim();
        if (!text) {
            toast.warning('剪贴板是空的');
            return;
        }
        agreementUrl.value = text;
    } catch {
        toast.error('无法读取剪贴板，请手动粘贴');
    }
};

const copyAgreement = () => {
    const url = agreementUrl.value.trim();
    if (!url) {
        toast.warning('还没有填写用户协议链接');
        return;
    }
    copy(url);
    toast.success('已复制用户协议链接');
};

// Sign-up gift window: empty dates leave that side open.
const benefitStart = computed<string>({
    get: () => signup.value.gift_start,
    set: value => setSignup('gift_start', value ?? ''),
});
const benefitEnd = computed<string>({
    get: () => signup.value.gift_end,
    set: value => setSignup('gift_end', value ?? ''),
});
const benefitRangeInvalid = computed(() => benefitStart.value !== '' && benefitEnd.value !== '' && benefitEnd.value < benefitStart.value);

const todayString = () => {
    const now = new Date();
    return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
};

// Switched off wins; an empty date leaves that side open, as the server grants it.
const benefitStatus = computed<{ label: string; class: string }>(() => {
    if (!props.allowTrial) return { label: '已停止', class: 'border-border/60 bg-muted/40 text-muted-foreground' };
    const today = todayString();
    if (benefitStart.value && today < benefitStart.value) return { label: '未开始', class: 'border-border/60 text-muted-foreground' };
    if (benefitEnd.value && today > benefitEnd.value) return { label: '已结束', class: 'border-destructive/40 text-destructive' };
    return { label: '进行中', class: 'border-primary/40 bg-primary/10 text-primary' };
});

// Same outline look as the copy button next to the app ID.
const iconButtonClass = 'h-9 w-9 shrink-0 border-border/50 bg-background/70 hover:border-primary/20 hover:bg-background/90';
// Fixed-height block labels keep every control in a row on the same top edge.
const fieldLabelClass = 'block h-4 text-[10px] leading-4 font-bold text-muted-foreground uppercase tracking-wider';

// Gifted time is stored in minutes; the unit only changes how it is typed.
const TIME_UNITS: { value: number; label: string }[] = [
    { value: 1, label: '分' },
    { value: 60, label: '时' },
    { value: 1440, label: '天' },
];

// Largest unit that divides the stored minutes evenly, so 1440 shows as 1 天.
const pickTimeUnit = (minutes?: number) => {
    if (!minutes) return 1440;
    return [...TIME_UNITS].reverse().find(unit => minutes % unit.value === 0)?.value ?? 1;
};

const timeUnit = ref(pickTimeUnit(props.trialTime));

// Re-derive the unit when the stored value is reloaded (discard / save).
watch(() => props.trialTime, minutes => {
    if (minutes && minutes % timeUnit.value !== 0) timeUnit.value = pickTimeUnit(minutes);
});

const trialTimeInUnit = () => (props.trialTime ? String(props.trialTime / timeUnit.value) : props.trialTime === 0 ? '0' : '');

const updateTrialTime = (raw: string | number) => {
    const amount = Number(raw);
    emit('update:trialTime', Number.isFinite(amount) ? Math.round(amount * timeUnit.value) : 0);
};

// Switching the unit keeps the typed number, so "3 天" stays 3 of the new unit.
const changeTimeUnit = (unit: unknown) => {
    const next = Number(unit);
    const amount = (props.trialTime ?? 0) / timeUnit.value;
    timeUnit.value = next;
    if (amount) emit('update:trialTime', Math.round(amount * next));
};

// Invite reward: one trial card for the inviter when someone they invited first pays, typed in the
// same units as the gift and stored in minutes; a line sets how many an inviter gets a month.
const inviteTimeUnit = ref(pickTimeUnit(signup.value.invite_minutes));
watch(() => signup.value.invite_minutes, minutes => {
    if (minutes && minutes % inviteTimeUnit.value !== 0) inviteTimeUnit.value = pickTimeUnit(minutes);
});
const inviteTimeInUnit = computed(() => String((signup.value.invite_minutes ?? 0) / inviteTimeUnit.value));
const updateInviteTime = (raw: string | number) => {
    const amount = Number(raw);
    setSignup('invite_minutes', Number.isFinite(amount) ? Math.max(Math.round(amount * inviteTimeUnit.value), 0) : 0);
};
const changeInviteTimeUnit = (unit: unknown) => {
    const next = Number(unit);
    const amount = (signup.value.invite_minutes ?? 0) / inviteTimeUnit.value;
    inviteTimeUnit.value = next;
    if (amount) setSignup('invite_minutes', Math.round(amount * next));
};
const inviteCapInvalid = computed(() => {
    const cap = signup.value.invite_monthly_cap;
    return !Number.isInteger(cap) || cap < 1 || cap > 100;
});
</script>

<template>
    <Card class="app-content-panel shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center justify-between">
                <span class="flex items-center">
                    <UserPlus class="w-5 h-5 mr-2 text-primary" /> 注册配置
                </span>
                <Lightbulb @click="emit('show-help')" class="w-4 h-4 text-amber-400/60 hover:text-amber-400 cursor-pointer transition-colors" />
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-4 pt-1">
            <!-- Top row: sign-up switch and idle cleanup (left), the user agreement link (right). -->
            <div data-testid="signup-basics" class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div class="grid min-w-0 grid-cols-2 gap-2">
                    <div class="min-w-0 space-y-1">
                        <span id="signup-register-label" :class="fieldLabelClass">注册开关</span>
                        <button
                            type="button"
                            data-testid="signup-register-toggle"
                            aria-labelledby="signup-register-label"
                            :aria-pressed="props.allowRegister"
                            :class="cn(tileBase, 'h-9', props.allowRegister ? tileOn : tileOff)"
                            @click="emit('toggle-allow-register', !props.allowRegister)"
                        >{{ props.allowRegister ? '已开启' : '已关闭' }}</button>
                    </div>
                    <div class="min-w-0 space-y-1">
                        <span id="signup-idle-label" :class="fieldLabelClass">闲号清理</span>
                        <Select v-model="idleCleanup">
                            <SelectTrigger data-testid="signup-idle-cleanup" aria-labelledby="signup-idle-label" class="h-9 w-full min-w-0 text-sm">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem v-for="option in IDLE_CLEANUP_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                            </SelectContent>
                        </Select>
                    </div>
                </div>
                <div class="min-w-0 space-y-1">
                    <Label for="signup-agreement-url" :class="fieldLabelClass">用户协议</Label>
                    <div class="flex items-center gap-1">
                        <Input
                            id="signup-agreement-url"
                            v-model="agreementUrl"
                            data-testid="signup-agreement-url"
                            type="url"
                            placeholder="https://"
                            :aria-invalid="agreementInvalid || undefined"
                            :class="cn('h-9 min-w-0 flex-1 font-mono text-xs', agreementInvalid && 'border-destructive focus-visible:ring-destructive')"
                        />
                        <TooltipButton data-testid="signup-agreement-paste" label="粘贴" variant="outline" size="icon" :class="iconButtonClass" @click="pasteAgreement">
                            <ClipboardPaste class="w-3.5 h-3.5" />
                        </TooltipButton>
                        <TooltipButton data-testid="signup-agreement-copy" label="复制" variant="outline" size="icon" :class="iconButtonClass" @click="copyAgreement">
                            <Copy class="w-3.5 h-3.5" />
                        </TooltipButton>
                    </div>
                </div>
            </div>

            <!-- With sign-up switched off, what and how new users get no longer applies. -->
            <div data-testid="signup-benefit-section" class="p-3 rounded-lg border transition-opacity" :class="(!props.allowTrial || !props.allowRegister) && 'opacity-50'" :inert="!props.allowRegister">
                <div class="flex items-center justify-between mb-2">
                    <span class="text-[10px] font-bold text-teal-700 uppercase tracking-wider flex items-center">
                        <PartyPopper class="w-3 h-3 mr-1.5" /> 注册福利
                    </span>
                    <div
                        @click="emit('toggle-allow-trial', !props.allowTrial)"
                        :class="cn(
                            'flex items-center justify-center px-3 h-6 rounded-md border transition-all cursor-pointer text-[10px] font-bold',
                            props.allowTrial ? 'border-teal-500 bg-teal-500/10 text-teal-600' : 'border-border/50 bg-background/70 text-muted-foreground hover:border-teal-500/20 hover:bg-background/90',
                            props.allowTrialAnimation === 'enabled' ? 'border-sweep-green' : '',
                            props.allowTrialAnimation === 'disabled' ? 'border-sweep-red' : ''
                        )">
                        {{ props.allowTrial ? '已启用' : '未启用' }}
                    </div>
                </div>
                <!-- Gift (left) and its time window with the current status (right). -->
                <div data-testid="signup-benefit-row" class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div v-if="props.billingMode !== 'points'" data-testid="trial-time-field" class="min-w-0 space-y-1">
                        <Label for="trial-time" :class="fieldLabelClass">赠送时长</Label>
                        <div class="flex items-center gap-2">
                            <Input
                                id="trial-time"
                                type="number"
                                min="0"
                                :model-value="trialTimeInUnit()"
                                class="h-9 min-w-0 flex-1 text-sm"
                                :disabled="!props.allowTrial"
                                @update:model-value="updateTrialTime"
                            />
                            <Select :model-value="String(timeUnit)" :disabled="!props.allowTrial" @update:model-value="changeTimeUnit">
                                <SelectTrigger data-testid="trial-time-unit" aria-label="赠送时长单位" class="h-9 w-16 shrink-0 text-xs">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="unit in TIME_UNITS" :key="unit.value" :value="String(unit.value)">{{ unit.label }}</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                    </div>
                    <div v-else data-testid="trial-points-field" class="min-w-0 space-y-1">
                        <Label for="trial-points" :class="fieldLabelClass">赠送点数</Label>
                        <Input
                            id="trial-points"
                            type="number"
                            :model-value="props.trialPoints"
                            class="h-9 text-sm"
                            :disabled="!props.allowTrial"
                            @update:model-value="emit('update:trialPoints', Number($event))"
                        />
                    </div>
                    <div data-testid="signup-benefit-window" class="grid min-w-0 grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] gap-2">
                        <div class="min-w-0 space-y-1">
                            <Label for="signup-benefit-start" :class="fieldLabelClass">起始时间</Label>
                            <Input
                                id="signup-benefit-start"
                                v-model="benefitStart"
                                data-testid="signup-benefit-start"
                                type="date"
                                :disabled="!props.allowTrial"
                                class="h-9 min-w-0 px-2 text-xs"
                            />
                        </div>
                        <div class="min-w-0 space-y-1">
                            <Label for="signup-benefit-end" :class="fieldLabelClass">结束时间</Label>
                            <Input
                                id="signup-benefit-end"
                                v-model="benefitEnd"
                                data-testid="signup-benefit-end"
                                type="date"
                                :min="benefitStart || undefined"
                                :disabled="!props.allowTrial"
                                :aria-invalid="benefitRangeInvalid || undefined"
                                :class="cn('h-9 min-w-0 px-2 text-xs', benefitRangeInvalid && 'border-destructive focus-visible:ring-destructive')"
                            />
                        </div>
                        <div class="space-y-1">
                            <!-- No visible header: the badge reads for itself; the spacer keeps it level with the dates. -->
                            <span aria-hidden="true" class="block h-4"></span>
                            <output
                                data-testid="signup-benefit-status"
                                aria-label="当前状态"
                                :class="cn('flex h-9 items-center justify-center whitespace-nowrap rounded-md border px-2 text-xs font-bold', benefitStatus.class)"
                            >{{ benefitStatus.label }}</output>
                        </div>
                    </div>
                </div>
            </div>

            <!-- Invites only bring new users through sign-up, so they rest with it too. -->
            <div
                data-testid="signup-invite-section"
                class="p-3 rounded-lg border transition-opacity"
                :class="(!signup.invite_enabled || !props.allowRegister) && 'opacity-50'"
                :inert="!props.allowRegister"
            >
                <div class="flex items-center justify-between mb-2">
                    <span class="text-[10px] font-bold text-primary uppercase tracking-wider flex items-center">
                        <Gift class="w-3 h-3 mr-1.5" /> 邀请奖励
                    </span>
                    <button
                        type="button"
                        data-testid="signup-invite-toggle"
                        :aria-pressed="signup.invite_enabled"
                        :class="cn(
                            'flex items-center justify-center px-3 h-6 rounded-md border transition-all text-[10px] font-bold',
                            signup.invite_enabled ? 'border-primary bg-primary/10 text-primary' : 'border-border/50 bg-background/70 text-muted-foreground hover:border-primary/20 hover:bg-background/90'
                        )"
                        @click="setSignup('invite_enabled', !signup.invite_enabled)"
                    >{{ signup.invite_enabled ? '已启用' : '未启用' }}</button>
                </div>
                <!-- What one reward gives (left) and how many an inviter gets a month (right). -->
                <div data-testid="signup-invite-row" class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div v-if="props.billingMode !== 'points'" data-testid="invite-time-field" class="min-w-0 space-y-1">
                        <Label for="invite-time" :class="fieldLabelClass">每份时长</Label>
                        <div class="flex items-center gap-2">
                            <Input
                                id="invite-time"
                                data-testid="signup-invite-time"
                                type="number"
                                min="0"
                                :model-value="inviteTimeInUnit"
                                class="h-9 min-w-0 flex-1 text-sm"
                                :disabled="!signup.invite_enabled"
                                @update:model-value="updateInviteTime"
                            />
                            <Select :model-value="String(inviteTimeUnit)" :disabled="!signup.invite_enabled" @update:model-value="changeInviteTimeUnit">
                                <SelectTrigger data-testid="signup-invite-time-unit" aria-label="每份时长单位" class="h-9 w-16 shrink-0 text-xs">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="unit in TIME_UNITS" :key="unit.value" :value="String(unit.value)">{{ unit.label }}</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                    </div>
                    <div v-else data-testid="invite-points-field" class="min-w-0 space-y-1">
                        <Label for="invite-points" :class="fieldLabelClass">每份点数</Label>
                        <Input
                            id="invite-points"
                            data-testid="signup-invite-points"
                            type="number"
                            min="0"
                            :model-value="signup.invite_coin"
                            class="h-9 text-sm"
                            :disabled="!signup.invite_enabled"
                            @update:model-value="setSignup('invite_coin', Math.max(Number($event) || 0, 0))"
                        />
                    </div>
                    <div class="min-w-0 space-y-1">
                        <Label for="invite-monthly-cap" :class="fieldLabelClass">每人每月</Label>
                        <div class="flex items-center gap-2">
                            <Input
                                id="invite-monthly-cap"
                                data-testid="signup-invite-cap"
                                type="number"
                                min="1"
                                max="100"
                                :model-value="signup.invite_monthly_cap"
                                :disabled="!signup.invite_enabled"
                                :aria-invalid="inviteCapInvalid || undefined"
                                :class="cn('h-9 min-w-0 flex-1 text-sm', inviteCapInvalid && 'border-destructive focus-visible:ring-destructive')"
                                @update:model-value="setSignup('invite_monthly_cap', Number($event))"
                            />
                            <span class="w-16 shrink-0 text-center text-xs text-muted-foreground">份</span>
                        </div>
                    </div>
                </div>
            </div>

            <!-- Scan platforms stay live and visible whatever the mode: they decide which platforms sign in and bind; the mode only decides whether scanning signs up. -->
            <div data-testid="signup-mode-section" class="p-3 rounded-lg border">
                <span id="signup-mode-label" class="text-[10px] font-bold text-primary uppercase tracking-wider flex items-center mb-2">
                    <UserPlus class="w-3 h-3 mr-1.5" /> 注册方式
                </span>
                <div data-testid="signup-mode-picker" class="transition-opacity" :class="!props.allowRegister && 'opacity-50'" :inert="!props.allowRegister">
                    <SegmentedSlider
                        v-model="signupMode"
                        :options="SIGNUP_MODES"
                        aria-labelledby="signup-mode-label"
                        data-test-id="signup-mode"
                    />
                </div>
                <div data-testid="signup-scan-group" class="space-y-1 mt-2">
                    <div class="flex h-4 items-center justify-between gap-2">
                        <span id="signup-scan-label" :class="fieldLabelClass">扫码平台</span>
                        <!-- Credentials live in 系统设置; this row only says what is missing and links there. -->
                        <span v-if="scanPlatformsNotReady.length" data-testid="signup-scan-oauth-status" class="flex min-w-0 items-center gap-1.5 text-[10px] leading-4">
                            <span class="truncate text-warning">未配置：{{ scanPlatformsNotReady.join('、') }}</span>
                            <button type="button" data-testid="signup-scan-oauth-link" class="shrink-0 font-bold text-primary hover:underline" @click="emit('configure-oauth')">去配置</button>
                        </span>
                    </div>
                    <div role="group" aria-labelledby="signup-scan-label" class="grid grid-cols-3 gap-2">
                        <button
                            v-for="platform in SCAN_PLATFORMS"
                            :key="platform.value"
                            type="button"
                            :data-testid="`signup-scan-${platform.value}`"
                            :aria-pressed="scanPlatforms.includes(platform.value)"
                            :class="cn(tileBase, 'h-9', scanPlatforms.includes(platform.value) ? tileOn : tileOff)"
                            @click="scanPlatforms = toggleChoice(scanPlatforms, platform.value)"
                        >{{ platform.label }}</button>
                    </div>
                </div>
                <div
                    v-if="signupMode !== 'scan'"
                    data-testid="signup-account-group"
                    class="space-y-1 mt-2 transition-opacity"
                    :class="!props.allowRegister && 'opacity-50'"
                    :inert="!props.allowRegister"
                >
                    <div class="flex h-4 items-center justify-between gap-2">
                        <span id="signup-account-label" :class="fieldLabelClass">账号类型</span>
                        <!-- Sending services live in 系统设置 too; this row only says which kinds cannot get a code. -->
                        <span v-if="accountKindsNotReady.length" data-testid="signup-account-sender-status" class="flex min-w-0 items-center gap-1.5 text-[10px] leading-4">
                            <span class="truncate text-warning">未配置：{{ accountKindsNotReady.join('、') }}</span>
                            <button type="button" data-testid="signup-account-sender-link" class="shrink-0 font-bold text-primary hover:underline" @click="emit('configure-sender')">去配置</button>
                        </span>
                    </div>
                    <div role="group" aria-labelledby="signup-account-label" class="grid grid-cols-2 gap-2">
                        <button
                            v-for="kind in ACCOUNT_KINDS"
                            :key="kind.value"
                            type="button"
                            :data-testid="`signup-account-${kind.value}`"
                            :aria-pressed="accountKinds.includes(kind.value)"
                            :class="cn(tileBase, 'h-9', accountKinds.includes(kind.value) ? tileOn : tileOff)"
                            @click="accountKinds = toggleChoice(accountKinds, kind.value)"
                        >{{ kind.label }}</button>
                    </div>
                </div>
            </div>
        </CardContent>
    </Card>
</template>
