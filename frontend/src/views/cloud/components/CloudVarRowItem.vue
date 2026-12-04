<script setup lang="ts">
// CloudVarRowItem: one line key of the dynamic configuration list, with its value on one line and
// the copy, edit and delete actions; phones fold the actions into a menu.
import { computed } from 'vue';
import { Copy, Lock, MoreHorizontal, Pencil, Trash2 } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import type { CloudVar } from '@/types/cloudVar';
import { formatDateTime } from '@/utils/formatters';
import { CLOUD_VAR_COLUMNS } from './cloudListGrids';

const PREVIEW_CHARS = 300;

const props = defineProps<{
    entry: CloudVar;
}>();

const emit = defineEmits<{
    copy: [entry: CloudVar];
    edit: [entry: CloudVar];
    remove: [entry: CloudVar];
}>();

// The value on one line; line breaks would only be cut off anyway.
const preview = computed(() => props.entry.value.replace(/\s+/g, ' ').trim());
const previewTooltip = computed(() => (
    props.entry.value.length > PREVIEW_CHARS ? `${props.entry.value.slice(0, PREVIEW_CHARS)}…` : props.entry.value
));

const updated = computed(() => {
    const text = formatDateTime(props.entry.updated_at, 'datetime');
    return text.startsWith(`${new Date().getFullYear()}-`) ? text.slice(5) : text;
});
</script>

<template>
    <div data-testid="cloud-var-row" class="px-3 py-2.5 transition-colors hover:bg-muted/30 lg:px-0 lg:py-0">
        <div
            data-testid="cloud-var-row-grid"
            :class="['grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1 text-sm lg:items-stretch lg:gap-0', CLOUD_VAR_COLUMNS]"
        >
            <div data-testid="cloud-var-key-cell" class="min-w-0 lg:flex lg:flex-col lg:justify-center lg:p-3 lg:py-2">
                <div class="flex min-w-0 items-center gap-2">
                    <p data-testid="cloud-var-key" class="truncate font-mono text-sm font-semibold text-foreground">{{ entry.key }}</p>
                    <!-- Phones have no columns, so the lock stays beside the key there. -->
                    <Badge
                        v-if="entry.required_feat"
                        data-testid="cloud-var-lock"
                        variant="outline"
                        class="h-5 max-w-[9rem] shrink-0 gap-1 whitespace-nowrap border-primary/40 px-1.5 text-xs text-primary lg:hidden"
                    >
                        <Lock class="h-3 w-3 shrink-0" /><span class="truncate">{{ entry.required_feat }}</span>
                    </Badge>
                </div>
            </div>

            <div data-testid="cloud-var-lock-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <Badge
                    v-if="entry.required_feat"
                    data-testid="cloud-var-lock-wide"
                    variant="outline"
                    class="h-5 max-w-full gap-1 whitespace-nowrap border-primary/40 px-1.5 text-xs text-primary"
                >
                    <Lock class="h-3 w-3 shrink-0" /><span class="truncate">{{ entry.required_feat }}</span>
                </Badge>
                <span v-else class="text-xs text-muted-foreground/55">—</span>
            </div>

            <div class="row-span-2 flex items-center justify-end lg:hidden">
                <DropdownMenu>
                    <TooltipDropdownMenuTriggerButton data-testid="cloud-var-mobile-menu" label="更多操作" class="h-8 w-8">
                        <MoreHorizontal class="h-4 w-4" />
                    </TooltipDropdownMenuTriggerButton>
                    <DropdownMenuContent align="end">
                        <DropdownMenuItem data-testid="cloud-var-mobile-copy" @click="emit('copy', entry)"><Copy class="mr-2 h-4 w-4" /> 复制键名</DropdownMenuItem>
                        <DropdownMenuItem data-testid="cloud-var-mobile-edit" @click="emit('edit', entry)"><Pencil class="mr-2 h-4 w-4" /> 编辑</DropdownMenuItem>
                        <DropdownMenuItem data-testid="cloud-var-mobile-delete" class="text-destructive" @click="emit('remove', entry)"><Trash2 class="mr-2 h-4 w-4" /> 删除</DropdownMenuItem>
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>

            <div data-testid="cloud-var-value-cell" class="min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <HoverTooltip :content="previewTooltip" content-class="max-w-[28rem] whitespace-pre-wrap break-all font-mono text-[11px]">
                    <p data-testid="cloud-var-value" class="truncate text-xs text-muted-foreground">
                        <span class="font-mono text-foreground/85">{{ preview || '（空）' }}</span>
                        <span v-if="entry.note" data-testid="cloud-var-note"> · {{ entry.note }}</span>
                    </p>
                </HoverTooltip>
                <p data-testid="cloud-var-updated-short" class="mt-0.5 truncate font-mono text-[11px] tabular-nums text-muted-foreground/80 lg:hidden">{{ updated }}</p>
            </div>

            <div data-testid="cloud-var-updated-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <span data-testid="cloud-var-updated" class="truncate font-mono text-xs tabular-nums text-muted-foreground">{{ updated }}</span>
            </div>

            <div data-testid="cloud-var-actions" class="hidden items-center justify-center gap-1 lg:flex lg:p-2">
                <TooltipButton data-testid="cloud-var-copy" label="复制键名" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('copy', entry)">
                    <Copy class="h-3.5 w-3.5" />
                </TooltipButton>
                <TooltipButton data-testid="cloud-var-edit" label="编辑配置" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('edit', entry)">
                    <Pencil class="h-3.5 w-3.5" />
                </TooltipButton>
                <TooltipButton data-testid="cloud-var-delete" label="删除配置" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-destructive" @click="emit('remove', entry)">
                    <Trash2 class="h-3.5 w-3.5" />
                </TooltipButton>
            </div>
        </div>
    </div>
</template>
