<script setup lang="ts">
// BusinessDashboard: the owner's business board: the revenue break across lines on top,
// and below it what the payout queue and the agent grades come to, each with the way to its page.
// The board reads only; it does not follow the line switcher.
import { computed, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import { Award, ChevronRight, Wallet } from 'lucide-vue-next';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { usePermission } from '@/composables/usePermission';
import api from '@/lib/axios';
import type { PayoutDue, PayoutQueueResponse } from '@/types/commission';
import { gradeWords, netFen, type AgentGrade, type AgentGradeList } from '@/types/grade';
import { formatFen } from '@/types/pricing';
import { getErrorMessage } from '@/utils/errors';
import RevenueBreakCard from './components/RevenueBreakCard.vue';

// How many agents each summary lists.
const PANEL_SIZE = 5;

interface PayoutSummary {
    locked_minor: number;
    paid_count: number;
    paid_minor: number;
}

const router = useRouter();
const { can } = usePermission();
const canViewAgents = computed(() => can('agent:view'));

const dues = ref<PayoutDue[] | null>(null);
const payoutSummary = ref<PayoutSummary | null>(null);
const payoutError = ref('');
const grades = ref<AgentGrade[] | null>(null);
const gradeError = ref('');

const dueTotal = computed(() => (dues.value ?? []).reduce((sum, due) => sum + due.amount_minor, 0));
const topDues = computed(() => (dues.value ?? []).slice(0, PANEL_SIZE));
const topGrades = computed(() => [...(grades.value ?? [])].sort((a, b) => b.net_minor - a.net_minor).slice(0, PANEL_SIZE));

async function loadPayouts() {
    payoutError.value = '';
    try {
        const [queue, summary] = await Promise.all([
            api.get<PayoutQueueResponse>('/agents/commissions/queue'),
            api.get<PayoutSummary>('/agents/commissions/summary'),
        ]);
        dues.value = queue.data.items ?? [];
        payoutSummary.value = summary.data;
    } catch (err: unknown) {
        payoutError.value = getErrorMessage(err, '打款队列暂时不可用，请稍后重试');
    }
}

async function loadGrades() {
    gradeError.value = '';
    try {
        const { data } = await api.get<AgentGradeList>('/agents/grades');
        grades.value = data.items ?? [];
    } catch (err: unknown) {
        gradeError.value = getErrorMessage(err, '游商档位暂时不可用，请稍后重试');
    }
}

// What a due agent's payout holds: its rows, and the clawbacks taken off it.
function dueMeta(due: PayoutDue): string {
    return due.clawback_count > 0 ? `${due.count} 笔 · 含冲销 ${formatFen(-due.clawback_minor)}` : `${due.count} 笔`;
}

onMounted(() => {
    void loadPayouts();
    if (canViewAgents.value) {
        void loadGrades();
    }
});
</script>

<template>
    <div data-testid="business-dashboard" class="flex flex-1 min-h-0 flex-col gap-3 overflow-y-auto p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <RevenueBreakCard endpoint="/ledger/revenue" />

        <div :class="['grid shrink-0 gap-3 md:gap-4', canViewAgents && 'lg:grid-cols-2']">
            <Card data-testid="business-panel-payouts" class="app-content-panel min-w-0 shadow-none border-muted">
                <CardContent class="space-y-3 p-4">
                    <div class="flex items-center justify-between gap-2">
                        <h3 class="flex items-center gap-2 text-sm font-semibold text-foreground"><Wallet class="h-4 w-4 text-primary" />打款队列</h3>
                        <Button v-if="canViewAgents" data-testid="business-panel-payouts-more" variant="ghost" size="sm" class="h-7 px-2 text-xs text-muted-foreground" @click="router.push({ path: '/agent/ledger', query: { tab: 'queue' } })">
                            更多 <ChevronRight class="ml-0.5 h-3.5 w-3.5" />
                        </Button>
                    </div>
                    <ListErrorState v-if="payoutError" title="打款队列暂时不可用" :message="payoutError" @retry="loadPayouts" />
                    <ListLoadingState v-else-if="!dues || !payoutSummary" />
                    <template v-else>
                        <dl data-testid="business-payout-stats" class="grid grid-cols-3 gap-2 rounded-lg border border-border/60 bg-muted/20 p-2">
                            <div class="min-w-0 space-y-0.5">
                                <dt class="truncate text-[11px] text-muted-foreground">待打款 · {{ dues.length }} 人</dt>
                                <dd data-testid="business-payout-due" class="truncate font-mono text-sm font-semibold text-primary">{{ formatFen(dueTotal) }}</dd>
                            </div>
                            <div class="min-w-0 space-y-0.5">
                                <dt class="truncate text-[11px] text-muted-foreground">锁定中</dt>
                                <dd data-testid="business-payout-locked" class="truncate font-mono text-sm font-semibold text-foreground">{{ formatFen(payoutSummary.locked_minor) }}</dd>
                            </div>
                            <div class="min-w-0 space-y-0.5">
                                <dt class="truncate text-[11px] text-muted-foreground">
                                    <span class="sm:hidden">本月已打</span><span class="hidden sm:inline">本月已打款</span> · {{ payoutSummary.paid_count }} 笔
                                </dt>
                                <dd data-testid="business-payout-paid" class="truncate font-mono text-sm font-semibold text-foreground">{{ formatFen(payoutSummary.paid_minor) }}</dd>
                            </div>
                        </dl>
                        <p v-if="topDues.length === 0" data-testid="business-payout-none" class="py-4 text-center text-xs text-muted-foreground">这个月没有要打的款</p>
                        <div v-else class="divide-y">
                            <div v-for="due in topDues" :key="due.agent_id" data-testid="business-payout-row" class="flex items-center gap-3 py-2">
                                <div class="min-w-0 flex-1">
                                    <p class="truncate text-sm text-foreground">{{ due.agent_name }}</p>
                                    <p class="truncate text-xs text-muted-foreground">{{ dueMeta(due) }}</p>
                                </div>
                                <span class="shrink-0 font-mono text-sm font-semibold text-foreground">{{ formatFen(due.amount_minor) }}</span>
                            </div>
                        </div>
                    </template>
                </CardContent>
            </Card>

            <Card v-if="canViewAgents" data-testid="business-panel-grades" class="app-content-panel min-w-0 shadow-none border-muted">
                <CardContent class="space-y-3 p-4">
                    <div class="flex items-center justify-between gap-2">
                        <h3 class="flex min-w-0 items-center gap-2 text-sm font-semibold text-foreground">
                            <Award class="h-4 w-4 shrink-0 text-primary" />
                            <span class="shrink-0">游商档位</span>
                            <span class="truncate text-xs font-normal text-muted-foreground">本月净成交前五</span>
                        </h3>
                        <Button data-testid="business-panel-grades-more" variant="ghost" size="sm" class="h-7 shrink-0 px-2 text-xs text-muted-foreground" @click="router.push('/agent/grades')">
                            更多 <ChevronRight class="ml-0.5 h-3.5 w-3.5" />
                        </Button>
                    </div>
                    <ListErrorState v-if="gradeError" title="游商档位暂时不可用" :message="gradeError" @retry="loadGrades" />
                    <ListLoadingState v-else-if="!grades" />
                    <p v-else-if="topGrades.length === 0" data-testid="business-grade-none" class="py-4 text-center text-xs text-muted-foreground">还没有游商</p>
                    <div v-else class="divide-y">
                        <div v-for="item in topGrades" :key="item.agent_id" data-testid="business-grade-row" class="flex items-center gap-3 py-2">
                            <div class="min-w-0 flex-1">
                                <p class="truncate text-sm text-foreground">{{ item.name }}</p>
                                <p class="truncate text-xs text-muted-foreground">{{ gradeWords(item) }}</p>
                            </div>
                            <span class="shrink-0 font-mono text-sm font-semibold text-foreground">{{ netFen(item.net_minor) }}</span>
                        </div>
                    </div>
                </CardContent>
            </Card>
        </div>
    </div>
</template>
