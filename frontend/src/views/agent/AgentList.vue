<script setup lang="ts">
// AgentList: the owner's agents across all his lines. It ignores the line switcher;
// links per line stay on the store link page. Agents are opened and edited here with their kind,
// upline, rate ladder and wholesale terms, and the owner's agent program is set from the header.
import { computed, onMounted, ref, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Lightbulb, Plus, RefreshCw, Search, SearchX, SlidersHorizontal, Trash2, UserCheck, Users, UserX } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useListViewport } from '@/composables/useListViewport';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import {
    AGENT_KIND_FILTERS, AGENT_STATUS_FILTERS, type Agent, type AgentKindFilter, type AgentListResponse, type AgentSavePayload, type AgentStatusFilter,
} from '@/types/agent';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import AgentEditDialog from './components/AgentEditDialog.vue';
import AgentProgramDialog from './components/AgentProgramDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import AgentRowItem from './components/AgentRowItem.vue';
import { AGENT_LIST_COLUMNS, AGENT_LIST_HEADINGS } from './components/agentListGrids';

const HELP_PAGES = [
    '【游商管理】\n• 列你名下全部游商，不跟顶部的软件线切换\n• 推广型靠专属链接与试用卡卖，批发型还能找你批发进卡\n• 上级最多三级；还有下级的游商删不掉，先给下级换上级',
    '【费率阶梯】\n• 最多五档，门槛与费率逐档升高，第一档门槛为零\n• 一期净销售额到了门槛进那一档，跌破保级线这一档保不住\n• 一档都不设，费率就是零',
    '【批发条款与分销方案】\n• 批发折扣填付几成，80 即八折；不填就开不了批发单\n• 分销方案管续费窗口与零成交停链，改了只管之后的新单\n• 停用只停他自己：收回他的专属链接，下级照常卖',
];

const toast = useToast();
const appStore = useAppStore();
const { isDesktopListViewport } = useListViewport();
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions } = useTeleportTargetAvailability();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

const kind = ref<AgentKindFilter>('all');
const status = ref<AgentStatusFilter>('all');
const search = ref('');
const query = ref('');
const items = ref<Agent[]>([]);
const loaded = ref(false);
const loading = ref(true);
const loadingVisible = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const editing = ref<Agent | null>(null);
const editOpen = ref(false);
const saving = ref(false);
const programOpen = ref(false);
const toggling = ref<Agent | null>(null);
const removing = ref<Agent | null>(null);
const confirming = ref(false);
const helpIndex = ref<number | null>(null);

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
    if (loaded.value) return;
    loadingTimer = setSafeTimeout(() => {
        if (loading.value && !loaded.value) loadingVisible.value = true;
    }, 150);
}

const filtered = computed(() => kind.value !== 'all' || status.value !== 'all' || query.value !== '');

// Only the newest request writes: a slow answer to an older filter must not overwrite a newer one.
let listRequest = 0;

async function loadAgents(refresh = false) {
    const request = ++listRequest;
    if (refresh && loaded.value) isRefreshing.value = true;
    else setLoadingState(true);
    try {
        const response = await api.get<AgentListResponse>('/agents', {
            params: {
                kind: kind.value === 'all' ? undefined : kind.value,
                status: status.value === 'all' ? undefined : status.value,
                q: query.value || undefined,
            },
        });
        if (request !== listRequest) return false;
        items.value = response.data.items ?? [];
        loaded.value = true;
        loadError.value = '';
        return true;
    } catch (err: unknown) {
        if (request !== listRequest) return false;
        loadError.value = getErrorMessage(err, '游商暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request === listRequest) {
            setLoadingState(false);
            isRefreshing.value = false;
        }
    }
}

async function refresh() {
    if (await loadAgents(true)) toast.success('游商已刷新');
}

const applySearch = useDebounceFn(() => {
    query.value = search.value.trim();
}, 400);

watch(search, () => { void applySearch(); });
watch([kind, status, query], () => { void loadAgents(); });

function clearFilters() {
    kind.value = 'all';
    status.value = 'all';
    search.value = '';
    query.value = '';
}

