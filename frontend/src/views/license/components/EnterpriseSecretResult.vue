<script setup lang="ts">
// EnterpriseSecretResult: shows a password or card number the server hands out once; it closes only
// through "我已保存，关闭".
import { useClipboard } from '@vueuse/core';
import { Check, Copy, KeyRound } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { useToast } from '@/composables/useToast';

export interface EnterpriseSecret {
    title: string;
    // Whose secret it is, under the title.
    name: string;
    // The heading of the panel, such as "新口令（仅显示一次）".
    label: string;
    rows: Array<{ label: string; value: string }>;
}

defineProps<{
    result: EnterpriseSecret | null;
}>();

const emit = defineEmits<{
    close: [];
}>();

const toast = useToast();
const { copy } = useClipboard();

function copyValue(row: { label: string; value: string }) {
    copy(row.value);
    toast.success(`已复制${row.label}`);
}
</script>

<template>
    <Dialog v-if="result" :open="true" @update:open="open => { if (!open) emit('close'); }">
        <DialogContent data-testid="enterprise-secret-result" :dismissible="false" class="max-w-[520px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center text-success">
                    <Check class="w-5 h-5 mr-2" />
                    {{ result.title }}
                </DialogTitle>
                <DialogDescription>{{ result.name }}</DialogDescription>
            </DialogHeader>
            <div class="space-y-3 rounded-lg border border-warning/40 bg-warning/10 p-4">
                <div class="flex items-center text-xs font-bold text-warning">
                    <KeyRound class="w-3.5 h-3.5 mr-1.5" />
                    {{ result.label }}
                </div>
                <div v-for="row in result.rows" :key="row.label" class="flex items-center gap-2">
                    <code data-testid="enterprise-secret-value" class="flex-1 select-all break-all font-mono text-base font-bold text-foreground">{{ row.value }}</code>
                    <Button variant="outline" size="sm" class="h-8" @click="copyValue(row)">
                        <Copy class="w-3.5 h-3.5 mr-1" /> 复制
                    </Button>
                </div>
            </div>
            <DialogFooter class="sm:border-t sm:pt-4">
                <Button data-testid="enterprise-secret-close" @click="emit('close')">我已保存，关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
