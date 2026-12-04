<script setup lang="ts">
// PriceRowItem: one row of the price list: the grant in words over its raw code, the edition it is
// tied to, the price and the sale entries; phones fold the edit and delete actions into a menu.
import { computed } from 'vue';
import { Layers, MoreHorizontal, Pencil, Trash2 } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { PRICE_CHANNELS, formatFen, type PriceListEntry, type PriceRow } from '@/types/pricing';
import { PRICE_LIST_COLUMNS } from './priceListGrid';

const props = defineProps<{
    entry: PriceListEntry;
}>();

const emit = defineEmits<{
    edit: [row: PriceRow];
    remove: [row: PriceRow];
}>();

const price = computed(() => formatFen(props.entry.row.amount_minor));
// Entries show in the server's order whatever order the row lists them in.
const channels = computed(() => PRICE_CHANNELS.filter(channel => props.entry.row.channels.includes(channel.value)));

// Sale entries are categories, not states: one neutral outline, like the card batch source badge.
const badgeClass = 'h-5 shrink-0 whitespace-nowrap border-border/70 px-1.5 text-xs font-normal text-muted-foreground';
const editionClass = 'h-5 max-w-[9rem] shrink-0 gap-1 whitespace-nowrap border-primary/40 px-1.5 text-xs font-normal text-primary';
</script>

<template>
    <div data-testid="price-row" class="px-3 py-2.5 transition-colors hover:bg-muted/30 lg:px-0 lg:py-0">
        <div
            data-testid="price-row-grid"
            :class="['grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1.5 text-sm lg:items-stretch lg:gap-0', PRICE_LIST_COLUMNS]"
        >
            <div data-testid="price-grant-cell" class="min-w-0 lg:flex lg:flex-col lg:justify-center lg:p-3 lg:py-2">
                <div class="flex min-w-0 items-center gap-2">
                    <p data-testid="price-grant" class="truncate text-sm font-semibold text-foreground">{{ entry.grant.words }}</p>
                    <!-- Phones have no columns, so the edition stays beside the grant there. -->
                    <Badge v-if="entry.editionName" data-testid="price-edition-inline" variant="outline" :class="[editionClass, 'lg:hidden']">
                        <Layers class="h-3 w-3 shrink-0" /><span class="truncate">{{ entry.editionName }}</span>
                    </Badge>
                </div>
                <p data-testid="price-code" class="mt-0.5 truncate font-mono text-[11px] text-muted-foreground">{{ entry.row.item_code }}</p>
            </div>

            <div class="row-span-2 flex items-center justify-end lg:hidden">
                <DropdownMenu>
                    <TooltipDropdownMenuTriggerButton data-testid="price-mobile-menu" label="更多操作" class="h-8 w-8">
                        <MoreHorizontal class="h-4 w-4" />
                    </TooltipDropdownMenuTriggerButton>
                    <DropdownMenuContent align="end">
                        <DropdownMenuItem data-testid="price-mobile-edit" @click="emit('edit', entry.row)"><Pencil class="mr-2 h-4 w-4" /> 编辑</DropdownMenuItem>
                        <DropdownMenuItem data-testid="price-mobile-delete" class="text-destructive" @click="emit('remove', entry.row)"><Trash2 class="mr-2 h-4 w-4" /> 删除</DropdownMenuItem>
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>

            <div data-testid="price-edition-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <Badge v-if="entry.editionName" data-testid="price-edition" variant="outline" :class="editionClass">
                    <Layers class="h-3 w-3 shrink-0" /><span class="truncate">{{ entry.editionName }}</span>
                </Badge>
                <span v-else class="text-xs text-muted-foreground/55">—</span>
            </div>

            <div data-testid="price-amount-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-end lg:p-3 lg:py-2">
                <span data-testid="price-amount" class="truncate font-mono text-sm font-semibold tabular-nums text-foreground">{{ price }}</span>
            </div>

            <div data-testid="price-channels-cell" class="flex min-w-0 items-center gap-1.5 lg:p-3 lg:py-2">
                <span data-testid="price-amount-short" class="mr-1 shrink-0 font-mono text-sm font-semibold tabular-nums text-foreground lg:hidden">{{ price }}</span>
                <template v-if="channels.length">
                    <Badge v-for="channel in channels" :key="channel.value" data-testid="price-channel" variant="outline" :class="badgeClass">{{ channel.badge }}</Badge>
                </template>
                <Badge v-else data-testid="price-off-sale" variant="outline" :class="[badgeClass, 'border-dashed']">暂不销售</Badge>
            </div>

            <div data-testid="price-actions" class="hidden items-center justify-center gap-1 lg:flex lg:p-2">
                <TooltipButton data-testid="price-edit" label="编辑价目" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('edit', entry.row)">
                    <Pencil class="h-3.5 w-3.5" />
                </TooltipButton>
                <TooltipButton data-testid="price-delete" label="删除价目" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-destructive" @click="emit('remove', entry.row)">
                    <Trash2 class="h-3.5 w-3.5" />
                </TooltipButton>
            </div>
        </div>
    </div>
</template>
