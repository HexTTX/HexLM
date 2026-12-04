<script setup lang="ts">
// CodeSendLog: the owner's sign-up and recovery code requests and what came of each. The line
// above the list counts the last 30 days, so the owner can reckon the SMS bill.
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { ChevronLeft, ChevronRight, MailCheck, RefreshCw, Search } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import {
    CODE_LOG_CHANNEL_FILTERS, CODE_LOG_PURPOSE_FILTERS, CODE_LOG_RESULT_FILTERS, type CodeLog, type CodeLogStats,
} from '@/types/codeLog';
import { getErrorMessage } from '@/utils/errors';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import CodeLogRowItem from './CodeLogRowItem.vue';
import { CODE_LOG_LIST_COLUMNS, CODE_LOG_LIST_HEADINGS } from './components/auditListGrids';

const PAGE_SIZE = 20;

const toast = useToast();
const appStore = useAppStore();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

const filters = reactive({ app: 'all', purpose: 'all', channel: 'all', result: 'all' });
const contactDraft = ref('');
const contact = ref('');
const logs = ref<CodeLog[]>([]);
const total = ref(0);
const page = ref(1);
const loading = ref(false);
const loadingVisible = ref(false);
const loaded = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const stats = ref<CodeLogStats | null>(null);
const statsFailed = ref(false);
let loadingTimer: ReturnType<typeof setTimeout> | null = null;

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
const filtered = computed(() =>
    filters.app !== 'all' || filters.purpose !== 'all' || filters.channel !== 'all' || filters.result !== 'all' || contact.value !== '');
const appOptions = computed(() => [
    { value: 'all', label: '全部软件线' },
    ...appStore.apps.map(app => ({ value: app.app_id, label: app.name })),
]);
const selectTriggerClass = 'app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 lg:w-36';

// Only the newest request writes: a slow answer to an older filter must not overwrite a newer one.
let listRequest = 0;
let statsRequest = 0;

const only = (value: string) => (value === 'all' ? undefined : value);

