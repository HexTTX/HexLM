/******************************************************************************
 *  File: frontend/src/views/license/UserList.vue
 *  Description: Vue component UserList for UserList, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

﻿<script setup lang="ts">
import { ref, computed, nextTick, onMounted, onUnmounted, watch, type Component } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Card, CardContent } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import {
    Users, Eye, Ban,
    Clock,
    ChevronLeft, ChevronRight,
    Trash2, EyeOff, Check, AlertTriangle,
    Snowflake, Loader2, RefreshCw
} from 'lucide-vue-next';
import { useToast } from '@/composables/useToast';
import { useClipboard } from '@vueuse/core';
import { validateEmail } from '@/utils/validators';
import { generateAccountPassword, validateAccountPassword } from '@/utils/passwordPolicy';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import BatchConfirmDialog from '@/components/BatchConfirmDialog.vue';
import UserBalanceAdjustDialog from './components/UserBalanceAdjustDialog.vue';
import UserCreateDialog from './components/UserCreateDialog.vue';
import UserDetailDialog from './components/UserDetailDialog.vue';
import UserHelpDialog from './components/UserHelpDialog.vue';
import UserListRowItem from './components/UserListRowItem.vue';
import UserListToolbar from './components/UserListToolbar.vue';
import UserResetPasswordDialog from './components/UserResetPasswordDialog.vue';
import { useAppStore } from '@/stores/app';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useUserStore } from '@/stores/user';
import { formatDateTime } from '@/utils/formatters';
import { getErrorMessage } from '@/utils/errors';
import { collectPagedCsvRows, downloadCsv } from '@/utils/pagedCsvExport';
import type { LicenseUser } from '@/types';
import { userStatusConfig } from '@/types';
import api from '@/lib/axios';
import { takeAdminRoutePrefetch } from '@/lib/adminRoutePrefetch';

const toast = useToast();
const appStore = useAppStore();
const licenseUserScrollbarAlignment = useScrollbarContentAlignment();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const userStore = useUserStore();

// 判断是否为代理商
const isAgent = computed(() => userStore.user?.role === 'agent');

// API 基础路径
const apiBase = computed(() => isAgent.value ? '/agent/license/users' : '/license/users');

const { copy } = useClipboard();

// 数据状态
const users = ref<LicenseUser[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const userDesktopGridContainerRef = ref<HTMLElement | null>(null);
const userDesktopGridStyle = ref<Record<string, string>>({});

// 筛选状态
const searchQuery = ref('');
type UserStatusFilter = 'all' | 'active' | 'expired' | 'banned' | 'frozen' | 'hidden';

interface UserListQueryParams {
    page?: number;
    page_size?: number;
    app_id?: string | null;
    status?: Exclude<UserStatusFilter, 'all'>;
    keyword?: string;
}

const statusFilter = ref<UserStatusFilter>('all');
const initialPrefetchAppId = !isAgent.value ? appStore.currentAppId : null;
const initialPrefetchedList = initialPrefetchAppId
    ? takeAdminRoutePrefetch('/license/users', initialPrefetchAppId)?.list
    : undefined;
const selectedUser = ref<LicenseUser | null>(null);

const syncUserDesktopGrid = () => {
    if (typeof window === 'undefined' || window.innerWidth < 1024 || !userDesktopGridContainerRef.value) {
        userDesktopGridStyle.value = {};
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="user-search-field"]');
    const statusFilters = document.querySelector<HTMLElement>('[data-testid="user-status-segmented-filters"]');
    if (!searchField || !statusFilters) {
        userDesktopGridStyle.value = {};
        return;
    }

    const listRect = userDesktopGridContainerRef.value.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = statusFilters.getBoundingClientRect();
    const controlsShareARow = Math.abs(searchRect.top - filterRect.top) <= 2;
    if (!controlsShareARow || listRect.width === 0) {
        userDesktopGridStyle.value = {};
        return;
    }

    const activityDivider = (searchRect.right + filterRect.left) / 2 - listRect.left;
    const regionWidth = 140;
    const statusWidth = 68;
    const actionsWidth = 83;
    const identityAndBenefitsWidth = activityDivider - regionWidth - statusWidth;
    const activityWidth = listRect.width - activityDivider - actionsWidth;
    if (identityAndBenefitsWidth < 360 || activityWidth < 190) {
        userDesktopGridStyle.value = {};
        return;
    }

    const identityWidth = Math.round(identityAndBenefitsWidth / 2);
    const benefitsWidth = identityAndBenefitsWidth - identityWidth;
    userDesktopGridStyle.value = {
        gridTemplateColumns: `${identityWidth}px ${regionWidth}px ${benefitsWidth}px ${statusWidth}px ${activityWidth}px ${actionsWidth}px`
    };
};

interface ConfirmAction {
    type: 'delete' | 'hide' | 'unhide' | 'active' | 'expired' | 'banned' | 'frozen' | 'unfreeze';
    label: string;
    description: string;
    color: string;
    icon: Component;
}

type ResetResult = { type: 'password' | 'code'; value: string };

type UserOverlay =
    | { kind: 'detail'; user: LicenseUser }
    | { kind: 'create' }
    | { kind: 'create-result'; username: string; password: string }
    | { kind: 'batch-confirm'; action: ConfirmAction }
    | { kind: 'help'; title: string; content: string[]; paged: boolean; currentIndex: number }
    | { kind: 'balance-adjust'; mode: 'deduct' | 'add' }
    | { kind: 'reset'; user: LicenseUser }
    | { kind: 'reset-result'; user: LicenseUser; result: ResetResult }
    | { kind: 'unbind'; user: LicenseUser }
    | { kind: 'ban'; user: LicenseUser };

const activeOverlay = ref<UserOverlay | null>(null);

// 编辑用户
const isEditMode = ref(false);
const editForm = ref({
    email: '',
    balance_time: 0,
    balance_points: 0,
    unbind_quota: 0,
    vip_level: 0
});
const isSaving = ref(false);

// 管理模式
const isManageMode = ref(false);
const selectedUserIds = ref<Set<string>>(new Set());
const isProcessing = ref(false);
const expandedMobileUserId = ref<string | null>(null);

// 创建用户弹窗
const createForm = ref({
    username: '',
    password: '',
    email: '',
    vip_level: 0,
    balance_time: 0,
    balance_points: 0
});
const isCreating = ref(false);

// 重置密码弹窗
const resetMode = ref<'direct' | 'code'>('direct');
const resetNewPassword = ref('');
const isResetting = ref(false);

// 解绑设备确认弹窗
const isUnbinding = ref(false);

// 封禁用户确认弹窗
const isBanning = ref(false);

// 扣除弹窗
const deductType = ref<'time' | 'points'>('time');
const deductAmount = ref(0);
const isDeducting = ref(false);

// 增加弹窗
const addType = ref<'time' | 'points'>('time');
const addAmount = ref(0);
const isAdding = ref(false);

const isOverlayOpen = (kind: UserOverlay['kind']) => activeOverlay.value?.kind === kind;
const createResultOverlay = computed(() => activeOverlay.value?.kind === 'create-result' ? activeOverlay.value : null);
const resetResultOverlay = computed(() => activeOverlay.value?.kind === 'reset-result' ? activeOverlay.value : null);
const resetTargetUser = computed(() => {
    const overlay = activeOverlay.value;
    return overlay?.kind === 'reset' || overlay?.kind === 'reset-result' ? overlay.user : null;
});
const batchAction = computed(() => activeOverlay.value?.kind === 'batch-confirm' ? activeOverlay.value.action : null);
const helpOverlay = computed(() => activeOverlay.value?.kind === 'help' ? activeOverlay.value : null);
const balanceOverlay = computed(() => activeOverlay.value?.kind === 'balance-adjust' ? activeOverlay.value : null);
const unbindTargetUser = computed(() => activeOverlay.value?.kind === 'unbind' ? activeOverlay.value.user : null);
const banTargetUser = computed(() => activeOverlay.value?.kind === 'ban' ? activeOverlay.value.user : null);

const isOverlayBusy = (overlay: UserOverlay) => {
    switch (overlay.kind) {
        case 'detail': return isSaving.value;
        case 'create': return isCreating.value;
        case 'batch-confirm': return isProcessing.value;
        case 'balance-adjust': return overlay.mode === 'deduct' ? isDeducting.value : isAdding.value;
        case 'reset': return isResetting.value;
        case 'unbind': return isUnbinding.value;
        case 'ban': return isBanning.value;
        default: return false;
    }
};

const closeUserOverlay = (kind?: UserOverlay['kind'], force = false) => {
    const overlay = activeOverlay.value;
    if (!overlay || (kind && overlay.kind !== kind) || (!force && isOverlayBusy(overlay))) return false;

    if (overlay.kind === 'detail') isEditMode.value = false;
    if (overlay.kind === 'create') createForm.value.password = '';
    if (overlay.kind === 'reset' || overlay.kind === 'reset-result') resetNewPassword.value = '';

    activeOverlay.value = null;
    return true;
};

const openUserOverlay = (overlay: UserOverlay) => {
    if (activeOverlay.value && !closeUserOverlay()) return false;
    activeOverlay.value = overlay;
    return true;
};

const transitionUserOverlay = (overlay: UserOverlay) => {
    activeOverlay.value = overlay;
};

const updateUserOverlayOpen = (kind: UserOverlay['kind'], open: boolean) => {
    if (!open) closeUserOverlay(kind);
};

// 生成随机密码
const generatePassword = () => {
    createForm.value.password = generateAccountPassword();
};

// 验证邮箱格式（已移至 utils/validators.ts）

// 打开创建用户弹窗
const openCreateDialog = () => {
    if (!openUserOverlay({ kind: 'create' })) return;
    createForm.value = {
        username: '',
        password: '',
        email: '',
        vip_level: 0,
        balance_time: 0,
        balance_points: 0
    };
    generatePassword();
};

// 创建用户
const handleCreateUser = async () => {
    if (!createForm.value.username.trim()) {
        toast.warning('请输入用户名');
        return;
    }
    if (!createForm.value.password.trim()) {
        toast.warning('请输入密码');
        return;
    }
    const passwordError = validateAccountPassword(createForm.value.password.trim());
    if (passwordError) {
        toast.warning(passwordError);
        return;
    }
    if (createForm.value.email) {
        const emailError = validateEmail(createForm.value.email);
        if (emailError) {
            toast.warning(emailError);
            return;
        }
    }
    if (!appStore.currentAppId) {
        toast.warning('请先选择应用');
        return;
    }

    isCreating.value = true;
    try {
        await api.post(apiBase.value, {
            app_id: appStore.currentAppId,
            username: createForm.value.username.trim(),
            password: createForm.value.password.trim(),
            email: createForm.value.email.trim(),
            vip_level: createForm.value.vip_level,
            balance_time: createForm.value.balance_time,
            balance_points: createForm.value.balance_points
        });

        const password = createForm.value.password.trim();
        const username = createForm.value.username;
        createForm.value.password = '';
        transitionUserOverlay({ kind: 'create-result', username, password });

        loadUsers();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '创建失败'));
    } finally {
        isCreating.value = false;
    }
};

const closeCreatedResult = () => {
    closeUserOverlay('create-result');
};

const handleCreatedResultOpenChange = (open: boolean) => {
    updateUserOverlayOpen('create-result', open);
};

const copyCreatedPassword = () => {
    copy(createResultOverlay.value?.password || '');
    toast.success('密码已复制');
};

// 加载用户列表
const loadUsers = async (refresh = false) => {
    const request = latestAppRequest.start();
    if (!request.appId) {
        users.value = [];
        total.value = 0;
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    const hadCachedItems = users.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        users.value = [];
        total.value = 0;
    }
    loadError.value = '';
    try {
        const params: UserListQueryParams = {
            page: page.value,
            page_size: pageSize.value,
        };
        params.app_id = request.appId;
        if (statusFilter.value !== 'all') {
            params.status = statusFilter.value;
        }
        if (searchQuery.value.trim()) {
            params.keyword = searchQuery.value.trim();
        }

        const res = await api.get(apiBase.value, { params });
        if (!request.isCurrent()) return false;
        users.value = res.data.items || [];
        total.value = res.data.total || 0;
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        loadError.value = getErrorMessage(err, '加载用户列表失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
};

const refreshUsers = async () => {
    const loaded = await loadUsers(true);
    if (loaded) {
        toast.success('用户列表已刷新');
    }
};

// 监听应用切换
watch(() => appStore.currentAppId, () => {
    page.value = 1;
    loadUsers();
});

// 创建防抖版本的加载函数
const debouncedLoadUsers = useDebounceFn(() => {
    page.value = 1;
    loadUsers();
}, 300);

// 监听筛选条件变化
watch([statusFilter, searchQuery], () => {
    debouncedLoadUsers();
});

const applyInitialPrefetchedUsers = () => {
    if (!initialPrefetchedList ||
        !initialPrefetchAppId ||
        appStore.currentAppId !== initialPrefetchAppId ||
        page.value !== 1 ||
        statusFilter.value !== 'all' ||
        searchQuery.value !== '') {
        return false;
    }

    users.value = initialPrefetchedList.items as LicenseUser[];
    total.value = initialPrefetchedList.total;
    loadError.value = '';
    loading.value = false;
    isRefreshing.value = false;
    return true;
};

// 初始加载
onMounted(() => {
    window.addEventListener('resize', syncUserDesktopGrid);
    if (!applyInitialPrefetchedUsers()) loadUsers();
    void nextTick(syncUserDesktopGrid);
});

onUnmounted(() => {
    window.removeEventListener('resize', syncUserDesktopGrid);
});

watch(users, () => {
    void nextTick(syncUserDesktopGrid);
}, { flush: 'post' });

const viewUserDetail = async (user: LicenseUser) => {
    // 从后端重新获取最新的用户数据
    try {
        const res = await api.get(`${apiBase.value}/${user.id}`);
        selectedUser.value = res.data;
        // 同时更新列表中的数据
        const idx = users.value.findIndex(u => u.id === user.id);
        if (idx !== -1) {
            users.value[idx] = res.data;
        }
    } catch {
        // 如果获取失败，使用列表中的数据
        selectedUser.value = user;
    }
    isEditMode.value = false;
    if (selectedUser.value) openUserOverlay({ kind: 'detail', user: selectedUser.value });
};

// 进入编辑模式
const enterEditMode = () => {
    if (!selectedUser.value) return;
    editForm.value = {
        email: selectedUser.value.email || '',
        balance_time: selectedUser.value.balance_time || 0,
        balance_points: selectedUser.value.balance_points || 0,
        unbind_quota: selectedUser.value.unbind_quota || 0,
        vip_level: selectedUser.value.vip_level || 0
    };
    isEditMode.value = true;
};

// 取消编辑
const cancelEdit = () => {
    isEditMode.value = false;
};

// 保存编辑
const saveEdit = async () => {
    if (!selectedUser.value) return;
    isSaving.value = true;
    try {
        await api.put(`${apiBase.value}/${selectedUser.value.id}`, {
            email: editForm.value.email || undefined,
            balance_time: editForm.value.balance_time,
            balance_points: editForm.value.balance_points,
            unbind_quota: editForm.value.unbind_quota,
            vip_level: editForm.value.vip_level
        });
        // 更新本地数据
        selectedUser.value.email = editForm.value.email;
        selectedUser.value.balance_time = editForm.value.balance_time;
        selectedUser.value.balance_points = editForm.value.balance_points;
        selectedUser.value.unbind_quota = editForm.value.unbind_quota;
        selectedUser.value.vip_level = editForm.value.vip_level;
        // 更新列表中的数据
        const idx = users.value.findIndex(u => u.id === selectedUser.value!.id);
        if (idx !== -1) {
            users.value[idx] = { ...selectedUser.value };
        }
        isEditMode.value = false;
        toast.success('用户信息已更新');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败'));
    } finally {
        isSaving.value = false;
    }
};

const openBanConfirm = (user: LicenseUser) => {
    openUserOverlay({ kind: 'ban', user });
};

const banUser = async () => {
    if (!banTargetUser.value || isBanning.value) return;
    const user = banTargetUser.value;
    const newStatus = user.status === 'banned' ? 'active' : 'banned';
    isBanning.value = true;
    try {
        await api.put(`${apiBase.value}/${user.id}`, { status: newStatus });
        user.status = newStatus;
        newStatus === 'banned' ? toast.disabled('用户已封禁') : toast.enabled('用户已解封');
        closeUserOverlay('ban', true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败'));
    } finally {
        isBanning.value = false;
    }
};

const openUnbindConfirm = (user: LicenseUser) => {
    openUserOverlay({ kind: 'unbind', user });
};

const resetDevice = async () => {
    if (!unbindTargetUser.value) return;
    const user = unbindTargetUser.value;
    isUnbinding.value = true;
    try {
        await api.post(`${apiBase.value}/${user.id}/unbind`);
        // 更新用户数据
        user.device_id = '';
        user.admin_unbind_count = (user.admin_unbind_count || 0) + 1;
        // 如果详情弹窗打开，也更新 selectedUser
        if (selectedUser.value && selectedUser.value.id === user.id) {
            selectedUser.value.device_id = '';
            selectedUser.value.admin_unbind_count = user.admin_unbind_count;
        }
        toast.success('设备已解绑');
        closeUserOverlay('unbind', true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '解绑失败'));
    } finally {
        isUnbinding.value = false;
    }
};

// 打开重置密码弹窗
const openResetDialog = (user: LicenseUser) => {
    if (!openUserOverlay({ kind: 'reset', user })) return;
    resetMode.value = 'direct';
    resetNewPassword.value = '';
    generateResetPassword();
};

// 生成重置密码
const generateResetPassword = () => {
    resetNewPassword.value = generateAccountPassword();
};

// 直接重置密码
const handleDirectReset = async () => {
    const user = resetTargetUser.value;
    if (!user) return;
    if (!resetNewPassword.value.trim()) {
        toast.warning('请输入新密码');
        return;
    }
    const passwordError = validateAccountPassword(resetNewPassword.value.trim());
    if (passwordError) {
        toast.warning(passwordError);
        return;
    }

    isResetting.value = true;
    try {
        await api.post(`${apiBase.value}/${user.id}/reset-password`, {
            new_password: resetNewPassword.value.trim()
        });
        const result: ResetResult = { type: 'password', value: resetNewPassword.value.trim() };
        resetNewPassword.value = '';
        transitionUserOverlay({ kind: 'reset-result', user, result });
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '重置失败'));
    } finally {
        isResetting.value = false;
    }
};

// 生成重置码
const handleGenerateCode = async () => {
    const user = resetTargetUser.value;
    if (!user) return;

    isResetting.value = true;
    try {
        const res = await api.post(`${apiBase.value}/${user.id}/generate-reset-code`);
        const result: ResetResult = { type: 'code', value: res.data.reset_code };
        transitionUserOverlay({ kind: 'reset-result', user, result });
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '生成失败'));
    } finally {
        isResetting.value = false;
    }
};

const handleResetResultOpenChange = (open: boolean) => {
    updateUserOverlayOpen('reset-result', open);
};

const copyResetResult = () => {
    copy(resetResultOverlay.value?.result.value || '');
    toast.success('已复制到剪贴板');
};

const closeResetResult = () => {
    closeUserOverlay('reset-result');
};

// 分页
const totalPages = computed(() => Math.ceil(total.value / pageSize.value));
const prevPage = () => {
    if (page.value > 1) {
        page.value--;
        loadUsers();
    }
};
const nextPage = () => {
    if (page.value < totalPages.value) {
        page.value++;
        loadUsers();
    }
};

// ========== 管理模式 ==========
const enterManageMode = () => {
    isManageMode.value = true;
    selectedUserIds.value.clear();
};

const exitManageMode = () => {
    isManageMode.value = false;
    selectedUserIds.value.clear();
};

const toggleSelectUser = (userId: string) => {
    if (selectedUserIds.value.has(userId)) {
        selectedUserIds.value.delete(userId);
    } else {
        selectedUserIds.value.add(userId);
    }
    // 触发响应式更新
    selectedUserIds.value = new Set(selectedUserIds.value);
};

const isUserSelected = (userId: string) => selectedUserIds.value.has(userId);

const toggleMobileUserSummary = (userId: string) => {
    expandedMobileUserId.value = expandedMobileUserId.value === userId ? null : userId;
};

const selectAll = () => {
    users.value.forEach(user => selectedUserIds.value.add(user.id));
    selectedUserIds.value = new Set(selectedUserIds.value);
};

const deselectAll = () => {
    selectedUserIds.value.clear();
    selectedUserIds.value = new Set(selectedUserIds.value);
};

const isAllSelected = computed(() => {
    return users.value.length > 0 && users.value.every(user => selectedUserIds.value.has(user.id));
});

const selectedCount = computed(() => selectedUserIds.value.size);

// ========== 确认弹窗 ==========

const actionConfigs: Record<string, ConfirmAction> = {
    delete: { type: 'delete', label: '删除', description: '删除后将无法恢复', color: 'text-red-600', icon: Trash2 },
    hide: { type: 'hide', label: '隐藏', description: '隐藏后用户将不会出现在常规列表中', color: 'text-zinc-600', icon: EyeOff },
    unhide: { type: 'unhide', label: '恢复显示', description: '恢复后用户将重新出现在列表中', color: 'text-zinc-600', icon: Eye },
    active: { type: 'active', label: '设为正常', description: '用户状态将变更为正常', color: 'text-green-600', icon: Check },
    expired: { type: 'expired', label: '设为过期', description: '用户状态将变更为已过期', color: 'text-amber-600', icon: Clock },
    banned: { type: 'banned', label: '设为封禁', description: '用户将被封禁，无法登录使用', color: 'text-red-600', icon: Ban },
    frozen: { type: 'frozen', label: '冻结', description: '用户将被冻结，登录失败但时间不流逝', color: 'text-blue-600', icon: Snowflake },
    unfreeze: { type: 'unfreeze', label: '解冻', description: '解除冻结状态，用户可正常使用', color: 'text-blue-600', icon: Snowflake }
};

const showConfirm = (actionType: string) => {
    if (selectedUserIds.value.size === 0) {
        toast.warning('请先选择用户');
        return;
    }
    const action = actionConfigs[actionType];
    if (!action) return;
    openUserOverlay({ kind: 'batch-confirm', action });
};

const executeAction = async () => {
    const action = batchAction.value;
    if (!action) return;

    const actionType = action.type;

    const actionMap: Record<string, string> = {
        delete: 'delete',
        hide: 'hide',
        unhide: 'unhide',
        active: 'unban',
        expired: 'set_expired',
        banned: 'ban',
        frozen: 'freeze',
        unfreeze: 'unfreeze'
    };

    const successMap: Record<string, string> = {
        delete: '已删除',
        hide: '已隐藏',
        unhide: '已恢复',
        active: '已设为正常',
        expired: '已设为过期',
        banned: '已封禁',
        frozen: '已冻结',
        unfreeze: '已解冻'
    };

    let completed = false;
    isProcessing.value = true;
    try {
        await api.post(`${apiBase.value}/batch`, {
            action: actionMap[actionType],
            user_ids: Array.from(selectedUserIds.value)
        });
        const message = `${successMap[actionType]} ${selectedUserIds.value.size} 个用户`;
        if (actionType === 'delete') {
            toast.deleted(message);
        } else if (actionType === 'banned' || actionType === 'hide') {
            toast.disabled(message);
        } else if (actionType === 'expired') {
            toast.expired(message);
        } else if (actionType === 'frozen') {
            toast.paused(message);
        } else {
            toast.enabled(message);
        }
        selectedUserIds.value.clear();
        loadUsers();
        completed = true;
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败'));
    } finally {
        isProcessing.value = false;
        if (completed) closeUserOverlay('batch-confirm');
    }
};

// 帮助信息
const showHelp = () => {
    openUserOverlay({
        kind: 'help',
        title: '用户档案说明',
        content: [
            '【用户状态】\n• 正常：用户可正常使用软件\n• 已过期：授权已到期，需续费\n• 已封禁：违规用户，禁止登录\n• 已冻结：暂停服务，时间不流逝\n• 已隐藏：不在常规列表显示，需切换到隐藏筛选才能查看',
            '【VIP等级】根据用户消费金额自动升级，等级越高享受更多权益。',
            '【剩余时长/点数】用户当前可用的授权余额，支持查看和手动调整。',
            '【设备绑定】显示用户当前绑定的设备ID，可执行解绑操作。'
        ],
        paged: true,
        currentIndex: 0
    });
};

const updateHelpPage = (currentIndex: number) => {
    if (activeOverlay.value?.kind !== 'help') return;
    activeOverlay.value = { ...activeOverlay.value, currentIndex };
};

// 打开扣除弹窗
const openDeductDialog = () => {
    if (selectedUserIds.value.size === 0) {
        toast.warning('请先选择用户');
        return;
    }
    if (!openUserOverlay({ kind: 'balance-adjust', mode: 'deduct' })) return;
    deductType.value = 'time';
    deductAmount.value = 0;
};

// 执行扣除
const executeDeduct = async () => {
    if (deductAmount.value <= 0) {
        toast.warning('请输入有效的扣除数量');
        return;
    }

    isDeducting.value = true;
    try {
        await api.post(`${apiBase.value}/batch`, {
            action: deductType.value === 'time' ? 'deduct_time' : 'deduct_points',
            user_ids: Array.from(selectedUserIds.value),
            value: deductAmount.value
        });
        const label = deductType.value === 'time' ? '时长' : '点数';
        toast.success(`已扣除 ${selectedUserIds.value.size} 个用户的${label}`);
        closeUserOverlay('balance-adjust', true);
        selectedUserIds.value.clear();
        loadUsers();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '扣除失败'));
    } finally {
        isDeducting.value = false;
    }
};

// 打开增加弹窗
const openAddDialog = () => {
    if (selectedUserIds.value.size === 0) {
        toast.warning('请先选择用户');
        return;
    }
    if (!openUserOverlay({ kind: 'balance-adjust', mode: 'add' })) return;
    addType.value = 'time';
    addAmount.value = 0;
};

// 执行增加
const executeAdd = async () => {
    if (addAmount.value <= 0) {
        toast.warning('请输入有效的增加数量');
        return;
    }

    isAdding.value = true;
    try {
        await api.post(`${apiBase.value}/batch`, {
            action: addType.value === 'time' ? 'add_time' : 'add_points',
            user_ids: Array.from(selectedUserIds.value),
            value: addAmount.value
        });
        const label = addType.value === 'time' ? '时长' : '点数';
        toast.success(`已增加 ${selectedUserIds.value.size} 个用户的${label}`);
        closeUserOverlay('balance-adjust', true);
        selectedUserIds.value.clear();
        loadUsers();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '增加失败'));
    } finally {
        isAdding.value = false;
    }
};

// 导出用户列表
const exportUsers = async () => {
    try {
        const params: UserListQueryParams = { app_id: appStore.currentAppId };
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value;

        const headers = ['用户名', '邮箱', 'VIP等级', '剩余时长(分钟)', '剩余点数', '状态', '设备ID', '登录次数', '注册时间', '最后登录'];
        const { rows, count } = await collectPagedCsvRows<LicenseUser>(
            async (page, pageSize) => {
                const res = await api.get(apiBase.value, { params: { ...params, page, page_size: pageSize } });
                return { items: res.data.items || [], total: res.data.total };
            },
            (user) => [
                user.username,
                user.email || '',
                user.vip_level || 0,
                user.balance_time || 0,
                user.balance_points || 0,
                userStatusConfig[user.status]?.label || user.status,
                user.device_id || '',
                user.login_count || 0,
                user.created_at ? formatDateTime(user.created_at) : '',
                user.last_login_at ? formatDateTime(user.last_login_at) : ''
            ],
        );

        downloadCsv(`用户列表_${new Date().toISOString().slice(0, 10)}.csv`, headers, rows);
        toast.success(`已导出 ${count} 条用户数据`);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '导出失败'));
    }
};
</script>

<template>
    <div data-testid="license-user-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <UserListToolbar
            v-model:search-query="searchQuery"
            v-model:status-filter="statusFilter"
            :is-manage-mode="isManageMode"
            :current-app-id="appStore.currentAppId"
            :user-count="users.length"
            :total="total"
            :selected-count="selectedCount"
            :is-all-selected="isAllSelected"
            :is-processing="isProcessing"
            :is-refreshing="isRefreshing"
            @export-users="exportUsers"
            @refresh-users="refreshUsers"
            @show-help="showHelp"
            @open-create-dialog="openCreateDialog"
            @show-confirm="showConfirm"
            @open-deduct-dialog="openDeductDialog"
            @open-add-dialog="openAddDialog"
            @enter-manage-mode="enterManageMode"
            @exit-manage-mode="exitManageMode"
            @toggle-select-all="isAllSelected ? deselectAll() : selectAll()"
        />

        <div
            :ref="licenseUserScrollbarAlignment.setScrollContainer"
            data-testid="license-user-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
        <div :ref="licenseUserScrollbarAlignment.setContentContainer" data-testid="license-user-content" class="space-y-3 md:space-y-4">
        <!-- 加载状态 -->
        <ListLoadingState v-if="loading" />

        <!-- 无应用时的空状态 -->
        <ListEmptyState v-else-if="!appStore.currentAppId" :icon="AlertTriangle" message="未找到匹配的用户，请先创建应用" compact />

        <ListErrorState
            v-else-if="loadError && users.length === 0"
            title="用户列表暂时不可用"
            :message="loadError"
            @retry="loadUsers"
        />

        <!-- 用户列表 -->
        <div v-else class="space-y-4">
            <StaleDataAlert
                v-if="loadError"
                title="当前显示的是上次成功加载的用户列表"
                :message="loadError"
                @retry="refreshUsers"
            />

            <ListEmptyState v-if="users.length === 0" :icon="Users" message="未找到匹配的用户" compact />

            <Card v-else class="app-content-panel shadow-none border-muted">
            <CardContent class="p-0">
                <div ref="userDesktopGridContainerRef" data-testid="user-desktop-grid-container" class="divide-y">
                    <UserListRowItem
                        v-for="user in users"
                        :key="user.id"
                        :user="user"
                        :is-manage-mode="isManageMode"
                        :is-selected="isUserSelected(user.id)"
                        :is-mobile-summary-expanded="expandedMobileUserId === user.id"
                        :desktop-grid-style="userDesktopGridStyle"
                        @select="toggleSelectUser"
                        @toggle-mobile-summary="toggleMobileUserSummary"
                        @view-detail="viewUserDetail"
                        @reset-password="openResetDialog"
                        @reset-device="openUnbindConfirm"
                        @toggle-ban="openBanConfirm"
                    />
                </div>
            </CardContent>
        </Card>
        </div>

        <!-- 分页 -->
        <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
            <span class="text-muted-foreground">共 {{ total }} 条记录</span>
            <div class="flex items-center space-x-2">
                <Button data-testid="user-pagination-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="prevPage">
                    <ChevronLeft class="w-4 h-4" />
                </Button>
                <span>{{ page }} / {{ totalPages }}</span>
                <Button data-testid="user-pagination-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="nextPage">
                    <ChevronRight class="w-4 h-4" />
                </Button>
            </div>
        </div>
        </div>
        </div>
    </div>

    <UserDetailDialog
        v-if="isOverlayOpen('detail')"
        :open="true"
        :is-edit-mode="isEditMode"
        v-model:edit-form="editForm"
        :user="selectedUser"
        :is-saving="isSaving"
        @update:open="updateUserOverlayOpen('detail', $event)"
        @update:is-edit-mode="$event ? enterEditMode() : cancelEdit()"
        @save="saveEdit"
    />

    <UserCreateDialog
        v-if="isOverlayOpen('create') || isOverlayOpen('create-result')"
        :create-open="isOverlayOpen('create')"
        :result-open="isOverlayOpen('create-result')"
        v-model:username="createForm.username"
        v-model:password="createForm.password"
        v-model:email="createForm.email"
        v-model:vip-level="createForm.vip_level"
        v-model:balance-time="createForm.balance_time"
        v-model:balance-points="createForm.balance_points"
        :is-creating="isCreating"
        :created-username="createResultOverlay?.username || ''"
        :created-password="createResultOverlay?.password || null"
        @update:create-open="updateUserOverlayOpen('create', $event)"
        @update:result-open="handleCreatedResultOpenChange"
        @generate-password="generatePassword"
        @create-user="handleCreateUser"
        @copy-created-password="copyCreatedPassword"
        @close-created-result="closeCreatedResult"
    />

    <BatchConfirmDialog
        v-if="isOverlayOpen('batch-confirm')"
        :open="true"
        :action="batchAction"
        :selected-count="selectedCount"
        :is-processing="isProcessing"
        object-label="个用户"
        data-test-id="user-batch-confirm"
        @update:open="updateUserOverlayOpen('batch-confirm', $event)"
        @confirm="executeAction"
    />

    <UserHelpDialog
        v-if="isOverlayOpen('help')"
        :open="true"
        :title="helpOverlay?.title || ''"
        :content="helpOverlay?.content || []"
        :paged="helpOverlay?.paged || false"
        :current-index="helpOverlay?.currentIndex || 0"
        @update:open="updateUserOverlayOpen('help', $event)"
        @update:current-index="updateHelpPage"
    />

    <UserBalanceAdjustDialog
        v-if="isOverlayOpen('balance-adjust') && balanceOverlay?.mode === 'deduct'"
        :open="true"
        mode="deduct"
        v-model:balance-type="deductType"
        v-model:amount="deductAmount"
        :selected-count="selectedCount"
        :is-processing="isDeducting"
        @update:open="updateUserOverlayOpen('balance-adjust', $event)"
        @confirm="executeDeduct"
    />

    <UserBalanceAdjustDialog
        v-if="isOverlayOpen('balance-adjust') && balanceOverlay?.mode === 'add'"
        :open="true"
        mode="add"
        v-model:balance-type="addType"
        v-model:amount="addAmount"
        :selected-count="selectedCount"
        :is-processing="isAdding"
        @update:open="updateUserOverlayOpen('balance-adjust', $event)"
        @confirm="executeAdd"
    />

    <UserResetPasswordDialog
        v-if="isOverlayOpen('reset') || isOverlayOpen('reset-result')"
        :open="isOverlayOpen('reset')"
        :result-open="isOverlayOpen('reset-result')"
        :target-user="resetTargetUser"
        v-model:mode="resetMode"
        v-model:new-password="resetNewPassword"
        :is-resetting="isResetting"
        :result="resetResultOverlay?.result || null"
        @update:open="updateUserOverlayOpen('reset', $event)"
        @update:result-open="handleResetResultOpenChange"
        @generate-password="generateResetPassword"
        @direct-reset="handleDirectReset"
        @generate-code="handleGenerateCode"
        @copy-result="copyResetResult"
        @close-result="closeResetResult"
    />

    <Dialog v-if="isOverlayOpen('unbind')" :open="true" @update:open="updateUserOverlayOpen('unbind', $event)">
        <DialogContent class="max-w-[520px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center gap-2">
                    <span class="inline-flex h-8 w-8 items-center justify-center rounded-md bg-amber-500/10 text-amber-600">
                        <RefreshCw class="h-4 w-4" />
                    </span>
                    解绑设备确认
                </DialogTitle>
                <DialogDescription class="sr-only">
                    确认是否清除授权用户当前绑定设备
                </DialogDescription>
            </DialogHeader>

            <div class="space-y-3 text-sm sm:flex sm:items-center sm:gap-6 sm:space-y-0" v-if="unbindTargetUser">
                <div data-testid="user-unbind-confirm-panel" class="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-3 text-amber-700 dark:text-amber-300 sm:flex-1 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-0 sm:text-muted-foreground">
                    <div class="flex items-start gap-2 sm:block">
                        <AlertTriangle class="mt-0.5 h-4 w-4 shrink-0" />
                        <p class="leading-6">
                            解绑后会清除当前绑定设备，用户下次登录可重新绑定新设备；本次操作会计入强制解绑次数。
                        </p>
                    </div>
                    <div class="mt-3 grid gap-2 border-t border-amber-500/20 pt-3 sm:grid-cols-3 sm:border-border/60 sm:pt-3">
                    <div class="flex items-center justify-between gap-3 sm:block">
                        <span class="text-muted-foreground">用户</span>
                        <span class="block truncate font-bold text-foreground sm:mt-1">{{ unbindTargetUser.username }}</span>
                    </div>
                    <div class="flex items-center justify-between gap-3 sm:block">
                        <span class="text-muted-foreground">当前设备</span>
                        <span class="block truncate font-mono text-xs text-foreground sm:mt-1">{{ unbindTargetUser.device_id || '未绑定' }}</span>
                    </div>
                    <div class="flex items-center justify-between gap-3 sm:block">
                        <span class="text-muted-foreground">强制解绑</span>
                        <span class="block font-bold text-orange-600 sm:mt-1">{{ unbindTargetUser.admin_unbind_count ?? 0 }} 次</span>
                    </div>
                    </div>
                </div>
                <div data-testid="user-unbind-confirm-actions" class="flex gap-2 sm:ml-auto sm:shrink-0">
                    <Button variant="outline" class="h-9" :disabled="isUnbinding" @click="closeUserOverlay('unbind')">
                        取消
                    </Button>
                    <Button class="h-9" variant="destructive" :disabled="isUnbinding" @click="resetDevice">
                        <Loader2 v-if="isUnbinding" class="mr-2 h-4 w-4 animate-spin" />
                        确认解绑
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>

    <Dialog v-if="isOverlayOpen('ban')" :open="true" @update:open="updateUserOverlayOpen('ban', $event)">
        <DialogContent class="max-w-[520px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center gap-2">
                    <span class="inline-flex h-8 w-8 items-center justify-center rounded-md bg-amber-500/10 text-amber-600">
                        <AlertTriangle class="h-4 w-4" />
                    </span>
                    {{ banTargetUser?.status === 'banned' ? '解除封禁确认' : '封禁用户确认' }}
                </DialogTitle>
                <DialogDescription class="sr-only">
                    确认是否变更授权用户登录状态
                </DialogDescription>
            </DialogHeader>

            <div v-if="banTargetUser" class="space-y-3 text-sm sm:flex sm:items-center sm:gap-6 sm:space-y-0">
                <div data-testid="user-ban-confirm-panel" class="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-3 text-amber-700 dark:text-amber-300 sm:flex-1 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-0 sm:text-muted-foreground">
                    <p class="leading-6">
                        {{ banTargetUser.status === 'banned'
                            ? '解除封禁后用户可以重新登录并继续使用现有授权。'
                            : '封禁后用户将无法继续登录，现有授权数据仍会保留。' }}
                    </p>
                    <div class="mt-3 flex items-center justify-between gap-3 border-t border-amber-500/20 pt-3 sm:border-border/60">
                        <span class="text-muted-foreground">用户</span>
                        <span class="truncate font-bold text-foreground">{{ banTargetUser.username }}</span>
                    </div>
                </div>
                <div data-testid="user-ban-confirm-actions" class="flex gap-2 sm:ml-auto sm:shrink-0">
                    <Button variant="outline" class="h-9" :disabled="isBanning" @click="closeUserOverlay('ban')">取消</Button>
                    <Button class="h-9" :variant="banTargetUser?.status === 'banned' ? 'default' : 'destructive'" :disabled="isBanning" @click="banUser">
                        <Loader2 v-if="isBanning" class="mr-2 h-4 w-4 animate-spin" />
                        {{ banTargetUser?.status === 'banned' ? '确认解封' : '确认封禁' }}
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>

<style scoped>
</style>
