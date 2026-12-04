<script setup lang="ts">
// AppVersionListCard: the versions of a line, newest code first, with copy, revoke and delete actions.
import { computed, ref } from 'vue';
import { useElementSize, useMediaQuery } from '@vueuse/core';
import { History, Package, Plus } from 'lucide-vue-next';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { AppVersion } from '@/types/version';
import AppVersionRowItem from './AppVersionRowItem.vue';
import { VERSION_TABLE_COLUMNS } from './appVersionGrid';

const props = defineProps<{
    versions: AppVersion[];
    loading: boolean;
    loadError: string;
    // The version an action is running on; its buttons stay disabled until it finishes.
    busyId: string;
    // The fingerprint of the line's code signing key; empty while none is registered.
    lineFingerprint: string;
}>();

const emit = defineEmits<{
    retry: [];
    publish: [];
    'copy-public-key': [version: AppVersion];
    'copy-version-id': [version: AppVersion];
    revoke: [version: AppVersion];
    delete: [version: AppVersion];
    manifest: [version: AppVersion];
}>();

// Tablets and phones list cards; wide screens a table. The table needs about 572px for its six
// columns and three row actions, which the half-width card on a wide screen only has from about
// 1320px, so below that it keeps the cards too.
const TABLE_MIN_WIDTH = 572;
const wideScreen = useMediaQuery('(min-width: 1024px)');
const listBox = ref<HTMLElement | null>(null);
const { width } = useElementSize(listBox);
const layout = computed(() => wideScreen.value && width.value >= TABLE_MIN_WIDTH ? 'table' : 'card');
</script>

<template>
    <Card data-testid="app-version-list-card" class="app-content-panel min-w-0 shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="flex items-center justify-between gap-2 text-lg font-bold">
                <span class="flex items-center gap-2">
                    <span class="flex items-center">
                        <History class="mr-2 h-5 w-5 text-primary" /> 版本列表
                    </span>
                    <span v-if="versions.length > 0" data-testid="app-version-count" class="text-xs font-normal text-muted-foreground">共 {{ versions.length }} 个</span>
                </span>
                <Button
                    data-testid="app-version-open-publish"
                    size="sm"
                    class="h-8 px-3 text-xs font-medium"
                    @click="emit('publish')"
                >
                    <Plus class="mr-1 h-3.5 w-3.5" /> 发布新版
                </Button>
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-3 pt-1">
            <div ref="listBox" data-testid="app-version-list-box" class="min-w-0">
                <ListLoadingState v-if="loading && versions.length === 0" class="py-10" message="正在加载版本列表..." />
                <ListErrorState
                    v-else-if="loadError && versions.length === 0"
                    title="版本列表暂时不可用"
                    :message="loadError"
                    @retry="emit('retry')"
                />
                <template v-else>
                    <StaleDataAlert
                        v-if="loadError"
                        class="mb-3"
                        title="当前显示的是上次成功加载的版本列表"
                        :message="loadError"
                        @retry="emit('retry')"
                    />
                    <ListEmptyState v-if="versions.length === 0" data-testid="app-version-empty" :icon="Package" message="还没有发布版本" compact />
                    <div v-else data-testid="app-version-list" :data-layout="layout" class="overflow-hidden rounded-lg border border-border/60">
                        <div
                            v-if="layout === 'table'"
                            data-testid="app-version-list-head"
                            :class="['grid items-center gap-x-2 border-b border-border/60 bg-muted/40 px-3 py-2 text-xs font-medium text-muted-foreground', VERSION_TABLE_COLUMNS]"
                        >
                            <span>版本号</span>
                            <span class="text-center">版本码</span>
                            <span class="text-center">平台</span>
                            <span class="text-center">状态</span>
                            <span class="text-center">发布时间</span>
                            <span class="text-center">操作</span>
                        </div>
                        <div class="divide-y divide-border/60">
                            <AppVersionRowItem
                                v-for="version in props.versions"
                                :key="version.version_id"
                                :version="version"
                                :layout="layout"
                                :busy="busyId === version.version_id"
                                :line-fingerprint="lineFingerprint"
                                @copy-public-key="emit('copy-public-key', $event)"
                                @copy-version-id="emit('copy-version-id', $event)"
                                @revoke="emit('revoke', $event)"
                                @delete="emit('delete', $event)"
                                @manifest="emit('manifest', $event)"
                            />
                        </div>
                    </div>
                </template>
            </div>
        </CardContent>
    </Card>
</template>
