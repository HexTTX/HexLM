<script setup lang="ts">
// StoreShell: the frame of the buyer pages: the line's name and icon on top and the page below,
// in the buyer's own light or dark scheme rather than anything an admin chose in this browser.
import { computed, onBeforeUnmount, onMounted } from 'vue';
import { storeIconImage } from '@/types/store';

const props = defineProps<{
    lineName?: string;
    lineIcon?: string;
}>();

const icon = computed(() => storeIconImage(props.lineIcon ?? ''));
const initial = computed(() => Array.from((props.lineName ?? '').trim())[0] ?? '');

let scheme: MediaQueryList | null = null;

function applyScheme() {
    document.documentElement.classList.toggle('dark', scheme?.matches === true);
}

onMounted(() => {
    scheme = window.matchMedia?.('(prefers-color-scheme: dark)') ?? null;
    applyScheme();
    scheme?.addEventListener?.('change', applyScheme);
});

onBeforeUnmount(() => {
    scheme?.removeEventListener?.('change', applyScheme);
});
</script>

<template>
    <div data-testid="store-shell" class="min-h-dvh bg-background text-foreground">
        <header class="border-b border-border/60 bg-card">
            <div class="mx-auto flex h-14 max-w-5xl items-center gap-3 px-4">
                <img v-if="icon" data-testid="store-shell-icon" :src="icon" alt="" class="h-8 w-8 shrink-0 rounded-md object-cover" />
                <span
                    v-else-if="initial"
                    data-testid="store-shell-initial"
                    class="flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-primary/15 text-sm font-bold text-primary"
                >{{ initial }}</span>
                <h1 data-testid="store-shell-name" class="min-w-0 flex-1 truncate text-base font-semibold">{{ lineName }}</h1>
                <slot name="actions" />
            </div>
        </header>
        <main class="mx-auto max-w-5xl px-4 py-4 md:py-6">
            <slot />
        </main>
    </div>
</template>
