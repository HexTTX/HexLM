import type { MenuChildItem, MenuItem } from '@/config/menu';

const dashboardManagedPrefixes = ['/apps/'];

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
  return routePath.startsWith('/license') ||
         routePath.startsWith('/cloud') ||
         routePath.startsWith('/market') ||
         routePath.startsWith('/audit') ||
         routePath === '/agent/supply' ||
         routePath === '/agent/audit' ||
         routePath === '/agent/ledger';
}
