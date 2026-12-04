<script setup lang="ts">
// EnterpriseCredentialsTab: the organization's shared credentials; accounts, card numbers and dogs
// are made here, and one can be reset or erased on its own.
import { onMounted, ref, watch, type Component } from 'vue';
import { CreditCard, Download, KeyRound, KeySquare, Loader2, Trash2, Usb, UserPlus, UserRound } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useSafeTimers, type SafeTimeoutHandle } from '@/composables/useSafeTimers';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import {
    SHARED_CREDENTIAL_MODE_LABELS,
    sharedCredentialConfirm,
    sharedCredentialName,
    type Enterprise,
    type SharedCredential,
    type SharedCredentialMode,
} from '@/types/enterprise';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import EndUserDogEnrollDialog from './EndUserDogEnrollDialog.vue';
import EnterpriseSecretResult, { type EnterpriseSecret } from './EnterpriseSecretResult.vue';
import { OWNER_ENTERPRISE_PORTAL, type EnterprisePortal } from './enterprisePortal';
import { ENTERPRISE_CREDENTIAL_COLUMNS, ENTERPRISE_CREDENTIAL_HEADINGS } from './enterpriseListGrids';

const MODE_ICONS: Record<SharedCredentialMode, Component> = {
    account: UserRound,
    onecard: CreditCard,
    hardkey: Usb,
};

const props = withDefaults(defineProps<{
    enterprise: Enterprise;
    appId: string;
    portal?: EnterprisePortal;
    active?: boolean;
}>(), {
    portal: () => OWNER_ENTERPRISE_PORTAL,
    active: true,
});

const emit = defineEmits<{
    changed: [];
    'count-change': [count: number | null];
}>();

const toast = useToast();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();
const items = ref<SharedCredential[] | null>(null);
const showInitialLoading = ref(false);
const loadError = ref('');
let loadingTimer: SafeTimeoutHandle | null = null;
let stale = false;

const accountOpen = ref(false);
const accountName = ref('');
const dogOpen = ref(false);
const resetTarget = ref<SharedCredential | null>(null);
const eraseTarget = ref<SharedCredential | null>(null);
const exportTarget = ref<SharedCredential | null>(null);
const eraseConfirm = ref('');
// Set when the server refuses to erase because an enforcement is still running; shown in the dialog.
const eraseRefused = ref(false);
const processing = ref(false);
const cardProcessing = ref(false);
const secret = ref<EnterpriseSecret | null>(null);

const basePath = () => props.portal.base(props.enterprise.organization_id);

async function load() {
    const orgId = props.enterprise.organization_id;
    stale = false;
    loadError.value = '';
    clearSafeTimeout(loadingTimer);
    if (items.value === null) {
        loadingTimer = setSafeTimeout(() => {
            if (items.value === null && !loadError.value) showInitialLoading.value = true;
        }, 150);
    }
    try {
        const response = await api.get(`${basePath()}/credentials`);
        if (orgId !== props.enterprise.organization_id) return;
        const loaded = response.data.items || [];
        items.value = loaded;
        emit('count-change', loaded.length);
    } catch (err: unknown) {
        if (orgId !== props.enterprise.organization_id) return;
        loadError.value = getErrorMessage(err, '共用凭据暂时不可用，请稍后重试');
    } finally {
        clearSafeTimeout(loadingTimer);
        loadingTimer = null;
        showInitialLoading.value = false;
    }
}

onMounted(load);
watch(() => props.enterprise.organization_id, () => {
    if (props.active) void load();
    else stale = true;
});
watch(() => props.active, active => {
    if (active && stale) void load();
});

function changed() {
    void load();
    emit('changed');
}

function meta(credential: SharedCredential): string {
    const created = formatDateTime(credential.created_at, 'date');
    const day = created.startsWith(`${new Date().getFullYear()}-`) ? created.slice(5) : created;
    return `已登记 ${credential.registered} 台 · 在线 ${credential.online} 台 · 建于 ${day}`;
}

function openAccount() {
    accountName.value = '';
    accountOpen.value = true;
}

function focusAccountName(event: Event) {
    event.preventDefault();
    document.getElementById('enterprise-account-name')?.focus();
}

