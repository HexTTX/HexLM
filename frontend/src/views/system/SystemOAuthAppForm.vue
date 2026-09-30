<script setup lang="ts">
// SystemOAuthAppForm: adds or edits one sign-in app inside the 登录应用 tab, like the 收款配置 forms.
// With an issuer it edits that platform's app; without one it adds an app for a platform that has none.
import { computed, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import { useClipboard } from '@vueuse/core';
import api from '@/lib/axios';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import { Card, CardContent } from '@/components/ui/card';
import { Button, TooltipButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { cn } from '@/lib/utils';
import { getErrorMessage } from '@/utils/errors';
import { OAUTH_ISSUERS, OAUTH_ISSUER_HINTS, OAUTH_ISSUER_LABELS, isOAuthIssuer, type OAuthAppView, type OAuthIssuer } from '@/types/oauthApp';
import { OAUTH_TAB_PATH, oauthAppEditPath } from './settingsPaths';
import { oauthCallbackUrl, oauthIssuerStyles } from './oauthAppDisplay';
import { ArrowLeft, Copy, Eye, EyeOff, KeyRound, LayoutGrid, Loader2, Replace, Shield } from 'lucide-vue-next';

const props = defineProps<{ issuer?: string }>();

const router = useRouter();
const toast = useToast();
const { copy } = useClipboard();
const scrollbarAlignment = useScrollbarContentAlignment();

const isEdit = computed(() => props.issuer !== undefined);
const items = ref<OAuthAppView[]>([]);
const loading = ref(true);
const loadError = ref('');
const saving = ref(false);
const showSecret = ref(false);

const selected = ref<OAuthIssuer | ''>('');
const appId = ref('');
// The AppID the form opened with, to tell a replaced app from a renewed secret.
const savedAppId = ref('');
const confirmReplace = ref(false);
const appSecret = ref('');
const enabled = ref(true);

const current = computed(() => items.value.find(app => app.issuer === selected.value));
const isConfigured = (issuer: OAuthIssuer) => items.value.some(app => app.issuer === issuer && app.configured);
const callbackUrl = computed(() => oauthCallbackUrl(current.value?.callback_url ?? ''));
const secretRequired = computed(() => !current.value?.secret_set);
const canSave = computed(() => Boolean(selected.value) && appId.value.trim() !== '' && (!secretRequired.value || appSecret.value.trim() !== ''));

const load = async () => {
    loading.value = true;
    loadError.value = '';
    try {
        const res = await api.get<{ items: OAuthAppView[] }>('system/oauth-apps');
        items.value = res.data.items ?? [];
    } catch (error: unknown) {
        loadError.value = getErrorMessage(error, '读取登录应用失败');
        return;
    } finally {
        loading.value = false;
    }
    if (!isEdit.value) return;
    // A link to a platform without an app has nothing to edit.
    if (!isOAuthIssuer(props.issuer) || !isConfigured(props.issuer)) {
        toast.warning('这个登录应用不存在或已被删除');
        router.replace(OAUTH_TAB_PATH);
        return;
    }
    const app = items.value.find(item => item.issuer === props.issuer)!;
    selected.value = app.issuer;
    appId.value = app.app_id;
    savedAppId.value = app.app_id;
    enabled.value = app.enabled;
};

onMounted(load);

const selectIssuer = (issuer: OAuthIssuer) => {
    if (isEdit.value || isConfigured(issuer)) return;
    selected.value = issuer;
};

const copyCallback = () => {
    if (!callbackUrl.value) return;
    copy(callbackUrl.value);
    toast.success('已复制回调地址');
};

// Keys belong to the app that issued them: another AppID gives the same person another ID, so
// everyone bound must bind again. Bindings stay, and the old AppID brings them back.
const boundCount = computed(() => current.value?.bound_count ?? 0);
const replacesApp = computed(() => boundCount.value > 0 && (!isEdit.value || appId.value.trim() !== savedAppId.value));
const replaceNotice = computed(() => {
    const label = selected.value ? OAUTH_ISSUER_LABELS[selected.value] : '';
    return isEdit.value
        ? `已有 ${boundCount.value} 人绑定了${label}，换了 AppID 他们要重新绑定；改回原来的 AppID 还能照常使用。`
        : `已有 ${boundCount.value} 人绑定过${label}，填回原来的 AppID 他们照常能用，换了应用就要重新绑定。`;
});

const save = async () => {
    if (!selected.value) { toast.warning('请先选择登录平台'); return; }
    if (!canSave.value) { toast.warning(secretRequired.value ? '请填写 AppID 和 AppSecret' : '请填写 AppID'); return; }
    if (replacesApp.value && !confirmReplace.value) {
        confirmReplace.value = true;
        return;
    }
    confirmReplace.value = false;
    const issuer = selected.value;
    const body: Record<string, unknown> = { app_id: appId.value.trim(), enabled: enabled.value };
    // Leaving the secret empty keeps the stored one.
    if (appSecret.value.trim()) body.app_secret = appSecret.value.trim();
    saving.value = true;
    try {
        const res = await api.put<OAuthAppView>(`system/oauth-apps/${issuer}`, body);
        items.value = items.value.map(app => (app.issuer === issuer ? res.data : app));
        appSecret.value = '';
        if (isEdit.value) {
            toast.success('保存成功');
            router.push(OAUTH_TAB_PATH);
        } else {
            // The callback URL exists only after the first save, so the edit form opens to show it.
            toast.success('创建成功，请把回调地址填回平台');
            router.replace(oauthAppEditPath(issuer));
        }
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, isEdit.value ? '保存失败' : '创建失败'));
    } finally {
        saving.value = false;
    }
};
</script>

