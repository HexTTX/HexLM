<script setup lang="ts">
// EnterpriseMembersTab: the people of a per-user organization, from its identity source or accounts
// the owner opened. A member can be stopped and resumed; accounts are opened, reset and erased here.
import { onMounted, ref, watch } from 'vue';
import { Building, KeyRound, Loader2, Trash2, UserCheck, UserPlus, UserRound, Users, UserX } from 'lucide-vue-next';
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
import { MEMBER_SOURCE_LABELS, memberConfirm, memberName, type Enterprise, type EnterpriseMember } from '@/types/enterprise';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import EnterpriseSecretResult, { type EnterpriseSecret } from './EnterpriseSecretResult.vue';
import { OWNER_ENTERPRISE_PORTAL, type EnterprisePortal } from './enterprisePortal';
import { ENTERPRISE_MEMBER_COLUMNS, ENTERPRISE_MEMBER_HEADINGS } from './enterpriseListGrids';

const props = withDefaults(defineProps<{
    enterprise: Enterprise;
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
const items = ref<EnterpriseMember[] | null>(null);
const showInitialLoading = ref(false);
const loadError = ref('');
let loadingTimer: SafeTimeoutHandle | null = null;
let stale = false;
const accountOpen = ref(false);
const accountName = ref('');
const stopTarget = ref<EnterpriseMember | null>(null);
const resetTarget = ref<EnterpriseMember | null>(null);
const eraseTarget = ref<EnterpriseMember | null>(null);
const eraseConfirm = ref('');
// Set when the server refuses to erase because an enforcement is still running; shown in the dialog.
const eraseRefused = ref(false);
const processing = ref(false);
// The member being resumed, whose button spins meanwhile.
const resuming = ref('');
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
        const response = await api.get(`${basePath()}/members`);
        if (orgId !== props.enterprise.organization_id) return;
        const loaded = response.data.items || [];
        items.value = loaded;
        emit('count-change', loaded.length);
    } catch (err: unknown) {
        if (orgId !== props.enterprise.organization_id) return;
        loadError.value = getErrorMessage(err, '成员名单暂时不可用，请稍后重试');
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

function shortDay(value: string): string {
    const day = formatDateTime(value, 'date');
    return day.startsWith(`${new Date().getFullYear()}-`) ? day.slice(5) : day;
}

function seen(member: EnterpriseMember): string {
    return member.last_seen_at ? `最近 ${formatDateTime(member.last_seen_at, 'relative')}` : '从未登录';
}

function meta(member: EnterpriseMember): string {
    return `加入于 ${shortDay(member.joined_at)} · 在线 ${member.online} 台 · ${seen(member)}`;
}

// Phones leave out when the member joined, so the line stays whole beside the row's buttons.
function metaShort(member: EnterpriseMember): string {
    return `在线 ${member.online} 台 · ${seen(member)}`;
}

function openAccount() {
    accountName.value = '';
    accountOpen.value = true;
}

function focusAccountName(event: Event) {
    event.preventDefault();
    document.getElementById('enterprise-member-account-name')?.focus();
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

async function confirmStop() {
    const target = stopTarget.value;
    if (!target || processing.value) return;
    processing.value = true;
    try {
        await api.post(`${basePath()}/members/${encodeURIComponent(target.end_user_id)}/stop`);
        stopTarget.value = null;
        toast.success('已停用');
        changed();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '停用失败'));
    } finally {
        processing.value = false;
    }
}

async function resume(member: EnterpriseMember) {
    if (resuming.value) return;
    resuming.value = member.end_user_id;
    try {
        await api.post(`${basePath()}/members/${encodeURIComponent(member.end_user_id)}/resume`);
        toast.success('已恢复');
        changed();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '恢复失败'));
    } finally {
        resuming.value = '';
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
            title: '口令已重置', name: memberName(target), label: '新口令（仅显示一次）',
            rows: [{ label: '新口令', value: data.password }],
        };
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '重置口令失败'));
    } finally {
        processing.value = false;
    }
}

function openErase(member: EnterpriseMember) {
    eraseConfirm.value = '';
    eraseRefused.value = false;
    eraseTarget.value = member;
}

