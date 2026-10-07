<script setup lang="ts">
// EndUserDetailDialog: one identity's profile over the user list, in the tabs the portal shows; the list keeps the identity and tab in its URL.
import { computed, ref, watch, type Component } from 'vue';
import { useRouter } from 'vue-router';
import { useClipboard } from '@vueuse/core';
import { Award, CalendarClock, Copy, IdCard, MonitorSmartphone, ShieldAlert, Ticket, Unlink, UserX, X } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import { pageTabsTriggerClass } from '@/layout/pageActions';
import api from '@/lib/axios';
import {
    DOG_KEY_VERSIONS,
    END_USER_MODE_LABELS,
    END_USER_DEVICE_STATUS_CLASSES,
    END_USER_DEVICE_STATUS_LABELS,
    ENFORCEMENT_ACTION_LABELS,
    ENFORCEMENT_STATUS_LABELS,
    ENFORCEMENT_TAG_LABELS,
    TIME_TIER_LABELS,
    endUserDisplayName,
    enforcementReleasable,
    type EndUserDevice,
    type EndUserDevices,
    type EndUserDeviceSummary,
    type EndUserEnforcement,
    type EndUserLevel,
    type EndUserLevelTrial,
    type EndUserTrustScore,
    type EndUserProfile,
    type EndUserRedemption,
} from '@/types/endUser';
import { RISK_SIGNAL_LABELS } from '@/types/appeal';
import { cardBatchGrantText } from '@/types/cardBatch';
import { lostSessionHint, sessionDeviceLabel } from '@/types/session';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import EndUserActionMenu from './EndUserActionMenu.vue';
import EndUserActions, { type EndUserAction } from './EndUserActions.vue';
import EndUserDeviceUnbindDialog from './EndUserDeviceUnbindDialog.vue';
import EndUserEnforcementReleaseDialog from './EndUserEnforcementReleaseDialog.vue';
import EndUserStatusBadges from './EndUserStatusBadges.vue';
import { oauthBindingDetail, oauthBindingSummary } from './endUserOAuth';
import { LICENSE_DETAIL_DIALOG_CLASS, focusDetailDialog } from './detailDialogClass';
import { OWNER_END_USER_PORTAL, type EndUserDetailTab as DetailTab, type EndUserPortal } from './endUserPortal';

const ALL_TABS: ReadonlyArray<{ value: DetailTab; label: string; icon: Component }> = [
    { value: 'profile', label: '基本信息', icon: IdCard },
    { value: 'rights', label: '权益明细', icon: CalendarClock },
    { value: 'redemptions', label: '兑换记录', icon: Ticket },
    { value: 'enforcements', label: '处置记录', icon: ShieldAlert },
    { value: 'devices', label: '绑定设备', icon: MonitorSmartphone },
];

const SOURCE_LABELS: Record<string, string> = {
    shop: '商城订单',
    in_app: '端内购买',
    wholesale: '游商批发',
    trial_issue: '发放试用卡',
    direct: '后台开单',
    invite: '邀请奖励',
};

const props = withDefaults(defineProps<{
    // The identity to show; empty closes the dialog.
    userId: string;
    tab?: string;
    portal?: EndUserPortal;
}>(), {
    tab: '',
    portal: () => OWNER_END_USER_PORTAL,
});

const emit = defineEmits<{
    'update:tab': [tab: DetailTab];
    close: [];
    changed: [id: string];
    erased: [id: string];
}>();

const router = useRouter();
const toast = useToast();
const { copy } = useClipboard();
// The content reaches under the scrollbar so its edges stay on the header and tabs' edges.
const scrollbarAlignment = useScrollbarContentAlignment();

const tabs = computed(() => ALL_TABS.filter(item => props.portal.tabs.includes(item.value)));
// A tab the portal does not show, such as one from an owner's link, falls back to the first tab.
const activeTab = computed<DetailTab>(() => tabs.value.some(item => item.value === props.tab) ? props.tab as DetailTab : 'profile');

// The identity whose data is on screen. It outlives a close so the content stays put while the
// dialog fades out, and it guards against a late answer for an identity no longer shown.
const shownId = ref('');
const profile = ref<EndUserProfile | null>(null);
const loadError = ref('');
const notFound = ref(false);
const actions = ref<InstanceType<typeof EndUserActions> | null>(null);

