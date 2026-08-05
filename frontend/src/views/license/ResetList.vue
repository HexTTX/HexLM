<script setup lang="ts">
import { ref, computed, watch, onMounted } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import api from '@/lib/axios';
import { formatDateTime } from '@/utils/formatters';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import FilterTabs from '@/components/FilterTabs.vue';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Label } from '@/components/ui/label';
import {
    Dialog,
    DialogContent,
    DialogHeader,
    DialogTitle,
    DialogFooter,
} from '@/components/ui/dialog';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    TooltipDropdownMenuTriggerButton,
} from '@/components/ui/dropdown-menu';
import {
    RefreshCw, CheckCircle, XCircle, Clock,
    MoreHorizontal, Eye, Check, X, Smartphone, Monitor, Laptop,
    HelpCircle, Lightbulb, ChevronLeft, ChevronRight
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { useToast } from '@/composables/useToast';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import UserIdentity from '@/components/UserIdentity.vue';
import { useAppStore } from '@/stores/app';
import { getErrorMessage } from '@/utils/errors';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';

const toast = useToast();
const appStore = useAppStore();
const resetListScrollbarAlignment = useScrollbarContentAlignment();

interface ResetRequest {
    id: number;
    user_id: string;
    username: string;
    old_device: string;
    old_device_type: 'mobile' | 'desktop' | 'laptop';
    new_device: string;
    new_device_type: 'mobile' | 'desktop' | 'laptop';
    reason: string;
    status: 'pending' | 'approved' | 'rejected';
    created_at: string;
    processed_at: string | null;
    processed_by: string | null;
}

type ResetStatusFilter = 'all' | ResetRequest['status'];

interface ResetQueryParams {
    app_id?: string | null;
    status?: ResetRequest['status'];
    keyword?: string;
}

const requests = ref<ResetRequest[]>([]);
const loading = ref(false);
const loadError = ref('');

const searchQuery = ref('');
const statusFilter = ref<ResetStatusFilter>('all');
const statusOptions: Array<{ value: ResetStatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'pending', label: '待审核' },
    { value: 'approved', label: '已通过' },
    { value: 'rejected', label: '已拒绝' }
];
const hasAppHeaderActions = typeof document !== 'undefined' && document.getElementById('app-header-actions') !== null;
const isRefreshing = ref(false);
const showDetailDialog = ref(false);
const selectedRequest = ref<ResetRequest | null>(null);
const showDecisionDialog = ref(false);
const decisionTarget = ref<ResetRequest | null>(null);
const decisionAction = ref<'approve' | 'reject' | null>(null);
const decisionActing = ref(false);


const filteredRequests = computed(() => requests.value);
const decisionTitle = computed(() => decisionAction.value === 'approve' ? '确认通过换机申请' : '确认拒绝换机申请');
const decisionMessage = computed(() => {
    if (decisionAction.value === 'approve') {
        return '批准后旧设备绑定将被解除，用户可使用新设备继续登录。';
    }
    return '拒绝后用户仍会保留当前设备绑定，新设备不会获得登录权限。';
});
const decisionConfirmText = computed(() => decisionAction.value === 'approve' ? '确认通过' : '确认拒绝');
const isRequestActing = (requestId: number) => {
    return decisionActing.value && decisionTarget.value?.id === requestId;
};

const loadRequests = async (refresh = false) => {
    if (!appStore.currentAppId) {
        requests.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    const hadCachedItems = requests.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        requests.value = [];
    }
    loadError.value = '';
    try {
        const params: ResetQueryParams = { app_id: appStore.currentAppId };
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value;
        const res = await api.get('logs/unbind', { params });
        requests.value = res.data.items || [];
        return true;
    } catch (error: unknown) {
        loadError.value = getErrorMessage(error, '加载换机申请失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
};


watch(() => appStore.currentAppId, () => {
    loadRequests();
});

const debouncedLoadRequests = useDebounceFn(() => {
    loadRequests();
}, 300);

watch([statusFilter, searchQuery], () => {
    debouncedLoadRequests();
});

onMounted(() => {
    loadRequests();
});

const statusConfig = {
    pending: { label: '待审核', color: 'text-amber-600', bg: 'bg-amber-500/10', icon: Clock },
    approved: { label: '已通过', color: 'text-green-600', bg: 'bg-green-500/10', icon: CheckCircle },
    rejected: { label: '已拒绝', color: 'text-red-600', bg: 'bg-red-500/10', icon: XCircle }
};

const deviceIcons = {
    mobile: Smartphone,
    desktop: Monitor,
    laptop: Laptop
};

const refreshData = async () => {
    const loaded = await loadRequests(true);
    if (loaded) {
        toast.success('换机申请已刷新');
    }
};

const viewDetail = (request: ResetRequest) => {
    selectedRequest.value = request;
    showDetailDialog.value = true;
};

const openDecisionDialog = (request: ResetRequest, action: 'approve' | 'reject') => {
    if (decisionActing.value) return;
    decisionTarget.value = request;
    decisionAction.value = action;
    showDecisionDialog.value = true;
};

const closeDecisionDialog = (open: boolean) => {
    if (decisionActing.value) return;
    showDecisionDialog.value = open;
    if (!open) {
        decisionTarget.value = null;
        decisionAction.value = null;
    }
};

const approveRequest = async (request: ResetRequest): Promise<boolean> => {
    try {
        await api.put(`/logs/unbind/${request.id}/approve`);
        toast.success('已批准换机申请');
        await loadRequests();
        return true;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '操作失败'));
        return false;
    }
};