async function submitAccount() {
    const userName = accountName.value.trim();
    if (!userName || /\s/.test(userName)) {
        toast.warning('用户名不能为空，也不能有空格');
        return;
    }
    if (processing.value) return;
    processing.value = true;
    try {
        const { data } = await api.post(`${basePath()}/accounts`, { user_name: userName });
        accountOpen.value = false;
        secret.value = {
            title: '账号已创建', name: props.enterprise.name, label: '用户名与口令（仅显示一次）',
            rows: [{ label: '用户名', value: data.user_name }, { label: '口令', value: data.password }],
        };
        changed();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '新建账号失败'));
    } finally {
        processing.value = false;
    }
}

async function createCard() {
    if (cardProcessing.value) return;
    cardProcessing.value = true;
    try {
        const { data } = await api.post(`${basePath()}/cards`);
        secret.value = {
            title: '共用卡号已生成', name: props.enterprise.name, label: '卡号（仅显示一次）',
            rows: [{ label: '卡号', value: data.card_code }],
        };
        changed();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '新建卡号失败'));
    } finally {
        cardProcessing.value = false;
    }
}

async function confirmReset() {
    const target = resetTarget.value;
    if (!target || processing.value) return;
    processing.value = true;
    try {
        const { data } = await api.post(`${basePath()}/credentials/${encodeURIComponent(target.end_user_id)}/reset-password`);
        resetTarget.value = null;
        secret.value = {
            title: '口令已重置', name: sharedCredentialName(target), label: '新口令（仅显示一次）',
            rows: [{ label: '新口令', value: data.password }],
        };
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '重置口令失败'));
    } finally {
        processing.value = false;
    }
}

function openErase(credential: SharedCredential) {
    eraseConfirm.value = '';
    eraseRefused.value = false;
    eraseTarget.value = credential;
}

async function confirmErase() {
    const target = eraseTarget.value;
    if (!target || processing.value || eraseConfirm.value.trim() !== sharedCredentialConfirm(target)) return;
    processing.value = true;
    eraseRefused.value = false;
    try {
        await api.delete(`${basePath()}/credentials/${encodeURIComponent(target.end_user_id)}`, { data: { confirm: sharedCredentialConfirm(target) } });
        eraseTarget.value = null;
        toast.success('已注销');
        changed();
    } catch (err: unknown) {
        if (getErrorStatus(err) === 409) {
            eraseRefused.value = true;
        } else {
            toast.error(getErrorMessage(err, '注销失败，请稍后再试'));
        }
    } finally {
        processing.value = false;
    }
}

// The export goes to a JSON file; the server records it in the operation log.
async function confirmExport() {
    const target = exportTarget.value;
    if (!target || processing.value) return;
    processing.value = true;
    try {
        const { data } = await api.get(`${basePath()}/credentials/${encodeURIComponent(target.end_user_id)}/export`);
        const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
        const url = URL.createObjectURL(blob);
        const link = document.createElement('a');
        link.href = url;
        link.download = `hexlm-shared-${target.end_user_id}.json`;
        document.body.appendChild(link);
        link.click();
        link.remove();
        URL.revokeObjectURL(url);
        exportTarget.value = null;
        toast.success('已导出');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '导出失败'));
    } finally {
        processing.value = false;
    }
}

function onDogsEnrolled() {
    changed();
}
</script>

