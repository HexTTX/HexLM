/******************************************************************************
 *  File: frontend/src/layout/navigation.test.ts
 *  Description: Frontend module for navigation test, with helpers and types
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

import { describe, expect, it } from 'vitest';
import { menuItems } from '@/config/menu';
import { getActiveChildMenuPath, getActiveParentMenu, getMobileEmptyAppToolbarMode, needsAppFilterForPath } from '@/layout/navigation';
import { pageHeaderActionsClass, pageHeaderControlsClass } from '@/layout/pageActions';

describe('layout navigation state', () => {
  it('maps app detail routes back to the dashboard parent menu', () => {
    expect(getActiveParentMenu(menuItems, '/apps/info')?.path).toBe('/dashboard');
    expect(getActiveParentMenu(menuItems, '/apps/info/advanced')?.path).toBe('/dashboard');
  });

  it('resolves the integration guide under the developer docs menu', () => {
    const docs = getActiveParentMenu(menuItems, '/docs/guide');

    expect(docs?.title).toBe('开发文档');
    expect(getActiveChildMenuPath(docs?.children, '/docs/guide')).toBe('/docs/guide');
  });

  it('falls back to the current route when no child tab owns it', () => {
    const market = getActiveParentMenu(menuItems, '/market/unknown');

    expect(getActiveChildMenuPath(market?.children, '/market/unknown')).toBe('/market/unknown');
  });

  it('places agent ledger under channel distribution and removes audit balance entry', () => {
    const agent = getActiveParentMenu(menuItems, '/agent/ledger');
    const audit = menuItems.find(item => item.path === '/audit');

    expect(agent?.path).toBe('/agent');
    expect(agent?.children?.map(item => item.title)).toEqual(['游商管理', '专属链接', '批发进卡', '佣金结算', '游商档位']);
    expect(audit?.children?.some(item => item.title === '资金明细')).toBe(false);
  });

  it('keeps the app selector on the license lists under their detail dialogs', () => {
    expect(needsAppFilterForPath('/license/cards')).toBe(true);
    expect(needsAppFilterForPath('/license/users')).toBe(true);
    expect(needsAppFilterForPath('/audit/script-errors')).toBe(true);
    expect(needsAppFilterForPath('/audit/logs')).toBe(true);
  });

  it('keeps the app selector on the price list, which follows the selected line', () => {
    expect(needsAppFilterForPath('/market/products')).toBe(true);
    expect(getMobileEmptyAppToolbarMode('/market/products', null)).toBe('collapse');
    expect(getMobileEmptyAppToolbarMode('/market/products', 'app-1')).toBe('default');
  });

  it('keeps the app selector on the store notice, one line at a time', () => {
    expect(getActiveParentMenu(menuItems, '/market/notice')?.path).toBe('/market');
    expect(needsAppFilterForPath('/market/notice')).toBe(true);
    expect(needsAppFilterForPath('/market/promotions')).toBe(true);
    expect(getMobileEmptyAppToolbarMode('/market/notice', null)).toBe('collapse');
  });

  it('keeps the app selector on the store links, one line at a time', () => {
    expect(needsAppFilterForPath('/agent/links')).toBe(true);
    expect(getMobileEmptyAppToolbarMode('/agent/links', null)).toBe('collapse');
    expect(getMobileEmptyAppToolbarMode('/agent/links', 'app-1')).toBe('default');
  });

  it('shows no app selector on the order, refund and ledger pages, which list every line', () => {
    ['/market/orders', '/market/refunds', '/audit/sales'].forEach(routePath => {
      expect(needsAppFilterForPath(routePath)).toBe(false);
      expect(getMobileEmptyAppToolbarMode(routePath, null)).toBe('default');
    });
  });

  it('shows no app selector on the pages that read no single application', () => {
    [
      '/agent/wholesale',
      '/agent/ledger',
    ].forEach(routePath => {
      expect(needsAppFilterForPath(routePath)).toBe(false);
      expect(getMobileEmptyAppToolbarMode(routePath, null)).toBe('default');
    });
  });

  it('collapses the user-profile mobile toolbar only when no application is selected', () => {
    expect(getMobileEmptyAppToolbarMode('/license/users', null)).toBe('collapse');
    expect(getMobileEmptyAppToolbarMode('/license/users', 'app-1')).toBe('default');
  });

  it('collapses the session-monitor mobile toolbar when no application is selected', () => {
    expect(getMobileEmptyAppToolbarMode('/license/monitor', null)).toBe('collapse');
  });

  it('collapses every other requested mobile toolbar when no application is selected', () => {
    [
      '/license/cards',
      '/cloud/storage',
      '/cloud/functions',
      '/cloud/config',
      '/cloud/push',
      '/cloud/links',
      '/cloud/telemetry',
      '/audit/script-errors',
      '/docs/api',
      '/system/settings',
      '/system/changelog',
      '/system/about',
    ].forEach(routePath => {
      expect(getMobileEmptyAppToolbarMode(routePath, null)).toBe('collapse');
    });
  });

  it('keeps the SDK refresh action row visible below the small-screen breakpoint', () => {
    expect(getMobileEmptyAppToolbarMode('/docs/sdk', null)).toBe('default');
  });

  it('keeps the operation-log mobile toolbar for a global action without an application', () => {
    expect(getMobileEmptyAppToolbarMode('/audit/logs', null)).toBe('full-width-global-action');
    expect(getMobileEmptyAppToolbarMode('/audit/logs', 'app-1')).toBe('default');
  });

  it('keeps page header action buttons visually grouped', () => {
    expect(pageHeaderControlsClass).toContain('flex-wrap');
    expect(pageHeaderControlsClass).toContain('gap-2');
    expect(pageHeaderActionsClass).toContain('flex-wrap');
    expect(pageHeaderActionsClass).toContain('gap-2');
    expect(pageHeaderActionsClass).not.toContain('gap-4');
  });
});
