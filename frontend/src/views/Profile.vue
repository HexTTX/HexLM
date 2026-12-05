/******************************************************************************
 *  File: frontend/src/views/Profile.vue
 *  Description: Vue component Profile for Profile, with script setup and template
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

<script setup lang="ts">
import { computed, ref, onMounted } from 'vue';
import { useRouter } from 'vue-router';
import QRCode from 'qrcode';
import { useAppStore } from '@/stores/app';
import { useUserStore } from '@/stores/user';
import { authApi } from '@/lib/axios';
import { markExplicitLogout, requestServerLogout } from '@/lib/session';
import { getErrorMessage } from '@/utils/errors';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { CircleHelp, Copy, KeyRound, Loader2, RefreshCw, ShieldCheck, Trash2, User as UserIcon } from 'lucide-vue-next';
import { validateEmail, validateUsername } from '@/utils/validators';
import { accountPasswordMaxLength, accountPasswordPolicyHint, validateAccountPassword } from '@/utils/passwordPolicy';
import { useToast } from '@/composables/useToast';
import {
  createPasskeyCredential,
  formatPasskeyError,
  isPasskeySupported,
  type ServerPasskeyCreationOptions,
} from '@/utils/webauthn';

interface ProfilePasskeyItem {
  id: string;
  name: string;
  transports?: string[];
  backup_eligible?: boolean;
  backup_state?: boolean;
  last_used_at?: string | null;
  created_at: string;
}

interface ProfileMfaStatus {
  totp_enabled: boolean;
  totp_enabled_at?: string | null;
  totp_last_used_at?: string | null;
  recovery_codes_remaining: number;
  passkeys: ProfilePasskeyItem[];
}

interface ProfileTotpSetup {
  secret: string;
  otpauth_uri: string;
  issuer: string;
  account_name: string;
}

const router = useRouter();
const appStore = useAppStore();
const userStore = useUserStore();
const toast = useToast();

const loading = ref(false);
const saving = ref(false);
const message = ref('');

const form = ref({
  username: '',
  email: '',
  oldPassword: '',
  newPassword: '',
  confirmPassword: ''
});

const passkeySupported = computed(() => isPasskeySupported());
const mfaLoading = ref(false);
const mfaStatus = ref<ProfileMfaStatus>({
  totp_enabled: false,
  recovery_codes_remaining: 0,
  passkeys: [],
});

const passkeyName = ref('');
const passkeyAdding = ref(false);
const passkeyDeletingId = ref('');

const totpSetup = ref<ProfileTotpSetup | null>(null);
const totpQrDataUrl = ref('');
const totpCode = ref('');
const totpBusy = ref(false);
const recoveryCodes = ref<string[]>([]);
const totpConfirmMode = ref<'disable' | 'regenerate' | null>(null);
const totpConfirmCredential = ref('');

const loadMfaStatus = async () => {
  mfaLoading.value = true;
  try {
    const res = await authApi.get<Partial<ProfileMfaStatus>>('/auth/me/mfa', { timeout: 5000 });
    mfaStatus.value = {
      totp_enabled: !!res.data?.totp_enabled,
      totp_enabled_at: res.data?.totp_enabled_at ?? null,
      totp_last_used_at: res.data?.totp_last_used_at ?? null,
      recovery_codes_remaining: typeof res.data?.recovery_codes_remaining === 'number' ? res.data.recovery_codes_remaining : 0,
      passkeys: Array.isArray(res.data?.passkeys) ? res.data.passkeys : [],
    };
  } catch (error) {
    console.error('加载登录验证方式失败', error);
  } finally {
    mfaLoading.value = false;
  }
};

const formatMfaDate = (value?: string | null) => {
  if (!value) return '尚未使用';
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${parsed.getFullYear()}-${pad(parsed.getMonth() + 1)}-${pad(parsed.getDate())} ${pad(parsed.getHours())}:${pad(parsed.getMinutes())}`;
};

const copyText = async (text: string, successMessage: string) => {
  try {
    await navigator.clipboard.writeText(text);
    toast.success(successMessage);
  } catch {
    toast.error('复制失败，请手动选中复制');
  }
};

const handleAddPasskey = async () => {
  if (passkeyAdding.value) return;
  if (!passkeySupported.value) {
    toast.error('当前浏览器或非 HTTPS 环境不支持通行密钥');
    return;
  }
  passkeyAdding.value = true;
  try {
    const optRes = await authApi.post<{ challenge_id: string; public_key: ServerPasskeyCreationOptions }>(
      '/auth/me/mfa/passkeys/options',
      {},
      { timeout: 5000 },
    );
    const attestation = await createPasskeyCredential(optRes.data.public_key);
    await authApi.post(
      '/auth/me/mfa/passkeys/verify',
      {
        challenge_id: optRes.data.challenge_id,
        name: passkeyName.value.trim() || '通行密钥',
        ...attestation,
      },
      { timeout: 5000 },
    );
    passkeyName.value = '';
    toast.success('通行密钥已添加');
    await loadMfaStatus();
  } catch (error: unknown) {
    const fallback = formatPasskeyError(error, '添加通行密钥失败');
    toast.error(getErrorMessage(error, fallback));
  } finally {
    passkeyAdding.value = false;
  }
};

const handleDeletePasskey = async (id: string) => {
  if (passkeyDeletingId.value) return;
  passkeyDeletingId.value = id;
  try {
    await authApi.delete(`/auth/me/mfa/passkeys/${encodeURIComponent(id)}`, { timeout: 5000 });
    toast.success('通行密钥已删除');
    await loadMfaStatus();
  } catch (error: unknown) {
    toast.error(getErrorMessage(error, '删除通行密钥失败'));
  } finally {
    passkeyDeletingId.value = '';
  }
};

const handleStartTotpSetup = async () => {
  if (totpBusy.value) return;
  totpBusy.value = true;
  try {
    const res = await authApi.post<ProfileTotpSetup>('/auth/me/mfa/totp/setup', {}, { timeout: 5000 });
    totpSetup.value = res.data;
    totpCode.value = '';
    try {
      totpQrDataUrl.value = await QRCode.toDataURL(res.data.otpauth_uri, { width: 168, margin: 1 });
    } catch {
      totpQrDataUrl.value = '';
    }
  } catch (error: unknown) {
    toast.error(getErrorMessage(error, '初始化验证器失败'));
  } finally {
    totpBusy.value = false;
  }
};

const cancelTotpSetup = () => {
  totpSetup.value = null;
  totpQrDataUrl.value = '';
  totpCode.value = '';
};

const handleConfirmTotpSetup = async () => {
  const code = totpCode.value.trim();
  if (!code) {
    toast.error('请输入 6 位一次性验证码');
    return;
  }
  if (totpBusy.value) return;
  totpBusy.value = true;
  try {
    const res = await authApi.post<{ enabled: boolean; recovery_codes?: string[] }>(
      '/auth/me/mfa/totp/enable',
      { code },
      { timeout: 5000 },
    );
    recoveryCodes.value = Array.isArray(res.data?.recovery_codes) ? res.data.recovery_codes : [];
    cancelTotpSetup();
    toast.success('一次性验证密码已开启，请妥善保存恢复码');
    await loadMfaStatus();
  } catch (error: unknown) {
    toast.error(getErrorMessage(error, '开启一次性验证密码失败'));
  } finally {
    totpBusy.value = false;
  }
};

const openTotpConfirm = (mode: 'disable' | 'regenerate') => {
  totpConfirmMode.value = mode;
  totpConfirmCredential.value = '';
};

const cancelTotpConfirm = () => {
  totpConfirmMode.value = null;
  totpConfirmCredential.value = '';
};

const handleSubmitTotpConfirm = async () => {
  const value = totpConfirmCredential.value.trim();
  if (!value || !totpConfirmMode.value || totpBusy.value) {
    if (!value) toast.error('请输入 6 位验证码或当前密码');
    return;
  }
  const looksLikeCode = /^\d{6}$/.test(value.replace(/[\s-]/g, '')) || /^[A-Za-z0-9]{4}-[A-Za-z0-9]{4}$/.test(value);
  const payload = looksLikeCode ? { code: value } : { password: value };

  totpBusy.value = true;
  try {
    if (totpConfirmMode.value === 'disable') {
      await authApi.post('/auth/me/mfa/totp/disable', payload, { timeout: 5000 });
      recoveryCodes.value = [];
      cancelTotpConfirm();
      toast.success('已关闭一次性验证密码');
      await loadMfaStatus();
    } else {
      const res = await authApi.post<{ recovery_codes?: string[] }>('/auth/me/mfa/totp/recovery-codes', payload, { timeout: 5000 });
      recoveryCodes.value = Array.isArray(res.data?.recovery_codes) ? res.data.recovery_codes : [];
      cancelTotpConfirm();
      toast.success('已重新生成一次性恢复码');
      await loadMfaStatus();
    }
  } catch (error: unknown) {
    toast.error(getErrorMessage(error, '验证失败'));
  } finally {
    totpBusy.value = false;
  }
};

onMounted(async () => {
  loading.value = true;
  try {
    const res = await authApi.get('/auth/me', { timeout: 5000 });
    form.value.username = res.data.username;
    form.value.email = res.data.email || '';
    userStore.updateUser({
      username: res.data.username,
      email: res.data.email || '',
      // Enterprise admins see which organization the account manages.
      ...(res.data.organization ? { organization: res.data.organization } : {}),
    });
  } catch (error) {
    console.error(error);
  } finally {
    loading.value = false;
  }
  void loadMfaStatus();
});

const handleUpdateProfile = async () => {
  const trimmedUsername = form.value.username.trim();

  const usernameError = validateUsername(trimmedUsername, 3, 20);
  if (usernameError) {
    message.value = usernameError;
    return;
  }
  
  if (form.value.email) {
    const emailError = validateEmail(form.value.email);
    if (emailError) {
      message.value = emailError;
      return;
    }
  }
  
  saving.value = true;
  message.value = '';
  try {
    await authApi.put('/auth/me', {
      username: trimmedUsername,
      email: form.value.email
    }, { timeout: 5000 });
    // 更新本地存储的用户信息
    form.value.username = trimmedUsername;
    userStore.updateUser({ 
      username: trimmedUsername, 
      email: form.value.email 
    });
    message.value = '基本信息更新成功';
    toast.success(message.value);
  } catch (error: unknown) {
    message.value = getErrorMessage(error, '更新失败');
    toast.error(message.value);
  } finally {
    saving.value = false;
  }
};

const handleChangePassword = async () => {
  if (form.value.newPassword !== form.value.confirmPassword) {
    message.value = '两次输入的密码不一致';
    return;
  }
  const passwordError = validateAccountPassword(form.value.newPassword);
  if (passwordError) {
    message.value = passwordError;
    return;
  }
  
  saving.value = true;
  message.value = '';
  let passwordChanged = false;
  try {
    await authApi.put('/auth/me', {
      old_password: form.value.oldPassword,
      new_password: form.value.newPassword
    }, { timeout: 5000 });
    passwordChanged = true;
    message.value = '密码修改成功，请重新登录';
    toast.success(message.value);
  } catch (error: unknown) {
    message.value = getErrorMessage(error, '密码修改失败');
    toast.error(message.value);
  } finally {
    saving.value = false;
  }

  if (passwordChanged) {
    const token = userStore.token;
    markExplicitLogout();
    await requestServerLogout(token);
    userStore.logout();
    appStore.reset();
    await router.push('/login');
  }
};
</script>

<template>
  <div data-testid="profile-dialog-content" class="space-y-4 p-6 sm:space-y-3">
    <Tabs defaultValue="account" class="space-y-4">
      <div class="flex items-end justify-between gap-4 sm:border-b sm:border-border/60 sm:pb-3">
        <div>
          <h3 class="flex items-center gap-2 text-lg font-semibold">
            <UserIcon class="h-5 w-5 text-primary" />
            个人资料
          </h3>
          <p data-testid="profile-summary" class="text-sm text-muted-foreground max-sm:hidden">管理您的账号设置和偏好。</p>
        </div>
        <TabsList class="bg-muted p-1">
          <TabsTrigger value="account" class="data-[state=active]:bg-primary data-[state=active]:text-primary-foreground">基本信息</TabsTrigger>
          <TabsTrigger value="password" class="data-[state=active]:bg-primary data-[state=active]:text-primary-foreground">安全设置</TabsTrigger>
          <TabsTrigger value="mfa" class="data-[state=active]:bg-primary data-[state=active]:text-primary-foreground">登录验证</TabsTrigger>
        </TabsList>
      </div>
      
      <TabsContent value="account" class="mt-0">
        <Card data-testid="profile-account-section" class="sm:rounded-none sm:border-0 sm:bg-transparent sm:shadow-none">
          <CardHeader class="sm:px-0 sm:pb-3 sm:pt-0">
            <CardTitle>账号信息</CardTitle>
            <CardDescription>更新您的公开名称和联系方式。</CardDescription>
          </CardHeader>
          <CardContent class="space-y-4 sm:px-0 sm:pb-0">
            <div data-testid="profile-account-fields" class="space-y-4 sm:grid sm:grid-cols-2 sm:gap-4 sm:space-y-0">
            <div class="space-y-2">
              <div class="flex items-center justify-between">
                <Label for="username">用户名</Label>
                <span class="text-xs text-muted-foreground">{{ form.username.trim().length }}/20</span>
              </div>
              <Input id="username" v-model="form.username" maxlength="20" placeholder="3-20位字母、数字、下划线或中划线" class="sm:h-9" />
            </div>
            <div class="space-y-2">
              <div class="flex items-center justify-between">
                <Label for="email">邮箱</Label>
                <span class="text-xs text-muted-foreground">{{ form.email.length }}/128</span>
              </div>
              <Input id="email" type="email" v-model="form.email" maxlength="128" placeholder="example@hexon.com" class="sm:h-9" />
            </div>
            </div>
            <p v-if="userStore.user?.organization" data-testid="profile-organization" class="mt-4 truncate text-sm text-muted-foreground">
              所属企业 <span class="font-semibold text-foreground">{{ userStore.user.organization.name }}</span> · {{ userStore.user.organization.line_name }}
            </p>
            <div data-testid="profile-account-footer" class="mt-4 flex items-center justify-end sm:mt-5 sm:border-t sm:border-border/60 sm:pt-3">
                 <p class="text-sm text-green-600 font-medium mr-auto" v-if="message && !message.includes('失败') && !message.includes('不一致')">{{ message }}</p>
                 <p class="text-sm text-destructive font-medium mr-auto" v-else-if="message">{{ message }}</p>
                 <Button @click="handleUpdateProfile" :disabled="saving">
                    <Loader2 v-if="saving" class="mr-2 h-4 w-4 animate-spin" />
                    保存更改
                 </Button>
            </div>
          </CardContent>
        </Card>
      </TabsContent>
      
      <TabsContent value="password" class="mt-0">
        <Card data-testid="profile-password-section" class="sm:rounded-none sm:border-0 sm:bg-transparent sm:shadow-none">
          <CardHeader class="sm:px-0 sm:pb-3 sm:pt-0">
            <CardTitle>修改密码</CardTitle>
            <CardDescription>定期修改密码以保护账号安全。</CardDescription>
          </CardHeader>
          <CardContent class="space-y-4 sm:px-0 sm:pb-0">
            <div data-testid="profile-password-fields" class="space-y-4 sm:grid sm:grid-cols-2 sm:gap-4 sm:space-y-0">
            <div class="space-y-2 sm:col-span-2">
              <Label for="old">当前密码</Label>
              <Input id="old" type="password" v-model="form.oldPassword" class="sm:h-9" />
            </div>
            <div data-testid="profile-new-password-field" class="space-y-2 sm:grid sm:grid-rows-[1.25rem_2.25rem] sm:gap-2 sm:space-y-0">
              <div class="flex h-5 items-center gap-1.5">
                <Label for="new" class="whitespace-nowrap">新密码</Label>
                <TooltipProvider :delay-duration="120">
                  <Tooltip>
                    <TooltipTrigger as-child>
                      <button
                        data-testid="profile-password-policy"
                        type="button"
                        class="inline-flex shrink-0 items-center text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
                        aria-label="查看密码规则"
                      >
                        <CircleHelp class="h-3.5 w-3.5" />
                      </button>
                    </TooltipTrigger>
                    <TooltipContent side="top" class="text-xs">
                      {{ accountPasswordPolicyHint }}
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              </div>
              <Input id="new" type="password" v-model="form.newPassword" :maxlength="accountPasswordMaxLength" class="sm:h-9" />
            </div>
            <div data-testid="profile-confirm-password-field" class="space-y-2 sm:grid sm:grid-rows-[1.25rem_2.25rem] sm:gap-2 sm:space-y-0">
              <div class="flex h-5 items-center justify-between">
                <Label for="confirm">确认新密码</Label>
                <span class="text-xs text-muted-foreground">{{ form.confirmPassword.length }}/{{ accountPasswordMaxLength }}</span>
              </div>
              <Input id="confirm" type="password" v-model="form.confirmPassword" :maxlength="accountPasswordMaxLength" placeholder="请再次输入新密码" class="sm:h-9" />
            </div>
            </div>
             <div data-testid="profile-password-footer" class="mt-4 flex items-center justify-end sm:mt-5 sm:border-t sm:border-border/60 sm:pt-3">
                 <p class="text-sm text-green-600 font-medium mr-auto" v-if="message && !message.includes('失败') && !message.includes('不一致')">{{ message }}</p>
                 <p class="text-sm text-destructive font-medium mr-auto" v-else-if="message">{{ message }}</p>
                 <Button @click="handleChangePassword" :disabled="saving" variant="destructive">
                    <Loader2 v-if="saving" class="mr-2 h-4 w-4 animate-spin" />
                    修改密码
                 </Button>
            </div>
          </CardContent>
        </Card>
      </TabsContent>

      <TabsContent value="mfa" class="mt-0 space-y-4">
        <!-- 通行密钥 (Passkey) -->
        <Card data-testid="profile-passkey-section" class="sm:rounded-none sm:border-0 sm:bg-transparent sm:shadow-none">
          <CardHeader class="sm:px-0 sm:pb-3 sm:pt-0">
            <div class="flex items-center justify-between gap-2">
              <div class="space-y-0.5">
                <CardTitle class="flex items-center gap-2 text-base">
                  <KeyRound class="h-4 w-4 text-primary" />
                  通行密钥
                </CardTitle>
                <CardDescription>绑定本机生物识别或安全密钥，在登录页免密快捷登录。</CardDescription>
              </div>
              <span
                class="inline-flex shrink-0 items-center rounded-md px-2 py-0.5 text-xs font-medium"
                :class="mfaStatus.passkeys.length > 0 ? 'bg-primary/10 text-primary' : 'bg-muted text-muted-foreground'"
              >
                {{ mfaStatus.passkeys.length > 0 ? `已启用 · ${mfaStatus.passkeys.length} 个` : '未启用' }}
              </span>
            </div>
          </CardHeader>
          <CardContent class="space-y-3 sm:px-0 sm:pb-0">
            <p v-if="!passkeySupported" class="rounded-md border border-border/60 bg-muted/30 px-3 py-2 text-xs text-muted-foreground">
              当前浏览器或非 HTTPS 访问环境不支持通行密钥，请在 HTTPS 或 localhost 下使用现代浏览器配置。
            </p>

            <div v-if="mfaStatus.passkeys.length > 0" class="space-y-2">
              <div
                v-for="item in mfaStatus.passkeys"
                :key="item.id"
                data-testid="profile-passkey-item"
                class="flex items-center justify-between gap-3 rounded-lg border border-border/60 bg-muted/15 px-3 py-2"
              >
                <div class="min-w-0">
                  <div class="truncate text-sm font-medium text-foreground">{{ item.name }}</div>
                  <div class="text-xs text-muted-foreground">
                    添加于 {{ formatMfaDate(item.created_at) }} · 最近使用：{{ formatMfaDate(item.last_used_at) }}
                  </div>
                </div>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  class="h-8 shrink-0 px-2 text-destructive hover:bg-destructive/10 hover:text-destructive"
                  :disabled="passkeyDeletingId === item.id"
                  @click="handleDeletePasskey(item.id)"
                >
                  <Loader2 v-if="passkeyDeletingId === item.id" class="h-3.5 w-3.5 animate-spin" />
                  <Trash2 v-else class="h-3.5 w-3.5" />
                </Button>
              </div>
            </div>

            <div class="flex flex-col gap-2 sm:flex-row">
              <Input
                v-model="passkeyName"
                maxlength="64"
                placeholder="密钥名称（如 Windows Hello / 1Password）"
                class="app-control-panel sm:h-9"
                :disabled="!passkeySupported || passkeyAdding"
              />
              <Button
                type="button"
                data-testid="profile-add-passkey-button"
                class="shrink-0 sm:h-9"
                :disabled="!passkeySupported || passkeyAdding"
                @click="handleAddPasskey"
              >
                <Loader2 v-if="passkeyAdding" class="mr-2 h-4 w-4 animate-spin" />
                添加通行密钥
              </Button>
            </div>
          </CardContent>
        </Card>

        <!-- 一次性验证密码 (TOTP) -->
        <Card data-testid="profile-totp-section" class="border-t border-border/60 pt-4 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:shadow-none">
          <CardHeader class="sm:px-0 sm:pb-3 sm:pt-0">
            <div class="flex items-center justify-between gap-2">
              <div class="space-y-0.5">
                <CardTitle class="flex items-center gap-2 text-base">
                  <ShieldCheck class="h-4 w-4 text-primary" />
                  一次性验证密码
                </CardTitle>
                <CardDescription>开启后，使用账号密码登录时需额外输入验证器 6 位动态口令。</CardDescription>
              </div>
              <span
                class="inline-flex shrink-0 items-center rounded-md px-2 py-0.5 text-xs font-medium"
                :class="mfaStatus.totp_enabled ? 'bg-primary/10 text-primary' : 'bg-muted text-muted-foreground'"
              >
                {{ mfaStatus.totp_enabled ? '已开启' : '未开启' }}
              </span>
            </div>
          </CardHeader>
          <CardContent class="space-y-3 sm:px-0 sm:pb-0">
            <!-- 恢复码一次性展示 -->
            <div v-if="recoveryCodes.length > 0" data-testid="profile-recovery-codes" class="space-y-2.5 rounded-lg border border-primary/30 bg-primary/5 p-3">
              <div class="flex items-center justify-between gap-2">
                <div class="text-xs font-semibold text-foreground">一次性恢复码（仅展示这一次，请立即保存）</div>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  class="app-control-panel h-7 px-2 text-xs"
                  @click="copyText(recoveryCodes.join('\n'), '已复制全部恢复码')"
                >
                  <Copy class="mr-1 h-3 w-3" />
                  复制全部
                </Button>
              </div>
              <div class="grid grid-cols-2 gap-1.5 sm:grid-cols-4">
                <code
                  v-for="code in recoveryCodes"
                  :key="code"
                  class="rounded border border-border/60 bg-background px-2 py-1 text-center font-mono text-xs tabular-nums"
                >{{ code }}</code>
              </div>
              <div class="flex justify-end">
                <Button type="button" size="sm" variant="ghost" class="h-7 text-xs" @click="recoveryCodes = []">
                  我已妥善保存
                </Button>
              </div>
            </div>

            <!-- 未开启状态 -->
            <template v-if="!mfaStatus.totp_enabled">
              <div v-if="!totpSetup" class="flex items-center justify-between gap-3">
                <p class="text-xs text-muted-foreground">兼容 Google Authenticator、1Password、Microsoft Authenticator 等应用。</p>
                <Button
                  type="button"
                  data-testid="profile-totp-setup-button"
                  size="sm"
                  :disabled="totpBusy || mfaLoading"
                  @click="handleStartTotpSetup"
                >
                  <Loader2 v-if="totpBusy" class="mr-1.5 h-3.5 w-3.5 animate-spin" />
                  开启验证器
                </Button>
              </div>

              <div v-else data-testid="profile-totp-setup-panel" class="space-y-3 rounded-lg border border-border/60 bg-muted/15 p-3">
                <div class="flex flex-col items-center gap-3 sm:flex-row sm:items-start">
                  <img
                    v-if="totpQrDataUrl"
                    :src="totpQrDataUrl"
                    alt="一次性验证密码二维码"
                    class="h-36 w-36 shrink-0 rounded-md border border-border/60 bg-white p-1"
                  />
                  <div class="min-w-0 flex-1 space-y-2">
                    <p class="text-xs text-muted-foreground">使用验证器应用扫描左侧二维码，或手动录入下方密钥：</p>
                    <div class="flex items-center gap-1.5">
                      <code data-testid="profile-totp-secret" class="flex-1 break-all rounded border border-border/60 bg-background px-2 py-1 font-mono text-xs">
                        {{ totpSetup.secret }}
                      </code>
                      <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        class="app-control-panel h-7 shrink-0 px-2"
                        aria-label="复制验证器密钥"
                        @click="copyText(totpSetup.secret, '已复制验证器密钥')"
                      >
                        <Copy class="h-3.5 w-3.5" />
                      </Button>
                    </div>
                    <div class="flex gap-2 pt-1">
                      <Input
                        v-model="totpCode"
                        inputmode="numeric"
                        maxlength="6"
                        placeholder="输入 6 位验证码"
                        class="app-control-panel h-9 font-mono tracking-widest"
                        @keyup.enter="handleConfirmTotpSetup"
                      />
                      <Button
                        type="button"
                        data-testid="profile-totp-enable-button"
                        class="h-9 shrink-0"
                        :disabled="totpBusy"
                        @click="handleConfirmTotpSetup"
                      >
                        <Loader2 v-if="totpBusy" class="mr-1.5 h-3.5 w-3.5 animate-spin" />
                        确认开启
                      </Button>
                      <Button type="button" variant="ghost" class="h-9 shrink-0" :disabled="totpBusy" @click="cancelTotpSetup">
                        取消
                      </Button>
                    </div>
                  </div>
                </div>
              </div>
            </template>

            <!-- 已开启状态 -->
            <template v-else>
              <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
                <div>
                  剩余一次性恢复码：<span class="font-mono font-semibold text-foreground">{{ mfaStatus.recovery_codes_remaining }}</span> / 8
                  <span v-if="mfaStatus.totp_last_used_at" class="ml-2">· 最近使用：{{ formatMfaDate(mfaStatus.totp_last_used_at) }}</span>
                </div>
                <div v-if="!totpConfirmMode" class="flex items-center gap-2">
                  <Button type="button" size="sm" variant="outline" class="app-control-panel h-8 text-xs" @click="openTotpConfirm('regenerate')">
                    <RefreshCw class="mr-1.5 h-3.5 w-3.5" />
                    重置恢复码
                  </Button>
                  <Button type="button" size="sm" variant="destructive" class="h-8 text-xs" @click="openTotpConfirm('disable')">
                    关闭验证器
                  </Button>
                </div>
              </div>

              <div v-if="totpConfirmMode" data-testid="profile-totp-confirm-panel" class="space-y-2 rounded-lg border border-border/60 bg-muted/15 p-3">
                <p class="text-xs text-muted-foreground">
                  {{ totpConfirmMode === 'disable' ? '关闭一次性验证密码前，请输入 6 位验证码或当前密码确认：' : '重新生成将使旧恢复码立即失效，请输入 6 位验证码或当前密码确认：' }}
                </p>
                <div class="flex gap-2">
                  <Input
                    v-model="totpConfirmCredential"
                    type="password"
                    placeholder="6 位验证码或当前密码"
                    class="app-control-panel h-9"
                    @keyup.enter="handleSubmitTotpConfirm"
                  />
                  <Button
                    type="button"
                    data-testid="profile-totp-confirm-submit"
                    :variant="totpConfirmMode === 'disable' ? 'destructive' : 'default'"
                    class="h-9 shrink-0"
                    :disabled="totpBusy"
                    @click="handleSubmitTotpConfirm"
                  >
                    <Loader2 v-if="totpBusy" class="mr-1.5 h-3.5 w-3.5 animate-spin" />
                    {{ totpConfirmMode === 'disable' ? '确认关闭' : '确认重置' }}
                  </Button>
                  <Button type="button" variant="ghost" class="h-9 shrink-0" :disabled="totpBusy" @click="cancelTotpConfirm">
                    取消
                  </Button>
                </div>
              </div>
            </template>
          </CardContent>
        </Card>
      </TabsContent>
    </Tabs>
  </div>
</template>
