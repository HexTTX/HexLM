<script setup lang="ts">
// AgentRowItem: one agent in the list. The name's second line carries his login, upline, ladder,
// wholesale terms and the lines he has a link on, phones keeping only the login and the ladder;
// the kind and the state have columns of their own from lg.
import { computed } from 'vue';
import { MoreHorizontal, Pencil, Trash2, UserCheck, UserX } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { cn } from '@/lib/utils';
import {
    AGENT_KIND_LABELS, AGENT_STATUS_CLASSES, AGENT_STATUS_LABELS, ladderSummary, wholesaleSummary, type Agent,
} from '@/types/agent';
import { AGENT_LIST_COLUMNS } from './agentListGrids';

const props = defineProps<{
    agent: Agent;
}>();

const emit = defineEmits<{
    edit: [agent: Agent];
    status: [agent: Agent];
    remove: [agent: Agent];
}>();

const upline = computed(() => (props.agent.parent_agent_id ? `上级 ${props.agent.parent_name || '已删除'}` : '直属'));
const lines = computed(() => props.agent.link_lines.map(line => line.name).join('、'));
</script>

<template>
    <!-- A card row below lg; from lg the columns of AGENT_LIST_COLUMNS under the list's header. -->
    <div data-testid="agent-row" :data-status="agent.status" :class="cn('flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 lg:grid lg:gap-0 lg:p-0', AGENT_LIST_COLUMNS)">
        <div class="min-w-0 flex-1 space-y-1 lg:px-3 lg:py-2.5">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="agent-name" class="min-w-0 truncate text-sm font-medium text-foreground">{{ agent.name }}</span>
                <!-- Cards have no columns, so the kind stays beside the name there. -->
                <Badge data-testid="agent-kind-inline" variant="outline" class="h-5 shrink-0 whitespace-nowrap px-1.5 text-xs font-normal text-muted-foreground shadow-none lg:hidden">
                    {{ AGENT_KIND_LABELS[agent.kind] }}
                </Badge>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="agent-username" class="max-w-[40%] shrink-0 truncate font-mono">{{ agent.username }}</span>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <span data-testid="agent-upline" class="max-w-[30%] shrink-0 truncate max-sm:hidden">{{ upline }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="agent-ladder" class="shrink-0 font-mono tabular-nums">{{ ladderSummary(agent.rate_ladder) }}</span>
                <template v-if="agent.kind === 'Wholesaler'">
                    <span aria-hidden="true" class="max-sm:hidden">·</span>
                    <span data-testid="agent-wholesale" class="shrink-0 max-sm:hidden">{{ wholesaleSummary(agent) }}</span>
                </template>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <HoverTooltip v-if="agent.link_lines.length > 0" :content="lines" content-class="max-w-[20rem]">
                    <span data-testid="agent-links" class="min-w-0 truncate max-sm:hidden">{{ agent.link_lines.length }} 条线有链接</span>
                </HoverTooltip>
                <span v-else data-testid="agent-links" class="min-w-0 truncate max-sm:hidden">没有链接</span>
            </div>
        </div>
        <div data-testid="agent-kind-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:px-3">
            <Badge data-testid="agent-kind" variant="outline" class="h-5 shrink-0 whitespace-nowrap px-1.5 text-xs font-normal text-muted-foreground shadow-none">
                {{ AGENT_KIND_LABELS[agent.kind] }}
            </Badge>
        </div>
        <!-- The state sits at the far right of a card and in its own column from lg. -->
        <div data-testid="agent-status-cell" class="shrink-0 lg:flex lg:items-center lg:justify-center lg:px-3">
            <Badge data-testid="agent-status" :class="cn('h-5 shrink-0 whitespace-nowrap px-1.5 text-xs shadow-none', AGENT_STATUS_CLASSES[agent.status])">
                {{ AGENT_STATUS_LABELS[agent.status] }}
            </Badge>
        </div>
        <div class="flex shrink-0 items-center justify-center gap-1 lg:px-2">
            <TooltipButton data-testid="agent-edit" label="编辑" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('edit', agent)">
                <Pencil class="h-3.5 w-3.5" />
            </TooltipButton>
            <DropdownMenu>
                <TooltipDropdownMenuTriggerButton data-testid="agent-more" label="更多操作" class="h-8 w-8 text-muted-foreground hover:text-foreground">
                    <MoreHorizontal class="h-4 w-4" />
                </TooltipDropdownMenuTriggerButton>
                <DropdownMenuContent align="end">
                    <DropdownMenuItem data-testid="agent-toggle-status" @click="emit('status', agent)">
                        <component :is="agent.status === 'active' ? UserX : UserCheck" class="mr-2 h-4 w-4" />
                        {{ agent.status === 'active' ? '停用' : '启用' }}
                    </DropdownMenuItem>
                    <DropdownMenuItem data-testid="agent-delete" class="text-destructive" @click="emit('remove', agent)">
                        <Trash2 class="mr-2 h-4 w-4" /> 删除
                    </DropdownMenuItem>
                </DropdownMenuContent>
            </DropdownMenu>
        </div>
    </div>
</template>
