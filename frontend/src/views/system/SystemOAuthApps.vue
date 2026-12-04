<script setup lang="ts">
// SystemOAuthApps: the list on the 登录应用 tab, shaped like the 收款配置 list. The owner adds at most one
// sign-in app per platform; lines only pick which platforms they offer.
import { computed, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import { useClipboard } from '@vueuse/core';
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
import { OAUTH_ISSUER_HINTS, OAUTH_ISSUER_LABELS, type OAuthAppView } from '@/types/oauthApp';
import { OAUTH_APP_COLUMNS, OAUTH_APP_HEADINGS } from './credentialListGrid';
import { OAUTH_APP_ADD_PATH, oauthAppEditPath } from './settingsPaths';
import { oauthIssuerStyles, oauthCallbackUrl } from './oauthAppDisplay';
import { Copy, KeyRound, Plus, Settings, Shield, Trash2 } from 'lucide-vue-next';

const router = useRouter();
const toast = useToast();
const { copy } = useClipboard();
const { hasAppFilterActions } = useTeleportTargetAvailability();
const scrollbarAlignment = useScrollbarContentAlignment();

const items = ref<OAuthAppView[]>([]);
const loading = ref(true);
const loadError = ref('');
const deleteTarget = ref<OAuthAppView | null>(null);
const deleting = ref(false);

const apps = computed(() => items.value.filter(app => app.configured));
// Every platform already has its app, so there is nothing left to add.
const canAdd = computed(() => !loading.value && !loadError.value && apps.value.length < items.value.length);

const load = async () => {
    loading.value = true;
    loadError.value = '';
    try {
        const res = await api.get<{ items: OAuthAppView[] }>('system/oauth-apps');
        items.value = res.data.items ?? [];
    } catch (error: unknown) {
        loadError.value = getErrorMessage(error, '读取登录应用失败');
    } finally {
        loading.value = false;
    }
};

onMounted(load);

const copyCallback = (app: OAuthAppView) => {
    const url = oauthCallbackUrl(app.callback_url);
    if (!url) return;
    copy(url);
    toast.success('已复制回调地址');
};

const confirmDelete = async () => {
    const target = deleteTarget.value;
    if (!target || deleting.value) return;
    deleting.value = true;
    try {
        await api.delete(`system/oauth-apps/${target.issuer}`);
        items.value = items.value.map(app => (app.issuer === target.issuer
            ? { ...app, configured: false, app_id: '', secret_set: false, enabled: false, callback_url: '', updated_at: null }
            : app));
        toast.deleted(`${OAUTH_ISSUER_LABELS[target.issuer]}登录应用已删除`);
        deleteTarget.value = null;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '删除登录应用失败'));
    } finally {
        deleting.value = false;
    }
};

// Deleting keeps the keys people bound: setting the same app up again brings them back, while
// another app means binding again.
const deleteDescription = (app: OAuthAppView) => {
    const label = OAUTH_ISSUER_LABELS[app.issuer];
    const bound = app.bound_count > 0
        ? `已有 ${app.bound_count} 人绑定了${label}，删除后他们暂时不能用${label}登录，重新配回同一个应用即可恢复。`
        : '';
    return `确定要删除「${label}」登录应用？${bound}勾选了这个平台的软件线将无法再扫码登录或注册。`;
};

const closeDeleteDialog = (open: boolean) => {
    if (!open && !deleting.value) deleteTarget.value = null;
};
</script>

