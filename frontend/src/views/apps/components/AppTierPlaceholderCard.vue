<script setup lang="ts">
// AppTierPlaceholderCard: titled card for a 阶梯分级 section whose content is still being designed.
import type { Component } from 'vue';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import ListEmptyState from '@/components/ListEmptyState.vue';
import { PencilRuler } from 'lucide-vue-next';

const props = defineProps<{
    title: string;
    icon: Component;
}>();
</script>

<template>
    <Card class="app-content-panel min-w-0 shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center">
                <component :is="props.icon" class="w-5 h-5 mr-2 text-primary" /> {{ props.title }}
            </CardTitle>
        </CardHeader>
        <CardContent class="pt-1">
            <ListEmptyState :icon="PencilRuler" message="正在设计中" />
        </CardContent>
    </Card>
</template>
