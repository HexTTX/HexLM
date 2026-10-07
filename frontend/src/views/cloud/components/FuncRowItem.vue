<script setup lang="ts">
// FuncRowItem: one cloud function, its identifier and lock over where it sits at Aliyun; a function
// whose last credential trade failed says so in the warning colour, with Aliyun's message on hover.
import { computed } from 'vue';
import { Lock, Pencil, Trash2 } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { splitFailure, type CloudFunction } from '@/types/cloudFunction';
import { formatDateTime } from '@/utils/formatters';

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
    <div data-testid="func-row" class="flex items-center gap-2 px-3 py-2.5 md:px-4">
        <div class="min-w-0 flex-1 space-y-0.5">
            <div class="flex min-w-0 items-center gap-2">
                <p data-testid="func-row-id" class="truncate font-mono text-sm font-semibold text-foreground">{{ item.function_id }}</p>
                <Badge
                    v-if="item.required_feat"
                    data-testid="func-row-lock"
                    variant="outline"
                    class="h-5 max-w-[9rem] shrink-0 gap-1 border-primary/40 px-1.5 text-[10px] text-primary"
                >
                    <Lock class="h-3 w-3 shrink-0" /><span class="truncate">{{ item.required_feat }}</span>
                </Badge>
            </div>
            <!-- Phones put the failure on a line of its own, so the location never pushes it out of sight. -->
            <div class="flex min-w-0 flex-col gap-0.5 text-xs text-muted-foreground sm:flex-row sm:items-center sm:gap-1">
                <p data-testid="func-row-location" class="min-w-0 truncate">
                    {{ item.region }} · <span class="font-mono">{{ item.function_name }}</span>
                </p>
                <HoverTooltip v-if="failure" :content="failure.message || failure.code" content-class="max-w-[24rem] break-words text-[11px]">
                    <p data-testid="func-row-failure" class="min-w-0 shrink-0 truncate text-warning sm:shrink">
                        <span class="hidden text-muted-foreground sm:inline">· </span>上次失败 <span class="font-mono">{{ failure.code }}</span> · {{ failedAt }}
                    </p>
                </HoverTooltip>
            </div>
        </div>
        <div data-testid="func-row-actions" class="flex shrink-0 items-center gap-1">
            <TooltipButton data-testid="func-row-edit" label="编辑函数" variant="ghost" size="icon" class="h-8 w-8" @click="emit('edit', item)">
                <Pencil class="h-3.5 w-3.5" />
            </TooltipButton>
            <TooltipButton data-testid="func-row-delete" label="删除函数" variant="ghost" size="icon" class="h-8 w-8 text-destructive hover:text-destructive" @click="emit('remove', item)">
                <Trash2 class="h-3.5 w-3.5" />
            </TooltipButton>
        </div>
    </div>
</template>
