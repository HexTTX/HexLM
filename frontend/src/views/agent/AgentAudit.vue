<script setup lang="ts">
// AgentAudit: the owner's 提卡审计 page. One row is one time an agent fetched the card numbers of a
// supply order: who, which order, which product, how many and when. A row opens that order's batch
// on the card page, where each card's state and redeemer are shown. Card numbers never appear here.
import { computed, onMounted, ref, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { useRouter } from 'vue-router';
import { AlertTriangle, ChevronLeft, ChevronRight, KeyRound, Lightbulb, RefreshCw, Search, SearchX } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useModuleGate } from '@/composables/useModuleGate';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import type { CardFetchRecord } from '@/types';
import { getErrorMessage } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import CardFetchRowItem from './components/CardFetchRowItem.vue';

const PAGE_SIZE = 20;

const HELP_PAGES = [
    '【记什么】\n• 游商在供货订单里点“取卡号”，每取一次记一行：谁、哪张供货单、什么商品、取了几张、什么时候\n• 只记张数，不记卡号；后台看不到卡号',
    '【卡的去向】\n• 点一行打开卡密管理里这张供货单的批次，每张卡是否兑换、谁兑换的都在那里\n• 同一张供货单可以反复取，每次只给还能兑换的卡；已兑、吊销、过期的不再给',
];

const router = useRouter();
const toast = useToast();
const appStore = useAppStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions } = useTeleportTargetAvailability();

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.agent_enabled,
    configTab: 'trial',
});

const records = ref<CardFetchRecord[]>([]);
const total = ref(0);
const page = ref(1);
const loading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const keyword = ref('');
const helpIndex = ref<number | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
const disabled = computed(() => !appStore.currentAppId);

async function loadRecords(refresh = false) {
    const request = latestAppRequest.start();
    if (!request.appId || moduleDisabled.value) {
        records.value = [];
        total.value = 0;
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (refresh && records.value.length > 0) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        records.value = [];
        total.value = 0;
    }
    loadError.value = '';
    try {
        const params: Record<string, string | number> = { app_id: request.appId, page: page.value, page_size: PAGE_SIZE };
        if (keyword.value.trim()) params.keyword = keyword.value.trim();
        const response = await api.get('agents/audit', { params });
        if (!request.isCurrent()) return false;
        records.value = response.data.items || [];
        total.value = response.data.total || 0;
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        // The error card or the stale-data banner already says what went wrong; no extra toast.
        loadError.value = getErrorMessage(err, '加载提卡审计失败，请稍后重试');
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

async function refreshRecords() {
    if (await loadRecords(true)) toast.success('提卡审计已刷新');
}

const reloadFromFirstPage = useDebounceFn(() => {
    page.value = 1;
    void loadRecords();
}, 300);

watch(() => appStore.currentAppId, async () => {
    page.value = 1;
    await checkModuleStatus();
    void loadRecords();
});
watch(keyword, () => {
    void reloadFromFirstPage();
});

onMounted(async () => {
    await checkModuleStatus();
    void loadRecords();
});

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void loadRecords();
}

function openBatch(record: CardFetchRecord) {
    void router.push({ path: '/license/cards', query: { batch: record.batch_id } });
}
</script>

<template>
    <ModuleDisabledState
        v-if="moduleLoading || moduleDisabled"
        :loading="moduleLoading"
        :disabled="moduleDisabled"
        title="游商机构已禁用"
        description="当前应用的游商机构未启用。如需查看提卡审计，请前往应用配置中开启「游商机构」选项。"
        @configure="goToAppConfig"
    />

    <div v-else data-testid="agent-audit-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton label="提卡审计说明" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">提卡审计说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="agent-audit-header-refresh" label="刷新提卡审计" :loading="isRefreshing" :disabled="disabled" @refresh="refreshRecords">
            <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || disabled" @click="refreshRecords">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <Teleport to="#page-footer-actions" defer>
            <span data-testid="agent-audit-footer-count" class="text-xs text-muted-foreground">
                提卡记录 <span class="font-bold text-foreground">{{ total }}</span> 条
            </span>
        </Teleport>

        <div data-testid="agent-audit-toolbar" class="relative min-w-0" :class="{ 'pointer-events-none opacity-50': disabled }">
            <Label for="agent-audit-search" class="sr-only">搜索提卡记录</Label>
            <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
            <Input
                id="agent-audit-search"
                v-model="keyword"
                data-testid="agent-audit-search-input"
                placeholder="搜索代理商或供货单号"
                aria-label="搜索提卡记录"
                class="app-control-panel h-9 pl-9"
                :disabled="disabled"
            />
        </div>

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="agent-audit-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="agent-audit-content" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loading" />
                <ListEmptyState v-else-if="!appStore.currentAppId" data-testid="agent-audit-empty-lines" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                <ListErrorState v-else-if="loadError && records.length === 0" title="提卡审计暂时不可用" :message="loadError" @retry="loadRecords()" />
                <div v-else class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的提卡记录" :message="loadError" @retry="refreshRecords" />
                    <ListEmptyState v-if="records.length === 0 && keyword.trim()" data-testid="agent-audit-empty-filtered" :icon="SearchX" message="没有匹配的提卡记录" compact>
                        <Button data-testid="agent-audit-clear-filters" variant="outline" size="sm" @click="keyword = ''">清除筛选</Button>
                    </ListEmptyState>
                    <ListEmptyState
                        v-else-if="records.length === 0"
                        data-testid="agent-audit-empty"
                        :icon="KeyRound"
                        message="还没有提卡记录"
                        description="游商在供货订单里取卡号后，会记在这里"
                        compact
                    />
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <div data-testid="agent-audit-list" class="divide-y">
                                <CardFetchRowItem v-for="record in records" :key="record.id" :record="record" @open="openBatch" />
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="text-muted-foreground">共 {{ total }} 条</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="agent-audit-pagination-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span>{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="agent-audit-pagination-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="提卡审计说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
