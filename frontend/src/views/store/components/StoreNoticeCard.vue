<script setup lang="ts">
// StoreNoticeCard: the seller's notice under the line name on a store page, also the
// preview in the notice editor. Past six lines the text folds behind "展开全部". The contact sits
// at the top right on wide screens and at the bottom on phones.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { ChevronDown, ChevronUp, Megaphone } from 'lucide-vue-next';
import type { StoreNoticeView } from '@/types/storeNotice';
import { sanitizeStoreNoticeHTML } from '@/utils/storeNoticeHtml';
import StoreContactButton from './StoreContactButton.vue';

const props = defineProps<{
    notice: StoreNoticeView;
}>();

const body = ref<HTMLElement | null>(null);
const folds = ref(false);
const expanded = ref(false);
const html = computed(() => sanitizeStoreNoticeHTML(props.notice.content ?? ''));

// Six lines of the body's line height; measured, since the text wraps by the screen width.
async function measure() {
    await nextTick();
    const element = body.value;
    if (!element) {
        folds.value = false;
        return;
    }
    const lineHeight = Number.parseFloat(getComputedStyle(element).lineHeight) || 22;
    folds.value = element.scrollHeight > lineHeight * 6 + 1;
}

watch(html, () => {
    expanded.value = false;
    void measure();
});
onMounted(measure);
</script>

<template>
    <section
        data-testid="store-notice"
        class="overflow-hidden rounded-xl border border-border/75 bg-card/90 shadow-sm"
        aria-label="商城公告"
    >
        <div class="flex items-center justify-between gap-3 border-b border-border/50 bg-muted/20 px-4 py-3 sm:px-5">
            <h2 class="flex min-w-0 items-center gap-2.5 text-sm font-semibold text-foreground">
                <span class="flex h-6 w-6 shrink-0 items-center justify-center rounded-md bg-primary/12 text-primary">
                    <Megaphone class="h-3.5 w-3.5" />
                </span>
                <span data-testid="store-notice-title" class="truncate">{{ notice.title || '公告' }}</span>
            </h2>
            <div v-if="notice.contact" data-testid="store-notice-contact-wide" class="hidden shrink-0 sm:block">
                <StoreContactButton :contact="notice.contact" />
            </div>
        </div>
        <div v-if="html || notice.contact" class="px-4 py-3.5 sm:px-5">
            <div
                v-if="html"
                ref="body"
                data-testid="store-notice-body"
                class="store-notice-body overflow-hidden break-words text-[13px] leading-[22px] text-foreground/85"
                :class="folds && !expanded ? 'max-h-[132px]' : ''"
                v-html="html"
            />
            <button
                v-if="folds"
                type="button"
                data-testid="store-notice-toggle"
                class="mt-2 inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
                @click="expanded = !expanded"
            >
                <template v-if="expanded"><ChevronUp class="h-3.5 w-3.5" /> 收起</template>
                <template v-else><ChevronDown class="h-3.5 w-3.5" /> 展开全部</template>
            </button>
            <div v-if="notice.contact" data-testid="store-notice-contact-phone" class="mt-3 sm:hidden">
                <StoreContactButton :contact="notice.contact" />
            </div>
        </div>
    </section>
</template>

<style scoped>
.store-notice-body :deep(p) {
    margin: 0;
}
.store-notice-body :deep(p + p),
.store-notice-body :deep(p + ul),
.store-notice-body :deep(p + ol) {
    margin-top: 0.375rem;
}
.store-notice-body :deep(ul) {
    list-style: disc;
    padding-left: 1.25rem;
}
.store-notice-body :deep(ol) {
    list-style: decimal;
    padding-left: 1.25rem;
}
.store-notice-body :deep(li + li) {
    margin-top: 0.125rem;
}
.store-notice-body :deep(a) {
    color: hsl(var(--primary));
    text-decoration: underline;
    text-underline-offset: 2px;
}
</style>
