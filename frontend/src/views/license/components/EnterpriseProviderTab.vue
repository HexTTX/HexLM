<script setup lang="ts">
// EnterpriseProviderTab: the OIDC identity source of a per-user organization. The owner fills it in,
// and the server reads its discovery before saving; the enterprise admin only rotates the secret.
// What the provider and the client deployment need is shown ready to copy.
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useClipboard } from '@vueuse/core';
import { Copy, Fingerprint, KeyRound, Loader2, Pencil } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useSafeTimers, type SafeTimeoutHandle } from '@/composables/useSafeTimers';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import type { Enterprise, EnterpriseProvider } from '@/types/enterprise';
import { getErrorMessage } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import { OWNER_ENTERPRISE_PORTAL, type EnterprisePortal } from './enterprisePortal';

const props = withDefaults(defineProps<{
    enterprise: Enterprise;
    portal?: EnterprisePortal;
    active?: boolean;
}>(), {
    portal: () => OWNER_ENTERPRISE_PORTAL,
    active: true,
});

const toast = useToast();
const { copy } = useClipboard();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();
// undefined while loading; null when the organization has no source yet.
const provider = ref<EnterpriseProvider | null | undefined>(undefined);
const showInitialLoading = ref(false);
const loadError = ref('');
let loadingTimer: SafeTimeoutHandle | null = null;
let stale = false;
const editing = ref(false);
const form = reactive({ issuer_url: '', client_id: '', client_secret: '' });
// Why the last save was refused, shown under the form rather than as a toast.
const saveError = ref('');
const saving = ref(false);
const rotateOpen = ref(false);
const rotateSecret = ref('');
const rotating = ref(false);

const basePath = () => props.portal.base(props.enterprise.organization_id);
const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];
const showForm = computed(() => props.portal.manageProvider && (editing.value || provider.value === null));

async function load() {
    const orgId = props.enterprise.organization_id;
    stale = false;
    loadError.value = '';
    clearSafeTimeout(loadingTimer);
    if (provider.value === undefined) {
        loadingTimer = setSafeTimeout(() => {
            if (provider.value === undefined && !loadError.value) showInitialLoading.value = true;
        }, 150);
    }
    try {
        const response = await api.get(`${basePath()}/provider`);
        if (orgId !== props.enterprise.organization_id) return;
        provider.value = response.data.provider ?? null;
    } catch (err: unknown) {
        if (orgId !== props.enterprise.organization_id) return;
        loadError.value = getErrorMessage(err, '身份来源暂时不可用，请稍后重试');
    } finally {
        clearSafeTimeout(loadingTimer);
        loadingTimer = null;
        showInitialLoading.value = false;
    }
}

onMounted(load);
watch(() => props.enterprise.organization_id, () => {
    editing.value = false;
    if (props.active) void load();
    else stale = true;
});
watch(() => props.active, active => {
    if (active && stale) void load();
});

function startEdit() {
    const current = provider.value;
    Object.assign(form, { issuer_url: current?.issuer_url ?? '', client_id: current?.client_id ?? '', client_secret: '' });
    saveError.value = '';
    editing.value = true;
}

watch(provider, value => {
    if (value === null) startEdit();
});

async function save() {
    if (saving.value) return;
    if (!form.issuer_url.trim() || !form.client_id.trim() || (!provider.value && !form.client_secret.trim())) {
        saveError.value = provider.value ? 'Issuer 地址与 Client ID 都要填' : 'Issuer 地址、Client ID 与 Client Secret 都要填';
        return;
    }
    saving.value = true;
    saveError.value = '';
    try {
        const { data } = await api.put(`${basePath()}/provider`, {
            issuer_url: form.issuer_url.trim(), client_id: form.client_id.trim(), client_secret: form.client_secret.trim(),
        });
        provider.value = data.provider;
        editing.value = false;
        toast.success('已保存身份来源');
    } catch (err: unknown) {
        saveError.value = getErrorMessage(err, '保存失败，请稍后再试');
    } finally {
        saving.value = false;
    }
}

function openRotate() {
    rotateSecret.value = '';
    rotateOpen.value = true;
}

function focusRotate(event: Event) {
    event.preventDefault();
    document.getElementById('enterprise-provider-rotate-secret')?.focus();
}

