/******************************************************************************
 *  File: frontend/src/views/apps/components/AppShopLinkDialog.vue
 *  Description: Vue component AppShopLinkDialog for AppShopLinkDialog, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-29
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
import { Link2, Shuffle } from 'lucide-vue-next';

interface Props {
    open: boolean;
    prefix: string;
    modelValue: string;
    inputClass: string;
    saving: boolean;
}

interface Emits {
    (e: 'update:open', value: boolean): void;
    (e: 'update:model-value', value: string): void;
    (e: 'randomize'): void;
    (e: 'save'): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();
</script>

<template>
    <Dialog :open="props.open" @update:open="emit('update:open', $event)">
        <DialogContent :show-close="false" class="max-w-[520px]">
            <DialogHeaderRow test-id="app-shop-link" :icon="Link2" title="编辑销售链接" description="设置销售链接的公开短码" class="pr-1" />
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1">
                <div class="rounded-lg border border-border/60 bg-muted/10 p-3 text-sm text-muted-foreground">
                    <div class="flex items-start justify-between gap-3">
                        <span class="max-sm:hidden">销售链接由固定访问地址和公开短码组成。</span>
                        <span class="sm:hidden">链接由固定地址和公开短码组成</span>
                        <span class="inline-flex shrink-0 items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                            使用说明
                        </span>
                    </div>
                    <p class="mt-1.5">固定地址：<span class="break-all font-mono text-foreground" aria-label="销售链接固定前缀">{{ props.prefix }}</span></p>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 p-3">
                    <div class="w-full space-y-1.5">
                        <Label for="shop-link-short-code" class="block text-xs font-bold text-muted-foreground uppercase">公开短码</Label>
                        <div class="flex items-center gap-2">
                            <Input
                                id="shop-link-short-code"
                                :model-value="props.modelValue"
                                placeholder="mora-8567"
                                maxlength="9"
                                :class="['h-9 min-w-0 flex-1 rounded-md font-mono text-sm sm:h-8', props.inputClass]"
                                aria-label="销售链接短码"
                                @update:model-value="emit('update:model-value', String($event))"
                            />
                            <TooltipButton
                                label="随机生成"
                                variant="outline"
                                size="icon"
                                class="h-9 w-9 shrink-0 sm:h-8 sm:w-8"
                                :disabled="props.saving"
                                @click="emit('randomize')"
                            >
                                <Shuffle class="h-4 w-4" />
                            </TooltipButton>
                        </div>
                    </div>
                </div>
                <div class="flex flex-row-reverse justify-start gap-2 pt-1 sm:flex-row sm:justify-end">
                    <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="props.saving" @click="emit('update:open', false)">取消</Button>
                    <Button class="sm:h-8 sm:px-3 sm:py-0" :disabled="props.saving || !props.modelValue.trim()" @click="emit('save')">
                        确认
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>
