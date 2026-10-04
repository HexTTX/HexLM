/******************************************************************************
 *  File: frontend/src/views/profile/alert/WebhookDingtalkAdvancedDialog.vue
 *  Description: Vue component WebhookDingtalkAdvancedDialog for WebhookDingtalkAdvancedDialog, with script setup and template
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

const dingtalkAdvancedConfigFields: {
    key: string;
    label: string;
    kind: "text" | "password";
    placeholder?: string;
}[] = [
    {
        key: "secret",
        label: "加签密钥 Secret",
        kind: "password",
        placeholder: "SEC...",
    },
    {
        key: "keyword",
        label: "关键词",
        kind: "text",
        placeholder: "安全设置关键词",
    },
];
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent
            :show-close="false"
            class="max-w-2xl"
            data-testid="webhook-dingtalk-advanced-dialog"
        >
            <DialogHeaderRow
                test-id="webhook-dingtalk-advanced"
                :icon="SlidersHorizontal"
                title="钉钉更多配置"
                description="加签密钥和安全关键词；不填写时只使用 Webhook 地址"
            />

            <div class="grid gap-3 md:grid-cols-2">
                <div
                    v-for="(field, fieldIndex) in dingtalkAdvancedConfigFields"
                    :key="field.key"
                    class="min-w-0 space-y-1.5"
                >
                    <Label
                        :for="`webhook-dingtalk-advanced-${fieldIndex}`"
                        class="text-xs text-muted-foreground"
                    >
                        {{ field.label }}
                    </Label>
                    <Input
                        :model-value="String(config[field.key] ?? '')"
                        :id="`webhook-dingtalk-advanced-${fieldIndex}`"
                        :name="`hexlm-dingtalk-advanced-${fieldIndex}`"
                        :class="[
                            'h-9 min-w-0 bg-card/50 pl-3.5 text-xs sm:h-8',
                        ]"
                        :type="field.kind === 'password' ? 'password' : 'text'"
                        :autocomplete="
                            'off'
                        "
                        :spellcheck="field.kind === 'password' ? 'false' : undefined"
                        :data-lpignore="
                            field.kind === 'password' ? 'true' : undefined
                        "
                        :data-1p-ignore="
                            field.kind === 'password' ? 'true' : undefined
                        "
                        :placeholder="field.placeholder"
                        :data-testid="`webhook-dingtalk-advanced-field-${field.key}`"
                        @update:model-value="config[field.key] = String($event)"
                    />
                </div>
            </div>

            <DialogFooter>
                <Button
                    type="button"
                    class="sm:h-8 sm:px-3 sm:py-0"
                    data-testid="webhook-dingtalk-advanced-confirm-button"
                    @click="emit('update:open', false)"
                >
                    确认
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
