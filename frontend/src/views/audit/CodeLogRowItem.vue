<script setup lang="ts">
// CodeLogRowItem: one code request of the send log, as columns on wide screens and a card on phones.
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import {
    CODE_LOG_CHANNEL_LABELS, CODE_LOG_PURPOSE_LABELS, CODE_LOG_RESULT_CLASSES, CODE_LOG_RESULT_LABELS, type CodeLog,
} from '@/types/codeLog';
import { formatDateTime } from '@/utils/formatters';
import { CODE_LOG_LIST_COLUMNS } from './components/auditListGrids';

defineProps<{
    log: CodeLog;
}>();
</script>

<template>
    <div data-testid="code-log-row" class="px-3 py-2.5 transition-colors hover:bg-muted/30 lg:px-0 lg:py-0">
        <div
            data-testid="code-log-row-grid"
            :class="['grid grid-cols-[minmax(0,1fr)_auto] gap-x-2 gap-y-1 text-sm lg:items-stretch lg:gap-0', CODE_LOG_LIST_COLUMNS]"
        >
            <div data-testid="code-log-created-cell" class="order-3 col-span-2 min-w-0 lg:order-none lg:col-span-1 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <span class="truncate font-mono text-xs tabular-nums text-muted-foreground">{{ formatDateTime(log.created_at) }}</span>
            </div>

            <div data-testid="code-log-app-cell" class="hidden min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <span class="truncate text-xs text-foreground">{{ log.app_name || log.app_id }}</span>
            </div>

            <div data-testid="code-log-purpose-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <span class="truncate text-xs text-foreground">{{ CODE_LOG_PURPOSE_LABELS[log.purpose] }}</span>
            </div>

            <div data-testid="code-log-channel-cell" class="hidden min-w-0 lg:flex lg:flex-col lg:justify-center lg:p-3 lg:py-2">
                <span class="truncate text-xs text-foreground">{{ CODE_LOG_CHANNEL_LABELS[log.channel] }}</span>
                <span v-if="log.sender_name" class="truncate text-[10px] text-muted-foreground">{{ log.sender_name }}</span>
            </div>

            <div data-testid="code-log-contact-cell" class="order-1 min-w-0 lg:order-none lg:flex lg:items-center lg:p-3 lg:py-2">
                <span data-testid="code-log-contact" class="truncate font-mono text-sm font-semibold text-foreground lg:text-xs lg:font-normal">{{ log.contact_masked }}</span>
                <p class="truncate text-xs text-muted-foreground lg:hidden">
                    {{ CODE_LOG_PURPOSE_LABELS[log.purpose] }} · {{ CODE_LOG_CHANNEL_LABELS[log.channel] }} · {{ log.app_name || log.app_id }}
                </p>
            </div>

            <div data-testid="code-log-result-cell" class="order-2 flex min-w-0 flex-col items-end lg:order-none lg:items-start lg:justify-center lg:p-3 lg:py-2">
                <Badge data-testid="code-log-result" :class="['h-5 shrink-0 whitespace-nowrap border-transparent px-1.5 text-xs shadow-none', CODE_LOG_RESULT_CLASSES[log.result]]">
                    {{ CODE_LOG_RESULT_LABELS[log.result] }}
                </Badge>
                <HoverTooltip v-if="log.result === 'failed' && log.reason" :content="log.reason">
                    <p data-testid="code-log-reason" class="hidden max-w-full truncate text-[10px] text-muted-foreground lg:block">{{ log.reason }}</p>
                </HoverTooltip>
                <p v-else-if="log.result === 'skipped'" data-testid="code-log-skipped-note" class="hidden max-w-full truncate text-[10px] text-muted-foreground lg:block">
                    查无此号或没验证过，按规矩不发
                </p>
            </div>
        </div>
        <HoverTooltip v-if="log.result === 'failed' && log.reason" :content="log.reason">
            <p data-testid="code-log-reason-short" class="mt-1 truncate text-[10px] text-muted-foreground lg:hidden">{{ log.reason }}</p>
        </HoverTooltip>
    </div>
</template>
