<script setup lang="ts">
// FuncFormDialog: adds a cloud function or changes where it sits and its lock. The identifier is
// only typed on creation: clients ask credentials by it, so it never changes afterwards.
import { computed, reactive, watch } from 'vue';
import { Code2, Loader2, Pencil } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useToast } from '@/composables/useToast';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { funcIdValid, funcNameValid, funcRegionValid, type CloudFunction } from '@/types/cloudFunction';

export interface FuncFormPayload {
    function_id: string;
    region: string;
    function_name: string;
    required_feat: string;
}

// The select needs a value for "no lock"; the empty string is what the server stores.
const NO_LOCK = '__open__';

const props = defineProps<{
    open: boolean;
    // The function being edited; null adds a new one.
    item: CloudFunction | null;
    // The feature codes the line uses, for the lock.
    features: string[];
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: FuncFormPayload];
}>();

const toast = useToast();
const form = reactive({ functionId: '', region: '', functionName: '', lock: NO_LOCK });
const editing = computed(() => Boolean(props.item));
const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md font-mono sm:h-8', dialogInputClass];

// A lock the line no longer uses still shows, so saving does not drop it silently.
const lockOptions = computed(() => {
    const codes = new Set(props.features);
    if (props.item?.required_feat) codes.add(props.item.required_feat);
    return [...codes].sort((a, b) => a.localeCompare(b));
});

watch(() => props.open, open => {
    if (!open) return;
    const current = props.item;
    Object.assign(form, {
        functionId: current?.function_id ?? '',
        region: current?.region ?? '',
        functionName: current?.function_name ?? '',
        lock: current?.required_feat || NO_LOCK,
    });
}, { immediate: true });

function focusFirstField(event: Event) {
    event.preventDefault();
    document.getElementById(editing.value ? 'func-form-region' : 'func-form-id')?.focus();
}

function submit() {
    const functionId = form.functionId.trim();
    const region = form.region.trim();
    const functionName = form.functionName.trim();
    if (!editing.value && !funcIdValid(functionId)) {
        toast.warning('函数标识只收字母、数字、下划线与连字符，最多 64 个字符');
        return;
    }
    if (!funcRegionValid(region)) {
        toast.warning('地域形如 cn-hangzhou');
        return;
    }
    if (!funcNameValid(functionName)) {
        toast.warning('函数名以字母或下划线开头，只收字母、数字、下划线与连字符');
        return;
    }
    emit('submit', { function_id: functionId, region, function_name: functionName, required_feat: form.lock === NO_LOCK ? '' : form.lock });
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="func-form-dialog" :show-close="false" class="max-w-[640px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirstField">
            <DialogHeaderRow
                test-id="func-form"
                :icon="editing ? Pencil : Code2"
                :title="editing ? '编辑函数' : '添加函数'"
                description="客户端按函数标识要凭证，调用地址由账号与地域推出"
            />
            <form id="func-form" data-testid="func-form-body" class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_12rem] sm:border-y sm:border-border/60 sm:py-2" @submit.prevent="submit">
                <div class="space-y-1.5">
                    <Label for="func-form-id" class="block text-xs font-medium text-muted-foreground">函数标识</Label>
                    <Input
                        id="func-form-id"
                        v-model="form.functionId"
                        data-testid="func-form-id"
                        :readonly="editing"
                        maxlength="64"
                        autocomplete="off"
                        spellcheck="false"
                        placeholder="客户端用它要凭证"
                        :class="[...inputClass, editing ? 'cursor-default opacity-70' : '']"
                    />
                </div>
                <div class="space-y-1.5">
                    <Label for="func-form-region" class="block text-xs font-medium text-muted-foreground">地域</Label>
                    <Input id="func-form-region" v-model="form.region" data-testid="func-form-region" maxlength="32" autocomplete="off" spellcheck="false" placeholder="cn-hangzhou" :class="inputClass" />
                </div>
                <div class="space-y-1.5">
                    <Label for="func-form-name" class="block text-xs font-medium text-muted-foreground">阿里云函数名</Label>
                    <Input id="func-form-name" v-model="form.functionName" data-testid="func-form-name" maxlength="128" autocomplete="off" spellcheck="false" :class="inputClass" />
                </div>
                <div class="space-y-1.5">
                    <Label id="func-form-lock-label" class="block text-xs font-medium text-muted-foreground">功能锁</Label>
                    <Select v-model="form.lock">
                        <SelectTrigger data-testid="func-form-lock" aria-labelledby="func-form-lock-label" :class="['app-control-panel h-9 w-full sm:h-8', dialogSelectTriggerClass]">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem :value="NO_LOCK">不上锁</SelectItem>
                            <SelectItem v-for="code in lockOptions" :key="code" :value="code">{{ code }}</SelectItem>
                        </SelectContent>
                    </Select>
                </div>
            </form>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="func-form-submit" type="submit" form="func-form" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    {{ editing ? '保存' : '添加' }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