function openEdit(agent: Agent | null) {
    editing.value = agent;
    editOpen.value = true;
}

// A refusal keeps the dialog open with the reason, so the owner can fix the row it names.
async function save(payload: AgentSavePayload) {
    const agent = editing.value;
    saving.value = true;
    try {
        if (agent) {
            await api.put<Agent>(`/agents/${encodeURIComponent(agent.id)}`, payload);
            toast.success('游商已保存');
        } else {
            await api.post<Agent>('/agents', payload);
            toast.success('游商已新建');
        }
        editOpen.value = false;
        void loadAgents(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败，请稍后重试'));
    } finally {
        saving.value = false;
    }
}

async function confirmToggle() {
    const agent = toggling.value;
    if (!agent) return;
    const next = agent.status === 'active' ? 'inactive' : 'active';
    confirming.value = true;
    try {
        await api.put<Agent>(`/agents/${encodeURIComponent(agent.id)}/status`, { status: next });
        if (next === 'active') toast.enabled('游商已启用');
        else toast.disabled('游商已停用，他的专属链接已收回');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败，请稍后重试'));
    } finally {
        confirming.value = false;
        toggling.value = null;
        void loadAgents(true);
    }
}

async function confirmRemove() {
    const agent = removing.value;
    if (!agent) return;
    confirming.value = true;
    try {
        await api.delete(`/agents/${encodeURIComponent(agent.id)}`);
        toast.deleted('游商已删除');
    } catch (err: unknown) {
        if (getErrorStatus(err) === 409) toast.warning(getErrorMessage(err, '他还有下级，先把下级换到别的上级或直属会长'));
        else toast.error(getErrorMessage(err, '删除失败，请稍后重试'));
    } finally {
        confirming.value = false;
        removing.value = null;
        void loadAgents(true);
    }
}

onMounted(() => {
    void appStore.fetchApps();
    void loadAgents();
});
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <div class="hidden items-center gap-2 sm:flex">
            <Button data-testid="agents-program-button" variant="outline" size="sm" class="app-control-panel h-8 text-xs" @click="programOpen = true">
                <SlidersHorizontal class="w-3.5 h-3.5 mr-1.5" /> 分销方案
            </Button>
            <Button data-testid="agents-create-button" variant="outline" size="sm" class="app-control-panel h-8 text-xs" @click="openEdit(null)">
                <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建游商
            </Button>
        </div>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="agents-header-refresh" label="刷新游商" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="游商管理说明">
            <Button data-testid="agents-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="游商管理说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="agents-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold font-mono tabular-nums text-foreground">{{ items.length }}</span> 个
        </span>
    </Teleport>

    <div data-testid="agent-list-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div data-testid="agents-toolbar" class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <div class="flex min-w-0 gap-2 sm:min-w-[200px] sm:flex-1">
                <div class="relative min-w-0 flex-1">
                    <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                    <Input id="agent-search" v-model="search" aria-label="搜索游商" placeholder="搜索名称、联系人或账号" class="app-control-panel h-9 pl-9" />
                </div>
                <Button data-testid="agents-mobile-program-button" variant="outline" size="icon" class="app-control-panel h-9 w-9 shrink-0 sm:hidden" aria-label="分销方案" @click="programOpen = true">
                    <SlidersHorizontal class="w-4 h-4" />
                </Button>
                <Button data-testid="agents-mobile-create-button" size="icon" class="h-9 w-9 shrink-0 sm:hidden" aria-label="新建游商" @click="openEdit(null)">
                    <Plus class="w-4 h-4" />
                </Button>
            </div>
            <div class="grid grid-cols-2 gap-2 sm:flex sm:shrink-0 sm:items-center">
                <Label id="agent-kind-label" class="sr-only">型号</Label>
                <Select v-model="kind">
                    <SelectTrigger data-testid="agent-kind-filter-select" class="app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:w-32 sm:hidden" aria-labelledby="agent-kind-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem v-for="option in AGENT_KIND_FILTERS" :key="option.value" :value="option.value">
                            {{ option.value === 'all' ? '全部型号' : option.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    v-model="kind"
                    :options="AGENT_KIND_FILTERS"
                    ariaLabel="筛选型号"
                    test-id="agent-kind-filter"
                    option-test-id-prefix="agent-kind"
                    class="hidden sm:inline-flex"
                />
                <Label id="agent-status-label" class="sr-only">状态</Label>
                <Select v-model="status">
                    <SelectTrigger data-testid="agent-status-filter-select" class="app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:w-32" aria-labelledby="agent-status-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end">
                        <SelectItem v-for="option in AGENT_STATUS_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                    </SelectContent>
                </Select>
            </div>
        </div>

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="agent-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="agent-list-content" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loadingVisible && !loaded" />
                <ListErrorState v-else-if="!loaded && loadError" title="游商暂时不可用" :message="loadError" @retry="loadAgents()" />
                <div v-else-if="loaded" class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的游商" :message="loadError" @retry="refresh" />
                    <ListEmptyState v-if="items.length === 0 && !filtered" data-testid="agents-empty" :icon="Users" message="还没有游商" compact>
                        <Button data-testid="agents-empty-create" size="sm" @click="openEdit(null)"><Plus class="w-3.5 h-3.5 mr-1.5" /> 新建游商</Button>
                    </ListEmptyState>
                    <ListEmptyState v-else-if="items.length === 0" data-testid="agents-empty-filtered" :icon="SearchX" message="没有符合条件的游商" compact>
                        <Button data-testid="agents-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <div v-else-if="!isDesktopListViewport" data-testid="agents-cards" class="space-y-2">
                        <Card v-for="agent in items" :key="agent.id" data-testid="agent-mobile-card" class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-0">
                                <AgentRowItem :agent="agent" @edit="openEdit" @status="toggling = $event" @remove="removing = $event" />
                            </CardContent>
                        </Card>
                    </div>
                    <Card v-else-if="isDesktopListViewport" class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <ListColumnHeader data-test-id="agents-list-header" :columns="AGENT_LIST_COLUMNS" :headings="AGENT_LIST_HEADINGS" />
                            <div data-testid="agents-list" class="divide-y">
                                <AgentRowItem v-for="agent in items" :key="agent.id" :agent="agent" @edit="openEdit" @status="toggling = $event" @remove="removing = $event" />
                            </div>
                        </CardContent>
                    </Card>
                </div>
            </div>
        </div>
    </div>

    <AgentEditDialog :open="editOpen" :agent="editing" :submitting="saving" @update:open="editOpen = $event" @submit="save" />

    <AgentProgramDialog :open="programOpen" @update:open="programOpen = $event" />

    <ActionConfirmDialog
        :open="toggling !== null"
        data-test-id="agent-status"
        :icon="toggling?.status === 'active' ? UserX : UserCheck"
        :title="toggling?.status === 'active' ? '停用游商' : '启用游商'"
        :description="`${toggling?.status === 'active' ? '停用' : '启用'} ${toggling?.name ?? ''}`"
        :notice="toggling?.status === 'active' ? '收回他的专属链接、登不上游商后台；他的下级照常卖' : '他能再登游商后台；专属链接要到专属链接页重新开'"
        :notice-short="toggling?.status === 'active' ? '收回他的链接，下级照常卖' : '链接要到专属链接页重新开'"
        :confirm-text="toggling?.status === 'active' ? '停用' : '启用'"
        :is-processing="confirming"
        @update:open="open => { if (!open && !confirming) toggling = null; }"
        @confirm="confirmToggle"
    />

    <ActionConfirmDialog
        :open="removing !== null"
        data-test-id="agent-delete"
        :icon="Trash2"
        icon-class="text-destructive"
        title="删除游商"
        :description="`删除 ${removing?.name ?? ''}`"
        notice="已带来的订单与客户归属不变；账号删掉后登不上，删了不能恢复"
        notice-short="订单与客户归属不变，删了不能恢复"
        confirm-text="删除"
        confirm-variant="destructive"
        :is-processing="confirming"
        @update:open="open => { if (!open && !confirming) removing = null; }"
        @confirm="confirmRemove"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="游商管理说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
