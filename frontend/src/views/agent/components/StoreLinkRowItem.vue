<script setup lang="ts">
// StoreLinkRowItem: one row of the links page, either a current link with its copy, QR code,
// replace and take-back actions, or an agent still without a link and the button that opens one.
// The owner's link is only replaced, never taken back. Phones fold the link actions into a menu.
import { computed } from 'vue';
import { Ban, Copy, MoreHorizontal, Plus, QrCode, RefreshCw } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import MiddleEllipsis from '@/components/MiddleEllipsis.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { isOwnerLink, storeLinkAddress, type StoreLinkAgent, type StoreLinkRow, type StoreLinkView } from '@/types/storeLink';
import { formatDateTime } from '@/utils/formatters';
import { STORE_LINK_COLUMNS } from './agentListGrids';

const props = defineProps<{
    row: StoreLinkRow;
    // An action on this row is in flight.
    busy?: boolean;
}>();

const emit = defineEmits<{
    copy: [link: StoreLinkView];
    qr: [link: StoreLinkView];
    rotate: [link: StoreLinkView];
    retire: [link: StoreLinkView];
    open: [agent: StoreLinkAgent];
}>();

const link = computed(() => (props.row.kind === 'link' ? props.row.link : null));
const address = computed(() => (link.value ? storeLinkAddress(link.value.url) : ''));
const owner = computed(() => link.value !== null && isOwnerLink(link.value));
const opened = computed(() => {
    if (!link.value) return '';
    const text = formatDateTime(link.value.created_at, 'datetime');
    return text.startsWith(`${new Date().getFullYear()}-`) ? text.slice(5) : text;
});
</script>

<template>
    <div data-testid="store-link-row" :data-kind="row.kind" class="px-3 py-2.5 transition-colors hover:bg-muted/30 lg:px-0 lg:py-0">
        <!-- From lg the columns of STORE_LINK_COLUMNS under the list's header. -->
        <div
            data-testid="store-link-row-grid"
            :class="['grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1 text-sm lg:items-stretch lg:gap-0', STORE_LINK_COLUMNS]"
        >
            <div data-testid="store-link-name-cell" class="min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <p data-testid="store-link-name" :class="['truncate font-semibold', row.kind === 'link' ? 'text-foreground' : 'text-muted-foreground']">{{ row.name }}</p>
            </div>

            <!-- Phones: the link actions sit in one menu; an agent without a link gets the button itself. -->
            <div class="row-span-2 flex items-center justify-end lg:hidden">
                <DropdownMenu v-if="link">
                    <TooltipDropdownMenuTriggerButton data-testid="store-link-mobile-menu" label="更多操作" class="h-8 w-8 text-muted-foreground hover:text-foreground" :disabled="busy">
                        <MoreHorizontal class="h-4 w-4" />
                    </TooltipDropdownMenuTriggerButton>
                    <DropdownMenuContent align="end">
                        <DropdownMenuItem data-testid="store-link-mobile-copy" @click="emit('copy', link)"><Copy class="mr-2 h-4 w-4" /> 复制链接</DropdownMenuItem>
                        <DropdownMenuItem data-testid="store-link-mobile-qr" @click="emit('qr', link)"><QrCode class="mr-2 h-4 w-4" /> 二维码</DropdownMenuItem>
                        <DropdownMenuItem data-testid="store-link-mobile-rotate" @click="emit('rotate', link)"><RefreshCw class="mr-2 h-4 w-4" /> 换链接</DropdownMenuItem>
                        <DropdownMenuItem v-if="!owner" data-testid="store-link-mobile-retire" class="text-destructive" @click="emit('retire', link)"><Ban class="mr-2 h-4 w-4" /> 收回</DropdownMenuItem>
                    </DropdownMenuContent>
                </DropdownMenu>
                <Button
                    v-else-if="row.kind === 'unlinked'"
                    data-testid="store-link-mobile-open"
                    variant="outline"
                    size="sm"
                    class="h-8 text-xs"
                    :disabled="busy"
                    @click="emit('open', row.agent)"
                >
                    <Plus class="mr-1 h-3.5 w-3.5" /> 开链接
                </Button>
            </div>

            <div data-testid="store-link-url-cell" class="min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <HoverTooltip v-if="link" :content="address" content-class="max-w-[28rem] break-all font-mono text-[11px]">
                    <span data-testid="store-link-url" class="block min-w-0 font-mono text-xs text-muted-foreground lg:w-full">
                        <MiddleEllipsis :text="address" />
                    </span>
                </HoverTooltip>
                <span v-else data-testid="store-link-unopened" class="text-xs text-muted-foreground/55">未开</span>
                <p v-if="link" data-testid="store-link-opened-short" class="mt-0.5 truncate font-mono text-[11px] tabular-nums text-muted-foreground/80 lg:hidden">{{ opened }} 开通</p>
            </div>

            <div data-testid="store-link-opened-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <span data-testid="store-link-opened" :class="['truncate font-mono text-xs tabular-nums', link ? 'text-muted-foreground' : 'text-muted-foreground/55']">{{ link ? opened : '—' }}</span>
            </div>

            <div data-testid="store-link-actions" class="hidden items-center justify-center gap-1 lg:flex lg:p-2">
                <template v-if="link">
                    <TooltipButton data-testid="store-link-copy" label="复制链接" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" :disabled="busy" @click="emit('copy', link)">
                        <Copy class="h-3.5 w-3.5" />
                    </TooltipButton>
                    <TooltipButton data-testid="store-link-qr" label="二维码" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" :disabled="busy" @click="emit('qr', link)">
                        <QrCode class="h-3.5 w-3.5" />
                    </TooltipButton>
                    <TooltipButton data-testid="store-link-rotate" label="换链接" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" :disabled="busy" @click="emit('rotate', link)">
                        <RefreshCw class="h-3.5 w-3.5" />
                    </TooltipButton>
                    <TooltipButton
                        v-if="!owner"
                        data-testid="store-link-retire"
                        label="收回链接"
                        variant="ghost"
                        size="icon"
                        class="h-8 w-8 text-muted-foreground hover:text-destructive"
                        :disabled="busy"
                        @click="emit('retire', link)"
                    >
                        <Ban class="h-3.5 w-3.5" />
                    </TooltipButton>
                    <!-- Keeps the owner's three buttons in the same places as on the agents' rows. -->
                    <span v-else data-testid="store-link-retire-slot" class="h-8 w-8" aria-hidden="true" />
                </template>
                <Button
                    v-else-if="row.kind === 'unlinked'"
                    data-testid="store-link-open"
                    variant="outline"
                    size="sm"
                    class="h-8 text-xs"
                    :disabled="busy"
                    @click="emit('open', row.agent)"
                >
                    <Plus class="mr-1 h-3.5 w-3.5" /> 开链接
                </Button>
            </div>
        </div>
    </div>
</template>
