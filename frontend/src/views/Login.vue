<script setup lang="ts">
import { computed, ref, onMounted } from 'vue';
import { useRouter } from 'vue-router';
import { useUserStore } from '@/stores/user';
import { useAppStore } from '@/stores/app';
import { authApi } from '@/lib/axios';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import { accountPasswordMaxLength, accountPasswordPolicyHint, validateAccountPassword } from '@/utils/passwordPolicy';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Hexagon, Loader2, User, Lock, Sparkles, Shield, Sun, Moon } from 'lucide-vue-next';
import { getApiBaseUrl } from '@/config/api';
import { usePublicEntryTheme } from '@/composables/usePublicEntryTheme';
import { useSafeTimers, type SafeTimeoutHandle } from '@/composables/useSafeTimers';
import { useToast } from '@/composables/useToast';

const appVersion = __APP_VERSION__;
const loginCaptchaCooldownMs = 3000;

interface LoginCaptchaConfig {
  enabled: boolean;
  complexity: 'low' | 'medium' | 'high';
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
const captchaEnabled = ref(true);
const loading = ref(false);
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

const { isDark, setLight, setDark } = usePublicEntryTheme();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();
const toast = useToast();
const captchaRefreshDisabled = computed(() => captchaLoading.value || captchaLimited.value);
const captchaPlaceholderText = computed(() => captchaLimited.value ? '自动重试中' : '点击刷新');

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
  toast.warning('图形验证码加载失败，稍后自动重试', 4000);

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
    captchaEnabled.value = res.data.enabled;
  } catch (err) {
    console.warn('加载登录验证码配置失败，使用默认配置', err);
    captchaEnabled.value = true;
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

const handleLogin = async () => {
  if (loading.value) {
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
    
    appStore.reset();
    userStore.setLogin(res.data.access_token, res.data.user, res.data.expires_in);

    try {
      const csrfRes = await authApi.get('/auth/csrf-token', { timeout: 5000 });
      if (csrfRes.data.csrf_token) {
        localStorage.setItem('csrf_token', csrfRes.data.csrf_token);
      }
    } catch (csrfErr) {
      console.warn('获取 CSRF token 失败', csrfErr);
    }
    if (res.data.user?.force_password_change) {
      openForcePasswordDialog(password.value);
      return;
    }

    router.push('/');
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

const updateForcePasswordDialogOpen = (open: boolean) => {
  if (open) {
    forcePasswordDialogOpen.value = true;
    return;
  }
  forcePasswordDialogOpen.value = false;
  forcePasswordOld.value = '';
  forcePasswordNew.value = '';
  forcePasswordConfirm.value = '';
  forcePasswordError.value = '';
  password.value = '';
  userStore.logout();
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
    userStore.updateUser({ force_password_change: false });
    forcePasswordDialogOpen.value = false;
    forcePasswordOld.value = '';
    forcePasswordNew.value = '';
    forcePasswordConfirm.value = '';
    password.value = '';
    router.push('/');
  } catch (e: unknown) {
    forcePasswordError.value = getErrorMessage(e, '修改密码失败');
  } finally {
    forcePasswordSaving.value = false;
  }
};
</script>

<template>
  <div class="login-page-scrollbar relative flex h-screen min-h-screen items-start justify-center overflow-x-hidden overflow-y-auto bg-slate-100 py-8 dark:bg-gradient-to-br dark:from-slate-950 dark:via-slate-900 dark:to-slate-950 sm:py-10">
    <!-- 动态渐变背景 -->
    <div data-testid="login-background" class="fixed inset-0 pointer-events-none bg-gradient-to-br from-slate-100 via-white to-slate-200 dark:from-slate-950 dark:via-slate-900 dark:to-slate-950">
      <!-- 渐变光晕 -->
      <div class="absolute top-0 left-1/4 w-96 h-96 bg-emerald-200/50 dark:bg-emerald-500/20 rounded-full blur-3xl animate-pulse"></div>
      <div class="absolute bottom-0 right-1/4 w-96 h-96 bg-emerald-100/30 dark:bg-emerald-500/10 rounded-full blur-3xl animate-pulse" style="animation-delay: 1s;"></div>
      <div class="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[600px] h-[600px] bg-emerald-50/20 dark:bg-emerald-500/5 rounded-full blur-3xl"></div>
    </div>

    <!-- 浮动几何图形 -->
    <div data-testid="login-background-shapes" class="fixed inset-0 overflow-hidden pointer-events-none">
      <div
        v-for="shape in shapes"
        :key="shape.id"
        class="absolute opacity-10"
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

    <!-- 登录卡片 -->
    <div data-testid="login-shell" class="relative z-10 my-auto w-full max-w-md px-4">
      <!-- 玻璃态卡片 -->
      <div class="backdrop-blur-xl bg-white/80 dark:bg-white/10 border border-slate-200 dark:border-white/20 rounded-2xl shadow-2xl p-8 transform transition-all duration-500 hover:shadow-emerald-200/50 dark:hover:shadow-emerald-500/20 hover:shadow-2xl">
        <!-- Logo 区域 -->
        <div data-testid="login-brand-area" class="mb-5 text-center sm:mb-8">
          <svg data-testid="login-brand-icon" class="mx-auto mb-1.5 w-24 h-24 animate-heartbeat text-slate-800 dark:text-white drop-shadow-lg" viewBox="36 34 128 134" xmlns="http://www.w3.org/2000/svg" aria-hidden="true" focusable="false">
            <path fill="#33A95B" d="M102.3,74.78c14.89,9.06,15.28,25.6,14.68,36.06c-0.12,2.11,2.71,2.87,3.68,1c0.96-1.85,1.78-3.78,2.44-5.76c0.95-2.84,4.67-3.47,6.48-1.09c3.33,4.37,5.12,9.73,5.08,15.23c0,18.91-15.32,34.23-34.23,34.23s-34.21-15.32-34.21-34.21C68,104.13,90.44,91.21,95.42,77.23C96.43,74.42,99.76,73.23,102.3,74.78z"/>
            <path fill="currentColor" d="M99.66,164.37c-5.37,0-11.18-0.92-16.89-2.68c-6.95-2.14-13.28-5.37-18.82-9.59c-9.67-7.36-21.28-21.31-21.72-45.96c-0.05-0.9-0.34-7.43,2.18-16.1c2.44-8.4,8.1-20.55,21.21-30.7c1.27-0.99,2.93-1.31,4.55-0.88c1.83,0.48,3.42,1.87,4.15,3.62c0.79,1.89,1.72,2.16,2.07,2.2c-0.03,0-0.06,0.01-0.01,0.01h0.01c0.43-0.12,2.37-0.79,4.88-3.48c4.95-5.33,8.07-14.12,9.82-20.55c0.41-1.52,1.46-2.83,2.87-3.61c1.4-0.77,2.99-0.93,4.47-0.47c3.61,1.13,10.15,4.59,16.71,10.64c5.28,4.87,12.27,13.06,15.61,24.41c0.46,1.55-0.43,3.18-1.98,3.64c-1.55,0.46-3.18-0.43-3.64-1.98c-2.96-10.07-9.23-17.39-13.96-21.76c-6.19-5.71-11.93-8.54-14.41-9.33c-0.01,0.01-0.02,0.01-0.02,0.02C89.7,67.77,78.43,69.95,77.17,70.11c-0.68,0.08-5.66,0.45-8.25-5.76c-0.01-0.03-0.04-0.06-0.06-0.09c-9.26,7.27-15.56,16.42-18.75,27.18c-2.42,8.19-2.03,14.31-2.02,14.37c0,0.05,0.01,0.11,0.01,0.16c0.16,9.51,2.14,18.03,5.87,25.33c3.24,6.33,7.79,11.76,13.54,16.14c10.73,8.18,23.53,11.07,32.2,11.07c0.23,0,0.45,0,0.67-0.01c8.21-0.14,15.75-1.73,22.43-4.72c5.88-2.63,11.12-6.36,15.58-11.08c10.55-11.16,14.89-25.92,14.51-35.58c-0.01-0.13-0.01-0.27,0-0.41c0.7-22.7-10.68-35.31-17.52-40.82c-1.26-1.01-1.46-2.86-0.45-4.12c1.01-1.26,2.86-1.46,4.12-0.45c3.77,3.03,9.13,8.29,13.3,16.2c4.58,8.67,6.73,18.55,6.4,29.36c0.43,10.89-4.39,27.43-16.11,39.83c-4.99,5.28-10.86,9.45-17.44,12.4c-7.4,3.31-15.72,5.08-24.72,5.24C100.21,164.37,99.93,164.37,99.66,164.37z"/>
          </svg>
          <h1 class="text-3xl font-bold text-slate-800 dark:text-white">
            Hex<span class="text-emerald-500 dark:text-emerald-400">LM</span>
          </h1>
          <p class="text-slate-600 dark:text-white/60 text-sm mt-2 tracking-wide">授权管理平台</p>
        </div>

        <!-- 表单区域 -->
        <form class="space-y-4" aria-label="管理员登录" @submit.prevent="handleLogin">
          <!-- 用户名输入 -->
          <div class="relative group">
            <label for="login-username" class="block max-sm:sr-only text-sm font-medium text-slate-600 dark:text-white/70 mb-1.5 ml-1">用户名</label>
            <div 
              class="relative rounded-xl transition-all duration-300"
              :class="usernameFocused ? 'ring-2 ring-emerald-500/50 shadow-lg shadow-emerald-500/10' : ''"
            >
              <div class="absolute left-4 top-1/2 -translate-y-1/2 text-slate-400 dark:text-white/40 transition-colors duration-300" :class="usernameFocused ? 'text-emerald-500 dark:text-emerald-400' : ''">
                <User class="w-5 h-5" />
              </div>
              <Input
                id="login-username"
                name="username"
                v-model="username"
                placeholder="请输入用户名"
                autocomplete="username"
                class="h-11 pl-12 rounded-xl bg-slate-50 dark:bg-white/5 border-slate-200 dark:border-white/10 text-slate-800 dark:text-white placeholder:text-slate-400 dark:placeholder:text-white/30 focus:border-emerald-500/50 focus:bg-white dark:focus:bg-white/10 transition-all duration-300"
                @focus="usernameFocused = true"
                @blur="usernameFocused = false"
                @keyup.enter="handleLogin"
              />
            </div>
          </div>

          <!-- 密码输入 -->
          <div class="relative group">
            <label for="login-password" class="block max-sm:sr-only text-sm font-medium text-slate-600 dark:text-white/70 mb-1.5 ml-1">密码</label>
            <div 
              class="relative rounded-xl transition-all duration-300"
              :class="passwordFocused ? 'ring-2 ring-emerald-500/50 shadow-lg shadow-emerald-500/10' : ''"
            >
              <div class="absolute left-4 top-1/2 -translate-y-1/2 text-slate-400 dark:text-white/40 transition-colors duration-300" :class="passwordFocused ? 'text-emerald-500 dark:text-emerald-400' : ''">
                <Lock class="w-5 h-5" />
              </div>
              <Input
                id="login-password"
                name="password"
                v-model="password"
                type="password"
                placeholder="请输入密码"
                autocomplete="current-password"
                class="h-11 pl-12 rounded-xl bg-slate-50 dark:bg-white/5 border-slate-200 dark:border-white/10 text-slate-800 dark:text-white placeholder:text-slate-400 dark:placeholder:text-white/30 focus:border-emerald-500/50 focus:bg-white dark:focus:bg-white/10 transition-all duration-300"
                @focus="passwordFocused = true"
                @blur="passwordFocused = false"
                @keyup.enter="handleLogin"
              />
            </div>
          </div>

          <!-- 图形验证码 -->
          <div v-if="captchaEnabled" class="relative group">
            <label for="login-captcha" class="block max-sm:sr-only text-sm font-medium text-slate-600 dark:text-white/70 mb-1.5 ml-1">图形验证码</label>
            <div data-testid="login-captcha-row" class="grid grid-cols-[100px_minmax(0,1fr)] items-center gap-3 sm:grid-cols-[minmax(0,1fr)_160px] sm:items-center">
              <div
                data-testid="login-captcha-input"
                class="relative order-2 rounded-xl transition-all duration-300 sm:order-1"
                :class="captchaFocused ? 'ring-2 ring-emerald-500/50 shadow-lg shadow-emerald-500/10' : ''"
              >
                <div class="absolute left-4 top-1/2 -translate-y-1/2 text-slate-400 dark:text-white/40 transition-colors duration-300" :class="captchaFocused ? 'text-emerald-500 dark:text-emerald-400' : ''">
                  <Shield class="w-5 h-5" />
                </div>
                <Input
                  id="login-captcha"
                  name="captcha"
                  v-model="captcha"
                  placeholder="请输入验证码"
                  autocomplete="off"
                  class="h-11 pl-12 rounded-xl bg-slate-50 dark:bg-white/5 border-slate-200 dark:border-white/10 text-slate-800 dark:text-white placeholder:text-slate-400 dark:placeholder:text-white/30 focus:border-emerald-500/50 focus:bg-white dark:focus:bg-white/10 transition-all duration-300"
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
                class="order-1 flex h-11 w-full items-center justify-center overflow-hidden rounded-xl border-0 bg-transparent p-0 transition-opacity focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-emerald-500/50 disabled:opacity-70 sm:order-2 sm:w-[160px]"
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
            :disabled="loading"
            class="w-full h-11 text-base font-semibold bg-emerald-500 hover:bg-emerald-600 transition-all duration-300 shadow-lg shadow-emerald-500/30 hover:shadow-xl hover:shadow-emerald-500/40 transform hover:-translate-y-0.5 active:translate-y-0"
          >
            <Loader2 v-if="loading" class="mr-2 h-5 w-5 animate-spin" />
            <span v-else>登 录</span>
          </Button>
        </form>

        <!-- 底部装饰 -->
        <div data-testid="login-footer" class="mt-5 pt-6 border-t border-slate-200 text-center dark:border-white/10 sm:mt-8">
          <p class="text-slate-500 dark:text-white/40 text-xs">
            安全登录 · 数据加密传输
          </p>
        </div>
      </div>

      <!-- 版本信息 -->
      <div class="text-center mt-6 text-slate-400 dark:text-white/30 text-xs">
        <span>v{{ appVersion }}</span>
        <span class="mx-2">·</span>
        <span>© 2025 HexLM</span>
      </div>
    </div>

    <Dialog :open="forcePasswordDialogOpen" @update:open="updateForcePasswordDialogOpen">
      <DialogContent class="max-w-md">
        <div data-testid="force-password-change-dialog">
          <DialogHeader>
            <DialogTitle>必须修改密码</DialogTitle>
            <DialogDescription>
              管理员已要求此账户在继续使用前更新登录密码。
            </DialogDescription>
          </DialogHeader>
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
              />
            </div>
            <div class="space-y-2">
              <div class="flex items-center justify-between gap-3">
                <label class="text-sm font-medium text-slate-700 dark:text-slate-200" for="force-password-change-new">新密码</label>
                <span class="text-xs text-muted-foreground">{{ accountPasswordPolicyHint }}</span>
              </div>
              <Input
                id="force-password-change-new"
                v-model="forcePasswordNew"
                type="password"
                autocomplete="new-password"
                :maxlength="accountPasswordMaxLength"
                data-testid="force-password-change-new"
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
              />
            </div>
            <p v-if="forcePasswordError" class="text-sm text-destructive">{{ forcePasswordError }}</p>
          </div>
          <DialogFooter class="mt-5">
            <Button
              :disabled="forcePasswordSaving"
              class="w-full"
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
        class="absolute top-4 right-4 p-3 rounded-full bg-white/80 dark:bg-slate-800/80 border border-slate-200 dark:border-slate-700 shadow-lg hover:scale-110 transition-transform duration-200"
    >
        <Sun class="w-5 h-5 text-amber-500" />
    </button>
    <button
        v-else
        type="button"
        aria-label="切换为深色模式"
        @click="setDark"
        class="absolute top-4 right-4 p-3 rounded-full bg-white/80 dark:bg-slate-800/80 border border-slate-200 dark:border-slate-700 shadow-lg hover:scale-110 transition-transform duration-200"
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

@keyframes heartbeat {
  0%, 100% { transform: scale(1); }
  14% { transform: scale(1.15); }
  28% { transform: scale(1); }
  42% { transform: scale(1.1); }
  56% { transform: scale(1); }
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
