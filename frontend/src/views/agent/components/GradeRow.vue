<script setup lang="ts">
// GradeRow: where one agent stands this month: his grade and rate, his team's net so far
// and how far it is from the next threshold and the keep line, with the streaks that move grades
// and stop links. The row opens his periods.
import { computed } from 'vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { AGENT_KIND_LABELS } from '@/types/agent';
import { GRADE_KEEP_PERIODS, gradeWords, keepWords, netFen, nextWords, type AgentGrade } from '@/types/grade';
import { GRADE_LIST_COLUMNS } from './agentListGrids';

const props = defineProps<{
    item: AgentGrade;
    zeroLimit: number;
}>();

const emit = defineEmits<{
    open: [item: AgentGrade];
}>();

interface GradePart {
    key: string;
    words: string;
    warn?: boolean;
    // The streaks give way on a phone when something comes before them; the distances stay.
    wide?: boolean;
}

// The second line's parts in order, joined by dots.
const parts = computed(() => {
    const item = props.item;
    const list: GradePart[] = [];
    const next = nextWords(item);
    if (next) list.push({ key: 'next', words: next });
    const keep = keepWords(item);
    if (keep) list.push({ key: 'keep', words: keep.words, warn: keep.under });
    if (item.low_streak > 0) list.push({ key: 'low', words: `连续 ${item.low_streak} 期低于保级线，满 ${GRADE_KEEP_PERIODS} 期降一档`, wide: true });
    if (item.zero_streak > 0) list.push({ key: 'zero', words: `连续 ${item.zero_streak} 期零成交，满 ${props.zeroLimit} 期停链`, wide: true });
    if (list.length === 0) list.push({ key: 'none', words: item.steps === 0 ? '没设阶梯，不计佣金' : '本期还没有成交' });
    return list;
});
</script>

<template>
    <!-- A card row below lg; from lg the columns of GRADE_LIST_COLUMNS under the list's header. -->
    <div data-testid="grade-row" :class="cn('flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 lg:grid lg:gap-0 lg:p-0', GRADE_LIST_COLUMNS)">
        <div class="min-w-0 flex-1 space-y-1 lg:px-3 lg:py-2.5">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="grade-name" class="min-w-0 truncate text-sm font-medium text-foreground">{{ item.name }}</span>
                <!-- Cards have no columns, so the kind and the grade stay beside the name there. -->
                <Badge data-testid="grade-kind-inline" variant="outline" class="h-5 shrink-0 whitespace-nowrap px-1.5 text-xs font-normal text-muted-foreground shadow-none max-sm:hidden lg:hidden">
                    {{ AGENT_KIND_LABELS[item.kind] ?? item.kind }}
                </Badge>
                <Badge data-testid="grade-badge-inline" variant="outline" class="h-5 shrink-0 whitespace-nowrap px-1.5 text-xs font-normal text-foreground shadow-none lg:hidden">
                    {{ gradeWords(item) }}
                </Badge>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <template v-for="(part, index) in parts" :key="part.key">
                    <span v-if="index > 0" aria-hidden="true" :class="part.wide && 'max-sm:hidden'">·</span>
                    <span
                        :data-testid="`grade-${part.key}`"
                        :class="cn('min-w-0 truncate', index === 0 && !part.wide && 'shrink-0', part.warn && 'text-warning', part.wide && index > 0 && 'max-sm:hidden')"
                    >
                        {{ part.words }}
                    </span>
                </template>
            </div>
        </div>
        <div data-testid="grade-kind-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:px-3">
            <Badge data-testid="grade-kind" variant="outline" class="h-5 shrink-0 whitespace-nowrap px-1.5 text-xs font-normal text-muted-foreground shadow-none">
                {{ AGENT_KIND_LABELS[item.kind] ?? item.kind }}
            </Badge>
        </div>
        <div data-testid="grade-badge-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:px-3">
            <Badge data-testid="grade-badge" variant="outline" class="h-5 shrink-0 whitespace-nowrap px-1.5 text-xs font-normal text-foreground shadow-none">
                {{ gradeWords(item) }}
            </Badge>
        </div>
        <span data-testid="grade-net" class="shrink-0 font-mono text-sm font-semibold tabular-nums text-foreground lg:px-3 lg:text-right">{{ netFen(item.net_minor) }}</span>
        <div class="flex shrink-0 justify-end lg:items-center lg:justify-center lg:px-3">
            <Button data-testid="grade-open" variant="outline" size="sm" class="h-8 shrink-0 px-3 text-xs" @click="emit('open', item)">各期</Button>
        </div>
    </div>
</template>
