/******************************************************************************
 *  File: frontend/src/views/Login.vue
 *  Description: Vue component Login for Login, with script setup and template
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
import { homePathFor } from '@/router/home';
import { computed, ref, onMounted } from 'vue';
import { useRouter } from 'vue-router';
import { useUserStore } from '@/stores/user';
import { useAppStore } from '@/stores/app';
import { authApi } from '@/lib/axios';
import { markExplicitLogout } from '@/lib/session';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import { accountPasswordMaxLength, accountPasswordPolicyHint, accountPasswordPolicyHintShort, validateAccountPassword } from '@/utils/passwordPolicy';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Hexagon, KeyRound, Loader2, User, Lock, Sparkles, Shield, ShieldCheck, Sun, Moon } from 'lucide-vue-next';
import { getApiBaseUrl } from '@/config/api';
import { usePublicEntryTheme } from '@/composables/usePublicEntryTheme';
import { useSafeTimers, type SafeTimeoutHandle } from '@/composables/useSafeTimers';
import { useToast } from '@/composables/useToast';
import { isDynamicImportError } from '@/router/navigationRecovery';
import { formatPasskeyError, getPasskeyAssertion, isPasskeySupported, type ServerPasskeyRequestOptions } from '@/utils/webauthn';
import HexLMBrandMark from '@/components/HexLMBrandMark.vue';

const appVersion = __APP_VERSION__;
const loginCaptchaCooldownMs = 3000;

interface LoginCaptchaConfig {
  enabled: boolean;
  complexity?: 'low' | 'medium' | 'high';
  passkey_enabled?: boolean;
}

interface LoginSuccessPayload {
  access_token: string;
  expires_in: number;
  user: {
    id?: string;
    username: string;
    email?: string;
    role: string;
    force_password_change?: boolean;
    granted_cfg?: string[];
    agent_kind?: string;
  };
}

const router = useRouter();
const userStore = useUserStore();
const appStore = useAppStore();

const devLoginUsername = import.meta.env.DEV ? (import.meta.env.VITE_DEV_LOGIN_USERNAME ?? '') : '';
const devLoginPassword = import.meta.env.DEV ? (import.meta.env.VITE_DEV_LOGIN_PASSWORD ?? '') : '';

const username = ref(devLoginUsername);
const password = ref(devLoginPassword);
const captcha = ref('');
const captchaUrl = ref('');
const captchaEnabled = ref(false);
const passkeyEnabled = ref(false);
const loading = ref(false);
const passkeyLoading = ref(false);
const mfaToken = ref('');
const mfaUsername = ref('');
const mfaCode = ref('');
const mfaFocused = ref(false);
const error = ref('');
const usernameFocused = ref(false);
const passwordFocused = ref(false);
const captchaFocused = ref(false);
const captchaLoading = ref(false);
const captchaLimited = ref(false);
const captchaCooldownTimer = ref<SafeTimeoutHandle | null>(null);
const forcePasswordDialogOpen = ref(false);
const forcePasswordOld = ref('');
const forcePasswordNew = ref('');
const forcePasswordConfirm = ref('');
const forcePasswordError = ref('');
const forcePasswordSaving = ref(false);

const { isDark, setLight, setDark } = usePublicEntryTheme('admin');
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();
const toast = useToast();
const captchaRefreshDisabled = computed(() => captchaLoading.value || captchaLimited.value);
const captchaPlaceholderText = computed(() => captchaLimited.value ? '自动重试中' : '点击刷新');
const canUsePasskeyLogin = computed(() => passkeyEnabled.value && isPasskeySupported());
const isMfaStep = computed(() => mfaToken.value !== '');

// 浮动几何图形
const shapes = ref<Array<{ id: number; x: number; y: number; size: number; delay: number; duration: number; rotation: number }>>([]);

const releaseCaptchaRefresh = () => {
  captchaLoading.value = false;
  captchaLimited.value = false;
  captchaCooldownTimer.value = null;
};

const refreshCaptcha = (trackLoading = false) => {
  if (!captchaEnabled.value) {
    captchaUrl.value = '';
    return;
  }
  if (captchaRefreshDisabled.value) {
    return;
  }
  if (trackLoading) {
    captchaLoading.value = true;
  }
  captchaUrl.value = `${getApiBaseUrl()}/auth/captcha?t=${Date.now()}`;
};

const handleCaptchaRefreshClick = () => {
  refreshCaptcha(true);
};

const handleCaptchaLoad = () => {
  releaseCaptchaRefresh();
};

const handleCaptchaLoadError = () => {
  if (captchaLimited.value) {
    return;
  }

  captchaUrl.value = '';
  captchaLoading.value = false;
  captchaLimited.value = true;

  clearSafeTimeout(captchaCooldownTimer.value);
  captchaCooldownTimer.value = setSafeTimeout(() => {
    releaseCaptchaRefresh();
    refreshCaptcha(true);
  }, loginCaptchaCooldownMs);
};

const isRateLimitError = (err: unknown, message: string) => {
  return getErrorStatus(err) === 429 || message.includes('请求过于频繁') || message.includes('限流');
};

const loadCaptchaConfig = async () => {
  try {
    const res = await authApi.get<LoginCaptchaConfig>('/auth/captcha-config', { timeout: 5000 });
    captchaEnabled.value = !!res.data.enabled;
    passkeyEnabled.value = !!res.data.passkey_enabled;
  } catch (err) {
    console.warn('加载登录验证码配置失败，使用默认配置', err);
    captchaEnabled.value = false;
    passkeyEnabled.value = false;
  }

  if (!captchaEnabled.value) {
    captcha.value = '';
    captchaFocused.value = false;
    captchaUrl.value = '';
    return;
  }

  refreshCaptcha();
};

const openForcePasswordDialog = (oldPassword = '') => {
  forcePasswordOld.value = oldPassword;
  forcePasswordNew.value = '';
  forcePasswordConfirm.value = '';
  forcePasswordError.value = '';
  forcePasswordDialogOpen.value = true;
};

const resolvePostLoginPath = (role?: string) => homePathFor(role);

onMounted(async () => {
  // 生成随机浮动图形
  for (let i = 0; i < 15; i++) {
    shapes.value.push({
      id: i,
      x: Math.random() * 100,
      y: Math.random() * 100,
      size: Math.random() * 60 + 20,
      delay: Math.random() * 5,
      duration: Math.random() * 10 + 15,
      rotation: Math.random() * 360,
    });
  }

  await loadCaptchaConfig();

  if (userStore.token && userStore.user?.force_password_change) {
    openForcePasswordDialog();
  }
});

const completeLoginSession = async (payload: LoginSuccessPayload, initialPassword = '') => {
  appStore.reset();
  userStore.setLogin(payload.access_token, payload.user, payload.expires_in);

  const csrfTokenPromise = authApi.get('/auth/csrf-token', { timeout: 5000 })
    .then((csrfRes) => {
      if (csrfRes.data.csrf_token) {
        localStorage.setItem('csrf_token', csrfRes.data.csrf_token);
      }
    })
    .catch((csrfErr) => {
      console.warn('获取 CSRF token 失败', csrfErr);
    });

  if (payload.user?.force_password_change) {
    await csrfTokenPromise;
    openForcePasswordDialog(initialPassword);
    return;
  }

  const navigationFailure = await router.push(resolvePostLoginPath(payload.user?.role)).catch((navigationErr) => navigationErr);
  if (navigationFailure) {
    console.error('登录后导航失败', navigationFailure);
    error.value = isDynamicImportError(navigationFailure)
      ? '页面资源正在更新，请刷新后重试'
      : '登录成功，但无法进入系统，请刷新后重试';
  }
};

const handleLogin = async () => {
  if (loading.value || passkeyLoading.value) {
    return;
  }

  const loginUsername = username.value.trim();
  const loginCaptcha = captcha.value.trim();
  if (!loginUsername) {
    error.value = '请输入用户名';
    return;
  }
  if (!password.value) {
    error.value = '请输入密码';
    return;
  }
  if (captchaEnabled.value && !loginCaptcha) {
    error.value = '请输入图形验证码';
    return;
  }

  loading.value = true;
  error.value = '';
  try {
    const res = await authApi.post('/auth/login', {
      username: loginUsername,
      password: password.value,
      captcha: loginCaptcha,
    }, { timeout: 5000 });

    if (res.data?.mfa_required && res.data?.mfa_token) {
      mfaToken.value = res.data.mfa_token;
      mfaUsername.value = res.data.username || loginUsername;
      mfaCode.value = '';
      error.value = '';
      return;
    }

    await completeLoginSession(res.data, password.value);
  } catch (e: unknown) {
    console.error(e);
    error.value = getErrorMessage(e, '登录失败，请检查网络');
    if (isRateLimitError(e, error.value)) {
      toast.warning(error.value, 4000);
    }
    if (captchaEnabled.value) {
      captcha.value = '';
      refreshCaptcha(true);
    }
  } finally {
    loading.value = false;
  }
};

const handleVerifyMfa = async () => {
  if (loading.value || !mfaToken.value) {
    return;
  }
  const code = mfaCode.value.trim();
  if (!code) {
    error.value = '请输入 6 位动态口令或恢复码';
    return;
  }
  loading.value = true;
  error.value = '';
  try {
    const res = await authApi.post<LoginSuccessPayload>('/auth/login/mfa', {
      mfa_token: mfaToken.value,
      code,
    }, { timeout: 5000 });
    mfaToken.value = '';
    mfaCode.value = '';
    await completeLoginSession(res.data, password.value);
  } catch (e: unknown) {
    console.error(e);
    error.value = getErrorMessage(e, '二次验证失败，请重试');
    if (isRateLimitError(e, error.value)) {
      toast.warning(error.value, 4000);
    }
  } finally {
    loading.value = false;
  }
};

const exitMfaStep = () => {
  mfaToken.value = '';
  mfaUsername.value = '';
  mfaCode.value = '';
  error.value = '';
  if (captchaEnabled.value) {
    captcha.value = '';
    refreshCaptcha(true);
  }
};

const handlePasskeyLogin = async () => {
  if (loading.value || passkeyLoading.value || !canUsePasskeyLogin.value) {
    return;
  }
  passkeyLoading.value = true;
  error.value = '';
  try {
    const hint = username.value.trim();
    const optRes = await authApi.post<{ challenge_id: string; public_key: ServerPasskeyRequestOptions }>(
      '/auth/passkey/login/options',
      hint ? { username: hint } : {},
      { timeout: 5000 },
    );
    const assertion = await getPasskeyAssertion(optRes.data.public_key);
    const verifyRes = await authApi.post<LoginSuccessPayload>(
      '/auth/passkey/login/verify',
      {
        challenge_id: optRes.data.challenge_id,
        ...assertion,
      },
      { timeout: 5000 },
    );
    await completeLoginSession(verifyRes.data);
  } catch (e: unknown) {
    console.error(e);
    const fallback = formatPasskeyError(e, '通行密钥登录失败，请重试');
    error.value = getErrorMessage(e, fallback);
    if (isRateLimitError(e, error.value)) {
      toast.warning(error.value, 4000);
    }
  } finally {
    passkeyLoading.value = false;
  }
};

const resetForcePasswordDialogState = () => {
  forcePasswordDialogOpen.value = false;
  forcePasswordOld.value = '';
  forcePasswordNew.value = '';
  forcePasswordConfirm.value = '';
  forcePasswordError.value = '';
  password.value = '';
};

const updateForcePasswordDialogOpen = (open: boolean) => {
  if (open) {
    forcePasswordDialogOpen.value = true;
    return;
  }
  resetForcePasswordDialogState();
  markExplicitLogout();
  userStore.logout();
  appStore.reset();
};

const submitForcePasswordChange = async () => {
  const oldPassword = forcePasswordOld.value.trim();
  const newPassword = forcePasswordNew.value.trim();
  const confirmPassword = forcePasswordConfirm.value.trim();
  if (!oldPassword) {
    forcePasswordError.value = '请输入当前密码';
    return;
  }
  if (!newPassword) {
    forcePasswordError.value = '请输入新密码';
    return;
  }
  if (newPassword === oldPassword) {
    forcePasswordError.value = '新密码不能与当前密码相同';
    return;
  }
  const passwordError = validateAccountPassword(newPassword);
  if (passwordError) {
    forcePasswordError.value = passwordError;
    return;
  }
  if (newPassword !== confirmPassword) {
    forcePasswordError.value = '两次输入的密码不一致';
    return;
  }

  forcePasswordSaving.value = true;
  forcePasswordError.value = '';
  try {
    await authApi.put('/auth/me', {
      old_password: oldPassword,
      new_password: newPassword,
    }, { timeout: 5000 });
    // PUT /auth/me revokes the current token and refresh cookie when changing passwords,
    // so clear local session state and keep the user on /login to sign in with the new password.
    if (!username.value && userStore.user?.username) {
      username.value = userStore.user.username;
    }
    resetForcePasswordDialogState();
    error.value = '';
    markExplicitLogout();
    userStore.logout();
    appStore.reset();
    if (captchaEnabled.value) {
      captcha.value = '';
      refreshCaptcha(true);
    }
    toast.success('密码修改成功，请使用新密码重新登录', 4000);
  } catch (e: unknown) {
    forcePasswordError.value = getErrorMessage(e, '修改密码失败');
  } finally {
    forcePasswordSaving.value = false;
  }
};
</script>

<template>
  <div class="app-shell public-entry-viewport login-page-scrollbar relative flex items-start justify-center overflow-x-hidden overflow-y-auto bg-background px-4 py-8 sm:py-10 lg:justify-end lg:px-0 lg:py-0">
    <!-- 静态渐变背景 -->
    <div data-testid="login-background" class="public-entry-visual-backdrop fixed inset-0 pointer-events-none bg-gradient-to-br from-background via-background to-muted">
    </div>

    <!-- 浮动几何图形 -->
    <div data-testid="login-background-shapes" class="public-entry-visual-decorations fixed inset-0 overflow-hidden pointer-events-none">
      <div
        v-for="shape in shapes"
        :key="shape.id"
        class="login-background-shape absolute opacity-10"
        :style="{
          left: shape.x + '%',
          top: shape.y + '%',
          width: shape.size + 'px',
          height: shape.size + 'px',
          animation: `float ${shape.duration}s ease-in-out infinite`,
          animationDelay: shape.delay + 's',
          transform: `rotate(${shape.rotation}deg)`,
        }"
      >
        <Hexagon class="w-full h-full text-slate-400 dark:text-white" />
      </div>
    </div>

    <div
      aria-hidden="true"
      data-testid="login-desktop-panel"
      class="login-desktop-surface fixed inset-y-0 right-0 z-[1] hidden w-[clamp(28rem,30vw,32rem)] border-l border-border lg:block"
    ></div>

    <!-- 登录卡片 -->
    <div data-testid="login-shell" class="login-desktop-column relative z-10 my-auto w-full max-w-md lg:w-[clamp(28rem,30vw,32rem)] lg:max-w-none lg:px-10">
      <!-- 玻璃态卡片 -->
      <div data-testid="login-card" class="login-card-surface login-desktop-flat backdrop-blur-xl border border-slate-200 dark:border-white/20 rounded-2xl shadow-2xl p-8 transform transition-all duration-500 hover:shadow-primary/20 hover:shadow-2xl lg:rounded-none lg:border-0 lg:p-0 lg:shadow-none lg:hover:shadow-none">
        <!-- Logo 区域 -->
        <div data-testid="login-brand-area" class="mb-5 text-center lg:relative lg:mb-6 lg:grid lg:min-h-24 lg:grid-cols-[1fr_auto_1fr] lg:items-end">
          <HexLMBrandMark data-testid="login-brand-icon" class="login-brand-icon mx-auto mb-1.5 h-24 w-24 animate-heartbeat text-slate-800 drop-shadow-lg dark:text-white lg:absolute lg:left-1/2 lg:top-[-108px] lg:mb-0 lg:-translate-x-1/2" view-box="36 34 128 134" />
          <div data-testid="login-brand-copy" class="lg:col-start-1 lg:order-1 lg:text-left">
            <h1 class="text-3xl font-bold text-slate-800 dark:text-white lg:text-2xl">
              Hex<span class="text-hexlm-brand-accent">LM</span>
            </h1>
            <p class="mt-2 text-sm tracking-wide text-slate-600 dark:text-white/60 lg:mt-1">授权管理平台</p>
          </div>
        </div>

        <!-- 表单区域 -->
        <form v-if="!isMfaStep" class="space-y-4" aria-label="管理员登录" @submit.prevent="handleLogin">
          <!-- 用户名输入 -->
          <div class="relative group">
            <label for="login-username" class="sr-only">用户名</label>
            <div 
              class="relative rounded-xl transition-all duration-300"
              :class="usernameFocused ? 'ring-2 ring-primary/50 shadow-lg shadow-primary/10' : ''"
            >
              <div class="absolute left-4 top-1/2 -translate-y-1/2 text-slate-400 dark:text-white/40 transition-colors duration-300" :class="usernameFocused ? 'text-primary' : ''">
                <User class="w-5 h-5" />
              </div>
              <Input
                id="login-username"
                name="username"
                v-model="username"
                placeholder="请输入用户名"
                autocomplete="username"
                class="h-11 pl-12 rounded-xl bg-slate-50 dark:bg-white/5 border-slate-200 dark:border-white/10 text-slate-800 dark:text-white placeholder:text-slate-400 dark:placeholder:text-white/30 focus:border-primary/50 focus:bg-white dark:focus:bg-white/10 transition-all duration-300"
                @focus="usernameFocused = true"
                @blur="usernameFocused = false"
                @keyup.enter="handleLogin"
              />
            </div>
          </div>

          <!-- 密码输入 -->
          <div class="relative group">
            <label for="login-password" class="sr-only">密码</label>
            <div 
              class="relative rounded-xl transition-all duration-300"
              :class="passwordFocused ? 'ring-2 ring-primary/50 shadow-lg shadow-primary/10' : ''"
            >
              <div class="absolute left-4 top-1/2 -translate-y-1/2 text-slate-400 dark:text-white/40 transition-colors duration-300" :class="passwordFocused ? 'text-primary' : ''">
                <Lock class="w-5 h-5" />
              </div>
              <Input
                id="login-password"
                name="password"
                v-model="password"
                type="password"
                placeholder="请输入密码"
                autocomplete="current-password"
                class="h-11 pl-12 rounded-xl bg-slate-50 dark:bg-white/5 border-slate-200 dark:border-white/10 text-slate-800 dark:text-white placeholder:text-slate-400 dark:placeholder:text-white/30 focus:border-primary/50 focus:bg-white dark:focus:bg-white/10 transition-all duration-300"
                @focus="passwordFocused = true"
                @blur="passwordFocused = false"
                @keyup.enter="handleLogin"
              />
            </div>
          </div>

          <!-- 图形验证码 -->
          <div v-if="captchaEnabled" class="relative group">
            <label for="login-captcha" class="sr-only">图形验证码</label>
            <div data-testid="login-captcha-row" class="grid grid-cols-[100px_minmax(0,1fr)] items-center gap-3">
              <div
                data-testid="login-captcha-input"
                class="relative order-2 rounded-xl transition-all duration-300"
                :class="captchaFocused ? 'ring-2 ring-primary/50 shadow-lg shadow-primary/10' : ''"
              >
                <div class="absolute left-4 top-1/2 -translate-y-1/2 text-slate-400 dark:text-white/40 transition-colors duration-300" :class="captchaFocused ? 'text-primary' : ''">
                  <Shield class="w-5 h-5" />
                </div>
                <Input
                  id="login-captcha"
                  name="captcha"
                  v-model="captcha"
                  placeholder="请输入验证码"
                  autocomplete="off"
                  class="h-11 pl-12 rounded-xl bg-slate-50 dark:bg-white/5 border-slate-200 dark:border-white/10 text-slate-800 dark:text-white placeholder:text-slate-400 dark:placeholder:text-white/30 focus:border-primary/50 focus:bg-white dark:focus:bg-white/10 transition-all duration-300"
                  @focus="captchaFocused = true"
                  @blur="captchaFocused = false"
                  @keyup.enter="handleLogin"
                />
              </div>
              <button
                type="button"
                aria-label="刷新图形验证码"
                data-testid="login-captcha-refresh"
                :disabled="captchaRefreshDisabled"
                class="order-1 flex h-11 w-full items-center justify-center overflow-hidden rounded-xl border-0 bg-transparent p-0 transition-opacity focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/50 disabled:opacity-70"
                :class="captchaRefreshDisabled ? 'cursor-not-allowed' : 'cursor-pointer hover:opacity-90'"
                @click="handleCaptchaRefreshClick"
              >
                <img
                  v-if="captchaUrl"
                  :src="captchaUrl"
                  alt="图形验证码"
                  class="block h-full w-full"
                  @load="handleCaptchaLoad"
                  @error="handleCaptchaLoadError"
                />
                <span
                  v-else
                  class="flex h-full w-full items-center justify-center rounded-xl border border-dashed border-slate-200 bg-slate-50 text-xs font-medium text-slate-400 dark:border-white/10 dark:bg-white/5 dark:text-white/40"
                >
                  {{ captchaPlaceholderText }}
                </span>
              </button>
            </div>
          </div>

          <!-- 错误提示 -->
          <div
            v-if="error"
            class="flex items-center gap-2 p-3 rounded-lg bg-red-50 dark:bg-destructive/20 border border-red-200 dark:border-destructive/30 text-red-600 dark:text-destructive text-sm"
          >
            <Sparkles class="w-4 h-4" />
            {{ error }}
          </div>

          <!-- 登录按钮 -->
          <Button
            type="submit"
            @click.prevent="handleLogin"
            :disabled="loading || passkeyLoading"
            class="w-full h-11 bg-primary text-base font-semibold text-primary-foreground shadow-lg shadow-primary/30 transition-all duration-300 hover:-translate-y-0.5 hover:bg-primary/90 hover:shadow-xl hover:shadow-primary/40 active:translate-y-0"
          >
            <Loader2 v-if="loading" class="mr-2 h-5 w-5 animate-spin" />
            <span v-else>登 录</span>
          </Button>

          <!-- 通行密钥快捷登录（仅在后端存在已启用通行密钥且环境支持时显示） -->
          <Button
            v-if="canUsePasskeyLogin"
            type="button"
            variant="outline"
            data-testid="login-passkey-button"
            :disabled="loading || passkeyLoading"
            class="app-control-panel w-full h-11 rounded-xl text-sm font-medium"
            @click="handlePasskeyLogin"
          >
            <Loader2 v-if="passkeyLoading" class="mr-2 h-4 w-4 animate-spin" />
            <KeyRound v-else class="mr-2 h-4 w-4" />
            使用通行密钥登录
          </Button>
        </form>

        <!-- 二次验证步骤（一次性验证密码 / 恢复码） -->
        <form v-else data-testid="login-mfa-form" class="space-y-4" aria-label="二次验证" @submit.prevent="handleVerifyMfa">
          <div class="rounded-xl border border-slate-200 bg-slate-50 px-4 py-3 text-sm dark:border-white/10 dark:bg-white/5">
            <div class="flex items-center gap-2 font-medium text-slate-800 dark:text-white">
              <ShieldCheck class="h-4 w-4 text-primary" />
              <span>二次验证 · {{ mfaUsername }}</span>
            </div>
            <p class="mt-1 text-xs text-slate-500 dark:text-white/50">
              请输入验证器应用生成的 6 位动态口令，或输入一次性恢复码（XXXX-XXXX）。
            </p>
          </div>

          <div class="relative group">
            <label for="login-mfa-code" class="sr-only">一次性验证码</label>
            <div
              class="relative rounded-xl transition-all duration-300"
              :class="mfaFocused ? 'ring-2 ring-primary/50 shadow-lg shadow-primary/10' : ''"
            >
              <div class="absolute left-4 top-1/2 -translate-y-1/2 text-slate-400 dark:text-white/40 transition-colors duration-300" :class="mfaFocused ? 'text-primary' : ''">
                <ShieldCheck class="w-5 h-5" />
              </div>
              <Input
                id="login-mfa-code"
                name="mfa_code"
                v-model="mfaCode"
                autocomplete="one-time-code"
                placeholder="请输入 6 位动态口令或恢复码"
                class="h-11 pl-12 rounded-xl bg-slate-50 dark:bg-white/5 border-slate-200 dark:border-white/10 text-slate-800 dark:text-white placeholder:text-slate-400 dark:placeholder:text-white/30 font-mono tracking-wider focus:border-primary/50 focus:bg-white dark:focus:bg-white/10 transition-all duration-300"
                @focus="mfaFocused = true"
                @blur="mfaFocused = false"
                @keyup.enter="handleVerifyMfa"
              />
            </div>
          </div>

          <div
            v-if="error"
            class="flex items-center gap-2 p-3 rounded-lg bg-red-50 dark:bg-destructive/20 border border-red-200 dark:border-destructive/30 text-red-600 dark:text-destructive text-sm"
          >
            <Sparkles class="w-4 h-4" />
            {{ error }}
          </div>

          <Button
            type="submit"
            data-testid="login-mfa-submit"
            :disabled="loading"
            class="w-full h-11 bg-primary text-base font-semibold text-primary-foreground shadow-lg shadow-primary/30 transition-all duration-300 hover:-translate-y-0.5 hover:bg-primary/90 hover:shadow-xl hover:shadow-primary/40 active:translate-y-0"
            @click.prevent="handleVerifyMfa"
          >
            <Loader2 v-if="loading" class="mr-2 h-5 w-5 animate-spin" />
            <span v-else>验证并登录</span>
          </Button>

          <Button
            type="button"
            variant="ghost"
            data-testid="login-mfa-back"
            :disabled="loading"
            class="w-full h-9 text-xs text-slate-500 dark:text-white/60"
            @click="exitMfaStep"
          >
            返回账号密码登录
          </Button>
        </form>

        <!-- 底部装饰 -->
        <div data-testid="login-footer" class="mt-5 border-t border-slate-200 pt-6 text-center dark:border-white/10 lg:hidden">
          <p class="text-slate-500 dark:text-white/40 text-xs">
            安全登录 · 数据加密传输
          </p>
        </div>
      </div>

      <!-- 版本信息 -->
      <div class="login-mobile-footer mt-6 text-center text-xs text-slate-400 dark:text-white/30 lg:hidden">
        <span>v{{ appVersion }}</span>
        <span class="mx-2">·</span>
        <span>© 2025 HexLM</span>
      </div>
    </div>

    <div data-testid="login-desktop-footer" class="login-desktop-column fixed bottom-6 right-0 z-10 hidden w-[clamp(28rem,30vw,32rem)] items-center justify-between px-10 text-xs text-slate-400 dark:text-white/30 lg:flex">
      <span>v{{ appVersion }}</span>
      <span>© 2025 HexLM. 保留所有权利。</span>
    </div>

    <Dialog :open="forcePasswordDialogOpen" @update:open="updateForcePasswordDialogOpen">
      <DialogContent :show-close="false" class="max-w-md">
        <div data-testid="force-password-change-dialog">
          <DialogHeaderRow test-id="force-password-change" :icon="Lock" title="必须修改密码" description="管理员要求先更新登录密码再继续" />
          <div class="mt-4 space-y-3">
            <div class="space-y-2">
              <label class="text-sm font-medium text-slate-700 dark:text-slate-200" for="force-password-change-old">当前密码</label>
              <Input
                id="force-password-change-old"
                v-model="forcePasswordOld"
                type="password"
                autocomplete="current-password"
                placeholder="请输入当前密码"
                data-testid="force-password-change-old"
                class="sm:h-8"
              />
            </div>
            <div class="space-y-2">
              <div class="flex items-center justify-between gap-3">
                <label class="shrink-0 whitespace-nowrap text-sm font-medium text-slate-700 dark:text-slate-200" for="force-password-change-new">新密码</label>
                <span class="text-xs text-muted-foreground">
                  <span class="sm:hidden">{{ accountPasswordPolicyHintShort }}</span>
                  <span class="hidden sm:inline">{{ accountPasswordPolicyHint }}</span>
                </span>
              </div>
              <Input
                id="force-password-change-new"
                v-model="forcePasswordNew"
                type="password"
                autocomplete="new-password"
                :maxlength="accountPasswordMaxLength"
                data-testid="force-password-change-new"
                class="sm:h-8"
              />
            </div>
            <div class="space-y-2">
              <label class="text-sm font-medium text-slate-700 dark:text-slate-200" for="force-password-change-confirm">确认密码</label>
              <Input
                id="force-password-change-confirm"
                v-model="forcePasswordConfirm"
                type="password"
                autocomplete="new-password"
                :maxlength="accountPasswordMaxLength"
                placeholder="请再次输入新密码"
                data-testid="force-password-change-confirm"
                class="sm:h-8"
              />
            </div>
            <p v-if="forcePasswordError" class="text-sm text-destructive">{{ forcePasswordError }}</p>
          </div>
          <DialogFooter class="mt-5">
            <Button
              :disabled="forcePasswordSaving"
              class="w-full sm:h-8 sm:px-3 sm:py-0"
              data-testid="force-password-change-submit"
              @click="submitForcePasswordChange"
            >
              <Loader2 v-if="forcePasswordSaving" class="mr-2 h-4 w-4 animate-spin" />
              修改密码
            </Button>
          </DialogFooter>
        </div>
      </DialogContent>
    </Dialog>
    
    <!-- 主题切换按钮 -->
    <button
        v-if="isDark"
        type="button"
        aria-label="切换为浅色模式"
        @click="setLight"
        class="absolute right-4 top-4 z-20 rounded-full border border-slate-200 bg-white/80 p-3 shadow-lg transition-transform duration-200 hover:scale-110 dark:border-slate-700 dark:bg-slate-800/80"
    >
        <Sun class="w-5 h-5 text-amber-500" />
    </button>
    <button
        v-else
        type="button"
        aria-label="切换为深色模式"
        @click="setDark"
        class="absolute right-4 top-4 z-20 rounded-full border border-slate-200 bg-white/80 p-3 shadow-lg transition-transform duration-200 hover:scale-110 dark:border-slate-700 dark:bg-slate-800/80"
    >
        <Moon class="w-5 h-5 text-slate-600" />
    </button>
  </div>
</template>

<style scoped>
.login-page-scrollbar {
  scrollbar-color: rgb(100 116 139 / 0.32) transparent;
  scrollbar-width: thin;
}

.login-page-scrollbar::-webkit-scrollbar {
  width: 6px;
}

.login-page-scrollbar::-webkit-scrollbar-track {
  background: transparent;
}

.login-page-scrollbar::-webkit-scrollbar-thumb {
  background: rgb(100 116 139 / 0.32);
  border: 1px solid transparent;
  border-radius: 999px;
  background-clip: padding-box;
}

.login-page-scrollbar::-webkit-scrollbar-thumb:hover {
  background: rgb(71 85 105 / 0.5);
}

.login-card-surface {
  background-color: hsl(var(--card) / 0.9);
}

@media (min-width: 1024px) {
  .login-desktop-surface {
    background-color: hsl(var(--background) / 0.65);
    -webkit-backdrop-filter: blur(2px);
    backdrop-filter: blur(2px);
  }

  .login-desktop-flat {
    background: transparent !important;
    -webkit-backdrop-filter: none !important;
    backdrop-filter: none !important;
  }
}

@media (min-width: 1024px) and (orientation: portrait) {
  .login-desktop-surface,
  .login-desktop-column {
    width: clamp(26rem, 44vw, 30rem) !important;
  }
}

/* Portrait desktop windows can be narrower than Tailwind's lg breakpoint. */
@media (min-width: 768px) and (max-width: 1023px) and (orientation: portrait) {
  .login-page-scrollbar {
    justify-content: flex-end;
    padding: 0;
  }

  .login-desktop-surface {
    display: block;
    width: clamp(24rem, 44vw, 28rem);
    background-color: hsl(var(--background) / 0.65);
    -webkit-backdrop-filter: blur(2px);
    backdrop-filter: blur(2px);
  }

  .login-desktop-column {
    width: clamp(24rem, 44vw, 28rem);
    max-width: none;
    padding-left: 2.5rem;
    padding-right: 2.5rem;
  }

  .login-desktop-flat {
    background: transparent !important;
    border: 0;
    border-radius: 0;
    padding: 0;
    box-shadow: none;
    -webkit-backdrop-filter: none;
    backdrop-filter: none;
  }

  [data-testid='login-brand-area'] {
    position: relative;
    display: grid;
    min-height: 6rem;
    grid-template-columns: 1fr auto 1fr;
    align-items: end;
    margin-bottom: 1.5rem;
    text-align: left;
  }

  .login-brand-icon {
    position: absolute;
    top: -6.75rem;
    left: 50%;
    margin-bottom: 0;
    transform: translateX(-50%);
  }

  .login-brand-icon.animate-heartbeat:hover {
    animation: heartbeat-desktop 2s ease-in-out infinite;
  }

  [data-testid='login-brand-copy'] {
    grid-column-start: 1;
    text-align: left;
  }

  [data-testid='login-desktop-footer'] {
    display: flex;
  }

  .login-mobile-footer {
    display: none;
  }
}

