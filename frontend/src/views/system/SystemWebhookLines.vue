<script setup lang="ts">
// SystemWebhookLines: the 网络钩子 tab: every line of the owner, one row each, with the endpoint
// that receives its outbound events. A line without one offers 配置; a configured one is
// edited in place, switched off and on, or removed. The delivered events are a second view.
import { computed, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import { ListChecks, MoreHorizontal, Pause, Pencil, Play, Plus, Trash2, Webhook } from 'lucide-vue-next';
import api from '@/lib/axios';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import ConfirmDeleteDialog from '@/components/ConfirmDeleteDialog.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import { cn } from '@/lib/utils';
import { getErrorMessage } from '@/utils/errors';
import {
    DELIVERY_STATUS_LABELS,
    WEBHOOK_EVENT_LABELS,
    deliveryResultWords,
    eventMomentWords,
    lineStateBadge,
    type WebhookLine,
    type WebhookLinesResponse,
    type WebhookSaveResponse,
} from '@/types/webhookEvent';
import { WEBHOOK_DELIVERIES_PATH, webhookEditPath } from './settingsPaths';
import { WEBHOOK_LINE_COLUMNS, WEBHOOK_LINE_HEADINGS } from './webhookListGrid';

const router = useRouter();
const toast = useToast();
const { hasAppFilterActions } = useTeleportTargetAvailability();
const scrollbarAlignment = useScrollbarContentAlignment();

const lines = ref<WebhookLine[]>([]);
const loading = ref(true);
const loadError = ref('');
const busy = ref('');
const removing = ref<WebhookLine | null>(null);

const configured = computed(() => lines.value.filter(line => line.config).length);
const badges = computed(() => Object.fromEntries(lines.value.map(line => [line.app_id, lineStateBadge(line)])));

async function load() {
    loading.value = true;
    loadError.value = '';
    try {
        const { data } = await api.get<WebhookLinesResponse>('system/webhooks');
        lines.value = data.lines ?? [];
    } catch (error: unknown) {
        loadError.value = getErrorMessage(error, '读取网络钩子失败');
    } finally {
        loading.value = false;
    }
}

onMounted(load);

function lastWords(line: WebhookLine): string {
    const last = line.last_delivery;
    if (!last) return '还没投过';
    const what = last.status === 'Done' ? deliveryResultWords(last.result) : DELIVERY_STATUS_LABELS[last.status];
    return `${eventMomentWords(last.at)} ${WEBHOOK_EVENT_LABELS[last.event_type] ?? last.event_type} · ${what}`;
}

function pausedWords(line: WebhookLine): string {
    return line.config?.paused_until ? `连续失败，${eventMomentWords(line.config.paused_until)} 再探` : '';
}

// Switching an endpoint off keeps its address and events; the queued events still go out.
async function toggle(line: WebhookLine) {
    if (!line.config || busy.value) return;
    busy.value = line.app_id;
    const enabling = !line.config.enabled;
    try {
        const { data } = await api.put<WebhookSaveResponse>(`system/webhooks/${encodeURIComponent(line.app_id)}`, {
            endpoint_url: line.config.endpoint_url, events: line.config.events, enabled: enabling,
        });
        line.config = data.config;
        toast.success(enabling ? '已启用' : '已停用');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, enabling ? '启用失败' : '停用失败'));
    } finally {
        busy.value = '';
    }
}

async function confirmRemove() {
    const target = removing.value;
    if (!target || busy.value) return;
    busy.value = target.app_id;
    try {
        const { data } = await api.delete<{ dropped: number }>(`system/webhooks/${encodeURIComponent(target.app_id)}`);
        target.config = null;
        target.last_delivery = null;
        toast.deleted(data.dropped > 0 ? `已删除，作废了 ${data.dropped} 条待投递` : '已删除');
        removing.value = null;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '删除失败'));
    } finally {
        busy.value = '';
    }
}
</script>

