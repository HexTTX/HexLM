<script setup lang="ts">
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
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
        <DialogContent class="max-w-[520px]">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <Key class="w-5 h-5 mr-2 text-primary" />
                    编辑版本密钥
                </DialogTitle>
            </DialogHeader>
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
                        <Label class="block text-xs font-bold text-muted-foreground uppercase">版本密钥</Label>
                        <div class="flex items-center gap-2">
                            <Input
                                :model-value="props.modelValue"
                                placeholder="输入版本密钥"
                                :class="['h-9 min-w-0 flex-1 rounded-md font-mono', props.inputClass]"
                                @update:model-value="emit('update:model-value', String($event))"
                            />
                            <Button
                                variant="outline"
                                size="icon"
                                class="h-9 w-9 shrink-0"
                                title="随机生成"
                                aria-label="随机生成"
                                tooltip="随机生成"
                                @click="emit('randomize')"
                            >
                                <Shuffle class="h-4 w-4" />
                            </Button>
                            <Button
                                variant="outline"
                                size="icon"
                                class="h-9 w-9 shrink-0"
                                title="复制密钥"
                                aria-label="复制密钥"
                                tooltip="复制密钥"
                                :disabled="!props.modelValue"
                                @click="emit('copy', props.modelValue)"
                            >
                                <Copy class="h-4 w-4" />
                            </Button>
                        </div>
                    </div>
                </div>
                <div class="flex justify-end gap-2 pt-1">
                    <Button variant="outline" size="sm" @click="emit('update:open', false)">取消</Button>
                    <Button size="sm" @click="emit('save')">确认</Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>
