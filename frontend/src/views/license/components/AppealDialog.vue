<script setup lang="ts">
// AppealDialog: one appeal with what its enforcement was judged on and who took each step, and the
// step its stage allows. Agents accept and send results; only the owner decides.
import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { useClipboard } from '@vueuse/core';
import { CheckCircle2, Copy, Loader2, X, XCircle } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { cn } from '@/lib/utils';
import {
    APPEAL_STAGE_LABELS, APPEAL_VERDICT_LABELS, RISK_SIGNAL_LABELS,
    type AppealDetail, type AppealPortal, type AppealStage, type AppealVerdict,
} from '@/types/appeal';
import { ENFORCEMENT_ACTION_LABELS, endUserDisplayName } from '@/types/endUser';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import { focusDetailDialog } from './detailDialogClass';

const props = defineProps<{
    // The appeal to show; empty closes the dialog.
    code: string;
    portal: AppealPortal;
}>();

const emit = defineEmits<{
    close: [];
    changed: [];
}>();

const router = useRouter();
const toast = useToast();
const { copy } = useClipboard();
const detail = ref<AppealDetail | null>(null);

const STAGE_BADGE_CLASSES: Record<AppealStage, string> = {
    accept: 'border-transparent bg-warning/15 text-warning',
    resolve: 'border-transparent bg-primary/15 text-primary',
    reply: 'border-primary/30 bg-primary/10 text-primary',
    done: 'border-border/70 bg-muted/40 text-muted-foreground',
};
const loadError = ref('');
const notFound = ref(false);
const submitting = ref(false);
const confirming = ref<AppealVerdict | null>(null);

async function load() {
    const code = props.code;
    loadError.value = '';
    notFound.value = false;
    try {
        const response = await api.get<AppealDetail>(`${props.portal.apiBase}/${encodeURIComponent(code)}`);
        if (code === props.code) detail.value = response.data;
    } catch (err: unknown) {
        if (code !== props.code) return;
        if (getErrorStatus(err) === 404) notFound.value = true;
        else loadError.value = getErrorMessage(err, '申诉暂时读不到，请稍后再试');
    }
}

watch(() => props.code, (code) => {
    detail.value = null;
    confirming.value = null;
    if (code) void load();
}, { immediate: true });

// Each step answers the appeal as it now stands; one somebody else just moved is read again.
async function step(path: string, body: object | undefined, done: string) {
    if (!detail.value) return;
    submitting.value = true;
    try {
        const response = await api.post<AppealDetail>(`${props.portal.apiBase}/${encodeURIComponent(detail.value.code)}/${path}`, body ?? {});
        detail.value = response.data;
        toast.success(done);
        emit('changed');
    } catch (err: unknown) {
        if (getErrorStatus(err) === 409) {
            toast.warning(getErrorMessage(err, '这条申诉刚被处理过，已刷新'));
            await load();
            emit('changed');
        } else {
            toast.error(getErrorMessage(err, '操作失败，请稍后重试'));
        }
    } finally {
        submitting.value = false;
        confirming.value = null;
    }
}

const userName = computed(() => (detail.value?.user ? endUserDisplayName(detail.value.user) : '已注销的用户'));
const steps = computed(() => {
    const value = detail.value;
    if (!value) return [];
    const line = (at: string | null, by: string) => (at ? `${formatDateTime(at)} · ${by || '—'}` : '—');
    return [
        { key: 'accept', label: '受理', value: line(value.accepted_at, value.accepted_by), empty: !value.accepted_at },
        { key: 'resolve', label: '裁决', value: value.resolved_at ? `${APPEAL_VERDICT_LABELS[value.verdict as AppealVerdict] ?? '—'} · ${line(value.resolved_at, value.resolved_by)}` : '—', empty: !value.resolved_at },
        { key: 'reply', label: '回复', value: line(value.replied_at, value.replied_by), empty: !value.replied_at },
    ];
});

async function copyAppealCode() {
    const value = detail.value?.code ?? props.code;
    if (!value) return;
    await copy(value);
    toast.success('已复制申诉号');
}