@media (max-width: 767px) {
  .login-card-surface {
    padding: 1.5rem;
  }

  .login-background-shape {
    animation: none !important;
  }
}

:global(.dark) .login-page-scrollbar {
  scrollbar-color: rgb(255 255 255 / 0.2) transparent;
}

:global(.dark) .login-page-scrollbar::-webkit-scrollbar-track {
  background: transparent;
}

:global(.dark) .login-page-scrollbar::-webkit-scrollbar-thumb {
  background: rgb(255 255 255 / 0.2);
  border-color: transparent;
}

:global(.dark) .login-page-scrollbar::-webkit-scrollbar-thumb:hover {
  background: rgb(255 255 255 / 0.34);
}

.animate-heartbeat {
  transform-origin: center;
}

.animate-heartbeat:hover {
  animation: heartbeat 2s ease-in-out infinite;
}

@media (min-width: 1024px) {
  .login-brand-icon:hover {
    animation: heartbeat-desktop 2s ease-in-out infinite;
  }
}

@keyframes heartbeat {
  0%, 100% { transform: scale(1); }
  14% { transform: scale(1.15); }
  28% { transform: scale(1); }
  42% { transform: scale(1.1); }
  56% { transform: scale(1); }
}

@keyframes heartbeat-desktop {
  0%, 100% { transform: translateX(-50%) scale(1); }
  14% { transform: translateX(-50%) scale(1.15); }
  28% { transform: translateX(-50%) scale(1); }
  42% { transform: translateX(-50%) scale(1.1); }
  56% { transform: translateX(-50%) scale(1); }
}

@keyframes float {
  0%, 100% {
    transform: translateY(0) rotate(0deg);
    opacity: 0.1;
  }
  25% {
    transform: translateY(-20px) rotate(90deg);
    opacity: 0.15;
  }
  50% {
    transform: translateY(-10px) rotate(180deg);
    opacity: 0.1;
  }
  75% {
    transform: translateY(-30px) rotate(270deg);
    opacity: 0.2;
  }
}
</style>
