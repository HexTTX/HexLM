/******************************************************************************
 *  File: frontend/src/views/profile/alert/WebhookDiscordAdvancedDialog.vue
 *  Description: Vue component WebhookDiscordAdvancedDialog for WebhookDiscordAdvancedDialog, with script setup and template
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

const discordAdvancedConfigFields: {
    key: string;
    label: string;
    kind: "text" | "url";
    placeholder?: string;
}[] = [
    {
        key: "username",
        label: "用户名",
        kind: "text",
        placeholder: "覆盖机器人名称",
    },
    {
        key: "avatarUrl",
        label: "头像 URL",
        kind: "url",
        placeholder: "覆盖机器人头像",
    },
    {
        key: "apiBase",
        label: "API Base / 代理地址",
        kind: "url",
        placeholder: "例如 https://discord-proxy.example.com",
    },
    {
        key: "color",
        label: "Embed 颜色",
        kind: "text",
        placeholder: "例如 #ff6b35",
    },
];
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent
            :show-close="false"
            class="max-w-2xl"
            data-testid="webhook-discord-advanced-dialog"
        >
            <DialogHeaderRow
                test-id="webhook-discord-advanced"
                :icon="SlidersHorizontal"
                title="Discord 更多配置"
                description="代理地址和 Embed 展示选项；不填写时使用 Discord 默认行为"
            />

            <div class="grid gap-3 md:grid-cols-2">
                <div
                    v-for="(field, fieldIndex) in discordAdvancedConfigFields"
                    :key="field.key"
                    class="min-w-0 space-y-1.5"
                >
                    <Label
                        :for="`webhook-discord-advanced-${fieldIndex}`"
                        class="text-xs text-muted-foreground"
                    >
                        {{ field.label }}
                    </Label>
                    <Input
                        :model-value="String(config[field.key] ?? '')"
                        :id="`webhook-discord-advanced-${fieldIndex}`"
                        :name="`hexlm-discord-advanced-${fieldIndex}`"
                        class="h-9 min-w-0 bg-card/50 pl-3.5 text-xs sm:h-8"
                        :type="field.kind"
                        autocomplete="off"
                        :placeholder="field.placeholder"
                        :data-testid="`webhook-discord-advanced-field-${field.key}`"
                        @update:model-value="config[field.key] = String($event)"
                    />
                </div>
            </div>

            <DialogFooter>
                <Button
                    type="button"
                    class="sm:h-8 sm:px-3 sm:py-0"
                    data-testid="webhook-discord-advanced-confirm-button"
                    @click="emit('update:open', false)"
                >
                    确认
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
