<script setup lang="ts">
// StoreWalletPicker: the wallets a line can collect, one to pick. A line that collects none says so
// in place of the buttons.
import { Check, CircleDollarSign, CreditCard } from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { STORE_WALLET_LABELS } from '@/types/store';

const props = defineProps<{
    wallets: string[];
    disabled?: boolean;
}>();

const model = defineModel<string>({ default: '' });
</script>

<template>
    <div v-if="props.wallets.length > 0" data-testid="store-wallets" role="radiogroup" aria-label="付款方式" class="grid grid-cols-2 gap-2.5">
        <button
            v-for="wallet in props.wallets"
            :key="wallet"
            type="button"
            role="radio"
            :data-testid="`store-wallet-${wallet}`"
            :aria-checked="model === wallet"
            :disabled="props.disabled"
            :class="cn(
                'flex h-10 items-center justify-between gap-2 rounded-lg border px-3 text-sm font-medium transition-all',
                'disabled:cursor-not-allowed disabled:opacity-50',
                model === wallet
                    ? 'border-primary bg-primary/10 text-primary ring-1 ring-primary/25'
                    : 'border-border/80 bg-background/60 text-muted-foreground hover:border-primary/40 hover:text-foreground',
            )"
            @click="model = wallet"
        >
            <span class="flex items-center gap-2 truncate">
                <CircleDollarSign class="h-4 w-4 shrink-0" />
                <span class="truncate">{{ STORE_WALLET_LABELS[wallet] ?? wallet }}</span>
            </span>
            <span
                aria-hidden="true"
                :class="cn(
                    'flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-full border',
                    model === wallet ? 'border-primary bg-primary text-primary-foreground' : 'border-border/80',
                )"
            >
                <Check v-if="model === wallet" class="h-2.5 w-2.5 stroke-[3]" />
            </span>
        </button>
    </div>
    <p v-else data-testid="store-wallets-none" class="flex items-center gap-2 rounded-lg border border-dashed border-border/80 bg-muted/20 px-3.5 py-2.5 text-xs text-muted-foreground">
        <CreditCard class="h-3.5 w-3.5 shrink-0 text-muted-foreground/75" />
        <span>卖家暂未开通在线付款</span>
    </p>
</template>