async function loadLogs(refresh = false) {
    const request = ++listRequest;
    if (refresh && logs.value.length > 0) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        if (!loaded.value) {
            clearSafeTimeout(loadingTimer);
            loadingTimer = setSafeTimeout(() => {
                if (loading.value && !loaded.value) {
                    loadingVisible.value = true;
                }
            }, 150);
        }
    }
    loadError.value = '';
    try {
        const response = await api.get('/system/code-logs', {
            params: {
                app_id: only(filters.app), purpose: only(filters.purpose), channel: only(filters.channel), result: only(filters.result),
                contact: contact.value || undefined, page: page.value, page_size: PAGE_SIZE,
            },
        });
        if (request !== listRequest) return false;
        logs.value = response.data.items || [];
        total.value = response.data.total || 0;
        loaded.value = true;
        return true;
    } catch (err: unknown) {
        if (request !== listRequest) return false;
        loadError.value = getErrorMessage(err, '发码记录暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request === listRequest) {
            clearSafeTimeout(loadingTimer);
            loadingTimer = null;
            loadingVisible.value = false;
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

async function loadStats() {
    const request = ++statsRequest;
    try {
        const response = await api.get('/system/code-logs/stats', { params: { app_id: only(filters.app) } });
        if (request !== statsRequest) return;
        stats.value = response.data;
        statsFailed.value = false;
    } catch {
        if (request !== statsRequest) return;
        stats.value = null;
        statsFailed.value = true;
    }
}

async function refresh() {
    const [listed] = await Promise.all([loadLogs(true), loadStats()]);
    if (listed) toast.success('发码记录已刷新');
}

// A contact is found only by its complete value: an email address, or a mainland mobile number
// with or without +86. Anything else cannot match, so it is not sent.
const COMPLETE_CONTACT = /^(?:[^\s@]+@[^\s@]+\.[^\s@]+|(?:\+?86)?1\d{10})$/;

function search() {
    const value = contactDraft.value.trim();
    if (value && !COMPLETE_CONTACT.test(value.replace(/[\s()-]/g, ''))) {
        toast.warning('请输入完整的邮箱或手机号');
        return;
    }
    contact.value = value;
    page.value = 1;
    void loadLogs();
}

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void loadLogs();
}

watch(() => [filters.app, filters.purpose, filters.channel, filters.result], () => {
    page.value = 1;
    void loadLogs();
});
watch(() => filters.app, () => void loadStats());

onMounted(() => {
    void loadLogs();
    void loadStats();
});
</script>

<template>
    <CompactDesktopRefreshButton data-testid="code-logs-header-refresh" label="刷新发码记录" :loading="isRefreshing" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="code-logs-footer-count" class="text-xs text-muted-foreground">
            发码记录 <span class="font-mono font-bold tabular-nums text-foreground">{{ total }}</span> 条
        </span>
    </Teleport>

    <div data-testid="code-logs-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div data-testid="code-logs-toolbar" class="flex flex-col gap-2 lg:flex-row lg:items-center">
            <div class="grid grid-cols-2 gap-2 lg:flex lg:shrink-0">
                <Label id="code-logs-app-label" class="sr-only">软件线</Label>
                <Select v-model="filters.app">
                    <SelectTrigger data-testid="code-logs-app-filter" :class="selectTriggerClass" aria-labelledby="code-logs-app-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem v-for="option in appOptions" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                    </SelectContent>
                </Select>
                <Label id="code-logs-purpose-label" class="sr-only">用途</Label>
                <Select v-model="filters.purpose">
                    <SelectTrigger data-testid="code-logs-purpose-filter" :class="selectTriggerClass" aria-labelledby="code-logs-purpose-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem v-for="option in CODE_LOG_PURPOSE_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                    </SelectContent>
                </Select>
                <Label id="code-logs-channel-label" class="sr-only">通道</Label>
                <Select v-model="filters.channel">
                    <SelectTrigger data-testid="code-logs-channel-filter" :class="selectTriggerClass" aria-labelledby="code-logs-channel-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem v-for="option in CODE_LOG_CHANNEL_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                    </SelectContent>
                </Select>
                <Label id="code-logs-result-label" class="sr-only">结果</Label>
                <Select v-model="filters.result">
                    <SelectTrigger data-testid="code-logs-result-filter" :class="selectTriggerClass" aria-labelledby="code-logs-result-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem v-for="option in CODE_LOG_RESULT_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                    </SelectContent>
                </Select>
            </div>
            <form class="flex min-w-0 gap-2 lg:flex-1" @submit.prevent="search">
                <div class="relative min-w-0 flex-1">
                    <Label for="code-logs-contact" class="sr-only">按完整号码查找</Label>
                    <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                    <Input
                        id="code-logs-contact"
                        v-model="contactDraft"
                        data-testid="code-logs-contact"
                        placeholder="输入完整的邮箱或手机号"
                        class="app-control-panel h-9 pl-9"
                    />
                </div>
                <Button data-testid="code-logs-search" type="submit" variant="outline" class="app-control-panel h-9 shrink-0 text-xs">查找</Button>
            </form>
        </div>

        <p data-testid="code-logs-stats" class="text-xs text-muted-foreground">
            <template v-if="stats">
                <span class="hidden sm:inline">近 30 天 短信 <span class="font-mono font-semibold tabular-nums text-foreground">{{ stats.sms }}</span> 条 · 邮件 <span class="font-mono font-semibold tabular-nums text-foreground">{{ stats.email }}</span> 条 · 失败 <span class="font-mono font-semibold tabular-nums text-foreground">{{ stats.failed }}</span> 条</span>
                <span class="font-mono tabular-nums sm:hidden">短信 {{ stats.sms }} · 邮件 {{ stats.email }} · 失败 {{ stats.failed }}</span>
            </template>
            <template v-else-if="statsFailed">近 30 天统计暂时读不到</template>
            <template v-else>正在统计近 30 天</template>
        </p>

        <div data-testid="code-logs-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
            <div class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="!loaded && loadingVisible" />
                <ListErrorState v-else-if="loadError && logs.length === 0" title="发码记录暂时不可用" :message="loadError" @retry="loadLogs()" />
                <div v-else-if="loaded" class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的发码记录" :message="loadError" @retry="refresh" />
                    <ListEmptyState
                        v-if="logs.length === 0"
                        data-testid="code-logs-empty"
                        :icon="MailCheck"
                        :message="filtered ? '没有符合条件的记录' : '还没有发过验证码'"
                        compact
                    />
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <ListColumnHeader data-test-id="code-logs-list-header" :columns="CODE_LOG_LIST_COLUMNS" :headings="CODE_LOG_LIST_HEADINGS" />
                            <div data-testid="code-logs-list" class="divide-y">
                                <CodeLogRowItem v-for="log in logs" :key="log.log_id" :log="log" />
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="text-xs tabular-nums text-muted-foreground">共 <span class="font-mono font-semibold text-foreground">{{ total }}</span> 条</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="code-logs-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span class="font-mono text-xs tabular-nums">{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="code-logs-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>
</template>
