/******************************************************************************
 *  File: frontend/src/views/profile/alert/WebhookTelegramAdvancedDialog.vue
 *  Description: Vue component WebhookTelegramAdvancedDialog for WebhookTelegramAdvancedDialog, with script setup and template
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
import { toRef } from "vue";
import {
    Dialog,
    DialogContent,
    DialogFooter,
} from "@/components/ui/dialog";
import DialogHeaderRow from "@/components/DialogHeaderRow.vue";
import { SlidersHorizontal } from "lucide-vue-next";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Button } from "@/components/ui/button";

const props = defineProps<{
    open: boolean;
    config: Record<string, string | boolean>;
}>();

const emit = defineEmits<{
    (e: "update:open", value: boolean): void;
}>();

const config = toRef(props, "config");

const telegramAdvancedConfigFields: {
    key: string;
    label: string;
    kind: "text" | "url";
    placeholder?: string;
}[] = [
    {
        key: "apiBase",
        label: "API Base / 代理地址",
        kind: "url",
        placeholder: "例如 https://telegram-proxy.example.com",
    },
    {
        key: "messageThreadId",
        label: "话题 ID",
        kind: "text",
        placeholder: "群组话题 message_thread_id",
    },
    {
        key: "parseMode",
        label: "Parse Mode",
        kind: "text",
        placeholder: "Markdown / HTML",
    },
    {
        key: "disableWebPagePreview",
        label: "禁用链接预览",
        kind: "text",
        placeholder: "true / false",
    },
    {
        key: "disableNotification",
        label: "静默通知",
        kind: "text",
        placeholder: "true / false",
    },
];
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent
            :show-close="false"
            class="max-w-2xl"
            data-testid="webhook-telegram-advanced-dialog"
        >
            <DialogHeaderRow
                test-id="webhook-telegram-advanced"
                :icon="SlidersHorizontal"
                title="Telegram 更多配置"
                description="代理、群组话题和消息展示选项；不填写时使用 Telegram 默认行为"
            />

            <div class="grid gap-3 md:grid-cols-2">
                <div
                    v-for="(field, fieldIndex) in telegramAdvancedConfigFields"
                    :key="field.key"
                    class="min-w-0 space-y-1.5"
                >
                    <Label
                        :for="`webhook-telegram-advanced-${fieldIndex}`"
                        class="text-xs text-muted-foreground"
                    >
                        {{ field.label }}
                    </Label>
                    <Input
                        :model-value="String(config[field.key] ?? '')"
                        :id="`webhook-telegram-advanced-${fieldIndex}`"
                        :name="`hexlm-telegram-advanced-${fieldIndex}`"
                        class="h-9 min-w-0 bg-card/50 pl-3.5 text-xs sm:h-8"
                        :type="field.kind"
                        autocomplete="off"
                        :placeholder="field.placeholder"
                        :data-testid="`webhook-telegram-advanced-field-${field.key}`"
                        @update:model-value="config[field.key] = String($event)"
                    />
                </div>
            </div>

            <DialogFooter>
                <Button
                    type="button"
                    class="sm:h-8 sm:px-3 sm:py-0"
                    data-testid="webhook-telegram-advanced-confirm-button"
                    @click="emit('update:open', false)"
                >
                    确认
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
