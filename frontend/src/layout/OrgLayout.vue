<script setup lang="ts">
// OrgLayout: the enterprise admin's console shell; the same look as the owner's, with only the
// pages of the account's own organization and its name in the header.
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Building2, ChevronDown, Hexagon, LogOut, PanelLeftClose, ShieldCheck, User as UserIcon } from 'lucide-vue-next';
import HexLMBrandMark from '@/components/HexLMBrandMark.vue';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import ThemeToggle from '@/components/ThemeToggle.vue';
import { TooltipButton } from '@/components/ui/button';
import { Dialog, DialogScrollContent } from '@/components/ui/dialog';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import type { MenuItem } from '@/config/menu';
import { ORG_PORTAL_HOME, orgMenuItems } from '@/config/org-menu';
import { authApi } from '@/lib/axios';
import { markExplicitLogout, requestServerLogout } from '@/lib/session';
import { cn } from '@/lib/utils';
import { useAppStore } from '@/stores/app';
import { useUserStore, type UserOrganization } from '@/stores/user';
import Profile from '@/views/Profile.vue';

const PROFILE_PATH = '/org-portal/profile';

const router = useRouter();
const route = useRoute();
const userStore = useUserStore();
const appStore = useAppStore();

const isCollapsed = ref(true);
const profileDialogOpen = ref(false);
const profileDialogKey = ref(0);
const lastNonProfilePath = ref(ORG_PORTAL_HOME);

const organizationName = computed(() => userStore.user?.organization?.name ?? '');

// A fresh sign-in carries no organization yet; the profile endpoint names it.
onMounted(async () => {
    if (userStore.user?.organization) return;
    try {
        const response = await authApi.get<{ organization?: UserOrganization }>('/auth/me');
        if (response.data.organization) userStore.updateUser({ organization: response.data.organization });
    } catch {
        // The header simply goes without the name; the pages say what went wrong.
    }
});

watch(() => route.path, path => {
    if (path === PROFILE_PATH) {
        profileDialogOpen.value = true;
        return;
    }
    profileDialogOpen.value = false;
    lastNonProfilePath.value = path;
}, { immediate: true });

function handleLogout() {
    const token = userStore.token;
    markExplicitLogout();
    if (token) void requestServerLogout(token);
    userStore.logout();
    appStore.reset();
    void router.push('/login');
}

function handleProfileDialogOpenChange(open: boolean) {
    profileDialogOpen.value = open;
    if (open) return;
    profileDialogKey.value += 1;
    if (route.path === PROFILE_PATH) void router.push(lastNonProfilePath.value || ORG_PORTAL_HOME);
}

const activeParentMenu = computed(() => orgMenuItems.find(item => item.children?.some(child => route.path === child.path || route.path.startsWith(`${child.path}/`))) ?? orgMenuItems[0]);
const activeSidebarIndex = computed(() => orgMenuItems.findIndex(item => item.path === activeParentMenu.value?.path));

function open(item: MenuItem) {
    void router.push(item.children?.[0]?.path ?? item.path);
}
</script>