const redemptions = ref<EndUserRedemption[] | null>(null);
const enforcements = ref<EndUserEnforcement[] | null>(null);
// The trust score above the owner's enforcement records; it comes with them.
const trustScore = ref<EndUserTrustScore | null>(null);
const devices = ref<EndUserDevices | null>(null);
const tabError = ref('');
// The level block under the rights reads on its own, so a failed read leaves the rights in place.
const level = ref<EndUserLevel | null>(null);
const levelError = ref('');
const unbindTarget = ref<EndUserDevice | null>(null);
const releaseTarget = ref<EndUserEnforcement | null>(null);

const displayName = computed(() => profile.value ? endUserDisplayName(profile.value) : '');

function userPath(id: string) {
    return `${props.portal.apiBase}/${encodeURIComponent(id)}`;
}

// Without a profile the dialog shows loading until one of notFound or loadError is set.
async function loadProfile() {
    const id = shownId.value;
    loadError.value = '';
    notFound.value = false;
    try {
        const response = await api.get(userPath(id));
        if (id === shownId.value) profile.value = response.data;
    } catch (err: unknown) {
        if (id !== shownId.value) return;
        const status = getErrorStatus(err);
        if (status === 404 || status === 403) {
            notFound.value = true;
            profile.value = null;
        } else {
            loadError.value = getErrorMessage(err, '加载用户档案失败');
        }
    }
}

async function loadLevel() {
    const id = shownId.value;
    levelError.value = '';
    try {
        const data = (await api.get(`${userPath(id)}/level`)).data;
        if (id === shownId.value) level.value = data;
    } catch (err: unknown) {
        if (id === shownId.value) levelError.value = getErrorMessage(err, '加载失败，请稍后重试');
    }
}

async function loadTab(tab: DetailTab, force = false) {
    if (tab === 'rights') {
        if (force || !level.value) await loadLevel();
        return;
    }
    const id = shownId.value;
    const path = userPath(id);
    tabError.value = '';
    try {
        if (tab === 'redemptions' && (force || !redemptions.value)) {
            const items = (await api.get(`${path}/redemptions`)).data.items || [];
            if (id === shownId.value) redemptions.value = items;
        } else if (tab === 'enforcements' && (force || !enforcements.value)) {
            const data = (await api.get(`${path}/enforcements`)).data;
            if (id === shownId.value) {
                enforcements.value = data.items || [];
                trustScore.value = data.score ?? null;
            }
        } else if (tab === 'devices' && (force || !devices.value)) {
            const data = (await api.get(`${path}/devices`)).data;
            if (id === shownId.value) devices.value = { items: data.items || [], summary: data.summary };
        }
    } catch (err: unknown) {
        if (id === shownId.value) tabError.value = getErrorMessage(err, '加载失败，请稍后重试');
    }
}

// Reads the profile, then only the tab on screen; the other tabs load when first shown.
async function loadShown() {
    await loadProfile();
    if (profile.value) await loadTab(activeTab.value);
}

// Every open reads fresh data. Reopening the same identity keeps its profile on screen while it
// reloads; another identity starts from the loading state.
function openIdentity(id: string) {
    if (id !== shownId.value) profile.value = null;
    shownId.value = id;
    redemptions.value = enforcements.value = devices.value = level.value = null;
    tabError.value = levelError.value = '';
    void loadShown();
}

watch([() => props.userId, activeTab], ([id, tab], previous) => {
    if (!id) {
        // Closing by browser back also closes the confirms opened from the dialog.
        unbindTarget.value = null;
        releaseTarget.value = null;
        actions.value?.dismiss();
        return;
    }
    if (id !== previous?.[0]) {
        openIdentity(id);
    } else if (profile.value) {
        void loadTab(tab);
    }
}, { immediate: true });

function switchTab(tab: string) {
    if (tabs.value.some(item => item.value === tab)) emit('update:tab', tab as DetailTab);
}

function onOpenChange(open: boolean) {
    if (!open) emit('close');
}

function runAction(action: EndUserAction) {
    if (profile.value) void actions.value?.run(action, profile.value);
}

function onChanged(id: string) {
    if (id === shownId.value) {
        void loadProfile();
        if (activeTab.value !== 'profile' && activeTab.value !== 'rights') void loadTab(activeTab.value, true);
    }
    emit('changed', id);
}

function onUnbound() {
    void loadTab('devices', true);
}

// A released record may have been what blocked erasing or what the list badges show.
function onReleased() {
    void loadTab('enforcements', true);
    emit('changed', shownId.value);
}

