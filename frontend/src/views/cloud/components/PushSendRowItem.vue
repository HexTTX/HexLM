<script setup lang="ts">
// PushSendRowItem: one send in the send records; the whole row opens its detail.
import { computed } from 'vue';
import { Badge } from '@/components/ui/badge';
import { PUSH_PRIORITY_LABELS, pushSkipTotal, pushTargetText, type PushSend } from '@/types/push';
import { formatDateTime } from '@/utils/formatters';

const props = defineProps<{
    send: PushSend;
}>();

const emit = defineEmits<{
    open: [send: PushSend];
}>();

const targetText = computed(() => pushTargetText(props.send));
const skipped = computed(() => pushSkipTotal(props.send));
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
            class="grid grid-cols-1 gap-y-1 text-sm lg:grid-cols-[minmax(200px,1fr)_minmax(240px,1.6fr)_minmax(250px,1fr)_130px] lg:items-stretch lg:divide-x lg:divide-border/60"
        >
            <div data-testid="push-send-target-cell" class="min-w-0 lg:flex lg:flex-col lg:justify-center lg:p-3 lg:py-2">
                <div class="flex min-w-0 items-center gap-2">
                    <Badge
                        data-testid="push-send-priority"
                        variant="outline"
                        :class="['h-5 shrink-0 px-1.5 text-[10px]', send.priority === 'mandatory' ? 'border-primary/40 text-primary' : 'text-muted-foreground']"
                    >{{ PUSH_PRIORITY_LABELS[send.priority] }}</Badge>
                    <p data-testid="push-send-target" class="truncate text-sm font-semibold text-foreground">{{ targetText }}</p>
                    <Badge v-if="send.withdrawn_at" data-testid="push-send-withdrawn" variant="secondary" class="h-5 shrink-0 px-1.5 text-[10px]">已撤回</Badge>
                </div>
                <p class="mt-0.5 truncate text-xs text-muted-foreground lg:hidden">{{ formatDateTime(send.created_at) }}</p>
            </div>

            <div data-testid="push-send-content-cell" class="min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <p data-testid="push-send-content" class="truncate text-xs text-muted-foreground">{{ send.content }}</p>
            </div>

            <div data-testid="push-send-counts-cell" class="min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <p data-testid="push-send-counts" class="hidden truncate text-xs text-muted-foreground sm:block">
                    目标 <span class="font-semibold text-foreground">{{ send.target_count }}</span> 人 · 已挂 {{ send.queued_count }} · 已看 {{ send.seen_count }} · 跳过 {{ skipped }}
                </p>
                <p data-testid="push-send-counts-short" class="truncate text-xs text-muted-foreground sm:hidden">
                    挂 {{ send.queued_count }} · 看 {{ send.seen_count }} · 跳 {{ skipped }}
                </p>
            </div>

            <div data-testid="push-send-created-cell" class="hidden min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <span class="truncate text-xs text-muted-foreground">{{ formatDateTime(send.created_at) }}</span>
            </div>
        </div>
    </div>
</template>
