<script setup lang="ts">
// AppAnnouncement: the web store's notice for one line. In-client messages to users moved to the
// message push page; the store notice stays here until the store is rebuilt.
import { onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ArrowLeft, Loader2, Settings2, ShieldCheck, Store } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import type { App } from '@/types';
import ShopAnnouncementPanel from './components/ShopAnnouncementPanel.vue';

const route = useRoute();
const router = useRouter();
const toast = useToast();
const scrollbarAlignment = useScrollbarContentAlignment();

const loading = ref(true);
const app = ref<App | null>(null);

async function fetchAppInfo() {
    const id = route.query.id;
    if (!id) {
        void router.push('/dashboard/overview');
        return;
    }
    loading.value = true;
    try {
        const response = await api.get(`/apps/${id}`);
        app.value = response.data;
    } catch {
        toast.error('获取应用信息失败');
    } finally {
        loading.value = false;
    }
}

onMounted(fetchAppInfo);
</script>

<template>
    <div class="flex-1 flex flex-col h-full bg-transparent relative overflow-hidden">
        <div v-if="loading" class="flex justify-center py-20 flex-1">
            <Loader2 class="h-8 w-8 animate-spin text-muted-foreground" />
        </div>

        <div v-else-if="app" :ref="scrollbarAlignment.setScrollContainer" data-testid="announcement-page" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="announcement-content" class="space-y-3 md:space-y-4">
                <div data-testid="announcement-identity" class="flex flex-row items-center gap-2 opacity-70">
                    <div data-testid="announcement-title-row" class="flex flex-1 min-w-0 items-center gap-2">
                        <Store class="w-4 h-4 shrink-0 text-primary" />
                        <h2 data-testid="announcement-title" class="min-w-0 truncate text-xs font-bold tracking-widest uppercase">商城公告: {{ app.name }}</h2>
                    </div>
                    <Badge data-testid="announcement-app-id" variant="secondary" class="max-w-[8rem] shrink-0 truncate font-mono text-[10px] h-4">{{ app.app_id }}</Badge>
                </div>
                <ShopAnnouncementPanel :app-id="app.app_id" />
            </div>
        </div>

        <div class="app-shell-panel h-14 border-t border-border flex items-center justify-between px-6 flex-shrink-0 relative">
            <Button variant="ghost" size="sm" class="h-9 text-xs font-bold text-muted-foreground hover:text-primary px-3" @click="router.push('/dashboard/overview')">
                <ArrowLeft class="w-3.5 h-3.5 mr-1.5" />返回概况
            </Button>
            <div data-testid="announcement-footer-status" class="absolute left-1/2 -translate-x-1/2 hidden items-center text-[10px] text-muted-foreground uppercase tracking-widest font-black sm:flex">
                <ShieldCheck class="w-4 h-4 mr-2 text-success animate-pulse" /> Security Sync Active
            </div>
            <Button variant="ghost" size="sm" class="app-control-panel h-9 text-xs font-bold text-muted-foreground hover:text-primary px-3" @click="router.push('/apps/info?id=' + app?.app_id)">
                <Settings2 class="w-3.5 h-3.5 mr-1.5" />进入配置
            </Button>
        </div>
    </div>
</template>
