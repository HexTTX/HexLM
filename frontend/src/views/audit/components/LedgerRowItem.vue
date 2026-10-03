<script setup lang="ts">
// LedgerRowItem: one sum of money in the sales ledger, a receipt in or a refund out. The row opens
// the order it belongs to.
import { computed } from 'vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { ORDER_SOURCE_FILTERS } from '@/types/order';
import { LEDGER_KIND_LABELS, ledgerChannelWords, ledgerReference, signedFen, type LedgerEntry } from '@/types/salesLedger';
import { formatDateTime } from '@/utils/formatters';

const props = defineProps<{
    item: LedgerEntry;
}>();

const emit = defineEmits<{
    open: [item: LedgerEntry];
}>();

const source = computed(() => ORDER_SOURCE_FILTERS.find(option => option.value === props.item.source)?.label ?? props.item.source);
const reference = computed(() => ledgerReference(props.item));
</script>

<template>
    <div data-testid="ledger-row" :data-kind="item.kind" class="flex items-center gap-3 px-3 py-2.5">
        <div class="min-w-0 flex-1 space-y-1">
            <div class="flex min-w-0 items-center gap-2">
                <Badge data-testid="ledger-kind" variant="outline" class="h-5 shrink-0 border-border/70 px-1.5 text-[10px] font-normal text-muted-foreground shadow-none">
                    {{ LEDGER_KIND_LABELS[item.kind] }}
                </Badge>
                <span data-testid="ledger-item" class="min-w-0 truncate text-sm font-medium text-foreground">{{ item.item_words }}</span>
                <span data-testid="ledger-amount" class="ml-auto shrink-0 font-mono text-sm text-foreground">{{ signedFen(item.amount_minor) }}</span>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="ledger-at" class="shrink-0">{{ formatDateTime(item.at) }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="ledger-app" class="max-w-[25%] shrink-0 truncate">{{ item.app_name }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="ledger-order" class="shrink-0 font-mono">{{ item.order_code }}</span>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <span data-testid="ledger-source" class="shrink-0 max-sm:hidden">{{ source }}</span>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <span data-testid="ledger-channel" class="shrink-0 max-sm:hidden">{{ ledgerChannelWords(item) }}</span>
                <template v-if="reference">
                    <span aria-hidden="true" class="max-md:hidden">·</span>
                    <span data-testid="ledger-reference" class="min-w-0 truncate font-mono max-md:hidden">{{ reference }}</span>
                </template>
                <template v-if="item.refund_reason">
                    <span aria-hidden="true" class="max-lg:hidden">·</span>
                    <HoverTooltip :content="item.refund_reason">
                        <span data-testid="ledger-reason" class="min-w-0 truncate max-lg:hidden">{{ item.refund_reason }}</span>
                    </HoverTooltip>
                </template>
            </div>
        </div>
        <Button data-testid="ledger-open" variant="outline" size="sm" class="h-8 shrink-0 px-3 text-xs" @click="emit('open', item)">查看</Button>
    </div>
</template>
