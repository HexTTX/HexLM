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
  Menu,
  X,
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
import { requestServerLogout } from '@/lib/session';
import { pageHeaderActionsClass, pageHeaderControlsClass, pageTabsListClass, pageTabsTriggerClass } from '@/layout/pageActions';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useMobileTabSwipeNavigation } from '@/composables/useMobileTabSwipeNavigation';
import { useAdminRouteTransition } from '@/composables/useAdminRouteTransition';

const router = useRouter();
const route = useRoute();
const userStore = useUserStore();
const appStore = useAppStore();
const { isCompactDesktopViewport } = useAdminViewport();

// 需要显示应用筛选器的模块
const needsAppFilter = computed(() => {
  return route.path.startsWith('/agent-portal/users') ||
         route.path.startsWith('/agent-portal/cards') ||
         route.path.startsWith('/agent-portal/products') ||
         route.path.startsWith('/agent-portal/supply') ||
         route.path.startsWith('/agent-portal/sales');
});

// 当进入需要应用筛选的模块时，加载应用列表
watch(needsAppFilter, (needs) => {
  if (needs) {
    appStore.fetchApps();
  }
}, { immediate: true });

const isCollapsed = ref(true);
const mobileMenuOpen = ref(false);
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
  if (userStore.token) requestServerLogout(userStore.token);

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

const activeParentMenu = computed(() => {
  // 首先检查路径是否以 item.path 开头
  let found = agentMenuItems.find(item => route.path.startsWith(item.path));
  if (found) return found;
  
  // 如果没找到，检查路径是否在某个菜单的 children 中
  for (const item of agentMenuItems) {
    if (item.children) {
      const childMatch = item.children.find(child => route.path === child.path || route.path.startsWith(child.path + '/'));
      if (childMatch) return item;
    }
  }
  return undefined;
});

const activeSidebarIndex = computed(() => {
  return agentMenuItems.findIndex(item => item.path === activeParentMenu.value?.path);
});

const activeChildMenuPath = computed(() => {
  const children = activeParentMenu.value?.children
  const matchedChild = children?.find(child => route.path === child.path || route.path.startsWith(`${child.path}/`))
  return matchedChild?.path ?? route.path
})

const adminRouteTransition = useAdminRouteTransition({
  getCurrentPath: () => activeChildMenuPath.value,
  getSiblingPaths: () => activeParentMenu.value?.children?.map(child => child.path) ?? [],
  isMobileViewport: () => typeof window !== 'undefined' &&
    window.matchMedia('(max-width: 639px)').matches,
});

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

const handleMobileMenuClick = async (item: MenuItem) => {
  try {
    await handleSidebarClick(item);
  } finally {
    mobileMenuOpen.value = false;
  }
};

