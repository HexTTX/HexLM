<script setup lang="ts">
// MerchantConfigRowItem: one merchant config in the 收款配置 list: its name and default mark over
// the channel and merchant ID, then status, last test and daily cap. Test and edit sit at the row
// end with the rest in a menu; phones fold every action into the menu.
import { computed, type Component } from 'vue';
import { CheckCircle2, CircleDashed, Loader2, MoreHorizontal, Pencil, PlugZap, Power, PowerOff, Star, Trash2, XCircle } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { useToast } from '@/composables/useToast';
import { cn } from '@/lib/utils';
import { PAY_CHANNEL_LABELS, type MerchantConfigView } from '@/types/merchantConfig';
import {
    MERCHANT_DEFAULT_BLOCKED,
    MERCHANT_DELETE_BLOCKED,
    merchantDailyCapText,
    merchantDeletable,
    merchantTestResult,
    type MerchantTestTone,
} from './merchantDisplay';
import { MERCHANT_LIST_COLUMNS } from './merchantListGrid';

const props = defineProps<{
    config: MerchantConfigView;
    testing: boolean;
    busy: boolean;
    readonly?: boolean;
}>();

const emit = defineEmits<{
    test: [config: MerchantConfigView];
    edit: [config: MerchantConfigView];
    toggle: [config: MerchantConfigView];
    'set-default': [config: MerchantConfigView];
    remove: [config: MerchantConfigView];
}>();

interface MenuEntry {
    key: string;
    label: string;
    icon: Component;
    // Why the entry cannot be used; the entry stays visible so the owner learns the reason.
    blocked: string;
    destructive?: boolean;
    run: () => void;
}

const toast = useToast();

const enabled = computed(() => props.config.status === 'Enabled');
const result = computed(() => merchantTestResult(props.config));
const capText = computed(() => merchantDailyCapText(props.config.daily_cap_minor));

const TEST_TONES: Record<MerchantTestTone, { icon: Component; text: string }> = {
    success: { icon: CheckCircle2, text: 'text-success' },
    destructive: { icon: XCircle, text: 'text-destructive' },
    muted: { icon: CircleDashed, text: 'text-muted-foreground' },
};
const testTone = computed(() => TEST_TONES[result.value.tone]);
const statusClass = computed(() => (enabled.value ? 'bg-success/10 text-success' : 'bg-muted text-muted-foreground'));

const manageEntries = computed<MenuEntry[]>(() => {
    const config = props.config;
    let defaultBlocked = '';
    if (config.is_default) defaultBlocked = '已经是默认';
    else if (!enabled.value) defaultBlocked = MERCHANT_DEFAULT_BLOCKED;
    return [
        enabled.value
            ? { key: 'disable', label: '停用', icon: PowerOff, blocked: '', run: () => emit('toggle', config) }
            : { key: 'enable', label: '启用', icon: Power, blocked: '', run: () => emit('toggle', config) },
        { key: 'set-default', label: '设为默认', icon: Star, blocked: defaultBlocked, run: () => emit('set-default', config) },
        { key: 'delete', label: '删除', icon: Trash2, blocked: merchantDeletable(config) ? '' : MERCHANT_DELETE_BLOCKED, destructive: true, run: () => emit('remove', config) },
    ];
});

// A blocked entry keeps the menu open and says why, since a phone has no hover to show the tooltip.
function pick(entry: MenuEntry, event: Event) {
    if (entry.blocked) {
        event.preventDefault();
        toast.info(entry.blocked);
        return;
    }
    entry.run();
}
</script>

