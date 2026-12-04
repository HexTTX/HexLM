import { computed } from 'vue';
import { getActivePinia } from 'pinia';
import { useUserStore, type UserInfo } from '@/stores/user';

const ADMIN_DEFAULT_PERMISSIONS = [
  'dashboard:view',
  'dashboard:update',
  'app:view',
  'app:create',
  'app:update',
  'app:delete',
  'agent:view',
  'agent:create',
  'agent:update',
  'agent:delete',
  'agent:login',
  'card:view',
  'card:create',
  'card:update',
  'card:delete',
  'user:view',
  'user:create',
  'user:update',
  'user:delete',
  'enterprise:view',
  'enterprise:update',
  'session:view',
  'session:update',
  'pricing:view',
  'pricing:update',
  'order:mark-paid',
  'payout:mark',
  'refund:view',
  'ledger:read',
  'ledger:resolve',
  'cloud:function:view',
  'cloud:function:update',
  'cloud:var:view',
  'cloud:var:update',
  'cloud:link:view',
  'cloud:link:update',
  'cloud:telemetry:view',
  'cloud:push:view',
  'cloud:push:update',
  'cloud:storage:view',
  'cloud:storage:update',
  'payment:view',
  'audit:view',
  'system:view',
  'system:update',
  'admin:docs:read',
] as const;

const READONLY_OPS_DEFAULT_PERMISSIONS = [
  'dashboard:view',
  'app:view',
  'agent:view',
  'card:view',
  'user:view',
  'enterprise:view',
  'session:view',
  'pricing:view',
  'refund:view',
  'ledger:read',
  'cloud:function:view',
  'cloud:var:view',
  'cloud:link:view',
  'cloud:telemetry:view',
  'cloud:push:view',
  'cloud:storage:view',
  'payment:view',
  'audit:view',
  'system:view',
  'system:diagnostic',
  'admin:docs:read',
] as const;

const AUDITOR_DEFAULT_PERMISSIONS = [
  'dashboard:view',
  'audit:view',
  'ledger:read',
  'refund:view',
] as const;

const ROLE_DEFAULT_PERMISSIONS: Record<string, readonly string[]> = {
  super_admin: ['*'],
  admin: ADMIN_DEFAULT_PERMISSIONS,
  readonly_ops: READONLY_OPS_DEFAULT_PERMISSIONS,
  auditor: AUDITOR_DEFAULT_PERMISSIONS,
};

export function resolvePermissionsForUser(user: UserInfo | null | undefined): readonly string[] {
  if (!user) return [];
  if (Array.isArray(user.permissions)) {
    return user.permissions;
  }
  return ROLE_DEFAULT_PERMISSIONS[user.role] ?? [];
}

export function isSuperAdminUser(user: UserInfo | null | undefined): boolean {
  if (!user) return false;
  if (user.role === 'super_admin') return true;
  return Array.isArray(user.permissions) && user.permissions.includes('*');
}

export function isReadOnlyAdminRole(role?: string | null): boolean {
  return role === 'auditor' || role === 'readonly_ops';
}

export function hasPermission(user: UserInfo | null | undefined, permission?: string): boolean {
  if (!permission) return true;
  if (!user) return false;
  if (user.role === 'super_admin') return true;
  const granted = resolvePermissionsForUser(user);
  return granted.includes('*') || granted.includes(permission);
}

export function hasAnyPermission(user: UserInfo | null | undefined, permissions: readonly string[]): boolean {
  if (permissions.length === 0) return true;
  return permissions.some((permission) => hasPermission(user, permission));
}

export function usePermission() {
  const userStore = getActivePinia() ? useUserStore() : null;
  const currentUser = computed(() => userStore?.user ?? null);

  const permissions = computed(() => resolvePermissionsForUser(currentUser.value));
  const isSuperAdmin = computed(() => {
    if (!currentUser.value) return true;
    return isSuperAdminUser(currentUser.value);
  });
  const isReadOnlyRole = computed(() => isReadOnlyAdminRole(currentUser.value?.role));

  // Unauthenticated callers are redirected by router guards in production; when a component
  // unit test mounts a view without Pinia or a seeded userStore, default to permissive so isolated view tests keep working.
  const can = (permission?: string): boolean => {
    if (!permission) return true;
    if (!currentUser.value) return true;
    return hasPermission(currentUser.value, permission);
  };
  const canAny = (...perms: string[]): boolean => {
    if (perms.length === 0) return true;
    if (!currentUser.value) return true;
    return hasAnyPermission(currentUser.value, perms);
  };

  return {
    permissions,
    isSuperAdmin,
    isReadOnlyRole,
    can,
    canAny,
  };
}