<template>
    <TooltipProvider>
        <div data-testid="org-layout-shell" class="app-shell relative isolate flex h-dvh overflow-hidden bg-background font-sans text-foreground md:h-screen">
            <div aria-hidden="true" class="app-shell-visual-backdrop pointer-events-none absolute inset-0 z-background" />
            <div aria-hidden="true" class="layout-background pointer-events-none fixed inset-0 z-background hidden overflow-hidden dark:block">
                <div class="layout-glow app-shell-glow absolute right-0 top-0 h-96 w-96 rounded-full blur-3xl"></div>
                <div class="layout-glow app-shell-glow-secondary absolute bottom-0 left-1/4 h-80 w-80 rounded-full blur-3xl"></div>
            </div>
            <div aria-hidden="true" class="layout-background pointer-events-none fixed inset-0 z-background overflow-hidden">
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
                    <Hexagon class="h-full w-full" />
                </div>
            </div>

            <aside :class="cn('app-shell-panel z-navigation hidden flex-col border-r border-border bg-card backdrop-blur-sm transition-[width,background-color,border-color,color] duration-300 ease-in-out md:flex', isCollapsed ? 'w-12' : 'w-48')">
                <div class="app-shell-divider relative flex h-12 flex-shrink-0 items-center justify-center overflow-hidden border-b">
                    <div v-if="!isCollapsed" class="relative flex w-full items-center justify-center">
                        <div class="flex items-center space-x-2">
                            <HexLMBrandMark class="animate-heartbeat h-7 w-7" />
                            <span class="text-base font-black tracking-tight">Hex<span class="text-hexlm-brand-accent">LM</span></span>
                        </div>
                        <TooltipButton label="折叠侧边栏" variant="ghost" size="icon" class="absolute right-2 h-7 w-7" @click="isCollapsed = true">
                            <PanelLeftClose class="h-4 w-4" />
                        </TooltipButton>
                    </div>
                    <HexLMBrandMark v-else class="animate-heartbeat h-9 w-9 cursor-pointer transition-opacity hover:opacity-80" @click="isCollapsed = false" />
                </div>

                <div class="custom-scrollbar flex-1 overflow-y-auto overflow-x-hidden py-3">
                    <nav class="hexlm-sidebar-nav relative isolate">
                        <div
                            v-if="activeSidebarIndex >= 0"
                            data-testid="org-sidebar-indicator"
                            aria-hidden="true"
                            class="hexlm-sidebar-indicator rounded-md shadow-sm"
                            :style="{ '--hexlm-sidebar-active-index': activeSidebarIndex }"
                        />
                        <div class="space-y-1 px-2">
                            <div v-for="item in orgMenuItems" :key="item.path" class="relative z-10">
                                <Tooltip :delay-duration="0" :disabled="!isCollapsed">
                                    <TooltipTrigger as-child>
                                        <button
                                            type="button"
                                            :aria-label="item.title"
                                            :class="cn('hexlm-sidebar-trigger group relative z-10 flex h-9 w-full items-center justify-center rounded-md transition-[color,background-color,border-color] duration-200', activeParentMenu?.path === item.path ? 'text-primary-foreground' : 'text-muted-foreground hover:bg-secondary/80 hover:text-foreground')"
                                            @click="open(item)"
                                        >
                                            <component :is="item.icon" :class="cn('h-4 w-4 flex-shrink-0', !isCollapsed && 'mr-2')" />
                                            <span v-if="!isCollapsed" class="overflow-hidden whitespace-nowrap text-sm font-medium">{{ item.title }}</span>
                                        </button>
                                    </TooltipTrigger>
                                    <TooltipContent side="right" :side-offset="10">{{ item.title }}</TooltipContent>
                                </Tooltip>
                            </div>
                        </div>
                    </nav>
                </div>

                <div class="app-shell-divider flex h-14 flex-shrink-0 items-center overflow-hidden border-t px-2">
                    <DropdownMenu>
                        <DropdownMenuTrigger as-child>
                            <div :class="cn('flex w-full cursor-pointer items-center rounded-md p-1 transition-[color,background-color,opacity] hover:bg-secondary/50 hover:opacity-80', isCollapsed ? 'justify-center' : '')">
                                <IdenticonAvatar :seed="userStore.user?.id || userStore.user?.username || 'org-admin'" :label="`${userStore.user?.username || '企业管理'}头像`" size="sm" />
                                <div :class="cn('overflow-hidden text-left transition-[width,opacity,margin] duration-300', isCollapsed ? 'ml-0 w-0 opacity-0' : 'ml-3 opacity-100')">
                                    <p class="w-32 truncate text-xs font-bold text-foreground">{{ userStore.user?.username || '企业管理' }}</p>
                                    <p class="w-32 truncate text-[10px] text-muted-foreground">企业管理</p>
                                </div>
                            </div>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent data-testid="org-profile-menu" align="end" class="w-40">
                            <DropdownMenuItem @click="router.push(PROFILE_PATH)"><UserIcon class="mr-2 h-4 w-4" />个人资料</DropdownMenuItem>
                            <DropdownMenuSeparator />
                            <DropdownMenuItem class="text-destructive" @click="handleLogout"><LogOut class="mr-2 h-4 w-4" />退出登录</DropdownMenuItem>
                        </DropdownMenuContent>
                    </DropdownMenu>
                </div>
            </aside>

            <main class="relative z-content flex h-dvh flex-1 flex-col overflow-hidden bg-transparent md:h-screen">
                <header data-testid="org-layout-header" class="app-shell-panel relative z-navigation h-12 flex-shrink-0 border-b border-border bg-card backdrop-blur">
                    <div class="flex h-12 items-center justify-between gap-2 px-3 md:pl-6 md:pr-4">
                        <DropdownMenu>
                            <DropdownMenuTrigger as-child>
                                <button class="flex min-w-0 items-center rounded-md px-2 py-1 text-base font-bold tracking-tight text-foreground outline-none transition-colors hover:bg-muted/50 md:-ml-2 md:text-lg" :aria-label="`切换到${activeParentMenu?.title || '模块'}`">
                                    <component :is="activeParentMenu?.icon" v-if="activeParentMenu?.icon" class="mr-2 h-5 w-5 shrink-0 text-primary" />
                                    <span class="truncate">{{ activeParentMenu?.title }}</span>
                                    <ChevronDown class="ml-1 h-4 w-4 text-muted-foreground/50" />
                                </button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="start" class="w-35">
                                <DropdownMenuItem v-for="item in orgMenuItems" :key="item.path" :class="cn('flex w-full items-center justify-center gap-2', { 'bg-secondary/50': activeParentMenu?.path === item.path })" @click="open(item)">
                                    <component :is="item.icon" class="h-4 w-4" />
                                    <span>{{ item.title }}</span>
                                </DropdownMenuItem>
                            </DropdownMenuContent>
                        </DropdownMenu>
                        <div class="flex min-w-0 items-center gap-1.5">
                            <span v-if="organizationName" data-testid="org-layout-name" class="flex min-w-0 items-center gap-1.5 text-sm font-semibold text-foreground">
                                <Building2 class="h-4 w-4 shrink-0 text-primary" />
                                <span class="truncate">{{ organizationName }}</span>
                            </span>
                            <ThemeToggle />
                        </div>
                    </div>
                </header>

                <div data-testid="org-route-stage" class="relative flex min-h-0 flex-1 flex-col overflow-hidden">
                    <RouterView v-slot="{ Component, route: routeRecord }">
                        <div :key="routeRecord.meta?.preserveQueryState ? routeRecord.path : routeRecord.fullPath" class="absolute inset-0 flex min-h-0 flex-col">
                            <component :is="Component" />
                        </div>
                    </RouterView>
                </div>

                <div class="app-shell-panel relative flex h-12 flex-shrink-0 items-center border-t border-border bg-card px-3 backdrop-blur sm:h-14 sm:px-6">
                    <div data-testid="org-layout-footer-badge" class="pointer-events-none absolute left-1/2 hidden -translate-x-1/2 items-center text-[10px] font-black uppercase tracking-widest text-muted-foreground sm:flex">
                        <ShieldCheck class="mr-2 h-4 w-4 animate-pulse text-success" /> Enterprise Portal Active
                    </div>
                    <div id="page-footer-actions" class="flex flex-1 items-center"></div>
                    <div class="pointer-events-none absolute left-1/2 flex -translate-x-1/2 items-center gap-2 text-muted-foreground sm:hidden">
                        <HexLMBrandMark class="animate-heartbeat h-7 w-7" />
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
.custom-scrollbar::-webkit-scrollbar-thumb { background: hsl(var(--muted-foreground) / 0.2); border-radius: 2px; }

.layout-background {
    contain: paint;
}

.layout-glow,
.floating-hexagon {
    backface-visibility: hidden;
}

.animate-heartbeat {
    animation: heartbeat 2s ease-in-out infinite;
}

@keyframes float {
    0%, 100% { transform: translateY(0) rotate(0deg); }
    50% { transform: translateY(-20px) rotate(5deg); }
}

@keyframes heartbeat {
    0%, 100% { transform: scale(1); }
    14% { transform: scale(1.15); }
    28% { transform: scale(1); }
    42% { transform: scale(1.1); }
    56% { transform: scale(1); }
}
</style>