const rejectRequest = async (request: ResetRequest): Promise<boolean> => {
    try {
        await api.put(`/logs/unbind/${request.id}/reject`);
        toast.rejected('已拒绝换机申请');
        await loadRequests();
        return true;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '操作失败'));
        return false;
    }
};

const submitDecision = async () => {
    if (!decisionTarget.value || !decisionAction.value || decisionActing.value) return;

    decisionActing.value = true;
    const succeeded = decisionAction.value === 'approve'
        ? await approveRequest(decisionTarget.value)
        : await rejectRequest(decisionTarget.value);
    decisionActing.value = false;

    if (succeeded) {
        showDecisionDialog.value = false;
        decisionTarget.value = null;
        decisionAction.value = null;
        showDetailDialog.value = false;
    }
};

// 帮助信息
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '换机验证说明',
        content: [
            '【换机验证】用户更换设备后需要申请解绑旧设备，管理员审核后可在新设备上继续使用。',
            '【审核标准】检查用户账号状态、历史换机记录、申请原因等综合判断是否批准。',
            '【频率限制】建议限制用户每月换机次数，防止滥用。',
            '【自动审核】可配置符合条件的申请自动通过，减少人工审核工作量。'
        ],
        paged: true,
        currentIndex: 0
    };
};
</script>

