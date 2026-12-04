<script setup lang="ts">
// FuncRowItem: one cloud function, its identifier and lock over where it sits at Aliyun; a function
// whose last credential trade failed says so in the warning colour, with Aliyun's message on hover.
// Wide screens lay it out in the list's columns; phones keep one card per function.
import { computed } from 'vue';
import { Lock, Pencil, Trash2 } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { splitFailure, type CloudFunction } from '@/types/cloudFunction';
import { formatDateTime } from '@/utils/formatters';
import { FUNC_COLUMNS } from './cloudListGrids';

const props = defineProps<{
    item: CloudFunction;
}>();

const emit = defineEmits<{
    edit: [item: CloudFunction];
    remove: [item: CloudFunction];
}>();

const failure = computed(() => (props.item.last_failure ? splitFailure(props.item.last_failure) : null));
// MM-DD HH:mm, the way the page writes a recent time.
const failedAt = computed(() => (props.item.last_failed_at ? formatDateTime(props.item.last_failed_at, 'datetime').slice(5) : ''));
</script>

<template>
    <div data-testid="func-row" class="px-3 py-2.5 transition-colors hover:bg-muted/30 md:px-4 lg:px-0 lg:py-0">
        <div
            data-testid="func-row-grid"
            :class="['grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-0.5 text-sm lg:items-stretch lg:gap-0', FUNC_COLUMNS]"
        >
            <div data-testid="func-row-id-cell" class="min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <div class="flex min-w-0 items-center gap-2">
                    <p data-testid="func-row-id" class="truncate font-mono text-sm font-semibold text-foreground">{{ item.function_id }}</p>
                    <!-- Phones have no columns, so the lock stays beside the identifier there. -->
                    <Badge
                        v-if="item.required_feat"
                        data-testid="func-row-lock"
                        variant="outline"
                        class="h-5 max-w-[9rem] shrink-0 gap-1 whitespace-nowrap border-primary/40 px-1.5 text-xs text-primary lg:hidden"
                    >
                        <Lock class="h-3 w-3 shrink-0" /><span class="truncate">{{ item.required_feat }}</span>
                    </Badge>
                </div>
            </div>

            <div data-testid="func-row-actions-cell" class="row-span-2 flex items-center justify-end lg:order-last lg:row-span-1 lg:justify-center lg:px-2 lg:py-2">
                <div data-testid="func-row-actions" class="flex shrink-0 items-center gap-1">
                    <TooltipButton data-testid="func-row-edit" label="编辑函数" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('edit', item)">
                        <Pencil class="h-3.5 w-3.5" />
                    </TooltipButton>
                    <TooltipButton data-testid="func-row-delete" label="删除函数" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-destructive" @click="emit('remove', item)">
                        <Trash2 class="h-3.5 w-3.5" />
                    </TooltipButton>
                </div>
            </div>

            <div data-testid="func-row-lock-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <Badge
                    v-if="item.required_feat"
                    data-testid="func-row-lock-wide"
                    variant="outline"
                    class="h-5 max-w-full gap-1 whitespace-nowrap border-primary/40 px-1.5 text-xs text-primary"
                >
                    <Lock class="h-3 w-3 shrink-0" /><span class="truncate">{{ item.required_feat }}</span>
                </Badge>
                <span v-else class="text-xs text-muted-foreground/55">—</span>
            </div>

            <!-- Phones put the failure on a line of its own, so the location never pushes it out of sight. -->
            <div data-testid="func-row-location-cell" class="flex min-w-0 flex-col gap-1 text-xs text-muted-foreground sm:flex-row sm:items-center sm:gap-2 lg:p-3 lg:py-2">
                <p data-testid="func-row-location" class="min-w-0 truncate">
                    {{ item.region }} · <span class="font-mono text-foreground/85">{{ item.function_name }}</span>
                </p>
                <HoverTooltip v-if="failure" :content="failure.message || failure.code" content-class="max-w-[24rem] break-words text-[11px]">
                    <span
                        data-testid="func-row-failure"
                        class="inline-flex max-w-full shrink-0 items-center rounded bg-warning/10 px-1.5 py-0.5 text-[11px] tabular-nums text-warning sm:shrink"
                    >
                        <span class="truncate">上次失败 <span class="font-mono font-medium">{{ failure.code }}</span> · <span class="font-mono">{{ failedAt }}</span></span>
                    </span>
                </HoverTooltip>
            </div>
        </div>
    </div>
</template>
