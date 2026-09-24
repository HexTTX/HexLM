/******************************************************************************
 *  File: frontend/src/views/apps/components/AppVersionManagementPanel.vue
 *  Description: Vue component AppVersionManagementPanel for AppVersionManagementPanel, with script setup and template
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
import { computed, ref } from 'vue';
import { useElementSize, useWindowSize } from '@vueuse/core';
import DecryptedText from '@/components/DecryptedText.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';
import {
    AlertTriangle,
    Check,
    Copy,
    Eye,
    EyeOff,
    GripVertical,
    History,
    Key,
    Link,
    Loader2,
    Package,
    Pencil,
    Power,
    Rocket,
    RotateCw,
    Trash2,
    Upload,
    XCircle,
} from 'lucide-vue-next';

type PublishType = 'upload' | 'link';
type PointerLike = MouseEvent | TouchEvent;

interface AppVersion {
    id: string;
    app_id: string;
    version: string;
    version_code: number;
    version_key: string;
    title: string;
    description: string;
    download_url: string;
    file_size: number;
    file_hash: string;
    platform: string;
    force_update: boolean;
    min_version: string;
    status: string;
    published_at: string;
    created_at: string;
}

interface NewVersionForm {
    version: string;
    platform: string;
    description: string;
    download_url: string;
    file_size: number;
    force_update: boolean;
    min_version: string;
}

interface Props {
    versions: AppVersion[];
    versionLoadError: string;
    versionDragMode: boolean;
    versionDragIndex: number | null;
    versionDragOverIndex: number | null;
    versionLongPressHandlers: Record<string, (e: PointerLike) => void>;
    showSecret: boolean;
    publishType: PublishType;
    newVersion: NewVersionForm;
    versionDragging: boolean;
    versionUploading: boolean;
    versionUploadProgress: number;
    selectedVersionFile: File | null;
    versionDeletingId?: string;
    versionKeyResettingId?: string;
    dialogInputClass: string;
    dialogSelectTriggerClass: string;
    dialogTextareaClass: string;
}

interface Emits {
    (e: 'retry-load'): void;
    (e: 'exit-drag-mode'): void;
    (e: 'drag-start', event: DragEvent, index: number): void;
    (e: 'drag-over', event: DragEvent, index: number): void;
    (e: 'drag-leave'): void;
    (e: 'drop-version', event: DragEvent, index: number): void;
    (e: 'drag-end'): void;
    (e: 'delete-version', value: AppVersion): void;
    (e: 'toggle-version-status', value: AppVersion): void;
    (e: 'toggle-version-force-update', value: AppVersion): void;
    (e: 'reveal-version-key'): void;
    (e: 'edit-version-key', value: AppVersion): void;
    (e: 'reset-version-key', value: AppVersion): void;
    (e: 'copy-version-key', value: string): void;
    (e: 'update:publish-type', value: PublishType): void;
    (e: 'update:new-version-field', field: keyof NewVersionForm, value: string | number | boolean): void;
    (e: 'update:version-dragging', value: boolean): void;
    (e: 'select-version-file', value: File): void;
    (e: 'upload-selected-file'): void;
    (e: 'create-version'): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();

const versionFileInput = ref<HTMLInputElement | null>(null);
const publishPanelRef = ref<HTMLElement | null>(null);
const { height: publishPanelHeight } = useElementSize(publishPanelRef);
const { width: viewportWidth } = useWindowSize();

const historyPanelStyle = computed(() => {
    if (viewportWidth.value < 1280 || publishPanelHeight.value <= 0) {
        return undefined;
    }

    return { height: `${publishPanelHeight.value}px` };
});

const formatFileSize = (bytes: number): string => {
    if (bytes < 1024) return bytes + ' B';
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
    if (bytes < 1024 * 1024 * 1024) return (bytes / 1024 / 1024).toFixed(1) + ' MB';
    return (bytes / 1024 / 1024 / 1024).toFixed(1) + ' GB';
};

const triggerVersionFileInput = () => {
    versionFileInput.value?.click();
};

const selectFiles = (files: FileList | null | undefined) => {
    if (files && files.length > 0 && files[0]) {
        emit('select-version-file', files[0]);
    }
};

const handleVersionDrop = (event: DragEvent) => {
    emit('update:version-dragging', false);
    selectFiles(event.dataTransfer?.files);
};

const handleVersionFileSelect = (event: Event) => {
    const target = event.target as HTMLInputElement;
    selectFiles(target.files);
};
</script>

<template>
    <Card class="app-content-panel shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <div class="flex flex-col gap-1 sm:flex-row sm:items-center sm:justify-between">
                <CardTitle class="text-lg font-bold flex items-center">
                    <Package class="w-5 h-5 mr-2 text-primary" /> 版本管理
                </CardTitle>
                <CardDescription class="text-sm sm:text-right">
                    管理应用版本，支持上传安装包或直链发布。可控制版本状态、强制更新策略。
                </CardDescription>
            </div>
        </CardHeader>
        <CardContent class="pt-1">
            <div class="grid gap-4 xl:items-start xl:grid-cols-[minmax(320px,1fr)_minmax(0,2fr)]">
                <section class="min-w-0 xl:order-2 xl:min-h-0">
                    <div
                        class="min-w-0 space-y-4 xl:h-full xl:min-h-0 xl:overflow-y-auto xl:pr-1 xl:[scrollbar-gutter:stable]"
                        :style="historyPanelStyle">
                        <div class="p-3 rounded-lg border">
                            <div data-testid="version-history-header" class="flex flex-col items-stretch gap-2 mb-3 sm:flex-row sm:items-center sm:justify-between">
                                <span class="text-[10px] font-bold text-sky-700 uppercase tracking-wider flex items-center">
                                    <History class="w-3 h-3 mr-1.5" /> 版本历史
                                </span>
                                <div data-testid="version-history-helper" class="flex flex-col items-stretch gap-1 sm:flex-row sm:items-center sm:gap-2">
                                    <span class="text-[10px] leading-tight text-muted-foreground sm:text-right">长按版本卡片进入排序模式</span>
                                    <Button v-if="props.versionDragMode" size="sm" @click="emit('exit-drag-mode')"
                                        class="h-7 w-full justify-center text-[10px] px-3 font-bold shadow-md bg-primary hover:bg-primary/90 hover:shadow-lg hover:shadow-primary/20 text-primary-foreground transition-all duration-200 sm:w-auto">
                                        <XCircle class="w-3 h-3 mr-1.5" /> 退出排序
                                    </Button>
                                </div>
                            </div>
                            <div data-testid="version-summary-grid" class="grid grid-cols-3 gap-1.5 sm:gap-2">
                                <div data-testid="version-summary-card" class="flex items-center justify-between gap-2 rounded-lg border border-border/50 bg-background/70 px-2 py-2 sm:gap-3 sm:px-3">
                                    <div class="whitespace-nowrap text-[10px] font-bold uppercase tracking-wider text-muted-foreground">版本总数</div>
                                    <div class="text-sm font-black text-foreground">{{ props.versions.length }}</div>
                                </div>
                                <div data-testid="version-summary-card" class="flex items-center justify-between gap-2 rounded-lg border border-green-500/20 bg-green-500/10 px-2 py-2 sm:gap-3 sm:px-3">
                                    <div class="whitespace-nowrap text-[10px] font-bold uppercase tracking-wider text-muted-foreground">已启用</div>
                                    <div class="text-sm font-black text-green-600">{{ props.versions.filter(v => v.status === 'active').length }}</div>
                                </div>
                                <div data-testid="version-summary-card" class="flex items-center justify-between gap-2 rounded-lg border border-destructive/20 bg-destructive/10 px-2 py-2 sm:gap-3 sm:px-3">
                                    <div class="whitespace-nowrap text-[10px] font-bold uppercase tracking-wider text-muted-foreground">强制更新</div>
                                    <div class="text-sm font-black text-destructive">{{ props.versions.filter(v => v.force_update).length }}</div>
                                </div>
                            </div>
                        </div>

                        <StaleDataAlert
                            v-if="props.versionLoadError && props.versions.length > 0"
                            embedded
                            title="版本列表刷新失败"
                            :message="props.versionLoadError"
                            @retry="emit('retry-load')"
                        />

                        <ListErrorState
                            v-if="props.versionLoadError && props.versions.length === 0"
                            embedded
                            title="版本历史暂时不可用"
                            :message="props.versionLoadError"
                            @retry="emit('retry-load')"
                        />

                        <ListEmptyState v-else-if="props.versions.length === 0" :icon="Package" message="暂无版本记录" compact>
                            <p class="text-xs mt-1">在左侧填写信息后发布新版本</p>
                        </ListEmptyState>

                        <div v-else class="grid gap-3 xl:grid-cols-2">
                            <div
                                v-for="(version, index) in props.versions"
                                :key="version.id"
                                draggable="true"
                                v-on="props.versionLongPressHandlers"
                                @dragstart="(event: DragEvent) => emit('drag-start', event, index)"
                                @dragover="(event: DragEvent) => emit('drag-over', event, index)"
                                @dragleave="emit('drag-leave')"
                                @drop="(event: DragEvent) => emit('drop-version', event, index)"
                                @dragend="emit('drag-end')"
                                class="relative overflow-hidden p-2 rounded-lg border transition-all cursor-pointer"
                                :class="cn(
                                    version.status === 'active'
                                        ? (version.force_update
                                            ? 'border-destructive/50 bg-destructive/5'
                                            : 'border-primary/50 bg-primary/5')
                                        : 'border-border/40 bg-background/50 opacity-60',
                                    props.versionDragMode && 'cursor-grab active:cursor-grabbing',
                                    props.versionDragIndex === index && 'scale-105 shadow-lg shadow-primary/20 z-10 opacity-80',
                                    props.versionDragOverIndex === index && props.versionDragIndex !== index && 'border-primary border-2'
                                )">
                                <div class="relative z-10 flex items-center justify-between gap-2">
                                    <div class="flex items-center gap-2 min-w-0 flex-1 flex-wrap">
                                        <GripVertical v-if="props.versionDragMode" class="w-4 h-4 text-muted-foreground/50 flex-shrink-0" />
                                        <span class="text-sm font-black tracking-wide text-foreground/70">v{{ version.version }}</span>
                                        <Badge v-if="version.force_update" variant="destructive" class="text-[10px] px-1.5 py-0">强制更新</Badge>
                                        <span class="text-[10px] uppercase tracking-wider text-muted-foreground">{{ version.platform }}</span>
                                        <span v-if="version.file_size" class="text-[10px] text-muted-foreground">{{ formatFileSize(version.file_size) }}</span>
                                    </div>

                                    <TooltipButton v-if="props.versionDragMode" label="删除版本" variant="ghost" size="icon"
                                        class="h-7 w-7 text-destructive hover:text-destructive hover:bg-destructive/10 shrink-0"
                                        :disabled="props.versionDeletingId === version.id"
                                        @click.stop="emit('delete-version', version)"
                                        @mousedown.stop @mouseup.stop>
                                        <Trash2 class="w-3.5 h-3.5" />
                                    </TooltipButton>

                                    <div v-else class="flex items-center gap-0.5 shrink-0 pr-2">
                                        <TooltipButton variant="ghost" size="sm"
                                            class="h-6 w-6 p-0 rounded"
                                            :class="version.status === 'active' ? 'text-green-600 hover:text-green-600 hover:bg-green-500/10' : 'text-muted-foreground hover:text-foreground'"
                                            :label="version.status === 'active' ? '禁用版本' : '启用版本'"
                                            @click.stop="emit('toggle-version-status', version)">
                                            <Power class="w-3 h-3" />
                                        </TooltipButton>
                                        <TooltipButton variant="ghost" size="sm"
                                            class="h-6 w-6 p-0 rounded"
                                            :class="version.force_update ? 'text-destructive hover:text-destructive hover:bg-destructive/10' : 'text-muted-foreground hover:text-foreground'"
                                            :label="version.force_update ? '关闭强制更新' : '开启强制更新'"
                                            @click.stop="emit('toggle-version-force-update', version)">
                                            <AlertTriangle class="w-3 h-3" />
                                        </TooltipButton>
                                    </div>
                                </div>

                                <div class="mt-1.5 rounded border bg-muted/10 px-2 py-1.5">
                                    <div class="flex items-center justify-between gap-2">
                                        <span class="text-[10px] font-bold uppercase tracking-wider text-violet-700 flex items-center">
                                            <Key class="w-2.5 h-2.5 mr-1" /> 密钥
                                        </span>
                                        <span class="text-[10px] text-muted-foreground">{{ new Date(version.created_at).toLocaleDateString('zh-CN') }}</span>
                                    </div>
                                    <div data-testid="version-key-row" class="mt-1 flex flex-col gap-1.5 sm:flex-row sm:items-center sm:gap-1">
                                        <div data-testid="version-key-value" :class="cn(
                                            'min-w-0 flex-1 truncate text-[10px] bg-muted/10 px-1.5 py-0.5 rounded font-mono',
                                            props.showSecret ? 'select-all' : 'select-none cursor-not-allowed'
                                        )">
                                            <DecryptedText
                                                v-if="version.version_key"
                                                :text="version.version_key"
                                                :encrypted="!props.showSecret"
                                                :duration="1500"
                                            />
                                            <span v-else>-</span>
                                        </div>
                                        <div data-testid="version-key-actions" class="grid grid-cols-4 gap-1 sm:flex sm:items-center sm:gap-1.5 sm:shrink-0">
                                            <TooltipButton variant="ghost" size="sm" class="h-5 w-full p-0 sm:w-5" :label="props.showSecret ? '隐藏密钥' : '显示密钥'" @click.stop="emit('reveal-version-key')">
                                                <component :is="props.showSecret ? EyeOff : Eye" class="w-3 h-3" />
                                            </TooltipButton>
                                            <TooltipButton variant="ghost" size="sm" class="h-5 w-full p-0 sm:w-5" label="重置密钥" :disabled="props.versionKeyResettingId === version.id" @click.stop="emit('reset-version-key', version)">
                                                <RotateCw class="w-3 h-3" />
                                            </TooltipButton>
                                            <TooltipButton variant="ghost" size="sm" class="h-5 w-full p-0 sm:w-5" label="编辑密钥" @click.stop="emit('edit-version-key', version)">
                                                <Pencil class="w-3 h-3" />
                                            </TooltipButton>
                                            <TooltipButton v-if="version.version_key" variant="ghost" size="sm" class="h-5 w-full p-0 sm:w-5" label="复制密钥" @click.stop="emit('copy-version-key', version.version_key)">
                                                <Copy class="w-3 h-3" />
                                            </TooltipButton>
                                        </div>
                                    </div>
                                </div>

                                <p v-if="version.description" class="mt-1 text-[10px] text-muted-foreground leading-relaxed">{{ version.description }}</p>
                            </div>
                        </div>
                    </div>
                </section>

                <section ref="publishPanelRef" class="min-w-0 xl:order-1">
                    <div class="min-w-0 h-full flex flex-col gap-3">
                        <div class="p-3 rounded-lg border space-y-2.5 shrink-0">
                            <div class="flex items-start justify-between gap-3">
                                <span class="shrink-0 text-[10px] font-bold text-indigo-700 uppercase tracking-wider flex items-center">
                                    <Rocket class="w-3 h-3 mr-1.5" /> 发布方式
                                </span>
                                <p class="ml-auto text-right text-[10px] leading-tight text-muted-foreground">选择上传安装包或使用外部下载链接</p>
                            </div>
                            <div data-testid="version-publish-grid" class="grid gap-2 sm:grid-cols-2 sm:gap-3 md:grid-cols-3">
                                <div class="space-y-1">
                                    <Label for="new-version-number" class="block text-[10px] font-bold text-muted-foreground uppercase tracking-wider">版本号 *</Label>
                                    <Input id="new-version-number" :model-value="props.newVersion.version" placeholder="1.0.0" :class="['h-9 text-sm', props.dialogInputClass]" @update:model-value="emit('update:new-version-field', 'version', String($event))" />
                                </div>
                                <div class="space-y-1">
                                    <Label for="new-version-platform" class="block text-[10px] font-bold text-muted-foreground uppercase tracking-wider">平台</Label>
                                    <Select aria-label="平台" :model-value="props.newVersion.platform" @update:model-value="emit('update:new-version-field', 'platform', String($event))">
                                        <SelectTrigger id="new-version-platform" :class="['h-9 text-sm', props.dialogSelectTriggerClass]">
                                            <SelectValue placeholder="选择平台" />
                                        </SelectTrigger>
                                        <SelectContent>
                                            <SelectItem value="all">全平台</SelectItem>
                                            <SelectItem value="windows">Windows</SelectItem>
                                            <SelectItem value="macos">macOS</SelectItem>
                                            <SelectItem value="linux">Linux</SelectItem>
                                            <SelectItem value="android">Android</SelectItem>
                                            <SelectItem value="ios">iOS</SelectItem>
                                        </SelectContent>
                                    </Select>
                                </div>
                                <div class="space-y-1">
                                    <span class="block text-[10px] font-bold text-muted-foreground uppercase tracking-wider">发布类型</span>
                                    <div class="grid h-9 grid-cols-2 gap-1 rounded-md border border-primary/20 bg-primary/10 p-1">
                                        <div
                                            @click="emit('update:publish-type', 'upload')"
                                            :class="cn('flex items-center justify-center rounded-sm px-1 text-xs font-bold cursor-pointer transition-all',
                                                props.publishType === 'upload' ? 'bg-primary text-primary-foreground shadow-sm' : 'text-primary hover:bg-primary/15')">
                                            <Upload class="w-3 h-3 mr-1" /> 上传
                                        </div>
                                        <div
                                            @click="emit('update:publish-type', 'link')"
                                            :class="cn('flex items-center justify-center rounded-sm px-1 text-xs font-bold cursor-pointer transition-all',
                                                props.publishType === 'link' ? 'bg-primary text-primary-foreground shadow-sm' : 'text-primary hover:bg-primary/15')">
                                            <Link class="w-3 h-3 mr-1" /> 直链
                                        </div>
                                    </div>
                                </div>
                            </div>
                            <div class="space-y-1">
                                <Label for="new-version-description" class="block text-[10px] font-bold text-muted-foreground uppercase tracking-wider">更新说明</Label>
                                <textarea
                                    id="new-version-description"
                                    :value="props.newVersion.description"
                                    rows="3"
                                    :class="[props.dialogTextareaClass, 'block w-full min-h-[84px] resize-y rounded-md text-sm']"
                                    placeholder="修复了若干问题..."
                                    @input="emit('update:new-version-field', 'description', ($event.target as HTMLTextAreaElement).value)"
                                />
                            </div>
                        </div>

                        <div v-if="props.publishType === 'link'" class="p-2.5 rounded-lg border">
                            <div class="flex items-center justify-between gap-2 mb-1.5">
                                <span class="text-[10px] font-bold text-cyan-700 uppercase tracking-wider flex items-center">
                                    <Link class="w-3 h-3 mr-1.5" /> 直链配置
                                </span>
                                <span class="text-[10px] text-muted-foreground text-right">外部 CDN 或对象存储</span>
                            </div>
                            <div class="grid gap-2 sm:grid-cols-[minmax(0,2fr)_minmax(110px,1fr)]">
                                <div class="space-y-1">
                                    <Label for="new-version-download-url" class="text-[10px] font-bold text-muted-foreground uppercase tracking-wider">下载链接 *</Label>
                                    <Input id="new-version-download-url" :model-value="props.newVersion.download_url" placeholder="https://example.com/app-v1.0.exe" :class="['h-9 text-sm', props.dialogInputClass]" @update:model-value="emit('update:new-version-field', 'download_url', String($event))" />
                                </div>
                                <div class="space-y-1">
                                    <Label for="new-version-file-size" class="text-[10px] font-bold text-muted-foreground uppercase tracking-wider">文件大小 (字节)</Label>
                                    <Input id="new-version-file-size" :model-value="props.newVersion.file_size" type="number" placeholder="10485760" :class="['h-9 text-sm', props.dialogInputClass]" @update:model-value="emit('update:new-version-field', 'file_size', Number($event) || 0)" />
                                </div>
                            </div>
                        </div>

                        <div v-if="props.publishType === 'upload'" class="p-2.5 rounded-lg border">
                            <div class="flex items-center justify-between gap-2 mb-1.5">
                                <span class="text-[10px] font-bold text-emerald-700 uppercase tracking-wider flex items-center">
                                    <Upload class="w-3 h-3 mr-1.5" /> 安装包上传
                                </span>
                                <span class="text-[10px] text-muted-foreground text-right">拖拽或点击选择文件</span>
                            </div>
                            <div class="space-y-1">
                                <Label for="new-version-file" class="text-[10px] font-bold text-muted-foreground uppercase tracking-wider">安装包文件 *</Label>
                                <div
                                    class="h-9 rounded-md border-2 border-dashed px-2 text-center cursor-pointer hover:border-primary/50 transition-colors flex items-center justify-center gap-2"
                                    :class="props.versionDragging ? 'border-primary bg-primary/10' : 'border-muted-foreground/30 bg-muted/10'"
                                    @dragover.prevent="emit('update:version-dragging', true)"
                                    @dragleave.prevent="emit('update:version-dragging', false)"
                                    @drop.prevent="handleVersionDrop"
                                    @click="triggerVersionFileInput">
                                    <input id="new-version-file" type="file" ref="versionFileInput" class="hidden" aria-label="上传安装包" @change="handleVersionFileSelect" accept=".exe,.msi,.dmg,.pkg,.apk,.ipa,.zip,.rar" />
                                    <Upload v-if="!props.versionUploading && !props.selectedVersionFile" class="w-4 h-4 text-muted-foreground" />
                                    <Loader2 v-else-if="props.versionUploading" class="w-4 h-4 animate-spin text-primary" />
                                    <Check v-else class="w-4 h-4 text-green-500" />
                                    <span class="min-w-0 truncate text-xs font-medium" v-if="props.versionUploading">正在上传 {{ props.versionUploadProgress }}%</span>
                                    <span class="min-w-0 truncate text-xs font-medium" v-else-if="props.selectedVersionFile">{{ props.selectedVersionFile.name }}</span>
                                    <span class="min-w-0 truncate text-xs font-medium" v-else>拖拽文件到此处，或点击选择</span>
                                </div>
                            </div>
                        </div>

                        <Button
                            v-if="props.publishType === 'upload'"
                            @click="emit('upload-selected-file')"
                            :disabled="!props.selectedVersionFile || props.versionUploading"
                            size="sm"
                            class="h-9 w-full text-xs px-6 font-bold shadow-md bg-primary hover:bg-primary/90 hover:shadow-lg hover:shadow-primary/20 text-primary-foreground transition-all duration-200">
                            <Loader2 v-if="props.versionUploading" class="mr-2 h-4 w-4 animate-spin" />
                            发布版本
                        </Button>
                        <Button
                            v-else
                            @click="emit('create-version')"
                            :disabled="props.versionUploading"
                            size="sm"
                            class="h-9 w-full text-xs px-6 font-bold shadow-md bg-primary hover:bg-primary/90 hover:shadow-lg hover:shadow-primary/20 text-primary-foreground transition-all duration-200">
                            <Loader2 v-if="props.versionUploading" class="mr-2 h-4 w-4 animate-spin" />
                            发布版本
                        </Button>
                    </div>
                </section>
            </div>
        </CardContent>
    </Card>
</template>