<template>
    <div data-testid="system-webhooks-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div :ref="scrollbarAlignment.setScrollContainer" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="system-webhooks-content" class="space-y-3 md:space-y-4">
                <Teleport to="#page-header-actions" defer>
                    <Button
                        v-if="!loading && !loadError"
                        data-testid="system-webhooks-deliveries-button"
                        variant="outline"
                        size="sm"
                        class="app-control-panel hidden h-8 text-xs sm:inline-flex"
                        @click="router.push(WEBHOOK_DELIVERIES_PATH)"
                    >
                        <ListChecks class="w-3.5 h-3.5 mr-1.5" /> 投递记录
                    </Button>
                </Teleport>

                <!-- 系统设置 hides header actions on phones, so the delivery log link sits here. -->
                <div v-if="!loading && !loadError && !hasAppFilterActions" class="flex justify-end sm:hidden">
                    <Button data-testid="system-webhooks-inline-deliveries-button" variant="outline" size="sm" class="h-8 text-xs" @click="router.push(WEBHOOK_DELIVERIES_PATH)">
                        <ListChecks class="w-3.5 h-3.5 mr-1.5" /> 投递记录
                    </Button>
                </div>

                <ListLoadingState v-if="loading" />
                <ListErrorState v-else-if="loadError" title="网络钩子暂时不可用" :message="loadError" @retry="load" />
                <ListEmptyState v-else-if="lines.length === 0" data-testid="system-webhooks-no-line" :icon="Webhook" message="还没有软件线，请先创建应用" compact />

                <Card v-else class="app-content-panel border-muted shadow-none">
                    <CardContent class="p-0">
                        <ListColumnHeader data-test-id="system-webhook-list-header" :columns="WEBHOOK_LINE_COLUMNS" :headings="WEBHOOK_LINE_HEADINGS" />
                        <div class="divide-y">
                            <!-- Wide screens lay each line out under the column titles; phones keep one card with the
                                 state at the right, before the actions. -->
                            <div
                                v-for="line in lines"
                                :key="line.app_id"
                                data-testid="system-webhook-row"
                                :class="['group flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 lg:grid lg:gap-0 lg:px-0 lg:py-0', WEBHOOK_LINE_COLUMNS]"
                            >
                                <div class="min-w-0 flex-1 lg:px-3 lg:py-2.5">
                                    <span data-testid="system-webhook-line" class="block min-w-0 truncate text-sm font-semibold text-foreground">{{ line.name }}</span>
                                    <p data-testid="system-webhook-events" class="mt-0.5 min-w-0 text-xs text-muted-foreground">
                                        <span class="block truncate lg:hidden">{{ line.config ? line.config.endpoint_url : '未配置' }}</span>
                                        <span class="hidden truncate lg:block">{{ line.config ? `订阅 ${line.config.events.length} 种事件` : '未配置' }}</span>
                                    </p>
                                </div>
                                <div data-testid="system-webhook-endpoint-cell" class="hidden min-w-0 lg:flex lg:items-center lg:px-3">
                                    <HoverTooltip :content="line.config?.endpoint_url ?? ''">
                                        <p data-testid="system-webhook-endpoint" class="truncate font-mono text-xs text-foreground">{{ line.config?.endpoint_url ?? '—' }}</p>
                                    </HoverTooltip>
                                </div>
                                <div data-testid="system-webhook-state-cell" class="hidden items-center justify-center lg:flex">
                                    <HoverTooltip v-if="badges[line.app_id]" :content="pausedWords(line)">
                                        <Badge
                                            data-testid="system-webhook-state"
                                            variant="outline"
                                            :class="cn('h-5 whitespace-nowrap px-1.5 text-xs shadow-none', badges[line.app_id]?.className)"
                                        >{{ badges[line.app_id]?.label }}</Badge>
                                    </HoverTooltip>
                                    <span v-else class="text-xs text-muted-foreground/60">—</span>
                                </div>
                                <div data-testid="system-webhook-last-cell" class="hidden min-w-0 lg:flex lg:items-center lg:px-3">
                                    <p data-testid="system-webhook-last" class="truncate text-xs text-foreground">{{ line.config ? lastWords(line) : '—' }}</p>
                                </div>
                                <Badge
                                    v-if="badges[line.app_id]"
                                    data-testid="system-webhook-state-phone"
                                    variant="outline"
                                    :class="cn('h-5 shrink-0 whitespace-nowrap px-1.5 text-xs shadow-none lg:hidden', badges[line.app_id]?.className)"
                                >{{ badges[line.app_id]?.label }}</Badge>
                                <div class="hidden items-center justify-center gap-0.5 lg:flex lg:px-2">
                                    <template v-if="line.config">
                                        <TooltipButton data-testid="system-webhook-edit" label="编辑" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="router.push(webhookEditPath(line.app_id))">
                                            <Pencil class="h-3.5 w-3.5" />
                                        </TooltipButton>
                                        <TooltipButton
                                            data-testid="system-webhook-toggle"
                                            :label="line.config.enabled ? '停用' : '启用'"
                                            variant="ghost"
                                            size="icon"
                                            class="h-8 w-8 text-muted-foreground hover:text-foreground"
                                            :disabled="busy === line.app_id"
                                            @click="toggle(line)"
                                        >
                                            <Pause v-if="line.config.enabled" class="h-3.5 w-3.5" /><Play v-else class="h-3.5 w-3.5" />
                                        </TooltipButton>
                                        <TooltipButton data-testid="system-webhook-delete" label="删除" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-destructive" @click="removing = line">
                                            <Trash2 class="h-3.5 w-3.5" />
                                        </TooltipButton>
                                    </template>
                                    <Button v-else data-testid="system-webhook-configure" variant="outline" size="sm" class="app-control-panel h-8 px-3 text-xs" @click="router.push(webhookEditPath(line.app_id))">
                                        <Plus class="h-3.5 w-3.5 mr-1" /> 配置
                                    </Button>
                                </div>

                                <Button
                                    v-if="!line.config"
                                    data-testid="system-webhook-mobile-configure"
                                    variant="outline"
                                    size="sm"
                                    class="h-8 shrink-0 px-3 text-xs lg:hidden"
                                    @click="router.push(webhookEditPath(line.app_id))"
                                >配置</Button>
                                <DropdownMenu v-else>
                                    <TooltipDropdownMenuTriggerButton data-testid="system-webhook-mobile-menu" label="更多操作" class="h-8 w-8 shrink-0 lg:hidden">
                                        <MoreHorizontal class="h-4 w-4" />
                                    </TooltipDropdownMenuTriggerButton>
                                    <DropdownMenuContent align="end">
                                        <DropdownMenuItem data-testid="system-webhook-mobile-edit" @click="router.push(webhookEditPath(line.app_id))"><Pencil class="mr-2 h-4 w-4" /> 编辑</DropdownMenuItem>
                                        <DropdownMenuItem data-testid="system-webhook-mobile-toggle" @click="toggle(line)">
                                            <Pause v-if="line.config.enabled" class="mr-2 h-4 w-4" /><Play v-else class="mr-2 h-4 w-4" /> {{ line.config.enabled ? '停用' : '启用' }}
                                        </DropdownMenuItem>
                                        <DropdownMenuItem data-testid="system-webhook-mobile-delete" class="text-destructive" @click="removing = line"><Trash2 class="mr-2 h-4 w-4" /> 删除</DropdownMenuItem>
                                    </DropdownMenuContent>
                                </DropdownMenu>
                            </div>
                        </div>
                    </CardContent>
                </Card>
            </div>
        </div>

        <Teleport to="#page-footer-actions" defer>
            <span v-if="!loading && !loadError" data-testid="system-webhooks-footer-count" class="text-xs tabular-nums text-muted-foreground">
                已配 <span class="font-mono font-bold text-foreground">{{ configured }}</span> / <span class="font-mono">{{ lines.length }}</span> 条线
            </span>
        </Teleport>

        <ConfirmDeleteDialog
            :open="removing !== null"
            :object-name="removing?.name ?? ''"
            object-label="网络钩子"
            :description="removing ? `删除后「${removing.name}」不再推送事件，还没投出去的一并作废。` : ''"
            :is-processing="busy !== '' && busy === removing?.app_id"
            @update:open="open => { if (!open && !busy) removing = null; }"
            @confirm="confirmRemove"
        />
    </div>
</template>
