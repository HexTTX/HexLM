<script setup lang="ts">
// PushSendDialog: sends an in-client message to one identity or to everyone a status and mode
// filter matches. From a user profile the identity is fixed and the tabs are left out.
import { computed, ref, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Loader2, MessageSquarePlus, Search } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Textarea } from '@/components/ui/textarea';
import { useToast } from '@/composables/useToast';
import { compactTabsListClass, compactTabsTriggerClass } from '@/layout/pageActions';
import api from '@/lib/axios';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { END_USER_MODE_LABELS, END_USER_SEARCH_FIELDS, endUserDisplayName, type EndUserListItem, type EndUserSearchField } from '@/types/endUser';
import {
    PUSH_CONTENT_MAX,
    PUSH_MODE_FILTERS,
    PUSH_PRIORITY_LABELS,
    PUSH_STATUS_FILTERS,
    pushSkipTotal,
    type PushPriority,
    type PushSend,
    type PushSendCounts,
    type PushStatusFilter,
} from '@/types/push';
import { getErrorMessage } from '@/utils/errors';

const SEARCH_LIMIT = 5;
// Select values cannot be empty, so the "all" choices travel under a placeholder value.
const ALL = 'all';

const props = defineProps<{
    open: boolean;
    appId: string | null;
    // The identity the message goes to when opened from a user profile; the target is then fixed.
    user?: EndUserListItem | null;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    sent: [send: PushSend];
}>();

const toast = useToast();
const target = ref<'one' | 'filter'>('one');
const field = ref<EndUserSearchField>('user_name');
const keyword = ref('');
const results = ref<EndUserListItem[] | null>(null);
const searching = ref(false);
const selected = ref<EndUserListItem | null>(null);
const status = ref<string>(ALL);
const mode = ref<string>(ALL);
const priority = ref<PushPriority>('mandatory');
const content = ref('');
const preview = ref<PushSendCounts | null>(null);
const previewFailed = ref(false);
const submitting = ref(false);

const locked = computed(() => Boolean(props.user));
const recipient = computed(() => props.user ?? selected.value);
const fieldPlaceholder = computed(() => END_USER_SEARCH_FIELDS.find(item => item.value === field.value)?.placeholder ?? '');
const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];
const selectClass = ['app-control-panel h-9 w-full sm:h-8', dialogSelectTriggerClass];

watch(() => props.open, open => {
    if (!open) return;
    target.value = 'one';
    field.value = 'user_name';
    keyword.value = '';
    results.value = null;
    selected.value = null;
    status.value = ALL;
    mode.value = ALL;
    priority.value = 'mandatory';
    content.value = '';
    preview.value = null;
    previewFailed.value = false;
}, { immediate: true });

// Focus opens on the first field: the search field picker, or the class when the person is fixed.
function focusFirstField(event: Event) {
    event.preventDefault();
    const first = locked.value ? 'push-send-priority' : 'push-send-field';
    document.querySelector<HTMLElement>(`[data-testid="${first}"]`)?.focus();
}

async function search() {
    const text = keyword.value.trim();
    if (!text || !props.appId || searching.value) return;
    searching.value = true;
    try {
        const response = await api.get('/license/users', { params: { app_id: props.appId, field: field.value, keyword: text, page: 1, page_size: SEARCH_LIMIT } });
        results.value = response.data.items || [];
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '查找用户失败，请稍后再试'));
    } finally {
        searching.value = false;
    }
}

function choose(user: EndUserListItem) {
    selected.value = user;
    results.value = null;
}

function filterBody() {
    return {
        app_id: props.appId,
        status: status.value === ALL ? '' : status.value as PushStatusFilter,
        mode: mode.value === ALL ? '' : mode.value,
        priority: priority.value,
    };
}

// The expected reach of a filtered send follows the filter and the class as they change.
const refreshPreview = useDebounceFn(async () => {
    if (!props.open || locked.value || target.value !== 'filter' || !props.appId) return;
    try {
        const response = await api.post('/cloud/pushes/preview', filterBody());
        preview.value = response.data;
        previewFailed.value = false;
    } catch {
        preview.value = null;
        previewFailed.value = true;
    }
}, 250);