const confirmCopy = computed(() => confirming.value === 'approved'
    ? { title: '通过申诉', button: '通过', notice: '会解除这条处置，快照里的信号不再扣分。', short: '解除处置，信号不再扣分。' }
    : { title: '驳回申诉', button: '驳回', notice: '驳回即终局，用户不能再申诉这一条。', short: '驳回即终局，不能再申诉。' });

function openUser() {
    const user = detail.value?.user;
    if (user) void router.push({ path: props.portal.usersPath, query: { user: user.id } });
}
</script>

<template>
    <Dialog :open="Boolean(code)" @update:open="open => { if (!open && !submitting) emit('close'); }">
        <DialogContent data-testid="appeal-dialog" :show-close="false" class="max-w-[740px] gap-4 outline-none sm:p-6" @open-auto-focus="focusDetailDialog">
            <div class="flex min-w-0 items-start gap-2 border-b border-border/60 pb-3">
                <div class="min-w-0 flex-1">
                    <div class="flex min-w-0 items-center gap-1.5">
                        <DialogTitle data-testid="appeal-dialog-code" class="font-mono text-base font-bold tabular-nums">{{ detail?.code ?? code }}</DialogTitle>
                        <TooltipButton
                            label="复制申诉号"
                            variant="ghost"
                            size="icon"
                            class="h-6 w-6 shrink-0 text-muted-foreground hover:text-foreground"
                            @click="copyAppealCode"
                        >
                            <Copy class="h-3.5 w-3.5" />
                        </TooltipButton>
                        <Badge v-if="detail" data-testid="appeal-dialog-stage" variant="outline" :class="cn('h-5 shrink-0 text-[10px] shadow-none', STAGE_BADGE_CLASSES[detail.stage])">
                            {{ APPEAL_STAGE_LABELS[detail.stage] }}
                        </Badge>
                    </div>
                    <DialogDescription as="div" class="mt-0.5 flex items-center gap-1.5 truncate text-xs text-muted-foreground">
                        <template v-if="detail?.user">
                            <span>申诉用户</span>
                            <button type="button" data-testid="appeal-dialog-user" class="font-medium text-primary hover:underline" @click="openUser">{{ userName }}</button>
                        </template>
                        <span v-else>{{ detail ? userName : '申诉详情' }}</span>
                    </DialogDescription>
                </div>
                <TooltipButton data-testid="appeal-dialog-close" label="关闭" variant="ghost" size="icon" class="h-8 w-8 shrink-0 text-muted-foreground" @click="emit('close')">
                    <X class="h-4 w-4" />
                </TooltipButton>
            </div>

            <ListLoadingState v-if="!detail && !loadError && !notFound" />
            <ListErrorState v-else-if="notFound" title="申诉不存在" message="这条申诉不存在，或不归你处理" action-label="关闭" @retry="emit('close')" />
            <ListErrorState v-else-if="!detail" title="申诉暂时读不到" :message="loadError" @retry="load" />
            <div v-else data-testid="appeal-dialog-body" class="max-h-[64vh] space-y-3 overflow-y-auto">
                <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <section class="flex flex-col rounded-md border border-border/60 bg-muted/15">
                        <div class="flex items-center justify-between gap-2 border-b border-border/50 px-3 py-2">
                            <h3 class="text-xs font-medium text-muted-foreground">申诉陈述</h3>
                            <span class="font-mono text-[11px] tabular-nums text-muted-foreground/75">{{ formatDateTime(detail.submitted_at) }}</span>
                        </div>
                        <div class="flex-1 p-3">
                            <p data-testid="appeal-dialog-reason" class="whitespace-pre-wrap break-words text-sm leading-relaxed text-foreground">{{ detail.reason }}</p>
                        </div>
                    </section>
                    <section class="rounded-md border border-border/60 bg-muted/15">
                        <div class="flex items-center justify-between gap-2 border-b border-border/50 px-3 py-2">
                            <h3 class="text-xs font-medium text-muted-foreground">处理经过</h3>
                            <Badge
                                v-if="detail.verdict"
                                variant="outline"
                                :class="['h-4 px-1.5 text-[10px]', detail.verdict === 'approved' ? 'border-transparent bg-success/15 text-success' : 'border-border/70 text-muted-foreground']"
                            >{{ APPEAL_VERDICT_LABELS[detail.verdict as AppealVerdict] }}</Badge>
                        </div>
                        <dl class="divide-y divide-border/50">
                            <div v-for="item in steps" :key="item.key" class="flex items-center justify-between gap-3 px-3 py-2 text-xs">
                                <dt class="shrink-0 text-muted-foreground">{{ item.label }}</dt>
                                <dd
                                    :data-testid="`appeal-dialog-step-${item.key}`"
                                    :class="cn('min-w-0 truncate text-right font-mono tabular-nums', item.empty ? 'text-muted-foreground/55' : 'text-foreground')"
                                >{{ item.value }}</dd>
                            </div>
                        </dl>
                    </section>
                </div>

                <section data-testid="appeal-dialog-evidence" class="rounded-md border border-border/60 bg-muted/15">
                    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border/50 px-3 py-2">
                        <h3 class="text-xs font-medium text-muted-foreground">处置依据</h3>
                        <p class="text-xs text-foreground">
                            {{ ENFORCEMENT_ACTION_LABELS[detail.action] || detail.action || '—' }}
                            <span class="text-muted-foreground"> · <span class="font-mono tabular-nums">{{ detail.record_at ? formatDateTime(detail.record_at) : '—' }}</span> · 处置时信誉分 </span>
                            <span data-testid="appeal-dialog-score" class="font-mono font-semibold tabular-nums">{{ detail.score_then }}</span>
                        </p>
                    </div>
                    <p v-if="detail.signals.length === 0" class="px-3 py-3 text-xs text-muted-foreground/65">快照里没有扣分的信号</p>
                    <ul v-else class="divide-y divide-border/50">
                        <li v-for="signal in detail.signals" :key="signal.signal_id" data-testid="appeal-dialog-signal" class="flex items-center justify-between gap-2 px-3 py-2 text-xs">
                            <span class="min-w-0 truncate text-foreground">{{ RISK_SIGNAL_LABELS[signal.type] || signal.type }}<span class="font-mono tabular-nums text-muted-foreground"> · {{ formatDateTime(signal.occurred_at) }}</span></span>
                            <span class="flex shrink-0 items-center gap-2">
                                <span :class="cn('font-mono tabular-nums', signal.overturned ? 'line-through text-muted-foreground/60' : 'text-destructive')">-{{ signal.deducted }}</span>
                                <Badge v-if="signal.overturned" variant="outline" class="h-5 border-border/70 text-[10px] text-muted-foreground">已推翻</Badge>
                            </span>
                        </li>
                    </ul>
                </section>
            </div>

            <DialogFooter v-if="detail && detail.stage !== 'done'" class="border-t border-border/50 pt-3">
                <Button v-if="detail.stage === 'accept'" data-testid="appeal-accept" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="step('accept', undefined, '已受理')">
                    <Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />受理
                </Button>
                <template v-else-if="detail.stage === 'resolve' && portal.resolve">
                    <Button data-testid="appeal-reject" variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="confirming = 'rejected'">驳回</Button>
                    <Button data-testid="appeal-approve" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="confirming = 'approved'">通过</Button>
                </template>
                <p v-else-if="detail.stage === 'resolve'" data-testid="appeal-waiting-owner" class="text-xs text-muted-foreground">等会长裁决</p>
                <Button v-else-if="detail.stage === 'reply'" data-testid="appeal-reply" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="step('reply', undefined, '结果已发给用户')">
                    <Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />发送结果
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <ActionConfirmDialog
        :open="confirming !== null"
        :title="confirmCopy.title"
        :description="detail ? `申诉 ${detail.code} · ${userName}` : ''"
        :confirm-text="confirmCopy.button"
        :confirm-variant="confirming === 'rejected' ? 'destructive' : 'default'"
        :icon="confirming === 'rejected' ? XCircle : CheckCircle2"
        :icon-class="cn(confirming === 'rejected' ? 'text-destructive' : 'text-primary')"
        :notice="confirmCopy.notice"
        :notice-short="confirmCopy.short"
        :is-processing="submitting"
        data-test-id="appeal-confirm"
        @update:open="open => { if (!open && !submitting) confirming = null; }"
        @confirm="confirming && step('resolve', { verdict: confirming }, confirming === 'approved' ? '已通过' : '已驳回')"
    />
</template>
