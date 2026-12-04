<script setup lang="ts">
// SaleRowItem: one limited-time sale: its name over its rate, the rows it takes and its term, with
// its state on the right. A sale not begun can be changed or deleted; one going on can only end early.
import { computed } from 'vue';
import { CircleStop, MoreHorizontal, Pencil, Trash2 } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { PROMOTION_STATE_CLASSES, SALE_STATE_LABELS, saleMeta, type PriceSale } from '@/types/promotion';
import { SALE_LIST_COLUMNS } from './promotionListGrid';

const props = defineProps<{
    sale: PriceSale;
}>();

const emit = defineEmits<{
    edit: [sale: PriceSale];
    end: [sale: PriceSale];
    remove: [sale: PriceSale];
}>();

const upcoming = computed(() => props.sale.state === 'upcoming');
const running = computed(() => props.sale.state === 'active');
</script>

<template>
    <!-- Wide screens lay the sale out in the list's columns; narrower ones keep one card with the state
         at the right, before the menu. -->
    <div data-testid="sale-row" :class="['flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 lg:grid lg:items-center lg:gap-0 lg:px-0', SALE_LIST_COLUMNS]">
        <div data-testid="sale-main-cell" class="min-w-0 flex-1 lg:px-3">
            <span data-testid="sale-name" class="block min-w-0 truncate text-sm font-semibold text-foreground">{{ sale.name }}</span>
            <p data-testid="sale-meta" class="mt-0.5 truncate text-xs text-muted-foreground">
                <span class="sm:hidden">{{ saleMeta(sale, true) }}</span>
                <span class="hidden sm:inline">{{ saleMeta(sale) }}</span>
            </p>
        </div>
        <div data-testid="sale-state-cell" class="shrink-0 lg:flex lg:items-center lg:justify-center lg:px-3">
            <Badge data-testid="sale-state" variant="outline" :class="['h-5 shrink-0 whitespace-nowrap px-1.5 text-xs shadow-none', PROMOTION_STATE_CLASSES[sale.state]]">
                {{ SALE_STATE_LABELS[sale.state] }}
            </Badge>
        </div>

        <div data-testid="sale-actions" class="hidden shrink-0 items-center justify-center gap-1 lg:flex lg:px-2">
            <template v-if="upcoming">
                <TooltipButton data-testid="sale-edit" label="编辑限时折扣" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('edit', sale)">
                    <Pencil class="h-3.5 w-3.5" />
                </TooltipButton>
                <TooltipButton data-testid="sale-delete" label="删除限时折扣" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-destructive" @click="emit('remove', sale)">
                    <Trash2 class="h-3.5 w-3.5" />
                </TooltipButton>
            </template>
            <TooltipButton v-else-if="running" data-testid="sale-end" label="提前结束" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-destructive" @click="emit('end', sale)">
                <CircleStop class="h-3.5 w-3.5" />
            </TooltipButton>
            <span v-else class="text-xs text-muted-foreground/55">—</span>
        </div>

        <DropdownMenu v-if="upcoming || running">
            <TooltipDropdownMenuTriggerButton data-testid="sale-mobile-menu" label="更多操作" class="h-8 w-8 shrink-0 lg:hidden">
                <MoreHorizontal class="h-4 w-4" />
            </TooltipDropdownMenuTriggerButton>
            <DropdownMenuContent align="end">
                <template v-if="upcoming">
                    <DropdownMenuItem data-testid="sale-mobile-edit" @click="emit('edit', sale)"><Pencil class="mr-2 h-4 w-4" /> 编辑</DropdownMenuItem>
                    <DropdownMenuItem data-testid="sale-mobile-delete" class="text-destructive" @click="emit('remove', sale)"><Trash2 class="mr-2 h-4 w-4" /> 删除</DropdownMenuItem>
                </template>
                <DropdownMenuItem v-else data-testid="sale-mobile-end" class="text-destructive" @click="emit('end', sale)"><CircleStop class="mr-2 h-4 w-4" /> 提前结束</DropdownMenuItem>
            </DropdownMenuContent>
        </DropdownMenu>
    </div>
</template>
