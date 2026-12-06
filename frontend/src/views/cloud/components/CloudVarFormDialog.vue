<script setup lang="ts">
// CloudVarFormDialog: creates a line key or changes its value, lock and note. The key is only
// typed on creation: terminals read it by name, so it never changes afterwards.
import { computed, reactive, watch } from 'vue';
import { Loader2, Pencil, Sliders } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import { useToast } from '@/composables/useToast';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { cloudVarKeyValid, formatKilobytes, jsonState, utf8Bytes, type CloudVar, type CloudVarLimits } from '@/types/cloudVar';

export interface CloudVarFormPayload {
    key: string;
    value: string;
    required_feat: string;
    note: string;
}

// The select needs a value for "no lock"; the empty string is what the server stores.
const NO_LOCK = '__open__';

const props = defineProps<{
    open: boolean;
    // The key being edited; null creates a new one.
    entry: CloudVar | null;
    limits: CloudVarLimits;
    // The feature codes the line uses, for the lock.
    features: string[];
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: CloudVarFormPayload];
}>();

const toast = useToast();
const form = reactive({ key: '', value: '', lock: NO_LOCK, note: '' });
const editing = computed(() => Boolean(props.entry));
const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];

// A lock the line no longer uses still shows, so saving does not drop it silently.
const lockOptions = computed(() => {
    const codes = new Set(props.features);
    if (props.entry?.required_feat) codes.add(props.entry.required_feat);
    return [...codes].sort((a, b) => a.localeCompare(b));
});
const valueBytes = computed(() => utf8Bytes(form.value));
const overSize = computed(() => valueBytes.value > props.limits.max_value_bytes);
const json = computed(() => jsonState(form.value));

watch(() => props.open, open => {
    if (!open) return;
    const current = props.entry;
    Object.assign(form, {
        key: current?.key ?? '',
        value: current?.value ?? '',
        lock: current?.required_feat || NO_LOCK,
        note: current?.note ?? '',
    });
}, { immediate: true });

function focusFirstField(event: Event) {
    event.preventDefault();
    document.getElementById(editing.value ? 'cloud-var-form-value' : 'cloud-var-form-key')?.focus();
}

function formatJSON() {
    if (json.value !== 'valid') return;
    form.value = JSON.stringify(JSON.parse(form.value), null, 2);
}

function submit() {
    const key = form.key.trim();
    if (!editing.value && !cloudVarKeyValid(key, props.limits.max_key_chars)) {
        toast.warning(`键名只能用字母、数字与 . _ -，最多 ${props.limits.max_key_chars} 个字符`);
        return;
    }
    if (overSize.value) {
        toast.warning(`值最多 ${formatKilobytes(props.limits.max_value_bytes)}`);
        return;
    }
    const note = form.note.trim();
    if ([...note].length > props.limits.max_note_chars) {
        toast.warning(`备注最多 ${props.limits.max_note_chars} 个字符`);
        return;
    }
    emit('submit', { key, value: form.value, required_feat: form.lock === NO_LOCK ? '' : form.lock, note });
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="cloud-var-form-dialog" :show-close="false" class="max-w-[720px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirstField">
            <DialogHeaderRow
                test-id="cloud-var-form"
                :icon="editing ? Pencil : Sliders"
                :title="editing ? '编辑配置' : '新建配置'"
                description="终端按键名读取，改完即生效"
            />
            <div data-testid="cloud-var-form-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <div class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_12rem]">
                    <div class="space-y-1.5">
                        <Label for="cloud-var-form-key" class="block text-xs font-medium text-muted-foreground">键名</Label>
                        <Input
                            id="cloud-var-form-key"
                            v-model="form.key"
                            data-testid="cloud-var-form-key"
                            :readonly="editing"
                            :maxlength="limits.max_key_chars"
                            autocomplete="off"
                            spellcheck="false"
                            :class="[...inputClass, 'font-mono', editing ? 'cursor-default opacity-70' : '']"
                        />
                    </div>
                    <div class="space-y-1.5">
                        <Label id="cloud-var-form-lock-label" class="block text-xs font-medium text-muted-foreground">功能锁</Label>
                        <Select v-model="form.lock">
                            <SelectTrigger data-testid="cloud-var-form-lock" aria-labelledby="cloud-var-form-lock-label" :class="['app-control-panel h-9 w-full sm:h-8', dialogSelectTriggerClass]">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem :value="NO_LOCK">不上锁</SelectItem>
                                <SelectItem v-for="code in lockOptions" :key="code" :value="code">{{ code }}</SelectItem>
                            </SelectContent>
                        </Select>
                    </div>
                </div>
                <div class="space-y-1.5">
                    <div class="flex items-center justify-between gap-2">
                        <Label for="cloud-var-form-value" class="block text-xs font-medium text-muted-foreground">值</Label>
                        <Button
                            data-testid="cloud-var-form-format"
                            variant="ghost"
                            size="sm"
                            class="h-6 px-2 text-xs"
                            :disabled="json !== 'valid'"
                            @click="formatJSON"
                        >格式化</Button>
                    </div>
                    <Textarea
                        id="cloud-var-form-value"
                        v-model="form.value"
                        data-testid="cloud-var-form-value"
                        rows="8"
                        spellcheck="false"
                        :class="['app-control-panel min-h-[10rem] w-full min-w-0 resize-y rounded-md font-mono text-xs', dialogTextareaClass]"
                    />
                    <div class="flex items-center justify-between gap-2 text-[11px]">
                        <p v-if="json === 'invalid'" data-testid="cloud-var-form-json-invalid" class="truncate text-warning">
                            <span class="sm:hidden">不是合法的 JSON</span>
                            <span class="hidden sm:inline">不是合法的 JSON，终端拿到的是原样文本</span>
                        </p>
                        <span v-else />
                        <span data-testid="cloud-var-form-size" :class="['shrink-0 font-mono tabular-nums', overSize ? 'text-destructive' : 'text-muted-foreground']">
                            {{ formatKilobytes(valueBytes) }} / {{ formatKilobytes(limits.max_value_bytes) }}
                        </span>
                    </div>
                </div>
                <div class="space-y-1.5">
                    <Label for="cloud-var-form-note" class="block text-xs font-medium text-muted-foreground">备注</Label>
                    <Input
                        id="cloud-var-form-note"
                        v-model="form.note"
                        data-testid="cloud-var-form-note"
                        :maxlength="limits.max_note_chars"
                        autocomplete="off"
                        placeholder="只给自己看，终端不下发"
                        :class="inputClass"
                    />
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="cloud-var-form-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    {{ editing ? '保存' : '创建' }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
