/******************************************************************************
 *  File: frontend/src/components/UserIdentity.vue
 *  Description: Vue component UserIdentity for UserIdentity, with script setup and template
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
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import { cn } from '@/lib/utils';

type AvatarSize = 'xs' | 'sm' | 'md';
type AvatarKind = 'admin' | 'agent' | 'user';

const props = withDefaults(defineProps<{
    seed: string | number | null | undefined;
    name?: string | null;
    idText?: string | number | null;
    idPrefix?: string;
    size?: AvatarSize;
    kind?: AvatarKind;
    class?: string;
    nameClass?: string;
    idClass?: string;
}>(), {
    name: '',
    idText: '',
    idPrefix: '',
    size: 'sm',
    kind: 'user',
});
</script>

<template>
    <div :class="cn('flex min-w-0 items-center gap-2', props.class)">
        <IdenticonAvatar
            :seed="seed"
            :size="size"
            :kind="kind"
            :label="`${name || idText || '未知用户'}头像`"
        />
        <div class="min-w-0">
            <p :class="cn('truncate text-sm font-medium', nameClass)">
                {{ name || '-' }}
            </p>
            <p :class="cn('truncate text-xs text-muted-foreground font-mono', idClass)">
                <template v-if="idText">
                    {{ idPrefix ? `${idPrefix} ${idText}` : idText }}
                </template>
                <template v-else>-</template>
            </p>
        </div>
    </div>
</template>
