<script setup lang="ts">
// StoreLinks: the store links of one line, the owner's first and then each enabled agent's.
// Orders that come in through an agent's link are his. The owner opens, replaces and takes back
// the agents' links; the owner's own link opens with the line and is only replaced. A replaced or
// taken-back address keeps working and moves to the current link.
import { computed, ref, watch } from 'vue';
import { AlertTriangle, Ban, Lightbulb, RefreshCw, Store } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import {
    isOwnerLink, storeLinkAddress, storeLinkName, storeLinkRows,
    type StoreLinkAgent, type StoreLinkList, type StoreLinkView,
} from '@/types/storeLink';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import StoreLinkQrDialog from './components/StoreLinkQrDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import StoreLinkRowItem from './components/StoreLinkRowItem.vue';
import { STORE_LINK_COLUMNS, STORE_LINK_HEADINGS } from './components/agentListGrids';

const HELP_PAGES = [
    '【专属链接】\n• 每个游商一条自己的商城链接，客户从他的链接进来下单，单记在他名下\n• 你自己也有一条，建线时就开好了，只能换、不能收回\n• 要关店，到软件线的扩展功能关掉在线商城；关着时链接照常能管',
    '【换与收回】\n• 换链接：旧链接仍能打开，会自动跳到新链接；已带来的客户与佣金不受影响\n• 收回：从他的链接进来的单不再记给他，旧链接跳到你的链接；已带来的客户与佣金照算\n• 停用或删除游商时，他的链接自动收回；收回后还能再给他开一条新的',
];

const CONFLICT_MESSAGE = '这条链接刚被改过';

const toast = useToast();
const appStore = useAppStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions } = useTeleportTargetAvailability();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

const list = ref<StoreLinkList | null>(null);
const loading = ref(false);
const loadingVisible = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const helpIndex = ref<number | null>(null);
// The row whose action is in flight, by its row key.
const busyKey = ref('');
const qrLink = ref<StoreLinkView | null>(null);
const rotating = ref<StoreLinkView | null>(null);
const retiring = ref<StoreLinkView | null>(null);
const confirming = ref(false);

let loadingTimer: ReturnType<typeof setTimeout> | null = null;

function setLoadingState(active: boolean) {
    loading.value = active;
    if (loadingTimer) {
        clearSafeTimeout(loadingTimer);
        loadingTimer = null;
    }
    if (!active) {
        loadingVisible.value = false;
        return;
    }
    if (list.value) return;
    loadingTimer = setSafeTimeout(() => {
        if (loading.value && !list.value) loadingVisible.value = true;
    }, 150);
}

const rows = computed(() => (list.value ? storeLinkRows(list.value) : []));
const linkCount = computed(() => list.value?.items.length ?? 0);
const noAgents = computed(() => list.value !== null && list.value.items.every(isOwnerLink) && list.value.unlinked_agents.length === 0);

async function loadLinks(refresh = false) {
    const request = latestAppRequest.start();
    if (!request.appId) {
        list.value = null;
        loadError.value = '';
        setLoadingState(false);
        isRefreshing.value = false;
        return false;
    }
    if (refresh && list.value) {
        isRefreshing.value = true;
    } else {
        setLoadingState(true);
    }
    loadError.value = '';
    try {
        const response = await api.get<StoreLinkList>(`/lines/${encodeURIComponent(request.appId)}/store-links`);
        if (!request.isCurrent()) return false;
        list.value = {
            items: response.data.items ?? [],
            unlinked_agents: response.data.unlinked_agents ?? [],
            store_enabled: response.data.store_enabled !== false,
        };
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        loadError.value = getErrorMessage(err, '专属链接暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request.isCurrent()) {
            setLoadingState(false);
            isRefreshing.value = false;
        }
    }
}

async function refreshLinks() {
    if (await loadLinks(true)) toast.success('专属链接已刷新');
}

watch(() => appStore.currentAppId, () => {
    qrLink.value = null;
    rotating.value = null;
    retiring.value = null;
    void loadLinks();
}, { immediate: true });

function linksPath(suffix = '') {
    return `/lines/${encodeURIComponent(appStore.currentAppId || '')}/store-links${suffix}`;
}

// Another tab or person changed the link meanwhile: say so and show what is there now.
function handleActionError(err: unknown, fallback: string) {
    if (getErrorStatus(err) === 409) {
        toast.warning(CONFLICT_MESSAGE);
        void loadLinks(true);
        return;
    }
    toast.error(getErrorMessage(err, fallback));
}

async function copyLink(link: StoreLinkView) {
    try {
        await navigator.clipboard.writeText(storeLinkAddress(link.url));
        toast.success('已复制链接');
    } catch {
        toast.error('复制失败，请手动选择链接');
    }
}

async function openLink(agent: StoreLinkAgent) {
    busyKey.value = `agent:${agent.agent_id}`;
    try {
        await api.post(linksPath(), { agent_id: agent.agent_id });
        toast.success(`已给${agent.name}开了链接`);
        void loadLinks(true);
    } catch (err: unknown) {
        handleActionError(err, '开链接失败，请稍后重试');
    } finally {
        busyKey.value = '';
    }
}