async function confirmErase() {
    const target = eraseTarget.value;
    if (!target || processing.value || eraseConfirm.value.trim() !== memberConfirm(target)) return;
    processing.value = true;
    eraseRefused.value = false;
    try {
        await api.delete(`${basePath()}/credentials/${encodeURIComponent(target.end_user_id)}`, { data: { confirm: memberConfirm(target) } });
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
</script>

<template>
    <div data-testid="enterprise-members" class="space-y-3">
        <Card class="overflow-hidden shadow-none border-border/60 bg-muted/15">
            <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border/50 px-4 py-2">
                <div class="flex items-center gap-2 text-xs">
                    <span class="font-semibold text-muted-foreground">成员名单</span>
                </div>
                <div v-if="portal.manageCredentials" data-testid="enterprise-members-actions" class="flex flex-wrap items-center gap-1.5">
                    <Button data-testid="enterprise-member-new-account" variant="outline" size="sm" class="app-control-panel h-8 px-2.5 text-xs" @click="openAccount">
                        <UserPlus class="hidden w-3.5 h-3.5 mr-1.5 sm:inline" /> 新建账号
                    </Button>
                </div>
            </div>

            <CardContent class="p-0">
                <div v-if="loadError" class="p-3">
                    <ListErrorState title="成员名单暂时不可用" :message="loadError" @retry="load" />
                </div>
                <div v-else-if="!items" class="p-3">
                    <ListLoadingState v-if="showInitialLoading" />
                </div>
                <ListEmptyState v-else-if="items.length === 0" data-testid="enterprise-members-empty" :icon="Users" message="还没有成员" compact>
                    <p class="text-xs text-muted-foreground">
                        <span class="sm:hidden">员工用企业 IdP 登录一次就会出现</span>
                        <span class="hidden sm:inline">员工用企业 IdP 登录一次就会出现在这里，也可以新建账号</span>
                    </p>
                </ListEmptyState>
                <template v-else>
                    <ListColumnHeader data-test-id="enterprise-members-header" :columns="ENTERPRISE_MEMBER_COLUMNS" :headings="ENTERPRISE_MEMBER_HEADINGS" />
                    <div class="divide-y divide-border/50">
                        <div v-for="member in items" :key="member.end_user_id" data-testid="enterprise-member" :class="['flex items-center justify-between gap-2 px-4 py-2.5 text-sm lg:grid lg:gap-0 lg:px-0 lg:py-0', ENTERPRISE_MEMBER_COLUMNS]">
                            <div data-testid="enterprise-member-identity-cell" class="flex min-w-0 flex-1 items-center gap-2 lg:px-4 lg:py-2.5">
                                <component :is="member.source === 'idp' ? Building : UserRound" class="h-4 w-4 shrink-0 text-primary" />
                                <div class="min-w-0 flex-1">
                                    <!-- Below lg the badges stay beside the name; the icon tells the source apart on phones. -->
                                    <div class="flex min-w-0 items-center gap-2">
                                        <p data-testid="enterprise-member-name" class="truncate font-medium text-foreground">{{ memberName(member) }}</p>
                                        <Badge data-testid="enterprise-member-source" variant="outline" class="hidden h-5 shrink-0 whitespace-nowrap border-border/70 text-xs font-normal text-muted-foreground sm:inline-flex lg:hidden">{{ MEMBER_SOURCE_LABELS[member.source] }}</Badge>
                                        <Badge
                                            data-testid="enterprise-member-status"
                                            :class="['h-5 shrink-0 whitespace-nowrap border-transparent text-xs shadow-none lg:hidden', member.status === 'active' ? 'bg-success/10 text-success' : 'bg-muted text-muted-foreground']"
                                        >
                                            {{ member.status === 'active' ? '在用' : '停用' }}
                                        </Badge>
                                    </div>
                                    <p data-testid="enterprise-member-meta" class="mt-0.5 truncate text-xs tabular-nums text-muted-foreground">
                                        <span class="sm:hidden">{{ metaShort(member) }}</span>
                                        <span class="hidden sm:inline">{{ meta(member) }}</span>
                                    </p>
                                </div>
                            </div>
                            <div data-testid="enterprise-member-source-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:px-3">
                                <Badge data-testid="enterprise-member-source" variant="outline" class="h-5 whitespace-nowrap border-border/70 text-xs font-normal text-muted-foreground">{{ MEMBER_SOURCE_LABELS[member.source] }}</Badge>
                            </div>
                            <div data-testid="enterprise-member-status-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:px-3">
                                <Badge
                                    data-testid="enterprise-member-status"
                                    :class="['h-5 whitespace-nowrap border-transparent text-xs shadow-none', member.status === 'active' ? 'bg-success/10 text-success' : 'bg-muted text-muted-foreground']"
                                >
                                    {{ member.status === 'active' ? '在用' : '停用' }}
                                </Badge>
                            </div>
                            <div data-testid="enterprise-member-actions-cell" class="flex shrink-0 items-center gap-1 lg:justify-end lg:px-4">
                                <TooltipButton
                                    v-if="member.source === 'account'"
                                    data-testid="enterprise-member-reset"
                                    label="重置口令"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 text-muted-foreground hover:text-foreground"
                                    @click="resetTarget = member"
                                >
                                    <KeyRound class="w-4 h-4" />
                                </TooltipButton>
                                <TooltipButton
                                    v-if="member.status === 'active'"
                                    data-testid="enterprise-member-stop"
                                    label="停用"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 text-muted-foreground hover:text-foreground"
                                    @click="stopTarget = member"
                                >
                                    <UserX class="w-4 h-4" />
                                </TooltipButton>
                                <TooltipButton
                                    v-else
                                    data-testid="enterprise-member-resume"
                                    label="恢复"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 text-muted-foreground hover:text-foreground"
                                    :disabled="resuming === member.end_user_id"
                                    @click="resume(member)"
                                >
                                    <Loader2 v-if="resuming === member.end_user_id" class="w-4 h-4 animate-spin" />
                                    <UserCheck v-else class="w-4 h-4" />
                                </TooltipButton>
                                <TooltipButton
                                    v-if="portal.manageCredentials"
                                    data-testid="enterprise-member-erase"
                                    label="注销"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 text-muted-foreground hover:text-destructive"
                                    @click="openErase(member)"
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
        <DialogContent data-testid="enterprise-member-account-dialog" :show-close="false" class="max-w-[520px] sm:gap-2 sm:p-6" @open-auto-focus="focusAccountName">
            <DialogHeaderRow test-id="enterprise-member-account" :icon="UserPlus" title="新建账号" description="口令由系统生成，只显示一次" />
            <div data-testid="enterprise-member-account-body" class="sm:border-y sm:border-border/60 sm:py-2">
                <div class="space-y-1.5">
                    <Label for="enterprise-member-account-name" class="block text-xs font-bold opacity-70">用户名</Label>
                    <Input
                        id="enterprise-member-account-name"
                        v-model="accountName"
                        data-testid="enterprise-member-account-name"
                        autocomplete="off"
                        maxlength="64"
                        :class="['app-control-panel h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]"
                        @keydown.enter="submitAccount"
                    />
                    <p class="text-[10px] text-muted-foreground">
                        <span class="sm:hidden">本人登录后可以改口令</span>
                        <span class="hidden sm:inline">给没有企业 IdP 的员工开一个，本人登录后可以改口令</span>
                    </p>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="processing" @click="accountOpen = false">取消</Button>
                <Button data-testid="enterprise-member-account-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="processing" @click="submitAccount">
                    <Loader2 v-if="processing" class="w-4 h-4 mr-2 animate-spin" />
                    创建
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <ActionConfirmDialog
        v-if="stopTarget"
        :open="true"
        title="停用成员"
        :description="memberName(stopTarget)"
        notice="停用后这个人在线的机器当场断开，再登录会被拒；随时可以恢复。"
        notice-short="在线的当场断开，随时可以恢复"
        confirm-text="停用"
        confirm-variant="destructive"
        :icon="UserX"
        icon-class="text-destructive"
        :is-processing="processing"
        data-test-id="enterprise-member-stop"
        @update:open="value => { if (!value && !processing) stopTarget = null; }"
        @confirm="confirmStop"
    />

    <ActionConfirmDialog
        v-if="resetTarget"
        :open="true"
        title="重置口令"
        :description="memberName(resetTarget)"
        notice="重置后旧口令立即失效，已登着的机器不受影响；新口令只显示一次。"
        notice-short="旧口令失效，已登的机器不受影响"
        confirm-text="重置"
        :icon="KeyRound"
        icon-class="text-primary"
        :is-processing="processing"
        data-test-id="enterprise-member-reset"
        @update:open="value => { if (!value && !processing) resetTarget = null; }"
        @confirm="confirmReset"
    />

    <ActionConfirmDialog
        v-if="eraseTarget"
        :open="true"
        title="注销成员"
        :description="memberName(eraseTarget)"
        notice="注销后这个身份再也登录不了：它登记的机器一起收回，在线的当场断开；席位记录保留。"
        notice-short="身份作废，登记的机器一起收回"
        confirm-text="注销"
        confirm-variant="destructive"
        :icon="Trash2"
        icon-class="text-destructive"
        :is-processing="processing"
        :confirm-disabled="eraseConfirm.trim() !== memberConfirm(eraseTarget)"
        data-test-id="enterprise-member-erase"
        @update:open="value => { if (!value && !processing) eraseTarget = null; }"
        @confirm="confirmErase"
    >
        <template #body>
            <div class="space-y-1.5">
                <Label for="enterprise-member-erase-confirm" class="block text-xs font-bold opacity-70">输入 {{ memberConfirm(eraseTarget) }} 确认注销</Label>
                <Input
                    id="enterprise-member-erase-confirm"
                    v-model="eraseConfirm"
                    data-testid="enterprise-member-erase-confirm"
                    autocomplete="off"
                    :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]"
                />
                <p v-if="eraseRefused" data-testid="enterprise-member-erase-refused" class="rounded-md bg-destructive/10 px-3 py-2 text-xs text-destructive">
                    <span class="sm:hidden">有未到期的处置，暂不能注销。</span>
                    <span class="hidden sm:inline">这个成员还有未到期的处置，先解除或等到期后再注销。</span>
                </p>
            </div>
        </template>
    </ActionConfirmDialog>

    <EnterpriseSecretResult :result="secret" @close="secret = null" />
</template>
