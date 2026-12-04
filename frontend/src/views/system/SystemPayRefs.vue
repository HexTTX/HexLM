<script setup lang="ts">
// SystemPayRefs: the 各线挑用 block under the 收款配置 list. Each line picks one config per wallet or
// follows the default; a pick saves at once. A picked config that was disabled, or a wallet with
// nothing to fall to, is marked in the warning color.
import { reactive } from 'vue';
import { Route } from 'lucide-vue-next';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Card, CardContent } from '@/components/ui/card';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import {
    PAY_CHANNEL_LABELS,
    PAY_WALLETS,
    PAY_WALLET_LABELS,
    type MerchantConfigView,
    type PayRefItem,
    type PayRefWallet,
    type PayWallet,
} from '@/types/merchantConfig';
import { getErrorMessage } from '@/utils/errors';
import { PAY_WALLET_ICONS, merchantDefaultFor, merchantPickable } from './merchantDisplay';

const props = defineProps<{
    items: PayRefItem[];
    configs: MerchantConfigView[];
    // Whether the lines were read at least once; a failed refresh keeps showing them.
    loaded: boolean;
    error: string;
    readonly?: boolean;
}>();

const emit = defineEmits<{
    saved: [item: PayRefItem];
    retry: [];
}>();

// A select item needs a value; following the default is stored as an empty pick.
const FOLLOW_DEFAULT = '__default__';

const toast = useToast();
// The value being saved for a line's wallet, shown until the server answers.
const pending = reactive<Record<string, string>>({});

const cellKey = (line: PayRefItem, wallet: PayWallet) => `${line.app_id}:${wallet}`;

function selected(line: PayRefItem, wallet: PayWallet): string {
    const id = pending[cellKey(line, wallet)] ?? line.wallets[wallet].picked_id;
    return id || FOLLOW_DEFAULT;
}

// While a line follows the default, or its pick is disabled, the server's effective config is the
// default; otherwise the default is worked out from the configs.
function defaultName(ref: PayRefWallet, wallet: PayWallet): string {
    if (!ref.picked_id || ref.picked_disabled) return ref.effective_name;
    return merchantDefaultFor(props.configs, wallet)?.name ?? '';
}

function mark(ref: PayRefWallet): string {
    if (!ref.effective_id) return '收不了';
    if (ref.fallback || ref.picked_disabled) return '已停用，正在按默认回落';
    return '';
}

// What the closed select shows: the pick's name with its channel in small text, or "按默认" with
// the config it falls to.
function shown(line: PayRefItem, wallet: PayWallet): { name: string; hint: string } {
    const ref = line.wallets[wallet];
    const id = selected(line, wallet);
    if (id === FOLLOW_DEFAULT) return { name: '按默认', hint: defaultName(ref, wallet) || '没有默认' };
    if (id === ref.picked_id && ref.picked_disabled) return { name: ref.picked_name, hint: '已停用' };
    const config = props.configs.find(item => item.merchant_config_id === id);
    return { name: config?.name ?? ref.picked_name, hint: config ? PAY_CHANNEL_LABELS[config.pay_channel] : '' };
}

async function pick(line: PayRefItem, wallet: PayWallet, value: unknown) {
    const id = value === FOLLOW_DEFAULT ? '' : String(value ?? '');
    const key = cellKey(line, wallet);
    if (key in pending || id === line.wallets[wallet].picked_id) return;
    pending[key] = id;
    try {
        const res = await api.put<PayRefItem>(`system/pay-refs/${encodeURIComponent(line.app_id)}`, { wallet, merchant_config_id: id });
        emit('saved', res.data);
        toast.success('已保存');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '保存失败，请稍后重试'));
    } finally {
        delete pending[key];
    }
}
</script>

