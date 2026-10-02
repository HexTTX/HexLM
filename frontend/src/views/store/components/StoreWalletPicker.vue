<script setup lang="ts">
// StoreWalletPicker: the wallets a line can collect, one to pick. A line that collects none says so
// in place of the buttons.
import { CircleDollarSign } from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { STORE_WALLET_LABELS } from '@/types/store';

const props = defineProps<{
    wallets: string[];
    disabled?: boolean;
}>();

const model = defineModel<string>({ default: '' });
</script>

<template>
    <div v-if="props.wallets.length > 0" data-testid="store-wallets" role="radiogroup" aria-label="付款方式" class="grid grid-cols-2 gap-2">
        <button
            v-for="wallet in props.wallets"
            :key="wallet"
            type="button"
            role="radio"
            :data-testid="`store-wallet-${wallet}`"
            :aria-checked="model === wallet"
            :disabled="props.disabled"
            :class="cn(
                'flex h-10 items-center justify-center gap-2 rounded-md border-2 text-sm font-semibold transition-colors',
                'disabled:cursor-not-allowed disabled:opacity-50',
                model === wallet ? 'border-primary bg-primary/10 text-primary' : 'border-border bg-background text-muted-foreground hover:border-primary/40',
            )"
            @click="model = wallet"
        >
            <CircleDollarSign class="h-4 w-4" />
            {{ STORE_WALLET_LABELS[wallet] ?? wallet }}
        </button>
    </div>
    <p v-else data-testid="store-wallets-none" class="rounded-md border border-border/60 bg-muted/30 px-3 py-2 text-sm text-muted-foreground">
        卖家暂未开通在线付款
    </p>
</template>
