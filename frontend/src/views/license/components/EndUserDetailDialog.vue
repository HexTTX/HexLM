<script setup lang="ts">
// EndUserDetailDialog: one identity's profile over the user list, in the tabs the portal shows; the list keeps the identity and tab in its URL.
import { computed, ref, watch, type Component } from 'vue';
import { useRouter } from 'vue-router';
import { CalendarClock, IdCard, LogOut, MonitorSmartphone, ShieldAlert, Ticket, UserX, X } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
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
    END_USER_MODE_LABELS,
    ENFORCEMENT_ACTION_LABELS,
    ENFORCEMENT_STATUS_LABELS,
    ENFORCEMENT_TAG_LABELS,
    TIME_TIER_LABELS,
    endUserDisplayName,
    type EndUserEnforcement,
    type EndUserProfile,
    type EndUserRedemption,
    type EndUserSession,
} from '@/types/endUser';
import { cardBatchGrantText } from '@/types/cardBatch';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import EndUserActionMenu from './EndUserActionMenu.vue';
import EndUserActions, { type EndUserAction } from './EndUserActions.vue';
import EndUserStatusBadges from './EndUserStatusBadges.vue';
import { LICENSE_DETAIL_DIALOG_CLASS, focusDetailDialog } from './detailDialogClass';
import { OWNER_END_USER_PORTAL, type EndUserDetailTab as DetailTab, type EndUserPortal } from './endUserPortal';

const ALL_TABS: ReadonlyArray<{ value: DetailTab; label: string; icon: Component }> = [
    { value: 'profile', label: '基本信息', icon: IdCard },
    { value: 'rights', label: '权益明细', icon: CalendarClock },
    { value: 'redemptions', label: '兑换记录', icon: Ticket },
    { value: 'enforcements', label: '处置记录', icon: ShieldAlert },
    { value: 'sessions', label: '在线会话', icon: MonitorSmartphone },
];

