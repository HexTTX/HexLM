/******************************************************************************
 *  File: frontend/src/components/IdenticonAvatar.vue
 *  Description: Vue component IdenticonAvatar for IdenticonAvatar, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { computed } from 'vue';
import { cn } from '@/lib/utils';

type AvatarSize = 'xs' | 'sm' | 'md';
type AvatarKind = 'admin' | 'agent' | 'user';

const props = withDefaults(defineProps<{
    seed: string | number | null | undefined;
    size?: AvatarSize;
    kind?: AvatarKind;
    label?: string;
    class?: string;
}>(), {
    size: 'sm',
    kind: 'user',
    label: '用户头像',
});

const normalizedSeed = computed(() => String(props.seed ?? '').trim());
const hasSeed = computed(() => normalizedSeed.value.length > 0);

const hashSeed = (value: string) => {
    let hash = 2166136261;
    for (const character of value) {
        hash ^= character.codePointAt(0) ?? 0;
        hash = Math.imul(hash, 16777619);
    }
    return hash >>> 0;
};

const hash = computed(() => hashSeed(normalizedSeed.value || 'empty-identicon'));
const hue = computed(() => hash.value % 360);
const patternBits = computed(() => {
    let value = hash.value || 1;
    return Array.from({ length: 15 }, (_, index) => {
        value = Math.imul(value ^ (index + 1), 1103515245) + 12345;
        return (value >>> 0) % 3 !== 0;
    });
});

const cells = computed(() => {
    const output: Array<{ x: number; y: number; on: boolean }> = [];

    for (let y = 0; y < 5; y += 1) {
        for (let x = 0; x < 3; x += 1) {
            const on = patternBits.value[y * 3 + x] ?? false;
            output.push({ x, y, on });
            if (x < 2) {
                output.push({ x: 4 - x, y, on });
            }
        }
    }

    return output;
});

const sizeClass = computed(() => ({
    xs: 'h-6 w-6',
    sm: 'h-8 w-8',
    md: 'h-10 w-10',
}[props.size]));

const fillColor = computed(() => `hsl(${hue.value}, 70%, 44%)`);
const backgroundColor = computed(() => `hsl(${hue.value}, 70%, 94%)`);
const kindClass = computed(() => ({
    admin: 'rounded-md',
    agent: 'rounded-lg',
    user: 'rounded-full',
}[props.kind]));
</script>

<template>
    <span
        :class="cn(
            'relative inline-flex shrink-0 items-center justify-center border border-border/60 bg-muted/40',
            sizeClass,
            kindClass,
            props.class
        )"
    >
        <span class="absolute inset-0 overflow-hidden rounded-[inherit]">
            <svg
                v-if="hasSeed"
                viewBox="0 0 5 5"
                role="img"
                :aria-label="label"
                class="h-full w-full"
                shape-rendering="crispEdges"
                :style="{ backgroundColor }"
            >
                <rect
                    v-for="cell in cells"
                    :key="`${cell.x}-${cell.y}`"
                    :x="cell.x"
                    :y="cell.y"
                    width="1"
                    height="1"
                    :fill="cell.on ? fillColor : 'transparent'"
                    :data-identicon-cell="cell.on ? 'on' : 'off'"
                />
            </svg>
            <svg
                v-else
                data-testid="identicon-placeholder"
                viewBox="0 0 5 5"
                role="img"
                :aria-label="label"
                class="h-full w-full bg-muted"
                shape-rendering="crispEdges"
            >
                <rect x="1" y="1" width="1" height="1" class="fill-muted-foreground/40" />
                <rect x="3" y="1" width="1" height="1" class="fill-muted-foreground/40" />
                <rect x="2" y="2" width="1" height="1" class="fill-muted-foreground/30" />
                <rect x="1" y="3" width="3" height="1" class="fill-muted-foreground/30" />
            </svg>
        </span>
    </span>
</template>
