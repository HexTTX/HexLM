<script setup lang="ts">
// ReconProgressCard: how far each merchant config's daily reconciliation got. A recent bill day
// that did not get done shows first, with its reason; aggregator configs are not reconciled.
import { CalendarCheck, CircleCheck } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { Card, CardContent } from '@/components/ui/card';
import { PAY_CHANNEL_LABELS, type PayChannel } from '@/types/merchantConfig';
import { reconProgressState, shortBillDate, type ReconProgress } from '@/types/payCase';

defineProps<{
    items: ReconProgress[];
    error: string;
}>();

const failureTip = (item: ReconProgress) => `${item.failed_reason || '原因未知'}（拉过 ${item.failed_attempts} 次）`;
</script>

<template>
    <Card data-testid="recon-progress" class="app-content-panel shadow-none border-muted">
        <CardContent class="p-0">
            <div class="flex items-center gap-2 border-b border-border/60 bg-muted/15 px-3 py-2 text-xs">
                <CalendarCheck class="h-3.5 w-3.5 shrink-0 text-primary" />
                <span class="font-semibold text-foreground">对账进度</span>
                <span class="hidden truncate text-muted-foreground sm:inline">每天上午 10 点后拉前一天的账单</span>
            </div>
            <p v-if="error" data-testid="recon-progress-error" class="px-3 py-2.5 text-xs text-muted-foreground">{{ error }}</p>
            <div v-else class="divide-y">
                <div
                    v-for="item in items"
                    :key="item.merchant_config_id"
                    data-testid="recon-progress-row"
                    :data-state="reconProgressState(item)"
                    class="flex min-w-0 items-center justify-between gap-3 px-3 py-2 text-xs transition-colors hover:bg-muted/30"
                >
                    <div class="flex min-w-0 items-center gap-1.5">
                        <span data-testid="recon-progress-name" class="truncate text-foreground">{{ item.name }}</span>
                        <span class="shrink-0 text-muted-foreground">· {{ PAY_CHANNEL_LABELS[item.pay_channel as PayChannel] ?? item.pay_channel }}</span>
                    </div>
                    <Badge
                        v-if="reconProgressState(item) === 'skipped'"
                        data-testid="recon-progress-skipped"
                        variant="outline"
                        class="h-5 shrink-0 whitespace-nowrap border-border/70 px-1.5 text-[10px] font-normal text-muted-foreground shadow-none"
                    >
                        不对账
                    </Badge>
                    <HoverTooltip v-else-if="reconProgressState(item) === 'failed'" :content="failureTip(item)">
                        <span data-testid="recon-progress-failed" class="min-w-0 truncate tabular-nums text-warning">
                            {{ shortBillDate(item.failed_date) }} 没对完<span class="hidden sm:inline">：{{ item.failed_reason }}</span>
                        </span>
                    </HoverTooltip>
                    <span v-else-if="reconProgressState(item) === 'done'" data-testid="recon-progress-done" class="flex shrink-0 items-center gap-1 tabular-nums text-muted-foreground">
                        <CircleCheck class="h-3.5 w-3.5 text-success" /> 已对到 {{ shortBillDate(item.done_through) }}
                    </span>
                    <span v-else data-testid="recon-progress-pending" class="shrink-0 text-muted-foreground">还没对过</span>
                </div>
            </div>
        </CardContent>
    </Card>
</template>
