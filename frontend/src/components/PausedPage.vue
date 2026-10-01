<script setup lang="ts">
// PausedPage: stands in for a page taken offline while its feature is rebuilt, so the menu entry
// still opens and says why instead of failing against a removed endpoint.
import { PauseCircle } from 'lucide-vue-next';
import { Card, CardContent } from '@/components/ui/card';

withDefaults(defineProps<{
    title: string;
    description: string;
    // Same meaning in fewer words, for phones where the description would wrap.
    shortDescription?: string;
}>(), {
    shortDescription: '',
});
</script>

<template>
    <div class="flex flex-1 min-h-0 items-center justify-center overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
        <Card data-testid="paused-page" class="app-content-panel w-full max-w-md border-muted shadow-none">
            <CardContent class="flex flex-col items-center px-4 py-10 text-center sm:px-8">
                <div class="mb-4 flex h-14 w-14 items-center justify-center rounded-full bg-primary/10 text-primary">
                    <PauseCircle class="h-7 w-7" />
                </div>
                <h2 data-testid="paused-page-title" class="text-base font-semibold text-foreground">{{ title }}</h2>
                <p data-testid="paused-page-description" class="mt-2 text-sm text-muted-foreground">
                    <template v-if="shortDescription">
                        <span class="hidden sm:inline">{{ description }}</span>
                        <span class="sm:hidden">{{ shortDescription }}</span>
                    </template>
                    <template v-else>{{ description }}</template>
                </p>
            </CardContent>
        </Card>
    </div>
</template>
