<script setup lang="ts">
// PushSendRowItem: one send in the send records; the whole row opens its detail. Wide screens put the
// priority in a column of its own; phones keep it in front of the target.
import { computed } from 'vue';
import { Badge } from '@/components/ui/badge';
import { PUSH_PRIORITY_LABELS, pushSkipTotal, pushTargetText, type PushSend } from '@/types/push';
import { formatDateTime } from '@/utils/formatters';
import { PUSH_SEND_COLUMNS } from './cloudListGrids';

const props = defineProps<{
    send: PushSend;
}>();

const emit = defineEmits<{
    open: [send: PushSend];
}>();

const targetText = computed(() => pushTargetText(props.send));
const skipped = computed(() => pushSkipTotal(props.send));
const priorityClass = computed(() => (props.send.priority === 'mandatory' ? 'border-primary/40 text-primary' : 'text-muted-foreground'));
</script>

<template>
    <div
        data-testid="push-send-row"
        role="button"
        tabindex="0"
        class="cursor-pointer px-3 py-2.5 transition-colors hover:bg-muted/30 focus-visible:bg-muted/40 focus-visible:outline-none lg:px-0 lg:py-0"
        @click="emit('open', send)"
        @keydown.enter="emit('open', send)"
    >
        <div
            data-testid="push-send-row-grid"
            :class="['grid grid-cols-1 gap-y-1 text-sm lg:items-stretch', PUSH_SEND_COLUMNS]"
        >
            <div data-testid="push-send-priority-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <Badge data-testid="push-send-priority-wide" variant="outline" :class="['h-5 whitespace-nowrap px-1.5 text-xs', priorityClass]">{{ PUSH_PRIORITY_LABELS[send.priority] }}</Badge>
            </div>

            <div data-testid="push-send-target-cell" class="min-w-0 lg:flex lg:flex-col lg:justify-center lg:p-3 lg:py-2">
                <div class="flex min-w-0 items-center gap-2">
                    <Badge
                        data-testid="push-send-priority"
                        variant="outline"
                        :class="['h-5 shrink-0 whitespace-nowrap px-1.5 text-xs lg:hidden', priorityClass]"
                    >{{ PUSH_PRIORITY_LABELS[send.priority] }}</Badge>
                    <p data-testid="push-send-target" class="truncate text-sm font-semibold text-foreground">{{ targetText }}</p>
                    <!-- 已撤回 is a short flag on the send itself, so it stays beside the target. -->
                    <Badge v-if="send.withdrawn_at" data-testid="push-send-withdrawn" variant="secondary" class="h-5 shrink-0 whitespace-nowrap px-1.5 text-xs">已撤回</Badge>
                </div>
                <p class="mt-0.5 truncate font-mono text-xs tabular-nums text-muted-foreground lg:hidden">{{ formatDateTime(send.created_at) }}</p>
            </div>

            <div data-testid="push-send-content-cell" class="min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <p data-testid="push-send-content" class="truncate text-xs text-muted-foreground">{{ send.content }}</p>
            </div>

            <div data-testid="push-send-counts-cell" class="min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <p data-testid="push-send-counts" class="hidden truncate text-xs tabular-nums text-muted-foreground sm:block">
                    目标 <span class="font-semibold text-foreground">{{ send.target_count }}</span> 人 · 已挂 {{ send.queued_count }} · 已看 {{ send.seen_count }} · 跳过 {{ skipped }}
                </p>
                <p data-testid="push-send-counts-short" class="truncate text-xs tabular-nums text-muted-foreground sm:hidden">
                    挂 {{ send.queued_count }} · 看 {{ send.seen_count }} · 跳 {{ skipped }}
                </p>
            </div>

            <div data-testid="push-send-created-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <span class="truncate font-mono text-xs tabular-nums text-muted-foreground">{{ formatDateTime(send.created_at) }}</span>
            </div>
        </div>
    </div>
</template>