// What took the trust score down: each signal of the last days with what it still takes off.
function scoreDetail(score: EndUserTrustScore): string {
    if (score.signals.length === 0) return '最近没有扣分的信号';
    return score.signals.map(signal => `${RISK_SIGNAL_LABELS[signal.type] || signal.type} · ${monthDay(signal.occurred_at, true)} · -${signal.deducted}`).join('\n');
}
// The record's second line: where it came from, when, and when it ends or was lifted. Phones get
// month and day only, and the lift time in place of the end, which no longer matters then.
function enforcementMeta(record: EndUserEnforcement, short = false): string {
    const source = ENFORCEMENT_TAG_LABELS[record.triggered_by_tag] || record.triggered_by_tag;
    if (short) {
        const end = record.released_at
            ? `解除 ${monthDay(record.released_at)}`
            : record.expires_at ? `到期 ${monthDay(record.expires_at, true)}` : '不到期';
        return [source, monthDay(record.occurred_at), end].join(' · ');
    }
    const end = record.expires_at ? `到期 ${formatDateTime(record.expires_at)}` : '不到期';
    return [source, formatDateTime(record.occurred_at), end].join(' · ');
}

const rightsRows = computed(() => {
    const value = profile.value;
    if (!value) return [];
    const entitlement = value.entitlement;
    return [
        { label: '到期时间', value: entitlement.permanent ? '永久' : entitlement.expires_at ? formatDateTime(entitlement.expires_at) : '未开通时长' },
        { label: '时长档位', value: entitlement.active_tier ? TIME_TIER_LABELS[entitlement.active_tier] || entitlement.active_tier : '—' },
        { label: '币余额', value: String(entitlement.coin_balance) },
        { label: '暂停计时至', value: entitlement.freeze_until ? formatDateTime(entitlement.freeze_until) : '—' },
        { label: '当前版本', value: value.active_edition_name || '—' },
        { label: '权益来源', value: rightsSource(value) },
    ];
});

const levelRows = computed(() => {
    const value = level.value;
    if (!value?.enabled) return [];
    const held = value.held_until && new Date(value.held_until).getTime() > Date.now() ? formatDateTime(value.held_until, 'date') : '—';
    return [
        { label: '当前等级', value: value.level > 0 ? `V${value.level}` : '—' },
        { label: '积分', value: String(value.points) },
        { label: '离下一级', value: value.next_gap === undefined ? '已到最高级' : `还差 ${value.next_gap} 分` },
        { label: '保级至', value: held },
        { label: '高线试用', value: trialsText(value.trials), wide: true },
    ];
});

// Each level trial with its edition and the day it ends, or that it ended.
function trialsText(trials: EndUserLevelTrial[]): string {
    if (trials.length === 0) return '—';
    return trials.map((trial) => {
        const name = trial.edition_name || '已删除的版本';
        return new Date(trial.ends_at).getTime() > Date.now() ? `${name}，到 ${monthDay(trial.ends_at)}` : `${name}，已结束`;
    }).join('；');
}

// A ledger amount with its sign; a zero stays bare.
function signed(value: number, sign: string): string {
    return value === 0 ? '0' : `${sign}${value}`;
}

// Where the identity's rights came from: a free grant, a purchase, or nothing yet.
function rightsSource(profile: EndUserProfile): string {
    const entitlement = profile.entitlement;
    if (entitlement.trial_grant) return '试用';
    if (entitlement.permanent || entitlement.expires_at || entitlement.coin_balance > 0) return '付费';
    return '未开通';
}

// Month and day, and the time when asked; the year only shows when it is not this year's.
function monthDay(value: string, withTime = false): string {
    const text = formatDateTime(value, withTime ? 'datetime' : 'date');
    return text.startsWith(`${new Date().getFullYear()}-`) ? text.slice(5) : text;
}

// The line above the devices: slots in use and free switches left. Phones get the short form, which
// leaves out when the next free switch comes.
function deviceSummary(summary: EndUserDeviceSummary, short = false): string {
    if (summary.quota === null) return '企业身份不受设备名额限制';
    const parts = [short ? `已绑 ${summary.bound}/${summary.quota} 台` : `已绑 ${summary.bound} / 名额 ${summary.quota} 台`];
    if (summary.free_used !== null && summary.free_quota !== null) {
        parts.push(short ? `免费换机 ${summary.free_used}/${summary.free_quota}` : `本期免费换机已用 ${summary.free_used} / ${summary.free_quota} 次`);
        if (!short && summary.next_free_at) parts.push(`下次最早 ${monthDay(summary.next_free_at)}`);
    }
    return parts.join(' · ');
}

