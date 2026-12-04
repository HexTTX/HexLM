<script setup lang="ts">
// SystemSenderConfigs: the list on the 发信通道 tab, shaped like the 收款配置 list. An owner may keep
// several email and SMS services, but only one per channel is enabled and used for sending codes.
import { computed, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import api from '@/lib/axios';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import ConfirmDeleteDialog from '@/components/ConfirmDeleteDialog.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import { cn } from '@/lib/utils';
import { getErrorMessage } from '@/utils/errors';
import { SENDER_CHANNEL_LABELS, SENDER_PROVIDER_LABELS, type SenderConfigView } from '@/types/senderConfig';
import { SENDER_CONFIG_COLUMNS, SENDER_CONFIG_HEADINGS } from './credentialListGrid';
import { CODE_LOGS_PATH, SENDER_ADD_PATH, senderEditPath } from './settingsPaths';
import { senderProviderStyles, senderSummary } from './senderDisplay';
import SenderTestDialog from './SenderTestDialog.vue';
import { Plus, Send, Settings, Shield, Trash2 } from 'lucide-vue-next';

const router = useRouter();
const toast = useToast();
const { hasAppFilterActions } = useTeleportTargetAvailability();
const scrollbarAlignment = useScrollbarContentAlignment();

const items = ref<SenderConfigView[]>([]);
const loading = ref(true);
const loadError = ref('');
const deleteTarget = ref<SenderConfigView | null>(null);
const deleting = ref(false);
const testTarget = ref<SenderConfigView | null>(null);

const canAdd = computed(() => !loading.value && !loadError.value);
// Tells the owner when a channel has services but none switched on, so codes cannot go out.
const idleChannels = computed(() => (['email', 'sms'] as const).filter(channel =>
    items.value.some(item => item.channel === channel) && !items.value.some(item => item.channel === channel && item.enabled)));

const load = async () => {
    loading.value = true;
    loadError.value = '';
    try {
        const res = await api.get<{ items: SenderConfigView[] }>('system/sender-configs');
        items.value = res.data.items ?? [];
    } catch (error: unknown) {
        loadError.value = getErrorMessage(error, '读取发信通道失败');
    } finally {
        loading.value = false;
    }
};

onMounted(load);

const confirmDelete = async () => {
    const target = deleteTarget.value;
    if (!target || deleting.value) return;
    deleting.value = true;
    try {
        await api.delete(`system/sender-configs/${target.id}`);
        items.value = items.value.filter(item => item.id !== target.id);
        toast.deleted(`${target.name}已删除`);
        deleteTarget.value = null;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '删除发信通道失败'));
    } finally {
        deleting.value = false;
    }
};

const closeDeleteDialog = (open: boolean) => {
    if (!open && !deleting.value) deleteTarget.value = null;
};
</script>