<template>
    <div data-testid="enterprise-credentials" class="space-y-3">
        <Card class="overflow-hidden shadow-none border-border/60 bg-muted/15">
            <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border/50 px-4 py-2">
                <div class="flex items-center gap-2 text-xs">
                    <span class="font-semibold text-muted-foreground">共用凭据</span>
                </div>
                <div v-if="portal.manageCredentials" data-testid="enterprise-credentials-actions" class="flex flex-wrap items-center gap-1.5">
                    <Button data-testid="enterprise-credential-new-account" variant="outline" size="sm" class="app-control-panel h-8 px-2.5 text-xs" @click="openAccount">
                        <UserPlus class="hidden w-3.5 h-3.5 mr-1.5 sm:inline" /> 新建账号
                    </Button>
                    <Button data-testid="enterprise-credential-new-card" variant="outline" size="sm" class="app-control-panel h-8 px-2.5 text-xs" :disabled="cardProcessing" @click="createCard">
                        <Loader2 v-if="cardProcessing" class="w-3.5 h-3.5 mr-1.5 animate-spin" />
                        <CreditCard v-else class="hidden w-3.5 h-3.5 mr-1.5 sm:inline" /> 新建卡号
                    </Button>
                    <Button data-testid="enterprise-credential-new-dog" variant="outline" size="sm" class="app-control-panel h-8 px-2.5 text-xs" @click="dogOpen = true">
                        <Usb class="hidden w-3.5 h-3.5 mr-1.5 sm:inline" /> 登记硬锁
                    </Button>
                </div>
            </div>

            <CardContent class="p-0">
                <div v-if="loadError" class="p-3">
                    <ListErrorState title="共用凭据暂时不可用" :message="loadError" @retry="load" />
                </div>
                <div v-else-if="!items" class="p-3">
                    <ListLoadingState v-if="showInitialLoading" />
                </div>
                <ListEmptyState v-else-if="items.length === 0" data-testid="enterprise-credentials-empty" :icon="KeySquare" message="还没有共用凭据" compact />
                <template v-else>
                    <ListColumnHeader data-test-id="enterprise-credentials-header" :columns="ENTERPRISE_CREDENTIAL_COLUMNS" :headings="ENTERPRISE_CREDENTIAL_HEADINGS" />
                    <div class="divide-y divide-border/50">
                        <div v-for="credential in items" :key="credential.end_user_id" data-testid="enterprise-credential" :class="['flex items-center justify-between gap-2 px-4 py-2.5 text-sm lg:grid lg:gap-0 lg:px-0 lg:py-0', ENTERPRISE_CREDENTIAL_COLUMNS]">
                            <div data-testid="enterprise-credential-identity-cell" class="flex min-w-0 flex-1 items-center gap-2 lg:px-4 lg:py-2.5">
                                <component :is="MODE_ICONS[credential.mode]" class="h-4 w-4 shrink-0 text-primary" />
                                <div class="min-w-0 flex-1">
                                    <!-- Below lg the mode stays beside the name. -->
                                    <div class="flex min-w-0 items-center gap-2">
                                        <p data-testid="enterprise-credential-name" :class="['truncate font-medium text-foreground', credential.mode === 'hardkey' && 'font-mono text-xs']">{{ sharedCredentialName(credential) }}</p>
                                        <Badge data-testid="enterprise-credential-mode" variant="outline" class="h-5 shrink-0 border-border/70 text-xs font-normal text-muted-foreground lg:hidden">{{ SHARED_CREDENTIAL_MODE_LABELS[credential.mode] }}</Badge>
                                    </div>
                                    <p data-testid="enterprise-credential-meta" class="mt-0.5 truncate text-xs tabular-nums text-muted-foreground">{{ meta(credential) }}</p>
                                </div>
                            </div>
                            <div data-testid="enterprise-credential-mode-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:px-3">
                                <Badge data-testid="enterprise-credential-mode" variant="outline" class="h-5 border-border/70 text-xs font-normal text-muted-foreground">{{ SHARED_CREDENTIAL_MODE_LABELS[credential.mode] }}</Badge>
                            </div>
                            <div data-testid="enterprise-credential-actions-cell" class="flex shrink-0 items-center gap-1 lg:justify-end lg:px-4">
                                <TooltipButton
                                    data-testid="enterprise-credential-export"
                                    label="导出数据"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 text-muted-foreground hover:text-foreground"
                                    @click="exportTarget = credential"
                                >
                                    <Download class="w-4 h-4" />
                                </TooltipButton>
                                <TooltipButton
                                    v-if="credential.mode === 'account'"
                                    data-testid="enterprise-credential-reset"
                                    label="重置口令"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 text-muted-foreground hover:text-foreground"
                                    @click="resetTarget = credential"
                                >
                                    <KeyRound class="w-4 h-4" />
                                </TooltipButton>
                                <TooltipButton
                                    v-if="portal.manageCredentials"
                                    data-testid="enterprise-credential-erase"
                                    label="注销"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 text-muted-foreground hover:text-destructive"
                                    @click="openErase(credential)"
                                >
                                    <Trash2 class="w-4 h-4" />
                                </TooltipButton>
                            </div>
                        </div>
                    </div>
                </template>
            </CardContent>
        </Card>
    </div>

    <Dialog v-if="accountOpen" :open="true" @update:open="value => { if (!processing) accountOpen = value; }">
        <DialogContent data-testid="enterprise-account-dialog" :show-close="false" class="max-w-[520px] sm:gap-2 sm:p-6" @open-auto-focus="focusAccountName">
            <DialogHeaderRow test-id="enterprise-account" :icon="UserPlus" title="新建账号" description="口令由系统生成，只显示一次" />
            <div data-testid="enterprise-account-body" class="sm:border-y sm:border-border/60 sm:py-2">
                <div class="space-y-1.5">
                    <Label for="enterprise-account-name" class="block text-xs font-bold opacity-70">用户名</Label>
                    <Input
                        id="enterprise-account-name"
                        v-model="accountName"
                        data-testid="enterprise-account-name"
                        autocomplete="off"
                        maxlength="64"
                        :class="['app-control-panel h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]"
                        @keydown.enter="submitAccount"
                    />
                    <p class="text-[10px] text-muted-foreground">
                        <span class="sm:hidden">员工共用这个账号登录</span>
                        <span class="hidden sm:inline">员工共用这个账号登录；不能自助改口令，丢了到这里重置</span>
                    </p>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="processing" @click="accountOpen = false">取消</Button>
                <Button data-testid="enterprise-account-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="processing" @click="submitAccount">
                    <Loader2 v-if="processing" class="w-4 h-4 mr-2 animate-spin" />
                    创建
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <EndUserDogEnrollDialog
        :open="dogOpen"
        :app-id="appId"
        :endpoint="`${basePath()}/dogs`"
        description="每把硬锁是这家企业的一套共用凭据"
        @update:open="dogOpen = $event"
        @enrolled="onDogsEnrolled"
    />

    <ActionConfirmDialog
        v-if="resetTarget"
        :open="true"
        title="重置口令"
        :description="sharedCredentialName(resetTarget)"
        notice="重置后旧口令立即失效，已登着的机器不受影响；新口令只显示一次。"
        notice-short="旧口令失效，已登的机器不受影响"
        confirm-text="重置"
        :icon="KeyRound"
        icon-class="text-primary"
        :is-processing="processing"
        data-test-id="enterprise-credential-reset"
        @update:open="value => { if (!value && !processing) resetTarget = null; }"
        @confirm="confirmReset"
    />

    <ActionConfirmDialog
        v-if="eraseTarget"
        :open="true"
        title="注销共用凭据"
        :description="sharedCredentialName(eraseTarget)"
        :notice="`注销后这套凭据再也登录不了：它登记的 ${eraseTarget.registered} 台机器连同名单资格一起收回，在线的当场断开；席位记录保留。`"
        notice-short="凭据作废，机器与名单资格一起收回"
        confirm-text="注销"
        confirm-variant="destructive"
        :icon="Trash2"
        icon-class="text-destructive"
        :is-processing="processing"
        :confirm-disabled="eraseConfirm.trim() !== sharedCredentialConfirm(eraseTarget)"
        data-test-id="enterprise-credential-erase"
        @update:open="value => { if (!value && !processing) eraseTarget = null; }"
        @confirm="confirmErase"
    >
        <template #body>
            <div class="space-y-1.5">
                <Label for="enterprise-credential-erase-confirm" class="block text-xs font-bold opacity-70">输入 {{ sharedCredentialConfirm(eraseTarget) }} 确认注销</Label>
                <Input
                    id="enterprise-credential-erase-confirm"
                    v-model="eraseConfirm"
                    data-testid="enterprise-credential-erase-confirm"
                    autocomplete="off"
                    :class="['app-control-panel h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]"
                />
                <p v-if="eraseRefused" data-testid="enterprise-credential-erase-refused" class="rounded-md bg-destructive/10 px-3 py-2 text-xs text-destructive">
                    <span class="sm:hidden">有未到期的处置，暂不能注销。</span>
                    <span class="hidden sm:inline">这套凭据还有未到期的处置，先解除或等到期后再注销。</span>
                </p>
            </div>
        </template>
    </ActionConfirmDialog>

    <ActionConfirmDialog
        v-if="exportTarget"
        :open="true"
        title="导出数据"
        :description="sharedCredentialName(exportTarget)"
        notice="导出的文件含这套凭据登记过的机器、席位分配与席位记录，请妥善保管。"
        notice-short="含登记过的机器与席位记录"
        confirm-text="导出"
        :icon="Download"
        icon-class="text-primary"
        :is-processing="processing"
        data-test-id="enterprise-credential-export"
        @update:open="value => { if (!value && !processing) exportTarget = null; }"
        @confirm="confirmExport"
    />

    <EnterpriseSecretResult :result="secret" @close="secret = null" />
</template>
