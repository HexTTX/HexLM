<script setup lang="ts">
// CloudPush: the line's in-client messages. The owner's sends are listed with what they reached,
// and the texts of the scenes the server sends on its own are edited on the second tab.
import { computed, ref, watch } from 'vue';
import { useMediaQuery } from '@vueuse/core';
import { AlertTriangle, ChevronLeft, ChevronRight, FileText, History, Lightbulb, MessageSquarePlus, MessagesSquare, RefreshCw } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useQueryDialog } from '@/composables/useQueryDialog';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import { compactTabsListClass, compactTabsTriggerClass } from '@/layout/pageActions';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import type { PushSend } from '@/types/push';
import { getErrorMessage } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import PushSendDetailDialog from './components/PushSendDetailDialog.vue';
import PushSendDialog from './components/PushSendDialog.vue';
import PushSendRowItem from './components/PushSendRowItem.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import { PUSH_SEND_COLUMNS, PUSH_SEND_HEADINGS } from './components/cloudListGrids';
import SceneTextPanel from './components/SceneTextPanel.vue';

const PAGE_SIZE = 20;

const HELP_PAGES = [
    '【发消息】\n• 消息挂在用户名下，随他下一次操作顺路带过去；客户端闲着时看到心跳里的提示就来取\n• 一次只带一条，本人看过才算送到；没看的一直带着\n• 可以发给一个人，也可以按权益状态与登录方式群发；群发只发给发送那一刻匹配到的人\n• 类别选"通知"不受本人关营销与每天 1 条营销的限制，选"营销"受',
    '【发送记录】\n• 每次发送一行：目标人数、已挂、已看、跳过\n• 跳过的原因：本人关了营销、24 小时内已收过营销、挂满 20 条、人工冻结\n• 还没人看的可以撤回，看过的收不回；手动发的消息挂 30 天没人看就不再带',
    '【场景文案】\n• 到期前提醒、冻结将满由服务端在该发的时候自己写，话由你来写；不写不开就不发\n• 正文可以用占位符，发出去时换成实际的时间和天数\n• 这两种都算营销，本人关了营销收不到；续费改了到期时间或提前解冻，挂着的提醒会自己撤回',
];

const toast = useToast();
const appStore = useAppStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppHeaderTabs, hasAppFilterActions } = useTeleportTargetAvailability();
const isDesktopHeader = useMediaQuery('(min-width: 768px)');
const useHeaderTabs = computed(() => hasAppHeaderTabs.value && isDesktopHeader.value);
const headerTabTriggerClass = 'justify-center shrink-0 text-xs px-2.5 h-full py-0 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all';

const tab = ref<'records' | 'scenes'>('records');
const sends = ref<PushSend[]>([]);
const total = ref(0);
const page = ref(1);
const loading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const sendOpen = ref(false);
const helpIndex = ref<number | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
// Read from the list, not currentApp: the list carries the switch and reading it has no side effects.
const cloudOff = computed(() => appStore.apps.find(app => app.app_id === appStore.currentAppId)?.cloud_enabled === false);
const canSend = computed(() => Boolean(appStore.currentAppId) && !cloudOff.value);

