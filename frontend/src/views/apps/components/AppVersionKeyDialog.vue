/******************************************************************************
 *  File: frontend/src/views/apps/components/AppVersionKeyDialog.vue
 *  Description: Vue component AppVersionKeyDialog for AppVersionKeyDialog, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { Button, TooltipButton } from '@/components/ui/button';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Dialog, DialogContent } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Copy, Key, Shuffle } from 'lucide-vue-next';

interface Props {
    open: boolean;
    modelValue: string;
    inputClass: string;
}

interface Emits {
    (e: 'update:open', value: boolean): void;
    (e: 'update:model-value', value: string): void;
    (e: 'randomize'): void;
    (e: 'copy', value: string): void;
    (e: 'save'): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();
</script>

<template>
    <Dialog :open="props.open" @update:open="emit('update:open', $event)">
        <DialogContent :show-close="false" class="max-w-[520px]">
            <DialogHeaderRow test-id="app-version-key" :icon="Key" title="编辑版本密钥" description="设置客户端请求使用的版本密钥" class="pr-1" />
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1">
                <div class="rounded-lg border border-border/60 bg-muted/10 p-3 text-sm text-muted-foreground">
                    <div class="flex items-start justify-between gap-3">
                        <span>版本密钥用于标识 API 请求方式。</span>
                        <span class="inline-flex shrink-0 items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                            使用说明
                        </span>
                    </div>
                    <p class="mt-1.5">客户端可通过此密钥适配不同的请求格式。</p>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 p-3">
                    <div class="w-full space-y-1.5">
                        <Label for="app-version-key" class="block text-xs font-bold text-muted-foreground uppercase">版本密钥</Label>
                        <div class="flex items-center gap-2">
                            <Input
                                id="app-version-key"
                                :model-value="props.modelValue"
                                placeholder="输入版本密钥"
                                :class="['h-9 min-w-0 flex-1 rounded-md font-mono sm:h-8', props.inputClass]"
                                @update:model-value="emit('update:model-value', String($event))"
                            />
                            <TooltipButton
                                label="随机生成"
                                variant="outline"
                                size="icon"
                                class="h-9 w-9 shrink-0 sm:h-8 sm:w-8"
                                @click="emit('randomize')"
                            >
                                <Shuffle class="h-4 w-4" />
                            </TooltipButton>
                            <TooltipButton
                                label="复制密钥"
                                variant="outline"
                                size="icon"
                                class="h-9 w-9 shrink-0 sm:h-8 sm:w-8"
                                :disabled="!props.modelValue"
                                @click="emit('copy', props.modelValue)"
                            >
                                <Copy class="h-4 w-4" />
                            </TooltipButton>
                        </div>
                    </div>
                </div>
                <div class="flex flex-row-reverse justify-start gap-2 pt-1 sm:flex-row sm:justify-end">
                    <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="emit('update:open', false)">取消</Button>
                    <Button class="sm:h-8 sm:px-3 sm:py-0" @click="emit('save')">确认</Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>
