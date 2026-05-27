<script setup lang="ts">
import type { Component } from 'vue';

withDefaults(defineProps<{
    icon: Component;
    message: string;
    compact?: boolean;
}>(), {
    compact: false,
});
</script>

<template>
    <div class="text-center text-muted-foreground" :class="compact ? 'py-12' : 'py-16'">
        <component :is="icon" class="w-12 h-12 mx-auto mb-4 text-muted-foreground/30" />
        <p class="text-sm">
            {{ message }}
        </p>
        <div v-if="$slots.default" class="mt-4">
            <slot />
        </div>
    </div>
</template>