// The device's second line: when it was bound and until when, then where its session runs from.
// Empty parts are skipped so no separator stands alone; phones keep the bind date and heartbeat.
function deviceMeta(device: EndUserDevice, short = false): string {
    const heartbeat = device.last_heartbeat_at ? `心跳 ${formatDateTime(device.last_heartbeat_at, 'relative')}` : '';
    if (short) return [`绑定于 ${monthDay(device.bound_at)}`, heartbeat].filter(Boolean).join(' · ');
    return [`绑定于 ${monthDay(device.bound_at, true)}`, `到期 ${monthDay(device.expires_at)}`, device.ip, device.location, heartbeat]
        .filter(Boolean).join(' · ');
}

function deviceStatusHint(device: EndUserDevice): string {
    if (device.status !== 'lost' || !device.last_heartbeat_at || !device.session_expires_at) return '';
    return lostSessionHint({ last_heartbeat_at: device.last_heartbeat_at, expires_at: device.session_expires_at });
}

// A redemption leads to its batch's dialog on the portal's card list; this dialog's state stays in
// the user list URL, so going back reopens it on this tab.
function openBatch(redemption: EndUserRedemption) {
    if (redemption.purchase_id) void router.push({ path: props.portal.cardsPath, query: { batch: redemption.purchase_id } });
}

// The dog's algorithm and a short form of its public key, for checking against the vendor's list;
// the copy button next to it takes the whole key.
const dogKey = computed(() => {
    const value = profile.value;
    if (!value?.dog_id) return null;
    const algorithm = DOG_KEY_VERSIONS.find(item => item.value === value.dog_key_ver)?.label ?? value.dog_key_ver ?? '';
    const key = value.dog_id;
    return { text: [algorithm, `${key.slice(0, 6)}…${key.slice(-4)}`].filter(Boolean).join(' · '), key };
});

function copyDogKey() {
    if (!dogKey.value) return;
    copy(dogKey.value.key);
    toast.success('已复制公钥');
}

interface ProfileRow {
    label: string;
    value: string;
    mono?: boolean;
    // A whole row below three columns; fullRow takes a whole row at every width.
    wide?: boolean;
    fullRow?: boolean;
    dogKey?: boolean;
    tooltip?: string;
    testId?: string;
}

const profileRows = computed((): ProfileRow[] => {
    const value = profile.value;
    if (!value) return [];
    const renew = value.renew_window;
    const invites = value.invites;
    // The owner's alone: who invited the identity and whom it invited, then the renewal window on a
    // row of its own so the agent and the date stay on one line.
    const ownerRows: ProfileRow[] = props.portal.agent ? [] : [
        { label: '邀请人', value: invites?.invited_by ? endUserDisplayName(invites.invited_by) : '无', testId: 'end-user-detail-invited-by' },
        { label: '已邀请', value: invites?.invited ? `${invites.invited} 人 · 发了 ${invites.rewarded} 份` : '无', testId: 'end-user-detail-invites' },
        {
            label: '续费窗口',
            value: renew ? `游商 ${renew.agent_name || '—'}，到 ${formatDateTime(renew.until, 'date')}` : '无',
            fullRow: true,
            testId: 'end-user-detail-renew-window',
        },
    ];
    return [
        { label: '身份 ID', value: value.id, mono: true, wide: true },
        { label: '登录方式', value: END_USER_MODE_LABELS[value.mode] },
        { label: '用户名', value: value.user_name || '—' },
        { label: '邮箱', value: value.email_masked || '—' },
        { label: '手机', value: value.phone_masked || '—' },
        { label: '硬件狗', value: value.dog_serial || '—', mono: Boolean(value.dog_serial), dogKey: true },
        { label: '登录口令', value: value.has_password ? '已设置' : '无' },
        { label: '第三方', value: oauthBindingSummary(value.oauth_bindings), tooltip: oauthBindingDetail(value.oauth_bindings), testId: 'end-user-detail-oauth' },
        { label: '所属企业', value: value.organization_id || '—' },
        { label: '等级', value: value.level > 0 ? `V${value.level}（积分 ${value.level_points}）` : '—' },
        { label: '创建时间', value: formatDateTime(value.created_at) },
        { label: '最近认证', value: value.last_seen_at ? formatDateTime(value.last_seen_at) : '从未认证' },
        { label: '人工冻结', value: value.hold ? `自 ${formatDateTime(value.hold.occurred_at)}` : '否' },
        ...ownerRows,
    ];
});
</script>