<template>
    <div data-testid="system-oauth-apps-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div :ref="scrollbarAlignment.setScrollContainer" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="system-oauth-apps-content" class="space-y-3 md:space-y-4">
                <Teleport to="#page-header-actions" defer>
                    <Button
                        v-if="canAdd"
                        data-testid="system-oauth-apps-add-button"
                        variant="outline"
                        size="sm"
                        class="app-control-panel hidden h-8 text-xs sm:inline-flex"
                        @click="router.push(OAUTH_APP_ADD_PATH)"
                    >
                        <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建
                    </Button>
                </Teleport>

                <!-- 系统设置 hides header actions on phones, so add sits here. -->
                <div v-if="canAdd && !hasAppFilterActions" class="flex justify-end sm:hidden">
                    <Button data-testid="system-oauth-apps-inline-add-button" size="sm" class="h-8 text-xs" @click="router.push(OAUTH_APP_ADD_PATH)">
                        <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建
                    </Button>
                </div>

                <ListLoadingState v-if="loading" />
                <ListErrorState v-else-if="loadError" title="登录应用暂时不可用" :message="loadError" @retry="load" />

                <Card v-else-if="apps.length > 0" class="app-content-panel border-muted shadow-none">
                    <CardContent class="p-0">
                        <ListColumnHeader data-test-id="system-oauth-app-list-header" show-from="sm" :columns="OAUTH_APP_COLUMNS" :headings="OAUTH_APP_HEADINGS" />
                        <div class="divide-y">
                            <div
                                v-for="app in apps"
                                :key="app.issuer"
                                :data-testid="`system-oauth-app-row-${app.issuer}`"
                                :class="['group grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1 px-3 py-2 transition-colors hover:bg-muted/30 sm:gap-0 sm:px-0 sm:py-0', OAUTH_APP_COLUMNS]"
                            >
                                <div class="flex min-w-0 items-center gap-2 sm:px-3 sm:py-2">
                                    <div :class="cn('flex h-8 w-8 shrink-0 items-center justify-center rounded-lg', oauthIssuerStyles[app.issuer].bg)">
                                        <component :is="oauthIssuerStyles[app.issuer].icon" :class="cn('h-4 w-4', oauthIssuerStyles[app.issuer].text)" />
                                    </div>
                                    <div class="min-w-0">
                                        <p class="truncate text-sm font-semibold text-foreground">{{ OAUTH_ISSUER_LABELS[app.issuer] }}</p>
                                        <p class="truncate text-[10px] text-muted-foreground">{{ OAUTH_ISSUER_HINTS[app.issuer] }}</p>
                                    </div>
                                </div>
                                <div class="flex items-center justify-end sm:order-4 sm:justify-center sm:self-stretch">
                                    <Badge
                                        :data-testid="`system-oauth-app-${app.issuer}-status`"
                                        :class="cn('h-5 shrink-0 whitespace-nowrap text-xs', app.enabled ? 'bg-green-500/10 text-green-500' : 'bg-red-500/10 text-red-500')"
                                    >{{ app.enabled ? '已启用' : '已停用' }}</Badge>
                                </div>
                                <div class="col-span-2 min-w-0 sm:order-2 sm:col-span-1 sm:flex sm:flex-col sm:justify-center sm:self-stretch sm:px-3 sm:py-2">
                                    <p :data-testid="`system-oauth-app-${app.issuer}-app-id`" class="truncate font-mono text-xs text-foreground">{{ app.app_id }}</p>
                                    <p class="text-[10px] text-muted-foreground sm:hidden">AppID</p>
                                </div>
                                <div class="col-span-2 flex min-w-0 items-center gap-1 sm:order-3 sm:col-span-1 sm:self-stretch sm:px-3 sm:py-2">
                                    <div class="min-w-0 flex-1">
                                        <p :data-testid="`system-oauth-app-${app.issuer}-callback`" class="truncate font-mono text-xs text-foreground">{{ oauthCallbackUrl(app.callback_url) }}</p>
                                        <p class="text-[10px] text-muted-foreground sm:hidden">回调地址</p>
                                    </div>
                                    <TooltipButton label="复制回调地址" variant="ghost" size="icon" class="h-7 w-7 shrink-0 text-muted-foreground" @click="copyCallback(app)">
                                        <Copy class="h-3.5 w-3.5" />
                                    </TooltipButton>
                                </div>
                                <div class="col-span-2 flex items-center justify-end gap-0.5 sm:order-5 sm:col-span-1 sm:justify-center sm:self-stretch sm:px-2">
                                    <TooltipButton
                                        :data-testid="`system-oauth-app-${app.issuer}-edit`"
                                        label="应用配置"
                                        variant="ghost"
                                        size="icon"
                                        class="h-8 w-8 text-muted-foreground transition-opacity hover:text-foreground sm:opacity-50 sm:group-hover:opacity-100"
                                        @click="router.push(oauthAppEditPath(app.issuer))"
                                    >
                                        <Settings class="h-3.5 w-3.5" />
                                    </TooltipButton>
                                    <TooltipButton
                                        :data-testid="`system-oauth-app-${app.issuer}-delete`"
                                        label="删除应用"
                                        variant="ghost"
                                        size="icon"
                                        class="h-8 w-8 text-muted-foreground transition-opacity hover:text-destructive sm:opacity-50 sm:group-hover:opacity-100"
                                        @click="deleteTarget = app"
                                    >
                                        <Trash2 class="h-3.5 w-3.5" />
                                    </TooltipButton>
                                </div>
                            </div>
                        </div>
                    </CardContent>
                </Card>

                <ListEmptyState v-else :icon="KeyRound" message="暂无登录应用" compact />

                <Card v-if="!loading && !loadError" class="shadow-none border-amber-500/30 bg-amber-500/5">
                    <CardContent class="p-4">
                        <div class="flex items-start space-x-3">
                            <Shield class="w-5 h-5 text-amber-500 mt-0.5 shrink-0" />
                            <div>
                                <h4 class="font-bold text-sm mb-1">使用说明</h4>
                                <ul class="text-xs text-muted-foreground space-y-1">
                                    <li>* 每个平台添加一个网站应用，所有软件线共用；软件线在注册配置里勾选要开放的平台</li>
                                    <li>* 保存后生成回调地址，把它填回平台的授权回调设置里</li>
                                    <li>* AppSecret 加密保存，保存后不再显示，更换时重新填写即可</li>
                                </ul>
                            </div>
                        </div>
                    </CardContent>
                </Card>
            </div>
        </div>

        <ConfirmDeleteDialog
            :open="deleteTarget !== null"
            :object-name="deleteTarget ? OAUTH_ISSUER_LABELS[deleteTarget.issuer] : ''"
            object-label="登录应用"
            :description="deleteTarget ? deleteDescription(deleteTarget) : ''"
            :is-processing="deleting"
            @update:open="closeDeleteDialog"
            @confirm="confirmDelete"
        />
    </div>
</template>
