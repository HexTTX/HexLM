/******************************************************************************
 *  File: frontend/src/views/profile/alert/WebhookGenericAdvancedDialog.vue
 *  Description: Vue component WebhookGenericAdvancedDialog for WebhookGenericAdvancedDialog, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-04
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

const genericAdvancedConfigFields: {
    key: string;
    label: string;
    kind: "text" | "url";
    placeholder?: string;
}[] = [
    {
        key: "headersJson",
        label: "请求 Headers JSON",
        kind: "text",
        placeholder: '{"Authorization":"Bearer ..."}',
    },
];
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent
            :show-close="false"
            class="max-w-2xl"
            data-testid="webhook-generic-advanced-dialog"
        >
            <DialogHeaderRow
                test-id="webhook-generic-advanced"
                :icon="SlidersHorizontal"
                title="通用钩子更多配置"
                description="自定义请求头；不填写时只发送默认 Webhook 请求"
            />

            <div class="grid gap-3 md:grid-cols-2">
                <div
                    v-for="(field, fieldIndex) in genericAdvancedConfigFields"
                    :key="field.key"
                    class="min-w-0 space-y-1.5"
                >
                    <Label
                        :for="`webhook-generic-advanced-${fieldIndex}`"
                        class="text-xs text-muted-foreground"
                    >
                        {{ field.label }}
                    </Label>
                    <Input
                        :model-value="String(config[field.key] ?? '')"
                        :id="`webhook-generic-advanced-${fieldIndex}`"
                        :name="`hexlm-generic-advanced-${fieldIndex}`"
                        class="h-9 min-w-0 bg-card/50 pl-3.5 text-xs sm:h-8"
                        :type="field.kind"
                        autocomplete="off"
                        :placeholder="field.placeholder"
                        :data-testid="`webhook-generic-advanced-field-${field.key}`"
                        @update:model-value="config[field.key] = String($event)"
                    />
                </div>
            </div>

            <DialogFooter>
                <Button
                    type="button"
                    class="sm:h-8 sm:px-3 sm:py-0"
                    data-testid="webhook-generic-advanced-confirm-button"
                    @click="emit('update:open', false)"
                >
                    确认
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
