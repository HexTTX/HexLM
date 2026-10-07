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
  ['/license/appeals', 'collapse'],
  ['/cloud/functions', 'collapse'],
  ['/cloud/config', 'collapse'],
  ['/cloud/push', 'collapse'],
  ['/cloud/storage', 'collapse'],
  ['/cloud/links', 'collapse'],
  ['/cloud/telemetry', 'collapse'],
  ['/market/products', 'collapse'],
  ['/market/notice', 'collapse'],
  ['/market/promotions', 'collapse'],
  ['/agent/links', 'collapse'],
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

// The pages that list every line get no selector; the price list, the store notice, the promotions
// and the store links follow the selected line.
export function needsAppFilterForPath(routePath: string): boolean {
  return routePath.startsWith('/license') ||
         routePath === '/dashboard/enterprise' ||
         routePath.startsWith('/cloud') ||
         routePath === '/market/products' ||
         routePath === '/market/notice' ||
         routePath === '/market/promotions' ||
         routePath === '/agent/links' ||
         routePath === '/audit/script-errors' ||
         routePath === '/audit/logs';
}

export function getMobileEmptyAppToolbarMode(routePath: string, currentAppId: string | null): MobileEmptyAppToolbarMode {
  if (currentAppId) {
    return 'default';
  }

  return mobileEmptyAppToolbarModes.get(routePath) ?? 'default';
}