async function loadSends(refresh = false) {
    const request = latestAppRequest.start();
    if (!request.appId) {
        sends.value = [];
        total.value = 0;
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (refresh && sends.value.length > 0) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        sends.value = [];
        total.value = 0;
    }
    loadError.value = '';
    try {
        const response = await api.get('/cloud/pushes', { params: { app_id: request.appId, page: page.value, page_size: PAGE_SIZE } });
        if (!request.isCurrent()) return false;
        sends.value = response.data.items || [];
        total.value = response.data.total || 0;
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        loadError.value = getErrorMessage(err, '加载发送记录失败，请稍后重试');
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

async function refreshSends() {
    if (await loadSends(true)) toast.success('发送记录已刷新');
}

watch(() => appStore.currentAppId, () => {
    page.value = 1;
    void loadSends();
}, { immediate: true });

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void loadSends();
}

// The open send lives in the URL, so browser back closes it and a copied link opens it.
const detail = useQueryDialog(['send']);

function sent() {
    tab.value = 'records';
    page.value = 1;
    void loadSends(true);
}
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <Button
            data-testid="push-send-button"
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="!canSend"
            @click="sendOpen = true"
        >
            <MessageSquarePlus class="w-3.5 h-3.5 mr-1.5" /> 新建消息
        </Button>
    </Teleport>

    <Teleport v-if="hasAppFilterActions && appStore.currentAppId" to="#app-filter-actions" defer>
        <Button
            data-testid="push-mobile-send-button"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            aria-label="新建消息"
            :disabled="!canSend"
            @click="sendOpen = true"
        >
            <MessageSquarePlus class="w-3.5 h-3.5" />
        </Button>
    </Teleport>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <TooltipButton label="消息推送说明" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" @click="helpIndex = 0">
            <Lightbulb class="w-4 h-4" />
            <span class="sr-only">消息推送说明</span>
        </TooltipButton>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="push-header-refresh" label="刷新发送记录" :loading="isRefreshing" :disabled="!appStore.currentAppId || tab !== 'records'" @refresh="refreshSends">
        <Button
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="isRefreshing || !appStore.currentAppId || tab !== 'records'"
            @click="refreshSends"
        >
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="push-footer-count" class="text-xs text-muted-foreground">
            发送记录 <span class="font-semibold tabular-nums text-foreground">{{ total }}</span> 次
        </span>
    </Teleport>

    <Teleport v-if="useHeaderTabs" to="#app-header-tabs" defer>
        <span aria-hidden="true" class="mx-1 h-4 w-px shrink-0 bg-border/80" />
        <Tabs v-model="tab" class="min-w-0" :class="{ 'pointer-events-none opacity-50': !appStore.currentAppId }">
            <TabsList data-page-tabs-list data-testid="push-tabs" class="app-control-panel inline-flex h-8 w-auto min-w-max border p-[3px]">
                <TabsTrigger value="records" data-testid="push-tab-records" :class="headerTabTriggerClass">
                    <History class="mr-1.5 h-3.5 w-3.5" />发送记录
                </TabsTrigger>
                <TabsTrigger value="scenes" data-testid="push-tab-scenes" :class="headerTabTriggerClass">
                    <FileText class="mr-1.5 h-3.5 w-3.5" />场景文案
                </TabsTrigger>
            </TabsList>
        </Tabs>
    </Teleport>

    <div data-testid="push-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <!-- Mobile keeps the tabs inline; desktop moves them beside the module title in the top header. -->
        <Tabs v-if="!useHeaderTabs" v-model="tab" :class="{ 'pointer-events-none opacity-50': !appStore.currentAppId }">
            <TabsList data-testid="push-tabs" :class="['app-control-panel sm:inline-flex sm:w-auto', compactTabsListClass(), 'sm:h-9']">
                <TabsTrigger value="records" data-testid="push-tab-records" :class="compactTabsTriggerClass">发送记录</TabsTrigger>
                <TabsTrigger value="scenes" data-testid="push-tab-scenes" :class="compactTabsTriggerClass">场景文案</TabsTrigger>
            </TabsList>
        </Tabs>

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="push-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="push-content" class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!appStore.currentAppId" data-testid="push-empty-lines" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                <template v-else>
                    <p v-if="cloudOff" data-testid="push-cloud-off" class="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning">
                        <span class="hidden sm:inline">云端服务已关闭，打开后才能发消息；场景文案照常生效，发送记录照看</span>
                        <span class="sm:hidden">云端服务已关闭，暂时不能发消息</span>
                    </p>

                    <SceneTextPanel v-if="tab === 'scenes'" :app-id="appStore.currentAppId" />

                    <template v-else>
                        <ListLoadingState v-if="loading" />
                        <ListErrorState v-else-if="loadError && sends.length === 0" title="发送记录暂时不可用" :message="loadError" @retry="loadSends()" />
                        <div v-else class="space-y-4">
                            <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的发送记录" :message="loadError" @retry="refreshSends" />
                            <ListEmptyState v-if="sends.length === 0" data-testid="push-empty" :icon="MessagesSquare" message="还没有发过消息" compact>
                                <Button data-testid="push-empty-send" variant="outline" size="sm" :disabled="!canSend" @click="sendOpen = true">
                                    <MessageSquarePlus class="w-3.5 h-3.5 mr-1.5" /> 新建消息
                                </Button>
                            </ListEmptyState>
                            <Card v-else class="app-content-panel shadow-none border-muted">
                                <CardContent class="p-0">
                                    <ListColumnHeader data-test-id="push-list-header" :columns="PUSH_SEND_COLUMNS" :headings="PUSH_SEND_HEADINGS" />
                                    <div data-testid="push-list" class="divide-y">
                                        <PushSendRowItem v-for="send in sends" :key="send.send_id" :send="send" @open="detail.open($event.send_id)" />
                                    </div>
                                </CardContent>
                            </Card>
                        </div>

                        <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                            <span class="text-muted-foreground">共 {{ total }} 次</span>
                            <div class="flex items-center space-x-2">
                                <Button data-testid="push-pagination-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                                    <ChevronLeft class="w-4 h-4" />
                                </Button>
                                <span>{{ page }} / {{ totalPages }}</span>
                                <Button data-testid="push-pagination-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                                    <ChevronRight class="w-4 h-4" />
                                </Button>
                            </div>
                        </div>
                    </template>
                </template>
            </div>
        </div>
    </div>

    <PushSendDetailDialog :send-id="detail.openId.value" @close="detail.close" @withdrawn="loadSends(true)" />

    <PushSendDialog :open="sendOpen" :app-id="appStore.currentAppId" @update:open="sendOpen = $event" @sent="sent" />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="消息推送说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
