/******************************************************************************
 *  File: frontend/src/layout/AgentLayout.vue
 *  Description: Vue component AgentLayout for AgentLayout, with script setup and template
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
import { computed, ref, watch, nextTick, onErrorCaptured } from 'vue';
import { useRouter, useRoute } from 'vue-router';
import { agentMenuItems } from '@/config/agent-menu';
import type { MenuItem } from '@/config/menu';
import {
  PanelLeftClose,
  LogOut,
  User as UserIcon,
  ChevronDown,
  Package,
  ShieldCheck,
  Hexagon
} from 'lucide-vue-next';
import { TooltipButton } from '@/components/ui/button';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import HexLMBrandMark from '@/components/HexLMBrandMark.vue';
import {
  Tooltip, TooltipContent, TooltipProvider, TooltipTrigger
} from '@/components/ui/tooltip';
import { Dialog, DialogScrollContent } from '@/components/ui/dialog';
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
import { pageHeaderActionsClass, pageHeaderControlsClass, pageTabsListClass, pageTabsTriggerClass } from '@/layout/pageActions';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useMobileTabSwipeNavigation } from '@/composables/useMobileTabSwipeNavigation';
import { useAdminRouteTransition } from '@/composables/useAdminRouteTransition';

const router = useRouter();
const route = useRoute();
const userStore = useUserStore();
const appStore = useAppStore();
const { isCompactDesktopViewport } = useAdminViewport();

// The pages that read one line show the line selector; a paused page reads none.
const needsAppFilter = computed(() => {
  if (route.meta?.paused === true) return false;
  return route.path.startsWith('/agent-portal/users') ||
         route.path.startsWith('/agent-portal/cards') ||
         route.path.startsWith('/agent-portal/appeals') ||
         route.path.startsWith('/agent-portal/wholesale') ||
         route.path.startsWith('/agent-portal/sales');
});

// The wholesale price list is for wholesalers; every agent keeps his wholesale orders.
const visibleMenuItems = computed<MenuItem[]>(() => agentMenuItems.map(item => ({
  ...item,
  children: item.children?.filter(child => (!child.wholesalersOnly || userStore.user?.agent_kind === 'Wholesaler')
        && (!child.grant || (userStore.user?.granted_cfg ?? []).includes(child.grant))),
})));

// A paused page reads no application and puts nothing in the control row, so the row goes away.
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
const lastNonProfilePath = ref('/agent-portal/dashboard');

watch(() => route.path, (path) => {
  if (path === '/agent-portal/profile') {
    profileDialogOpen.value = true;
    return;
  }

  profileDialogOpen.value = false;
  lastNonProfilePath.value = path;
}, { immediate: true });

const handleLogout = () => {
  const token = userStore.token;
  markExplicitLogout();
  if (token) void requestServerLogout(token);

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
    if (route.path === '/agent-portal/profile') {
      router.push(lastNonProfilePath.value || '/agent-portal/dashboard');
    }
  }
};

const matchesRoute = (path: string, candidate: string) =>
  path === candidate || path.startsWith(`${candidate}/`);

const findActiveParentMenu = (path: string) => {
  const directMatch = visibleMenuItems.value.find(item => path.startsWith(item.path));
  if (directMatch) {
    return directMatch;
  }

  return visibleMenuItems.value.find(item => item.children?.some(child => matchesRoute(path, child.path)));
};

const activeParentMenu = computed(() => findActiveParentMenu(route.path));

// A section with one page needs no tabs; its line selector still shows where the page follows the line.
const hasPageTabs = computed(() => (activeParentMenu.value?.children?.length ?? 0) > 1);

const activeSidebarIndex = computed(() => {
  return visibleMenuItems.value.findIndex(item => item.path === activeParentMenu.value?.path);
});

const activeChildMenuPath = computed(() => {
  const children = activeParentMenu.value?.children
  const matchedChild = children?.find(child => route.path === child.path || route.path.startsWith(`${child.path}/`))
  return matchedChild?.path ?? route.path
})

const isMobileViewport = () => typeof window !== 'undefined' &&
  window.matchMedia('(max-width: 639px)').matches;

const adminRouteTransition = useAdminRouteTransition({
  getCurrentPath: () => activeChildMenuPath.value,
  getSiblingPaths: () => activeParentMenu.value?.children?.map(child => child.path) ?? [],
  isMobileViewport: () => isMobileViewport(),
});

const handleSidebarClick = async (item: MenuItem) => {
  try {
    await nextTick();
    const firstChild = item.children?.[0];
    if (firstChild) {
      await router.push(firstChild.path);
    } else {
      await router.push(item.path);
    }
  } catch (error) {
    console.error('Navigation error:', error);
  }
};

const navigateToPath = async (path: string, label: string) => {
  try {
    await router.push(path);
  } catch (error) {
    console.error(label, error);
  }
};

const mobileTabSwipeNavigation = useMobileTabSwipeNavigation({
  getTabPaths: () => activeParentMenu.value?.children?.map(child => child.path) ?? [],
  getActivePath: () => activeChildMenuPath.value,
  isMobileViewport: () => {
    return (activeParentMenu.value?.children?.length ?? 0) > 1 && isMobileViewport();
  },
  navigate: (path) => {
    void navigateToPath(path, 'Mobile tab navigation error:');
  },
});

// 捕获子组件的错误
onErrorCaptured((error, _instance, info) => {
  console.error('Component error captured:', error, info);
  return false;
});

</script>

<template>
  <TooltipProvider>
    <div data-testid="agent-layout-shell" class="app-shell flex h-dvh md:h-screen bg-background text-foreground font-sans overflow-hidden relative isolate" @error="(e) => console.error('Layout error:', e)">
      <div aria-hidden="true" class="app-shell-visual-backdrop absolute inset-0 z-background pointer-events-none" />
      <!-- 背景装饰 (仅深色模式) -->
      <div aria-hidden="true" class="layout-background fixed inset-0 z-background overflow-hidden pointer-events-none hidden dark:block">
        <div class="layout-glow app-shell-glow absolute top-0 right-0 w-96 h-96 rounded-full blur-3xl"></div>
        <div class="layout-glow app-shell-glow-secondary absolute bottom-0 left-1/4 w-80 h-80 rounded-full blur-3xl"></div>
      </div>

      <!-- 浮动六边形 -->
      <div aria-hidden="true" class="layout-background fixed inset-0 z-background overflow-hidden pointer-events-none">
        <div
          v-for="i in 6"
          :key="i"
          class="floating-hexagon app-shell-mark absolute opacity-[0.04] dark:opacity-[0.08]"
          :style="{
            left: (i * 15) % 100 + '%',
            top: (i * 18) % 100 + '%',
            width: 50 + (i * 25) + 'px',
            height: 50 + (i * 25) + 'px',
            animation: `float ${10 + i}s ease-in-out infinite`,
            animationDelay: i * 0.8 + 's',
          }"
        >
          <Hexagon class="w-full h-full" />
        </div>
      </div>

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
              data-testid="agent-sidebar-indicator"
              aria-hidden="true"
              class="hexlm-sidebar-indicator rounded-md shadow-sm"
              :style="{ '--hexlm-sidebar-active-index': activeSidebarIndex }"
            />
            <div class="space-y-1 px-2">
              <div v-for="item in visibleMenuItems" :key="item.path" class="relative z-10">
              <Tooltip :key="`tooltip-${item.path}`" :delay-duration="0" :disabled="!isCollapsed">
                <TooltipTrigger as-child>
                  <button type="button" @click="handleSidebarClick(item)" :aria-label="item.title" :class="cn('hexlm-sidebar-trigger relative z-10 w-full flex items-center rounded-md transition-[color,background-color,border-color] duration-200 group h-9 justify-center', activeParentMenu?.path === item.path ? 'text-primary-foreground' : 'text-muted-foreground hover:bg-secondary/80 hover:text-foreground')">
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

        <!-- Agent Profile (h-14) -->
        <div class="app-shell-divider h-14 border-t overflow-hidden flex-shrink-0 flex items-center px-2">
          <DropdownMenu>
            <DropdownMenuTrigger as-child>
               <div :class="cn('w-full flex items-center transition-[color,background-color,opacity] cursor-pointer hover:opacity-80 rounded-md p-1 hover:bg-secondary/50', isCollapsed ? 'justify-center' : '')">
                <IdenticonAvatar
                  :seed="userStore.user?.id || userStore.user?.username || 'agent'"
                  kind="agent"
                  :label="`${userStore.user?.username || 'Agent'}头像`"
                  size="sm"
                />
                <div :class="cn('transition-[width,opacity,margin] duration-300 text-left overflow-hidden', isCollapsed ? 'opacity-0 w-0 ml-0' : 'opacity-100 ml-3')">
                  <p class="text-xs font-bold truncate w-32 text-foreground">{{ userStore.user?.username || 'Agent' }}</p>
                  <p class="text-[10px] text-muted-foreground truncate w-32">代理商</p>
                </div>
              </div>
            </DropdownMenuTrigger>
            <DropdownMenuContent data-testid="agent-profile-menu" align="end" class="w-40">
              <DropdownMenuItem @click="router.push('/agent-portal/profile')"><UserIcon class="mr-2 h-4 w-4" />个人资料</DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem @click="handleLogout" class="text-destructive"><LogOut class="mr-2 h-4 w-4" />退出登录</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </aside>

      <!-- Main Content Container -->
      <main class="relative z-content flex-1 flex flex-col h-dvh md:h-screen overflow-hidden bg-transparent">
        <header data-testid="agent-layout-header" class="app-shell-panel relative min-h-12 h-auto md:h-12 bg-card backdrop-blur border-b border-border z-navigation flex-shrink-0">
          <div class="min-h-12 flex flex-wrap items-center justify-between gap-2 px-3 py-1.5 md:h-full md:flex-nowrap md:py-0 md:pl-6 md:pr-4">
            <div class="flex min-w-0 items-center gap-1.5 md:gap-2">
                <DropdownMenu>
                  <DropdownMenuTrigger as-child>
                    <button class="flex min-w-0 items-center text-base font-bold tracking-tight text-foreground hover:bg-muted/50 px-2 py-1 md:-ml-2 rounded-md transition-colors outline-none md:text-lg" :aria-label="`切换到${activeParentMenu?.title || '模块'}`">
                       <component :is="activeParentMenu?.icon" class="w-5 h-5 mr-2 text-primary shrink-0" v-if="activeParentMenu?.icon" />
                       <span class="truncate">{{ activeParentMenu?.title }}</span>
                       <ChevronDown class="w-4 h-4 ml-1 text-muted-foreground/50" />
                    </button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="start" class="w-35">
                    <DropdownMenuItem v-for="item in visibleMenuItems" :key="item.path" @click="handleSidebarClick(item)" :class="cn('flex justify-center w-full items-center gap-2', {'bg-secondary/50': activeParentMenu?.path === item.path})">
                       <component :is="item.icon" class="w-4 h-4" />
                       <span>{{ item.title }}</span>
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
            </div>
            <div class="flex min-w-0 items-center gap-1.5">
              <ThemeToggle surface="agent" />
            </div>
          </div>

        </header>

        <!-- Content Area -->
        <div class="flex-1 overflow-hidden bg-transparent flex flex-col">
          <!-- 子页面导航栏 -->
          <div v-if="hasPageTabs || needsAppFilter" class="px-3 pt-3 pb-0 flex-shrink-0 md:px-4 md:pt-4">
            <div data-testid="agent-page-toolbar" :data-compact-desktop="isCompactDesktopViewport || undefined" class="flex flex-col items-stretch justify-between gap-3 xl:flex-row xl:items-start">
              <Tabs v-if="hasPageTabs" :model-value="route.path" class="w-full min-w-0 max-w-full xl:w-auto">
                <TabsList data-page-tabs-list :class="cn('app-control-panel', pageTabsListClass(activeParentMenu!.children!.length))">
                  <TabsTrigger
                    v-for="sub in activeParentMenu!.children"
                    :key="sub.path"
                    :value="sub.path"
                    @click="() => { try { router.push(sub.path) } catch (e) { console.error(e) } }"
                    :class="pageTabsTriggerClass"
                  >
                    <component :is="sub.icon" class="w-4 h-4 mr-1 sm:mr-2" />
                    {{ sub.title }}
                  </TabsTrigger>
                </TabsList>
              </Tabs>
              <!-- 右侧控件区域 -->
              <div :class="cn(pageHeaderControlsClass, routePaused && 'hidden')">
                <!-- 应用筛选器 -->
                <div v-if="needsAppFilter" data-app-filter-row class="flex w-full max-w-full items-center gap-2 xl:w-auto">
                  <div v-if="!appStore.loading && appStore.apps.length > 0" data-app-select-shell class="min-w-0 flex-1 xl:flex-none">
                    <label id="agent-app-selector-label" for="agent-app-selector" class="sr-only">选择应用</label>
                    <Select
                      :model-value="appStore.currentAppId || ''"
                      @update:model-value="(v) => appStore.setCurrentApp(v ? String(v) : null)"
                    >
                      <SelectTrigger id="agent-app-selector" aria-labelledby="agent-app-selector-label" class="app-control-panel h-8 w-full min-w-0 text-xs xl:w-36">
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
                  <div id="app-filter-actions" class="flex shrink-0 items-center gap-1.5 empty:hidden sm:hidden"></div>
                </div>
                <!-- 页面自定义控件插槽 -->
                <div id="page-header-actions" :class="pageHeaderActionsClass"></div>
              </div>
            </div>
          </div>
          <div
            data-testid="agent-route-stage"
            class="relative flex-1 min-h-0 overflow-hidden flex flex-col"
            @touchstart.passive="mobileTabSwipeNavigation.onTouchStart"
            @touchend.passive="mobileTabSwipeNavigation.onTouchEnd"
            @touchcancel.passive="mobileTabSwipeNavigation.onTouchCancel"
          >
            <RouterView v-slot="{ Component, route: routeRecord }">
              <Transition
                :name="adminRouteTransition"
                :mode="adminRouteTransition === 'page-fade' ? 'out-in' : undefined"
              >
                <div :key="routeRecord.meta?.preserveQueryState ? routeRecord.path : routeRecord.fullPath" data-testid="agent-route-layer" class="absolute inset-0 flex min-h-0 flex-col">
                  <component :is="Component" />
                </div>
              </Transition>
            </RouterView>
          </div>
        </div>

        <!-- 全局底栏 -->
        <div class="app-shell-panel h-12 sm:h-14 border-t border-border bg-card backdrop-blur flex items-center flex-shrink-0 relative px-3 sm:px-6">
          <!-- 中间标识（绝对定位居中） -->
          <div data-testid="agent-layout-footer-badge" class="absolute left-1/2 -translate-x-1/2 hidden sm:flex items-center text-[10px] text-muted-foreground uppercase tracking-widest font-black pointer-events-none">
            <ShieldCheck class="w-4 h-4 mr-2 text-green-600 animate-pulse" /> Agent Portal Active
          </div>
          <!-- 页面自定义底栏控件插槽（全宽） -->
          <div id="page-footer-actions" class="flex-1 flex items-center"></div>
          <div data-testid="agent-layout-mobile-footer-brand" class="pointer-events-none absolute left-1/2 flex -translate-x-1/2 items-center gap-2 text-muted-foreground sm:hidden">
            <HexLMBrandMark class="w-7 h-7 animate-heartbeat" />
            <span class="text-base font-black tracking-tight">Hex<span class="text-hexlm-brand-accent">LM</span></span>
          </div>
        </div>
      </main>

      <Dialog :open="profileDialogOpen" @update:open="handleProfileDialogOpenChange">
        <DialogScrollContent class="max-w-3xl p-0 sm:max-h-[85vh]" close-class="max-sm:top-2">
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

.layout-background {
  contain: paint;
}

.layout-glow,
.floating-hexagon {
  backface-visibility: hidden;
}

/* 心跳动画 */
.animate-heartbeat {
  animation: heartbeat 2s ease-in-out infinite;
}

/* 浮动动画 */
@keyframes float {
  0%, 100% {
    transform: translateY(0) rotate(0deg);
  }
  50% {
    transform: translateY(-20px) rotate(5deg);
  }
}

@keyframes heartbeat {
  0%, 100% { transform: scale(1); }
  14% { transform: scale(1.15); }
  28% { transform: scale(1); }
  42% { transform: scale(1.1); }
  56% { transform: scale(1); }
}
</style>
