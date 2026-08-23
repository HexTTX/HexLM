/******************************************************************************
 *  File: frontend/src/components/IPLocationText.vue
 *  Description: Vue component IPLocationText for IPLocationText, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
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
import ThemedTooltipText from '@/components/ThemedTooltipText.vue';

const props = withDefaults(defineProps<{
    ip?: string | null;
    location?: string | null;
    carrier?: string | null;
    emptyText?: string;
    locationOnly?: boolean;
    class?: string;
}>(), {
    ip: '',
    location: '',
    carrier: '',
    emptyText: '-',
    locationOnly: false,
});

const carrierClassMap: Record<string, string> = {
    中国电信: 'ip-carrier-telecom text-foreground bg-muted',
    中国移动: 'ip-carrier-mobile text-foreground bg-muted',
    中国联通: 'ip-carrier-unicom text-foreground bg-muted',
    中国广电: 'ip-carrier-broadnet text-foreground bg-muted',
};

const normalizedIP = computed(() => (props.ip || '').trim());
const normalizedLocation = computed(() => (props.location || '').trim() || '未知地区');
const carrierClass = computed(() => carrierClassMap[(props.carrier || '').trim()] || '');
const displayText = computed(() => {
    if (!normalizedIP.value) return props.emptyText;
    if (props.locationOnly) return normalizedLocation.value;
    return `${normalizedIP.value} [${normalizedLocation.value}]`;
});
</script>

<template>
    <ThemedTooltipText
        data-testid="ip-location-text"
        tooltip-test-id="ip-location-tooltip"
        :text="displayText"
        :tooltip="displayText"
        content-class="max-sm:hidden"
        :text-class="cn(
            'inline-flex max-w-full min-w-0 items-center truncate rounded px-1.5 py-0.5 font-mono text-xs leading-5 text-muted-foreground',
            carrierClass,
            props.class
        )"
    />
</template>
