/******************************************************************************
 *  File: frontend/src/views/apps/components/ShopAnnouncementPanel.vue
 *  Description: Vue component ShopAnnouncementPanel for ShopAnnouncementPanel, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import api from '@/lib/axios';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { DropdownMenu, DropdownMenuContent, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { useToast } from '@/composables/useToast';
import { getErrorMessage } from '@/utils/errors';
import { hasRenderableShopAnnouncementHTML } from '@/utils/shopAnnouncementHtml';
import ShopAnnouncementRichTextEditor from './ShopAnnouncementRichTextEditor.vue';
import {
    ExternalLink,
    Headphones,
    Image as ImageIcon,
    Loader2,
    Megaphone,
    Power,
    Upload,
    UsersRound,
} from 'lucide-vue-next';

type ContactMode = 'upload' | 'direct' | 'link';

interface Props {
    appId: string;
}

const props = defineProps<Props>();
const toast = useToast();

const loading = ref(true);
const loadError = ref('');
const uploading = ref(false);
const uploadInput = ref<HTMLInputElement | null>(null);
const groupUploading = ref(false);
const groupUploadInput = ref<HTMLInputElement | null>(null);

const form = ref({
    enabled: false,
    title: '',
    content: '',
    contact_enabled: false,
    contact_mode: 'link' as ContactMode,
    contact_label: '联系客服',
    contact_value: '',
    group_enabled: false,
    group_mode: 'link' as ContactMode,
    group_value: '',
});

const contactModeOptions = [
    { value: 'upload', label: '上传图片' },
    { value: 'direct', label: '图片直链' },
    { value: 'link', label: '跳转链接' },
] as const;

type SavePayload = Pick<typeof form.value,
    'enabled' | 'title' | 'content' | 'contact_enabled' | 'contact_mode' | 'contact_label' | 'contact_value'>;

let autosaveReady = false;
let autosaveTimer: ReturnType<typeof setTimeout> | undefined;
let autosaveInFlight = false;
let autosaveQueued = false;

const clearAutosaveTimer = () => {
    if (autosaveTimer !== undefined) {
        clearTimeout(autosaveTimer);
        autosaveTimer = undefined;
    }
};

const buildSavePayload = (): SavePayload => ({
    enabled: form.value.enabled,
    title: form.value.title,
    content: form.value.content,
    contact_enabled: form.value.contact_enabled,
    contact_mode: form.value.contact_mode,
    contact_label: form.value.contact_label,
    contact_value: form.value.contact_value,
});

const isHTTPURL = (value: string): boolean => {
    try {
        const url = new URL(value.trim());
        return Boolean(url.hostname) && !url.username && !url.password && (url.protocol === 'http:' || url.protocol === 'https:');
    } catch {
        return false;
    }
};

const isReadyToAutosave = (): boolean => {
    if (!form.value.enabled) return true;

    const contactValue = form.value.contact_value.trim();
    if (form.value.contact_enabled && contactValue) {
        const validContact = form.value.contact_mode === 'upload'
            ? contactValue.startsWith('/api/shop/announcement/asset/')
            : isHTTPURL(contactValue);
        if (!validContact) return false;
    }

    return hasRenderableShopAnnouncementHTML(form.value.content)
        || (form.value.contact_enabled && contactValue !== '');
};

const saveAutomatically = async () => {
    if (!autosaveReady || !isReadyToAutosave()) return;
    if (autosaveInFlight) {
        autosaveQueued = true;
        return;
    }

    autosaveInFlight = true;
    try {
        await api.put(`/apps/${props.appId}/shop-announcement`, buildSavePayload());
    } catch (err: unknown) {
        console.error('自动保存商城公告失败:', err);
        toast.error(getErrorMessage(err, '自动保存失败，请稍后重试'));
    } finally {
        autosaveInFlight = false;
        if (autosaveQueued) {
            autosaveQueued = false;
            scheduleAutosave();
        }
    }
};

const scheduleAutosave = () => {
    if (!autosaveReady) return;
    clearAutosaveTimer();
    autosaveTimer = setTimeout(() => {
        autosaveTimer = undefined;
        void saveAutomatically();
    }, 700);
};

const load = async () => {
    autosaveReady = false;
    clearAutosaveTimer();
    loading.value = true;
    loadError.value = '';
    try {
        const res = await api.get(`/apps/${props.appId}/shop-announcement`);
        const data = res.data ?? {};
        form.value = {
            enabled: Boolean(data.enabled),
            title: data.title ?? '',
            content: data.content ?? '',
            contact_enabled: Boolean(data.contact_enabled),
            contact_mode: (data.contact_mode ?? 'link') as ContactMode,
            contact_label: data.contact_label ?? '联系客服',
            contact_value: data.contact_value ?? '',
            group_enabled: Boolean(data.group_enabled),
            group_mode: (data.group_mode ?? 'link') as ContactMode,
            group_value: data.group_value ?? '',
        };
        autosaveReady = true;
    } catch (err: unknown) {
        console.error('加载商城公告失败:', err);
        loadError.value = getErrorMessage(err, '加载商城公告失败，请稍后重试');
    } finally {
        loading.value = false;
    }
};

const triggerUpload = () => uploadInput.value?.click();
const triggerGroupUpload = () => groupUploadInput.value?.click();

const handleUpload = async (file: File) => {
    if (file.size > 5 * 1024 * 1024) {
        toast.warning('图片大小超过限制（最大5MB）');
        return;
    }
    uploading.value = true;
    try {
        const formData = new FormData();
        formData.append('file', file);
        const res = await api.post(`/apps/${props.appId}/shop-announcement/qr`, formData, {
            headers: { 'Content-Type': 'multipart/form-data' },
        });
        form.value.contact_mode = 'upload';
        form.value.contact_value = res.data?.url ?? '';
        toast.success('图片已上传');
    } catch (err: unknown) {
        console.error('上传客服图片失败:', err);
        toast.error(getErrorMessage(err, '上传失败，请稍后重试'));
    } finally {
        uploading.value = false;
    }
};

const handleGroupUpload = async (file: File) => {
    if (file.size > 5 * 1024 * 1024) {
        toast.warning('图片大小超过限制（最大5MB）');
        return;
    }
    groupUploading.value = true;
    try {
        const formData = new FormData();
        formData.append('file', file);
        const res = await api.post(`/apps/${props.appId}/shop-announcement/qr`, formData, {
            headers: { 'Content-Type': 'multipart/form-data' },
        });
        form.value.group_mode = 'upload';
        form.value.group_value = res.data?.url ?? '';
        toast.success('图片已上传');
    } catch (err: unknown) {
        console.error('上传加群图片失败:', err);
        toast.error(getErrorMessage(err, '上传失败，请稍后重试'));
    } finally {
        groupUploading.value = false;
    }
};

watch(
    () => [
        form.value.enabled,
        form.value.content,
        form.value.contact_enabled,
        form.value.contact_mode,
        form.value.contact_value,
    ],
    scheduleAutosave,
    { flush: 'sync' },
);

onMounted(() => { void load(); });
onBeforeUnmount(clearAutosaveTimer);
</script>

<template>
    <div data-testid="shop-announcement-panel" class="space-y-3 md:space-y-4">
        <ListLoadingState v-if="loading" message="加载商城公告配置中..." />
        <ListErrorState v-else-if="loadError" embedded title="商城公告配置暂时不可用" :message="loadError" @retry="load()" />
        <template v-else>
            <div data-testid="shop-announcement-form" class="space-y-3 md:space-y-4">
                <Card data-testid="shop-announcement-content-card" class="app-content-panel shadow-none border-muted/50">
                    <CardHeader class="pb-2">
                        <CardTitle class="flex items-center text-base font-bold"><Megaphone class="mr-2 h-4 w-4 text-primary" /> 公告内容</CardTitle>
                    </CardHeader>
                    <CardContent class="space-y-4">
                        <div data-testid="shop-announcement-content-row" class="flex flex-col gap-1.5">
                            <div class="flex items-center justify-between gap-2">
                                <span class="text-xs font-bold uppercase opacity-70">公告正文（支持基础格式）</span>
                                <span class="text-[10px] text-muted-foreground">粗体 · 列表 · 安全链接</span>
                            </div>
                            <ShopAnnouncementRichTextEditor v-model="form.content">
                                <template #toolbar-end>
                                    <DropdownMenu>
                                        <TooltipDropdownMenuTriggerButton
                                            label="配置加群"
                                            variant="ghost"
                                            size="icon"
                                            data-testid="shop-announcement-group-button"
                                            class="h-8 w-8 shrink-0"
                                            :class="form.group_enabled ? 'text-primary hover:bg-primary/10 hover:text-primary' : 'text-muted-foreground'"
                                        >
                                            <UsersRound class="h-4 w-4" />
                                        </TooltipDropdownMenuTriggerButton>
                                        <DropdownMenuContent align="end" class="w-[320px] space-y-3 p-3" @close-auto-focus.prevent>
                                            <div class="flex items-center gap-2">
                                                <TooltipButton
                                                    :label="form.group_enabled ? '停用加群' : '启用加群'"
                                                    :aria-pressed="form.group_enabled"
                                                    variant="ghost"
                                                    size="icon"
                                                    data-testid="shop-announcement-group-toggle-button"
                                                    class="h-9 w-9 shrink-0"
                                                    :class="form.group_enabled ? 'text-primary hover:bg-primary/10 hover:text-primary' : 'text-muted-foreground'"
                                                    @click="form.group_enabled = !form.group_enabled"
                                                >
                                                    <Power class="h-4 w-4" />
                                                </TooltipButton>
                                                <Label for="shop-announcement-group-mode" class="sr-only">加群方式</Label>
                                                <Select :model-value="form.group_mode" aria-label="加群方式" :disabled="!form.group_enabled" @update:model-value="value => form.group_mode = value as ContactMode">
                                                    <SelectTrigger id="shop-announcement-group-mode" data-testid="shop-announcement-group-mode-select" class="h-9 min-w-0 flex-1 text-sm" :disabled="!form.group_enabled">
                                                        <SelectValue placeholder="选择加群方式" />
                                                    </SelectTrigger>
                                                    <SelectContent>
                                                        <SelectItem v-for="option in contactModeOptions" :key="option.value" :value="option.value" :data-testid="`shop-announcement-group-mode-${option.value}`">
                                                            {{ option.label }}
                                                        </SelectItem>
                                                    </SelectContent>
                                                </Select>
                                            </div>
                                            <div v-if="form.group_mode === 'upload'" data-testid="shop-announcement-group-upload-row" class="space-y-1.5" :class="{ 'opacity-50': !form.group_enabled }">
                                                <div class="flex items-center justify-between gap-2">
                                                    <Label for="shop-announcement-group-upload-input" class="text-xs font-bold uppercase opacity-70">上传图片</Label>
                                                    <span class="text-[10px] text-muted-foreground">png / jpg / webp，最大 5MB</span>
                                                </div>
                                                <input id="shop-announcement-group-upload-input" ref="groupUploadInput" type="file" class="hidden" accept="image/png,image/jpeg,image/webp" data-testid="shop-announcement-group-upload-input" @change="event => { const target = event.target as HTMLInputElement; const file = target.files?.[0]; if (file) void handleGroupUpload(file); target.value = ''; }" />
                                                <Button type="button" variant="outline" class="h-9 w-full justify-start text-sm" :disabled="groupUploading || !form.group_enabled" data-testid="shop-announcement-group-upload-button" @click="triggerGroupUpload"><Loader2 v-if="groupUploading" class="mr-2 h-4 w-4 animate-spin" /><Upload v-else class="mr-2 h-4 w-4" />{{ form.group_value ? '重新上传图片' : '上传图片' }}</Button>
                                                <Badge v-if="form.group_value" variant="outline" class="h-5 max-w-full text-[10px]"><ImageIcon class="mr-1 h-3 w-3" />已上传</Badge>
                                            </div>
                                            <div v-else data-testid="shop-announcement-group-url-row" class="space-y-1.5" :class="{ 'opacity-50': !form.group_enabled }">
                                                <div class="flex items-center justify-between gap-2">
                                                    <Label for="shop-announcement-group-value" class="text-xs font-bold uppercase opacity-70">{{ form.group_mode === 'direct' ? '图片直链' : '跳转链接' }}</Label>
                                                    <span v-if="form.group_mode === 'direct'" class="flex items-center gap-1 text-[10px] text-muted-foreground"><ExternalLink class="h-3 w-3" /> 需 http(s) 图片直链</span>
                                                    <span v-else class="flex items-center gap-1 text-[10px] text-muted-foreground"><ExternalLink class="h-3 w-3" /> 新窗口打开</span>
                                                </div>
                                                <Input id="shop-announcement-group-value" v-model="form.group_value" data-testid="shop-announcement-group-value-input" class="h-9 w-full text-sm" maxlength="500" :disabled="!form.group_enabled" :placeholder="form.group_mode === 'direct' ? 'https://example.com/group-qr.png' : 'https://example.com/group'" />
                                            </div>
                                        </DropdownMenuContent>
                                    </DropdownMenu>
                                    <DropdownMenu>
                                        <TooltipDropdownMenuTriggerButton
                                            label="配置客服"
                                            variant="ghost"
                                            size="icon"
                                            data-testid="shop-announcement-contact-button"
                                            class="h-8 w-8 shrink-0"
                                            :class="form.contact_enabled ? 'text-primary hover:bg-primary/10 hover:text-primary' : 'text-muted-foreground'"
                                        >
                                            <Headphones class="h-4 w-4" />
                                        </TooltipDropdownMenuTriggerButton>
                                        <DropdownMenuContent align="end" class="w-[320px] space-y-3 p-3" @close-auto-focus.prevent>
                                            <div class="flex items-center gap-2">
                                                <TooltipButton
                                                    :label="form.contact_enabled ? '停用客服' : '启用客服'"
                                                    :aria-pressed="form.contact_enabled"
                                                    variant="ghost"
                                                    size="icon"
                                                    data-testid="shop-announcement-contact-toggle-button"
                                                    class="h-9 w-9 shrink-0"
                                                    :class="form.contact_enabled ? 'text-primary hover:bg-primary/10 hover:text-primary' : 'text-muted-foreground'"
                                                    @click="form.contact_enabled = !form.contact_enabled"
                                                >
                                                    <Power class="h-4 w-4" />
                                                </TooltipButton>
                                                <Label for="shop-announcement-contact-mode" class="sr-only">客服方式</Label>
                                                <Select :model-value="form.contact_mode" aria-label="客服方式" :disabled="!form.contact_enabled" @update:model-value="value => form.contact_mode = value as ContactMode">
                                                    <SelectTrigger id="shop-announcement-contact-mode" data-testid="shop-announcement-contact-mode-select" class="h-9 min-w-0 flex-1 text-sm" :disabled="!form.contact_enabled">
                                                        <SelectValue placeholder="选择客服方式" />
                                                    </SelectTrigger>
                                                    <SelectContent>
                                                        <SelectItem v-for="option in contactModeOptions" :key="option.value" :value="option.value" :data-testid="`shop-announcement-contact-mode-${option.value}`">
                                                            {{ option.label }}
                                                        </SelectItem>
                                                    </SelectContent>
                                                </Select>
                                            </div>
                                            <div v-if="form.contact_mode === 'upload'" data-testid="shop-announcement-upload-row" class="space-y-1.5" :class="{ 'opacity-50': !form.contact_enabled }">
                                                <div class="flex items-center justify-between gap-2">
                                                    <Label for="shop-announcement-upload-input" class="text-xs font-bold uppercase opacity-70">上传图片</Label>
                                                    <span class="text-[10px] text-muted-foreground">png / jpg / webp，最大 5MB</span>
                                                </div>
                                                <input id="shop-announcement-upload-input" ref="uploadInput" type="file" class="hidden" accept="image/png,image/jpeg,image/webp" data-testid="shop-announcement-upload-input" @change="event => { const target = event.target as HTMLInputElement; const file = target.files?.[0]; if (file) void handleUpload(file); target.value = ''; }" />
                                                <Button type="button" variant="outline" class="h-9 w-full justify-start text-sm" :disabled="uploading || !form.contact_enabled" data-testid="shop-announcement-upload-button" @click="triggerUpload"><Loader2 v-if="uploading" class="mr-2 h-4 w-4 animate-spin" /><Upload v-else class="mr-2 h-4 w-4" />{{ form.contact_value ? '重新上传图片' : '上传图片' }}</Button>
                                                <Badge v-if="form.contact_value" variant="outline" class="h-5 max-w-full text-[10px]"><ImageIcon class="mr-1 h-3 w-3" />已上传</Badge>
                                            </div>
                                            <div v-else data-testid="shop-announcement-url-row" class="space-y-1.5" :class="{ 'opacity-50': !form.contact_enabled }">
                                                <div class="flex items-center justify-between gap-2">
                                                    <Label for="shop-announcement-contact-value" class="text-xs font-bold uppercase opacity-70">{{ form.contact_mode === 'direct' ? '图片直链' : '跳转链接' }}</Label>
                                                    <span v-if="form.contact_mode === 'direct'" class="flex items-center gap-1 text-[10px] text-muted-foreground"><ExternalLink class="h-3 w-3" /> 需 http(s) 图片直链</span>
                                                    <span v-else class="flex items-center gap-1 text-[10px] text-muted-foreground"><ExternalLink class="h-3 w-3" /> 新窗口打开</span>
                                                </div>
                                                <Input id="shop-announcement-contact-value" v-model="form.contact_value" data-testid="shop-announcement-contact-value-input" class="h-9 w-full text-sm" maxlength="500" :disabled="!form.contact_enabled" :placeholder="form.contact_mode === 'direct' ? 'https://example.com/qr.png' : 'https://example.com/support'" />
                                            </div>
                                        </DropdownMenuContent>
                                    </DropdownMenu>
                                    <TooltipButton
                                        :label="form.enabled ? '停用商城公告' : '启用商城公告'"
                                        :aria-pressed="form.enabled"
                                        variant="ghost"
                                        size="icon"
                                        data-testid="shop-announcement-enabled-button"
                                        class="h-8 w-8 shrink-0"
                                        :class="form.enabled ? 'text-primary hover:bg-primary/10 hover:text-primary' : 'text-muted-foreground'"
                                        @click="form.enabled = !form.enabled"
                                    >
                                        <Power class="h-4 w-4" />
                                    </TooltipButton>
                                </template>
                            </ShopAnnouncementRichTextEditor>
                        </div>
                    </CardContent>
                </Card>
            </div>
        </template>
    </div>
</template>
