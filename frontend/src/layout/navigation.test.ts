import { describe, expect, it } from 'vitest';
import { menuItems } from '@/config/menu';
import { getActiveChildMenuPath, getActiveParentMenu, needsAppFilterForPath } from '@/layout/navigation';
import { pageHeaderActionsClass, pageHeaderControlsClass } from '@/layout/pageActions';

describe('layout navigation state', () => {
  it('maps app detail routes back to the dashboard parent menu', () => {
    expect(getActiveParentMenu(menuItems, '/apps/info')?.path).toBe('/dashboard');
    expect(getActiveParentMenu(menuItems, '/apps/info/advanced')?.path).toBe('/dashboard');
    expect(getActiveParentMenu(menuItems, '/apps/announcement')?.path).toBe('/dashboard');
  });

  it('keeps the closest child tab active for deeper routes', () => {
    const market = getActiveParentMenu(menuItems, '/market/payment/add');
    const docs = getActiveParentMenu(menuItems, '/docs/sdk/python');
    const cloud = getActiveParentMenu(menuItems, '/cloud/push/settings');

    expect(getActiveChildMenuPath(market?.children, '/market/payment/add')).toBe('/market/payment');
    expect(getActiveChildMenuPath(market?.children, '/market/payment/edit/pay_001')).toBe('/market/payment');
    expect(getActiveChildMenuPath(docs?.children, '/docs/sdk/python')).toBe('/docs/sdk');
    expect(getActiveChildMenuPath(cloud?.children, '/cloud/push/settings')).toBe('/cloud/push');
  });

  it('falls back to the current route when no child tab owns it', () => {
    const market = getActiveParentMenu(menuItems, '/market/unknown');

    expect(getActiveChildMenuPath(market?.children, '/market/unknown')).toBe('/market/unknown');
  });

  it('places agent ledger under channel distribution and removes audit balance entry', () => {
    const agent = getActiveParentMenu(menuItems, '/agent/ledger');
    const audit = menuItems.find(item => item.path === '/audit');

    expect(agent?.path).toBe('/agent');
    expect(agent?.children?.map(item => item.title)).toEqual(['代理管理', '供货管理', '提卡审计', '代理流水']);
    expect(audit?.children?.some(item => item.title === '资金明细')).toBe(false);
  });

  it('shows the global app selector for agent ledger like agent audit', () => {
    expect(needsAppFilterForPath('/agent/audit')).toBe(true);
    expect(needsAppFilterForPath('/agent/ledger')).toBe(true);
  });

  it('keeps page header action buttons visually grouped', () => {
    expect(pageHeaderControlsClass).toContain('flex-wrap');
    expect(pageHeaderControlsClass).toContain('gap-2');
    expect(pageHeaderActionsClass).toContain('flex-wrap');
    expect(pageHeaderActionsClass).toContain('gap-2');
    expect(pageHeaderActionsClass).not.toContain('gap-4');
  });
});
