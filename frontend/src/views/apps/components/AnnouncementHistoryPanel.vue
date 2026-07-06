<script setup lang="ts">
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { cn } from '@/lib/utils';
import { formatDateTime } from '@/utils/formatters';
import { Calendar, Eye, History, RefreshCw, Search, Trash2, Users } from 'lucide-vue-next';

type HistoryFilter = 'all' | 'sent' | 'scheduled';

interface Announcement {
    id: string;
    title: string;
    content: string;
    category?: 'system' | 'user';
    target_users: string;
    priority: number;
    status: string;
    pinned: boolean;
    published_at?: string;
    expires_at?: string;
    view_count: number;
    trigger_type?: string;
    trigger_value?: number;
    idle_minutes?: number;
    created_at: string;
}

interface Props {
    announcements: Announcement[];
    filteredAnnouncements: Announcement[];
    loading: boolean;
    error: string;
    search: string;
    filter: HistoryFilter;
    deleteConfirmId: string | null;
}

interface Emits {
    (e: 'update:search', value: string): void;
    (e: 'update:filter', value: HistoryFilter): void;
    (e: 'update:delete-confirm-id', value: string | null): void;
    (e: 'refresh'): void;
    (e: 'retry-load'): void;
    (e: 'delete', id: string): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();

const getCategoryLabel = (category: string) => {
    if (category === 'system') return '系统公告';
    if (category === 'user') return '用户公告';
    return category;
};

const getTargetLabel = (target: string) => {
    const targetLabels: Record<string, string> = {
        all: '全部用户',
        online: '当前在线',
        vip: 'VIP用户',
        version: '指定版本',
    };
    return targetLabels[target] || target;
};
</script>

<template>
    <Card class="shadow-none border-muted/50 bg-card/40 backdrop-blur-sm">
        <CardHeader class="pb-2">
            <CardTitle class="text-base font-bold flex items-center justify-between">
                <span class="flex items-center">
                    <History class="w-4 h-4 mr-2 text-primary" /> 公告历史
                </span>
                <Badge variant="secondary" class="text-xs">
                    {{ props.filteredAnnouncements.length }} / {{ props.announcements.length }} 条
                </Badge>
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-4">
            <div class="flex items-center space-x-3">
                <div class="relative flex-1">
                    <Search class="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted-foreground" />
                    <Input
                        :model-value="props.search"
                        placeholder="搜索公告标题或内容..."
                        class="h-9 pl-9"
                        @update:model-value="emit('update:search', String($event))"
                    />
                </div>
                <div class="flex items-center space-x-1 border rounded-lg p-1">
                    <button
                        @click="emit('update:filter', 'all')"
                        :class="cn('px-3 py-1 text-xs font-medium rounded transition-colors', props.filter === 'all' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted')">
                        全部
                    </button>
                    <button
                        @click="emit('update:filter', 'sent')"
                        :class="cn('px-3 py-1 text-xs font-medium rounded transition-colors', props.filter === 'sent' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted')">
                        已发送
                    </button>
                    <button
                        @click="emit('update:filter', 'scheduled')"
                        :class="cn('px-3 py-1 text-xs font-medium rounded transition-colors', props.filter === 'scheduled' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted')">
                        待发送
                    </button>
                </div>
                <Button variant="outline" size="sm" class="h-9 text-xs" :disabled="props.loading" @click="emit('refresh')">
                    <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': props.loading }" />
                    刷新历史
                </Button>
            </div>

            <StaleDataAlert
                v-if="props.error && props.announcements.length > 0"
                embedded
                title="当前显示的是上次成功加载的公告历史"
                :message="props.error"
                @retry="emit('retry-load')"
            />

            <ListLoadingState v-if="props.loading && props.announcements.length === 0" message="加载公告历史中..." />
            <ListErrorState
                v-else-if="props.error && props.announcements.length === 0"
                embedded
                title="公告历史暂时不可用"
                :message="props.error"
                @retry="emit('retry-load')"
            />
            <ListEmptyState
                v-else-if="props.filteredAnnouncements.length === 0"
                :icon="History"
                :message="props.search || props.filter !== 'all' ? '未找到匹配的公告' : '暂无公告记录'"
                compact
            />
            <div v-else class="space-y-3">
                <div
                    v-for="ann in props.filteredAnnouncements"
                    :key="ann.id"
                    class="p-4 rounded-lg border border-border/50 bg-background/70 hover:border-primary/20 hover:bg-background/90 hover:scale-[1.002] transition-all duration-200"
                >
                    <div class="flex items-start justify-between">
                        <div class="flex-1 min-w-0">
                            <div class="flex items-center space-x-2">
                                <h4 class="font-bold text-sm truncate">{{ ann.title }}</h4>
                                <Badge :variant="ann.status === 'sent' ? 'default' : 'secondary'" class="text-[10px] h-5">
                                    {{ ann.status === 'sent' ? '已发送' : '待发送' }}
                                </Badge>
                                <Badge variant="outline" class="text-[10px] h-5">{{ getCategoryLabel(ann.category || 'user') }}</Badge>
                            </div>
                            <p class="text-xs text-muted-foreground mt-1 line-clamp-2">{{ ann.content }}</p>
                            <div class="flex items-center space-x-4 mt-2 text-[10px] text-muted-foreground">
                                <span class="flex items-center"><Calendar class="w-3 h-3 mr-1" /> {{ formatDateTime(ann.created_at) }}</span>
                                <span class="flex items-center"><Users class="w-3 h-3 mr-1" /> {{ getTargetLabel(ann.target_users) }}</span>
                                <span v-if="ann.view_count" class="flex items-center"><Eye class="w-3 h-3 mr-1" /> 阅读 {{ ann.view_count }}</span>
                            </div>
                        </div>
                        <div v-if="props.deleteConfirmId === ann.id" class="flex items-center space-x-1 ml-2">
                            <Button variant="destructive" size="sm" class="h-7 text-xs px-2" @click="emit('delete', ann.id)">
                                确认删除
                            </Button>
                            <Button variant="ghost" size="sm" class="h-7 text-xs px-2" @click="emit('update:delete-confirm-id', null)">
                                取消
                            </Button>
                        </div>
                        <TooltipButton
                            v-else
                            label="删除公告"
                            variant="ghost"
                            size="icon"
                            class="h-8 w-8 text-muted-foreground hover:text-destructive"
                            @click="emit('update:delete-confirm-id', ann.id)"
                        >
                            <Trash2 class="w-4 h-4" />
                        </TooltipButton>
                    </div>
                </div>
            </div>
        </CardContent>
    </Card>
</template>