<template>
    <div class="flex min-w-0 flex-1 flex-col">
        <div :ref="scrollbarAlignment.setScrollContainer" :data-testid="isEdit ? 'system-oauth-app-edit-page' : 'system-oauth-app-add-page'" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
            <div :ref="scrollbarAlignment.setContentContainer" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loading" />
                <ListErrorState v-else-if="loadError" title="登录应用暂时不可用" :message="loadError" @retry="load" />
                <template v-else>
                    <!-- Platform -->
                    <Card class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-4">
                            <div class="flex items-center space-x-2 mb-4">
                                <LayoutGrid class="h-4 w-4 text-primary" />
                                <span class="font-bold">{{ isEdit ? '登录平台' : '选择登录平台' }}</span>
                            </div>
                            <div class="grid grid-cols-3 gap-3">
                                <button
                                    v-for="issuer in OAUTH_ISSUERS"
                                    :key="issuer"
                                    type="button"
                                    :data-testid="`system-oauth-app-form-issuer-${issuer}`"
                                    :disabled="isEdit ? issuer !== selected : isConfigured(issuer)"
                                    :aria-pressed="selected === issuer"
                                    :class="cn(
                                        'rounded-lg border-2 p-3 text-center transition-all disabled:cursor-not-allowed disabled:opacity-40',
                                        selected === issuer ? `${oauthIssuerStyles[issuer].border} ${oauthIssuerStyles[issuer].bg}` : 'border-muted enabled:hover:border-primary/30',
                                    )"
                                    @click="selectIssuer(issuer)"
                                >
                                    <div :class="cn('mx-auto mb-2 flex h-10 w-10 items-center justify-center rounded-xl', oauthIssuerStyles[issuer].bg)">
                                        <component :is="oauthIssuerStyles[issuer].icon" :class="cn('h-5 w-5', oauthIssuerStyles[issuer].text)" />
                                    </div>
                                    <p class="text-sm font-medium">{{ OAUTH_ISSUER_LABELS[issuer] }}</p>
                                    <p class="mt-1 line-clamp-1 text-[10px] text-muted-foreground">
                                        {{ !isEdit && isConfigured(issuer) ? '已添加' : OAUTH_ISSUER_HINTS[issuer] }}
                                    </p>
                                </button>
                            </div>
                        </CardContent>
                    </Card>

                    <!-- Credentials -->
                    <Card v-if="selected" class="app-content-panel shadow-none border-muted animate-in slide-in-from-bottom-2 duration-300">
                        <CardContent class="p-4">
                            <div class="flex items-center space-x-2 mb-4">
                                <KeyRound class="h-4 w-4 text-primary" />
                                <span class="font-bold">应用密钥配置</span>
                            </div>
                            <div class="grid gap-4 md:grid-cols-2">
                                <div class="space-y-1.5">
                                    <div class="flex h-4 items-center">
                                        <Label for="system-oauth-app-form-app-id" class="text-xs">应用ID (AppID)</Label>
                                    </div>
                                    <Input
                                        id="system-oauth-app-form-app-id"
                                        v-model="appId"
                                        data-testid="system-oauth-app-form-app-id"
                                        autocomplete="off"
                                        placeholder="平台开放后台里的 AppID"
                                        :class="['h-9 font-mono text-xs', dialogInputClass]"
                                    />
                                </div>
                                <div class="space-y-1.5">
                                    <div class="flex h-4 items-center justify-between">
                                        <Label for="system-oauth-app-form-secret" class="text-xs">应用密钥 (AppSecret)</Label>
                                        <TooltipButton variant="ghost" size="icon" :label="showSecret ? '隐藏 AppSecret' : '显示 AppSecret'" class="h-5 w-5" @click="showSecret = !showSecret">
                                            <component :is="showSecret ? Eye : EyeOff" class="w-3 h-3" />
                                        </TooltipButton>
                                    </div>
                                    <Input
                                        id="system-oauth-app-form-secret"
                                        v-model="appSecret"
                                        data-testid="system-oauth-app-form-secret"
                                        :type="showSecret ? 'text' : 'password'"
                                        autocomplete="new-password"
                                        spellcheck="false"
                                        data-lpignore="true"
                                        data-1p-ignore="true"
                                        :placeholder="secretRequired ? '首次配置必填' : '已设置，留空则不修改'"
                                        :class="['h-9 font-mono text-xs', dialogInputClass]"
                                    />
                                </div>
                                <fieldset data-testid="system-oauth-app-form-status" class="space-y-1.5">
                                    <legend class="text-xs">运行状态</legend>
                                    <div class="flex h-9 items-center space-x-4">
                                        <label for="system-oauth-app-form-enabled" class="flex cursor-pointer items-center space-x-2">
                                            <input id="system-oauth-app-form-enabled" v-model="enabled" type="radio" :value="true" class="accent-green-500" />
                                            <span class="text-sm">启用</span>
                                        </label>
                                        <label for="system-oauth-app-form-disabled" class="flex cursor-pointer items-center space-x-2">
                                            <input id="system-oauth-app-form-disabled" v-model="enabled" type="radio" :value="false" class="accent-red-500" />
                                            <span class="text-sm">停用</span>
                                        </label>
                                    </div>
                                </fieldset>
                                <div class="space-y-1.5">
                                    <div class="flex h-4 items-center justify-between">
                                        <Label for="system-oauth-app-form-callback" class="text-xs">授权回调地址</Label>
                                        <TooltipButton variant="ghost" size="icon" label="复制回调地址" class="h-5 w-5" :disabled="!callbackUrl" @click="copyCallback">
                                            <Copy class="w-3 h-3" />
                                        </TooltipButton>
                                    </div>
                                    <Input
                                        id="system-oauth-app-form-callback"
                                        :model-value="callbackUrl"
                                        data-testid="system-oauth-app-form-callback"
                                        readonly
                                        placeholder="保存后生成，填回平台的授权回调设置"
                                        :class="['h-9 font-mono text-xs', dialogInputClass]"
                                    />
                                </div>
                            </div>
                        </CardContent>
                    </Card>

                    <Card v-if="selected" class="shadow-none border-amber-500/30 bg-amber-500/5">
                        <CardContent class="p-4">
                            <div class="flex items-start space-x-3">
                                <Shield class="w-5 h-5 text-amber-500 mt-0.5 shrink-0" />
                                <div>
                                    <h4 class="font-bold text-sm mb-1">安全提示</h4>
                                    <ul class="text-xs text-muted-foreground space-y-1">
                                        <li>• AppSecret 加密存储，保存后不再显示，请勿泄露给他人</li>
                                        <li>• 在平台后台创建的必须是网站应用，授权回调域需与回调地址一致</li>
                                        <li>• 停用后，软件线仍保留勾选，但用户暂时无法用这个平台扫码</li>
                                    </ul>
                                </div>
                            </div>
                        </CardContent>
                    </Card>
                </template>
            </div>
        </div>

        <ActionConfirmDialog
            :open="confirmReplace"
            title="更换登录应用"
            :description="selected ? OAUTH_ISSUER_LABELS[selected] : ''"
            :notice="replaceNotice"
            notice-short="已绑定的人要重新绑定"
            confirm-text="仍然保存"
            :icon="Replace"
            icon-class="text-warning"
            :is-processing="saving"
            data-test-id="system-oauth-app-replace"
            @update:open="open => { if (!open && !saving) confirmReplace = false; }"
            @confirm="save"
        />

        <!-- Actions go to the layout footer, like the other 系统设置 tabs. -->
        <Teleport to="#page-footer-actions" defer>
            <div data-testid="system-oauth-app-form-footer" class="flex w-full items-center justify-between gap-2">
                <Button variant="ghost" size="sm" class="h-9 px-3 text-xs font-bold text-muted-foreground transition-colors hover:bg-primary/5 hover:text-primary" @click="router.push(OAUTH_TAB_PATH)">
                    <ArrowLeft class="w-3.5 h-3.5 mr-1.5" />返回列表
                </Button>
                <Button
                    data-testid="system-oauth-app-form-save"
                    size="sm"
                    :disabled="saving || !canSave"
                    class="h-9 px-6 text-xs font-bold shadow-md bg-primary text-primary-foreground transition-all duration-200 hover:bg-primary/90 hover:shadow-lg hover:shadow-primary/20"
                    @click="save"
                >
                    <Loader2 v-if="saving" class="w-3.5 h-3.5 mr-1.5 animate-spin" />
                    保存应用
                </Button>
            </div>
        </Teleport>
    </div>
</template>
