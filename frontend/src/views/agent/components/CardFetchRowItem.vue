<script setup lang="ts">
// CardFetchRowItem: one time an agent fetched card numbers; the whole row opens the batch of that
// supply order on the card page.
import { ChevronRight } from 'lucide-vue-next';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import type { CardFetchRecord } from '@/types';
import { formatDateTime } from '@/utils/formatters';

defineProps<{
    record: CardFetchRecord;
}>();

const emit = defineEmits<{
    open: [record: CardFetchRecord];
}>();
</script>

<template>
    <div
        data-testid="card-fetch-row"
        role="button"
        tabindex="0"
        class="cursor-pointer px-3 py-2.5 transition-colors hover:bg-muted/30 focus-visible:bg-muted/40 focus-visible:outline-none lg:px-0 lg:py-0"
        @click="emit('open', record)"
        @keydown.enter="emit('open', record)"
    >
        <div
            data-testid="card-fetch-row-grid"
            class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-0.5 text-sm lg:grid-cols-[minmax(200px,1.3fr)_minmax(220px,1.3fr)_minmax(140px,1fr)_96px_150px_40px] lg:items-stretch lg:gap-0 lg:divide-x lg:divide-border/60"
        >
            <div data-testid="card-fetch-agent-cell" class="flex min-w-0 items-center gap-2 lg:p-3 lg:py-2">
                <IdenticonAvatar :seed="record.agent_id || record.agent_name" kind="agent" size="sm" :label="`${record.agent_name || '代理商'}头像`" />
                <div class="min-w-0">
                    <p data-testid="card-fetch-agent-name" class="truncate font-medium">{{ record.agent_name }}</p>
                    <p data-testid="card-fetch-mobile-order" class="truncate font-mono text-xs text-muted-foreground lg:hidden">{{ record.supply_order_no }}<template v-if="record.product_name"> · {{ record.product_name }}</template></p>
                </div>
            </div>

            <div data-testid="card-fetch-mobile-summary" class="text-right lg:hidden">
                <p class="whitespace-nowrap font-semibold tabular-nums">{{ record.count }} 张</p>
                <p class="whitespace-nowrap text-xs text-muted-foreground">{{ formatDateTime(record.created_at) }}</p>
            </div>

            <div data-testid="card-fetch-order-cell" class="hidden min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <span class="truncate font-mono text-xs font-semibold text-foreground">{{ record.supply_order_no }}</span>
            </div>

            <div data-testid="card-fetch-product-cell" class="hidden min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <span class="truncate text-xs text-foreground">{{ record.product_name || '—' }}</span>
            </div>

            <div data-testid="card-fetch-count-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-end lg:p-3 lg:py-2">
                <span class="whitespace-nowrap text-sm font-semibold tabular-nums">{{ record.count }} 张</span>
            </div>

            <div data-testid="card-fetch-time-cell" class="hidden min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <span class="truncate text-xs text-muted-foreground">{{ formatDateTime(record.created_at) }}</span>
            </div>

            <div aria-hidden="true" class="hidden text-muted-foreground lg:flex lg:items-center lg:justify-center">
                <ChevronRight class="h-4 w-4" />
            </div>
        </div>
    </div>
</template>
