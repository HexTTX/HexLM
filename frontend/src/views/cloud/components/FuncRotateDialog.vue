<script setup lang="ts">
// FuncRotateDialog: replaces only the account's AccessKey Secret; the key ID and the role stay.
import { ref, watch } from 'vue';
import { KeyRound, Loader2 } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { funcSecretValid } from '@/types/cloudFunction';

const props = defineProps<{
    open: boolean;
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [secret: string];
}>();

const toast = useToast();
const secret = ref('');

watch(() => props.open, open => {
    if (open) secret.value = '';
}, { immediate: true });

function focusField(event: Event) {
    event.preventDefault();
    document.getElementById('func-rotate-secret')?.focus();
}

function submit() {
    const value = secret.value.trim();
    if (!funcSecretValid(value)) {
        toast.warning(value ? 'AccessKey Secret 不能有空格' : '请填写新的 AccessKey Secret');
        return;
    }
    emit('submit', value);
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="func-rotate-dialog" :show-close="false" class="max-w-[480px] sm:gap-2 sm:p-6" @open-auto-focus="focusField">
            <DialogHeaderRow
                test-id="func-rotate"
                :icon="KeyRound"
                title="换密钥"
                description="只换 AccessKey Secret，ID 与角色不变"
            />
            <form id="func-rotate" data-testid="func-rotate-body" class="sm:border-y sm:border-border/60 sm:py-2" @submit.prevent="submit">
                <div class="space-y-1.5">
                    <Label for="func-rotate-secret" class="block text-xs font-medium text-muted-foreground">新的 AccessKey Secret</Label>
                    <Input
                        id="func-rotate-secret"
                        v-model="secret"
                        data-testid="func-rotate-secret"
                        type="password"
                        maxlength="128"
                        autocomplete="new-password"
                        :class="['app-control-panel h-9 w-full min-w-0 rounded-md font-mono sm:h-8', dialogInputClass]"
                    />
                </div>
            </form>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="func-rotate-submit" type="submit" form="func-rotate" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    保存
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