<template>
    <div data-testid="reset-list-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <!-- 页面头部：刷新 -->
        <Teleport to="#page-header-actions" defer>
            <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshData" :disabled="!appStore.currentAppId">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton
                label="换机申请说明"
                variant="ghost"
                size="icon"
                class="h-9 w-9 text-amber-400/70 hover:text-amber-400"
                @click="showHelp"
            >
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">换机申请说明</span>
            </TooltipButton>
        </Teleport>

        <!-- 搜索和筛选 -->
        <ListSearchToolbar
            v-model="searchQuery"
            search-id="reset-search"
            search-label="搜索重置申请"
            search-placeholder="搜索用户名、设备名称..."
            :disabled="!appStore.currentAppId"
            filter-variant="tabs"
        >
            <template #filters>
                <Label id="reset-status-filter-label" for="reset-status-filter" class="sr-only">筛选换机状态</Label>
                <Select id="reset-status-filter" :model-value="statusFilter" @update:model-value="value => statusFilter = value as ResetStatusFilter">
                    <SelectTrigger
                        id="reset-status-filter-trigger"
                        data-testid="reset-status-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-labelledby="reset-status-filter-label"
                        aria-label="筛选换机状态"
                        :disabled="!appStore.currentAppId"
                    >
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end" :class="['min-w-0', 'sm:min-w-32']">
                        <SelectItem v-for="opt in statusOptions" :key="opt.value" :value="opt.value">
                            {{ opt.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    :model-value="statusFilter"
                    :options="statusOptions"
                    ariaLabel="筛选换机状态"
                    test-id="reset-status-filter-tabs"
                    option-test-id-prefix="reset-status-filter-chip"
                    class="hidden sm:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => statusFilter = value as ResetStatusFilter"
                />
            </template>
        </ListSearchToolbar>

        <div
            :ref="resetListScrollbarAlignment.setScrollContainer"
            data-testid="reset-list-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
        <div :ref="resetListScrollbarAlignment.setContentContainer" data-testid="reset-list-content" class="space-y-3 md:space-y-4">
        <ListLoadingState v-if="loading" />

        <ListEmptyState v-else-if="!appStore.currentAppId" :icon="RefreshCw" message="暂无换机申请，请先创建应用" />

        <ListErrorState
            v-else-if="loadError && filteredRequests.length === 0"
            title="换机申请暂时不可用"
            :message="loadError"
            @retry="loadRequests"
        />

        <!-- 申请列表 -->
        <div v-else-if="filteredRequests.length > 0" class="space-y-4">
            <StaleDataAlert
                v-if="loadError"
                title="当前显示的是上次成功加载的换机申请"
                :message="loadError"
                @retry="refreshData"
            />

            <div class="space-y-3">
            <Card v-for="request in filteredRequests" :key="request.id"
                :class="cn('app-content-panel shadow-none border-muted hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 hover:scale-[1.005] transition-[transform,border-color,box-shadow] duration-200', request.status === 'pending' && 'border-l-4 border-l-amber-500')">
                <CardContent class="p-4">
                    <div class="flex items-start justify-between">
                        <div class="flex-1 space-y-3">
                            <!-- 用户信息 -->
                            <div class="flex items-center space-x-3">
                                <UserIdentity :seed="request.user_id" :name="request.username" :id-text="request.user_id" size="md" name-class="font-bold" />
                                <Badge :class="cn('text-[10px]', statusConfig[request.status].bg, statusConfig[request.status].color)">
                                    <component :is="statusConfig[request.status].icon" class="w-3 h-3 mr-1" />
                                    {{ statusConfig[request.status].label }}
                                </Badge>
                            </div>

                            <!-- 设备信息 -->
                            <div class="flex items-center space-x-4 text-sm">
                                <div class="flex items-center space-x-2 px-3 py-2 bg-muted/50 rounded-lg">
                                    <component :is="deviceIcons[request.old_device_type]" class="w-4 h-4 text-muted-foreground" />
                                    <span class="text-muted-foreground">{{ request.old_device }}</span>
                                </div>
                                <RefreshCw class="w-4 h-4 text-primary" />
                                <div class="flex items-center space-x-2 px-3 py-2 bg-primary/5 rounded-lg border border-primary/20">
                                    <component :is="deviceIcons[request.new_device_type]" class="w-4 h-4 text-primary" />
                                    <span class="text-primary font-medium">{{ request.new_device }}</span>
                                </div>
                            </div>

                            <!-- 申请原因 -->
                            <div class="flex items-center space-x-2 text-xs">
                                <span class="text-muted-foreground">申请原因:</span>
                                <span class="text-foreground">{{ request.reason }}</span>
                                <span class="text-muted-foreground">·</span>
                                <span class="text-muted-foreground">{{ formatDateTime(request.created_at) }}</span>
                            </div>
                        </div>

                        <!-- 操作按钮 -->
                        <div class="flex items-center space-x-2">
                            <template v-if="request.status === 'pending'">
                                <Button size="sm" variant="outline" class="h-8 text-xs text-green-600 hover:text-green-700 hover:bg-green-50" :disabled="isRequestActing(request.id)" @click="openDecisionDialog(request, 'approve')">
                                    <Check class="w-3.5 h-3.5 mr-1" /> 通过
                                </Button>
                                <Button size="sm" variant="outline" class="h-8 text-xs text-red-600 hover:text-red-700 hover:bg-red-50" :disabled="isRequestActing(request.id)" @click="openDecisionDialog(request, 'reject')">
                                    <X class="w-3.5 h-3.5 mr-1" /> 拒绝
                                </Button>
                            </template>
                            <DropdownMenu>
                                <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8">
                                    <MoreHorizontal class="w-4 h-4" />
                                </TooltipDropdownMenuTriggerButton>
                                <DropdownMenuContent align="end">
                                    <DropdownMenuItem @click="viewDetail(request)">
                                        <Eye class="w-4 h-4 mr-2" /> 查看详情
                                    </DropdownMenuItem>
                                </DropdownMenuContent>
                            </DropdownMenu>
                        </div>
                    </div>
                </CardContent>
            </Card>
            </div>
        </div>

        <!-- 空状态 -->
        <ListEmptyState v-else :icon="RefreshCw" message="暂无换机申请" />
        </div>
        </div>
    </div>

    <!-- 详情弹窗 -->
    <Dialog :open="showDetailDialog" @update:open="showDetailDialog = $event">
        <DialogContent class="max-w-lg sm:max-w-[680px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <RefreshCw class="w-5 h-5 mr-2 text-primary" />
                    换机申请详情
                </DialogTitle>
            </DialogHeader>
            <div v-if="selectedRequest" data-testid="reset-detail-fields" class="space-y-4 sm:grid sm:grid-cols-2 sm:gap-x-6 sm:gap-y-4 sm:space-y-0">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:contents">
                    <div class="grid grid-cols-2 gap-4 text-sm sm:col-span-2 sm:contents">
                        <div class="space-y-1 sm:col-span-2">
                            <p class="text-muted-foreground">用户ID</p>
                            <UserIdentity :seed="selectedRequest.user_id" :name="selectedRequest.username" :id-text="selectedRequest.user_id" />
                        </div>
                        <div class="space-y-1">
                            <p class="text-muted-foreground">申请时间</p>
                            <p class="font-medium">{{ formatDateTime(selectedRequest.created_at) }}</p>
                        </div>
                        <div class="space-y-1">
                            <p class="text-muted-foreground">审核状态</p>
                            <Badge :class="cn('text-xs', statusConfig[selectedRequest.status].bg, statusConfig[selectedRequest.status].color)">
                                {{ statusConfig[selectedRequest.status].label }}
                            </Badge>
                        </div>
                        <div v-if="selectedRequest.processed_at" class="space-y-1">
                            <p class="text-muted-foreground">处理时间</p>
                            <p class="font-medium">{{ formatDateTime(selectedRequest.processed_at) }}</p>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        申请信息
                    </span>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:contents">
                    <div class="grid grid-cols-2 gap-4 text-sm sm:contents">
                        <div class="space-y-1">
                            <p class="text-muted-foreground">原设备</p>
                            <p class="font-medium">{{ selectedRequest.old_device }}</p>
                        </div>
                        <div class="space-y-1">
                            <p class="text-muted-foreground">新设备</p>
                            <p class="font-medium text-primary">{{ selectedRequest.new_device }}</p>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                        设备变更
                    </span>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:col-span-2 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-0">
                    <p class="hidden text-sm text-muted-foreground sm:block">申请原因</p>
                    <p class="text-sm font-medium sm:mt-1">{{ selectedRequest.reason }}</p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400">
                        申请原因
                    </span>
                </div>
            </div>
            <DialogFooter data-testid="reset-detail-footer" class="sm:border-t sm:pt-4">
                <Button variant="outline" :disabled="decisionActing" @click="showDetailDialog = false">关闭</Button>
                <template v-if="selectedRequest?.status === 'pending'">
                    <Button variant="outline" class="text-red-600" :disabled="isRequestActing(selectedRequest.id)" @click="openDecisionDialog(selectedRequest!, 'reject')">拒绝</Button>
                    <Button :disabled="isRequestActing(selectedRequest.id)" @click="openDecisionDialog(selectedRequest!, 'approve')">通过</Button>
                </template>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 审核确认弹窗 -->
    <Dialog :open="showDecisionDialog" @update:open="closeDecisionDialog">
        <DialogContent class="max-w-[520px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <component :is="decisionAction === 'approve' ? CheckCircle : XCircle" class="w-5 h-5 mr-2" :class="decisionAction === 'approve' ? 'text-green-600' : 'text-red-600'" />
                    {{ decisionTitle }}
                </DialogTitle>
            </DialogHeader>
            <div v-if="decisionTarget" class="space-y-4 text-sm text-muted-foreground sm:flex sm:items-center sm:gap-6 sm:space-y-0">
                <div data-testid="reset-decision-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:flex-1 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-0">
                    <p>{{ decisionMessage }}</p>
                    <p class="mt-3 sm:mt-2">
                        用户 <span class="font-bold text-foreground">{{ decisionTarget.username }}</span>
                        将从 <span class="font-medium text-foreground">{{ decisionTarget.old_device }}</span>
                        切换到 <span class="font-medium text-foreground">{{ decisionTarget.new_device }}</span>。
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        影响范围
                    </span>
                </div>
                <div data-testid="reset-decision-actions" class="flex gap-2 sm:ml-auto sm:shrink-0">
                    <Button variant="outline" :disabled="decisionActing" @click="closeDecisionDialog(false)">取消</Button>
                    <Button :variant="decisionAction === 'reject' ? 'destructive' : 'default'" :disabled="decisionActing" @click="submitDecision">
                        {{ decisionConfirmText }}
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>

    <!-- 帮助弹窗 -->
    <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
        <DialogContent class="max-w-[620px]">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ infoDialog.title }}
                    <span v-if="infoDialog.paged" class="ml-2 text-xs text-muted-foreground font-normal">
                        ({{ infoDialog.currentIndex + 1 }}/{{ infoDialog.content.length }})
                    </span>
                </DialogTitle>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <p class="min-h-[80px] whitespace-pre-line leading-relaxed">
                        {{ infoDialog.content[infoDialog.currentIndex] }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        功能说明
                    </span>
                </div>
                <div v-if="infoDialog.paged && infoDialog.content.length > 1" class="flex items-center justify-between border-t pt-4">
                    <Button v-if="infoDialog.currentIndex > 0" variant="ghost" size="sm" @click="infoDialog.currentIndex--" class="h-8 text-xs">
                        <ChevronLeft class="w-4 h-4 mr-1" /> 上一条
                    </Button>
                    <div v-else></div>
                    <Button v-if="infoDialog.currentIndex < infoDialog.content.length - 1" variant="ghost" size="sm" @click="infoDialog.currentIndex++" class="h-8 text-xs">
                        下一条 <ChevronRight class="w-4 h-4 ml-1" />
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>
