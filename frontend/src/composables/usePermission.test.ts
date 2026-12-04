import { beforeEach, describe, expect, it } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';
import {
  hasPermission,
  isReadOnlyAdminRole,
  isSuperAdminUser,
  resolvePermissionsForUser,
  usePermission,
} from './usePermission';
import { useUserStore } from '@/stores/user';
import { filterMenuItemsForUser, menuItems, requiredPermissionForAdminPath } from '@/config/menu';

describe('usePermission & RBAC helpers', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('matches backend RBAC matrix for super_admin, admin, readonly_ops and auditor', () => {
    const superAdmin = { username: 'root', role: 'super_admin' };
    expect(isSuperAdminUser(superAdmin)).toBe(true);
    expect(hasPermission(superAdmin, 'payment:update')).toBe(true);
    expect(hasPermission(superAdmin, 'refund:write')).toBe(true);
    expect(hasPermission(superAdmin, 'system:diagnostic')).toBe(true);

    const admin = { username: 'ops', role: 'admin' };
    expect(isSuperAdminUser(admin)).toBe(false);
    expect(hasPermission(admin, 'system:update')).toBe(true);
    expect(hasPermission(admin, 'payment:view')).toBe(true);
    expect(hasPermission(admin, 'refund:view')).toBe(true);
    expect(hasPermission(admin, 'ledger:resolve')).toBe(true);
    expect(hasPermission(admin, 'payment:update')).toBe(false);
    expect(hasPermission(admin, 'refund:write')).toBe(false);
    expect(hasPermission(admin, 'system:diagnostic')).toBe(false);

    const readonlyOps = { username: 'ro', role: 'readonly_ops' };
    expect(isReadOnlyAdminRole(readonlyOps.role)).toBe(true);
    expect(hasPermission(readonlyOps, 'dashboard:view')).toBe(true);
    expect(hasPermission(readonlyOps, 'system:view')).toBe(true);
    expect(hasPermission(readonlyOps, 'system:diagnostic')).toBe(true);
    expect(hasPermission(readonlyOps, 'payment:view')).toBe(true);
    expect(hasPermission(readonlyOps, 'system:update')).toBe(false);
    expect(hasPermission(readonlyOps, 'app:update')).toBe(false);
    expect(hasPermission(readonlyOps, 'refund:write')).toBe(false);

    const auditor = { username: 'audit', role: 'auditor' };
    expect(isReadOnlyAdminRole(auditor.role)).toBe(true);
    expect(hasPermission(auditor, 'dashboard:view')).toBe(true);
    expect(hasPermission(auditor, 'audit:view')).toBe(true);
    expect(hasPermission(auditor, 'ledger:read')).toBe(true);
    expect(hasPermission(auditor, 'refund:view')).toBe(true);
    expect(hasPermission(auditor, 'app:view')).toBe(false);
    expect(hasPermission(auditor, 'system:view')).toBe(false);
    expect(hasPermission(auditor, 'payment:view')).toBe(false);
    expect(hasPermission(auditor, 'ledger:resolve')).toBe(false);
    expect(hasPermission(auditor, 'refund:write')).toBe(false);
  });

  it('honors server-supplied permissions array when present', () => {
    const custom = {
      username: 'custom',
      role: 'admin',
      permissions: ['dashboard:view', 'audit:view'],
    };
    expect(resolvePermissionsForUser(custom)).toEqual(['dashboard:view', 'audit:view']);
    expect(hasPermission(custom, 'audit:view')).toBe(true);
    expect(hasPermission(custom, 'system:update')).toBe(false);
  });

  it('filters sidebar menu items and maps admin paths to required permissions', () => {
    const auditor = { username: 'audit', role: 'auditor' };
    const auditorMenu = filterMenuItemsForUser(menuItems, auditor);
    const auditorPaths = auditorMenu.flatMap((group) => (group.children ?? []).map((c) => c.path));

    expect(auditorPaths).toContain('/dashboard/overview');
    expect(auditorPaths).toContain('/audit/logs');
    expect(auditorPaths).toContain('/audit/sales');
    expect(auditorPaths).toContain('/audit/pay-cases');
    expect(auditorPaths).toContain('/market/orders');
    expect(auditorPaths).toContain('/market/refunds');

    expect(auditorPaths).not.toContain('/system/settings');
    expect(auditorPaths).not.toContain('/license/users');
    expect(auditorPaths).not.toContain('/market/products');
    expect(auditorPaths).not.toContain('/agent/list');
    expect(auditorPaths).not.toContain('/docs/api');

    expect(requiredPermissionForAdminPath('/system/settings')).toBe('system:view');
    expect(requiredPermissionForAdminPath('/apps/info')).toBe('app:view');
    expect(requiredPermissionForAdminPath('/market/refunds')).toBe('refund:view');
    expect(requiredPermissionForAdminPath('/audit/logs')).toBe('audit:view');
    expect(requiredPermissionForAdminPath('/profile/alerts')).toBe('system:view');
  });

  it('exposes reactive permission checks via usePermission composable', () => {
    const userStore = useUserStore();
    userStore.setLogin('tok', { username: 'ops', role: 'admin' });
    const { can, isSuperAdmin, isReadOnlyRole } = usePermission();

    expect(isSuperAdmin.value).toBe(false);
    expect(isReadOnlyRole.value).toBe(false);
    expect(can('system:update')).toBe(true);
    expect(can('payment:update')).toBe(false);
    expect(can('refund:write')).toBe(false);

    userStore.setLogin('tok', { username: 'audit', role: 'auditor' });
    expect(isReadOnlyRole.value).toBe(true);
    expect(can('audit:view')).toBe(true);
    expect(can('system:view')).toBe(false);
  });
});