<template>
    <Card data-testid="pay-refs" class="app-content-panel shadow-none border-muted">
        <CardContent class="p-0">
            <div data-testid="pay-refs-header" class="flex items-center gap-2 border-b border-border/60 bg-muted/15 px-3 py-2 text-xs">
                <Route class="h-3.5 w-3.5 shrink-0 text-primary" />
                <span class="font-semibold text-foreground">各线挑用</span>
                <span class="hidden truncate text-muted-foreground sm:inline">每条线每种钱包挑一套，不挑就按默认</span>
                <span class="truncate text-muted-foreground sm:hidden">不挑就按默认</span>
            </div>
            <div v-if="error" class="p-3">
                <StaleDataAlert
                    data-testid="pay-refs-error"
                    embedded
                    :title="loaded ? '当前显示的是上次成功加载的挑用' : '各线挑用暂时不可用'"
                    :message="error"
                    @retry="emit('retry')"
                />
            </div>
            <template v-if="loaded">
                <p v-if="items.length === 0" data-testid="pay-refs-empty" class="px-3 py-2.5 text-xs text-muted-foreground">还没有软件线</p>
                <div v-else class="divide-y">
                    <div
                        v-for="line in items"
                        :key="line.app_id"
                        data-testid="pay-ref-row"
                        :data-app="line.app_id"
                        class="grid gap-x-3 gap-y-2 px-3 py-2.5 transition-colors hover:bg-muted/30 sm:grid-cols-2 lg:grid-cols-[minmax(160px,1fr)_minmax(0,1.4fr)_minmax(0,1.4fr)] lg:items-end"
                    >
                        <div data-testid="pay-ref-line" class="min-w-0 sm:col-span-2 lg:col-span-1 lg:self-center">
                            <p class="truncate text-sm font-semibold text-foreground">{{ line.name }}</p>
                            <p class="truncate font-mono text-[11px] text-muted-foreground">{{ line.app_id }}</p>
                        </div>
                        <div
                            v-for="wallet in PAY_WALLETS"
                            :key="wallet"
                            data-testid="pay-ref-cell"
                            :data-wallet="wallet"
                            class="min-w-0 space-y-1"
                        >
                            <div class="flex h-4 items-center justify-between gap-2 text-[11px]">
                                <span :id="`pay-ref-${line.app_id}-${wallet}-label`" class="flex shrink-0 items-center gap-1 text-muted-foreground">
                                    <component :is="PAY_WALLET_ICONS[wallet]" class="h-3 w-3 text-primary" />{{ PAY_WALLET_LABELS[wallet] }}
                                </span>
                                <span v-if="mark(line.wallets[wallet])" data-testid="pay-ref-mark" class="truncate text-warning">{{ mark(line.wallets[wallet]) }}</span>
                            </div>
                            <Select
                                :model-value="selected(line, wallet)"
                                :disabled="readonly || cellKey(line, wallet) in pending"
                                @update:model-value="value => pick(line, wallet, value)"
                            >
                                <SelectTrigger
                                    :data-testid="`pay-ref-select-${wallet}`"
                                    :aria-labelledby="`pay-ref-${line.app_id}-${wallet}-label`"
                                    :class="['h-9 w-full text-xs lg:h-8', dialogSelectTriggerClass]"
                                >
                                    <SelectValue>
                                        <span data-testid="pay-ref-value" class="truncate">
                                            {{ shown(line, wallet).name }}<span class="ml-1.5 text-muted-foreground">{{ shown(line, wallet).hint }}</span>
                                        </span>
                                    </SelectValue>
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem :value="FOLLOW_DEFAULT" data-testid="pay-ref-option-default">
                                        按默认<span class="ml-1.5 text-xs text-muted-foreground">{{ defaultName(line.wallets[wallet], wallet) || '没有默认' }}</span>
                                    </SelectItem>
                                    <SelectItem
                                        v-for="config in merchantPickable(configs, wallet)"
                                        :key="config.merchant_config_id"
                                        :value="config.merchant_config_id"
                                        data-testid="pay-ref-option"
                                    >
                                        {{ config.name }}<span class="ml-1.5 text-xs text-muted-foreground">{{ PAY_CHANNEL_LABELS[config.pay_channel] }}</span>
                                    </SelectItem>
                                    <SelectItem
                                        v-if="line.wallets[wallet].picked_disabled"
                                        :value="line.wallets[wallet].picked_id"
                                        disabled
                                        data-testid="pay-ref-option-disabled"
                                    >
                                        {{ line.wallets[wallet].picked_name }}<span class="ml-1.5 text-xs text-muted-foreground">已停用</span>
                                    </SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                    </div>
                </div>
            </template>
        </CardContent>
    </Card>
</template>