async function confirmRotate() {
    const target = rotating.value;
    if (!target) return;
    confirming.value = true;
    busyKey.value = target.store_id;
    try {
        await api.post(linksPath(`/${encodeURIComponent(target.store_id)}/rotate`));
        toast.success('已换成新链接');
        rotating.value = null;
        void loadLinks(true);
    } catch (err: unknown) {
        rotating.value = null;
        handleActionError(err, '换链接失败，请稍后重试');
    } finally {
        confirming.value = false;
        busyKey.value = '';
    }
}

async function confirmRetire() {
    const target = retiring.value;
    if (!target) return;
    confirming.value = true;
    busyKey.value = target.store_id;
    try {
        await api.post(linksPath(`/${encodeURIComponent(target.store_id)}/retire`));
        toast.success(`已收回${target.agent_name}的链接`);
        retiring.value = null;
        void loadLinks(true);
    } catch (err: unknown) {
        retiring.value = null;
        handleActionError(err, '收回失败，请稍后重试');
    } finally {
        confirming.value = false;
        busyKey.value = '';
    }
}

function whose(link: StoreLinkView | null) {
    if (!link) return '';
    return isOwnerLink(link) ? '你自己' : `「${storeLinkName(link)}」`;
}
</script>

<template>
    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="专属链接说明">
            <Button data-testid="store-links-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="专属链接说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="store-links-header-refresh" label="刷新专属链接" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshLinks">
        <Button
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="isRefreshing || loading || !appStore.currentAppId"
            @click="refreshLinks"
        >
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="store-links-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold font-mono tabular-nums text-foreground">{{ linkCount }}</span> 条在用链接
        </span>
    </Teleport>

    <div data-testid="store-links-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="store-links-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="store-links-content" class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!appStore.currentAppId" data-testid="store-links-empty-lines" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                <template v-else>
                    <ListLoadingState v-if="loadingVisible && !list" />
                    <ListErrorState v-else-if="!list && loadError" title="专属链接暂时不可用" :message="loadError" @retry="loadLinks()" />
                    <div v-else-if="list" class="space-y-3 md:space-y-4">
                        <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的专属链接" :message="loadError" @retry="refreshLinks" />
                        <p v-if="!list.store_enabled" data-testid="store-links-store-off" class="flex items-center gap-2 rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning">
                            <Store class="h-3.5 w-3.5 shrink-0" />
                            <span class="hidden sm:inline">这条线的商城没开，买家打开链接看不到商品</span>
                            <span class="sm:hidden">商城没开，买家看不到商品</span>
                        </p>
                        <Card data-testid="store-links-card" class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-0">
                                <ListColumnHeader data-test-id="store-links-header" :columns="STORE_LINK_COLUMNS" :headings="STORE_LINK_HEADINGS" />
                                <div data-testid="store-links-list" class="divide-y">
                                    <StoreLinkRowItem
                                        v-for="row in rows"
                                        :key="row.key"
                                        :row="row"
                                        :busy="busyKey === row.key"
                                        @copy="copyLink"
                                        @qr="qrLink = $event"
                                        @rotate="rotating = $event"
                                        @retire="retiring = $event"
                                        @open="openLink"
                                    />
                                </div>
                            </CardContent>
                        </Card>
                        <p v-if="noAgents" data-testid="store-links-no-agents" class="text-center text-xs text-muted-foreground">
                            还没有游商，可到<RouterLink to="/agent/list" class="text-primary underline-offset-2 hover:underline">游商管理</RouterLink>开账号
                        </p>
                    </div>
                </template>
            </div>
        </div>
    </div>

    <StoreLinkQrDialog :link="qrLink" @update:open="open => { if (!open) qrLink = null; }" @copy="copyLink" />

    <ActionConfirmDialog
        :open="rotating !== null"
        data-test-id="store-link-rotate"
        :icon="RefreshCw"
        title="换链接"
        :description="`换掉${whose(rotating)}的链接`"
        notice="旧链接仍能打开，会自动跳到新链接；已带来的客户与佣金不受影响"
        notice-short="旧链接自动跳到新链接，客户与佣金不变"
        confirm-text="换链接"
        :is-processing="confirming"
        @update:open="open => { if (!open && !confirming) rotating = null; }"
        @confirm="confirmRotate"
    />

    <ActionConfirmDialog
        :open="retiring !== null"
        data-test-id="store-link-retire"
        :icon="Ban"
        icon-class="text-destructive"
        title="收回链接"
        :description="`收回${whose(retiring)}的链接`"
        notice="从他的链接进来的单不再记给他，旧链接跳到你的链接；已带来的客户与佣金照算"
        notice-short="新单不再记给他，旧链接跳到你的；已有佣金照算"
        confirm-text="收回"
        confirm-variant="destructive"
        :is-processing="confirming"
        @update:open="open => { if (!open && !confirming) retiring = null; }"
        @confirm="confirmRetire"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="专属链接说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
