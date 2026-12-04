<script setup lang="ts">
// CardBatchRowItem: one batch in the card list; the whole row opens the batch dialog.
import { computed } from 'vue';
import { Ban, CalendarClock, Eye, MoreHorizontal } from 'lucide-vue-next';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { cardBatchGrantText, type CardBatch } from '@/types/cardBatch';
import { formatDateTime } from '@/utils/formatters';
import CardBatchCounts from './CardBatchCounts.vue';
import CardBatchSourceBadge from './CardBatchSourceBadge.vue';
import { CARD_BATCH_LIST_COLUMNS } from './cardBatchListGrid';

const props = withDefaults(defineProps<{
    batch: CardBatch;
    // False where batches cannot be revoked, such as the agent portal.
    canRevoke?: boolean;
}>(), {
    canRevoke: true,
});

const emit = defineEmits<{
    open: [batch: CardBatch];
    revoke: [batch: CardBatch];
}>();

const grantText = computed(() => cardBatchGrantText(props.batch));
const deadlineText = computed(() => props.batch.expires_at ? formatDateTime(props.batch.expires_at, 'date') : '—');
const handlerText = computed(() => {
    const batch = props.batch;
    if (batch.handler_kind === 'agent') return `游商 ${batch.handler_name || '已删除'}`;
    if (batch.handler_kind === 'operator') return batch.handler_name || '后台';
    return '—';
});
const revocable = computed(() => props.canRevoke && props.batch.counts.revoked < props.batch.counts.total);
</script>

<template>
    <div
        data-testid="card-batch-row"
        role="button"
        tabindex="0"
        class="cursor-pointer px-3 py-2.5 transition-colors hover:bg-muted/30 focus-visible:bg-muted/40 focus-visible:outline-none lg:px-0 lg:py-0"
        @click="emit('open', batch)"
        @keydown.enter="emit('open', batch)"
    >
        <div
            data-testid="card-batch-row-grid"
            :class="['grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1.5 text-sm lg:items-stretch lg:gap-0', CARD_BATCH_LIST_COLUMNS]"
        >
            <div data-testid="card-batch-identity-cell" class="min-w-0 lg:flex lg:flex-col lg:justify-center lg:p-3 lg:py-2">
                <div class="flex min-w-0 items-center gap-2">
                    <p data-testid="card-batch-order-no" class="truncate font-mono text-xs font-semibold text-foreground">{{ batch.order_no }}</p>
                    <!-- Phones have no columns, so the source stays beside the batch number there. -->
                    <CardBatchSourceBadge :source="batch.source" class="lg:hidden" />
                </div>
                <p data-testid="card-batch-subline" class="mt-0.5 truncate text-xs text-muted-foreground">
                    每张 {{ grantText }}<template v-if="batch.remark"> · {{ batch.remark }}</template>
                </p>
            </div>

            <div data-testid="card-batch-source-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <CardBatchSourceBadge :source="batch.source" />
            </div>

            <div data-testid="card-batch-actions-cell" class="col-start-2 row-span-2 row-start-1 flex items-start justify-end lg:order-last lg:col-auto lg:row-auto lg:items-center lg:p-3 lg:py-2" @click.stop @keydown.enter.stop>
                <DropdownMenu>
                    <TooltipDropdownMenuTriggerButton data-testid="card-batch-action-trigger" label="更多操作" class="h-8 w-8 text-muted-foreground hover:text-foreground">
                        <MoreHorizontal class="w-4 h-4" />
                    </TooltipDropdownMenuTriggerButton>
                    <DropdownMenuContent align="end">
                        <DropdownMenuItem data-testid="card-batch-action-open" @click="emit('open', batch)">
                            <Eye class="w-4 h-4 mr-2" /> 查看批次
                        </DropdownMenuItem>
                        <template v-if="revocable">
                            <DropdownMenuSeparator />
                            <DropdownMenuItem data-testid="card-batch-action-revoke" class="text-destructive focus:text-destructive" @click="emit('revoke', batch)">
                                <Ban class="w-4 h-4 mr-2" /> 吊销整批
                            </DropdownMenuItem>
                        </template>
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>

            <div data-testid="card-batch-counts-cell" class="min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <CardBatchCounts :counts="batch.counts" class="lg:justify-center" />
                <p data-testid="card-batch-mobile-summary" class="mt-1 truncate text-xs text-muted-foreground lg:hidden">
                    兑换期限 {{ deadlineText }}<template v-if="batch.handler_kind"> · {{ handlerText }}</template>
                </p>
            </div>

            <div data-testid="card-batch-deadline-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:gap-1 lg:p-3 lg:py-2">
                <CalendarClock class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                <span class="truncate text-xs text-foreground">{{ deadlineText }}</span>
            </div>

            <div data-testid="card-batch-handler-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <span class="truncate text-xs text-muted-foreground">{{ handlerText }}</span>
            </div>

            <div data-testid="card-batch-created-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <span class="truncate text-xs text-muted-foreground">{{ formatDateTime(batch.created_at) }}</span>
            </div>
        </div>
    </div>
</template>
