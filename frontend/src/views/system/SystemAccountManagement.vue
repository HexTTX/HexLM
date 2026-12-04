/******************************************************************************
 *  File: frontend/src/views/system/SystemAccountManagement.vue
 *  Description: Vue component SystemAccountManagement for SystemAccountManagement, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-06
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import {
    Activity,
    Ban,
    ChevronDown,
    Copy,
    Eye,
    KeyRound,
    Loader2,
    LockKeyhole,
    MonitorUp,
    Plus,
    Save,
    Trash2,
    UserCog,
    X,
} from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import { Separator } from '@/components/ui/separator';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import ConfirmDeleteDialog from '@/components/ConfirmDeleteDialog.vue';
import IPLocationText from '@/components/IPLocationText.vue';
import api from '@/lib/axios';
import { cn } from '@/lib/utils';
import { useUserStore } from '@/stores/user';
import { useListViewport } from '@/composables/useListViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { accountPasswordMaxLength, accountPasswordPolicyHint, accountPasswordPolicyHintShort, validateAccountPassword } from '@/utils/passwordPolicy';
import { useToast } from '@/composables/useToast';

type AccountRole = 'super_admin' | 'admin' | 'auditor' | 'readonly_ops';
type AccountStatus = 'enabled' | 'disabled' | 'locked' | 'pending';
type EmailState = 'verified' | 'pending' | 'missing';
type DetailTab = 'profile' | 'security' | 'sessions';

interface AdminAccount {
    id: string;
    username: string;
    displayName: string;
    email: string;
    role: AccountRole;
    status: AccountStatus;
    emailState: EmailState;
    activeSessions: number;
    createdAt: string;
    lastLoginAt: string;
    lastChangedAt: string;
    twoFactorEnabled: boolean;
    passwordState: string;
    failedLoginCount: number;
    lockedReason: string;
    lastSuccessLogin: string;
    lastFailedLogin: string;
    note: string;
}

interface AccountSession {
    id: string;
    appId: string;
    deviceId: string;
    deviceInfo: string;
    ip: string;
    location: string;
    carrier: string;
    userAgent: string;
    status: string;
    lastHeartbeatAt: string;
}

interface SystemAccountResponse {
    id?: string;
    username?: string;
    display_name?: string;
    email?: string;
    role?: string;
    status?: string;
    email_state?: string;
    active_sessions?: number;
    created_at?: string;
    last_login_at?: string | null;
    last_changed_at?: string;
    two_factor_enabled?: boolean;
    password_state?: string;
    failed_login_count?: number;
    locked_reason?: string;
    last_success_login?: string;
    last_failed_login?: string;
    note?: string;
    force_password_change?: boolean;
}

interface SystemAccountListResponse {
    total: number;
    items: SystemAccountResponse[];
}

interface SystemAccountSessionResponse {
    id?: string;
    app_id?: string;
    device_id?: string;
    device_info?: string;
    ip?: string;
    location?: string;
    carrier?: string;
    user_agent?: string;
    status?: string;
    last_heartbeat_at?: string;
}

interface SystemAccountSessionListResponse {
    total: number;
    items: SystemAccountSessionResponse[];
}

type MCPTokenPermissionLevel = 'read_only' | 'operations';

interface MCPTokenResponse {
    id?: string;
    owner_user_id?: string;
    name?: string;
    prefix?: string;
    permission_level?: string;
    expires_at?: string;
    revoked_at?: string | null;
    last_used_at?: string | null;
    created_at?: string;
}

interface MCPToken {
    id: string;
    ownerUserId: string;
    name: string;
    prefix: string;
    permissionLevel: MCPTokenPermissionLevel;
    expiresAt: string;
    revokedAt: string | null;
    lastUsedAt: string | null;
    createdAt: string;
}

interface MCPTokenListResponse {
    total: number;
    items: MCPTokenResponse[];
}

interface MCPTokenIssueResponse {
    token?: string;
    metadata?: MCPTokenResponse;
}

interface RoleMeta {
    label: string;
    description: string;
}

interface StateMeta {
    label: string;
    class: string;
}

const searchKeyword = ref('');
const statusFilter = ref<AccountStatus | 'all'>('all');
const roleFilter = ref<AccountRole | 'all'>('all');
const selectedAccount = ref<AdminAccount | null>(null);
const userStore = useUserStore();
const toast = useToast();
const { isDesktopListViewport } = useListViewport('(min-width: 768px)');
const accountCreateScrollbarAlignment = useScrollbarContentAlignment();
const accountDetailScrollbarAlignment = useScrollbarContentAlignment();
const drawerMode = ref<'create' | 'detail' | null>(null);
const activeDetailTab = ref<DetailTab>('profile');
const forcePasswordChange = ref(true);
const accountsLoading = ref(false);
const accountsError = ref('');
const actionError = ref('');
const actionMessage = ref('');
const savingAccount = ref(false);
const accountSessions = ref<AccountSession[]>([]);
const sessionsLoading = ref(false);
const sessionsError = ref('');
const selectedAccountIsInstallSuperAdmin = computed(() => selectedAccount.value?.role === 'super_admin');
const currentUserIsSuperAdmin = computed(() => {
    const currentUser = userStore.user;
    return currentUser?.role === 'super_admin'
        || (currentUser?.role === 'admin' && currentUser.username === 'admin');
});
const deleteAccountDisabled = computed(() => selectedAccountIsInstallSuperAdmin.value);
const deleteAccountTooltip = computed(() =>
    deleteAccountDisabled.value ? '安装时创建的超级管理账户不允许删除' : '删除账户'
);
const sessionDetailOpen = ref(false);
const selectedSession = ref<AccountSession | null>(null);
const resetPasswordDialogOpen = ref(false);
const resetPasswordValue = ref('');
const resetPasswordConfirm = ref('');
const resetPasswordError = ref('');
const resettingPassword = ref(false);
const mcpTokens = ref<MCPToken[]>([]);
const mcpTokensLoading = ref(false);
const mcpTokensError = ref('');
const mcpTokenCreateDialogOpen = ref(false);
const mcpTokenDetailDialogOpen = ref(false);
const mcpTokenRevealDialogOpen = ref(false);
const mcpTokenRevokeDialogOpen = ref(false);
const selectedMCPToken = ref<MCPToken | null>(null);
const mcpTokenToRevoke = ref<MCPToken | null>(null);
const issuedMCPTokenPlaintext = ref('');
const mcpTokenCreateError = ref('');
const issuingMCPToken = ref(false);
const revokingMCPToken = ref(false);

const getMCPTokenDefaultExpiryDate = () => {
    const date = new Date();
    date.setDate(date.getDate() + 90);
    return date.toISOString().slice(0, 10);
};

const mcpTokenForm = ref({
    name: '',
    permissionLevel: 'read_only' as MCPTokenPermissionLevel,
    expiresAt: getMCPTokenDefaultExpiryDate(),
});

const createForm = ref({
    username: '',
    password: '',
    email: '',
    role: 'admin' as AccountRole,
    status: 'enabled' as AccountStatus,
    note: '',
});

const editForm = ref({
    email: '',
    role: 'admin' as AccountRole,
    status: 'enabled' as AccountStatus,
    note: '',
});

const roleMeta: Record<AccountRole, RoleMeta> = {
    super_admin: {
        label: '超级管理',
        description: '拥有系统设置、账户、支付、数据和安全配置的完整控制权。',
    },
    admin: {
        label: '普通管理',
        description: '负责日常运营管理，可管理大多数业务配置但不能修改超级管理。',
    },
    auditor: {
        label: '系统审计',
        description: '查看日志、配置和关键记录，不允许修改敏感设置。',
    },
    readonly_ops: {
        label: '只读运维',
        description: '查看系统状态、日志和运行信息，不允许执行写入操作。',
    },
};

const statusMeta: Record<AccountStatus, StateMeta> = {
    enabled: { label: '启用', class: 'bg-emerald-500/10 text-emerald-600 border-emerald-500/20' },
    disabled: { label: '禁用', class: 'bg-muted text-muted-foreground border-border' },
    locked: { label: '锁定', class: 'bg-amber-500/10 text-amber-700 border-amber-500/20' },
    pending: { label: '待初始化', class: 'bg-sky-500/10 text-sky-700 border-sky-500/20' },
};

const accounts = ref<AdminAccount[]>([]);
const mobileExpandedAccountId = ref<string | null>(null);

const detailTabs: Array<{ key: DetailTab; label: string; icon: typeof UserCog }> = [
    { key: 'profile', label: '信息', icon: UserCog },
    { key: 'security', label: '安全', icon: LockKeyhole },
    { key: 'sessions', label: '会话', icon: MonitorUp },
];

const filteredAccounts = computed(() => {
    const keyword = searchKeyword.value.trim().toLowerCase();
    return accounts.value.filter((account) => {
        const matchesKeyword = keyword.length === 0
            || account.username.toLowerCase().includes(keyword)
            || account.email.toLowerCase().includes(keyword);
        const matchesStatus = statusFilter.value === 'all' || account.status === statusFilter.value;
        const matchesRole = roleFilter.value === 'all' || account.role === roleFilter.value;
        return matchesKeyword && matchesStatus && matchesRole;
    });
});

const toggleMobileAccountDetails = (accountId: string) => {
    mobileExpandedAccountId.value = mobileExpandedAccountId.value === accountId ? null : accountId;
};

const normalizeRole = (role: string | undefined, username: string): AccountRole => {
    if (role === 'super_admin' || role === 'auditor' || role === 'readonly_ops') return role;
    if (role === 'admin' && username === 'admin') return 'super_admin';
    return 'admin';
};

const normalizeStatus = (status: string | undefined): AccountStatus => {
    if (status === 'disabled' || status === 'locked' || status === 'pending') return status;
    return 'enabled';
};

const normalizeEmailState = (state: string | undefined, email: string): EmailState => {
    if (state === 'pending') return 'pending';
    if (state === 'missing' || email.trim() === '') return 'missing';
    return 'verified';
};

const formatDateTime = (value: string | null | undefined, fallback = '从未登录') => {
    if (!value) return fallback;
    if (!value.includes('T')) return value;

    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;

    const pad = (num: number) => String(num).padStart(2, '0');
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
};

const normalizeAccount = (account: SystemAccountResponse): AdminAccount => {
    const username = account.username ?? '';
    const email = account.email ?? '';
    const createdAt = formatDateTime(account.created_at, '');
    return {
        id: account.id ?? username,
        username,
        displayName: account.display_name ?? username,
        email,
        role: normalizeRole(account.role, username),
        status: normalizeStatus(account.status),
        emailState: normalizeEmailState(account.email_state, email),
        activeSessions: account.active_sessions ?? 0,
        createdAt,
        lastLoginAt: formatDateTime(account.last_login_at),
        lastChangedAt: formatDateTime(account.last_changed_at, createdAt),
        twoFactorEnabled: account.two_factor_enabled ?? false,
        passwordState: account.password_state ?? '正常',
        failedLoginCount: account.failed_login_count ?? 0,
        lockedReason: account.locked_reason ?? '无',
        lastSuccessLogin: account.last_success_login ?? '无',
        lastFailedLogin: account.last_failed_login ?? '无',
        note: account.note ?? '',
    };
};

const loadAccounts = async () => {
    accountsLoading.value = true;
    accountsError.value = '';
    try {
        const response = await api.get<SystemAccountListResponse>('system/accounts', {
            params: {
                keyword: searchKeyword.value.trim() || undefined,
                status: statusFilter.value === 'all' ? undefined : statusFilter.value,
                role: roleFilter.value === 'all' ? undefined : roleFilter.value,
            },
        });
        if (Array.isArray(response.data.items)) {
            accounts.value = response.data.items.map(normalizeAccount);
        }
    } catch (error) {
        accounts.value = [];
        accountsError.value = '账户列表加载失败';
        console.error(error);
    } finally {
        accountsLoading.value = false;
    }
};

const openCreateDrawer = () => {
    drawerMode.value = 'create';
    selectedAccount.value = null;
    activeDetailTab.value = 'profile';
    forcePasswordChange.value = true;
    actionError.value = '';
    actionMessage.value = '';
    createForm.value = {
        username: '',
        password: '',
        email: '',
        role: 'admin',
        status: 'enabled',
        note: '',
    };
};

const syncEditForm = (account: AdminAccount) => {
    editForm.value = {
        email: account.email,
        role: account.role,
        status: account.status,
        note: account.note,
    };
};

const openDetailDrawer = async (account: AdminAccount, tab: DetailTab = 'profile') => {
    selectedAccount.value = account;
    syncEditForm(account);
    drawerMode.value = 'detail';
    actionError.value = '';
    actionMessage.value = '';
    await loadAccountDetail(account.id);
    await setActiveDetailTab(tab);
};

const closeDrawer = () => {
    drawerMode.value = null;
    selectedAccount.value = null;
    accountSessions.value = [];
    mcpTokens.value = [];
    selectedMCPToken.value = null;
    mcpTokenToRevoke.value = null;
    mcpTokenCreateDialogOpen.value = false;
    mcpTokenDetailDialogOpen.value = false;
    mcpTokenRevokeDialogOpen.value = false;
    closeMCPTokenRevealDialog(false);
    actionError.value = '';
    actionMessage.value = '';
};

const loadAccountDetail = async (id: string) => {
    try {
        const response = await api.get<SystemAccountResponse>(`system/accounts/${id}`);
        const account = normalizeAccount(response.data);
        selectedAccount.value = account;
        syncEditForm(account);
    } catch (error) {
        actionError.value = '账户详情加载失败';
        console.error(error);
    }
};

const normalizeSession = (session: SystemAccountSessionResponse): AccountSession => ({
    id: session.id ?? '',
    appId: session.app_id ?? '',
    deviceId: session.device_id ?? '',
    deviceInfo: session.device_info ?? '',
    ip: session.ip ?? '',
    location: session.location ?? '',
    carrier: session.carrier ?? '',
    userAgent: session.user_agent ?? '',
    status: session.status ?? 'offline',
    lastHeartbeatAt: formatDateTime(session.last_heartbeat_at, '无'),
});

const loadAccountSessions = async () => {
    if (!selectedAccount.value) return;
    sessionsLoading.value = true;
    sessionsError.value = '';
    try {
        const response = await api.get<SystemAccountSessionListResponse>(`system/accounts/${selectedAccount.value.id}/sessions`);
        accountSessions.value = Array.isArray(response.data.items)
            ? response.data.items.map(normalizeSession)
            : [];
    } catch (error) {
        accountSessions.value = [];
        sessionsError.value = '账户会话加载失败';
        console.error(error);
    } finally {
        sessionsLoading.value = false;
    }
};

const normalizeMCPToken = (token: MCPTokenResponse): MCPToken => ({
    id: token.id ?? '',
    ownerUserId: token.owner_user_id ?? '',
    name: token.name ?? '未命名 Token',
    prefix: token.prefix ?? '',
    permissionLevel: token.permission_level === 'operations' ? 'operations' : 'read_only',
    expiresAt: token.expires_at ?? '',
    revokedAt: token.revoked_at ?? null,
    lastUsedAt: token.last_used_at ?? null,
    createdAt: token.created_at ?? '',
});

const isMCPTokenExpired = (token: MCPToken) => {
    if (!token.expiresAt) return false;
    const expiresAt = new Date(token.expiresAt);
    return !Number.isNaN(expiresAt.getTime()) && expiresAt.getTime() <= Date.now();
};

const isMCPTokenInactive = (token: MCPToken) => Boolean(token.revokedAt) || isMCPTokenExpired(token);

const formatMCPTokenPermission = (permissionLevel: MCPTokenPermissionLevel) =>
    permissionLevel === 'operations' ? '可操作' : '只读';

const formatMCPTokenExpiry = (token: MCPToken) => {
    if (token.revokedAt) return '已撤销';
    if (!token.expiresAt) return '到期时间未知';

    const expiresAt = new Date(token.expiresAt);
    if (Number.isNaN(expiresAt.getTime())) return '到期时间未知';

    const remainingMilliseconds = expiresAt.getTime() - Date.now();
    if (remainingMilliseconds <= 0) return '已过期';

    const remainingDays = Math.ceil(remainingMilliseconds / (24 * 60 * 60 * 1000));
    if (remainingDays <= 30) return `${remainingDays} 天后过期`;

    const pad = (value: number) => String(value).padStart(2, '0');
    return `${expiresAt.getFullYear()}-${pad(expiresAt.getMonth() + 1)}-${pad(expiresAt.getDate())} 到期`;
};

const mcpTokenStateClass = (token: MCPToken) =>
    isMCPTokenInactive(token) ? 'text-muted-foreground' : 'text-foreground';

const resetMCPTokenForm = () => {
    mcpTokenForm.value = {
        name: '',
        permissionLevel: 'read_only',
        expiresAt: getMCPTokenDefaultExpiryDate(),
    };
    mcpTokenCreateError.value = '';
};

const loadMCPTokenMetadata = async () => {
    if (!selectedAccount.value || !currentUserIsSuperAdmin.value) {
        mcpTokens.value = [];
        return;
    }

    mcpTokensLoading.value = true;
    mcpTokensError.value = '';
    try {
        const response = await api.get<MCPTokenListResponse>(`system/accounts/${selectedAccount.value.id}/mcp-tokens`);
        mcpTokens.value = Array.isArray(response.data.items)
            ? response.data.items.map(normalizeMCPToken)
            : [];
    } catch (error) {
        mcpTokens.value = [];
        mcpTokensError.value = 'MCP Token 列表加载失败';
        console.error(error);
    } finally {
        mcpTokensLoading.value = false;
    }
};

const openMCPTokenCreateDialog = () => {
    if (!selectedAccount.value || !currentUserIsSuperAdmin.value) return;
    resetMCPTokenForm();
    mcpTokenCreateDialogOpen.value = true;
};

const closeMCPTokenRevealDialog = (open: boolean) => {
    mcpTokenRevealDialogOpen.value = open;
    if (!open) {
        issuedMCPTokenPlaintext.value = '';
    }
};

const issueMCPToken = async () => {
    if (!selectedAccount.value || issuingMCPToken.value) return;

    const name = mcpTokenForm.value.name.trim();
    if (!name) {
        mcpTokenCreateError.value = '请输入 Token 名称';
        return;
    }

    const expiresAt = new Date(`${mcpTokenForm.value.expiresAt}T23:59:59`);
    if (Number.isNaN(expiresAt.getTime()) || expiresAt.getTime() <= Date.now()) {
        mcpTokenCreateError.value = '请选择晚于当前时间的到期日期';
        return;
    }

    issuingMCPToken.value = true;
    mcpTokenCreateError.value = '';
    try {
        const response = await api.post<MCPTokenIssueResponse>(`system/accounts/${selectedAccount.value.id}/mcp-tokens`, {
            name,
            permission_level: mcpTokenForm.value.permissionLevel,
            expires_at: expiresAt.toISOString(),
        });
        const plaintext = response.data.token ?? '';
        if (!plaintext) {
            mcpTokenCreateError.value = 'MCP Token 创建失败';
            return;
        }

        if (response.data.metadata) {
            const issued = normalizeMCPToken(response.data.metadata);
            mcpTokens.value = [issued, ...mcpTokens.value.filter((token) => token.id !== issued.id)];
            selectedMCPToken.value = issued;
        } else {
            await loadMCPTokenMetadata();
        }

        issuedMCPTokenPlaintext.value = plaintext;
        mcpTokenCreateDialogOpen.value = false;
        mcpTokenRevealDialogOpen.value = true;
        toast.success('MCP Token 已创建');
    } catch (error) {
        mcpTokenCreateError.value = 'MCP Token 创建失败';
        toast.error(mcpTokenCreateError.value);
        console.error(error);
    } finally {
        issuingMCPToken.value = false;
    }
};

const openMCPTokenDetail = (token: MCPToken) => {
    selectedMCPToken.value = token;
    mcpTokenDetailDialogOpen.value = true;
};

const copyIssuedMCPToken = async () => {
    if (!issuedMCPTokenPlaintext.value) return;
    try {
        await navigator.clipboard.writeText(issuedMCPTokenPlaintext.value);
        toast.success('MCP Token 已复制');
    } catch {
        toast.error('MCP Token 复制失败');
    }
};

const confirmRevokeMCPToken = (token: MCPToken) => {
    if (isMCPTokenInactive(token)) return;
    mcpTokenToRevoke.value = token;
    mcpTokenRevokeDialogOpen.value = true;
};

const revokeMCPToken = async () => {
    if (!selectedAccount.value || !mcpTokenToRevoke.value || revokingMCPToken.value) return;

    const tokenToRevoke = mcpTokenToRevoke.value;
    revokingMCPToken.value = true;
    try {
        const response = await api.delete<MCPTokenResponse>(
            `system/accounts/${selectedAccount.value.id}/mcp-tokens/${tokenToRevoke.id}`,
        );
        const revoked = normalizeMCPToken(response.data);
        mcpTokens.value = mcpTokens.value.map((token) => token.id === revoked.id ? revoked : token);
        if (selectedMCPToken.value?.id === revoked.id) {
            selectedMCPToken.value = revoked;
        }
        mcpTokenRevokeDialogOpen.value = false;
        mcpTokenToRevoke.value = null;
        toast.success('MCP Token 已撤销');
    } catch (error) {
        toast.error('MCP Token 撤销失败');
        console.error(error);
    } finally {
        revokingMCPToken.value = false;
    }
};

const setActiveDetailTab = async (tab: DetailTab) => {
    activeDetailTab.value = tab;
    if (tab === 'sessions') {
        await loadAccountSessions();
    } else if (tab === 'security') {
        await loadMCPTokenMetadata();
    }
};

const selectDetailTab = (tab: DetailTab) => {
    if (activeDetailTab.value === tab) return;
    void setActiveDetailTab(tab);
};

const detailTabModel = computed({
    get: () => activeDetailTab.value,
    set: (tab: DetailTab) => {
        void setActiveDetailTab(tab);
    },
});

const refreshSelectedAccount = async () => {
    if (!selectedAccount.value) return;
    await loadAccountDetail(selectedAccount.value.id);
    await loadAccounts();
};

const toggleAccountStatus = async (account: AdminAccount) => {
    if (account.role === 'super_admin') return;
    const nextStatus: AccountStatus = account.status === 'enabled' ? 'disabled' : 'enabled';
    actionError.value = '';
    actionMessage.value = '';
    try {
        const response = await api.put<SystemAccountResponse>(`system/accounts/${account.id}`, {
            status: nextStatus,
        });
        const updated = normalizeAccount(response.data);
        accounts.value = accounts.value.map((item) => item.id === account.id ? updated : item);
        if (selectedAccount.value?.id === account.id) {
            selectedAccount.value = updated;
            syncEditForm(updated);
        }
        actionMessage.value = nextStatus === 'enabled' ? '账户已启用' : '账户已禁用';
        toast.success(actionMessage.value);
    } catch (error) {
        actionError.value = nextStatus === 'enabled' ? '启用账户失败' : '禁用账户失败';
        toast.error(actionError.value);
        console.error(error);
    }
};

const createAccount = async () => {
    actionError.value = '';
    actionMessage.value = '';
    const passwordError = validateAccountPassword(createForm.value.password);
    if (passwordError) {
        actionError.value = passwordError;
        return;
    }
    savingAccount.value = true;
    try {
        const response = await api.post<SystemAccountResponse>('system/accounts', {
            username: createForm.value.username,
            password: createForm.value.password,
            email: createForm.value.email,
            role: createForm.value.role,
            status: createForm.value.status,
            note: createForm.value.note,
        });
        const created = normalizeAccount(response.data);
        if (forcePasswordChange.value) {
            await api.post(`system/accounts/${created.id}/force-password-change`, { force: true });
        }
        await loadAccounts();
        toast.success('账户已创建');
        closeDrawer();
    } catch (error) {
        actionError.value = '创建账户失败';
        toast.error(actionError.value);
        console.error(error);
    } finally {
        savingAccount.value = false;
    }
};

const saveAccount = async () => {
    if (!selectedAccount.value) return;
    actionError.value = '';
    actionMessage.value = '';
    savingAccount.value = true;
    try {
        const payload: Partial<Pick<SystemAccountResponse, 'email' | 'role' | 'status' | 'note'>> = {
            email: editForm.value.email,
            note: editForm.value.note,
        };
        if (!selectedAccountIsInstallSuperAdmin.value) {
            payload.role = editForm.value.role;
            payload.status = editForm.value.status;
        }
        const response = await api.put<SystemAccountResponse>(`system/accounts/${selectedAccount.value.id}`, payload);
        selectedAccount.value = normalizeAccount(response.data);
        syncEditForm(selectedAccount.value);
        await loadAccounts();
        actionMessage.value = '账户已保存';
        toast.success(actionMessage.value);
    } catch (error) {
        actionError.value = '保存账户失败';
        toast.error(actionError.value);
        console.error(error);
    } finally {
        savingAccount.value = false;
    }
};

// 删除确认弹窗
const deleteDialogOpen = ref(false);
const deletingAccountId = ref('');

const confirmDeleteAccount = () => {
    if (!selectedAccount.value) return;
    if (deleteAccountDisabled.value) {
        actionError.value = '安装时创建的超级管理账户不允许删除';
        return;
    }
    deleteDialogOpen.value = true;
};

const doDeleteAccount = async () => {
    if (!selectedAccount.value || deletingAccountId.value) return;
    const account = selectedAccount.value;
    deletingAccountId.value = account.id;
    actionError.value = '';
    try {
        await api.delete(`system/accounts/${account.id}`);
        await loadAccounts();
        toast.success('账户已删除');
        closeDrawer();
    } catch (error) {
        actionError.value = '删除账户失败';
        toast.error(actionError.value);
        console.error(error);
    } finally {
        deletingAccountId.value = '';
        deleteDialogOpen.value = false;
    }
};

const resetPassword = () => {
    if (!selectedAccount.value) return;
    resetPasswordValue.value = '';
    resetPasswordConfirm.value = '';
    resetPasswordError.value = '';
    resetPasswordDialogOpen.value = true;
};

const submitResetPassword = async () => {
    if (!selectedAccount.value) return;
    const newPassword = resetPasswordValue.value.trim();
    const confirmPassword = resetPasswordConfirm.value.trim();
    if (!newPassword) {
        resetPasswordError.value = '请输入新密码';
        return;
    }
    const passwordError = validateAccountPassword(newPassword);
    if (passwordError) {
        resetPasswordError.value = passwordError;
        return;
    }
    if (newPassword !== confirmPassword) {
        resetPasswordError.value = '两次输入的密码不一致';
        return;
    }
    actionError.value = '';
    resetPasswordError.value = '';
    resettingPassword.value = true;
    try {
        await api.post(`system/accounts/${selectedAccount.value.id}/reset-password`, { new_password: newPassword });
        await refreshSelectedAccount();
        actionMessage.value = '密码已重置';
        toast.success(actionMessage.value);
        resetPasswordDialogOpen.value = false;
    } catch (error) {
        resetPasswordError.value = '重置密码失败';
        toast.error(resetPasswordError.value);
        console.error(error);
    } finally {
        resettingPassword.value = false;
    }
};

const setForcePasswordChangeAction = async () => {
    if (!selectedAccount.value) return;
    actionError.value = '';
    const targetAccount = selectedAccount.value;
    const isCurrentAccount = userStore.user?.id === targetAccount.id || userStore.user?.username === targetAccount.username;
    try {
        await api.post(`system/accounts/${targetAccount.id}/force-password-change`, { force: true });
        await refreshSelectedAccount();
        if (isCurrentAccount) {
            userStore.updateUser({ force_password_change: true });
        }
        actionMessage.value = '已设置强制改密';
        toast.success(actionMessage.value);
    } catch (error) {
        actionError.value = '设置强制改密失败';
        toast.error(actionError.value);
        console.error(error);
    }
};

const unlockAccount = async () => {
    if (!selectedAccount.value) return;
    actionError.value = '';
    try {
        await api.post(`system/accounts/${selectedAccount.value.id}/unlock`);
        await refreshSelectedAccount();
        actionMessage.value = '账户已解锁';
        toast.success(actionMessage.value);
    } catch (error) {
        actionError.value = '解锁账户失败';
        toast.error(actionError.value);
        console.error(error);
    }
};

const isOnlineSession = (session: AccountSession) => session.status === 'online';

const openSessionDetail = (session: AccountSession) => {
    selectedSession.value = session;
    sessionDetailOpen.value = true;
};

const revokeSession = async (session: AccountSession) => {
    if (!selectedAccount.value || !isOnlineSession(session)) return;
    actionError.value = '';
    try {
        await api.post(`system/accounts/${selectedAccount.value.id}/sessions/${session.id}/revoke`);
        await loadAccountSessions();
        await refreshSelectedAccount();
        actionMessage.value = '会话已注销';
        toast.success(actionMessage.value);
    } catch (error) {
        actionError.value = '注销会话失败';
        toast.error(actionError.value);
        console.error(error);
    }
};

onMounted(loadAccounts);
</script>

<template>
    <div class="flex min-w-0 flex-1 flex-col gap-3 p-2" data-testid="account-management-page">
        <div class="flex items-start justify-between gap-3 lg:items-center">
            <div class="min-w-0">
                <h2 class="text-base font-semibold leading-6">账户管理</h2>
            </div>
            <Button
                variant="outline"
                class="app-control-panel h-8 w-8 shrink-0 gap-0 px-0 text-xs md:w-auto md:gap-1.5 md:px-3"
                data-testid="account-management-create-button"
                @click="openCreateDrawer"
            >
                <Plus class="h-3.5 w-3.5" />
                <span class="hidden md:inline">新建账户</span>
            </Button>
        </div>

        <div class="grid grid-cols-2 gap-2 md:grid-cols-[minmax(180px,1fr)_140px_150px]" data-testid="account-management-filters">
            <Label for="account-management-search" class="sr-only">搜索账户</Label>
            <Input
                id="account-management-search"
                v-model="searchKeyword"
                placeholder="搜索用户名、邮箱"
                class="app-control-panel col-span-2 h-8 md:col-span-1"
                data-testid="account-management-search"
            />
            <Label for="account-management-status-filter-desktop" class="sr-only">筛选账户状态</Label>
            <Select id="account-management-status-filter-desktop" v-model="statusFilter">
                <SelectTrigger
                    class="app-control-panel hidden h-8 border-input px-3 text-sm md:flex"
                    data-testid="account-management-status-filter-desktop"
                >
                    <span>{{ statusFilter === 'all' ? '全部状态' : statusMeta[statusFilter].label }}</span>
                </SelectTrigger>
                <SelectContent
                    class="hidden md:block"
                    data-testid="account-management-status-filter-desktop-options"
                >
                    <SelectItem value="all">全部状态</SelectItem>
                    <SelectItem value="enabled">启用</SelectItem>
                    <SelectItem value="disabled">禁用</SelectItem>
                    <SelectItem value="locked">锁定</SelectItem>
                    <SelectItem value="pending">待初始化</SelectItem>
                </SelectContent>
            </Select>
            <Label for="account-management-status-filter-mobile" class="sr-only">筛选账户状态</Label>
            <Select id="account-management-status-filter-mobile" v-model="statusFilter">
                <SelectTrigger
                    class="app-control-panel h-8 border-input px-3 text-sm md:hidden"
                    data-testid="account-management-status-filter-mobile"
                >
                    <span>{{ statusFilter === 'all' ? '全部状态' : statusMeta[statusFilter].label }}</span>
                </SelectTrigger>
                <SelectContent class="md:hidden">
                    <SelectItem value="all">全部状态</SelectItem>
                    <SelectItem value="enabled">启用</SelectItem>
                    <SelectItem value="disabled">禁用</SelectItem>
                    <SelectItem value="locked">锁定</SelectItem>
                    <SelectItem value="pending">待初始化</SelectItem>
                </SelectContent>
            </Select>
            <Label for="account-management-role-filter-desktop" class="sr-only">筛选账户角色</Label>
            <Select id="account-management-role-filter-desktop" v-model="roleFilter">
                <SelectTrigger
                    class="app-control-panel hidden h-8 border-input px-3 text-sm md:flex"
                    data-testid="account-management-role-filter-desktop"
                >
                    <span>{{ roleFilter === 'all' ? '全部角色' : roleMeta[roleFilter].label }}</span>
                </SelectTrigger>
                <SelectContent
                    class="hidden md:block"
                    data-testid="account-management-role-filter-desktop-options"
                >
                    <SelectItem value="all">全部角色</SelectItem>
                    <SelectItem value="super_admin">超级管理</SelectItem>
                    <SelectItem value="admin">普通管理</SelectItem>
                    <SelectItem value="auditor">系统审计</SelectItem>
                    <SelectItem value="readonly_ops">只读运维</SelectItem>
                </SelectContent>
            </Select>
            <Label for="account-management-role-filter-mobile" class="sr-only">筛选账户角色</Label>
            <Select id="account-management-role-filter-mobile" v-model="roleFilter">
                <SelectTrigger
                    class="app-control-panel h-8 border-input px-3 text-sm md:hidden"
                    data-testid="account-management-role-filter-mobile"
                >
                    <span>{{ roleFilter === 'all' ? '全部角色' : roleMeta[roleFilter].label }}</span>
                </SelectTrigger>
                <SelectContent class="md:hidden">
                    <SelectItem value="all">全部角色</SelectItem>
                    <SelectItem value="super_admin">超级管理</SelectItem>
                    <SelectItem value="admin">普通管理</SelectItem>
                    <SelectItem value="auditor">系统审计</SelectItem>
                    <SelectItem value="readonly_ops">只读运维</SelectItem>
                </SelectContent>
            </Select>
        </div>

        <div v-if="!isDesktopListViewport" class="grid w-full min-w-0 gap-2 md:hidden" data-testid="account-management-mobile-list">
            <div v-if="filteredAccounts.length === 0" class="flex min-h-[150px] items-center justify-center rounded-lg border border-border/70 bg-background/60 px-4 py-8 text-sm text-muted-foreground">
                <span v-if="accountsLoading">正在加载账户...</span>
                <span v-else-if="accountsError">{{ accountsError }}</span>
                <span v-else>没有匹配的后台账户</span>
            </div>

            <article
                v-for="account in filteredAccounts"
                :key="`mobile-${account.id}`"
                :data-testid="`account-mobile-card-${account.id}`"
                class="app-content-panel w-full min-w-0 rounded-lg border border-border/70 p-3 shadow-sm"
            >
                <button
                    type="button"
                    :data-testid="`account-mobile-card-header-${account.id}`"
                    :aria-expanded="mobileExpandedAccountId === account.id"
                    :aria-controls="`account-mobile-card-details-${account.id}`"
                    class="flex w-full min-w-0 items-start gap-3 text-left"
                    @click="toggleMobileAccountDetails(account.id)"
                >
                    <IdenticonAvatar
                        :seed="account.id || account.username"
                        kind="admin"
                        size="sm"
                        :label="`${account.username || '账户'}头像`"
                        class="rounded-md shadow-sm"
                        :data-testid="`account-mobile-avatar-${account.id}`"
                    />
                    <span class="min-w-0 flex-1">
                        <span class="block truncate text-sm font-medium">{{ account.username }}</span>
                        <span class="block truncate text-xs text-muted-foreground">{{ account.email || '未设置邮箱' }}</span>
                    </span>
                    <Badge :class="cn('h-5 shrink-0 text-[10px]', statusMeta[account.status].class)">{{ statusMeta[account.status].label }}</Badge>
                    <ChevronDown class="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground transition-transform" :class="mobileExpandedAccountId === account.id && 'rotate-180'" />
                </button>

                <div
                    v-if="mobileExpandedAccountId === account.id"
                    :id="`account-mobile-card-details-${account.id}`"
                    :data-testid="`account-mobile-card-details-${account.id}`"
                    class="mt-3 grid grid-cols-2 gap-2 rounded-md bg-muted/30 p-2 text-xs"
                >
                    <div :data-testid="`account-mobile-card-role-${account.id}`" class="flex min-w-0 items-center justify-between gap-2">
                        <p class="shrink-0 text-[10px] text-muted-foreground">角色</p>
                        <p class="truncate text-right font-medium text-foreground">{{ roleMeta[account.role].label }}</p>
                    </div>
                    <div :data-testid="`account-mobile-card-sessions-${account.id}`" class="flex min-w-0 items-center justify-between gap-2">
                        <p class="shrink-0 text-[10px] text-muted-foreground">会话</p>
                        <p class="font-medium text-foreground">{{ account.activeSessions }}</p>
                    </div>
                    <div class="min-w-0">
                        <p class="text-[10px] text-muted-foreground">创建日期</p>
                        <p class="truncate font-medium text-foreground">{{ account.createdAt }}</p>
                    </div>
                    <div class="min-w-0">
                        <p class="text-[10px] text-muted-foreground">最后登录</p>
                        <p class="truncate font-medium text-foreground">{{ account.lastLoginAt }}</p>
                    </div>
                </div>

                <div :data-testid="`account-mobile-card-actions-${account.id}`" class="mt-3 grid grid-cols-3 gap-1 border-t border-border/60 pt-2">
                    <Button
                        variant="ghost"
                        size="icon"
                        class="w-full"
                        aria-label="查看详情"
                        :data-testid="`account-mobile-card-action-${account.id}-detail`"
                        @click="openDetailDrawer(account)"
                    >
                        <Eye class="h-4 w-4" />
                    </Button>
                    <Button
                        variant="ghost"
                        size="icon"
                        class="w-full"
                        aria-label="安全状态"
                        :data-testid="`account-mobile-card-action-${account.id}-security`"
                        @click="openDetailDrawer(account, 'security')"
                    >
                        <LockKeyhole class="h-4 w-4" />
                    </Button>
                    <Button
                        variant="ghost"
                        size="icon"
                        class="w-full"
                        :aria-label="account.status === 'enabled' ? '禁用账户' : '启用账户'"
                        :disabled="account.role === 'super_admin'"
                        :data-testid="`account-mobile-card-action-${account.id}-status`"
                        @click="toggleAccountStatus(account)"
                    >
                        <Ban class="h-4 w-4" />
                    </Button>
                </div>
            </article>
        </div>

        <div v-if="isDesktopListViewport" class="app-content-panel hidden overflow-x-auto rounded-lg border border-border/70 md:block" data-testid="account-management-table">
            <div class="grid min-w-[680px] grid-cols-[minmax(150px,1fr)_76px_64px_48px_84px_84px_108px] gap-2 border-b border-border/70 bg-muted/40 px-3 py-2 text-xs font-medium text-muted-foreground xl:min-w-[920px] xl:grid-cols-[minmax(220px,1.35fr)_120px_92px_80px_110px_130px_170px] xl:gap-3 xl:px-4">
                <span>账户</span>
                <span class="text-center">角色</span>
                <span class="text-center">状态</span>
                <span class="text-center">会话</span>
                <span>创建日期</span>
                <span>最后登录</span>
                <span class="text-center">操作</span>
            </div>

            <div v-if="filteredAccounts.length === 0" class="flex min-h-[180px] items-center justify-center px-4 py-10 text-sm text-muted-foreground">
                <span v-if="accountsLoading">正在加载账户...</span>
                <span v-else-if="accountsError">{{ accountsError }}</span>
                <span v-else>没有匹配的后台账户</span>
            </div>

            <div
                v-for="account in filteredAccounts"
                :key="account.id"
                :data-testid="`account-row-${account.id}`"
                class="grid min-w-[680px] grid-cols-[minmax(150px,1fr)_76px_64px_48px_84px_84px_108px] items-center gap-2 border-b border-border/60 px-3 py-3 transition-colors hover:bg-muted/30 last:border-b-0 xl:min-w-[920px] xl:grid-cols-[minmax(220px,1.35fr)_120px_92px_80px_110px_130px_170px] xl:gap-3 xl:px-4"
            >
                <button
                    type="button"
                    class="flex min-w-0 items-center gap-3 text-left"
                    @click="openDetailDrawer(account)"
                >
                    <IdenticonAvatar
                        :seed="account.id || account.username"
                        kind="admin"
                        size="sm"
                        :label="`${account.username || '账户'}头像`"
                        class="rounded-md shadow-sm"
                        :data-testid="`account-avatar-${account.id}`"
                    />
                    <span class="min-w-0">
                        <span class="block truncate text-sm font-medium">{{ account.username }}</span>
                        <span class="block truncate text-xs text-muted-foreground">{{ account.email || '未设置邮箱' }}</span>
                    </span>
                </button>

                <div class="flex justify-center">
                    <Badge variant="outline" class="h-5 whitespace-nowrap text-[10px]">{{ roleMeta[account.role].label }}</Badge>
                </div>
                <div class="flex justify-center">
                    <Badge :class="cn('h-5 whitespace-nowrap text-[10px]', statusMeta[account.status].class)">{{ statusMeta[account.status].label }}</Badge>
                </div>
                <div class="text-center font-mono text-sm tabular-nums text-foreground">{{ account.activeSessions }}</div>
                <div class="truncate font-mono text-xs tabular-nums text-muted-foreground">{{ account.createdAt }}</div>
                <div class="truncate font-mono text-xs tabular-nums text-muted-foreground">{{ account.lastLoginAt }}</div>
                <div class="flex items-center justify-center gap-1">
                    <TooltipProvider>
                        <Tooltip>
                            <TooltipTrigger as-child>
                                <Button
                                    variant="ghost"
                                    size="icon"
                                    class="text-muted-foreground hover:text-foreground"
                                    aria-label="查看详情"
                                    :data-testid="`account-row-action-${account.id}-detail`"
                                    @click="openDetailDrawer(account)"
                                >
                                    <Eye class="h-4 w-4" />
                                </Button>
                            </TooltipTrigger>
                            <TooltipContent side="bottom" class="text-xs">查看详情</TooltipContent>
                        </Tooltip>
                        <Tooltip>
                            <TooltipTrigger as-child>
                                <Button
                                    variant="ghost"
                                    size="icon"
                                    class="text-muted-foreground hover:text-foreground"
                                    aria-label="安全状态"
                                    :data-testid="`account-row-action-${account.id}-security`"
                                    @click="openDetailDrawer(account, 'security')"
                                >
                                    <LockKeyhole class="h-4 w-4" />
                                </Button>
                            </TooltipTrigger>
                            <TooltipContent side="bottom" class="text-xs">安全状态</TooltipContent>
                        </Tooltip>
                        <Tooltip>
                            <TooltipTrigger as-child>
                                <Button
                                    variant="ghost"
                                    size="icon"
                                    class="text-muted-foreground hover:text-foreground"
                                    :aria-label="account.status === 'enabled' ? '禁用账户' : '启用账户'"
                                    :disabled="account.role === 'super_admin'"
                                    :data-testid="`account-row-action-${account.id}-status`"
                                    @click="toggleAccountStatus(account)"
                                >
                                    <Ban class="h-4 w-4" />
                                </Button>
                            </TooltipTrigger>
                            <TooltipContent side="bottom" class="text-xs">
                                {{ account.status === 'enabled' ? '禁用账户' : '启用账户' }}
                            </TooltipContent>
                        </Tooltip>
                    </TooltipProvider>
                </div>
            </div>
        </div>

        <Teleport to="body">
            <Transition name="account-drawer">
                <div
                    v-if="drawerMode"
                    class="fixed inset-0 z-50"
                    data-testid="account-management-drawer"
                >
                    <button
                        type="button"
                        class="absolute inset-0 bg-black/30 backdrop-blur-[1px]"
                        aria-label="关闭账户管理抽屉"
                        data-testid="account-management-drawer-overlay"
                        @click="closeDrawer"
                    />
                    <aside
                        class="absolute right-0 top-0 flex h-full w-[460px] max-w-[calc(100vw-16px)] flex-col border-l border-border bg-card text-card-foreground shadow-2xl"
                        data-testid="account-management-drawer-panel"
                    >
                        <div
                            class="flex h-12 shrink-0 items-center justify-between border-b border-border px-4"
                            data-testid="account-management-drawer-header"
                        >
                            <div class="flex min-w-0 items-center gap-2 text-sm font-semibold text-foreground">
                                <UserCog class="h-4 w-4 text-primary" />
                                <span class="truncate">
                                    {{ drawerMode === 'create' ? '新建账户' : `账户详情 · ${selectedAccount?.username ?? ''}` }}
                                </span>
                            </div>
                            <TooltipButton label="关闭" variant="ghost" size="icon" @click="closeDrawer">
                                <X class="h-4 w-4" />
                            </TooltipButton>
                        </div>

                        <div
                            v-if="drawerMode === 'create'"
                            :ref="accountCreateScrollbarAlignment.setScrollContainer"
                            class="flex-1 overflow-x-hidden overflow-y-auto p-5 [scrollbar-gutter:stable]"
                            data-testid="account-management-drawer-content"
                        >
                            <div
                                :ref="accountCreateScrollbarAlignment.setContentContainer"
                                data-testid="account-management-drawer-create-content"
                            >
                    <div class="grid gap-4 md:grid-cols-2">
                        <label class="space-y-1.5 text-sm font-medium">
                            <span>用户名</span>
                            <Input v-model="createForm.username" data-testid="account-create-username" placeholder="login_name" class="app-control-panel" />
                        </label>
                        <label class="space-y-1.5 text-sm font-medium md:col-span-2">
                            <span class="flex items-center justify-between gap-3">
                                <span>初始密码</span>
                                <span class="text-xs font-normal text-muted-foreground">{{ accountPasswordPolicyHint }}</span>
                            </span>
                            <Input v-model="createForm.password" type="password" data-testid="account-create-password" :maxlength="accountPasswordMaxLength" class="app-control-panel" />
                        </label>
                        <label class="space-y-1.5 text-sm font-medium md:col-span-2">
                            <span>邮箱</span>
                            <Input v-model="createForm.email" data-testid="account-create-email" placeholder="name@example.com" class="app-control-panel" />
                        </label>
                        <label class="space-y-1.5 text-sm font-medium">
                            <span>初始角色</span>
                            <select v-model="createForm.role" data-testid="account-create-role" class="app-control-panel hidden h-9 w-full rounded-md border border-input bg-background px-3 text-sm shadow-sm md:block">
                                <option value="admin">普通管理</option>
                                <option value="auditor">系统审计</option>
                                <option value="readonly_ops">只读运维</option>
                            </select>
                            <Select v-model="createForm.role">
                                <SelectTrigger class="app-control-panel h-9 bg-background text-sm md:hidden" data-testid="account-create-role-mobile">
                                    <span>{{ roleMeta[createForm.role].label }}</span>
                                </SelectTrigger>
                                <SelectContent class="md:hidden">
                                    <SelectItem value="admin">普通管理</SelectItem>
                                    <SelectItem value="auditor">系统审计</SelectItem>
                                    <SelectItem value="readonly_ops">只读运维</SelectItem>
                                </SelectContent>
                            </Select>
                        </label>
                        <label class="space-y-1.5 text-sm font-medium">
                            <span>初始状态</span>
                            <select v-model="createForm.status" data-testid="account-create-status" class="app-control-panel hidden h-9 w-full rounded-md border border-input bg-background px-3 text-sm shadow-sm md:block">
                                <option value="enabled">启用</option>
                                <option value="disabled">禁用</option>
                                <option value="pending">待初始化</option>
                            </select>
                            <Select v-model="createForm.status">
                                <SelectTrigger class="app-control-panel h-9 bg-background text-sm md:hidden" data-testid="account-create-status-mobile">
                                    <span>{{ statusMeta[createForm.status].label }}</span>
                                </SelectTrigger>
                                <SelectContent class="md:hidden">
                                    <SelectItem value="enabled">启用</SelectItem>
                                    <SelectItem value="disabled">禁用</SelectItem>
                                    <SelectItem value="pending">待初始化</SelectItem>
                                </SelectContent>
                            </Select>
                        </label>
                        <label class="flex items-center gap-2 rounded-md border border-border/70 bg-muted/20 px-3 py-2 text-sm md:col-span-2">
                            <input
                                v-model="forcePasswordChange"
                                type="checkbox"
                                data-testid="account-create-force-password-change"
                            >
                            <span>强制首次登录修改密码</span>
                        </label>
                        <label class="space-y-1.5 text-sm font-medium md:col-span-2">
                            <span>备注</span>
                            <Textarea v-model="createForm.note" data-testid="account-create-note" placeholder="内部维护说明，例如：临时运维账号，到期禁用" class="app-control-panel" />
                        </label>
                    </div>

                    <div v-if="actionError" class="mt-5 rounded-md border border-destructive/20 bg-destructive/10 p-3 text-xs text-destructive">
                        {{ actionError }}
                    </div>
                    <div v-else class="mt-5 rounded-md border border-amber-500/20 bg-amber-500/10 p-3 text-xs text-amber-700">
                        创建账户、修改角色和启禁状态属于敏感操作，系统会写入操作日志。
                    </div>
                </div>
                        </div>

                        <div v-else-if="selectedAccount" class="flex min-h-0 flex-1 flex-col" data-testid="account-management-drawer-content">
                    <Tabs v-model="detailTabModel" class="w-full shrink-0 border-b border-border/70">
                        <TabsList
                            data-testid="account-detail-tabs"
                            aria-label="账户详情导航"
                            class="account-detail-tabs-list grid h-12 w-full grid-cols-3 items-center rounded-none border-0 bg-transparent px-4 py-2"
                        >
                            <TabsTrigger
                                v-for="tab in detailTabs"
                                :key="tab.key"
                                :value="tab.key"
                                :data-testid="`account-detail-tab-${tab.key}`"
                                class="flex h-8 w-full self-center items-center justify-center gap-1.5 rounded-md px-2 py-0 text-sm font-medium leading-none transition-colors"
                                @click.prevent="selectDetailTab(tab.key)"
                            >
                                <component :is="tab.icon" class="h-3.5 w-3.5" />
                                {{ tab.label }}
                            </TabsTrigger>
                        </TabsList>
                    </Tabs>

                    <div
                        :ref="accountDetailScrollbarAlignment.setScrollContainer"
                        class="min-h-0 flex-1 overflow-x-hidden overflow-y-auto p-5 [scrollbar-gutter:stable]"
                        data-testid="account-management-drawer-detail-scroll"
                    >
                    <div
                        :ref="accountDetailScrollbarAlignment.setContentContainer"
                        class="space-y-4"
                        data-testid="account-management-drawer-detail-content"
                    >
                        <div v-if="activeDetailTab === 'profile'" class="space-y-4" data-testid="account-detail-profile">
                            <div class="grid gap-4 md:grid-cols-2">
                                <div class="space-y-1.5 text-sm font-medium" data-testid="account-profile-summary-username">
                                    <span>用户名</span>
                                    <div class="flex items-center gap-2">
                                        <div class="flex h-8 min-w-0 flex-1 items-center rounded-md border border-border/70 px-3">
                                            <IdenticonAvatar
                                                :seed="selectedAccount.id || selectedAccount.username"
                                                kind="admin"
                                                size="xs"
                                                :label="`${selectedAccount.username || '账户'}头像`"
                                                class="mr-2 rounded-md"
                                                data-testid="account-profile-avatar"
                                            />
                                            <p class="truncate text-left text-sm font-medium">{{ selectedAccount.username }}</p>
                                        </div>
                                    </div>
                                </div>
                                <TooltipProvider>
                                    <Tooltip>
                                        <TooltipTrigger as-child>
                                            <label
                                                class="space-y-1.5 text-sm font-medium"
                                                data-testid="account-profile-status"
                                            >
                                                <span>账户状态</span>
                                                <select
                                                    v-model="editForm.status"
                                                    class="app-control-panel hidden h-8 w-full rounded-md border border-input bg-background px-3 text-sm shadow-sm disabled:cursor-not-allowed disabled:opacity-60 md:block"
                                                    :disabled="selectedAccountIsInstallSuperAdmin"
                                                >
                                                    <option value="enabled">启用</option>
                                                    <option value="disabled">禁用</option>
                                                    <option value="locked">锁定</option>
                                                    <option value="pending">待初始化</option>
                                                </select>
                                                <Select v-model="editForm.status" :disabled="selectedAccountIsInstallSuperAdmin">
                                                    <SelectTrigger
                                                        class="h-8 bg-background text-sm disabled:cursor-not-allowed disabled:opacity-60 md:hidden"
                                                        data-testid="account-profile-status-select-mobile"
                                                    >
                                                        <span>{{ statusMeta[editForm.status].label }}</span>
                                                    </SelectTrigger>
                                                    <SelectContent class="md:hidden">
                                                        <SelectItem value="enabled">启用</SelectItem>
                                                        <SelectItem value="disabled">禁用</SelectItem>
                                                        <SelectItem value="locked">锁定</SelectItem>
                                                        <SelectItem value="pending">待初始化</SelectItem>
                                                    </SelectContent>
                                                </Select>
                                            </label>
                                        </TooltipTrigger>
                                        <TooltipContent v-if="selectedAccountIsInstallSuperAdmin" side="bottom" class="text-xs">
                                            安装时创建的超级管理账户状态不允许在此处修改
                                        </TooltipContent>
                                    </Tooltip>
                                </TooltipProvider>
                                <label class="space-y-1.5 text-sm font-medium" data-testid="account-profile-email">
                                    <span>邮箱设置</span>
                                    <Input v-model="editForm.email" placeholder="未设置邮箱" class="app-control-panel h-8" />
                                </label>
                                <TooltipProvider>
                                    <Tooltip>
                                        <TooltipTrigger as-child>
                                            <label
                                                class="space-y-1.5 text-sm font-medium"
                                                data-testid="account-profile-role"
                                            >
                                                <span>权限角色</span>
                                                <select
                                                    v-model="editForm.role"
                                                    class="app-control-panel hidden h-8 w-full rounded-md border border-input bg-background px-3 text-sm shadow-sm disabled:cursor-not-allowed disabled:opacity-60 md:block"
                                                    :disabled="selectedAccountIsInstallSuperAdmin"
                                                >
                                                    <option value="super_admin">超级管理</option>
                                                    <option value="admin">普通管理</option>
                                                    <option value="auditor">系统审计</option>
                                                    <option value="readonly_ops">只读运维</option>
                                                </select>
                                                <Select v-model="editForm.role" :disabled="selectedAccountIsInstallSuperAdmin">
                                                    <SelectTrigger
                                                        class="h-8 bg-background text-sm disabled:cursor-not-allowed disabled:opacity-60 md:hidden"
                                                        data-testid="account-profile-role-select-mobile"
                                                    >
                                                        <span>{{ roleMeta[editForm.role].label }}</span>
                                                    </SelectTrigger>
                                                    <SelectContent class="md:hidden">
                                                        <SelectItem value="super_admin">超级管理</SelectItem>
                                                        <SelectItem value="admin">普通管理</SelectItem>
                                                        <SelectItem value="auditor">系统审计</SelectItem>
                                                        <SelectItem value="readonly_ops">只读运维</SelectItem>
                                                    </SelectContent>
                                                </Select>
                                            </label>
                                        </TooltipTrigger>
                                        <TooltipContent v-if="selectedAccountIsInstallSuperAdmin" side="bottom" class="text-xs">
                                            安装时创建的超级管理权限角色不允许在此处修改
                                        </TooltipContent>
                                    </Tooltip>
                                </TooltipProvider>
                                <label class="space-y-1.5 text-sm font-medium md:col-span-2" data-testid="account-profile-note">
                                    <span>备注</span>
                                    <Textarea v-model="editForm.note" class="app-control-panel" />
                                </label>
                                <div class="space-y-2 md:col-span-2" data-testid="account-profile-timeline">
                                    <div
                                        class="grid h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3"
                                        data-testid="account-profile-created"
                                    >
                                        <p class="text-xs text-muted-foreground">创建时间</p>
                                        <p class="truncate text-right text-sm font-medium">{{ selectedAccount.createdAt }}</p>
                                    </div>
                                    <div
                                        class="grid h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3"
                                        data-testid="account-profile-last-changed"
                                    >
                                        <p class="text-xs text-muted-foreground">最后修改</p>
                                        <p class="truncate text-right text-sm font-medium">{{ selectedAccount.lastChangedAt }}</p>
                                    </div>
                                </div>
                            </div>
                        </div>

                        <div v-else-if="activeDetailTab === 'security'" class="space-y-4" data-testid="account-detail-security">
                            <div class="space-y-2" data-testid="account-security-summary">
                                <div
                                    class="grid grid-cols-2 gap-2"
                                    data-testid="account-security-primary-row"
                                >
                                    <div
                                        class="grid h-8 grid-cols-[72px_minmax(0,1fr)] items-center gap-2 rounded-md border border-border/70 px-3"
                                        data-testid="account-security-password-state"
                                    >
                                        <p class="text-xs text-muted-foreground">密码状态</p>
                                        <p class="truncate text-right text-sm font-medium">{{ selectedAccount.passwordState }}</p>
                                    </div>
                                    <div
                                        class="grid h-8 grid-cols-[72px_minmax(0,1fr)] items-center gap-2 rounded-md border border-border/70 px-3"
                                        data-testid="account-security-two-factor"
                                    >
                                        <p class="text-xs text-muted-foreground">二次验证</p>
                                        <p class="truncate text-right text-sm font-medium">{{ selectedAccount.twoFactorEnabled ? '开启' : '关闭' }}</p>
                                    </div>
                                </div>
                                <div
                                    class="grid h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3"
                                    data-testid="account-security-failed-login-count"
                                >
                                    <p class="text-xs text-muted-foreground">失败登录次数</p>
                                    <p class="truncate text-right text-sm font-medium">{{ selectedAccount.failedLoginCount }}</p>
                                </div>
                                <div
                                    class="grid h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3"
                                    data-testid="account-security-locked-reason"
                                >
                                    <p class="text-xs text-muted-foreground">锁定状态</p>
                                    <p class="truncate text-right text-sm font-medium">{{ selectedAccount.lockedReason }}</p>
                                </div>
                            </div>
                            <Separator />
                            <div class="grid grid-cols-3 gap-2" data-testid="account-security-actions">
                                <Button variant="outline" class="h-8 justify-center gap-2 px-2" data-testid="account-security-reset-password" @click="resetPassword"><KeyRound class="h-4 w-4" />重置密码</Button>
                                <Button variant="outline" class="h-8 justify-center gap-2 px-2" data-testid="account-security-force-password-change" @click="setForcePasswordChangeAction"><LockKeyhole class="h-4 w-4" />必须改密</Button>
                                <Button variant="outline" class="h-8 justify-center gap-2 px-2" data-testid="account-security-unlock" @click="unlockAccount"><Activity class="h-4 w-4" />解除锁定</Button>
                            </div>
                            <template v-if="currentUserIsSuperAdmin">
                                <Separator />
                                <section class="space-y-2" data-testid="account-security-mcp-tokens">
                                    <div class="flex h-8 items-center justify-between">
                                        <div class="flex items-center gap-2 text-sm font-medium text-foreground" data-testid="account-mcp-token-heading">
                                            <KeyRound class="h-4 w-4 shrink-0" />
                                            <span>MCP Token</span>
                                        </div>
                                        <TooltipButton
                                            label="创建 MCP Token"
                                            variant="ghost"
                                            size="icon"
                                            class="h-8 w-8 shrink-0"
                                            data-testid="account-mcp-token-create"
                                            @click="openMCPTokenCreateDialog"
                                        >
                                            <Plus class="h-4 w-4" />
                                        </TooltipButton>
                                    </div>
                                    <div v-if="mcpTokensLoading" class="flex h-10 items-center text-sm text-muted-foreground" data-testid="account-mcp-token-loading">
                                        正在加载 MCP Token...
                                    </div>
                                    <div v-else-if="mcpTokensError" class="flex h-10 items-center text-sm text-destructive" data-testid="account-mcp-token-error">
                                        {{ mcpTokensError }}
                                    </div>
                                    <div v-else-if="mcpTokens.length === 0" class="flex h-10 items-center text-sm text-muted-foreground" data-testid="account-mcp-token-empty">
                                        暂无 MCP Token
                                    </div>
                                    <div v-else class="divide-y divide-border/60" data-testid="account-mcp-token-list">
                                        <div
                                            v-for="token in mcpTokens"
                                            :key="token.id"
                                            class="grid h-10 grid-cols-[minmax(0,1fr)_64px_104px_32px] items-center divide-x divide-border/60 max-sm:h-auto max-sm:min-h-10 max-sm:grid-cols-[minmax(0,1fr)_32px] max-sm:divide-x-0"
                                            :data-testid="`account-mcp-token-${token.id}`"
                                        >
                                            <button
                                                type="button"
                                                class="min-w-0 px-1 text-left text-sm font-medium hover:text-primary focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring max-sm:py-1"
                                                :data-testid="`account-mcp-token-${token.id}-detail`"
                                                @click="openMCPTokenDetail(token)"
                                            >
                                                <span class="block truncate">{{ token.name }}</span>
                                                <span class="mt-0.5 hidden truncate text-xs font-normal text-muted-foreground max-sm:block">
                                                    {{ formatMCPTokenPermission(token.permissionLevel) }} · {{ formatMCPTokenExpiry(token) }}
                                                </span>
                                            </button>
                                            <span
                                                class="flex h-full items-center justify-center text-xs text-muted-foreground max-sm:hidden"
                                                :data-testid="`account-mcp-token-${token.id}-permission`"
                                            >
                                                {{ formatMCPTokenPermission(token.permissionLevel) }}
                                            </span>
                                            <span
                                                class="flex h-full items-center justify-end px-2 text-xs"
                                                :class="mcpTokenStateClass(token)"
                                                :data-testid="`account-mcp-token-${token.id}-expiry`"
                                            >
                                                {{ formatMCPTokenExpiry(token) }}
                                            </span>
                                            <span
                                                class="flex h-full w-8 items-center justify-center max-sm:col-start-2 max-sm:row-start-1"
                                                :data-testid="`account-mcp-token-${token.id}-actions`"
                                            >
                                                <TooltipButton
                                                    v-if="!isMCPTokenInactive(token)"
                                                    label="撤销 MCP Token"
                                                    variant="ghost"
                                                    size="icon"
                                                    class="h-8 w-8 text-destructive hover:text-destructive"
                                                    :data-testid="`account-mcp-token-${token.id}-revoke`"
                                                    @click="confirmRevokeMCPToken(token)"
                                                >
                                                    <Ban class="h-4 w-4" />
                                                </TooltipButton>
                                            </span>
                                        </div>
                                    </div>
                                </section>
                                <Separator />
                            </template>
                            <div v-if="actionMessage" class="rounded-md border border-emerald-500/20 bg-emerald-500/10 p-3 text-xs text-emerald-700">{{ actionMessage }}</div>
                            <div v-if="actionError" class="rounded-md border border-destructive/20 bg-destructive/10 p-3 text-xs text-destructive">{{ actionError }}</div>
                            <div class="space-y-2" data-testid="account-security-login-timeline">
                                <div
                                    class="grid h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3"
                                    data-testid="account-security-last-success-login"
                                >
                                    <p class="text-xs text-muted-foreground">最近成功登录</p>
                                    <p class="truncate text-right text-sm font-medium">{{ selectedAccount.lastSuccessLogin }}</p>
                                </div>
                                <div
                                    class="grid h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3"
                                    data-testid="account-security-last-failed-login"
                                >
                                    <p class="text-xs text-muted-foreground">最近失败登录</p>
                                    <p class="truncate text-right text-sm font-medium">{{ selectedAccount.lastFailedLogin }}</p>
                                </div>
                            </div>
                        </div>

                        <div v-else-if="activeDetailTab === 'sessions'" class="space-y-2" data-testid="account-detail-sessions">
                            <div class="space-y-2">
                                <div v-if="sessionsLoading" class="px-3 py-3 text-sm text-muted-foreground">
                                    正在加载会话...
                                </div>
                                <div v-else-if="sessionsError" class="px-3 py-3 text-sm text-destructive">
                                    {{ sessionsError }}
                                </div>
                                <div v-else-if="accountSessions.length === 0" class="px-3 py-3 text-sm text-muted-foreground">
                                    暂无会话
                                </div>
                                <div
                                    v-for="session in accountSessions"
                                    :key="session.id"
                                    class="relative grid grid-cols-[32px_minmax(118px,1fr)_minmax(72px,1fr)_auto_auto] items-center gap-1 rounded-md border border-border/70 px-3 py-2 text-sm max-sm:grid-cols-[minmax(0,1fr)_auto_auto] max-sm:gap-x-1.5 max-sm:gap-y-1 max-sm:px-2.5 max-sm:py-1.5"
                                    :data-testid="`account-session-${session.id}`"
                                >
                                    <div :data-testid="`account-session-${session.id}-status`" class="hidden sm:block">
                                    <TooltipProvider>
                                        <Tooltip>
                                            <TooltipTrigger as-child>
                                                <span
                                                    class="flex h-8 w-8 items-center justify-center rounded-md border"
                                                    :class="isOnlineSession(session) ? 'border-emerald-500/20 bg-emerald-500/10 text-emerald-600' : 'border-border bg-muted/40 text-muted-foreground'"
                                                    :aria-label="isOnlineSession(session) ? '在线状态' : '离线状态'"
                                                >
                                                    <Activity v-if="isOnlineSession(session)" class="h-4 w-4" />
                                                    <X v-else class="h-4 w-4" />
                                                </span>
                                            </TooltipTrigger>
                                            <TooltipContent side="bottom" class="text-xs">
                                                {{ isOnlineSession(session) ? '在线状态' : '离线状态' }}
                                            </TooltipContent>
                                        </Tooltip>
                                    </TooltipProvider>
                                    </div>
                                    <span
                                        class="hidden min-w-0 truncate text-xs leading-5 text-muted-foreground sm:block"
                                        :data-testid="`account-session-${session.id}-heartbeat`"
                                    >
                                        {{ session.lastHeartbeatAt }}
                                    </span>
                                    <IPLocationText
                                        :ip="session.ip"
                                        :location="session.location"
                                        :carrier="session.carrier"
                                        empty-text="无"
                                        location-only
                                        class="hidden justify-self-center text-center font-sans text-sm font-medium !text-foreground !bg-transparent sm:inline-flex"
                                    />
                                    <div
                                        :data-testid="`account-session-${session.id}-mobile-summary`"
                                        class="col-start-1 row-start-1 flex min-w-0 items-center gap-2 sm:hidden"
                                    >
                                        <span class="shrink-0 text-xs text-muted-foreground">{{ session.lastHeartbeatAt }}</span>
                                        <IPLocationText
                                            :ip="session.ip"
                                            :location="session.location"
                                            :carrier="session.carrier"
                                            empty-text="无"
                                            location-only
                                            class="min-w-0 flex-1 font-sans text-xs !text-muted-foreground !bg-transparent"
                                        />
                                    </div>
                                    <TooltipButton
                                        variant="ghost"
                                        size="icon"
                                        label="会话详情"
                                        class="h-8 w-8 max-sm:col-start-2 max-sm:row-start-1"
                                        :data-testid="`account-session-${session.id}-detail`"
                                        @click="openSessionDetail(session)"
                                    >
                                        <Eye class="h-4 w-4" />
                                    </TooltipButton>
                                    <span class="max-sm:col-start-3 max-sm:row-start-1">
                                    <TooltipProvider>
                                        <Tooltip>
                                            <TooltipTrigger as-child>
                                                <span
                                                    class="flex h-8 w-8 items-center justify-center"
                                                    :class="isOnlineSession(session) ? '' : 'cursor-not-allowed'"
                                                >
                                                    <Button
                                                        variant="ghost"
                                                        size="icon"
                                                        class="h-8 w-8"
                                                        :class="isOnlineSession(session) ? 'text-destructive hover:text-destructive' : 'text-muted-foreground/60'"
                                                        :disabled="!isOnlineSession(session)"
                                                        :aria-label="isOnlineSession(session) ? '注销会话' : '不可注销'"
                                                        :data-testid="`account-session-${session.id}-revoke`"
                                                        @click="revokeSession(session)"
                                                    >
                                                        <Ban class="h-4 w-4" />
                                                    </Button>
                                                </span>
                                            </TooltipTrigger>
                                            <TooltipContent class="text-xs">
                                                {{ isOnlineSession(session) ? '注销会话' : '不可注销' }}
                                            </TooltipContent>
                                        </Tooltip>
                                    </TooltipProvider>
                                    </span>
                                    <span
                                        v-if="isOnlineSession(session)"
                                        :data-testid="`account-session-${session.id}-mobile-active-line`"
                                        class="pointer-events-none absolute inset-x-3 bottom-0 h-px bg-emerald-500/80 sm:hidden"
                                    />
                                </div>
                            </div>
                        </div>
                    </div>
                    </div>
                </div>

                        <div
                            class="flex h-14 shrink-0 items-center justify-between gap-3 border-t border-border px-4"
                            data-testid="account-management-drawer-footer"
                        >
                            <div class="flex min-w-0 items-center" data-testid="account-drawer-delete-area">
                                <template v-if="drawerMode === 'create'">
                                    <span class="text-xs text-muted-foreground">创建后需首次登录初始化</span>
                                </template>
                                <TooltipProvider v-else-if="selectedAccount">
                                    <Tooltip>
                                        <TooltipTrigger as-child>
                                            <span
                                                class="shrink-0"
                                                :class="deleteAccountDisabled ? 'cursor-not-allowed' : ''"
                                            >
                                                <Button
                                                    type="button"
                                                    variant="ghost"
                                                    size="icon"
                                                    :disabled="deleteAccountDisabled"
                                                    aria-label="删除账户"
                                                    class="shrink-0 text-destructive hover:bg-destructive/10 hover:text-destructive"
                                                    data-testid="account-profile-delete-button"
                                                    @click="confirmDeleteAccount"
                                                >
                                                    <Trash2 class="h-4 w-4" />
                                                </Button>
                                            </span>
                                        </TooltipTrigger>
                                        <TooltipContent class="text-xs">
                                            {{ deleteAccountTooltip }}
                                        </TooltipContent>
                                    </Tooltip>
                                </TooltipProvider>
                            </div>
                            <div class="flex shrink-0 items-center gap-2">
                                <TooltipButton
                                    v-if="drawerMode === 'create'"
                                    :disabled="savingAccount"
                                    size="icon"
                                    label="创建账户"
                                    data-testid="account-create-submit"
                                    @click="createAccount"
                                >
                                    <Plus class="h-4 w-4" />
                                </TooltipButton>
                                <TooltipButton
                                    v-else
                                    :disabled="savingAccount"
                                    size="icon"
                                    label="保存更改"
                                    data-testid="account-save-submit"
                                    @click="saveAccount"
                                >
                                    <Save class="h-4 w-4" />
                                </TooltipButton>
                            </div>
                        </div>
                    </aside>
                </div>
            </Transition>
        </Teleport>

        <Dialog :open="mcpTokenCreateDialogOpen" @update:open="value => mcpTokenCreateDialogOpen = value">
            <DialogContent :show-close="false" class="max-w-md">
                <div data-testid="account-mcp-token-create-dialog" class="grid gap-4 sm:gap-2">
                    <DialogHeaderRow test-id="account-mcp-token-form" :icon="KeyRound" title="MCP Token" description="为该账户创建新的 MCP 访问凭据" />
                    <div data-testid="account-mcp-token-form-body" class="grid gap-3 sm:grid-cols-2 sm:border-y sm:border-border/60 sm:py-2">
                        <label class="space-y-2 text-sm font-medium sm:col-span-2" for="account-mcp-token-name">
                            <span>名称</span>
                            <Input
                                id="account-mcp-token-name"
                                v-model="mcpTokenForm.name"
                                maxlength="80"
                                autocomplete="off"
                                placeholder="例如：生产自动化"
                                data-testid="account-mcp-token-name"
                                class="app-control-panel sm:h-8"
                            />
                        </label>
                        <div class="space-y-2 text-sm font-medium">
                            <label for="account-mcp-token-permission">权限级别</label>
                            <Select v-model="mcpTokenForm.permissionLevel" aria-label="权限级别">
                                <SelectTrigger id="account-mcp-token-permission" class="app-control-panel h-9 bg-background text-sm sm:h-8 sm:py-0" data-testid="account-mcp-token-permission">
                                    <span>{{ formatMCPTokenPermission(mcpTokenForm.permissionLevel) }}</span>
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="read_only">只读</SelectItem>
                                    <SelectItem value="operations">可操作</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <label class="space-y-2 text-sm font-medium" for="account-mcp-token-expires-at">
                            <span>到期时间</span>
                            <Input
                                id="account-mcp-token-expires-at"
                                v-model="mcpTokenForm.expiresAt"
                                type="date"
                                data-testid="account-mcp-token-expires-at"
                                class="app-control-panel font-mono tabular-nums sm:h-8"
                            />
                        </label>
                        <p v-if="mcpTokenCreateError" class="text-sm text-destructive sm:col-span-2" data-testid="account-mcp-token-create-error">
                            {{ mcpTokenCreateError }}
                        </p>
                    </div>
                    <DialogFooter>
                        <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="issuingMCPToken" @click="mcpTokenCreateDialogOpen = false">取消</Button>
                        <Button class="sm:h-8 sm:px-3 sm:py-0" :disabled="issuingMCPToken" data-testid="account-mcp-token-issue" @click="issueMCPToken">
                            <Loader2 v-if="issuingMCPToken" class="h-4 w-4 animate-spin" />
                            创建 Token
                        </Button>
                    </DialogFooter>
                </div>
            </DialogContent>
        </Dialog>

        <Dialog :open="mcpTokenRevealDialogOpen" @update:open="closeMCPTokenRevealDialog">
            <DialogContent class="max-w-md">
                <div data-testid="account-mcp-token-reveal-dialog">
                    <DialogHeader class="sm:border-b sm:pb-4">
                        <DialogTitle>MCP Token 已创建</DialogTitle>
                        <DialogDescription>请立即保存此 Token。关闭后将无法再次查看。</DialogDescription>
                    </DialogHeader>
                    <div class="mt-4 flex items-center gap-2">
                        <label for="account-mcp-token-plaintext" class="sr-only">MCP Token</label>
                        <Input
                            id="account-mcp-token-plaintext"
                            :model-value="issuedMCPTokenPlaintext"
                            readonly
                            class="h-9 min-w-0 font-mono text-xs"
                            data-testid="account-mcp-token-plaintext"
                        />
                        <TooltipButton
                            label="复制 MCP Token"
                            variant="outline"
                            size="icon"
                            class="h-9 w-9 shrink-0"
                            data-testid="account-mcp-token-copy"
                            @click="copyIssuedMCPToken"
                        >
                            <Copy class="h-4 w-4" />
                        </TooltipButton>
                    </div>
                    <DialogFooter class="mt-5 sm:border-t sm:pt-4">
                        <Button data-testid="account-mcp-token-reveal-close" @click="closeMCPTokenRevealDialog(false)">关闭</Button>
                    </DialogFooter>
                </div>
            </DialogContent>
        </Dialog>

        <Dialog
            :open="mcpTokenDetailDialogOpen"
            @update:open="value => {
                mcpTokenDetailDialogOpen = value;
                if (!value) selectedMCPToken = null;
            }"
        >
            <DialogContent class="max-w-md">
                <div v-if="selectedMCPToken" data-testid="account-mcp-token-detail-dialog">
                    <DialogHeader class="sm:border-b sm:pb-4">
                        <DialogTitle>MCP Token 详情</DialogTitle>
                        <DialogDescription>查看此访问凭据的安全元数据。</DialogDescription>
                    </DialogHeader>
                    <div class="mt-4 space-y-2 text-sm">
                        <div class="grid min-h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3 py-2">
                            <span class="text-muted-foreground">名称</span>
                            <span class="truncate text-right font-medium">{{ selectedMCPToken.name }}</span>
                        </div>
                        <div class="grid min-h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3 py-2">
                            <span class="text-muted-foreground">安全前缀</span>
                            <span class="truncate text-right font-mono text-xs">{{ selectedMCPToken.prefix || '无' }}</span>
                        </div>
                        <div class="grid min-h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3 py-2">
                            <span class="text-muted-foreground">权限级别</span>
                            <span class="truncate text-right">{{ formatMCPTokenPermission(selectedMCPToken.permissionLevel) }}</span>
                        </div>
                        <div class="grid min-h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3 py-2">
                            <span class="text-muted-foreground">到期状态</span>
                            <span class="truncate text-right">{{ formatMCPTokenExpiry(selectedMCPToken) }}</span>
                        </div>
                        <div class="grid min-h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3 py-2">
                            <span class="text-muted-foreground">最近使用</span>
                            <span class="truncate text-right">{{ formatDateTime(selectedMCPToken.lastUsedAt, '从未使用') }}</span>
                        </div>
                    </div>
                </div>
            </DialogContent>
        </Dialog>

        <Dialog
            :open="mcpTokenRevokeDialogOpen"
            @update:open="value => {
                mcpTokenRevokeDialogOpen = value;
                if (!value) mcpTokenToRevoke = null;
            }"
        >
            <DialogContent class="max-w-md">
                <div v-if="mcpTokenToRevoke" data-testid="account-mcp-token-revoke-dialog">
                    <DialogHeader class="sm:border-b sm:pb-4">
                        <DialogTitle class="flex items-center gap-2 text-destructive">
                            <Ban class="h-4 w-4" />
                            撤销 MCP Token
                        </DialogTitle>
                        <DialogDescription>撤销“{{ mcpTokenToRevoke.name }}”后，该 Token 将立即失效且无法恢复。</DialogDescription>
                    </DialogHeader>
                    <DialogFooter class="mt-5 sm:border-t sm:pt-4">
                        <Button variant="outline" :disabled="revokingMCPToken" @click="mcpTokenRevokeDialogOpen = false">取消</Button>
                        <Button variant="destructive" :disabled="revokingMCPToken" data-testid="account-mcp-token-revoke-confirm" @click="revokeMCPToken">
                            <Loader2 v-if="revokingMCPToken" class="h-4 w-4 animate-spin" />
                            确认撤销
                        </Button>
                    </DialogFooter>
                </div>
            </DialogContent>
        </Dialog>

        <Dialog :open="sessionDetailOpen" @update:open="value => sessionDetailOpen = value">
            <DialogContent class="max-w-md">
                <div v-if="selectedSession" data-testid="account-session-detail-dialog">
                    <DialogHeader>
                        <DialogTitle>会话详情</DialogTitle>
                        <DialogDescription>
                            查看该后台账户会话的设备、网络和状态信息。
                        </DialogDescription>
                    </DialogHeader>
                    <div class="mt-4 space-y-2 text-sm">
                        <div class="grid min-h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3 py-2">
                            <span class="text-muted-foreground">会话状态</span>
                            <span class="truncate text-right">{{ isOnlineSession(selectedSession) ? '在线' : '离线' }}</span>
                        </div>
                        <div class="grid min-h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3 py-2">
                            <span class="text-muted-foreground">最近活跃</span>
                            <span class="truncate text-right">{{ selectedSession.lastHeartbeatAt }}</span>
                        </div>
                        <div class="grid min-h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3 py-2">
                            <span class="text-muted-foreground">来源 IP</span>
                            <IPLocationText
                                :ip="selectedSession.ip"
                                :location="selectedSession.location"
                                :carrier="selectedSession.carrier"
                                empty-text="无"
                                location-only
                                class="justify-self-end text-right font-sans text-sm font-medium !text-foreground !bg-transparent"
                            />
                        </div>
                        <div class="grid min-h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3 py-2">
                            <span class="text-muted-foreground">设备信息</span>
                            <span class="truncate text-right">{{ selectedSession.deviceInfo || selectedSession.deviceId || '未知设备' }}</span>
                        </div>
                        <div class="grid min-h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3 py-2">
                            <span class="text-muted-foreground">浏览器</span>
                            <span class="truncate text-right">{{ selectedSession.userAgent || '无' }}</span>
                        </div>
                        <div class="grid min-h-8 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3 py-2">
                            <span class="text-muted-foreground">会话 ID</span>
                            <span class="truncate text-right font-mono text-xs">{{ selectedSession.id }}</span>
                        </div>
                    </div>
                </div>
            </DialogContent>
        </Dialog>

        <Dialog :open="resetPasswordDialogOpen" @update:open="value => resetPasswordDialogOpen = value">
            <DialogContent :show-close="false" class="max-w-md">
                <div data-testid="account-reset-password-dialog">
                    <DialogHeaderRow test-id="account-reset-password" :icon="LockKeyhole" title="重置密码" description="为该账户设置新的登录密码" />
                    <div class="mt-4 space-y-3">
                        <div class="space-y-2">
                            <div class="flex items-center justify-between gap-3">
                                <label class="shrink-0 whitespace-nowrap text-sm font-medium" for="account-reset-password-input">新密码</label>
                                <span class="text-xs text-muted-foreground">
                                    <span class="sm:hidden">{{ accountPasswordPolicyHintShort }}</span>
                                    <span class="hidden sm:inline">{{ accountPasswordPolicyHint }}</span>
                                </span>
                            </div>
                            <Input
                                id="account-reset-password-input"
                                v-model="resetPasswordValue"
                                type="password"
                                autocomplete="new-password"
                                :maxlength="accountPasswordMaxLength"
                                data-testid="account-reset-password-input"
                                class="app-control-panel sm:h-8"
                            />
                        </div>
                        <div class="space-y-2">
                            <label class="text-sm font-medium" for="account-reset-password-confirm">确认密码</label>
                            <Input
                                id="account-reset-password-confirm"
                                v-model="resetPasswordConfirm"
                                type="password"
                                autocomplete="new-password"
                                :maxlength="accountPasswordMaxLength"
                                data-testid="account-reset-password-confirm"
                                class="app-control-panel sm:h-8"
                            />
                        </div>
                        <p v-if="resetPasswordError" class="text-sm text-destructive">{{ resetPasswordError }}</p>
                    </div>
                    <DialogFooter class="mt-5">
                        <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="resetPasswordDialogOpen = false">取消</Button>
                        <Button
                            class="sm:h-8 sm:px-3 sm:py-0"
                            :disabled="resettingPassword"
                            data-testid="account-reset-password-submit"
                            @click="submitResetPassword"
                        >
                            确认重置
                        </Button>
                    </DialogFooter>
                </div>
            </DialogContent>
        </Dialog>

        <!-- 删除确认弹窗 -->
        <ConfirmDeleteDialog
            :open="deleteDialogOpen"
            :object-name="selectedAccount?.username ?? ''"
            object-label="账户"
            :is-processing="deletingAccountId !== ''"
            @update:open="v => deleteDialogOpen = v"
            @confirm="doDeleteAccount"
        />
    </div>
</template>

<style scoped>
.account-drawer-enter-active,
.account-drawer-leave-active {
    transition: opacity 0.25s ease;
}

.account-drawer-enter-from,
.account-drawer-leave-to {
    opacity: 0;
}

.account-drawer-enter-active aside,
.account-drawer-leave-active aside {
    transition: transform 0.25s cubic-bezier(0.4, 0, 0.2, 1);
}

.account-drawer-enter-from aside,
.account-drawer-leave-to aside {
    transform: translateX(100%);
}

.account-drawer-enter-active > button,
.account-drawer-leave-active > button {
    transition: opacity 0.2s ease;
}

.account-drawer-enter-from > button,
.account-drawer-leave-to > button {
    opacity: 0;
}

.account-detail-tabs-list :deep(.hexlm-tabs-indicator) {
    inset-block-start: 0.5rem;
}
</style>