async function submitRotate() {
    const secret = rotateSecret.value.trim();
    if (!secret || /\s/.test(secret)) {
        toast.warning('Client Secret 不能为空，也不能有空格');
        return;
    }
    if (rotating.value) return;
    rotating.value = true;
    try {
        const { data } = await api.post(`${basePath()}/provider/rotate`, { client_secret: secret });
        provider.value = data.provider;
        rotateOpen.value = false;
        toast.success('已换密钥');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '换密钥失败'));
    } finally {
        rotating.value = false;
    }
}

function copyValue(label: string, value: string) {
    copy(value);
    toast.success(`已复制${label}`);
}

const copyRows = computed(() => {
    const current = provider.value;
    if (!current) return [];
    return [
        { key: 'callback', label: '回调地址', short: '回调', hint: '填进 IdP 的应用里', value: current.callback_url },
        { key: 'provider-id', label: 'ProviderID', short: 'ProviderID', hint: '交给客户端部署', value: current.provider_id },
        { key: 'authorize', label: '授权端点', short: '授权端点', hint: '交给客户端部署', value: current.authorization_endpoint },
    ];
});
</script>

<template>
    <div data-testid="enterprise-provider" class="space-y-3">
        <ListErrorState v-if="loadError" title="身份来源暂时不可用" :message="loadError" @retry="load" />
        <ListLoadingState v-else-if="provider === undefined && showInitialLoading" />
        <div v-else-if="provider === undefined" />

        <Card v-else-if="showForm" data-testid="enterprise-provider-form" class="overflow-hidden shadow-none border-border/60 bg-muted/15">
            <div class="border-b border-border/50 px-4 py-2 text-xs font-semibold text-muted-foreground">OIDC 身份来源配置</div>
            <CardContent class="space-y-3 p-4">
                <div class="grid gap-3 sm:grid-cols-2">
                    <div class="space-y-1.5 sm:col-span-2">
                        <Label for="enterprise-provider-issuer" class="block text-xs font-bold opacity-70">Issuer 地址</Label>
                        <Input id="enterprise-provider-issuer" v-model="form.issuer_url" data-testid="enterprise-provider-issuer" placeholder="https://sso.example.com/realms/main" autocomplete="off" :class="inputClass" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="enterprise-provider-client" class="block text-xs font-bold opacity-70">Client ID</Label>
                        <Input id="enterprise-provider-client" v-model="form.client_id" data-testid="enterprise-provider-client" autocomplete="off" :class="inputClass" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="enterprise-provider-secret" class="block text-xs font-bold opacity-70">Client Secret</Label>
                        <Input
                            id="enterprise-provider-secret"
                            v-model="form.client_secret"
                            data-testid="enterprise-provider-secret"
                            type="password"
                            autocomplete="new-password"
                            :placeholder="provider ? '留空即不改' : ''"
                            :class="inputClass"
                        />
                    </div>
                </div>
                <p class="text-[10px] text-muted-foreground">
                    <span class="sm:hidden">眼下只接标准 OIDC</span>
                    <span class="hidden sm:inline">眼下只接标准 OIDC（Keycloak、Authentik、Casdoor、MaxKey 等）；保存时会去读它的配置</span>
                </p>
                <p v-if="saveError" data-testid="enterprise-provider-error" class="rounded-md bg-destructive/10 px-3 py-2 text-xs text-destructive">{{ saveError }}</p>
                <div class="flex justify-end gap-2">
                    <Button v-if="provider" variant="outline" class="h-9 sm:h-8" :disabled="saving" @click="editing = false">取消</Button>
                    <Button data-testid="enterprise-provider-save" class="h-9 sm:h-8" :disabled="saving" @click="save">
                        <Loader2 v-if="saving" class="w-4 h-4 mr-2 animate-spin" />
                        保存
                    </Button>
                </div>
            </CardContent>
        </Card>

        <ListEmptyState v-else-if="!provider" data-testid="enterprise-provider-empty" :icon="Fingerprint" message="会长还没配身份来源" compact />

        <template v-else>
            <Card data-testid="enterprise-provider-view" class="overflow-hidden shadow-none border-border/60 bg-muted/15">
                <div class="flex items-center justify-between gap-2 border-b border-border/50 px-4 py-2">
                    <span class="text-xs font-semibold text-muted-foreground">OIDC 身份来源</span>
                    <div class="flex shrink-0 items-center gap-1">
                        <TooltipButton data-testid="enterprise-provider-rotate" label="换密钥" variant="ghost" size="icon" class="h-7 w-7 text-muted-foreground hover:text-foreground" @click="openRotate">
                            <KeyRound class="w-3.5 h-3.5" />
                        </TooltipButton>
                        <TooltipButton v-if="portal.manageProvider" data-testid="enterprise-provider-edit" label="修改" variant="ghost" size="icon" class="h-7 w-7 text-muted-foreground hover:text-foreground" @click="startEdit">
                            <Pencil class="w-3.5 h-3.5" />
                        </TooltipButton>
                    </div>
                </div>
                <CardContent class="divide-y divide-border/50 p-0 text-sm">
                    <div class="flex items-center justify-between gap-4 px-4 py-2.5">
                        <span class="shrink-0 text-xs text-muted-foreground">Issuer 地址</span>
                        <HoverTooltip :content="provider.issuer_url">
                            <span data-testid="enterprise-provider-issuer-value" class="min-w-0 truncate text-right font-mono text-xs font-medium text-foreground">{{ provider.issuer_url }}</span>
                        </HoverTooltip>
                    </div>
                    <div class="flex items-center justify-between gap-4 px-4 py-2.5">
                        <span class="shrink-0 text-xs text-muted-foreground">Client ID</span>
                        <span class="min-w-0 truncate text-right font-mono text-xs font-medium text-foreground">{{ provider.client_id }}</span>
                    </div>
                    <div class="flex items-center justify-between gap-4 px-4 py-2.5">
                        <span class="shrink-0 text-xs text-muted-foreground">密钥状态</span>
                        <span class="text-xs font-medium text-success">已设置</span>
                    </div>
                    <div class="flex items-center justify-between gap-4 px-4 py-2.5">
                        <span class="shrink-0 text-xs text-muted-foreground">更新时间</span>
                        <span class="font-mono text-xs tabular-nums text-muted-foreground">{{ formatDateTime(provider.updated_at) }}</span>
                    </div>
                </CardContent>
            </Card>
            <Card class="overflow-hidden shadow-none border-border/60 bg-muted/15">
                <div class="border-b border-border/50 px-4 py-2 text-xs font-semibold text-muted-foreground">接入参数</div>
                <CardContent class="divide-y divide-border/50 p-0">
                    <div v-for="row in copyRows" :key="row.key" :data-testid="`enterprise-provider-copy-${row.key}`" class="flex items-center gap-2 px-4 py-2.5">
                        <div class="min-w-0 flex-1">
                            <p class="text-xs text-muted-foreground">
                                <span class="sm:hidden">{{ row.short }}</span>
                                <span class="hidden sm:inline">{{ row.label }} · {{ row.hint }}</span>
                            </p>
                            <p class="mt-0.5 truncate font-mono text-xs text-foreground">{{ row.value }}</p>
                        </div>
                        <TooltipButton :label="`复制${row.label}`" variant="ghost" size="icon" class="h-8 w-8 shrink-0 text-muted-foreground hover:text-foreground" @click="copyValue(row.label, row.value)">
                            <Copy class="w-4 h-4" />
                        </TooltipButton>
                    </div>
                </CardContent>
            </Card>
        </template>
    </div>

    <Dialog v-if="rotateOpen" :open="true" @update:open="value => { if (!rotating) rotateOpen = value; }">
        <DialogContent data-testid="enterprise-provider-rotate-dialog" :show-close="false" class="max-w-[520px] sm:gap-2 sm:p-6" @open-auto-focus="focusRotate">
            <DialogHeaderRow test-id="enterprise-provider-rotate" :icon="KeyRound" title="换密钥" description="只换 Client Secret，其余不变" />
            <div data-testid="enterprise-provider-rotate-body" class="sm:border-y sm:border-border/60 sm:py-2">
                <div class="space-y-1.5">
                    <Label for="enterprise-provider-rotate-secret" class="block text-xs font-bold opacity-70">新的 Client Secret</Label>
                    <Input
                        id="enterprise-provider-rotate-secret"
                        v-model="rotateSecret"
                        data-testid="enterprise-provider-rotate-secret"
                        type="password"
                        autocomplete="new-password"
                        :class="inputClass"
                        @keydown.enter="submitRotate"
                    />
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="rotating" @click="rotateOpen = false">取消</Button>
                <Button data-testid="enterprise-provider-rotate-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="rotating" @click="submitRotate">
                    <Loader2 v-if="rotating" class="w-4 h-4 mr-2 animate-spin" />
                    保存
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
