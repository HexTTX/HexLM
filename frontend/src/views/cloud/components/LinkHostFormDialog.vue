<script setup lang="ts">
// LinkHostFormDialog: creates a hosted link or changes its address, lock and note. The key is
// only typed on creation: terminals fetch the link by it, so it never changes afterwards.
import { computed, reactive, watch } from 'vue';
import { Link2, Loader2, Pencil } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useToast } from '@/composables/useToast';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { cloudVarKeyValid } from '@/types/cloudVar';
import { linkUrlValid, type LinkHost, type LinkHostLimits } from '@/types/linkHost';

export interface LinkHostFormPayload {
    key: string;
    target_url: string;
    required_feat: string;
    note: string;
}

// The select needs a value for "no lock"; the empty string is what the server stores.
const NO_LOCK = '__open__';

const props = defineProps<{
    open: boolean;
    // The link being edited; null creates a new one.
    entry: LinkHost | null;
    limits: LinkHostLimits;
    // The feature codes the line uses, for the lock.
    features: string[];
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: LinkHostFormPayload];
}>();

const toast = useToast();
const form = reactive({ key: '', url: '', lock: NO_LOCK, note: '' });
const editing = computed(() => Boolean(props.entry));
const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];

// A lock the line no longer uses still shows, so saving does not drop it silently.
const lockOptions = computed(() => {
    const codes = new Set(props.features);
    if (props.entry?.required_feat) codes.add(props.entry.required_feat);
    return [...codes].sort((a, b) => a.localeCompare(b));
});
const urlInvalid = computed(() => form.url.trim() !== '' && !linkUrlValid(form.url.trim(), props.limits.max_url_chars));

watch(() => props.open, open => {
    if (!open) return;
    const current = props.entry;
    Object.assign(form, {
        key: current?.key ?? '',
        url: current?.target_url ?? '',
        lock: current?.required_feat || NO_LOCK,
        note: current?.note ?? '',
    });
}, { immediate: true });

function focusFirstField(event: Event) {
    event.preventDefault();
    document.getElementById(editing.value ? 'link-host-form-url' : 'link-host-form-key')?.focus();
}

function submit() {
    const key = form.key.trim();
    const url = form.url.trim();
    if (!editing.value && !cloudVarKeyValid(key, props.limits.max_key_chars)) {
        toast.warning(`键名只能用字母、数字与 . _ -，最多 ${props.limits.max_key_chars} 个字符`);
        return;
    }
    if (!linkUrlValid(url, props.limits.max_url_chars)) {
        // Short enough for one line on phones; the field's own hint names http and https.
        toast.warning('链接要是完整的网址');
        return;
    }
    const note = form.note.trim();
    if ([...note].length > props.limits.max_note_chars) {
        toast.warning(`备注最多 ${props.limits.max_note_chars} 个字符`);
        return;
    }
    emit('submit', { key, target_url: url, required_feat: form.lock === NO_LOCK ? '' : form.lock, note });
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="link-host-form-dialog" :show-close="false" class="max-w-[640px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirstField">
            <DialogHeaderRow
                test-id="link-host-form"
                :icon="editing ? Pencil : Link2"
                :title="editing ? '编辑直链' : '新建直链'"
                description="终端按键名取链接，改完即生效"
            />
            <div data-testid="link-host-form-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <div class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_12rem]">
                    <div class="space-y-1.5">
                        <Label for="link-host-form-key" class="block text-xs font-medium text-muted-foreground">键名</Label>
                        <Input
                            id="link-host-form-key"
                            v-model="form.key"
                            data-testid="link-host-form-key"
                            :readonly="editing"
                            :maxlength="limits.max_key_chars"
                            autocomplete="off"
                            spellcheck="false"
                            :class="[...inputClass, 'font-mono', editing ? 'cursor-default opacity-70' : '']"
                        />
                    </div>
                    <div class="space-y-1.5">
                        <Label id="link-host-form-lock-label" class="block text-xs font-medium text-muted-foreground">功能锁</Label>
                        <Select v-model="form.lock">
                            <SelectTrigger data-testid="link-host-form-lock" aria-labelledby="link-host-form-lock-label" :class="['app-control-panel h-9 w-full sm:h-8', dialogSelectTriggerClass]">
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
                    <Label for="link-host-form-url" class="block text-xs font-medium text-muted-foreground">链接</Label>
                    <Input
                        id="link-host-form-url"
                        v-model="form.url"
                        data-testid="link-host-form-url"
                        type="url"
                        :maxlength="limits.max_url_chars"
                        autocomplete="off"
                        spellcheck="false"
                        placeholder="https://"
                        :class="[...inputClass, 'font-mono']"
                    />
                    <p v-if="urlInvalid" data-testid="link-host-form-url-invalid" class="truncate text-[11px] text-warning">
                        <span class="sm:hidden">要是完整的 http 或 https 地址</span>
                        <span class="hidden sm:inline">要是完整的 http 或 https 地址，不能有空格</span>
                    </p>
                </div>
                <div class="space-y-1.5">
                    <Label for="link-host-form-note" class="block text-xs font-medium text-muted-foreground">备注</Label>
                    <Input
                        id="link-host-form-note"
                        v-model="form.note"
                        data-testid="link-host-form-note"
                        :maxlength="limits.max_note_chars"
                        autocomplete="off"
                        placeholder="只给自己看，终端不下发"
                        :class="inputClass"
                    />
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="link-host-form-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    {{ editing ? '保存' : '创建' }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
