import { defineStore } from 'pinia';
import { ref } from 'vue';

interface UserInfo {
  id?: string;
  username: string;
  role: string;
  email?: string;
  force_password_change?: boolean;
}

export const useUserStore = defineStore('user', () => {
  const token = ref(localStorage.getItem('token') || '');

  // 安全解析 user json
  let parsedUser: UserInfo | null = null;
  try {
    const userStr = localStorage.getItem('user');
    if (userStr) {
      parsedUser = JSON.parse(userStr);
    }
  } catch (e) {
    console.error("Failed to parse user info", e);
  }

  const user = ref<UserInfo | null>(parsedUser);

  // 迁移后主动清理旧版遗留的 refresh_token 本地存储
  localStorage.removeItem('refresh_token');

  function setLogin(newToken: string, newUser: UserInfo, expiresIn?: number) {
    token.value = newToken;
    user.value = newUser;
    localStorage.setItem('token', newToken);
    localStorage.setItem('user', JSON.stringify(newUser));
    localStorage.removeItem('refresh_token');
    
    // 存储 Token 过期时间戳
    if (expiresIn) {
      const expiresAt = Date.now() + expiresIn * 1000;
      localStorage.setItem('token_expires_at', String(expiresAt));
    }
  }

  function updateAccessToken(newToken: string, expiresIn?: number) {
    token.value = newToken;
    localStorage.setItem('token', newToken);
    
    if (expiresIn) {
      const expiresAt = Date.now() + expiresIn * 1000;
      localStorage.setItem('token_expires_at', String(expiresAt));
    }
  }

  function updateTokens(newToken: string) {
    token.value = newToken;
    localStorage.setItem('token', newToken);
  }

  // 新增：仅更新用户信息而不改变 Token
  function updateUser(newUser: Partial<UserInfo>) {
    if (user.value) {
      user.value = { ...user.value, ...newUser };
      localStorage.setItem('user', JSON.stringify(user.value));
    }
  }

  function logout() {
    token.value = '';
    user.value = null;
    localStorage.removeItem('token');
    localStorage.removeItem('refresh_token');
    localStorage.removeItem('user');
    localStorage.removeItem('csrf_token');
    localStorage.removeItem('token_expires_at');
  }
  return { token, user, setLogin, updateAccessToken, updateTokens, updateUser, logout };
});
