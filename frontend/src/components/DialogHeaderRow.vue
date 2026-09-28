<script setup lang="ts">
// DialogHeaderRow: one-row form dialog header with an icon and title on the left and the description and close button on the right.
import type { Component, HTMLAttributes } from 'vue';
import { X } from 'lucide-vue-next';
import { DialogClose, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { cn } from '@/lib/utils';

const props = withDefaults(defineProps<{
    icon?: Component;
    title?: string;
    description: string;
    // Set when phones must still see the description: it moves under the title with this wording.
    phoneDescription?: string;
    // False for dialogs that must stay open until the caller closes them (DialogContent :dismissible="false").
    closable?: boolean;
    // Prefix for the -header, -title, -description and -close test ids.
    testId?: string;
    class?: HTMLAttributes['class'];
}>(), {
    icon: undefined,
    title: '',
    phoneDescription: '',
    closable: true,
    testId: '',
    class: undefined,
});

const testIdFor = (part: string) => (props.testId ? `${props.testId}-${part}` : undefined);
</script>

<template>
    <DialogHeader
        :data-testid="testIdFor('header')"
        :class="cn(
            'max-sm:-mb-1 flex-row items-center justify-between gap-4 space-y-0 text-left',
            props.phoneDescription && 'max-sm:flex-wrap max-sm:gap-y-1',
            props.class,
        )"
    >
        <DialogTitle :data-testid="testIdFor('title')" class="flex min-w-0 items-center text-base font-semibold">
            <component :is="props.icon" v-if="props.icon" class="mr-2 h-4 w-4 shrink-0 text-primary" />
            <span class="truncate leading-5">{{ props.title }}<slot /></span>
        </DialogTitle>
        <div :class="cn('flex shrink-0 items-center gap-2', props.phoneDescription && 'max-sm:contents')">
            <DialogDescription
                :data-testid="testIdFor('description')"
                :class="cn(
                    'whitespace-nowrap text-xs',
                    props.phoneDescription ? 'max-sm:order-last max-sm:basis-full' : 'max-sm:hidden',
                )"
            >
                <template v-if="props.phoneDescription">
                    <span class="max-sm:hidden">{{ props.description }}</span>
                    <span class="sm:hidden">{{ props.phoneDescription }}</span>
                </template>
                <template v-else>{{ props.description }}</template>
            </DialogDescription>
            <!-- DialogContent opens on the first field instead of this button; Tab reaches it last. -->
            <DialogClose
                v-if="props.closable"
                data-dialog-header-close
                :data-testid="testIdFor('close')"
                class="shrink-0 rounded-md p-0.5 text-muted-foreground opacity-70 ring-offset-background transition-colors hover:bg-muted hover:text-foreground hover:opacity-100 focus:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
            >
                <X class="h-4 w-4" />
                <span class="sr-only">Close</span>
            </DialogClose>
        </div>
    </DialogHeader>
</template>
