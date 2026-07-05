<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import {
    Activity,
    Ban,
    Eye,
    FileClock,
    KeyRound,
    LockKeyhole,
    Mail,
    MonitorUp,
    Plus,
    Trash2,
    UserCog,
    X,
} from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import { Separator } from '@/components/ui/separator';
import api from '@/lib/axios';
import { cn } from '@/lib/utils';

type AccountRole = 'super_admin' | 'admin' | 'auditor' | 'readonly_ops';
type AccountStatus = 'enabled' | 'disabled' | 'locked' | 'pending';
type EmailState = 'verified' | 'pending' | 'missing';
type DetailTab = 'profile' | 'security' | 'sessions' | 'audit';

interface AccountAvatar {
    seed: string;
    color: string;
    initials: string;
}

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
    avatar?: AccountAvatar;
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
    avatar?: Partial<AccountAvatar>;
}

interface SystemAccountListResponse {
    total: number;
    items: SystemAccountResponse[];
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
const drawerMode = ref<'create' | 'detail' | null>(null);
const activeDetailTab = ref<DetailTab>('profile');
const forcePasswordChange = ref(true);

const roleMeta: Record<AccountRole, RoleMeta> = {
    super_admin: {
        label: '超级管理员',
        description: '拥有系统设置、账户、支付、数据和安全配置的完整控制权。',
    },
    admin: {
        label: '管理员',
        description: '负责日常运营管理，可管理大多数业务配置但不能修改超级管理员。',
    },
    auditor: {
        label: '审计员',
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

const fallbackAccounts: AdminAccount[] = [
    {
        id: 'admin',
        username: 'admin',
        displayName: '系统管理员',
        email: 'admin@hexlm.local',
        role: 'super_admin',
        status: 'enabled',
        emailState: 'verified',
        activeSessions: 2,
        createdAt: '2026-05-31 10:18',
        lastLoginAt: '2026-07-05 01:48',
        lastChangedAt: '2026-07-04 23:16',
        twoFactorEnabled: true,
        passwordState: '正常',
        failedLoginCount: 0,
        lockedReason: '无',
        lastSuccessLogin: '2026-07-05 01:48 / 127.0.0.1',
        lastFailedLogin: '2026-07-03 21:10 / 10.0.0.8',
        note: '系统主控账户，仅用于核心配置变更。',
        avatar: { seed: 'admin', color: '#2563eb', initials: '系' },
    },
    {
        id: 'auditor',
        username: 'audit',
        displayName: '审计员',
        email: 'audit@hexlm.local',
        role: 'auditor',
        status: 'enabled',
        emailState: 'pending',
        activeSessions: 1,
        createdAt: '2026-06-12 14:05',
        lastLoginAt: '2026-07-04 20:24',
        lastChangedAt: '2026-07-01 09:30',
        twoFactorEnabled: false,
        passwordState: '首次登录后已修改',
        failedLoginCount: 1,
        lockedReason: '无',
        lastSuccessLogin: '2026-07-04 20:24 / 10.0.0.21',
        lastFailedLogin: '2026-07-02 08:41 / 10.0.0.21',
        note: '只读审计账户，用于检查操作日志和资金变动。',
        avatar: { seed: 'auditor', color: '#059669', initials: '审' },
    },
    {
        id: 'ops',
        username: 'ops-readonly',
        displayName: '只读运维',
        email: '',
        role: 'readonly_ops',
        status: 'locked',
        emailState: 'missing',
        activeSessions: 0,
        createdAt: '2026-06-20 09:42',
        lastLoginAt: '从未登录',
        lastChangedAt: '2026-07-05 00:12',
        twoFactorEnabled: false,
        passwordState: '需要重置',
        failedLoginCount: 5,
        lockedReason: '连续登录失败触发安全锁定',
        lastSuccessLogin: '无',
        lastFailedLogin: '2026-07-05 00:12 / 10.0.0.32',
        note: '临时运维观察账户，当前因失败登录被锁定。',
        avatar: { seed: 'ops', color: '#ca8a04', initials: '只' },
    },
];

const accounts = ref<AdminAccount[]>([...fallbackAccounts]);

const detailTabs: Array<{ key: DetailTab; label: string; icon: typeof UserCog }> = [
    { key: 'profile', label: '信息', icon: UserCog },
    { key: 'security', label: '安全', icon: LockKeyhole },
    { key: 'sessions', label: '会话', icon: MonitorUp },
    { key: 'audit', label: '审计', icon: FileClock },
];

const filteredAccounts = computed(() => {
    const keyword = searchKeyword.value.trim().toLowerCase();
    return accounts.value.filter((account) => {
        const matchesKeyword = keyword.length === 0
            || account.username.toLowerCase().includes(keyword)
            || account.displayName.toLowerCase().includes(keyword)
            || account.email.toLowerCase().includes(keyword);
        const matchesStatus = statusFilter.value === 'all' || account.status === statusFilter.value;
        const matchesRole = roleFilter.value === 'all' || account.role === roleFilter.value;
        return matchesKeyword && matchesStatus && matchesRole;
    });
});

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

const normalizeAvatar = (avatar: Partial<AccountAvatar> | undefined, username: string): AccountAvatar => {
    const initials = avatar?.initials?.trim() || username.trim().slice(0, 1).toUpperCase() || '?';
    return {
        seed: avatar?.seed?.trim() || username || 'admin-account',
        color: avatar?.color?.trim() || '#64748b',
        initials,
    };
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
        avatar: normalizeAvatar(account.avatar, username),
    };
};

const loadAccounts = async () => {
    try {
        const response = await api.get<SystemAccountListResponse>('system/accounts');
        if (Array.isArray(response.data.items)) {
            accounts.value = response.data.items.map(normalizeAccount);
        }
    } catch {
        accounts.value = [...fallbackAccounts];
    }
};

const openCreateDrawer = () => {
    drawerMode.value = 'create';
    selectedAccount.value = null;
    activeDetailTab.value = 'profile';
    forcePasswordChange.value = true;
};

const openDetailDrawer = (account: AdminAccount, tab: DetailTab = 'profile') => {
    selectedAccount.value = account;
    drawerMode.value = 'detail';
    activeDetailTab.value = tab;
};

const closeDrawer = () => {
    drawerMode.value = null;
    selectedAccount.value = null;
};

onMounted(loadAccounts);
</script>

<template>
    <div class="flex min-w-0 flex-1 flex-col gap-4 p-2" data-testid="account-management-page">
        <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
            <div class="min-w-0">
                <h2 class="text-base font-semibold leading-6">账户管理</h2>
                <p class="text-xs text-muted-foreground">管理后台账户、权限、安全状态、会话和审计入口</p>
            </div>
            <Button
                class="h-8 gap-2"
                data-testid="account-management-create-button"
                @click="openCreateDrawer"
            >
                <Plus class="h-4 w-4" />
                新建账户
            </Button>
        </div>

        <div class="grid gap-2 md:grid-cols-[minmax(180px,1fr)_140px_150px]">
            <Input
                v-model="searchKeyword"
                placeholder="搜索用户名、显示名、邮箱"
                class="h-8"
                data-testid="account-management-search"
            />
            <select
                v-model="statusFilter"
                class="h-8 rounded-md border border-input bg-background px-3 text-sm shadow-sm focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                data-testid="account-management-status-filter"
            >
                <option value="all">全部状态</option>
                <option value="enabled">启用</option>
                <option value="disabled">禁用</option>
                <option value="locked">锁定</option>
                <option value="pending">待初始化</option>
            </select>
            <select
                v-model="roleFilter"
                class="h-8 rounded-md border border-input bg-background px-3 text-sm shadow-sm focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                data-testid="account-management-role-filter"
            >
                <option value="all">全部角色</option>
                <option value="super_admin">超级管理员</option>
                <option value="admin">管理员</option>
                <option value="auditor">审计员</option>
                <option value="readonly_ops">只读运维</option>
            </select>
        </div>

        <div class="overflow-hidden rounded-lg border border-border/70 bg-background/60" data-testid="account-management-table">
            <div class="hidden grid-cols-[minmax(220px,1.35fr)_120px_92px_80px_110px_130px_170px] gap-3 border-b border-border/70 bg-muted/40 px-4 py-2 text-xs font-medium text-muted-foreground xl:grid">
                <span>账户</span>
                <span>角色</span>
                <span>状态</span>
                <span>会话</span>
                <span>创建日期</span>
                <span>最后登录</span>
                <span class="text-right">操作</span>
            </div>

            <div v-if="filteredAccounts.length === 0" class="flex min-h-[180px] items-center justify-center px-4 py-10 text-sm text-muted-foreground">
                没有匹配的后台账户
            </div>

            <div
                v-for="account in filteredAccounts"
                :key="account.id"
                :data-testid="`account-row-${account.id}`"
                class="grid gap-3 border-b border-border/60 px-4 py-3 last:border-b-0 xl:grid-cols-[minmax(220px,1.35fr)_120px_92px_80px_110px_130px_170px] xl:items-center"
            >
                <button
                    type="button"
                    class="flex min-w-0 items-center gap-3 text-left"
                    @click="openDetailDrawer(account)"
                >
                    <span
                        class="flex h-9 w-9 shrink-0 items-center justify-center rounded-md border border-border/70 text-xs font-semibold text-white shadow-sm"
                        :style="{ backgroundColor: account.avatar?.color ?? '#64748b' }"
                        :data-testid="`account-avatar-${account.id}`"
                    >
                        {{ account.avatar?.initials || account.displayName.slice(0, 1) }}
                    </span>
                    <span class="min-w-0">
                        <span class="block truncate text-sm font-medium">{{ account.displayName }}</span>
                        <span class="block truncate text-xs text-muted-foreground">{{ account.username }} · {{ account.email || '未设置邮箱' }}</span>
                    </span>
                </button>

                <div>
                    <Badge variant="outline" class="h-5 text-[10px]">{{ roleMeta[account.role].label }}</Badge>
                </div>
                <div>
                    <Badge :class="cn('h-5 text-[10px]', statusMeta[account.status].class)">{{ statusMeta[account.status].label }}</Badge>
                </div>
                <div class="text-sm text-foreground">{{ account.activeSessions }}</div>
                <div class="text-xs text-muted-foreground">{{ account.createdAt }}</div>
                <div class="text-xs text-muted-foreground">{{ account.lastLoginAt }}</div>
                <div class="flex items-center gap-1 xl:justify-end">
                    <Button
                        variant="ghost"
                        size="icon"
                        tooltip="查看账户详情"
                        :data-testid="`account-row-action-${account.id}-detail`"
                        @click="openDetailDrawer(account)"
                    >
                        <Eye class="h-4 w-4" />
                    </Button>
                    <Button
                        variant="ghost"
                        size="icon"
                        tooltip="安全状态"
                        :data-testid="`account-row-action-${account.id}-security`"
                        @click="openDetailDrawer(account, 'security')"
                    >
                        <LockKeyhole class="h-4 w-4" />
                    </Button>
                    <Button
                        variant="ghost"
                        size="icon"
                        :tooltip="account.status === 'enabled' ? '禁用账户' : '启用账户'"
                    >
                        <Ban class="h-4 w-4" />
                    </Button>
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
                                    {{ drawerMode === 'create' ? '新建账户' : `账户详情 · ${selectedAccount?.displayName ?? ''}` }}
                                </span>
                            </div>
                            <Button variant="ghost" size="icon" tooltip="关闭" @click="closeDrawer">
                                <X class="h-4 w-4" />
                            </Button>
                        </div>

                        <div class="flex-1 overflow-y-auto" data-testid="account-management-drawer-content">
                            <div v-if="drawerMode === 'create'" class="p-5">
                    <div class="grid gap-4 md:grid-cols-2">
                        <label class="space-y-1.5 text-sm font-medium">
                            <span>用户名</span>
                            <Input data-testid="account-create-username" placeholder="login_name" />
                        </label>
                        <label class="space-y-1.5 text-sm font-medium">
                            <span>显示名</span>
                            <Input data-testid="account-create-display-name" placeholder="例如：财务管理员" />
                        </label>
                        <label class="space-y-1.5 text-sm font-medium md:col-span-2">
                            <span>邮箱</span>
                            <Input data-testid="account-create-email" placeholder="name@example.com" />
                        </label>
                        <label class="space-y-1.5 text-sm font-medium">
                            <span>初始角色</span>
                            <select data-testid="account-create-role" class="h-9 w-full rounded-md border border-input bg-background px-3 text-sm shadow-sm">
                                <option value="admin">管理员</option>
                                <option value="auditor">审计员</option>
                                <option value="readonly_ops">只读运维</option>
                            </select>
                        </label>
                        <label class="space-y-1.5 text-sm font-medium">
                            <span>初始状态</span>
                            <select data-testid="account-create-status" class="h-9 w-full rounded-md border border-input bg-background px-3 text-sm shadow-sm">
                                <option value="enabled">启用</option>
                                <option value="disabled">禁用</option>
                                <option value="pending">待初始化</option>
                            </select>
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
                            <Textarea data-testid="account-create-note" placeholder="内部维护说明，例如：临时运维账号，到期禁用" />
                        </label>
                    </div>

                    <div class="mt-5 rounded-md border border-amber-500/20 bg-amber-500/10 p-3 text-xs text-amber-700">
                        创建账户、修改角色和启禁状态属于敏感操作，后续接入后需要二次确认并写入审计日志。
                    </div>
                </div>

                            <div v-else-if="selectedAccount" class="flex min-h-full flex-col">
                    <div class="grid grid-cols-4 gap-1 border-b border-border/70 px-4 py-2" data-testid="account-detail-tabs">
                        <button
                            v-for="tab in detailTabs"
                            :key="tab.key"
                            type="button"
                            :data-testid="`account-detail-tab-${tab.key}`"
                            class="flex h-8 w-full items-center justify-center gap-1.5 rounded-md px-2 text-sm font-medium transition-colors"
                            :class="activeDetailTab === tab.key ? 'bg-primary/10 text-primary' : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground'"
                            @click="activeDetailTab = tab.key"
                        >
                            <component :is="tab.icon" class="h-3.5 w-3.5" />
                            {{ tab.label }}
                        </button>
                    </div>

                    <div class="flex-1 overflow-y-auto p-5">
                        <div v-if="activeDetailTab === 'profile'" class="space-y-4" data-testid="account-detail-profile">
                            <div class="space-y-2" data-testid="account-profile-summary">
                                <div class="flex items-center gap-2">
                                    <div
                                        class="grid h-8 min-w-0 flex-1 grid-cols-[88px_minmax(0,1fr)] items-center gap-3 rounded-md border border-border/70 px-3"
                                        data-testid="account-profile-summary-username"
                                    >
                                        <p class="text-xs text-muted-foreground">用户名</p>
                                        <p class="truncate text-right text-sm font-medium">{{ selectedAccount.username }}</p>
                                    </div>
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="icon"
                                        tooltip="删除账户"
                                        title="删除账户"
                                        aria-label="删除账户"
                                        class="h-8 w-8 shrink-0 text-destructive hover:bg-destructive/10 hover:text-destructive"
                                        data-testid="account-profile-delete-button"
                                    >
                                        <Trash2 class="h-4 w-4" />
                                    </Button>
                                </div>
                            </div>
                            <div class="grid gap-4 md:grid-cols-2">
                                <label class="space-y-1.5 text-sm font-medium">
                                    <span>显示名</span>
                                    <Input :model-value="selectedAccount.displayName" class="h-8" />
                                </label>
                                <label class="space-y-1.5 text-sm font-medium" data-testid="account-profile-status">
                                    <span>账户状态</span>
                                    <select class="h-8 w-full rounded-md border border-input bg-background px-3 text-sm shadow-sm" :value="selectedAccount.status">
                                        <option value="enabled">启用</option>
                                        <option value="disabled">禁用</option>
                                        <option value="locked">锁定</option>
                                        <option value="pending">待初始化</option>
                                    </select>
                                </label>
                                <label class="space-y-1.5 text-sm font-medium" data-testid="account-profile-email">
                                    <span>邮箱设置</span>
                                    <Input :model-value="selectedAccount.email" placeholder="未设置邮箱" class="h-8" />
                                </label>
                                <label class="space-y-1.5 text-sm font-medium" data-testid="account-profile-role">
                                    <span>权限角色</span>
                                    <select class="h-8 w-full rounded-md border border-input bg-background px-3 text-sm shadow-sm" :value="selectedAccount.role">
                                        <option value="super_admin">超级管理员</option>
                                        <option value="admin">管理员</option>
                                        <option value="auditor">审计员</option>
                                        <option value="readonly_ops">只读运维</option>
                                    </select>
                                </label>
                                <label class="space-y-1.5 text-sm font-medium md:col-span-2" data-testid="account-profile-note">
                                    <span>备注</span>
                                    <Textarea :model-value="selectedAccount.note" />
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
                            <div class="grid gap-2 sm:grid-cols-2">
                                <Button variant="outline" class="h-8 justify-start gap-2"><KeyRound class="h-4 w-4" />重置密码</Button>
                                <Button variant="outline" class="h-8 justify-start gap-2"><LockKeyhole class="h-4 w-4" />强制下次登录改密</Button>
                                <Button variant="outline" class="h-8 justify-start gap-2"><Activity class="h-4 w-4" />解除安全锁定</Button>
                                <Button variant="outline" class="h-8 justify-start gap-2"><Mail class="h-4 w-4" />发送验证邮件</Button>
                            </div>
                            <div class="rounded-md border border-border/70 p-3 text-xs text-muted-foreground">
                                最近成功登录：{{ selectedAccount.lastSuccessLogin }}<br>
                                最近失败登录：{{ selectedAccount.lastFailedLogin }}
                            </div>
                        </div>

                        <div v-else-if="activeDetailTab === 'sessions'" class="space-y-4" data-testid="account-detail-sessions">
                            <div class="flex items-center justify-between gap-3">
                                <div>
                                    <p class="text-sm font-medium">活跃会话</p>
                                    <p class="text-xs text-muted-foreground">当前 {{ selectedAccount.activeSessions }} 个会话在线</p>
                                </div>
                                <Button variant="outline" class="gap-2"><Ban class="h-4 w-4" />注销全部会话</Button>
                            </div>
                            <div class="rounded-md border border-border/70">
                                <div class="grid grid-cols-[1fr_120px_120px] gap-2 border-b border-border/70 px-3 py-2 text-xs text-muted-foreground">
                                    <span>设备 / 浏览器</span>
                                    <span>最近活跃</span>
                                    <span>来源 IP</span>
                                </div>
                                <div class="grid grid-cols-[1fr_120px_120px] gap-2 px-3 py-3 text-sm">
                                    <span>Chrome / Windows</span>
                                    <span>2 分钟前</span>
                                    <span>127.0.0.1</span>
                                </div>
                            </div>
                        </div>

                        <div v-else class="space-y-4" data-testid="account-detail-audit">
                            <div class="rounded-md border border-border/70 p-3">
                                <p class="text-sm font-medium">最近操作摘要</p>
                                <p class="mt-1 text-xs text-muted-foreground">角色更新、登录成功、邮箱状态变更、会话注销等敏感动作会写入操作日志。</p>
                            </div>
                            <div class="space-y-2 text-sm">
                                <div class="rounded-md bg-muted/30 px-3 py-2">2026-07-05 01:48 登录成功</div>
                                <div class="rounded-md bg-muted/30 px-3 py-2">2026-07-04 23:16 更新账户备注</div>
                            </div>
                            <Button variant="outline" class="gap-2"><FileClock class="h-4 w-4" />查看完整操作日志</Button>
                        </div>
                    </div>
                </div>
                        </div>

                        <div
                            class="flex h-14 shrink-0 items-center justify-between gap-3 border-t border-border px-4"
                            data-testid="account-management-drawer-footer"
                        >
                            <div class="min-w-0 text-xs text-muted-foreground">
                                <template v-if="drawerMode === 'create'">
                                    创建后需首次登录初始化
                                </template>
                                <template v-else-if="selectedAccount">
                                    <span class="font-medium text-foreground">{{ roleMeta[selectedAccount.role].label }}</span>
                                    <span class="mx-1">·</span>
                                    {{ statusMeta[selectedAccount.status].label }}
                                </template>
                            </div>
                            <div class="flex shrink-0 items-center gap-2">
                                <Button variant="outline" @click="closeDrawer">
                                    取消
                                </Button>
                                <Button v-if="drawerMode === 'create'">
                                    创建账户
                                </Button>
                                <Button v-else>
                                    保存更改
                                </Button>
                            </div>
                        </div>
                    </aside>
                </div>
            </Transition>
        </Teleport>
    </div>
</template>

<style scoped>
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
</style>
