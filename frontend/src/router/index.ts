/******************************************************************************
 *  File: frontend/src/router/index.ts
 *  Description: Frontend module for index, exporting getAdminRouteLoader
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

import { createRouter, createWebHistory, useRoute, type RouteRecordRaw } from 'vue-router';
import { h, type Component } from 'vue';

import { menuItems, type MenuItem } from '@/config/menu';
import { agentMenuItems } from '@/config/agent-menu';
import { ORG_ADMIN_ROLE, ORG_PORTAL_HOME, orgMenuItems } from '@/config/org-menu';
import { homePathFor } from '@/router/home';
import {
  PAYMENT_CHANNEL_ADD_PATH,
  PAYMENT_CHANNELS_TAB_PATH,
  SENDER_TAB_PATH,
  paymentChannelEditPath
} from '@/views/system/settingsPaths';
import { useUserStore } from '@/stores/user';
import { useAppStore } from '@/stores/app';
import { publicApi, restoreAuthSession } from '@/lib/axios';
import {
  clearDynamicImportRecovery,
  recoverFromDynamicImportError,
} from '@/router/navigationRecovery';

async function canEnterShop(shopKey: string | null, appId?: string | null): Promise<boolean> {
  if (!shopKey && !appId) {
    return false;
  }

  try {
    await publicApi.get('/api/shop/precheck', {
      params: shopKey ? { shop_key: shopKey } : { app_id: appId },
    });
    return true;
  } catch {
    return false;
  }
}

function resolveDocumentTitle(path: string): string {
  if (path.startsWith('/shop')) {
    return 'HexLM - 在线商城';
  }

  if (path.startsWith('/agent-portal')) {
    return 'HexLM - 代理后台';
  }

  if (path.startsWith('/org-portal')) {
    return 'HexLM - 企业后台';
  }

  return 'HexLM - 管理后台';
}

// 简单的占位组件
const PlaceholderComponent = {
  setup() {
    const route = useRoute();
    return () => h('div', {
      class: 'bg-white p-8 rounded-xl border border-gray-200 shadow-sm dark:bg-card dark:border-border',
    }, [
      h('h3', { class: 'text-lg font-medium text-foreground mb-4' }, '页面内容区'),
      h('p', { class: 'text-muted-foreground' }, `正在构建: ${route.path}`),
      h('div', { class: 'mt-8 p-4 bg-secondary/20 rounded-lg border border-dashed border-border' }, [
        h('p', { class: 'text-sm text-center text-muted-foreground' }, '此处将加载具体业务组件'),
      ]),
    ]);
  },
};

const EmptyRouteView = {
  setup() {
    return () => null;
  },
};

// 懒加载组件类型
type LazyComponent = () => Promise<Component>;

// 路由组件映射 - 后台（懒加载）
const componentMap: Record<string, LazyComponent> = {
  '/dashboard/overview': () => import('@/views/dashboard/DashboardOverview.vue'),
  '/dashboard/enterprise': () => import('@/views/dashboard/EnterpriseDashboard.vue'),
  '/license/users': () => import('@/views/license/EndUserList.vue'),
  '/license/cards': () => import('@/views/license/CardBatchList.vue'),
  '/license/enterprises': () => import('@/views/license/EnterpriseList.vue'),
  '/license/monitor': () => import('@/views/license/SessionMonitor.vue'),
  '/market/products': () => import('@/views/market/ProductList.vue'),
  '/market/orders': () => import('@/views/market/OrderList.vue'),
  '/market/promotions': () => import('@/views/market/PromotionList.vue'),
  '/cloud/config': () => import('@/views/cloud/CloudConfig.vue'),
  '/cloud/functions': () => import('@/views/cloud/CloudFunctions.vue'),
  '/cloud/push': () => import('@/views/cloud/CloudPush.vue'),
  '/cloud/storage': () => import('@/views/cloud/CloudStorage.vue'),
  '/cloud/links': () => import('@/views/cloud/CloudLinks.vue'),
  '/cloud/telemetry': () => import('@/views/cloud/CloudTelemetry.vue'),
  '/agent/list': () => import('@/views/agent/AgentList.vue'),
  '/agent/supply': () => import('@/views/agent/AgentSupply.vue'),
  '/agent/audit': () => import('@/views/agent/AgentAudit.vue'),
  '/agent/ledger': () => import('@/views/agent/AgentLedger.vue'),
  '/audit/sales': () => import('@/views/audit/SalesFlow.vue'),
  '/audit/script-errors': () => import('@/views/audit/ScriptErrorLog.vue'),
  '/audit/logs': () => import('@/views/audit/OperationLog.vue'),
  '/docs/guide': () => import('@/views/docs/DocsGuide.vue'),
  '/docs/api': () => import('@/views/docs/DocsApi.vue'),
  '/docs/sdk': () => import('@/views/docs/DocsSdk.vue'),
  '/docs/tools': () => import('@/views/docs/DocsTools.vue'),
  '/system/status': () => import('@/views/system/SystemStatus.vue'),
  '/system/settings': () => import('@/views/system/SystemSettings.vue'),
  '/system/code-logs': () => import('@/views/system/SystemCodeLogs.vue'),
  '/system/changelog': () => import('@/views/system/SystemChangelog.vue'),
  '/system/about': () => import('@/views/system/SystemAbout.vue'),
};

export function getAdminRouteLoader(path: string): LazyComponent | undefined {
  return componentMap[path];
}

// 路由组件映射 - 代理商（复用后台组件）
const agentComponentMap: Record<string, LazyComponent> = {
  '/agent-portal/dashboard': () => import('@/views/dashboard/DashboardOverview.vue'),
  '/agent-portal/users': () => import('@/views/license/EndUserList.vue'),
  '/agent-portal/cards': () => import('@/views/license/CardBatchList.vue'),
  '/agent-portal/products': () => import('@/views/market/ProductList.vue'),
  '/agent-portal/supply': () => import('@/views/agent/AgentSupply.vue'),
  '/agent-portal/sales': () => import('@/views/audit/SalesFlow.vue'),
  '/agent-portal/balance': () => import('@/views/audit/BalanceDetail.vue'),
  '/agent-portal/status': () => import('@/views/system/SystemStatus.vue'),
};

// Route components of the enterprise admin portal, reusing the owner's views.
const orgComponentMap: Record<string, LazyComponent> = {
  '/org-portal/dashboard': () => import('@/views/dashboard/EnterpriseDashboard.vue'),
  '/org-portal/enterprise': () => import('@/views/license/OrgEnterprise.vue'),
  '/org-portal/logs': () => import('@/views/audit/OrgOperationLog.vue'),
};

const rootRoute: RouteRecordRaw = {
  path: '/',
  component: () => import('@/layout/MainLayout.vue'),
  redirect: '/dashboard/overview',
  children: [
    { path: '/profile', component: EmptyRouteView, meta: { title: '个人资料' } },
    // Credentials from outside services live only in 系统设置; their old pages redirect to the tabs.
    { path: '/system/notify', redirect: SENDER_TAB_PATH },
    { path: '/market/payment', redirect: PAYMENT_CHANNELS_TAB_PATH },
    { path: '/market/payment/add', redirect: PAYMENT_CHANNEL_ADD_PATH },
    { path: '/market/payment/edit/:id', redirect: to => paymentChannelEditPath(String(to.params.id)) }
  ]
};

const agentRootRoute: RouteRecordRaw = {
  path: '/agent-portal',
  component: () => import('@/layout/AgentLayout.vue'),
  redirect: '/agent-portal/dashboard',
  children: [
    { path: 'profile', component: EmptyRouteView, meta: { title: '个人资料' } },
  ]
};

const orgRootRoute: RouteRecordRaw = {
  path: '/org-portal',
  component: () => import('@/layout/OrgLayout.vue'),
  redirect: ORG_PORTAL_HOME,
  children: [
    { path: 'profile', component: EmptyRouteView, meta: { title: '个人资料' } },
  ]
};

// A portal mounts its menu under its own prefix and marks its routes, so the guards can tell them apart.
interface PortalRoutes {
  prefix: string;
  meta: Record<string, boolean>;
}

function appendChildRoute(parent: RouteRecordRaw, route: RouteRecordRaw): void {
  parent.children?.push(route);
}

function appendMenuRoutes(
  parent: RouteRecordRaw,
  items: MenuItem[],
  components: Record<string, LazyComponent>,
  portal?: PortalRoutes,
): void {
  for (const item of items) {
    for (const sub of item.children ?? []) {
      const path = portal ? sub.path.replace(portal.prefix, '') : sub.path;
      appendChildRoute(parent, {
        path,
        component: components[sub.path] ?? PlaceholderComponent,
        meta: {
          title: sub.title,
          ...(portal?.meta ?? {}),
          preserveQueryState: sub.preserveQueryState,
        },
      });
    }
  }
}

// 动态生成路由 - 后台
appendMenuRoutes(rootRoute, menuItems, componentMap);

// 动态生成路由 - 代理商
appendMenuRoutes(agentRootRoute, agentMenuItems, agentComponentMap, { prefix: '/agent-portal/', meta: { isAgent: true } });

// 动态生成路由 - 企业管理
appendMenuRoutes(orgRootRoute, orgMenuItems, orgComponentMap, { prefix: '/org-portal/', meta: { isOrgAdmin: true } });

// 独立路由（不在菜单中显示但需要访问）
appendChildRoute(rootRoute, {
  path: '/apps/info',
  component: () => import('@/views/apps/AppInfo.vue'),
  meta: {
    title: '应用配置',
    parent: { title: '数据概况', path: '/dashboard/overview' },
    preserveQueryState: true
  }
});

appendChildRoute(rootRoute, {
  path: '/apps/announcement',
  component: () => import('@/views/apps/AppAnnouncement.vue'),
  meta: {
    title: '公告管理',
    parent: { title: '数据概况', path: '/dashboard/overview' }
  }
});


appendChildRoute(rootRoute, {
  path: '/docs/sdk/:id',
  component: () => import('@/views/docs/DocsSdk.vue'),
  meta: {
    title: 'SDK 下载',
    parent: { title: '开发文档', path: '/docs/sdk' }
  }
});

const routes: RouteRecordRaw[] = [
  { path: '/', redirect: '/login' },
  { path: '/login', component: () => import('@/views/Login.vue'), meta: { public: true } },
  { path: '/install', component: () => import('@/views/Install.vue'), meta: { public: true } },
  { path: '/404', component: () => import('@/views/NotFound.vue'), meta: { public: true } },
  {
    path: '/shop',
    component: () => import('@/views/Shop.vue'),
    meta: { public: true },
    beforeEnter: async (to) => {
      const shopKey = typeof to.query.shop_key === 'string' ? to.query.shop_key : null;
      const appId = typeof to.query.app_id === 'string' ? to.query.app_id : null;
      if (await canEnterShop(shopKey, appId)) {
        if (shopKey) return { path: `/shop/${shopKey}` };
        return true;
      }
      return '/404';
    },
  },
  {
    path: '/shop/checkout',
    component: () => import('@/views/ShopCheckout.vue'),
    meta: { public: true },
    beforeEnter: async (to) => {
      const shopKey = typeof to.query.shop_key === 'string' ? to.query.shop_key : null;
      const appId = typeof to.query.app_id === 'string' ? to.query.app_id : null;
      if (await canEnterShop(shopKey, appId)) return true;
      return '/404';
    },
  },
  {
    path: '/shop/query',
    component: () => import('@/views/ShopOrderQuery.vue'),
    meta: { public: true },
    beforeEnter: async (to) => {
      const shopKey = typeof to.query.shop_key === 'string' ? to.query.shop_key : null;
      const appId = typeof to.query.app_id === 'string' ? to.query.app_id : null;
      if (await canEnterShop(shopKey, appId)) return true;
      return '/404';
    },
  },
  { path: '/shop/result', component: () => import('@/views/ShopResult.vue'), meta: { public: true } },
  {
    path: '/shop/:shopKey/orders/:orderNo',
    component: () => import('@/views/ShopResult.vue'),
    meta: { public: true },
  },
  {
    path: '/shop/:shopKey',
    component: () => import('@/views/Shop.vue'),
    meta: { public: true },
    beforeEnter: async (to) => {
      const shopKey = typeof to.params.shopKey === 'string' ? to.params.shopKey : null;
      if (await canEnterShop(shopKey)) {
        return true;
      }
      return '/404';
    },
  },
  rootRoute,
  agentRootRoute,
  orgRootRoute,
  { path: '/:pathMatch(.*)*', redirect: '/404', meta: { public: true } },
];

const router = createRouter({
  history: createWebHistory(),
  routes
});

router.onError((error) => {
  try {
    recoverFromDynamicImportError(error, window.sessionStorage, () => window.location.reload());
  } catch {
    // Ignore browser storage restrictions; the navigation error remains observable to the caller.
  }
});

// The portal a path belongs to; a role may only walk its own.
function portalOfPath(path: string): 'agent' | 'org' | 'admin' {
  if (path.startsWith('/agent-portal')) return 'agent';
  if (path.startsWith('/org-portal')) return 'org';
  return 'admin';
}

function portalOfRole(role: string | undefined): 'agent' | 'org' | 'admin' {
  if (role === 'agent') return 'agent';
  if (role === ORG_ADMIN_ROLE) return 'org';
  return 'admin';
}

// 路由守卫 - 使用 appStore 管理安装状态
type RouterUser = {
  role?: string;
  force_password_change?: boolean;
} | null | undefined;

function resolveInstallRedirect(
  path: string,
  query: Record<string, unknown>,
  installed: boolean,
  token: string,
  role: string | undefined,
): string | undefined {
  if (!installed && path !== '/install') {
    return '/install';
  }

  const isInstallPreview = import.meta.env.DEV && path === '/install' && query.preview === '1';
  if (installed && path === '/install' && !isInstallPreview) {
    if (!token) {
      return '/login';
    }
    return homePathFor(role);
  }

  return undefined;
}

function resolveAuthenticatedAccessRedirect(
  path: string,
  token: string,
  role: string | undefined,
  forcePasswordChange: boolean | undefined,
  isPortalRoute: boolean,
): string | undefined {
  if (!token) {
    return undefined;
  }
  if (role !== 'agent' && forcePasswordChange && path !== '/login') {
    return '/login';
  }
  if (path === '/login') {
    return resolveLoginRedirect(role, forcePasswordChange);
  }
  if (isPortalRoute && portalOfPath(path) !== portalOfRole(role)) {
    return homePathFor(role);
  }
  return undefined;
}

function resolveLoginRedirect(role: string | undefined, forcePasswordChange: boolean | undefined): string | undefined {
  if (role !== 'agent' && forcePasswordChange) {
    return undefined;
  }
  return homePathFor(role);
}

function resolveAccessRedirect(path: string, isPublic: boolean, token: string, user: RouterUser): string | undefined {
  const isPortalRoute = !isPublic && path !== '/install';

  if (!isPublic && !token) {
    return '/login';
  }

  return resolveAuthenticatedAccessRedirect(
    path,
    token,
    user?.role,
    user?.force_password_change,
    isPortalRoute,
  );
}

router.beforeEach(async (to, _from, next) => {
  const userStore = useUserStore();
  const appStore = useAppStore();
  const installed = await appStore.checkInstalled();
  const isPublic = Boolean(to.meta.public);
  const installRedirect = resolveInstallRedirect(
    to.path,
    to.query as Record<string, unknown>,
    installed,
    userStore.token,
    userStore.user?.role,
  );

  if (installRedirect) {
    next(installRedirect);
    return;
  }

  if (!isPublic && !userStore.token) {
    await restoreAuthSession();
  }

  const accessRedirect = resolveAccessRedirect(to.path, isPublic, userStore.token, userStore.user);
  if (accessRedirect) {
    next(accessRedirect);
    return;
  }
  next();
});

router.afterEach((to) => {
  document.title = resolveDocumentTitle(to.path);

  if (to.path !== '/login') {
    try {
      clearDynamicImportRecovery(window.sessionStorage);
    } catch {
      // Ignore browser storage restrictions.
    }
  }

  if (to.path !== '/login' || useUserStore().token) return;

  void restoreAuthSession().then((restored) => {
    const userStore = useUserStore();
    const currentPath = router.currentRoute.value.path;
    if (!restored || userStore.token === '' || currentPath !== '/login') return;

    void router.replace(homePathFor(userStore.user?.role)).catch(() => undefined);
  });
});

export default router;
