<script setup lang="ts">
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Key } from 'lucide-vue-next';

interface Props {
    open: boolean;
    modelValue: string;
    inputClass: string;
}

interface Emits {
    (e: 'update:open', value: boolean): void;
    (e: 'update:model-value', value: string): void;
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
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9 text-sm text-muted-foreground">
                    版本密钥用于标识 API 请求方式，客户端可通过此密钥适配不同的请求格式。
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                        使用说明
                    </span>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <div class="max-w-[320px] space-y-1.5">
                        <Label class="block text-xs font-bold text-muted-foreground uppercase">版本密钥</Label>
                        <Input
                            :model-value="props.modelValue"
                            placeholder="输入版本密钥"
                            :class="['h-9 w-full min-w-0 rounded-md font-mono', props.inputClass]"
                            @update:model-value="emit('update:model-value', String($event))"
                        />
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        版本密钥
                    </span>
                </div>
                <div class="flex justify-end gap-2 pt-1">
                    <Button variant="outline" size="sm" @click="emit('update:open', false)">取消</Button>
                    <Button size="sm" @click="emit('save')">保存</Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>
