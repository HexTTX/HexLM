/******************************************************************************
 *  File: frontend/src/views/system/SystemNotifyChannelTabs.vue
 *  Description: Vue component SystemNotifyChannelTabs for SystemNotifyChannelTabs, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-02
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
import { Mail, MessageSquare } from 'lucide-vue-next';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';

type NotificationChannel = 'email' | 'sms';

const props = defineProps<{
    modelValue: NotificationChannel;
}>();

const emit = defineEmits<{
    'update:modelValue': [value: NotificationChannel];
}>();

const model = computed({
    get: () => props.modelValue,
    set: (value: NotificationChannel) => emit('update:modelValue', value),
});
</script>

<template>
    <Tabs v-model="model" class="shrink-0">
        <TabsList
            data-testid="system-notify-channel-tabs"
            aria-label="通知渠道"
            class="grid grid-cols-2 rounded-lg border border-border/50 bg-background/70 p-1"
        >
            <TabsTrigger
                value="email"
                data-testid="system-notify-channel-email-tab"
                class="flex items-center gap-1.5 px-2.5 py-1 text-xs font-medium"
                @click="model = 'email'"
            >
                <Mail class="h-3.5 w-3.5" />
                邮箱
            </TabsTrigger>
            <TabsTrigger
                value="sms"
                data-testid="system-notify-channel-sms-tab"
                class="flex items-center gap-1.5 px-2.5 py-1 text-xs font-medium"
                @click="model = 'sms'"
            >
                <MessageSquare class="h-3.5 w-3.5" />
                短信
            </TabsTrigger>
        </TabsList>
    </Tabs>
</template>
