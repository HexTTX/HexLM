/******************************************************************************
 *  File: frontend/src/stores/user.ts
 *  Description: Frontend module for user, exporting UserInfo, useUserStore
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

import { defineStore } from 'pinia';
import { ref } from 'vue';

export interface UserInfo {
  id?: string;
  username: string;
  role: string;
  permissions?: string[];
  email?: string;
  force_password_change?: boolean;
  // 游商的委托权限（能力格名称），只在游商登录时有
  granted_cfg?: string[];
  // An agent's kind, Promoter or Wholesaler; only wholesalers see the wholesale price list.
  agent_kind?: string;
  // The organization an enterprise admin manages, from /auth/me; absent for every other role.
  organization?: UserOrganization;
}

export interface UserOrganization {
  id: string;
  name: string;
  status: 'active' | 'disabled';
  line_name: string;
}

export const useUserStore = defineStore('user', () => {
  const token = ref('');
  const tokenExpiresAt = ref(0);
  const user = ref<UserInfo | null>(null);

  // Access Token 与用户资料仅保留在内存；刷新页面后通过 HttpOnly Cookie 恢复。
  localStorage.removeItem('token');
  localStorage.removeItem('refresh_token');
  localStorage.removeItem('user');
  localStorage.removeItem('token_expires_at');

  function setLogin(newToken: string, newUser: UserInfo, expiresIn?: number) {
    token.value = newToken;
    user.value = newUser;
    tokenExpiresAt.value = expiresIn ? Date.now() + expiresIn * 1000 : 0;
  }

  function updateAccessToken(newToken: string, expiresIn?: number) {
    token.value = newToken;
    tokenExpiresAt.value = expiresIn ? Date.now() + expiresIn * 1000 : 0;
  }

  function updateTokens(newToken: string) {
    token.value = newToken;
    tokenExpiresAt.value = 0;
  }

  // 新增：仅更新用户信息而不改变 Token
  function updateUser(newUser: Partial<UserInfo>) {
    if (user.value) {
      user.value = { ...user.value, ...newUser };
    }
  }

  function logout() {
    token.value = '';
    tokenExpiresAt.value = 0;
    user.value = null;
    localStorage.removeItem('token');
    localStorage.removeItem('refresh_token');
    localStorage.removeItem('user');
    localStorage.removeItem('csrf_token');
    localStorage.removeItem('token_expires_at');
  }
  return { token, tokenExpiresAt, user, setLogin, updateAccessToken, updateTokens, updateUser, logout };
});
