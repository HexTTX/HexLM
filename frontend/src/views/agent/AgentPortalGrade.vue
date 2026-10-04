<script setup lang="ts">
// AgentPortalGrade: an agent's own grade (FD 34.4): where he stands this month, his ladder with his
// grade marked, and his periods. Of his downlines he sees only their total. It ignores the line
// switcher.
import { computed, onMounted, ref } from 'vue';
import { RefreshCw } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { cn } from '@/lib/utils';
import { GRADE_KEEP_PERIODS, gradeWords, keepWords, netFen, nextWords, ratePercent, type AgentGradeCard } from '@/types/grade';
import { formatFen } from '@/types/pricing';
import { getErrorMessage } from '@/utils/errors';
import GradePeriodList from './components/GradePeriodList.vue';

const toast = useToast();
const scrollbarAlignment = useScrollbarContentAlignment();

const card = ref<AgentGradeCard | null>(null);
const loading = ref(true);
const isRefreshing = ref(false);
const loadError = ref('');

const current = computed(() => card.value?.current ?? null);
const next = computed(() => (current.value ? nextWords(current.value) : ''));
const keep = computed(() => (current.value ? keepWords(current.value) : null));
const streaks = computed(() => {
    const item = current.value;
    if (!item || !card.value) return [];
    const words: string[] = [];
    if (item.low_streak > 0) words.push(`连续 ${item.low_streak} 期低于保级线，满 ${GRADE_KEEP_PERIODS} 期降一档`);
    if (item.zero_streak > 0) words.push(`连续 ${item.zero_streak} 期零成交，满 ${card.value.zero_streak_limit} 期停链`);
    return words;
});

async function load(refresh = false) {
    if (refresh && card.value) isRefreshing.value = true;
    else loading.value = true;
    try {
        const response = await api.get<AgentGradeCard>('/agent/grade');
        card.value = response.data;
        loadError.value = '';
        return true;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '档位暂时读不到，请稍后再试');
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
}

async function refresh() {
    if (await load(true)) toast.success('档位已刷新');
}

onMounted(() => {
    void load();
});
</script>

<template>
    <CompactDesktopRefreshButton data-testid="agent-grade-header-refresh" label="刷新档位" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <div data-testid="agent-grade-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="agent-grade-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="agent-grade-content" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loading" />
                <ListErrorState v-else-if="!card || !current" title="档位暂时不可用" :message="loadError" @retry="load()" />
                <template v-else>
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的档位" :message="loadError" @retry="refresh" />

                    <Card data-testid="agent-grade-summary" class="app-content-panel shadow-none border-muted">
                        <CardContent class="grid grid-cols-2 gap-3 p-3 sm:grid-cols-4">
                            <div class="min-w-0 space-y-0.5">
                                <p class="text-[11px] text-muted-foreground">当前档</p>
                                <p data-testid="agent-grade-current" class="truncate text-sm font-semibold text-foreground">{{ gradeWords(current) }}</p>
                            </div>
                            <div class="min-w-0 space-y-0.5">
                                <p class="text-[11px] text-muted-foreground">本月净成交 · 含下级</p>
                                <p data-testid="agent-grade-net" class="truncate font-mono text-sm font-semibold text-primary">{{ netFen(current.net_minor) }}</p>
                                <p data-testid="agent-grade-split" class="truncate text-[11px] text-muted-foreground">
                                    自己 {{ netFen(current.own_minor) }} · 下级 {{ netFen(card.downline_minor) }}
                                </p>
                            </div>
                            <div class="min-w-0 space-y-0.5">
                                <p class="text-[11px] text-muted-foreground">下一档</p>
                                <p data-testid="agent-grade-next" class="truncate text-sm text-foreground">{{ next || '—' }}</p>
                            </div>
                            <div class="min-w-0 space-y-0.5">
                                <p class="text-[11px] text-muted-foreground">保级线</p>
                                <p data-testid="agent-grade-keep" :class="cn('truncate text-sm text-foreground', keep?.under && 'text-warning')">
                                    {{ keep ? keep.words : '这一档没有保级线' }}
                                </p>
                            </div>
                            <p v-for="words in streaks" :key="words" data-testid="agent-grade-streak" class="col-span-2 truncate text-xs text-warning sm:col-span-4">{{ words }}</p>
                        </CardContent>
                    </Card>

                    <section class="space-y-2">
                        <h2 class="text-xs font-bold text-muted-foreground">我的阶梯</h2>
                        <p v-if="card.ladder.length === 0" data-testid="agent-grade-no-ladder" class="rounded-md border border-border/60 py-6 text-center text-sm text-muted-foreground">
                            会长还没给你设费率阶梯
                        </p>
                        <div v-else data-testid="agent-grade-ladder" class="divide-y rounded-md border border-border/60">
                            <div class="grid grid-cols-4 gap-2 px-3 py-1.5 text-[10px] font-bold text-muted-foreground">
                                <span>档位</span>
                                <span class="text-right">门槛</span>
                                <span class="text-right">费率</span>
                                <span class="text-right">保级线</span>
                            </div>
                            <div
                                v-for="(step, index) in card.ladder"
                                :key="index"
                                data-testid="agent-grade-step"
                                :data-current="index + 1 === current.grade || undefined"
                                :class="cn('grid grid-cols-4 gap-2 px-3 py-2 text-xs', index + 1 === current.grade ? 'bg-primary/5 font-medium text-foreground' : 'text-muted-foreground')"
                            >
                                <span>第 {{ index + 1 }} 档</span>
                                <span class="text-right font-mono">{{ formatFen(step.threshold_minor) }}</span>
                                <span class="text-right font-mono">{{ ratePercent(step.rate_bps) }}</span>
                                <span class="text-right font-mono">{{ step.keep_minor > 0 ? formatFen(step.keep_minor) : '—' }}</span>
                            </div>
                        </div>
                    </section>

                    <section class="space-y-2">
                        <h2 class="text-xs font-bold text-muted-foreground">各期记录</h2>
                        <GradePeriodList :periods="card.periods" />
                    </section>
                </template>
            </div>
        </div>
    </div>
</template>