const mobileTabSwipeNavigation = useMobileTabSwipeNavigation({
  getTabPaths: () => activeParentMenu.value?.children?.map(child => child.path) ?? [],
  getActivePath: () => activeChildMenuPath.value,
  isMobileViewport: () => {
    return (activeParentMenu.value?.children?.length ?? 0) > 1 &&
      typeof window !== 'undefined' &&
      window.matchMedia('(max-width: 639px)').matches;
  },
  navigate: (path) => {
    try {
      router.push(path);
    } catch (error) {
      console.error('Mobile tab navigation error:', error);
    }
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
      <!-- 背景装饰 (仅深色模式) -->
      <div aria-hidden="true" class="layout-background fixed inset-0 overflow-hidden pointer-events-none hidden dark:block">
        <div class="layout-glow app-shell-glow absolute top-0 right-0 w-96 h-96 rounded-full blur-3xl"></div>
        <div class="layout-glow app-shell-glow-secondary absolute bottom-0 left-1/4 w-80 h-80 rounded-full blur-3xl"></div>
      </div>

      <!-- 浮动六边形 -->
      <div aria-hidden="true" class="layout-background fixed inset-0 overflow-hidden pointer-events-none z-0">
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
      <aside :class="cn('app-shell-panel hidden md:flex border-r border-border bg-card backdrop-blur-sm flex-col transition-all duration-300 ease-in-out z-20', isCollapsed ? 'w-12' : 'w-48')">
        <div class="app-shell-divider h-12 flex items-center justify-center border-b overflow-hidden relative flex-shrink-0">
          <!-- 展开状态：Logo + 文字 居中 + 折叠按钮 -->
          <div v-if="!isCollapsed" class="flex items-center justify-center w-full relative">
            <div class="flex items-center space-x-2">
              <svg class="w-7 h-7 animate-heartbeat" viewBox="0 0 200 200" xmlns="http://www.w3.org/2000/svg">
                <path fill="#33A95B" d="M102.3,74.78c14.89,9.06,15.28,25.6,14.68,36.06c-0.12,2.11,2.71,2.87,3.68,1c0.96-1.85,1.78-3.78,2.44-5.76c0.95-2.84,4.67-3.47,6.48-1.09c3.33,4.37,5.12,9.73,5.08,15.23c0,18.91-15.32,34.23-34.23,34.23s-34.21-15.32-34.21-34.21C68,104.13,90.44,91.21,95.42,77.23C96.43,74.42,99.76,73.23,102.3,74.78z"/>
                <path fill="currentColor" d="M99.66,164.37c-5.37,0-11.18-0.92-16.89-2.68c-6.95-2.14-13.28-5.37-18.82-9.59c-9.67-7.36-21.28-21.31-21.72-45.96c-0.05-0.9-0.34-7.43,2.18-16.1c2.44-8.4,8.1-20.55,21.21-30.7c1.27-0.99,2.93-1.31,4.55-0.88c1.83,0.48,3.42,1.87,4.15,3.62c0.79,1.89,1.72,2.16,2.07,2.2c-0.03,0-0.06,0.01-0.01,0.01h0.01c0.43-0.12,2.37-0.79,4.88-3.48c4.95-5.33,8.07-14.12,9.82-20.55c0.41-1.52,1.46-2.83,2.87-3.61c1.4-0.77,2.99-0.93,4.47-0.47c3.61,1.13,10.15,4.59,16.71,10.64c5.28,4.87,12.27,13.06,15.61,24.41c0.46,1.55-0.43,3.18-1.98,3.64c-1.55,0.46-3.18-0.43-3.64-1.98c-2.96-10.07-9.23-17.39-13.96-21.76c-6.19-5.71-11.93-8.54-14.41-9.33c-0.01,0.01-0.02,0.01-0.02,0.02C89.7,67.77,78.43,69.95,77.17,70.11c-0.68,0.08-5.66,0.45-8.25-5.76c-0.01-0.03-0.04-0.06-0.06-0.09c-9.26,7.27-15.56,16.42-18.75,27.18c-2.42,8.19-2.03,14.31-2.02,14.37c0,0.05,0.01,0.11,0.01,0.16c0.16,9.51,2.14,18.03,5.87,25.33c3.24,6.33,7.79,11.76,13.54,16.14c10.73,8.18,23.53,11.07,32.2,11.07c0.23,0,0.45,0,0.67-0.01c8.21-0.14,15.75-1.73,22.43-4.72c5.88-2.63,11.12-6.36,15.58-11.08c10.55-11.16,14.89-25.92,14.51-35.58c-0.01-0.13-0.01-0.27,0-0.41c0.7-22.7-10.68-35.31-17.52-40.82c-1.26-1.01-1.46-2.86-0.45-4.12c1.01-1.26,2.86-1.46,4.12-0.45c3.77,3.03,9.13,8.29,13.3,16.2c4.58,8.67,6.73,18.55,6.4,29.36c0.43,10.89-4.39,27.43-16.11,39.83c-4.99,5.28-10.86,9.45-17.44,12.4c-7.4,3.31-15.72,5.08-24.72,5.24C100.21,164.37,99.93,164.37,99.66,164.37z"/>
              </svg>
              <span class="text-base font-black tracking-tight">Hex<span class="text-emerald-500 dark:text-emerald-400">LM</span></span>
            </div>
            <TooltipButton label="折叠侧边栏" variant="ghost" size="icon" @click="toggleCollapse" class="h-7 w-7 absolute right-2">
              <PanelLeftClose class="w-4 h-4" />
            </TooltipButton>
          </div>
          <!-- 折叠状态：仅 Logo -->
          <svg v-else class="w-9 h-9 animate-heartbeat cursor-pointer hover:opacity-80 transition-opacity" viewBox="0 0 200 200" xmlns="http://www.w3.org/2000/svg" @click="toggleCollapse">
              <path fill="#33A95B" d="M102.3,74.78c14.89,9.06,15.28,25.6,14.68,36.06c-0.12,2.11,2.71,2.87,3.68,1c0.96-1.85,1.78-3.78,2.44-5.76c0.95-2.84,4.67-3.47,6.48-1.09c3.33,4.37,5.12,9.73,5.08,15.23c0,18.91-15.32,34.23-34.23,34.23s-34.21-15.32-34.21-34.21C68,104.13,90.44,91.21,95.42,77.23C96.43,74.42,99.76,73.23,102.3,74.78z"/>
              <path fill="currentColor" d="M99.66,164.37c-5.37,0-11.18-0.92-16.89-2.68c-6.95-2.14-13.28-5.37-18.82-9.59c-9.67-7.36-21.28-21.31-21.72-45.96c-0.05-0.9-0.34-7.43,2.18-16.1c2.44-8.4,8.1-20.55,21.21-30.7c1.27-0.99,2.93-1.31,4.55-0.88c1.83,0.48,3.42,1.87,4.15,3.62c0.79,1.89,1.72,2.16,2.07,2.2c-0.03,0-0.06,0.01-0.01,0.01h0.01c0.43-0.12,2.37-0.79,4.88-3.48c4.95-5.33,8.07-14.12,9.82-20.55c0.41-1.52,1.46-2.83,2.87-3.61c1.4-0.77,2.99-0.93,4.47-0.47c3.61,1.13,10.15,4.59,16.71,10.64c5.28,4.87,12.27,13.06,15.61,24.41c0.46,1.55-0.43,3.18-1.98,3.64c-1.55,0.46-3.18-0.43-3.64-1.98c-2.96-10.07-9.23-17.39-13.96-21.76c-6.19-5.71-11.93-8.54-14.41-9.33c-0.01,0.01-0.02,0.01-0.02,0.02C89.7,67.77,78.43,69.95,77.17,70.11c-0.68,0.08-5.66,0.45-8.25-5.76c-0.01-0.03-0.04-0.06-0.06-0.09c-9.26,7.27-15.56,16.42-18.75,27.18c-2.42,8.19-2.03,14.31-2.02,14.37c0,0.05,0.01,0.11,0.01,0.16c0.16,9.51,2.14,18.03,5.87,25.33c3.24,6.33,7.79,11.76,13.54,16.14c10.73,8.18,23.53,11.07,32.2,11.07c0.23,0,0.45,0,0.67-0.01c8.21-0.14,15.75-1.73,22.43-4.72c5.88-2.63,11.12-6.36,15.58-11.08c10.55-11.16,14.89-25.92,14.51-35.58c-0.01-0.13-0.01-0.27,0-0.41c0.7-22.7-10.68-35.31-17.52-40.82c-1.26-1.01-1.46-2.86-0.45-4.12c1.01-1.26,2.86-1.46,4.12-0.45c3.77,3.03,9.13,8.29,13.3,16.2c4.58,8.67,6.73,18.55,6.4,29.36c0.43,10.89-4.39,27.43-16.11,39.83c-4.99,5.28-10.86,9.45-17.44,12.4c-7.4,3.31-15.72,5.08-24.72,5.24C100.21,164.37,99.93,164.37,99.66,164.37z"/>
            </svg>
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
              <div v-for="item in agentMenuItems" :key="item.path" class="relative z-10">
              <Tooltip :key="`tooltip-${item.path}`" :delay-duration="0" :disabled="!isCollapsed">
                <TooltipTrigger as-child>
                  <button @click="handleSidebarClick(item)" :aria-label="item.title" :class="cn('hexlm-sidebar-trigger relative z-10 w-full flex items-center rounded-md transition-all duration-200 group h-9 justify-center', activeParentMenu?.path === item.path ? 'text-primary-foreground' : 'text-muted-foreground hover:bg-secondary/80 hover:text-foreground')">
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
               <div :class="cn('w-full flex items-center transition-all cursor-pointer hover:opacity-80 rounded-md p-1 hover:bg-secondary/50', isCollapsed ? 'justify-center' : '')">
                <IdenticonAvatar
                  :seed="userStore.user?.id || userStore.user?.username || 'agent'"
                  kind="agent"
                  :label="`${userStore.user?.username || 'Agent'}头像`"
                  size="sm"
                />
                <div :class="cn('transition-all duration-300 text-left overflow-hidden', isCollapsed ? 'opacity-0 w-0 ml-0' : 'opacity-100 ml-3')">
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
      <main class="flex-1 flex flex-col h-dvh md:h-screen overflow-hidden bg-transparent">
        <header data-testid="agent-layout-header" class="app-shell-panel relative min-h-12 h-auto bg-card backdrop-blur border-b border-border z-10 flex-shrink-0">
          <div class="min-h-12 flex flex-wrap items-center justify-between gap-2 px-3 py-1.5 md:h-full md:flex-nowrap md:py-0 md:pl-6 md:pr-4">
            <div class="flex min-w-0 items-center gap-1.5 md:gap-2">
                <button
                  v-if="!isCompactDesktopViewport"
                  data-testid="agent-mobile-menu-trigger"
                  type="button"
                  class="md:hidden inline-flex h-9 w-9 items-center justify-center rounded-md text-foreground hover:bg-muted/50 transition-colors outline-none"
                  :aria-label="mobileMenuOpen ? '关闭移动端导航' : '打开移动端导航'"
                  :aria-expanded="mobileMenuOpen"
                  aria-controls="agent-mobile-menu-panel"
                  @click="mobileMenuOpen = !mobileMenuOpen"
                >
                  <X v-if="mobileMenuOpen" class="h-5 w-5" />
                  <Menu v-else class="h-5 w-5" />
                </button>
                <DropdownMenu>
                  <DropdownMenuTrigger as-child>
                    <button class="flex min-w-0 items-center text-base font-bold tracking-tight text-foreground hover:bg-muted/50 px-2 py-1 md:-ml-2 rounded-md transition-colors outline-none md:text-lg" :aria-label="`切换到${activeParentMenu?.title || '模块'}`">
                       <component :is="activeParentMenu?.icon" class="w-5 h-5 mr-2 text-primary shrink-0" v-if="activeParentMenu?.icon" />
                       <span class="truncate">{{ activeParentMenu?.title }}</span>
                       <ChevronDown class="w-4 h-4 ml-1 text-muted-foreground/50" />
                    </button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="start" class="w-35">
                    <DropdownMenuItem v-for="item in agentMenuItems" :key="item.path" @click="handleSidebarClick(item)" :class="cn('flex justify-center w-full items-center gap-2', {'bg-secondary/50': activeParentMenu?.path === item.path})">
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

          <div
            v-if="mobileMenuOpen"
            id="agent-mobile-menu-panel"
            data-testid="agent-mobile-menu-panel"
            role="menu"
            class="app-control-panel absolute inset-x-0 top-full z-30 border-b border-border bg-card/95 p-2 shadow-lg backdrop-blur md:hidden"
          >
            <button
              v-for="item in agentMenuItems"
              :key="`mobile-${item.path}`"
              data-testid="agent-mobile-menu-item"
              type="button"
              role="menuitem"
              :aria-current="activeParentMenu?.path === item.path ? 'page' : undefined"
              :class="cn('flex min-h-10 w-full items-center justify-start gap-3 rounded-md px-3 py-2 text-sm font-medium transition-colors', activeParentMenu?.path === item.path ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-secondary/80 hover:text-foreground')"
              @click="handleMobileMenuClick(item)"
            >
              <component :is="item.icon" class="h-4 w-4 shrink-0" />
              <span>{{ item.title }}</span>
            </button>
          </div>

        </header>
        
        <!-- Content Area -->
        <div class="flex-1 overflow-hidden bg-transparent flex flex-col">
          <!-- 子页面导航栏 -->
          <div v-if="activeParentMenu?.children?.length && activeParentMenu.children.length > 1" class="px-3 pt-3 pb-0 flex-shrink-0 md:px-4 md:pt-4">
            <div data-testid="agent-page-toolbar" :data-compact-desktop="isCompactDesktopViewport || undefined" class="flex flex-col items-stretch justify-between gap-3 xl:flex-row xl:items-start">
              <Tabs :model-value="route.path" class="w-full min-w-0 max-w-full xl:w-auto">
                <TabsList data-page-tabs-list :class="cn('app-control-panel', pageTabsListClass(activeParentMenu.children.length))">
                  <TabsTrigger
                    v-for="sub in activeParentMenu.children"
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
              <div :class="pageHeaderControlsClass">
                <!-- 应用筛选器 -->
                <div v-if="needsAppFilter" data-app-filter-row class="flex w-full max-w-full items-center gap-2 xl:w-auto">
                  <div v-if="!appStore.loading && appStore.apps.length > 0" data-app-select-shell class="min-w-0 flex-1 xl:flex-none">
                    <label id="agent-app-selector-label" for="agent-app-selector" class="sr-only">选择应用</label>
                    <Select
                      :model-value="appStore.currentAppId || ''"
                      @update:model-value="(v) => appStore.setCurrentApp(v ? String(v) : null)"
                    >
                      <SelectTrigger id="agent-app-selector" aria-labelledby="agent-app-selector-label" class="h-8 w-full min-w-0 text-xs xl:w-36">
                        <Package class="w-3.5 h-3.5 mr-2 text-muted-foreground" />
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
                <div :key="routeRecord.fullPath" data-testid="agent-route-layer" class="absolute inset-0 flex min-h-0 flex-col">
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
            <span class="text-base font-black tracking-tight">HEX<span class="text-emerald-500 dark:text-emerald-400">LM</span></span>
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
  transform: translateZ(0);
}

.layout-glow,
.floating-hexagon {
  transform: translateZ(0);
  backface-visibility: hidden;
  will-change: transform;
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