watch([target, status, mode, priority, () => props.open], () => {
    void refreshPreview();
});

async function submit() {
    if (submitting.value || !props.appId) return;
    const body: Record<string, unknown> = target.value === 'filter' && !locked.value
        ? filterBody()
        : { app_id: props.appId, end_user_id: recipient.value?.id, priority: priority.value };
    if (!body.end_user_id && !(target.value === 'filter' && !locked.value)) {
        toast.warning('先选一个人');
        return;
    }
    if (!content.value.trim()) {
        toast.warning('正文不能为空');
        return;
    }
    body.content = content.value;
    submitting.value = true;
    try {
        const response = await api.post('/cloud/pushes', body);
        const send = response.data as PushSend;
        toast.success(send.end_user_id ? '已发送' : `已发给 ${send.queued_count} 人，跳过 ${pushSkipTotal(send)} 人`);
        emit('sent', send);
        emit('update:open', false);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '发送失败，请稍后再试'));
    } finally {
        submitting.value = false;
    }
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="push-send-dialog" :show-close="false" class="max-w-[620px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirstField">
            <DialogHeaderRow test-id="push-send" :icon="MessageSquarePlus" title="新建消息" description="挂在用户名下，他下次上线时带过去">
                <span v-if="user" data-testid="push-send-name" class="ml-2 text-sm font-normal text-muted-foreground">{{ endUserDisplayName(user) }}</span>
            </DialogHeaderRow>
            <div data-testid="push-send-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <Tabs v-if="!locked" v-model="target">
                    <TabsList data-testid="push-send-tabs" :class="compactTabsListClass()">
                        <TabsTrigger value="one" data-testid="push-send-tab-one" :class="compactTabsTriggerClass">单个用户</TabsTrigger>
                        <TabsTrigger value="filter" data-testid="push-send-tab-filter" :class="compactTabsTriggerClass">条件群发</TabsTrigger>
                    </TabsList>
                </Tabs>

                <template v-if="!locked && target === 'one'">
                    <div v-if="selected" data-testid="push-send-selected" class="flex h-9 items-center justify-between gap-2 rounded-md border border-border/70 px-3 text-sm sm:h-8">
                        <span class="min-w-0 truncate">{{ endUserDisplayName(selected) }}<span class="ml-2 text-xs text-muted-foreground">{{ END_USER_MODE_LABELS[selected.mode] }}</span></span>
                        <button type="button" data-testid="push-send-change" class="shrink-0 text-xs text-primary hover:underline" @click="selected = null">换一个</button>
                    </div>
                    <div v-else class="space-y-1.5">
                        <Label id="push-send-find-label" for="push-send-keyword" class="block text-xs font-medium text-muted-foreground">发给谁</Label>
                        <div class="grid grid-cols-[96px_minmax(0,1fr)_auto] gap-2">
                            <Select v-model="field">
                                <SelectTrigger data-testid="push-send-field" :class="selectClass" aria-label="查找字段">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="item in END_USER_SEARCH_FIELDS" :key="item.value" :value="item.value">{{ item.label }}</SelectItem>
                                </SelectContent>
                            </Select>
                            <Input
                                id="push-send-keyword"
                                v-model="keyword"
                                data-testid="push-send-keyword"
                                :placeholder="fieldPlaceholder"
                                :class="inputClass"
                                @keydown.enter.prevent="search"
                            />
                            <Button data-testid="push-send-search" variant="outline" class="h-9 px-3 sm:h-8" :disabled="searching || !keyword.trim()" @click="search">
                                <Loader2 v-if="searching" class="h-3.5 w-3.5 animate-spin" />
                                <Search v-else class="h-3.5 w-3.5" />
                                <span class="sr-only">查找</span>
                            </Button>
                        </div>
                        <p v-if="results && results.length === 0" data-testid="push-send-no-result" class="text-xs text-muted-foreground">没有找到这个人</p>
                        <ul v-else-if="results" class="divide-y rounded-md border border-border/70">
                            <li v-for="item in results" :key="item.id">
                                <button type="button" data-testid="push-send-result" class="flex w-full items-center justify-between gap-2 px-3 py-2 text-left text-sm hover:bg-muted/40" @click="choose(item)">
                                    <span class="min-w-0 truncate">{{ endUserDisplayName(item) }}</span>
                                    <span class="shrink-0 text-xs text-muted-foreground">{{ END_USER_MODE_LABELS[item.mode] }}</span>
                                </button>
                            </li>
                        </ul>
                    </div>
                </template>

                <div v-if="!locked && target === 'filter'" class="space-y-1.5">
                    <div class="grid gap-3 sm:grid-cols-2">
                        <div class="space-y-1.5">
                            <Label id="push-send-status-label" class="block text-xs font-medium text-muted-foreground">权益状态</Label>
                            <Select v-model="status">
                                <SelectTrigger data-testid="push-send-status" :class="selectClass" aria-labelledby="push-send-status-label">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="item in PUSH_STATUS_FILTERS" :key="item.value || ALL" :value="item.value || ALL">{{ item.label }}</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <div class="space-y-1.5">
                            <Label id="push-send-mode-label" class="block text-xs font-medium text-muted-foreground">登录方式</Label>
                            <Select v-model="mode">
                                <SelectTrigger data-testid="push-send-mode" :class="selectClass" aria-labelledby="push-send-mode-label">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="item in PUSH_MODE_FILTERS" :key="item.value || ALL" :value="item.value || ALL">{{ item.label }}</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                    </div>
                    <p data-testid="push-send-preview" class="text-xs text-muted-foreground">
                        <template v-if="preview">
                            <span class="hidden sm:inline">将发给 <span class="font-bold text-foreground">{{ preview.target_count }}</span> 人，其中约 {{ pushSkipTotal(preview) }} 人会被跳过；人工冻结的人登不进来，一律跳过</span>
                            <span class="sm:hidden">发给 {{ preview.target_count }} 人，约跳过 {{ pushSkipTotal(preview) }} 人</span>
                        </template>
                        <template v-else-if="previewFailed">人数暂时算不出来</template>
                        <template v-else>正在计算人数…</template>
                    </p>
                </div>

                <div class="space-y-1.5">
                    <Label id="push-send-priority-label" class="block text-xs font-medium text-muted-foreground">类别</Label>
                    <div class="grid gap-x-3 gap-y-1 sm:grid-cols-2 sm:items-center">
                        <Select v-model="priority">
                            <SelectTrigger id="push-send-priority" data-testid="push-send-priority" :class="selectClass" aria-labelledby="push-send-priority-label">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem v-for="(label, value) in PUSH_PRIORITY_LABELS" :key="value" :value="value">{{ label }}</SelectItem>
                            </SelectContent>
                        </Select>
                        <p data-testid="push-send-priority-hint" class="text-[10px] text-muted-foreground">
                            <span class="hidden sm:inline">通知不受本人关营销与每天 1 条营销的限制，营销受</span>
                            <span class="sm:hidden">营销受本人开关与每天 1 条的限制</span>
                        </p>
                    </div>
                </div>

                <div class="space-y-1.5">
                    <div class="flex items-center justify-between gap-2">
                        <Label for="push-send-content" class="block text-xs font-medium text-muted-foreground">正文</Label>
                        <span data-testid="push-send-count" class="font-mono text-[10px] tabular-nums text-muted-foreground">{{ content.length }} / {{ PUSH_CONTENT_MAX }}</span>
                    </div>
                    <Textarea
                        id="push-send-content"
                        v-model="content"
                        data-testid="push-send-content"
                        rows="5"
                        :maxlength="PUSH_CONTENT_MAX"
                        placeholder="纯文本，客户端原样显示"
                        :class="['app-control-panel min-h-28 w-full text-sm', dialogTextareaClass]"
                    />
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="push-send-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting || !appId" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    发送
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
