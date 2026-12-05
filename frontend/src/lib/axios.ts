/******************************************************************************
 *  File: frontend/src/lib/axios.ts
 *  Description: Frontend module for axios, exporting ApiError, authApi, publicApi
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

import axios, { AxiosError, type InternalAxiosRequestConfig } from 'axios';
import { useUserStore, type UserInfo } from '@/stores/user';
import { getApiBaseUrl, getApiBaseUrlWithVersion } from '@/config/api';
import { useToast } from '@/composables/useToast';
import { backendDown } from '@/lib/backendHealth';

// ==================== API 错误类型 ====================

export interface ApiError {
  status: number;
  code?: string;
  message: string;
  data?: unknown;
}

interface RetryableRequestConfig extends InternalAxiosRequestConfig {
  _retry?: boolean;
  _csrfRetry?: boolean;
}

const RETRYABLE_CSRF_ERRORS = new Set(['缺少 CSRF token', 'CSRF token 验证失败']);

export function isApiError(error: unknown): error is ApiError {
  if (typeof error !== 'object' || error === null || error instanceof Error) {
    return false;
  }
  const candidate = error as Record<string, unknown>;
  if ('isAxiosError' in candidate || 'response' in candidate || 'config' in candidate) {
    return false;
  }
  return typeof candidate.status === 'number' && typeof candidate.message === 'string';
}

// ==================== Axios 实例配置 ====================

const api = axios.create({
  baseURL: getApiBaseUrlWithVersion(),
  timeout: 30000, // 增加超时时间
  withCredentials: true, // 启用凭据发送，允许浏览器自动发送 Cookie
});

export const authApi = axios.create({
  baseURL: getApiBaseUrl(),
  timeout: 30000,
  withCredentials: true,
});

// 游客/安装/商店等公开接口：无 token 刷新拦截器，避免公开页面被登录态逻辑影响。
export const publicApi = axios.create({
  baseURL: getApiBaseUrl(),
  timeout: 10000,
  withCredentials: true,
});

// 文档工具页的原始请求接口：允许调用 /api/v1、/ping 等不同前缀。
export const toolApi = axios.create({
  baseURL: getApiBaseUrl(),
  timeout: 30000,
  withCredentials: true,
});

// ==================== Token 刷新状态管理 ====================

let isRefreshing = false;
type RefreshSubscriber = {
  resolve: (token: string, expiresIn?: number) => void;
  reject: (error: ApiError) => void;
};

let refreshSubscribers: RefreshSubscriber[] = [];
let authRedirectHandler: (() => void | Promise<unknown>) | null = null;
let sessionRestorePromise: Promise<boolean> | null = null;

export function setAuthRedirectHandler(handler: () => void | Promise<unknown>) {
  authRedirectHandler = handler;
}

function subscribeTokenRefresh(subscriber: RefreshSubscriber) {
  refreshSubscribers.push(subscriber);
}

function onRefreshed(token: string, expiresIn?: number) {
  const subscribers = refreshSubscribers;
  refreshSubscribers = [];
  subscribers.forEach(subscriber => subscriber.resolve(token, expiresIn));
}

function onRefreshFailed(error: ApiError) {
  const subscribers = refreshSubscribers;
  refreshSubscribers = [];
  subscribers.forEach(subscriber => subscriber.reject(error));
}

async function redirectToLogin() {
  if (authRedirectHandler) {
    await authRedirectHandler();
    return;
  }

  window.location.assign('/login');
}

function getResponseMessage(error: AxiosError<{ error?: string; message?: string }>): string {
  return error.response?.data?.error || error.response?.data?.message || '';
}

// ==================== 网络错误统一提示 ====================

const toast = useToast();

let lastNetworkToastAt = 0;
const NETWORK_TOAST_THROTTLE_MS = 3000;

// 网络层失败（后端不可达 / 超时）时给用户统一反馈。节流避免并发请求
// 同时失败弹出多个 toast；全局横幅已呈现连接中断时不再重复打扰。
function notifyNetworkError(error: ApiError): void {
  // Requests canceled by a view (for example while switching maps) are expected
  // control flow and must not be presented as a connectivity failure.
  if (error.code === 'ERR_CANCELED') return;
  if (backendDown.value) return;
  const now = Date.now();
  if (now - lastNetworkToastAt < NETWORK_TOAST_THROTTLE_MS) return;
  lastNetworkToastAt = now;
  const message = error.code === 'TIMEOUT' ? '请求超时，请检查网络' : '网络错误，请检查连接';
  toast.error(message, 3000);
}

function isNetworkError(error: ApiError): boolean {
  return error.status === 0;
}

// 后端连通性探测实现：网络层失败（无响应 / 超时）或 5xx 响应视为不可达。
// 5xx 之所以也算不可达，是因为经反向代理（生产 nginx / 开发 vite proxy）访问
// 时，后端宕机会表现为 5xx（如 500/502/504）而不是网络错误；后端返回 4xx
// 则说明服务在线（只是该路径有问题）。注入 lib/backendHealth 的轮询调度。
export async function pingBackend(): Promise<boolean> {
  try {
    await publicApi.get('/ping');
    return true;
  } catch (error) {
    const apiError = createApiErrorFromAxios(error);
    if (apiError.status === 0) return false;
    return apiError.status < 500;
  }
}

function isInactiveAgentAuthError(error: AxiosError<{ error?: string; message?: string }>): boolean {
  if (error.response?.status !== 403) return false;
  const message = getResponseMessage(error);
  return message.includes('账户未激活') || message.includes('代理账号尚未启用');
}

async function logoutForInactiveAgent(error: AxiosError<{ error?: string; message?: string }>) {
  if (!isInactiveAgentAuthError(error)) return false;
  const userStore = useUserStore();
  userStore.logout();
  await redirectToLogin();
  return true;
}

// ==================== Token 过期判断 ====================

// 检查 Token 是否即将过期（使用存储的时间戳，比解析 JWT 更高效）
function isTokenExpiringSoon(): boolean {
  const userStore = useUserStore();
  return !userStore.tokenExpiresAt || Date.now() + 600000 > userStore.tokenExpiresAt;
}

// ==================== Token 刷新 ====================

async function refreshToken(): Promise<{ token: string; expiresIn: number }> {
  const userStore = useUserStore();

  try {
    const response = await authApi.post('/auth/refresh', {});

    const newToken = response.data.access_token;
    const expiresIn = response.data.expires_in;

    // 更新 Token 和过期时间
    userStore.updateAccessToken(newToken, expiresIn);

    return { token: newToken, expiresIn };
  } catch (error) {
    const apiError = createApiErrorFromAxios(error);
    // 后端不可达（网络层失败）不是认证失败：保留登录态，不登出、不跳转，
    // 由全局连接检测横幅呈现当前状态；后端恢复后下一次刷新可自动成功。
    if (isNetworkError(apiError)) {
      throw apiError;
    }
    userStore.logout();
    await redirectToLogin();
    throw apiError;
  }
}

function createTokenRefreshError(): ApiError {
  return createApiError(401, 'TOKEN_REFRESH_FAILED', '登录已过期，请重新登录');
}

async function refreshRequestToken(config: InternalAxiosRequestConfig): Promise<InternalAxiosRequestConfig> {
  isRefreshing = true;
  try {
    const { token, expiresIn } = await refreshToken();
    isRefreshing = false;
    onRefreshed(token, expiresIn);
    config.headers.Authorization = `Bearer ${token}`;
    return config;
  } catch (error) {
    isRefreshing = false;
    const apiError = createApiErrorFromAxios(error);
    if (isNetworkError(apiError)) {
      onRefreshFailed(apiError);
      throw apiError;
    }
    const refreshError = createTokenRefreshError();
    onRefreshFailed(refreshError);
    throw refreshError;
  }
}

function waitForRequestToken(config: InternalAxiosRequestConfig): Promise<InternalAxiosRequestConfig> {
  return new Promise((resolve, reject) => {
    subscribeTokenRefresh({
      resolve: (token: string) => {
        config.headers.Authorization = `Bearer ${token}`;
        resolve(config);
      },
      reject,
    });
  });
}

async function attachRequestAuth(
  config: RetryableRequestConfig,
  userStore: ReturnType<typeof useUserStore>,
): Promise<InternalAxiosRequestConfig> {
  if (!userStore.token) return config;
  if (config._retry || !isTokenExpiringSoon()) {
    config.headers.Authorization = `Bearer ${userStore.token}`;
    return config;
  }
  if (!isRefreshing) return refreshRequestToken(config);
  return waitForRequestToken(config);
}

function attachCsrfToken(config: InternalAxiosRequestConfig): InternalAxiosRequestConfig {
  const method = config.method?.toLowerCase();
  if (!method || method === 'get' || method === 'head' || method === 'options') return config;
  const csrfToken = localStorage.getItem('csrf_token');
  if (csrfToken) config.headers['X-CSRF-Token'] = csrfToken;
  return config;
}

function syncCsrfTokenFromResponse(response: { data?: { csrf_token?: string; csrf_token_body?: string } }): void {
  const csrfToken = response.data?.csrf_token || response.data?.csrf_token_body;
  if (csrfToken) {
    localStorage.setItem('csrf_token', csrfToken);
  }
}

// 页面刷新后用 HttpOnly Refresh Cookie 恢复内存认证状态。
export async function restoreAuthSession(): Promise<boolean> {
  const userStore = useUserStore();
  if (userStore.token && userStore.user) return true;
  if (sessionRestorePromise) return sessionRestorePromise;

  sessionRestorePromise = (async () => {
    try {
      const refreshResponse = await authApi.post('/auth/refresh', {});
      const accessToken = refreshResponse.data.access_token as string | undefined;
      const expiresIn = refreshResponse.data.expires_in as number | undefined;
      if (!accessToken || !expiresIn) return false;

      userStore.updateAccessToken(accessToken, expiresIn);
      const profileResponse = await authApi.get<UserInfo>('/auth/me');
      userStore.setLogin(accessToken, profileResponse.data, expiresIn);
      return true;
    } catch (error) {
      const apiError = createApiErrorFromAxios(error);
      // 后端不可达不是会话失效：保留现有登录态，由全局连接检测呈现状态。
      if (isNetworkError(apiError)) {
        return false;
      }
      userStore.logout();
      return false;
    } finally {
      sessionRestorePromise = null;
    }
  })();

  return sessionRestorePromise;
}

// authApi 用于 /auth/*，需要在资料页等已登录场景携带 token 和 CSRF 头，但不挂载自动刷新逻辑。
authApi.interceptors.request.use((config) => {
  const userStore = useUserStore();
  if (userStore.token) {
    config.headers.Authorization = `Bearer ${userStore.token}`;
  }
  return attachCsrfToken(config);
});

authApi.interceptors.response.use(
  (response) => {
    syncCsrfTokenFromResponse(response);
    return response;
  },
  async (error: AxiosError<{ error?: string; message?: string; csrf_token?: string }>) => {
    const originalRequest = error.config as RetryableRequestConfig | undefined;
    if (await logoutForInactiveAgent(error)) {
      throw createApiErrorFromAxios(error);
    }
    const csrfResponse = retryCsrfRequest(authApi, error, originalRequest);
    if (csrfResponse) return csrfResponse;
    throw createApiErrorFromAxios(error);
  },
);

// ==================== 请求拦截器 ====================

api.interceptors.request.use(async (config) => {
  const userStore = useUserStore();
  return attachCsrfToken(await attachRequestAuth(config as RetryableRequestConfig, userStore));
});

// ==================== 响应拦截器 ====================

async function refreshAndRetryRequest(originalRequest: RetryableRequestConfig) {
  isRefreshing = true;
  let nextToken: string;
  try {
    const { token, expiresIn } = await refreshToken();
    nextToken = token;
    // Release the refresh lock before replaying so concurrent 401s never wait on an already-flushed queue.
    isRefreshing = false;
    onRefreshed(token, expiresIn);
  } catch (error) {
    isRefreshing = false;
    const apiError = createApiErrorFromAxios(error);
    if (isNetworkError(apiError)) {
      onRefreshFailed(apiError);
      throw apiError;
    }
    const refreshError = createTokenRefreshError();
    onRefreshFailed(refreshError);
    throw refreshError;
  }

  // Replay outside the refresh try/catch so business 4xx/5xx responses keep their real status and message.
  originalRequest.headers.Authorization = `Bearer ${nextToken}`;
  return api(originalRequest);
}

function waitForRetryRequest(originalRequest: RetryableRequestConfig) {
  return new Promise((resolve, reject) => {
    subscribeTokenRefresh({
      resolve: (token: string) => {
        originalRequest.headers.Authorization = `Bearer ${token}`;
        resolve(api(originalRequest));
      },
      reject,
    });
  });
}

async function recoverUnauthorizedRequest(
  error: AxiosError,
  originalRequest?: RetryableRequestConfig,
) {
  if (error.response?.status !== 401 || !originalRequest) return undefined;
  const userStore = useUserStore();
  if (originalRequest._retry) {
    userStore.logout();
    await redirectToLogin();
    return undefined;
  }
  originalRequest._retry = true;
  if (!isRefreshing && userStore.token) return refreshAndRetryRequest(originalRequest);
  if (isRefreshing) return waitForRetryRequest(originalRequest);
  userStore.logout();
  await redirectToLogin();
  return undefined;
}

function retryCsrfRequest(
  client: typeof api,
  error: AxiosError<{ error?: string; message?: string; csrf_token?: string }>,
  originalRequest?: RetryableRequestConfig,
) {
  if (
    error.response?.status !== 403 ||
    !originalRequest ||
    originalRequest._csrfRetry ||
    !RETRYABLE_CSRF_ERRORS.has(error.response.data?.error ?? '')
  ) {
    return undefined;
  }
  const newCsrfToken = error.response.data?.csrf_token;
  if (!newCsrfToken) return undefined;
  originalRequest._csrfRetry = true;
  localStorage.setItem('csrf_token', newCsrfToken);
  originalRequest.headers['X-CSRF-Token'] = newCsrfToken;
  return client(originalRequest);
}

api.interceptors.response.use(
  (response) => {
    syncCsrfTokenFromResponse(response);
    return response;
  },
  async (error: AxiosError<{ error?: string; message?: string; csrf_token?: string }>) => {
    const originalRequest = error.config as RetryableRequestConfig | undefined;

    if (await logoutForInactiveAgent(error)) {
      throw createApiErrorFromAxios(error);
    }

    const unauthorizedResponse = await recoverUnauthorizedRequest(error, originalRequest);
    if (unauthorizedResponse) return unauthorizedResponse;

    const csrfResponse = retryCsrfRequest(api, error, originalRequest);
    if (csrfResponse) return csrfResponse;

    // 统一错误格式
    const apiError = createApiErrorFromAxios(error);
    if (isNetworkError(apiError)) {
      notifyNetworkError(apiError);
    }
    throw apiError;
  }
);

// ==================== 辅助函数 ====================

function createApiError(status: number, code: string | undefined, message: string): ApiError {
  return { status, code, message };
}

function createApiErrorFromAxios(error: unknown): ApiError {
  if (isApiError(error)) {
    return error;
  }
  if (typeof error !== 'object' || error === null) {
    return { status: 0, code: 'NETWORK_ERROR', message: '网络错误，请检查连接' };
  }
  const axiosError = error as AxiosError<{ error?: string; message?: string }>;
  if (axiosError.response) {
    const { status, data } = axiosError.response;
    return {
      status,
      code: undefined,
      message: data?.error || data?.message || axiosError.message || '请求失败',
      data,
    };
  }

  if (axiosError.code === 'ECONNABORTED') {
    return { status: 0, code: 'TIMEOUT', message: '请求超时，请检查网络' };
  }

  if (axiosError.code === 'ERR_CANCELED' || axiosError.name === 'CanceledError' || (axiosError as { __CANCEL__?: boolean }).__CANCEL__) {
    return { status: 0, code: 'ERR_CANCELED', message: '请求已取消' };
  }

  return { status: 0, code: 'NETWORK_ERROR', message: '网络错误，请检查连接' };
}

export default api;
