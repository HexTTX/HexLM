<script setup lang="ts">
// EnterpriseFormDialog: opens an organization by name and member mode, or renames one and lowers
// its seats. Seats and the end date come from seat orders; a new organization starts with none.
// The member mode is chosen once and only shown afterwards.
import { computed, reactive, watch } from 'vue';
import { Building2, Loader2, Pencil } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { MEMBER_MODE_OPTIONS, type Enterprise, type MemberMode } from '@/types/enterprise';
import { cn } from '@/lib/utils';

// A new organization sends its name and member mode; an edit sends the name and the seats.
export interface EnterpriseFormPayload {
    name: string;
    member_mode?: MemberMode;
    seat_cap?: number;
}

const MAX_NAME = 64;

const props = defineProps<{
    open: boolean;
    // The organization being edited; null opens a new one.
    enterprise: Enterprise | null;
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: EnterpriseFormPayload];
}>();

const toast = useToast();
const form = reactive({ name: '', seat_cap: '', member_mode: 'shared' as MemberMode });
const editing = computed(() => Boolean(props.enterprise));
const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];

watch(() => props.open, open => {
    if (!open) return;
    const current = props.enterprise;
    Object.assign(form, { name: current?.name ?? '', seat_cap: current ? String(current.seat_cap) : '', member_mode: current?.member_mode ?? 'shared' });
}, { immediate: true });

function focusFirstField(event: Event) {
    event.preventDefault();
    document.getElementById('enterprise-form-name')?.focus();
}

function submit() {
    const name = form.name.trim();
    if (!name) {
        toast.warning('先填企业名称');
        return;
    }
    const current = props.enterprise;
    if (!current) {
        emit('submit', { name, member_mode: form.member_mode });
        return;
    }
    const typed = String(form.seat_cap).trim();
    const seats = Number(typed);
    if (typed === '' || !Number.isInteger(seats) || seats < 0) {
        toast.warning('席位数填 0 或正整数');
        return;
    }
    if (seats > current.seat_cap) {
        toast.warning(`这里只能调低席位，最多 ${current.seat_cap}；加席位开加购单`);
        return;
    }
    emit('submit', { name, seat_cap: seats });
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="enterprise-form-dialog" :show-close="false" class="max-w-[620px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirstField">
            <DialogHeaderRow
                test-id="enterprise-form"
                :icon="editing ? Pencil : Building2"
                :title="editing ? '编辑企业' : '新建企业'"
                :description="editing ? '改名称，或调低席位数' : '开第一张续期单才开通席位'"
            />
            <div data-testid="enterprise-form-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <div :class="['grid gap-3', editing ? 'sm:grid-cols-[minmax(0,1fr)_7rem]' : '']">
                    <div class="space-y-1.5">
                        <Label for="enterprise-form-name" class="block text-xs font-bold opacity-70">名称</Label>
                        <Input id="enterprise-form-name" v-model="form.name" data-testid="enterprise-form-name" :maxlength="MAX_NAME" autocomplete="off" :class="inputClass" />
                    </div>
                    <div v-if="editing" class="space-y-1.5">
                        <Label for="enterprise-form-seats" class="block text-xs font-bold opacity-70">席位数</Label>
                        <Input
                            id="enterprise-form-seats"
                            v-model="form.seat_cap"
                            data-testid="enterprise-form-seats"
                            type="number"
                            min="0"
                            :max="enterprise?.seat_cap"
                            inputmode="numeric"
                            :class="inputClass"
                        />
                    </div>
                </div>
                <div class="space-y-1.5">
                    <p id="enterprise-form-mode-label" class="text-xs font-bold opacity-70">成员形态</p>
                    <div data-testid="enterprise-form-mode" role="radiogroup" aria-labelledby="enterprise-form-mode-label" class="grid grid-cols-2 gap-2">
                        <label
                            v-for="option in MEMBER_MODE_OPTIONS"
                            :key="option.value"
                            :data-testid="`enterprise-form-mode-${option.value}`"
                            :class="cn(
                                'flex h-9 min-w-0 items-center gap-2 rounded-md border px-3 text-xs sm:h-8',
                                form.member_mode === option.value ? 'border-primary bg-primary/5' : 'border-border/70',
                                editing ? 'cursor-default opacity-70' : 'cursor-pointer hover:border-primary/40',
                            )"
                        >
                            <input v-model="form.member_mode" type="radio" name="enterprise-form-mode" class="accent-primary" :value="option.value" :disabled="editing" />
                            <span class="shrink-0 font-medium text-foreground">{{ option.label }}</span>
                            <span class="hidden min-w-0 truncate text-muted-foreground sm:inline">{{ option.hint }}</span>
                        </label>
                    </div>
                </div>
                <p data-testid="enterprise-form-hint" class="text-[10px] text-muted-foreground">
                    <template v-if="editing">
                        <span class="sm:hidden">调低席位不踢人；加席位开加购单</span>
                        <span class="hidden sm:inline">调低席位不踢人，已在线的下线后才按新席位数排队；加席位开加购单</span>
                    </template>
                    <template v-else>
                        <span class="sm:hidden">成员形态建好后不能改</span>
                        <span class="hidden sm:inline">名称在这条线上不能重复，成员形态建好后不能改；建好后在右上角开续期单，钱到了登记收款才开通</span>
                    </template>
                </p>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="enterprise-form-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    {{ editing ? '保存' : '创建' }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