const SOURCE_LABELS: Record<string, string> = {
    shop: '商城订单',
    wholesale: '游商批发',
    trial_issue: '发放试用卡',
    admin: '后台订单',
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
const sessions = ref<EndUserSession[] | null>(null);
const tabError = ref('');
const kickTarget = ref<EndUserSession | null>(null);
const kicking = ref(false);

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

async function loadTab(tab: DetailTab, force = false) {
    const id = shownId.value;
    const path = userPath(id);
    tabError.value = '';
    try {
        if (tab === 'redemptions' && (force || !redemptions.value)) {
            const items = (await api.get(`${path}/redemptions`)).data.items || [];
            if (id === shownId.value) redemptions.value = items;
        } else if (tab === 'enforcements' && (force || !enforcements.value)) {
            const items = (await api.get(`${path}/enforcements`)).data.items || [];
            if (id === shownId.value) enforcements.value = items;
        } else if (tab === 'sessions' && (force || !sessions.value)) {
            const items = (await api.get(`${path}/sessions`)).data.items || [];
            if (id === shownId.value) sessions.value = items;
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
    redemptions.value = enforcements.value = sessions.value = null;
    tabError.value = '';
    void loadShown();
}

watch([() => props.userId, activeTab], ([id, tab], previous) => {
    if (!id) {
        // Closing by browser back also closes the confirms opened from the dialog.
        if (!kicking.value) kickTarget.value = null;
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

async function confirmKick() {
    const target = kickTarget.value;
    if (!target || kicking.value) return;
    kicking.value = true;
    try {
        await api.post(`/sessions/${encodeURIComponent(target.id)}/kick`);
        toast.success('已踢下线');
        kickTarget.value = null;
        void loadTab('sessions', true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '踢下线失败'));
    } finally {
        kicking.value = false;
    }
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

// Where the identity's rights came from: a free grant, a purchase, or nothing yet.
function rightsSource(profile: EndUserProfile): string {
    const entitlement = profile.entitlement;
    if (entitlement.trial_grant) return '试用';
    if (entitlement.permanent || entitlement.expires_at || entitlement.coin_balance > 0) return '付费';
    return '未开通';
}

// The session's second line skips parts the server left empty, so no separator stands alone. Phones
// get the heartbeat as a relative time so the line fits instead of being cut off.
function sessionMeta(session: EndUserSession, short = false): string {
    const heartbeat = short
        ? `心跳 ${formatDateTime(session.last_heartbeat_at, 'relative')}`
        : `最近心跳 ${formatDateTime(session.last_heartbeat_at)}`;
    return [session.ip, session.location, heartbeat].filter(Boolean).join(' · ');
}

// A redemption leads to its batch's dialog on the portal's card list; this dialog's state stays in
// the user list URL, so going back reopens it on this tab.
function openBatch(redemption: EndUserRedemption) {
    if (redemption.purchase_id) void router.push({ path: props.portal.cardsPath, query: { batch: redemption.purchase_id } });
}

const profileRows = computed(() => {
    const value = profile.value;
    if (!value) return [];
    return [
        { label: '身份 ID', value: value.id, mono: true, wide: true },
        { label: '登录方式', value: END_USER_MODE_LABELS[value.mode] },
        { label: '用户名', value: value.user_name || '—' },
        { label: '邮箱', value: value.email_masked || '—' },
        { label: '手机', value: value.phone_masked || '—' },
        { label: '硬件狗', value: value.dog_id || '—', mono: Boolean(value.dog_id) },
        { label: '登录口令', value: value.has_password ? '已设置' : '无' },
        { label: '所属企业', value: value.organization_id || '—' },
        { label: '等级', value: `${value.level}（积分 ${value.level_points}）` },
        { label: '创建时间', value: formatDateTime(value.created_at) },
        { label: '最近认证', value: value.last_seen_at ? formatDateTime(value.last_seen_at) : '从未认证' },
        { label: '人工冻结', value: value.hold ? `自 ${formatDateTime(value.hold.occurred_at)}` : '否' },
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
                                    <div v-for="row in profileRows" :key="row.label" :class="['min-w-0', row.wide && 'col-span-2 xl:col-span-1']">
                                        <p class="text-[10px] font-bold text-muted-foreground">{{ row.label }}</p>
                                        <p :class="['mt-0.5 break-all text-sm text-foreground', row.mono && 'font-mono text-xs']">{{ row.value }}</p>
                                    </div>
                                </CardContent>
                            </Card>
                        </TabsContent>

                        <TabsContent value="rights" class="mt-0">
                            <Card data-testid="end-user-detail-rights" class="shadow-none border-border/60">
                                <CardContent data-testid="end-user-detail-rights-grid" class="grid grid-cols-2 gap-x-6 gap-y-3 p-4 xl:grid-cols-3">
                                    <div v-for="row in rightsRows" :key="row.label" class="min-w-0">
                                        <p class="text-[10px] font-bold text-muted-foreground">{{ row.label }}</p>
                                        <p class="mt-0.5 text-sm text-foreground">{{ row.value }}</p>
                                    </div>
                                </CardContent>
                            </Card>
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
                            <ListErrorState v-if="tabError" title="处置记录暂时不可用" :message="tabError" @retry="loadTab('enforcements', true)" />
                            <ListLoadingState v-else-if="!enforcements" />
                            <ListEmptyState v-else-if="enforcements.length === 0" :icon="ShieldAlert" message="没有处置记录" compact />
                            <Card v-else class="shadow-none border-border/60">
                                <CardContent class="divide-y p-0">
                                    <div v-for="record in enforcements" :key="record.record_id" data-testid="end-user-enforcement" class="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-sm">
                                        <div class="min-w-0">
                                            <p class="text-foreground">{{ ENFORCEMENT_ACTION_LABELS[record.action] || record.action }}</p>
                                            <p class="text-xs text-muted-foreground">{{ ENFORCEMENT_TAG_LABELS[record.triggered_by_tag] || record.triggered_by_tag }} · {{ formatDateTime(record.occurred_at) }}</p>
                                        </div>
                                        <div class="flex shrink-0 items-center gap-2 text-xs text-muted-foreground">
                                            <Badge variant="outline" :class="['h-5 text-[10px]', record.status === 'active' ? 'border-destructive/30 text-destructive' : 'border-border/70 text-muted-foreground']">
                                                {{ ENFORCEMENT_STATUS_LABELS[record.status] || record.status }}
                                            </Badge>
                                            <span v-if="record.released_at">解除于 {{ formatDateTime(record.released_at) }}</span>
                                        </div>
                                    </div>
                                </CardContent>
                            </Card>
                        </TabsContent>

                        <TabsContent value="sessions" class="mt-0 space-y-3">
                            <ListErrorState v-if="tabError" title="在线会话暂时不可用" :message="tabError" @retry="loadTab('sessions', true)" />
                            <ListLoadingState v-else-if="!sessions" />
                            <ListEmptyState v-else-if="sessions.length === 0" :icon="MonitorSmartphone" message="没有终端会话" compact />
                            <Card v-else class="shadow-none border-border/60">
                                <CardContent class="divide-y p-0">
                                    <div v-for="session in sessions" :key="session.id" data-testid="end-user-session" class="flex items-center justify-between gap-2 px-4 py-2.5 text-sm">
                                        <div class="min-w-0 flex-1">
                                            <p class="truncate text-foreground">{{ session.device_info || session.device_id || '未知设备' }}</p>
                                            <p class="truncate text-xs text-muted-foreground">
                                                <span data-testid="end-user-session-meta-short" class="sm:hidden">{{ sessionMeta(session, true) }}</span>
                                                <span data-testid="end-user-session-meta" class="hidden sm:inline">{{ sessionMeta(session) }}</span>
                                            </p>
                                        </div>
                                        <div class="flex shrink-0 items-center gap-2">
                                            <Badge data-testid="end-user-session-status" :class="['h-5 border-transparent text-[10px] shadow-none', session.status === 'online' ? 'bg-success/10 text-success' : 'bg-muted text-muted-foreground']">
                                                {{ session.status === 'online' ? '在线' : '离线' }}
                                            </Badge>
                                            <TooltipButton
                                                v-if="session.status === 'online'"
                                                data-testid="end-user-session-kick"
                                                label="踢下线"
                                                variant="ghost"
                                                size="icon"
                                                class="h-8 w-8 text-muted-foreground hover:text-destructive"
                                                @click="kickTarget = session"
                                            >
                                                <LogOut class="w-4 h-4" />
                                            </TooltipButton>
                                            <span v-else class="h-8 w-8" aria-hidden="true" />
                                        </div>
                                    </div>
                                </CardContent>
                            </Card>
                        </TabsContent>
                    </div>
                </div>
            </Tabs>
        </DialogContent>
    </Dialog>

    <!-- The confirm dialogs open after the detail dialog, so they stack on top of it. -->
    <EndUserActions ref="actions" :api-base="portal.apiBase" @changed="onChanged" @erased="emit('erased', $event)" />

    <ActionConfirmDialog
        v-if="kickTarget"
        :open="true"
        title="踢下线"
        :description="kickTarget.device_info || kickTarget.device_id || '未知设备'"
        notice="这台设备的会话立即结束，用户需要重新登录。"
        confirm-text="踢下线"
        confirm-variant="destructive"
        :icon="LogOut"
        icon-class="text-destructive"
        :is-processing="kicking"
        data-test-id="end-user-kick"
        @update:open="open => { if (!open && !kicking) kickTarget = null; }"
        @confirm="confirmKick"
    />
</template>
