/******************************************************************************
 *  File: frontend/src/layout/MainLayout.vue
 *  Description: Vue component MainLayout for MainLayout, with script setup and template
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

<script setup lang="ts">
import { computed, ref, watch, nextTick, onErrorCaptured, onUnmounted } from 'vue';
import { useMediaQuery } from '@vueuse/core';
import { useRouter, useRoute } from 'vue-router';
import { filterMenuItemsForUser, menuItems, type MenuItem } from '@/config/menu';
import { usePermission } from '@/composables/usePermission';
import {
  PanelLeftClose,
  LogOut,
  User as UserIcon,
  BellRing,
  ChevronRight,
  ChevronDown,
  Package
} from 'lucide-vue-next';
import { TooltipButton } from '@/components/ui/button';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import HexLMBrandMark from '@/components/HexLMBrandMark.vue';
import {
  Tooltip, TooltipContent, TooltipProvider, TooltipTrigger
} from '@/components/ui/tooltip';
import { Dialog, DialogDescription, DialogHeader, DialogScrollContent, DialogTitle } from '@/components/ui/dialog';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import ThemeToggle from '@/components/ThemeToggle.vue';
import Profile from '@/views/Profile.vue';
import { useUserStore } from '@/stores/user';
import { useAppStore } from '@/stores/app';
import { cn } from '@/lib/utils';
import { markExplicitLogout, requestServerLogout } from '@/lib/session';
import {
  cancelAdminRoutePrefetch,
  clearAdminRoutePrefetch,
  preloadAdminRouteComponents,
  prefetchAdminRoute,
  type AdminRoutePrefetchPriority
} from '@/lib/adminRoutePrefetch';
import { getActiveChildMenuPath, getActiveParentMenu, getMobileEmptyAppToolbarMode, needsAppFilterForPath } from '@/layout/navigation';
import { pageHeaderActionsClass, pageHeaderControlsClass, pageTabsListClass, pageTabsTriggerClass } from '@/layout/pageActions';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useMobileTabSwipeNavigation } from '@/composables/useMobileTabSwipeNavigation';
import { useAdminRouteTransition } from '@/composables/useAdminRouteTransition';

const router = useRouter();
const route = useRoute();
const userStore = useUserStore();
const appStore = useAppStore();
const { isCompactDesktopViewport } = useAdminViewport();
const isHeaderTabsViewport = useMediaQuery('(min-width: 768px)');

watch(() => appStore.currentAppId, (currentAppId, previousAppId) => {
  if (currentAppId !== previousAppId) {
    clearAdminRoutePrefetch();
  }
});

// 需要显示应用筛选器的模块
const needsAppFilter = computed(() => {
  return needsAppFilterForPath(route.path);
});

const mobileEmptyAppToolbarMode = computed(() => {
  return getMobileEmptyAppToolbarMode(route.path, appStore.currentAppId);
});

// A paused page puts nothing in the control row, so phones drop the empty row under the tabs.
const routePaused = computed(() => route.meta?.paused === true);

// 当进入需要应用筛选的模块时，加载应用列表
watch(needsAppFilter, (needs) => {
  if (needs) {
    appStore.fetchApps();
  }
}, { immediate: true });

const isCollapsed = ref(true);
const profileDialogOpen = ref(false);
const profileDialogKey = ref(0);
const lastNonProfilePath = ref('/dashboard/overview');

// The profile is a dialog over the page the admin was on. A link to /profile opens it and puts the
// last page (or the dashboard) back behind it, instead of leaving an empty route under the dialog.
watch(() => route.path, (path) => {
  if (path === '/profile') {
    profileDialogOpen.value = true;
    void router.replace(lastNonProfilePath.value);
    return;
  }

  lastNonProfilePath.value = path;
}, { immediate: true });

const openProfileDialog = () => {
  profileDialogOpen.value = true;
};

const handleLogout = () => {
  const token = userStore.token;
  markExplicitLogout();
  if (token) void requestServerLogout(token);

  clearAdminRoutePrefetch();
  userStore.logout();
  appStore.reset();
  router.push('/login');
};

const toggleCollapse = () => {
  isCollapsed.value = !isCollapsed.value;
};

const handleProfileDialogOpenChange = (open: boolean) => {
  profileDialogOpen.value = open;
  if (!open) {
    profileDialogKey.value += 1;
    if (route.path === '/profile') {
      router.push(lastNonProfilePath.value || '/dashboard/overview');
    }
  }
};

const isAppDetailMode = computed(() => route.path.startsWith('/apps/info'));

// 需要隐藏内置 Tabs 的模块（这些模块只有一个页面或有自己的 Tabs）
const hideBuiltInTabs = computed(() => {
  return route.path.startsWith('/apps/info') ||
         (activeParentMenu.value?.children?.length || 0) <= 1;
});

const { can, isReadOnlyRole } = usePermission();
const visibleMenuItems = computed(() => filterMenuItemsForUser(menuItems, userStore.user));

const activeParentMenu = computed(() => {
  return getActiveParentMenu(visibleMenuItems.value, route.path);
});

// Place the three dashboard tabs inline in the top header on desktop so overview pages do not
// carry an otherwise empty toolbar row underneath the header.
const showDashboardHeaderTabs = computed(() => {
  return isHeaderTabsViewport.value &&
         !hideBuiltInTabs.value &&
         activeParentMenu.value?.path === '/dashboard' &&
         (activeParentMenu.value?.children?.length ?? 0) > 1;
});

const activeSidebarIndex = computed(() => {
  return visibleMenuItems.value.findIndex(item => item.path === activeParentMenu.value?.path);
});

const activeChildMenuPath = computed(() => {
  return getActiveChildMenuPath(activeParentMenu.value?.children, route.path);
});

// A section with more tabs than fit scrolls them sideways on narrow screens; keep the open one in view.
watch(activeChildMenuPath, () => {
  void nextTick(() => {
    const active = document.querySelector<HTMLElement>('[data-page-tabs-list] [data-state="active"]');
    active?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
  });
}, { immediate: true });

const adminRouteTransition = useAdminRouteTransition({
  getCurrentPath: () => activeChildMenuPath.value,
  getSiblingPaths: () => activeParentMenu.value?.children?.map(child => child.path) ?? [],
  isMobileViewport: () => typeof window !== 'undefined' &&
    window.matchMedia('(max-width: 639px)').matches,
});

type IdleCallbackHost = Window & {
  requestIdleCallback?: (callback: () => void, options?: { timeout: number }) => number;
  cancelIdleCallback?: (handle: number) => void;
};

let siblingRoutePreloadHandle: number | undefined;
let siblingRoutePreloadUsesIdleCallback = false;

const cancelSiblingRoutePreload = () => {
  if (siblingRoutePreloadHandle === undefined || typeof window === 'undefined') return;

  const idleHost = window as IdleCallbackHost;
  if (siblingRoutePreloadUsesIdleCallback && idleHost.cancelIdleCallback) {
    idleHost.cancelIdleCallback(siblingRoutePreloadHandle);
  } else {
    window.clearTimeout(siblingRoutePreloadHandle);
  }
  siblingRoutePreloadHandle = undefined;
  siblingRoutePreloadUsesIdleCallback = false;
};

const scheduleSiblingRoutePreload = () => {
  if (typeof window === 'undefined') return;

  cancelSiblingRoutePreload();
  const siblingPaths = activeParentMenu.value?.children
    ?.map(item => item.path)
    .filter(path => path !== route.path) ?? [];
  if (siblingPaths.length === 0) return;

  const preload = () => {
    siblingRoutePreloadHandle = undefined;
    siblingRoutePreloadUsesIdleCallback = false;
    preloadAdminRouteComponents(siblingPaths);
  };
  const idleHost = window as IdleCallbackHost;
  if (idleHost.requestIdleCallback) {
    siblingRoutePreloadUsesIdleCallback = true;
    siblingRoutePreloadHandle = idleHost.requestIdleCallback(preload, { timeout: 1_000 });
    return;
  }
  siblingRoutePreloadHandle = window.setTimeout(preload, 150);
};

watch(() => [activeParentMenu.value?.path, route.path], scheduleSiblingRoutePreload, { immediate: true });
onUnmounted(cancelSiblingRoutePreload);

const handleRouteIntent = (path: string, priority: AdminRoutePrefetchPriority) => {
  if (path === route.path) return;
  prefetchAdminRoute(path, appStore.currentAppId, priority);
};

const handleRouteIntentLeave = (path: string) => {
  if (path === route.path) return;
  cancelAdminRoutePrefetch(path, appStore.currentAppId);
};

const handleSidebarIntent = (item: MenuItem, priority: AdminRoutePrefetchPriority) => {
  handleRouteIntent(item.children?.[0]?.path || item.path, priority);
};

const handleSidebarIntentLeave = (item: MenuItem) => {
  handleRouteIntentLeave(item.children?.[0]?.path || item.path);
};

const handleSidebarClick = async (item: MenuItem) => {
  try {
    await nextTick();
    const firstChild = item.children?.[0];
    if (firstChild) {
      router.push(firstChild.path);
    } else {
      router.push(item.path);
    }
  } catch (error) {
    console.error('Navigation error:', error);
  }
};

const mobileTabSwipeNavigation = useMobileTabSwipeNavigation({
  getTabPaths: () => activeParentMenu.value?.children?.map(child => child.path) ?? [],
  getActivePath: () => activeChildMenuPath.value,
  isMobileViewport: () => {
    return !hideBuiltInTabs.value &&
      (activeParentMenu.value?.children?.length ?? 0) > 1 &&
      typeof window !== 'undefined' &&
      window.matchMedia('(max-width: 639px)').matches;
  },
  navigate: (path) => {
    try {
      handleRouteIntent(path, 'immediate');
      router.push(path);
    } catch (error) {
      console.error('Mobile tab navigation error:', error);
    }
  },
});

// 捕获子组件的错误
onErrorCaptured((error, _instance, info) => {
  console.error('Component error captured:', error, info);
  // 阻止错误继续传播
  return false;
});

// 构建面包屑链
const breadcrumbChain = computed(() => {
  const chain: { title: string; path?: string }[] = [];

  // 只有在隐藏 Tabs 的页面才添加当前页面标题（避免和 Tabs 重复）
  // 数据概况不显示面包屑
  if (route.meta.title && hideBuiltInTabs.value && !route.path.startsWith('/dashboard')) {
    chain.push({ title: route.meta.title as string });
  }

  return chain;
});
</script>

<template>
  <TooltipProvider>
    <div data-testid="admin-layout-shell" class="app-shell flex h-dvh md:h-screen bg-background text-foreground font-sans overflow-hidden relative isolate" @error="(e) => console.error('Layout error:', e)">
      <div aria-hidden="true" class="app-shell-visual-backdrop absolute inset-0 z-background pointer-events-none" />
      
      <!-- Desktop Sidebar -->
      <aside :class="cn('app-shell-panel hidden md:flex border-r border-border bg-card backdrop-blur-sm flex-col transition-[width,background-color,border-color,color] duration-300 ease-in-out z-navigation', isCollapsed ? 'w-12' : 'w-48')">
        <div class="app-shell-divider h-12 flex items-center justify-center border-b overflow-hidden relative flex-shrink-0">
          <!-- 展开状态：Logo + 文字 居中 + 折叠按钮 -->
          <div v-if="!isCollapsed" class="flex items-center justify-center w-full relative">
            <div class="flex items-center space-x-2">
              <HexLMBrandMark class="w-7 h-7 animate-heartbeat" />
              <span class="text-base font-black tracking-tight">Hex<span class="text-hexlm-brand-accent">LM</span></span>
            </div>
            <TooltipButton label="折叠侧边栏" variant="ghost" size="icon" @click="toggleCollapse" class="h-7 w-7 absolute right-2">
              <PanelLeftClose class="w-4 h-4" />
            </TooltipButton>
          </div>
          <!-- 折叠状态：仅 Logo -->
          <HexLMBrandMark v-else class="w-9 h-9 animate-heartbeat cursor-pointer hover:opacity-80 transition-opacity" @click="toggleCollapse" />
        </div>

        <div class="flex-1 overflow-y-auto overflow-x-hidden py-3 custom-scrollbar">
          <nav class="hexlm-sidebar-nav relative isolate">
            <div
              v-if="activeSidebarIndex >= 0"
              data-testid="admin-sidebar-indicator"
              aria-hidden="true"
              class="hexlm-sidebar-indicator rounded-md shadow-sm"
              :style="{ '--hexlm-sidebar-active-index': activeSidebarIndex }"
            />
            <div class="space-y-1 px-2">
              <div v-for="item in visibleMenuItems" :key="item.path" class="relative z-10">
              <Tooltip :key="`tooltip-${item.path}`" :delay-duration="0" :disabled="!isCollapsed">
                <TooltipTrigger as-child>
                  <button type="button" @click="handleSidebarClick(item)" @pointerenter="handleSidebarIntent(item, 'immediate')" @focus="handleSidebarIntent(item, 'immediate')" @pointerdown="handleSidebarIntent(item, 'immediate')" @pointerleave="handleSidebarIntentLeave(item)" :aria-label="item.title" :class="cn('hexlm-sidebar-trigger relative z-10 w-full flex items-center rounded-md transition-[color,background-color,border-color] duration-200 group h-9 justify-center', activeParentMenu?.path === item.path ? 'text-primary-foreground' : 'text-muted-foreground hover:bg-secondary/80 hover:text-foreground')">
                    <component :is="item.icon" :class="cn('w-4 h-4 flex-shrink-0', !isCollapsed && 'mr-2')" />
                    <span v-if="!isCollapsed" class="text-sm font-medium whitespace-nowrap overflow-hidden">{{ item.title }}</span>
                  </button>
                </TooltipTrigger>
                <TooltipContent side="right" :side-offset="10">{{ item.title }}</TooltipContent>
              </Tooltip>
              </div>
            </div>
          </nav>
        </div>

        <!-- Admin Profile (h-14) -->
        <div class="app-shell-divider h-14 border-t overflow-hidden flex-shrink-0 flex items-center px-2">
          <DropdownMenu>
            <DropdownMenuTrigger as-child>
               <div data-testid="admin-profile-menu-trigger" :class="cn('w-full flex items-center transition-[color,background-color,opacity] cursor-pointer hover:opacity-80 rounded-md p-1 hover:bg-secondary/50', isCollapsed ? 'justify-center' : '')">
                <IdenticonAvatar
                  :seed="userStore.user?.id || userStore.user?.username || 'admin'"
                  kind="admin"
                  :label="`${userStore.user?.username || 'Admin'}头像`"
                  size="sm"
                />
                <div :class="cn('transition-[width,opacity,margin] duration-300 text-left overflow-hidden', isCollapsed ? 'opacity-0 w-0 ml-0' : 'opacity-100 ml-3')">
                  <div class="flex items-center gap-1.5 w-32">
                    <p class="text-xs font-bold truncate text-foreground">{{ userStore.user?.username || 'Admin' }}</p>
                    <span v-if="isReadOnlyRole" data-testid="admin-readonly-badge" class="shrink-0 rounded bg-muted px-1 py-0.5 text-[9px] font-medium text-muted-foreground">只读</span>
                  </div>
                  <p class="text-[10px] text-muted-foreground truncate w-32">{{ userStore.user?.email || 'Administrator' }}</p>
                </div>
              </div>
            </DropdownMenuTrigger>
            <DropdownMenuContent data-testid="admin-profile-menu" align="end" class="w-40">
              <DropdownMenuItem @click="openProfileDialog"><UserIcon class="mr-2 h-4 w-4" />个人资料</DropdownMenuItem>
              <DropdownMenuItem v-if="can('system:view')" data-testid="admin-alert-channels" @click="router.push('/me/alerts')"><BellRing class="mr-2 h-4 w-4" />告警渠道</DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem @click="handleLogout" class="text-destructive"><LogOut class="mr-2 h-4 w-4" />退出登录</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </aside>

      <!-- Main Content Container -->
      <main class="relative z-content flex-1 flex flex-col h-dvh md:h-screen overflow-hidden bg-transparent">
        <header data-testid="admin-layout-header" class="app-shell-panel relative min-h-12 h-auto md:h-12 bg-card backdrop-blur border-b border-border z-navigation flex-shrink-0">
          <div class="min-h-12 flex flex-wrap items-center justify-between gap-2 px-3 py-1.5 md:h-full md:flex-nowrap md:py-0 md:pl-6 md:pr-4">
            <div class="flex min-w-0 items-center gap-1.5 md:gap-2">
                <!-- Pages outside the side menu (the avatar menu's alert channels) show only their own title. -->
                <DropdownMenu v-if="activeParentMenu">
                  <DropdownMenuTrigger as-child>
                    <button class="flex h-9 min-w-0 items-center text-base font-bold tracking-tight text-foreground hover:bg-muted/50 px-2 md:-ml-2 rounded-md transition-colors outline-none md:text-lg" :aria-label="`切换到${activeParentMenu?.title || '模块'}`">
                       <component :is="activeParentMenu?.icon" class="w-5 h-5 mr-2 text-primary shrink-0" v-if="activeParentMenu?.icon" />
                       <span class="truncate">{{ activeParentMenu?.title }}</span>
                       <ChevronDown class="w-4 h-4 ml-1 text-muted-foreground/50" />
                    </button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="start" class="w-35">
                    <DropdownMenuItem v-for="item in visibleMenuItems" :key="item.path" @click="handleSidebarClick(item)" @pointerenter="handleSidebarIntent(item, 'immediate')" @focus="handleSidebarIntent(item, 'immediate')" @pointerdown="handleSidebarIntent(item, 'immediate')" @pointerleave="handleSidebarIntentLeave(item)" :class="cn('flex justify-center w-full items-center gap-2', {'bg-secondary/50': activeParentMenu?.path === item.path})">
                       <component :is="item.icon" class="w-4 h-4" />
                       <span>{{ item.title }}</span>
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
                <template v-for="(crumb, index) in breadcrumbChain" :key="index">
                  <ChevronRight v-if="activeParentMenu || index > 0" class="w-4 h-4 text-muted-foreground/40" />
                  <button v-if="crumb.path" @click="() => { try { router.push(crumb.path as string) } catch (e) { console.error(e) } }" class="text-lg font-bold tracking-tight text-foreground/60 hover:text-foreground transition-colors">
                    {{ crumb.title }}
                  </button>
                  <span v-else class="text-lg font-bold tracking-tight text-foreground/80">{{ crumb.title }}</span>
                </template>
                <template v-if="showDashboardHeaderTabs && activeParentMenu?.children?.length">
                  <span aria-hidden="true" class="h-4 w-px bg-border/80 mx-1 shrink-0" />
                  <Tabs :model-value="activeChildMenuPath" class="min-w-0">
                    <TabsList data-page-tabs-list class="app-control-panel inline-flex h-8 w-auto min-w-max border p-[3px]">
                      <TabsTrigger
                        v-for="sub in activeParentMenu.children"
                        :key="sub.path"
                        :value="sub.path"
                        @click="() => { try { router.push(sub.path) } catch (e) { console.error(e) } }"
                        @pointerenter="handleRouteIntent(sub.path, 'immediate')"
                        @focus="handleRouteIntent(sub.path, 'immediate')"
                        @pointerdown="handleRouteIntent(sub.path, 'immediate')"
                        @pointerleave="handleRouteIntentLeave(sub.path)"
                        class="justify-center shrink-0 text-xs px-2.5 h-full py-0 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all"
                      >
                        <component :is="sub.icon" class="w-3.5 h-3.5 mr-1.5" />
                        {{ sub.title }}
                      </TabsTrigger>
                    </TabsList>
                  </Tabs>
                </template>
                <div id="app-header-tabs" class="flex min-w-0 items-center gap-2 empty:hidden"></div>
            </div>
            <div class="flex min-w-0 items-center gap-1.5">
              <div v-if="showDashboardHeaderTabs && needsAppFilter" data-app-filter-row class="flex min-w-0 items-center gap-2">
                <div v-if="!appStore.loading && appStore.apps.length > 0" data-app-select-shell class="w-36 shrink-0">
                  <label id="header-app-selector-label" for="header-app-selector" class="sr-only">选择应用</label>
                  <Select
                    :model-value="appStore.currentAppId || ''"
                    @update:model-value="(v) => appStore.setCurrentApp(v ? String(v) : null)"
                  >
                    <SelectTrigger id="header-app-selector" aria-labelledby="header-app-selector-label" class="app-control-panel h-8 w-full min-w-0 text-xs">
                      <Package class="w-3.5 h-3.5 mr-2 shrink-0 text-muted-foreground" />
                      <SelectValue placeholder="选择应用" />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem
                        v-for="app in appStore.apps"
                        :key="app.app_id"
                        :value="app.app_id"
                        class="text-xs"
                      >
                        {{ app.name }}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div v-else-if="appStore.loading" data-app-select-shell class="flex h-8 w-36 shrink-0 items-center justify-center text-xs text-muted-foreground">
                  加载中...
                </div>
              </div>
              <div id="app-header-actions" class="flex items-center gap-1.5"></div>
              <ThemeToggle surface="admin" />
            </div>
          </div>

        </header>
        
        <!-- Content Area -->
        <div class="flex-1 overflow-hidden bg-transparent flex flex-col">
          <!-- 子页面导航栏（始终渲染容器，确保 Teleport 目标存在） -->
          <div v-if="!hideBuiltInTabs && !showDashboardHeaderTabs && activeParentMenu?.children?.length" class="px-3 pt-3 pb-0 flex-shrink-0 md:px-4 md:pt-4">
            <div data-testid="admin-page-toolbar" :data-compact-desktop="isCompactDesktopViewport || undefined" :class="cn('flex flex-col items-stretch justify-between gap-3 xl:flex-row xl:items-center', (route.path === '/docs/api' || mobileEmptyAppToolbarMode === 'collapse') && 'max-xl:gap-0')">
              <Tabs :model-value="activeChildMenuPath" class="w-full min-w-0 max-w-full xl:w-auto">
                <TabsList data-page-tabs-list :class="cn('app-control-panel', pageTabsListClass(activeParentMenu.children.length))">
                  <TabsTrigger
                    v-for="sub in activeParentMenu.children"
                    :key="sub.path"
                    :value="sub.path"
                    @click="() => { try { router.push(sub.path) } catch (e) { console.error(e) } }"
                    @pointerenter="handleRouteIntent(sub.path, 'immediate')"
                    @focus="handleRouteIntent(sub.path, 'immediate')"
                    @pointerdown="handleRouteIntent(sub.path, 'immediate')"
                    @pointerleave="handleRouteIntentLeave(sub.path)"
                    :class="pageTabsTriggerClass"
                  >
                    <component :is="sub.icon" class="w-4 h-4 mr-1 sm:mr-2" />
                    {{ sub.title }}
                  </TabsTrigger>
                </TabsList>
              </Tabs>
              <!-- 右侧控件区域 -->
              <div :class="cn(pageHeaderControlsClass, (mobileEmptyAppToolbarMode === 'collapse' || routePaused) && 'max-sm:hidden', mobileEmptyAppToolbarMode === 'full-width-global-action' && 'max-sm:[&:has(#app-filter-actions:empty)]:hidden', !needsAppFilter && 'sm:[&:has(#page-header-actions:empty)]:hidden xl:flex')">
                <!-- 应用筛选器 -->
                <div v-if="needsAppFilter" data-app-filter-row class="flex w-full max-w-full min-w-0 items-center gap-2 sm:flex-1 xl:w-auto xl:flex-none">
                  <div v-if="!appStore.loading && appStore.apps.length > 0" data-app-select-shell class="min-w-0 flex-1 xl:flex-none">
                    <label id="app-selector-label" for="app-selector" class="sr-only">选择应用</label>
                    <Select
                      :model-value="appStore.currentAppId || ''"
                      @update:model-value="(v) => appStore.setCurrentApp(v ? String(v) : null)"
                    >
                      <SelectTrigger id="app-selector" aria-labelledby="app-selector-label" class="app-control-panel h-8 w-full min-w-0 text-xs xl:w-36">
                        <Package class="w-3.5 h-3.5 mr-2 shrink-0 text-muted-foreground" />
                        <SelectValue placeholder="选择应用" />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem
                          v-for="app in appStore.apps"
                          :key="app.app_id"
                          :value="app.app_id"
                          class="text-xs"
                        >
                          {{ app.name }}
                        </SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                  <div v-else-if="appStore.loading" data-app-select-shell class="flex h-8 min-w-0 flex-1 items-center justify-center text-xs text-muted-foreground xl:w-36 xl:flex-none">
                    加载中...
                  </div>
                  <div id="app-filter-actions" :class="cn('flex shrink-0 items-center gap-1.5 empty:hidden sm:hidden', mobileEmptyAppToolbarMode === 'full-width-global-action' && 'w-full')"></div>
                  <!-- 当没有应用时，不显示"暂无应用"文字，避免与空状态引导重复 -->
                </div>
                <!-- 页面自定义控件插槽 -->
                <div id="page-header-actions" :class="cn(pageHeaderActionsClass, 'empty:hidden', mobileEmptyAppToolbarMode === 'full-width-global-action' && 'max-sm:hidden', !needsAppFilter && 'sm:flex-1 xl:flex-none')"></div>
              </div>
            </div>
          </div>
          <div
            data-testid="admin-route-stage"
            class="relative flex-1 min-h-0 overflow-hidden"
            @touchstart.passive="mobileTabSwipeNavigation.onTouchStart"
            @touchend.passive="mobileTabSwipeNavigation.onTouchEnd"
            @touchcancel.passive="mobileTabSwipeNavigation.onTouchCancel"
          >
            <RouterView v-slot="{ Component, route: routeRecord }">
              <Transition
                :name="adminRouteTransition"
                :mode="adminRouteTransition === 'page-fade' ? 'out-in' : undefined"
              >
                <div :key="routeRecord.meta?.preserveQueryState ? routeRecord.path : routeRecord.fullPath" data-testid="admin-route-layer" class="absolute inset-0 flex min-h-0 flex-col">
                  <component :is="Component" />
                </div>
              </Transition>
            </RouterView>
          </div>
        </div>

        <!-- 全局底栏 -->
        <div v-if="!isAppDetailMode" class="app-shell-panel h-12 sm:h-14 border-t border-border bg-card backdrop-blur flex items-center flex-shrink-0 relative px-3 sm:px-6">
          <!-- 页面自定义底栏控件插槽（全宽） -->
          <div id="page-footer-actions" class="flex-1 flex items-center"></div>
          <!-- The brand sits centred on every width. -->
          <div data-testid="admin-layout-footer-brand" class="pointer-events-none absolute left-1/2 flex -translate-x-1/2 items-center gap-2 text-muted-foreground">
            <HexLMBrandMark class="w-7 h-7 animate-heartbeat" />
            <span class="text-base font-black tracking-tight">Hex<span class="text-hexlm-brand-accent">LM</span></span>
          </div>
        </div>
      </main>

      <Dialog :open="profileDialogOpen" @update:open="handleProfileDialogOpenChange">
        <DialogScrollContent class="max-w-xl p-0 sm:max-h-[85vh]" close-class="max-sm:top-2">
          <DialogHeader class="sr-only">
            <DialogTitle>个人资料</DialogTitle>
            <DialogDescription>查看和更新当前管理员账号的公开资料与密码。</DialogDescription>
          </DialogHeader>
          <Profile :key="profileDialogKey" />
        </DialogScrollContent>
      </Dialog>
    </div>
  </TooltipProvider>
</template>

<style scoped>
.custom-scrollbar::-webkit-scrollbar { width: 3px; }
.custom-scrollbar::-webkit-scrollbar-track { background: transparent; }
.custom-scrollbar::-webkit-scrollbar-thumb { background: rgba(156, 163, 175, 0.2); border-radius: 2px; }

/* 路由舞台已负责页面交接，禁止直属页面重复淡入，避免整页额外合成。 */
:global([data-testid="admin-route-layer"] > .animate-in.fade-in) {
  animation: none !important;
}

/* 心跳动画 */
.animate-heartbeat {
  animation: heartbeat 2s ease-in-out infinite;
}

@keyframes heartbeat {
  0%, 100% { transform: scale(1); }
  14% { transform: scale(1.15); }
  28% { transform: scale(1); }
  42% { transform: scale(1.1); }
  56% { transform: scale(1); }
}
</style>
