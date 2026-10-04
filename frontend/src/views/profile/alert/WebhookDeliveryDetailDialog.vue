/******************************************************************************
 *  File: frontend/src/views/profile/alert/WebhookDeliveryDetailDialog.vue
 *  Description: Vue component WebhookDeliveryDetailDialog for WebhookDeliveryDetailDialog, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-03
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { ref } from "vue";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Loader2, RotateCcw } from "lucide-vue-next";
import { formatDateTime } from "@/utils/formatters";
import { formatWebhookEventType } from "./webhookEventLabels";

interface WebhookDeliveryDTO {
    delivery_id: string;
    event_type: string;
    status: string;
    response_status?: number;
    attempts: number;
    level: string;
    created_at?: string;
    request_summary?: string;
    response_body_excerpt?: string;
    error_message?: string;
    channel_id: string;
}

defineProps<{
    open: boolean;
    delivery: WebhookDeliveryDTO | null;
    replaying?: boolean;
}>();

defineEmits<{
    "update:open": [value: boolean];
    replay: [deliveryID: string];
}>();

const detailTab = ref<"request" | "response">("request");

const formatDeliveryTime = (value?: string) => {
    const formatted = formatDateTime(value);
    return formatted === "-" ? "未知" : formatted;
};
</script>

<template>
    <Dialog :open="open" @update:open="$emit('update:open', $event)">
        <DialogContent
            class="max-w-2xl"
            data-testid="webhook-delivery-detail-dialog"
        >
            <DialogHeader>
                <DialogTitle>{{
                    delivery
                        ? formatWebhookEventType(delivery.event_type)
                        : "钩子日志详情"
                }}</DialogTitle>
                <DialogDescription>
                    查看本次钩子投递的请求摘要、发送时间、响应状态和响应内容。
                </DialogDescription>
            </DialogHeader>
            <div v-if="delivery" class="space-y-3">
                <div class="grid grid-cols-2 gap-2 md:grid-cols-4">
                    <div
                        class="flex h-8 items-center justify-between gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5"
                    >
                        <span class="text-[10px] text-muted-foreground"
                            >状态</span
                        >
                        <span class="text-xs font-medium">{{
                            delivery.status
                        }}</span>
                    </div>
                    <div
                        class="flex h-8 items-center justify-between gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5"
                    >
                        <span class="text-[10px] text-muted-foreground"
                            >响应</span
                        >
                        <span class="text-xs font-medium">{{
                            delivery.response_status || 0
                        }}</span>
                    </div>
                    <div
                        class="flex h-8 items-center justify-between gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5"
                    >
                        <span class="text-[10px] text-muted-foreground"
                            >尝试</span
                        >
                        <span class="text-xs font-medium"
                            >{{ delivery.attempts }}次</span
                        >
                    </div>
                    <div
                        class="flex h-8 items-center justify-between gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5"
                    >
                        <span class="text-[10px] text-muted-foreground"
                            >等级</span
                        >
                        <span class="text-xs font-medium">{{
                            delivery.level
                        }}</span>
                    </div>
                </div>
                <div
                    class="rounded-md border border-border/60 bg-muted/30 px-2.5 py-2 text-xs"
                >
                    <span class="text-muted-foreground">发送时间</span>
                    <span class="ml-2">{{
                        formatDeliveryTime(delivery.created_at)
                    }}</span>
                </div>
                <div
                    data-testid="webhook-delivery-detail-tabs"
                    class="h-8 rounded-md border border-primary/20 bg-primary/5"
                >
                    <Tabs v-model="detailTab" class="h-full w-full">
                        <TabsList class="webhook-delivery-detail-tabs-list grid h-full w-full grid-cols-2 rounded-md border-0 bg-transparent p-0.5">
                            <TabsTrigger
                                value="request"
                                data-testid="webhook-delivery-detail-request-tab"
                                class="h-full rounded py-0 text-[11px] leading-none"
                                @click="detailTab = 'request'"
                            >
                                请求
                            </TabsTrigger>
                            <TabsTrigger
                                value="response"
                                data-testid="webhook-delivery-detail-response-tab"
                                class="h-full rounded py-0 text-[11px] leading-none"
                                @click="detailTab = 'response'"
                            >
                                响应
                            </TabsTrigger>
                        </TabsList>
                    </Tabs>
                </div>
                <div v-if="detailTab === 'request'" class="space-y-2">
                    <div class="text-xs text-muted-foreground">请求摘要</div>
                    <pre
                        class="max-h-56 overflow-auto whitespace-pre-wrap break-all rounded-lg bg-zinc-950 p-3 text-xs text-zinc-100"
                    ><code>{{ delivery.request_summary || '无请求摘要' }}</code></pre>
                    <div
                        class="flex min-w-0 items-center gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5 py-2 text-xs"
                        data-testid="webhook-delivery-channel-card"
                    >
                        <div class="flex min-w-0 flex-1 items-center gap-2">
                            <span class="shrink-0 text-muted-foreground"
                                >渠道 ID</span
                            >
                            <span class="min-w-0 truncate font-mono">{{
                                delivery.channel_id
                            }}</span>
                        </div>
                        <Button
                            v-if="delivery.status === 'failed'"
                            type="button"
                            class="ml-auto h-8 shrink-0"
                            :disabled="replaying"
                            data-testid="webhook-delivery-replay-button"
                            @click="$emit('replay', delivery.delivery_id)"
                        >
                            <Loader2
                                v-if="replaying"
                                class="mr-2 h-3.5 w-3.5 animate-spin"
                            />
                            <RotateCcw v-else class="mr-2 h-3.5 w-3.5" />
                            重放
                        </Button>
                    </div>
                </div>
                <div v-else class="space-y-2">
                    <div class="text-xs text-muted-foreground">
                        第三方响应原文（已脱敏）
                    </div>
                    <pre
                        class="max-h-72 overflow-auto whitespace-pre-wrap break-all rounded-lg bg-zinc-950 p-3 text-xs text-zinc-100"
                    ><code>{{ delivery.response_body_excerpt || delivery.error_message || '无响应内容' }}</code></pre>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>

<style scoped>
.webhook-delivery-detail-tabs-list :deep(.hexlm-tabs-indicator) {
    inset-block-start: 0.125rem;
}
</style>