<template>
    <Dialog :open="Boolean(userId)" @update:open="onOpenChange">
        <DialogContent data-testid="end-user-detail-dialog" :show-close="false" :class="LICENSE_DETAIL_DIALOG_CLASS" @open-auto-focus="focusDetailDialog">
            <div data-testid="end-user-detail-header" class="flex min-w-0 shrink-0 items-center gap-3 px-4 pt-4 sm:px-6 sm:pt-5">
                <template v-if="profile">
                    <IdenticonAvatar :seed="profile.id" size="sm" :label="`${displayName}头像`" />
                    <div class="min-w-0 flex-1">
                        <div class="flex min-w-0 items-center gap-2">
                            <DialogTitle data-testid="end-user-detail-name" class="truncate text-base font-bold tracking-normal text-foreground">{{ displayName }}</DialogTitle>
                            <Badge variant="outline" class="h-5 shrink-0 border-border/70 text-[10px] text-muted-foreground">{{ END_USER_MODE_LABELS[profile.mode] }}</Badge>
                        </div>
                        <DialogDescription as="div" class="mt-1">
                            <EndUserStatusBadges :user="profile" />
                        </DialogDescription>
                    </div>
                    <EndUserActionMenu :user="profile" :show-detail="false" :portal="portal" trigger-class="h-8 w-8" @action="runAction" />
                </template>
                <template v-else>
                    <DialogTitle class="sr-only">用户详情</DialogTitle>
                    <DialogDescription class="sr-only">用户档案详情</DialogDescription>
                    <!-- As tall as the name block, so the close button does not move when the profile arrives. -->
                    <div class="h-12 flex-1" />
                </template>
                <TooltipButton data-testid="end-user-detail-close" label="关闭" variant="ghost" size="icon" class="h-8 w-8 shrink-0 text-muted-foreground hover:text-foreground" @click="emit('close')">
                    <X class="w-4 h-4" />
                </TooltipButton>
            </div>

            <div v-if="!profile" class="px-4 pb-4 sm:px-6 sm:pb-6">
                <ListEmptyState v-if="notFound" :icon="UserX" message="用户不存在或已注销" compact>
                    <Button data-testid="end-user-detail-not-found-close" variant="outline" size="sm" @click="emit('close')">关闭</Button>
                </ListEmptyState>
                <ListErrorState v-else-if="loadError" title="用户档案暂时不可用" :message="loadError" @retry="loadShown" />
                <ListLoadingState v-else />
            </div>

            <Tabs v-else :model-value="activeTab" class="flex min-h-0 flex-1 flex-col" @update:model-value="switchTab(String($event))">
                <div data-testid="end-user-detail-tabs-scroll" class="shrink-0 overflow-x-auto overflow-y-hidden px-4 pb-1 pt-3 [scrollbar-width:none] sm:px-6 [&::-webkit-scrollbar]:hidden">
                    <TabsList data-testid="end-user-detail-tabs" class="inline-flex h-10 w-max min-w-full border p-[3px] xl:min-w-0">
                        <TabsTrigger
                            v-for="item in tabs"
                            :key="item.value"
                            :value="item.value"
                            :data-testid="`end-user-detail-tab-${item.value}`"
                            :class="[pageTabsTriggerClass, 'flex-1']"
                        >
                            <!-- Five tabs only fit a phone without their icons. -->
                            <component :is="item.icon" class="hidden w-4 h-4 mr-1 sm:mr-2 sm:inline" />
                            {{ item.label }}
                        </TabsTrigger>
                    </TabsList>
                </div>

                <div
                    :ref="scrollbarAlignment.setScrollContainer"
                    data-testid="end-user-detail-body"
                    class="min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-4 pb-4 pt-2 sm:px-6 sm:pb-6"
                >
                    <div :ref="scrollbarAlignment.setContentContainer" data-testid="end-user-detail-content">
                        <TabsContent value="profile" class="mt-0">
                            <Card data-testid="end-user-detail-profile" class="shadow-none border-border/60">
                                <CardContent data-testid="end-user-detail-profile-grid" class="grid grid-cols-2 gap-x-6 gap-y-3 p-4 xl:grid-cols-3">
                                    <div v-for="row in profileRows" :key="row.label" :class="['min-w-0', row.fullRow ? 'col-span-2 xl:col-span-3' : row.wide && 'col-span-2 xl:col-span-1']">
                                        <p class="text-[10px] font-bold text-muted-foreground">{{ row.label }}</p>
                                        <HoverTooltip v-if="row.tooltip" :content="row.tooltip">
                                            <p :data-testid="row.testId" class="mt-0.5 w-fit max-w-full break-all text-sm text-foreground">{{ row.value }}</p>
                                        </HoverTooltip>
                                        <p v-else :data-testid="row.testId" :class="['mt-0.5 break-all text-sm text-foreground', row.mono && 'font-mono text-xs']">{{ row.value }}</p>
                                        <div v-if="row.dogKey && dogKey" class="mt-0.5 flex min-w-0 items-center gap-1 text-[10px] text-muted-foreground">
                                            <span data-testid="end-user-detail-dog-key" class="truncate font-mono">{{ dogKey.text }}</span>
                                            <TooltipButton
                                                data-testid="end-user-detail-dog-key-copy"
                                                label="复制公钥"
                                                variant="ghost"
                                                size="icon"
                                                class="h-5 w-5 shrink-0 text-muted-foreground hover:text-foreground"
                                                @click="copyDogKey"
                                            >
                                                <Copy class="h-3 w-3" />
                                            </TooltipButton>
                                        </div>
                                    </div>
                                </CardContent>
                            </Card>
                        </TabsContent>

                        <TabsContent value="rights" class="mt-0 space-y-4">
                            <Card data-testid="end-user-detail-rights" class="shadow-none border-border/60">
                                <CardContent data-testid="end-user-detail-rights-grid" class="grid grid-cols-2 gap-x-6 gap-y-3 p-4 xl:grid-cols-3">
                                    <div v-for="row in rightsRows" :key="row.label" class="min-w-0">
                                        <p class="text-[10px] font-bold text-muted-foreground">{{ row.label }}</p>
                                        <p class="mt-0.5 text-sm text-foreground">{{ row.value }}</p>
                                    </div>
                                </CardContent>
                            </Card>

                            <section data-testid="end-user-level" class="space-y-2">
                                <h3 class="flex items-center gap-1.5 text-xs font-bold text-foreground">
                                    <Award class="h-3.5 w-3.5 text-primary" />
                                    等级与积分
                                </h3>
                                <ListErrorState v-if="levelError" title="等级与积分暂时不可用" :message="levelError" @retry="loadLevel" />
                                <ListLoadingState v-else-if="!level" />
                                <Card v-else-if="!level.enabled" class="shadow-none border-border/60">
                                    <CardContent data-testid="end-user-level-off" class="p-4 text-center text-sm text-muted-foreground">
                                        {{ profile?.organization_id ? '企业身份不参与等级' : '这条线没开用户等级' }}
                                    </CardContent>
                                </Card>
                                <template v-else>
                                    <Card data-testid="end-user-level-summary" class="shadow-none border-border/60">
                                        <CardContent data-testid="end-user-level-grid" class="grid grid-cols-2 gap-x-6 gap-y-3 p-4 xl:grid-cols-3">
                                            <div v-for="row in levelRows" :key="row.label" :class="['min-w-0', row.wide && 'col-span-2']">
                                                <p class="text-[10px] font-bold text-muted-foreground">{{ row.label }}</p>
                                                <p class="mt-0.5 text-sm text-foreground">{{ row.value }}</p>
                                            </div>
                                        </CardContent>
                                    </Card>
                                    <p class="pt-1 text-[10px] font-bold text-muted-foreground">最近 30 次积分变化</p>
                                    <Card data-testid="end-user-level-ledger" class="shadow-none border-border/60">
                                        <CardContent class="p-0">
                                            <p v-if="level.ledger.length === 0" data-testid="end-user-level-empty" class="p-4 text-center text-sm text-muted-foreground">还没有积分记录</p>
                                            <template v-else>
                                                <div data-testid="end-user-level-head" class="grid grid-cols-5 gap-2 border-b px-4 py-2 text-[10px] font-bold text-muted-foreground">
                                                    <span>日期</span>
                                                    <span class="text-right">加分</span>
                                                    <span class="text-right">扣分</span>
                                                    <span class="text-right">积分</span>
                                                    <span class="text-right">等级</span>
                                                </div>
                                                <div class="divide-y">
                                                    <div v-for="day in level.ledger" :key="day.day" data-testid="end-user-level-day" class="grid grid-cols-5 gap-2 px-4 py-2 text-sm tabular-nums text-foreground">
                                                        <span>{{ monthDay(day.day) }}</span>
                                                        <span :class="['text-right', day.earned === 0 && 'text-muted-foreground']">{{ signed(day.earned, '+') }}</span>
                                                        <span :class="['text-right', day.deducted === 0 && 'text-muted-foreground']">{{ signed(day.deducted, '-') }}</span>
                                                        <span class="text-right">{{ day.balance }}</span>
                                                        <span class="text-right">V{{ day.level }}</span>
                                                    </div>
                                                </div>
                                            </template>
                                        </CardContent>
                                    </Card>
                                </template>
                            </section>
                        </TabsContent>

                        <TabsContent value="redemptions" class="mt-0 space-y-3">
                            <ListErrorState v-if="tabError" title="兑换记录暂时不可用" :message="tabError" @retry="loadTab('redemptions', true)" />
                            <ListLoadingState v-else-if="!redemptions" />
                            <ListEmptyState v-else-if="redemptions.length === 0" :icon="Ticket" message="还没有兑换过卡" compact />
                            <Card v-else class="shadow-none border-border/60">
                                <CardContent class="divide-y p-0">
                                    <div
                                        v-for="item in redemptions"
                                        :key="item.id"
                                        data-testid="end-user-redemption"
                                        role="button"
                                        tabindex="0"
                                        class="flex cursor-pointer flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-sm transition-colors hover:bg-muted/30 focus-visible:bg-muted/40 focus-visible:outline-none"
                                        @click="openBatch(item)"
                                        @keydown.enter="openBatch(item)"
                                    >
                                        <div class="min-w-0">
                                            <p data-testid="end-user-redemption-grant" class="truncate text-foreground">{{ cardBatchGrantText(item) }}</p>
                                            <p class="truncate text-xs text-muted-foreground">{{ SOURCE_LABELS[item.source] || item.source || '订单' }} · {{ item.order_no || '—' }}</p>
                                        </div>
                                        <div class="flex shrink-0 items-center gap-2">
                                            <Badge variant="outline" :class="['h-5 text-[10px]', item.kind === 'trial' ? 'border-primary/30 text-primary' : 'border-border/70 text-muted-foreground']">{{ item.kind === 'trial' ? '试用卡' : '付费卡' }}</Badge>
                                            <span class="text-xs text-muted-foreground">{{ item.redeemed_at ? formatDateTime(item.redeemed_at) : '—' }}</span>
                                        </div>
                                    </div>
                                </CardContent>
                            </Card>
                        </TabsContent>

                        <TabsContent value="enforcements" class="mt-0 space-y-3">
                            <HoverTooltip v-if="!tabError && enforcements && trustScore" :content="scoreDetail(trustScore)">
                                <p data-testid="end-user-trust-score" class="w-fit text-xs text-muted-foreground">
                                    信誉分 <span class="font-bold text-foreground">{{ trustScore.score }}</span><template v-if="trustScore.tag"> · {{ ENFORCEMENT_TAG_LABELS[trustScore.tag] || trustScore.tag }}</template>
                                </p>
                            </HoverTooltip>
                            <ListErrorState v-if="tabError" title="处置记录暂时不可用" :message="tabError" @retry="loadTab('enforcements', true)" />
                            <ListLoadingState v-else-if="!enforcements" />
                            <ListEmptyState v-else-if="enforcements.length === 0" :icon="ShieldAlert" message="没有处置记录" compact />
                            <Card v-else class="shadow-none border-border/60">
                                <CardContent class="divide-y p-0">
                                    <div v-for="record in enforcements" :key="record.record_id" data-testid="end-user-enforcement" class="flex items-center justify-between gap-2 px-4 py-2.5 text-sm">
                                        <div class="min-w-0 flex-1">
                                            <p class="truncate text-foreground">{{ ENFORCEMENT_ACTION_LABELS[record.action] || record.action }}</p>
                                            <p class="truncate text-xs text-muted-foreground">
                                                <span data-testid="end-user-enforcement-meta-short" class="sm:hidden">{{ enforcementMeta(record, true) }}</span>
                                                <span data-testid="end-user-enforcement-meta" class="hidden sm:inline">{{ enforcementMeta(record) }}</span>
                                            </p>
                                        </div>
                                        <!-- The status badge stays last, so badges line up whichever rows can be released. -->
                                        <div class="flex shrink-0 items-center gap-2 text-xs text-muted-foreground">
                                            <span v-if="record.released_at" class="hidden sm:inline">解除于 {{ formatDateTime(record.released_at) }}</span>
                                            <Button
                                                v-if="portal.hold && enforcementReleasable(record)"
                                                data-testid="end-user-enforcement-release"
                                                variant="outline"
                                                size="sm"
                                                class="h-8 px-2.5 text-xs sm:h-7"
                                                @click="releaseTarget = record"
                                            >
                                                解除…
                                            </Button>
                                            <Badge data-testid="end-user-enforcement-status" variant="outline" :class="['h-5 text-[10px]', record.status === 'active' ? 'border-destructive/30 text-destructive' : 'border-border/70 text-muted-foreground']">
                                                {{ ENFORCEMENT_STATUS_LABELS[record.status] || record.status }}
                                            </Badge>
                                        </div>
                                    </div>
                                </CardContent>
                            </Card>
                        </TabsContent>

                        <TabsContent value="devices" class="mt-0 space-y-3">
                            <ListErrorState v-if="tabError" title="绑定设备暂时不可用" :message="tabError" @retry="loadTab('devices', true)" />
                            <ListLoadingState v-else-if="!devices" />
                            <template v-else>
                                <p data-testid="end-user-device-summary" class="truncate text-xs text-muted-foreground">
                                    <span data-testid="end-user-device-summary-short" class="sm:hidden">{{ deviceSummary(devices.summary, true) }}</span>
                                    <span data-testid="end-user-device-summary-full" class="hidden sm:inline">{{ deviceSummary(devices.summary) }}</span>
                                </p>
                                <ListEmptyState v-if="devices.items.length === 0" :icon="MonitorSmartphone" message="还没有绑定设备" compact />
                                <Card v-else class="shadow-none border-border/60">
                                    <CardContent class="divide-y p-0">
                                        <div v-for="(device, index) in devices.items" :key="device.chain_id" data-testid="end-user-device" class="flex items-center justify-between gap-2 px-4 py-2.5 text-sm">
                                            <div class="min-w-0 flex-1">
                                                <div class="flex min-w-0 items-center gap-2">
                                                    <p class="truncate text-foreground">{{ sessionDeviceLabel(device) }}</p>
                                                    <!-- A switch into a full quota takes this device's slot first. -->
                                                    <Badge
                                                        v-if="index === 0 && devices.summary.quota !== null"
                                                        data-testid="end-user-device-earliest"
                                                        variant="outline"
                                                        class="h-5 shrink-0 border-border/70 text-[10px] text-muted-foreground"
                                                    >
                                                        最早绑定
                                                    </Badge>
                                                </div>
                                                <p class="truncate text-xs text-muted-foreground">
                                                    <span data-testid="end-user-device-meta-short" class="sm:hidden">{{ deviceMeta(device, true) }}</span>
                                                    <span data-testid="end-user-device-meta" class="hidden sm:inline">{{ deviceMeta(device) }}</span>
                                                </p>
                                            </div>
                                            <div class="flex shrink-0 items-center gap-2">
                                                <HoverTooltip :content="deviceStatusHint(device)">
                                                    <Badge data-testid="end-user-device-status" :class="['h-5 border-transparent text-[10px] shadow-none', END_USER_DEVICE_STATUS_CLASSES[device.status]]">
                                                        {{ END_USER_DEVICE_STATUS_LABELS[device.status] }}
                                                    </Badge>
                                                </HoverTooltip>
                                                <TooltipButton
                                                    data-testid="end-user-device-unbind"
                                                    label="解绑这台设备…"
                                                    variant="ghost"
                                                    size="icon"
                                                    class="h-8 w-8 text-muted-foreground hover:text-destructive"
                                                    @click="unbindTarget = device"
                                                >
                                                    <Unlink class="w-4 h-4" />
                                                </TooltipButton>
                                            </div>
                                        </div>
                                    </CardContent>
                                </Card>
                            </template>
                        </TabsContent>
                    </div>
                </div>
            </Tabs>
        </DialogContent>
    </Dialog>

    <!-- The confirm dialogs open after the detail dialog, so they stack on top of it. -->
    <EndUserActions ref="actions" :api-base="portal.apiBase" :portal="portal" @changed="onChanged" @erased="emit('erased', $event)" />

    <EndUserDeviceUnbindDialog
        v-if="unbindTarget"
        :api-base="portal.apiBase"
        :user-id="shownId"
        :chain-id="unbindTarget.chain_id"
        :description="`${sessionDeviceLabel(unbindTarget)} · ${displayName}`"
        @close="unbindTarget = null"
        @unbound="onUnbound"
    />

    <EndUserEnforcementReleaseDialog
        v-if="releaseTarget"
        :api-base="portal.apiBase"
        :user-id="shownId"
        :record-id="releaseTarget.record_id"
        :description="`${ENFORCEMENT_ACTION_LABELS[releaseTarget.action] || releaseTarget.action} · ${displayName}`"
        @close="releaseTarget = null"
        @released="onReleased"
    />
</template>
