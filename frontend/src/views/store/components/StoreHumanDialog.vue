<script setup lang="ts">
// StoreHumanDialog: the picture check a buyer answers once their network has placed many orders or
// asked for many orders that are not there. Answering sends the same
// request again; a wrong answer comes back with a new picture.
import { nextTick, ref, watch } from 'vue';
import { RefreshCw, ShieldCheck } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import type { StoreQuestion } from '@/views/store/useStoreGuard';

const props = defineProps<{
    question: StoreQuestion | null;
}>();

const emit = defineEmits<{
    answer: [text: string];
    another: [];
    close: [];
}>();

const text = ref('');
const sending = ref(false);

watch(() => props.question, question => {
    text.value = '';
    sending.value = false;
    if (question) void nextTick(() => document.getElementById('store-human-answer')?.focus());
});

function submit() {
    if (!text.value.trim() || sending.value) return;
    sending.value = true;
    emit('answer', text.value);
}

function another() {
    if (sending.value) return;
    sending.value = true;
    emit('another');
}
</script>

<template>
    <Dialog :open="question !== null" @update:open="open => { if (!open) emit('close'); }">
        <DialogContent data-testid="store-human-dialog" class="max-w-[340px]">
            <DialogHeader>
                <DialogTitle class="flex items-center gap-2 text-base">
                    <ShieldCheck class="h-4 w-4 text-primary" /> 请输入图中的字符
                </DialogTitle>
                <DialogDescription class="text-xs">这个网络操作有点多，确认一下是本人</DialogDescription>
            </DialogHeader>
            <form v-if="question" class="space-y-3" @submit.prevent="submit">
                <div class="flex items-center gap-2">
                    <img data-testid="store-human-image" :src="question.image" alt="验证码" class="h-12 w-40 rounded-md border border-border bg-white" />
                    <Button type="button" data-testid="store-human-another" variant="ghost" size="sm" class="h-9 px-2 text-xs" :disabled="sending" @click="another">
                        <RefreshCw class="mr-1 h-3.5 w-3.5" /> 换一张
                    </Button>
                </div>
                <Input
                    id="store-human-answer"
                    v-model="text"
                    data-testid="store-human-answer"
                    autocomplete="off"
                    autocapitalize="off"
                    spellcheck="false"
                    maxlength="8"
                    placeholder="不区分大小写"
                    class="app-control-panel h-10 bg-background/70 font-mono"
                    :aria-invalid="question.wrong"
                />
                <p v-if="question.wrong" data-testid="store-human-wrong" class="text-xs text-destructive">答错了，换一道再试</p>
                <Button type="submit" data-testid="store-human-submit" class="w-full" :disabled="!text.trim() || sending">确定</Button>
            </form>
        </DialogContent>
    </Dialog>
</template>
