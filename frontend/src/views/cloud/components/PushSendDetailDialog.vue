<script setup lang="ts">
// PushSendDetailDialog: one send in full, what it reached and why the rest was skipped; what nobody
// has seen yet can be withdrawn from here.
import { computed, ref, watch } from 'vue';
import { MessageSquareText, Undo2, X } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { PUSH_PRIORITY_LABELS, pushSkipReasons, pushSkipTotal, pushTargetText, type PushSend } from '@/types/push';
import { getErrorMessage } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import { focusDetailDialog } from '@/views/license/components/detailDialogClass';

const props = defineProps<{
    // The send to show; empty closes the dialog.
    sendId: string;
}>();

const emit = defineEmits<{
    close: [];
    withdrawn: [sendId: string];
}>();

const toast = useToast();
const send = ref<PushSend | null>(null);
const loadError = ref('');
const confirming = ref(false);
const withdrawing = ref(false);

const unseen = computed(() => send.value ? Math.max(send.value.queued_count - send.value.seen_count, 0) : 0);
const canWithdraw = computed(() => Boolean(send.value && !send.value.withdrawn_at && unseen.value > 0));
const skipReasons = computed(() => send.value ? pushSkipReasons(send.value).filter(item => item.count > 0) : []);
const stats = computed(() => send.value ? [
    { key: 'target', label: '目标', value: send.value.target_count },
    { key: 'queued', label: '已挂', value: send.value.queued_count },
    { key: 'seen', label: '已看', value: send.value.seen_count },
    { key: 'skipped', label: '跳过', value: pushSkipTotal(send.value) },
] : []);

async function load() {
    const id = props.sendId;
    if (!id) return;
    loadError.value = '';
    try {
        const response = await api.get(`/cloud/pushes/${encodeURIComponent(id)}`);
        if (props.sendId === id) send.value = response.data;
    } catch (err: unknown) {
        if (props.sendId === id) loadError.value = getErrorMessage(err, '这次发送暂时读不到');
    }
}

watch(() => props.sendId, id => {
    send.value = null;
    confirming.value = false;
    if (id) void load();
}, { immediate: true });

async function withdraw() {
    if (!send.value || withdrawing.value) return;
    withdrawing.value = true;
    try {
        const response = await api.post(`/cloud/pushes/${encodeURIComponent(send.value.send_id)}/withdraw`);
        toast.success(`已撤回 ${response.data.withdrawn ?? 0} 条`);
        confirming.value = false;
        emit('withdrawn', send.value.send_id);
        await load();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '撤回失败，请稍后再试'));
    } finally {
        withdrawing.value = false;
    }
}
</script>

<template>
    <Dialog :open="Boolean(sendId)" @update:open="open => { if (!open) emit('close'); }">
        <DialogContent data-testid="push-send-detail-dialog" :show-close="false" class="max-w-[580px] gap-4 outline-none sm:p-6" @open-auto-focus="focusDetailDialog">
            <div data-testid="push-send-detail-header" class="flex min-w-0 items-start gap-3 border-b border-border/60 pb-3">
                <MessageSquareText class="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                <div class="min-w-0 flex-1">
                    <DialogTitle class="flex min-w-0 items-center gap-2 text-base font-semibold">
                        <span class="truncate">{{ send ? pushTargetText(send) : '发送详情' }}</span>
                        <Badge v-if="send?.withdrawn_at" data-testid="push-send-detail-withdrawn" variant="secondary" class="h-5 shrink-0 whitespace-nowrap px-1.5 text-[10px]">已撤回</Badge>
                    </DialogTitle>
                    <DialogDescription data-testid="push-send-detail-meta" class="mt-1 truncate text-xs tabular-nums">
                        <template v-if="send"><span class="font-mono">{{ formatDateTime(send.created_at) }}</span> · {{ PUSH_PRIORITY_LABELS[send.priority] }}<template v-if="send.sender_name"> · {{ send.sender_name }} 发送</template></template>
                        <template v-else>发送详情</template>
                    </DialogDescription>
                </div>
                <TooltipButton data-testid="push-send-detail-close" label="关闭" variant="ghost" size="icon" class="h-8 w-8 shrink-0 text-muted-foreground hover:text-foreground" @click="emit('close')">
                    <X class="w-4 h-4" />
                </TooltipButton>
            </div>

            <ListErrorState v-if="loadError && !send" title="这次发送暂时不可用" :message="loadError" @retry="load" />
            <ListLoadingState v-else-if="!send" />
            <template v-else>
                <div class="rounded-md border border-border/60 bg-muted/15">
                    <div class="border-b border-border/50 px-3 py-1.5 text-[11px] font-medium text-muted-foreground">消息内容</div>
                    <p data-testid="push-send-detail-content" class="max-h-60 overflow-y-auto whitespace-pre-wrap break-words p-3 text-sm leading-relaxed text-foreground">{{ send.content }}</p>
                </div>
                <div data-testid="push-send-detail-stats" class="grid grid-cols-4 gap-2">
                    <div v-for="item in stats" :key="item.key" class="rounded-md border border-border/60 bg-muted/15 px-3 py-2 text-center">
                        <p class="text-[11px] font-medium text-muted-foreground">{{ item.label }}</p>
                        <p :data-testid="`push-send-detail-${item.key}`" class="mt-0.5 font-mono text-base font-semibold tabular-nums text-foreground">{{ item.value }}</p>
                    </div>
                </div>
                <p v-if="skipReasons.length" data-testid="push-send-detail-skips" class="text-xs tabular-nums text-muted-foreground">
                    跳过的原因：<template v-for="(item, index) in skipReasons" :key="item.key"><template v-if="index > 0"> · </template>{{ item.label }} {{ item.count }}</template>
                </p>
                <p v-if="send.withdrawn_at" class="text-xs tabular-nums text-muted-foreground"><span class="font-mono">{{ formatDateTime(send.withdrawn_at) }}</span> 撤回，还没看的已经撤掉</p>
                <div v-if="canWithdraw" class="flex justify-end border-t border-border/50 pt-3">
                    <Button data-testid="push-send-detail-withdraw" variant="outline" class="h-9 text-destructive hover:text-destructive sm:h-8" @click="confirming = true">
                        <Undo2 class="w-3.5 h-3.5 mr-1.5" /> 撤回
                    </Button>
                </div>
            </template>
        </DialogContent>
    </Dialog>

    <ActionConfirmDialog
        :open="confirming"
        title="撤回这次发送"
        :description="send ? pushTargetText(send) : ''"
        :notice="`还没看的 ${unseen} 条当场撤掉，已经看过的收不回。`"
        notice-short="没看的撤掉，看过的收不回"
        confirm-text="撤回"
        confirm-variant="destructive"
        :icon="Undo2"
        icon-class="text-destructive"
        :is-processing="withdrawing"
        data-test-id="push-send-withdraw"
        @update:open="open => { if (!open && !withdrawing) confirming = false; }"
        @confirm="withdraw"
    />
</template>
