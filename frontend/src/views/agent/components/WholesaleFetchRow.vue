<script setup lang="ts">
// WholesaleFetchRow: one time a wholesaler fetched the numbers of an order (FD 32.5). It never
// shows a number; the row opens the order's batch on the card page.
import { Button } from '@/components/ui/button';
import type { WholesaleFetch } from '@/types/wholesale';
import { formatDateTime } from '@/utils/formatters';

defineProps<{
    item: WholesaleFetch;
}>();

const emit = defineEmits<{
    open: [item: WholesaleFetch];
}>();
</script>

<template>
    <div data-testid="wholesale-fetch-row" class="flex items-center gap-3 px-3 py-2.5">
        <div class="min-w-0 flex-1 space-y-1">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="wholesale-fetch-agent" class="min-w-0 truncate text-sm font-medium text-foreground">{{ item.agent_name }}</span>
                <span data-testid="wholesale-fetch-count" class="shrink-0 text-sm text-muted-foreground">取了 {{ item.count }} 张</span>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="wholesale-fetch-code" class="shrink-0 font-mono">{{ item.order_code }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="wholesale-fetch-item" class="min-w-0 truncate">{{ item.item_words }}</span>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <span data-testid="wholesale-fetch-app" class="max-w-[25%] shrink-0 truncate max-sm:hidden">{{ item.app_name }}</span>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <span data-testid="wholesale-fetch-time" class="shrink-0 max-sm:hidden">{{ formatDateTime(item.created_at) }}</span>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <span data-testid="wholesale-fetch-ip" class="shrink-0 font-mono max-sm:hidden">{{ item.ip }}</span>
            </div>
        </div>
        <Button data-testid="wholesale-fetch-open" variant="outline" size="sm" class="h-8 shrink-0 px-3 text-xs" @click="emit('open', item)">
            查看批次
        </Button>
    </div>
</template>
