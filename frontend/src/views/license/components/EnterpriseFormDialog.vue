<script setup lang="ts">
// EnterpriseFormDialog: opens an organization by name, or renames one and lowers its seats. Seats
// and the end date come from seat orders; a new organization starts with none.
import { computed, reactive, watch } from 'vue';
import { Building2, Loader2, Pencil } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import type { Enterprise } from '@/types/enterprise';

// A new organization sends its name; an edit sends the name and the seats.
export interface EnterpriseFormPayload {
    name: string;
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
const form = reactive({ name: '', seat_cap: '' });
const editing = computed(() => Boolean(props.enterprise));
const inputClass = ['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];

watch(() => props.open, open => {
    if (!open) return;
    const current = props.enterprise;
    Object.assign(form, { name: current?.name ?? '', seat_cap: current ? String(current.seat_cap) : '' });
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
        emit('submit', { name });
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
                <p data-testid="enterprise-form-hint" class="text-[10px] text-muted-foreground">
                    <template v-if="editing">
                        <span class="sm:hidden">调低席位不踢人；加席位开加购单</span>
                        <span class="hidden sm:inline">调低席位不踢人，已在线的下线后才按新席位数排队；加席位开加购单</span>
                    </template>
                    <template v-else>
                        <span class="sm:hidden">名称在这条线上不能重复</span>
                        <span class="hidden sm:inline">名称在这条线上不能重复；建好后在右上角开续期单，钱到了登记收款才开通</span>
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
