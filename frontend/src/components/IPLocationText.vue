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
    中国电信: 'ip-carrier-telecom',
    中国移动: 'ip-carrier-mobile',
    中国联通: 'ip-carrier-unicom',
    中国广电: 'ip-carrier-broadnet',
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

<style scoped>
.ip-carrier-telecom {
    color: #1677ff;
    background-color: rgb(22 119 255 / 0.08);
}

.ip-carrier-mobile {
    color: #1296db;
    background: linear-gradient(90deg, rgb(18 150 219 / 0.1), rgb(51 169 91 / 0.1));
}

.ip-carrier-unicom {
    color: #e60012;
    background-color: rgb(230 0 18 / 0.08);
}

.ip-carrier-broadnet {
    color: #0066b3;
    background: linear-gradient(90deg, rgb(0 102 179 / 0.1), rgb(51 169 91 / 0.08), rgb(230 0 18 / 0.08));
}
</style>
