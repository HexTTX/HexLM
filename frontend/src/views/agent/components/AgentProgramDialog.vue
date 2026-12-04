<script setup lang="ts">
// AgentProgramDialog: the owner's agent program: how long a brought customer's renewals
// still count for the agent, and after how many periods without sales his links stop. Changes reach
// only orders made afterwards.
import { computed, reactive, ref, watch } from 'vue';
import { Loader2, SlidersHorizontal } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { AGENT_RENEW_WINDOW_MAX, AGENT_ZERO_STREAK_MAX, type AgentProgram } from '@/types/agent';
import { parseCount } from '@/types/pricing';
import { getErrorMessage } from '@/utils/errors';

const props = defineProps<{
    open: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
}>();

const toast = useToast();

const form = reactive({ renew: '', streak: '' });
const loading = ref(false);
const loadError = ref('');
const saving = ref(false);

const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md font-mono tabular-nums sm:h-8', dialogInputClass];
const renew = computed(() => parseCount(form.renew, AGENT_RENEW_WINDOW_MAX));
const streak = computed(() => parseCount(form.streak, AGENT_ZERO_STREAK_MAX));
const canSave = computed(() => !loading.value && !loadError.value && renew.value !== null && streak.value !== null && !saving.value);

async function load() {
    loading.value = true;
    loadError.value = '';
    try {
        const response = await api.get<AgentProgram>('/agents/program');
        form.renew = String(response.data.renew_window_days);
        form.streak = String(response.data.zero_streak_limit);
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '分销方案暂时读不到，请稍后再试');
    } finally {
        loading.value = false;
    }
}

watch(() => props.open, open => {
    if (open) void load();
}, { immediate: true });

function focusFirst(event: Event) {
    event.preventDefault();
    document.querySelector<HTMLElement>('#agent-program-renew')?.focus();
}

async function save() {
    if (!canSave.value) return;
    saving.value = true;
    try {
        await api.put<AgentProgram>('/agents/program', { renew_window_days: renew.value, zero_streak_limit: streak.value });
        toast.success('分销方案已保存，之后的新单照新的算');
        emit('update:open', false);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败，请稍后重试'));
    } finally {
        saving.value = false;
    }
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!saving) emit('update:open', value); }">
        <DialogContent data-testid="agent-program-dialog" :show-close="false" class="max-w-[480px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirst">
            <DialogHeaderRow test-id="agent-program" :icon="SlidersHorizontal" title="分销方案" description="改了只管之后的新单" />
            <div data-testid="agent-program-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <p v-if="loadError" data-testid="agent-program-error" class="text-xs text-destructive">{{ loadError }}</p>
                <div class="grid grid-cols-2 gap-3">
                    <div class="space-y-1.5">
                        <Label for="agent-program-renew" class="block text-xs font-medium text-muted-foreground">续费窗口（天）</Label>
                        <Input id="agent-program-renew" v-model="form.renew" data-testid="agent-program-renew" inputmode="numeric" :class="inputClass" />
                        <p :class="['text-[11px]', form.renew && renew === null ? 'text-warning' : 'text-muted-foreground']">1 到 {{ AGENT_RENEW_WINDOW_MAX }}，默认 90</p>
                    </div>
                    <div class="space-y-1.5">
                        <Label for="agent-program-streak" class="block text-xs font-medium text-muted-foreground">零成交停链（期）</Label>
                        <Input id="agent-program-streak" v-model="form.streak" data-testid="agent-program-streak" inputmode="numeric" :class="inputClass" />
                        <p :class="['text-[11px]', form.streak && streak === null ? 'text-warning' : 'text-muted-foreground']">1 到 {{ AGENT_ZERO_STREAK_MAX }}，默认 3</p>
                    </div>
                </div>
                <p data-testid="agent-program-note" class="text-[11px] text-muted-foreground">续费窗口内带来的客户续费仍记给游商；零成交满期数收回链接</p>
            </div>
            <DialogFooter data-testid="agent-program-footer" class="max-sm:flex-row max-sm:gap-3">
                <Button variant="outline" class="max-sm:flex-1 sm:h-8 sm:px-3 sm:py-0" :disabled="saving" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="agent-program-submit" class="max-sm:flex-1 sm:h-8 sm:px-3 sm:py-0" :disabled="!canSave" @click="save">
                    <Loader2 v-if="saving" class="mr-2 h-4 w-4 animate-spin" />
                    保存
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
