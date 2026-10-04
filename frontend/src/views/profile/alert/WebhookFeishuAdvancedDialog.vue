/******************************************************************************
 *  File: frontend/src/views/profile/alert/WebhookFeishuAdvancedDialog.vue
 *  Description: Vue component WebhookFeishuAdvancedDialog for WebhookFeishuAdvancedDialog, with script setup and template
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
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent
            :show-close="false"
            class="max-w-2xl"
            data-testid="webhook-feishu-advanced-dialog"
        >
            <DialogHeaderRow
                test-id="webhook-feishu-advanced"
                :icon="SlidersHorizontal"
                title="飞书更多配置"
                description="签名密钥；不填写时只使用 Webhook 地址"
            />

            <div class="grid gap-3 md:grid-cols-2">
                <div class="min-w-0 space-y-1.5">
                    <Label
                        for="webhook-feishu-advanced-secret"
                        class="text-xs text-muted-foreground"
                    >
                        签名密钥 Secret
                    </Label>
                    <Input
                        :model-value="String(config.secret ?? '')"
                        id="webhook-feishu-advanced-secret"
                        name="hexlm-feishu-advanced-secret"
                        class="h-9 min-w-0 bg-card/50 pl-3.5 text-xs sm:h-8"
                        type="password"
                        autocomplete="off"
                        spellcheck="false"
                        data-lpignore="true"
                        data-1p-ignore="true"
                        placeholder="启用签名校验时填写"
                        data-testid="webhook-feishu-advanced-field-secret"
                        @update:model-value="config.secret = String($event)"
                    />
                </div>
            </div>

            <DialogFooter>
                <Button
                    type="button"
                    class="sm:h-8 sm:px-3 sm:py-0"
                    data-testid="webhook-feishu-advanced-confirm-button"
                    @click="emit('update:open', false)"
                >
                    确认
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
