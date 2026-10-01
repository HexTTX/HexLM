<script setup lang="ts">
// MerchantSecretField: one write-only key of a merchant config. A stored key shows as 已录入; only
// 更换 brings up an empty input, and leaving that input empty keeps the stored key.
import { nextTick, ref } from 'vue';
import { Eye, EyeOff, ShieldCheck } from 'lucide-vue-next';
import { Button, TooltipButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { dialogInputClass, dialogTextareaClass } from '@/lib/dialogFormStyles';

const props = withDefaults(defineProps<{
    id: string;
    label: string;
    placeholder: string;
    // The server already holds this key.
    stored: boolean;
    // PEM keys are pasted over several lines.
    multiline?: boolean;
    invalid?: string;
}>(), {
    multiline: false,
    invalid: '',
});

const value = defineModel<string>({ required: true });
const replacing = defineModel<boolean>('replacing', { default: false });

const visible = ref(false);

async function startReplace() {
    replacing.value = true;
    await nextTick();
    document.getElementById(props.id)?.focus();
}

function cancelReplace() {
    value.value = '';
    replacing.value = false;
}
</script>

<template>
    <div class="min-w-0 space-y-1.5">
        <div class="flex h-5 items-center justify-between gap-2">
            <Label :id="`${id}-label`" :for="stored && !replacing ? undefined : id" class="text-xs">
                {{ label }}<span v-if="!stored" class="ml-0.5 text-destructive">*</span>
            </Label>
            <div class="flex items-center gap-1">
                <Button
                    v-if="stored && replacing"
                    :data-testid="`${id}-cancel`"
                    variant="ghost"
                    size="sm"
                    class="h-5 px-1.5 text-[11px] text-muted-foreground"
                    @click="cancelReplace"
                >
                    取消
                </Button>
                <TooltipButton
                    v-if="!multiline && (!stored || replacing)"
                    variant="ghost"
                    size="icon"
                    :label="visible ? `隐藏${label}` : `显示${label}`"
                    class="h-5 w-5"
                    @click="visible = !visible"
                >
                    <component :is="visible ? Eye : EyeOff" class="w-3 h-3" />
                </TooltipButton>
            </div>
        </div>
        <div
            v-if="stored && !replacing"
            :data-testid="`${id}-stored`"
            role="group"
            :aria-labelledby="`${id}-label`"
            class="flex h-9 min-w-0 items-center gap-2 rounded-md border border-dashed border-border/60 bg-background/40 pl-3 pr-1 text-sm"
        >
            <ShieldCheck class="h-3.5 w-3.5 shrink-0 text-success" />
            <span class="truncate text-muted-foreground">已录入</span>
            <Button :data-testid="`${id}-replace`" variant="ghost" size="sm" class="ml-auto h-7 px-2 text-xs text-primary hover:text-primary" @click="startReplace">更换</Button>
        </div>
        <Textarea
            v-else-if="multiline"
            :id="id"
            v-model="value"
            :data-testid="id"
            autocomplete="off"
            spellcheck="false"
            data-lpignore="true"
            data-1p-ignore="true"
            :placeholder="stored ? '粘贴新的密钥，留空则不换' : placeholder"
            :class="['h-24 resize-none font-mono text-xs', dialogTextareaClass]"
        />
        <Input
            v-else
            :id="id"
            v-model="value"
            :data-testid="id"
            :type="visible ? 'text' : 'password'"
            autocomplete="new-password"
            spellcheck="false"
            data-lpignore="true"
            data-1p-ignore="true"
            :placeholder="stored ? '填新的密钥，留空则不换' : placeholder"
            :class="['h-9 font-mono text-xs', dialogInputClass]"
        />
        <p v-if="invalid" :data-testid="`${id}-invalid`" class="truncate text-[11px] text-warning">{{ invalid }}</p>
    </div>
</template>
