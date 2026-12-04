<script setup lang="ts">
// CodeSignKeyDialog: registers the line's code signing public key, or replaces it. Terminals built
// before a replacement embed the old key and are offered nothing further, so replacing asks for the
// start of the current fingerprint.
import { computed, reactive, ref, watch } from 'vue';
import { KeyRound, Loader2, RefreshCcw } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { CODE_SIGN_CONFIRM_CHARS, codeSignFingerprint, decodeCodeSignKey } from '@/types/version';

const props = defineProps<{
    open: boolean;
    // The fingerprint of the key in use; empty registers the first one.
    currentFingerprint: string;
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: { public_key: string; confirm: string }];
}>();

const form = reactive({ publicKey: '', confirm: '' });
const fingerprint = ref('');
const replacing = computed(() => props.currentFingerprint !== '');
const confirmPrefix = computed(() => props.currentFingerprint.slice(0, CODE_SIGN_CONFIRM_CHARS));
const decodedKey = computed(() => decodeCodeSignKey(form.publicKey));
const keyInvalid = computed(() => form.publicKey.trim() !== '' && decodedKey.value === null);
const confirmed = computed(() => !replacing.value || form.confirm.trim().toLowerCase() === confirmPrefix.value);
const canSubmit = computed(() => decodedKey.value !== null && confirmed.value && !props.submitting);
const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md font-mono sm:h-8', dialogInputClass];

let fingerprintSeq = 0;
watch(decodedKey, async key => {
    const seq = ++fingerprintSeq;
    const result = key ? await codeSignFingerprint(key) : '';
    if (seq === fingerprintSeq) fingerprint.value = result;
});

watch(() => props.open, open => {
    if (open) Object.assign(form, { publicKey: '', confirm: '' });
}, { immediate: true });

function focusFirstField(event: Event) {
    event.preventDefault();
    document.getElementById('code-sign-key-input')?.focus();
}

function submit() {
    if (!canSubmit.value) return;
    emit('submit', { public_key: form.publicKey.trim(), confirm: form.confirm.trim() });
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="code-sign-key-dialog" :show-close="false" class="max-w-[600px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirstField">
            <DialogHeaderRow
                test-id="code-sign-key"
                :icon="replacing ? RefreshCcw : KeyRound"
                :title="replacing ? '更换代码签名公钥' : '登记代码签名公钥'"
                description="粘贴签名工具打出的公钥"
            />
            <div data-testid="code-sign-key-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <p v-if="replacing" data-testid="code-sign-key-warning" class="text-xs text-destructive">
                    <span class="hidden sm:inline">换钥前发出去的终端不再自动升级，要用户手动装新版</span>
                    <span class="sm:hidden">旧终端不再自动升级，要手动装新版</span>
                </p>
                <div class="space-y-1.5">
                    <Label for="code-sign-key-input" class="block text-xs font-bold opacity-70">公钥</Label>
                    <Input
                        id="code-sign-key-input"
                        v-model="form.publicKey"
                        data-testid="code-sign-key-input"
                        autocomplete="off"
                        spellcheck="false"
                        placeholder="hexlm-codesign keygen 打出的 public key"
                        :class="inputClass"
                    />
                    <p v-if="fingerprint" data-testid="code-sign-key-fingerprint" class="truncate text-[11px] text-muted-foreground">
                        指纹 <span class="font-mono text-foreground">{{ fingerprint }}</span>
                    </p>
                    <p v-else-if="keyInvalid" data-testid="code-sign-key-invalid" class="truncate text-[11px] text-warning">
                        不是签名工具打出的公钥
                    </p>
                </div>
                <div v-if="replacing" class="space-y-1.5">
                    <Label for="code-sign-key-confirm" class="block text-xs font-bold opacity-70">输入现用公钥指纹的前 {{ CODE_SIGN_CONFIRM_CHARS }} 位</Label>
                    <p class="select-all font-mono text-xs text-muted-foreground">{{ confirmPrefix }}</p>
                    <Input
                        id="code-sign-key-confirm"
                        v-model="form.confirm"
                        data-testid="code-sign-key-confirm"
                        autocomplete="off"
                        spellcheck="false"
                        :maxlength="CODE_SIGN_CONFIRM_CHARS"
                        :class="inputClass"
                    />
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button
                    data-testid="code-sign-key-submit"
                    :variant="replacing ? 'destructive' : 'default'"
                    class="sm:h-8 sm:px-3 sm:py-0"
                    :disabled="!canSubmit"
                    @click="submit"
                >
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    {{ replacing ? '更换' : '登记' }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
