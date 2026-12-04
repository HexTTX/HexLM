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
    <div data-testid="store-shell" class="relative min-h-dvh bg-background text-foreground">
        <!-- Subtle top ambient wash so the storefront feels intentional in both dark and light mode. -->
        <div
            aria-hidden="true"
            class="pointer-events-none fixed inset-x-0 top-0 h-72 bg-[radial-gradient(ellipse_75%_65%_at_50%_-15%,hsl(var(--primary)/0.11),transparent_72%)]"
        />
        <header class="sticky top-0 z-20 border-b border-border/60 bg-card/85 backdrop-blur-md">
            <div class="mx-auto flex h-16 max-w-5xl items-center gap-3 px-4 sm:px-6">
                <img v-if="icon" data-testid="store-shell-icon" :src="icon" alt="" class="h-9 w-9 shrink-0 rounded-xl border border-border/60 object-cover shadow-sm" />
                <span
                    v-else-if="initial"
                    data-testid="store-shell-initial"
                    class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-primary/25 bg-primary/15 text-sm font-bold text-primary shadow-sm"
                >{{ initial }}</span>
                <div class="flex min-w-0 flex-1 items-center gap-2.5">
                    <h1 data-testid="store-shell-name" class="min-w-0 truncate text-base font-semibold tracking-tight">{{ lineName }}</h1>
                    <span v-if="lineName" class="hidden shrink-0 rounded-full border border-border/70 bg-muted/40 px-2 py-0.5 text-[11px] font-medium text-muted-foreground sm:inline-flex">
                        官方发卡
                    </span>
                </div>
                <slot name="actions" />
            </div>
        </header>
        <main class="relative mx-auto max-w-5xl px-4 py-5 sm:px-6 md:py-8">
            <slot />
        </main>
    </div>
</template>