<template>
    <div data-testid="merchant-row" :data-id="config.merchant_config_id" class="px-3 py-2.5 transition-colors hover:bg-muted/30 lg:px-0 lg:py-0">
        <div
            data-testid="merchant-row-grid"
            :class="['grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1.5 text-sm lg:items-stretch lg:gap-0', MERCHANT_LIST_COLUMNS]"
        >
            <div data-testid="merchant-name-cell" class="min-w-0 lg:flex lg:flex-col lg:justify-center lg:p-3 lg:py-2">
                <div class="flex min-w-0 items-center gap-2">
                    <p data-testid="merchant-name" class="truncate text-sm font-semibold text-foreground">{{ config.name }}</p>
                    <Badge v-if="config.is_default" data-testid="merchant-default-badge" variant="outline" class="h-5 shrink-0 whitespace-nowrap border-primary/40 px-1.5 text-xs font-normal text-primary">默认</Badge>
                </div>
                <p data-testid="merchant-meta" class="mt-0.5 truncate text-[11px] text-muted-foreground">
                    {{ PAY_CHANNEL_LABELS[config.pay_channel] }} · <span data-testid="merchant-id" class="font-mono">{{ config.merchant_id }}</span>
                </p>
            </div>

            <div v-if="!readonly" class="row-span-2 flex items-center justify-end lg:hidden">
                <DropdownMenu>
                    <TooltipDropdownMenuTriggerButton data-testid="merchant-mobile-menu" label="更多操作" class="h-8 w-8" :disabled="busy">
                        <Loader2 v-if="testing" class="h-4 w-4 animate-spin" />
                        <MoreHorizontal v-else class="h-4 w-4" />
                    </TooltipDropdownMenuTriggerButton>
                    <DropdownMenuContent align="end">
                        <DropdownMenuItem data-testid="merchant-mobile-test" :disabled="testing" @select="emit('test', config)"><PlugZap class="mr-2 h-4 w-4" /> 测通</DropdownMenuItem>
                        <DropdownMenuItem data-testid="merchant-mobile-edit" @select="emit('edit', config)"><Pencil class="mr-2 h-4 w-4" /> 编辑</DropdownMenuItem>
                        <DropdownMenuSeparator />
                        <HoverTooltip v-for="entry in manageEntries" :key="entry.key" :content="entry.blocked" :disabled="!entry.blocked" side="left">
                            <DropdownMenuItem
                                :data-testid="`merchant-mobile-${entry.key}`"
                                :aria-disabled="Boolean(entry.blocked)"
                                :class="cn(entry.destructive && 'text-destructive focus:text-destructive', entry.blocked && 'opacity-50')"
                                @select="pick(entry, $event)"
                            >
                                <component :is="entry.icon" class="mr-2 h-4 w-4" /> {{ entry.label }}
                            </DropdownMenuItem>
                        </HoverTooltip>
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>

            <div data-testid="merchant-summary" class="flex min-w-0 items-center gap-2 lg:hidden">
                <Badge data-testid="merchant-status-short" :class="cn('h-5 shrink-0 border-transparent px-1.5 text-xs shadow-none', statusClass)">{{ enabled ? '启用' : '停用' }}</Badge>
                <HoverTooltip :content="result.detail" :disabled="!result.detail">
                    <span data-testid="merchant-test-short" :class="cn('inline-flex shrink-0 items-center gap-1 text-xs', testTone.text)">
                        <component :is="testTone.icon" class="h-3.5 w-3.5" />{{ result.label }}
                    </span>
                </HoverTooltip>
                <span data-testid="merchant-cap-short" :class="cn('truncate text-xs tabular-nums', config.daily_cap_minor === null ? 'text-muted-foreground' : 'text-foreground')">{{ capText }}</span>
            </div>

            <div data-testid="merchant-status-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:p-2">
                <Badge data-testid="merchant-status" :class="cn('h-5 shrink-0 whitespace-nowrap border-transparent px-1.5 text-xs shadow-none', statusClass)">{{ enabled ? '启用' : '停用' }}</Badge>
            </div>

            <div data-testid="merchant-test-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:p-2">
                <HoverTooltip :content="result.detail" :disabled="!result.detail">
                    <span
                        data-testid="merchant-test"
                        :tabindex="result.detail ? 0 : undefined"
                        :class="cn('inline-flex items-center gap-1 whitespace-nowrap rounded-sm text-xs focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring', testTone.text)"
                    >
                        <component :is="testTone.icon" class="h-3.5 w-3.5" />{{ result.label }}
                    </span>
                </HoverTooltip>
            </div>

            <div data-testid="merchant-cap-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-end lg:p-3 lg:py-2">
                <span data-testid="merchant-cap" :class="cn('truncate font-mono text-xs tabular-nums', config.daily_cap_minor === null ? 'text-muted-foreground' : 'font-semibold text-foreground')">{{ capText }}</span>
            </div>

            <div data-testid="merchant-actions" class="hidden items-center justify-center gap-1 lg:flex lg:p-2">
                <template v-if="!readonly">
                <TooltipButton data-testid="merchant-test-button" label="测通" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" :disabled="testing || busy" @click="emit('test', config)">
                    <Loader2 v-if="testing" class="h-3.5 w-3.5 animate-spin" />
                    <PlugZap v-else class="h-3.5 w-3.5" />
                </TooltipButton>
                <TooltipButton data-testid="merchant-edit" label="编辑配置" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('edit', config)">
                    <Pencil class="h-3.5 w-3.5" />
                </TooltipButton>
                <DropdownMenu>
                    <TooltipDropdownMenuTriggerButton data-testid="merchant-more" label="更多操作" class="h-8 w-8 text-muted-foreground hover:text-foreground" :disabled="busy">
                        <MoreHorizontal class="h-3.5 w-3.5" />
                    </TooltipDropdownMenuTriggerButton>
                    <DropdownMenuContent align="end">
                        <HoverTooltip v-for="entry in manageEntries" :key="entry.key" :content="entry.blocked" :disabled="!entry.blocked" side="left">
                            <DropdownMenuItem
                                :data-testid="`merchant-${entry.key}`"
                                :aria-disabled="Boolean(entry.blocked)"
                                :class="cn(entry.destructive && 'text-destructive focus:text-destructive', entry.blocked && 'opacity-50')"
                                @select="pick(entry, $event)"
                            >
                                <component :is="entry.icon" class="mr-2 h-4 w-4" /> {{ entry.label }}
                            </DropdownMenuItem>
                        </HoverTooltip>
                    </DropdownMenuContent>
                </DropdownMenu>
                </template>
                <span v-else class="text-xs text-muted-foreground">只读</span>
            </div>
        </div>
    </div>
</template>
