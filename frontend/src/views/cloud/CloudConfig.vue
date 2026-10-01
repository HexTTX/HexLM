<script setup lang="ts">
// CloudConfig: holds the dynamic config menu slot while the new page is being designed.
import { Sliders } from 'lucide-vue-next';
import { Card, CardContent } from '@/components/ui/card';
import ListEmptyState from '@/components/ListEmptyState.vue';
</script>

<template>
    <div data-testid="cloud-config-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <Card class="app-content-panel shadow-none border-muted">
            <CardContent class="p-0">
                <ListEmptyState data-testid="cloud-config-designing" :icon="Sliders" message="正在设计中..." />
            </CardContent>
        </Card>
    </div>
</template>
