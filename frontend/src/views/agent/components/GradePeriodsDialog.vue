<script setup lang="ts">
// GradePeriodsDialog: one agent's periods for the owner, read when it opens.
import { ref, watch } from 'vue';
import { History, Loader2, RefreshCw } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import api from '@/lib/axios';
import type { AgentGrade, AgentPeriod, AgentPeriodListResponse } from '@/types/grade';
import { getErrorMessage } from '@/utils/errors';
import GradePeriodList from './GradePeriodList.vue';

const props = defineProps<{
    agent: AgentGrade | null;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
}>();

const periods = ref<AgentPeriod[]>([]);
const loading = ref(false);
const loadError = ref('');

// Only the newest request writes: a slow answer for an agent no longer shown must not land.
let request = 0;

async function load(agent: AgentGrade) {
    const current = ++request;
    loading.value = true;
    loadError.value = '';
    try {
        const response = await api.get<AgentPeriodListResponse>(`/agents/grades/${encodeURIComponent(agent.agent_id)}/periods`);
        if (current === request) periods.value = response.data.items ?? [];
    } catch (err: unknown) {
        if (current === request) loadError.value = getErrorMessage(err, '各期记录暂时读不到，请稍后再试');
    } finally {
        if (current === request) loading.value = false;
    }
}

watch(() => props.agent, agent => {
    periods.value = [];
    if (agent) void load(agent);
}, { immediate: true });
</script>

<template>
    <Dialog v-if="agent" :open="true" @update:open="value => emit('update:open', value)">
        <DialogContent data-testid="grade-periods-dialog" class="max-w-[520px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle data-testid="grade-periods-title" class="flex items-center">
                    <History class="w-5 h-5 mr-2 text-primary" />
                    各期记录
                </DialogTitle>
                <DialogDescription>{{ agent.name }}</DialogDescription>
            </DialogHeader>
            <div data-testid="grade-periods-body" class="max-h-[60vh] overflow-y-auto">
                <div v-if="loading" class="flex h-24 items-center justify-center text-sm text-muted-foreground">
                    <Loader2 class="w-4 h-4 mr-2 animate-spin" />
                    正在读取
                </div>
                <div v-else-if="loadError" data-testid="grade-periods-error" class="flex h-24 flex-col items-center justify-center gap-3 text-sm text-muted-foreground">
                    {{ loadError }}
                    <Button data-testid="grade-periods-retry" variant="outline" size="sm" @click="load(agent)">
                        <RefreshCw class="w-3.5 h-3.5 mr-1.5" /> 重新读取
                    </Button>
                </div>
                <GradePeriodList v-else :periods="periods" />
            </div>
            <DialogFooter class="sm:border-t sm:pt-4">
                <Button data-testid="grade-periods-close" class="sm:h-8 sm:px-3 sm:py-0" @click="emit('update:open', false)">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
