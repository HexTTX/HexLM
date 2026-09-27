/******************************************************************************
 *  File: frontend/src/layout/navigation.ts
 *  Description: Frontend module for navigation, exporting MobileEmptyAppToolbarMode, pathMatchesMenuPrefix, getActiveParentMenu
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

import type { MenuChildItem, MenuItem } from '@/config/menu';

const dashboardManagedPrefixes = ['/apps/'];
const mobileEmptyAppToolbarModes = new Map<string, Exclude<MobileEmptyAppToolbarMode, 'default'>>([
  ['/license/users', 'collapse'],
  ['/license/cards', 'collapse'],
  ['/license/monitor', 'collapse'],
  ['/cloud/functions', 'collapse'],
  ['/cloud/config', 'collapse'],
  ['/cloud/push', 'collapse'],
  ['/cloud/storage', 'collapse'],
  ['/market/products', 'collapse'],
  ['/market/promotions', 'collapse'],
  ['/market/orders', 'collapse'],
  ['/agent/supply', 'collapse'],
  ['/agent/audit', 'collapse'],
  ['/agent/ledger', 'collapse'],
  ['/audit/sales', 'collapse'],
  ['/audit/activations', 'collapse'],
  ['/audit/script-errors', 'collapse'],
  ['/audit/logs', 'full-width-global-action'],
  ['/docs/api', 'collapse'],
  ['/system/settings', 'collapse'],
  ['/system/changelog', 'collapse'],
  ['/system/about', 'collapse'],
]);

export type MobileEmptyAppToolbarMode = 'default' | 'collapse' | 'full-width-global-action';

export function pathMatchesMenuPrefix(routePath: string, menuPath: string): boolean {
  return routePath === menuPath || routePath.startsWith(`${menuPath}/`);
}

export function getActiveParentMenu(items: MenuItem[], routePath: string): MenuItem | undefined {
  const dashboardMenu = items.find(item => item.path === '/dashboard');
  if (dashboardManagedPrefixes.some(prefix => routePath.startsWith(prefix))) {
    return dashboardMenu;
  }

  return items.find(item => pathMatchesMenuPrefix(routePath, item.path));
}

export function getActiveChildMenuPath(children: MenuChildItem[] | undefined, routePath: string): string {
  if (!children?.length) {
    return routePath;
  }

  const matches = children
    .filter(child => pathMatchesMenuPrefix(routePath, child.path))
    .sort((left, right) => right.path.length - left.path.length);

  return matches[0]?.path ?? routePath;
}

export function needsAppFilterForPath(routePath: string): boolean {
  // Detail pages show one identity or one batch; switching lines there would change nothing.
  if (routePath.startsWith('/license/users/') || routePath.startsWith('/license/cards/')) return false;
  return routePath.startsWith('/license') ||
         routePath.startsWith('/cloud') ||
         routePath.startsWith('/market') ||
         routePath.startsWith('/audit') ||
         routePath === '/agent/supply' ||
         routePath === '/agent/audit' ||
         routePath === '/agent/ledger';
}

export function getMobileEmptyAppToolbarMode(routePath: string, currentAppId: string | null): MobileEmptyAppToolbarMode {
  if (currentAppId) {
    return 'default';
  }

  return mobileEmptyAppToolbarModes.get(routePath) ?? 'default';
}
