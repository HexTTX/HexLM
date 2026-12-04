<script setup lang="ts">
// LinkHostRowItem: one hosted link with its address on one line and the copy, open, edit and
// delete actions; phones fold the actions into a menu. Opening the link happens in the owner's
// browser; the server never visits it.
import { computed } from 'vue';
import { Copy, ExternalLink, Lock, MoreHorizontal, Pencil, Trash2 } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import type { LinkHost } from '@/types/linkHost';
import { formatDateTime } from '@/utils/formatters';
import { LINK_HOST_COLUMNS } from './cloudListGrids';

const props = defineProps<{
    entry: LinkHost;
}>();

const emit = defineEmits<{
    copy: [entry: LinkHost];
    edit: [entry: LinkHost];
    remove: [entry: LinkHost];
}>();

const updated = computed(() => {
    const text = formatDateTime(props.entry.updated_at, 'datetime');
    return text.startsWith(`${new Date().getFullYear()}-`) ? text.slice(5) : text;
});

function openLink() {
    window.open(props.entry.target_url, '_blank', 'noopener,noreferrer');
}
</script>

<template>
    <div data-testid="link-host-row" class="px-3 py-2.5 transition-colors hover:bg-muted/30 lg:px-0 lg:py-0">
        <div
            data-testid="link-host-row-grid"
            :class="['grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1 text-sm lg:items-stretch lg:gap-0', LINK_HOST_COLUMNS]"
        >
            <div data-testid="link-host-key-cell" class="min-w-0 lg:flex lg:flex-col lg:justify-center lg:p-3 lg:py-2">
                <div class="flex min-w-0 items-center gap-2">
                    <p data-testid="link-host-key" class="truncate font-mono text-sm font-semibold text-foreground">{{ entry.key }}</p>
                    <!-- Phones have no columns, so the lock stays beside the key there. -->
                    <Badge
                        v-if="entry.required_feat"
                        data-testid="link-host-lock"
                        variant="outline"
                        class="h-5 max-w-[9rem] shrink-0 gap-1 whitespace-nowrap border-primary/40 px-1.5 text-xs text-primary lg:hidden"
                    >
                        <Lock class="h-3 w-3 shrink-0" /><span class="truncate">{{ entry.required_feat }}</span>
                    </Badge>
                </div>
            </div>

            <div data-testid="link-host-lock-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <Badge
                    v-if="entry.required_feat"
                    data-testid="link-host-lock-wide"
                    variant="outline"
                    class="h-5 max-w-full gap-1 whitespace-nowrap border-primary/40 px-1.5 text-xs text-primary"
                >
                    <Lock class="h-3 w-3 shrink-0" /><span class="truncate">{{ entry.required_feat }}</span>
                </Badge>
                <span v-else class="text-xs text-muted-foreground/55">—</span>
            </div>

            <div class="row-span-2 flex items-center justify-end lg:hidden">
                <DropdownMenu>
                    <TooltipDropdownMenuTriggerButton data-testid="link-host-mobile-menu" label="更多操作" class="h-8 w-8">
                        <MoreHorizontal class="h-4 w-4" />
                    </TooltipDropdownMenuTriggerButton>
                    <DropdownMenuContent align="end">
                        <DropdownMenuItem data-testid="link-host-mobile-copy" @click="emit('copy', entry)"><Copy class="mr-2 h-4 w-4" /> 复制键名</DropdownMenuItem>
                        <DropdownMenuItem data-testid="link-host-mobile-open" @click="openLink"><ExternalLink class="mr-2 h-4 w-4" /> 打开链接</DropdownMenuItem>
                        <DropdownMenuItem data-testid="link-host-mobile-edit" @click="emit('edit', entry)"><Pencil class="mr-2 h-4 w-4" /> 编辑</DropdownMenuItem>
                        <DropdownMenuItem data-testid="link-host-mobile-delete" class="text-destructive" @click="emit('remove', entry)"><Trash2 class="mr-2 h-4 w-4" /> 删除</DropdownMenuItem>
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>

            <div data-testid="link-host-url-cell" class="min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <HoverTooltip :content="entry.target_url" content-class="max-w-[28rem] break-all font-mono text-[11px]">
                    <p data-testid="link-host-url" class="truncate text-xs text-muted-foreground">
                        <span class="font-mono text-foreground/85">{{ entry.target_url }}</span>
                        <span v-if="entry.note" data-testid="link-host-note"> · {{ entry.note }}</span>
                    </p>
                </HoverTooltip>
                <p data-testid="link-host-updated-short" class="mt-0.5 truncate font-mono text-[11px] tabular-nums text-muted-foreground/80 lg:hidden">{{ updated }}</p>
            </div>

            <div data-testid="link-host-updated-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <span data-testid="link-host-updated" class="truncate font-mono text-xs tabular-nums text-muted-foreground">{{ updated }}</span>
            </div>

            <div data-testid="link-host-actions" class="hidden items-center justify-center gap-1 lg:flex lg:p-2">
                <TooltipButton data-testid="link-host-copy" label="复制键名" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('copy', entry)">
                    <Copy class="h-3.5 w-3.5" />
                </TooltipButton>
                <HoverTooltip content="打开链接">
                    <a
                        data-testid="link-host-open"
                        :href="entry.target_url"
                        target="_blank"
                        rel="noopener noreferrer"
                        aria-label="打开链接"
                        class="inline-flex h-8 w-8 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                        <ExternalLink class="h-3.5 w-3.5" />
                    </a>
                </HoverTooltip>
                <TooltipButton data-testid="link-host-edit" label="编辑直链" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('edit', entry)">
                    <Pencil class="h-3.5 w-3.5" />
                </TooltipButton>
                <TooltipButton data-testid="link-host-delete" label="删除直链" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-destructive" @click="emit('remove', entry)">
                    <Trash2 class="h-3.5 w-3.5" />
                </TooltipButton>
            </div>
        </div>
    </div>
</template>