<template>
    <div data-testid="system-sender-configs-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div :ref="scrollbarAlignment.setScrollContainer" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="system-sender-configs-content" class="space-y-3 md:space-y-4">
                <Teleport to="#page-header-actions" defer>
                    <Button
                        v-if="canAdd"
                        data-testid="system-sender-configs-add-button"
                        variant="outline"
                        size="sm"
                        class="app-control-panel hidden h-8 text-xs sm:inline-flex"
                        @click="router.push(SENDER_ADD_PATH)"
                    >
                        <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建
                    </Button>
                </Teleport>

                <!-- 系统设置 hides header actions on phones, so add sits here. -->
                <div v-if="canAdd && !hasAppFilterActions" class="flex justify-end sm:hidden">
                    <Button data-testid="system-sender-configs-inline-add-button" size="sm" class="h-8 text-xs" @click="router.push(SENDER_ADD_PATH)">
                        <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建
                    </Button>
                </div>

                <ListLoadingState v-if="loading" />
                <ListErrorState v-else-if="loadError" title="发信通道暂时不可用" :message="loadError" @retry="load" />

                <template v-else-if="items.length > 0">
                    <p
                        v-if="idleChannels.length > 0"
                        data-testid="system-sender-configs-idle"
                        class="rounded-md border border-amber-500/30 bg-amber-500/5 px-3 py-2 text-xs text-amber-600 dark:text-amber-400"
                    >
                        {{ idleChannels.map(channel => SENDER_CHANNEL_LABELS[channel]).join('、') }}通道都未启用，用户暂时收不到这类验证码。
                    </p>
                    <Card class="app-content-panel border-muted shadow-none">
                        <CardContent class="p-0">
                            <ListColumnHeader data-test-id="system-sender-config-list-header" show-from="sm" :columns="SENDER_CONFIG_COLUMNS" :headings="SENDER_CONFIG_HEADINGS" />
                            <div class="divide-y">
                                <div
                                    v-for="item in items"
                                    :key="item.id"
                                    :data-testid="`system-sender-config-row-${item.id}`"
                                    :class="['group grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1 px-3 py-2 transition-colors hover:bg-muted/30 sm:gap-0 sm:px-0 sm:py-0', SENDER_CONFIG_COLUMNS]"
                                >
                                    <div class="flex min-w-0 items-center gap-2 sm:px-3 sm:py-2">
                                        <div :class="cn('flex h-8 w-8 shrink-0 items-center justify-center rounded-lg', senderProviderStyles[item.provider].bg)">
                                            <component :is="senderProviderStyles[item.provider].icon" :class="cn('h-4 w-4', senderProviderStyles[item.provider].text)" />
                                        </div>
                                        <div class="min-w-0">
                                            <p class="truncate text-sm font-semibold text-foreground">{{ item.name }}</p>
                                            <p class="truncate text-[10px] text-muted-foreground">{{ SENDER_CHANNEL_LABELS[item.channel] }} · {{ SENDER_PROVIDER_LABELS[item.provider] }}</p>
                                        </div>
                                    </div>
                                    <div class="flex items-center justify-end sm:order-3 sm:justify-center sm:self-stretch">
                                        <Badge
                                            :data-testid="`system-sender-config-${item.id}-status`"
                                            :class="cn('h-5 shrink-0 whitespace-nowrap text-xs', item.enabled ? 'bg-green-500/10 text-green-500' : 'bg-muted text-muted-foreground')"
                                        >{{ item.enabled ? '使用中' : '未启用' }}</Badge>
                                    </div>
                                    <div class="col-span-2 min-w-0 sm:order-2 sm:col-span-1 sm:flex sm:flex-col sm:justify-center sm:self-stretch sm:px-3 sm:py-2">
                                        <p class="truncate font-mono text-xs text-foreground">{{ senderSummary(item) || '—' }}</p>
                                        <p class="text-[10px] text-muted-foreground sm:hidden">{{ item.channel === 'email' ? '发件邮箱 · 服务器' : '签名 · 模板' }}</p>
                                    </div>
                                    <div class="col-span-2 flex items-center justify-end gap-0.5 sm:order-4 sm:col-span-1 sm:justify-center sm:self-stretch sm:px-2">
                                        <TooltipButton
                                            :data-testid="`system-sender-config-${item.id}-test`"
                                            label="发送测试"
                                            variant="ghost"
                                            size="icon"
                                            class="h-8 w-8 text-muted-foreground transition-opacity hover:text-foreground sm:opacity-50 sm:group-hover:opacity-100"
                                            @click="testTarget = item"
                                        >
                                            <Send class="h-3.5 w-3.5" />
                                        </TooltipButton>
                                        <TooltipButton
                                            :data-testid="`system-sender-config-${item.id}-edit`"
                                            label="通道配置"
                                            variant="ghost"
                                            size="icon"
                                            class="h-8 w-8 text-muted-foreground transition-opacity hover:text-foreground sm:opacity-50 sm:group-hover:opacity-100"
                                            @click="router.push(senderEditPath(item.id))"
                                        >
                                            <Settings class="h-3.5 w-3.5" />
                                        </TooltipButton>
                                        <TooltipButton
                                            :data-testid="`system-sender-config-${item.id}-delete`"
                                            label="删除通道"
                                            variant="ghost"
                                            size="icon"
                                            class="h-8 w-8 text-muted-foreground transition-opacity hover:text-destructive sm:opacity-50 sm:group-hover:opacity-100"
                                            @click="deleteTarget = item"
                                        >
                                            <Trash2 class="h-3.5 w-3.5" />
                                        </TooltipButton>
                                    </div>
                                </div>
                            </div>
                        </CardContent>
                    </Card>
                </template>

                <ListEmptyState v-else :icon="Send" message="暂无发信通道" compact />

                <Card v-if="!loading && !loadError" class="shadow-none border-amber-500/30 bg-amber-500/5">
                    <CardContent class="p-4">
                        <div class="flex items-start space-x-3">
                            <Shield class="w-5 h-5 text-amber-500 mt-0.5 shrink-0" />
                            <div>
                                <h4 class="font-bold text-sm mb-1">使用说明</h4>
                                <ul class="text-xs text-muted-foreground space-y-1">
                                    <li>* 用于给用户发注册、登录、找回口令的验证码和商城订单邮件，发信方是你自己的邮箱或短信账号</li>
                                    <li>* 邮件、短信可以各建多套备用，但每种同一时间只启用一套；启用新的一套会自动停用旧的</li>
                                    <li>* 密钥加密保存，保存后不再显示，更换时重新填写即可</li>
                                <li>* 每次要码发没发出去，<button type="button" data-testid="system-sender-configs-code-logs-link" class="font-bold text-primary hover:underline" @click="router.push(CODE_LOGS_PATH)">查看发码记录</button></li>
                                </ul>
                            </div>
                        </div>
                    </CardContent>
                </Card>
            </div>
        </div>

        <SenderTestDialog :config="testTarget" @close="testTarget = null" />

        <ConfirmDeleteDialog
            :open="deleteTarget !== null"
            :object-name="deleteTarget?.name ?? ''"
            object-label="发信通道"
            :description="deleteTarget ? `确定要删除「${deleteTarget.name}」？${deleteTarget.enabled ? '它正在使用中，删除后这类验证码将发不出去。' : ''}` : ''"
            :is-processing="deleting"
            @update:open="closeDeleteDialog"
            @confirm="confirmDelete"
        />
    </div>
</template>
