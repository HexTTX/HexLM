<script setup lang="ts">
// PayCaseRowItem: one payment case in the list. Open cases carry the warning tone; the row opens
// the case dialog, to resolve an open case or read a resolved one.
import { computed } from 'vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { PAY_CASE_FOUND_BY_LABELS, PAY_CASE_KIND_LABELS, payCaseAmountText, type PayCase } from '@/types/payCase';
import { formatDateTime } from '@/utils/formatters';

const props = defineProps<{
    item: PayCase;
}>();

const emit = defineEmits<{
    open: [item: PayCase];
}>();

const open = computed(() => props.item.status === 'Open');
const amount = computed(() => payCaseAmountText(props.item));
</script>

<template>
    <div data-testid="pay-case-row" :data-status="item.status" class="flex items-center gap-3 px-3 py-2.5">
        <div class="min-w-0 flex-1 space-y-1">
            <div class="flex min-w-0 items-center gap-2">
                <Badge
                    data-testid="pay-case-kind"
                    :variant="open ? 'secondary' : 'outline'"
                    :class="['h-5 shrink-0 px-1.5 text-[10px] shadow-none', open ? 'border-transparent bg-warning/10 text-warning' : 'border-border/70 font-normal text-muted-foreground']"
                >
                    {{ PAY_CASE_KIND_LABELS[item.kind] }}
                </Badge>
                <span data-testid="pay-case-found" class="truncate text-xs text-muted-foreground">
                    {{ PAY_CASE_FOUND_BY_LABELS[item.found_by] }} · {{ formatDateTime(item.found_at) }}
                </span>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="pay-case-merchant" class="max-w-[40%] shrink-0 truncate text-foreground">{{ item.merchant_name || item.merchant_config_id }}</span>
                <template v-if="item.app_name">
                    <span aria-hidden="true">·</span>
                    <span data-testid="pay-case-app" class="max-w-[30%] shrink-0 truncate">{{ item.app_name }}</span>
                </template>
                <span aria-hidden="true">·</span>
                <HoverTooltip :content="item.out_trade_no">
                    <span data-testid="pay-case-order" class="min-w-0 truncate font-mono">{{ item.out_trade_no }}</span>
                </HoverTooltip>
            </div>
            <p v-if="amount" data-testid="pay-case-amount-phone" class="truncate text-xs text-foreground sm:hidden">{{ amount }}</p>
        </div>
        <div class="hidden shrink-0 flex-col items-end gap-0.5 text-xs sm:flex">
            <span v-if="amount" data-testid="pay-case-amount" class="whitespace-nowrap text-foreground">{{ amount }}</span>
            <span v-if="!open" data-testid="pay-case-resolved" class="text-muted-foreground">已结案</span>
        </div>
        <Button
            data-testid="pay-case-open"
            :variant="open ? 'default' : 'outline'"
            size="sm"
            class="h-8 shrink-0 px-3 text-xs"
            @click="emit('open', item)"
        >
            {{ open ? '处理' : '查看' }}
        </Button>
    </div>
</template>
