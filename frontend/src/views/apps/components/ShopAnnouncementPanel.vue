<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import api from '@/lib/axios';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import FilterTabs from '@/components/FilterTabs.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { useToast } from '@/composables/useToast';
import { getErrorMessage } from '@/utils/errors';
import { hasRenderableShopAnnouncementHTML, renderShopAnnouncementHTML } from '@/utils/shopAnnouncementHtml';
import ShopAnnouncementRichTextEditor from './ShopAnnouncementRichTextEditor.vue';
import {
    AlertCircle,
    ExternalLink,
    Image as ImageIcon,
    Loader2,
    Megaphone,
    RefreshCw,
    Save,
    Store,
    Upload,
} from 'lucide-vue-next';

type ContactMode = 'upload' | 'direct' | 'link';

interface Props {
    appId: string;
}

const props = defineProps<Props>();
const toast = useToast();

const loading = ref(true);
const loadError = ref('');
const saving = ref(false);
const uploading = ref(false);
const uploadInput = ref<HTMLInputElement | null>(null);

const form = ref({
    enabled: false,
    title: '',
    content: '',
    contact_enabled: false,
    contact_mode: 'link' as ContactMode,
    contact_label: '',
    contact_value: '',
});

const contactModeOptions = [
    { value: 'upload', label: '上传图片' },
    { value: 'direct', label: '图片直链' },
    { value: 'link', label: '跳转链接' },
] as const;

const isImageMode = computed(() => form.value.contact_enabled && form.value.contact_mode !== 'link');
const previewSrc = computed(() => {
    if (!form.value.contact_enabled || form.value.contact_mode === 'link') return '';
    return form.value.contact_value.trim();
});
const contactHref = computed(() => {
    if (!form.value.contact_enabled || form.value.contact_mode !== 'link') return '';
    const value = form.value.contact_value.trim();
    try {
        const url = new URL(value);
        return url.hostname && !url.username && !url.password && (url.protocol === 'http:' || url.protocol === 'https:') ? value : '';
    } catch {
        return '';
    }
});
const contactLabel = computed(() => form.value.contact_label.trim() || '联系客服');
const hasContent = computed(() => hasRenderableShopAnnouncementHTML(form.value.content));
const hasContact = computed(() => form.value.contact_enabled && form.value.contact_value.trim() !== '');
const previewVisible = computed(() => hasContent.value || hasContact.value || form.value.title.trim() !== '');
const previewContent = computed(() => renderShopAnnouncementHTML(form.value.content));

const canSave = computed(() => {
    if (!form.value.enabled) return true;
    return hasContent.value || hasContact.value;
});

const load = async () => {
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
            contact_label: data.contact_label ?? '',
            contact_value: data.contact_value ?? '',
        };
    } catch (err: unknown) {
        console.error('加载商城公告失败:', err);
        loadError.value = getErrorMessage(err, '加载商城公告失败，请稍后重试');
    } finally {
        loading.value = false;
    }
};

const save = async () => {
    if (!canSave.value) {
        toast.warning('启用时至少填写公告正文或有效联系方式');
        return;
    }
    saving.value = true;
    try {
        const res = await api.put(`/apps/${props.appId}/shop-announcement`, {
            enabled: form.value.enabled,
            title: form.value.title,
            content: form.value.content,
            contact_enabled: form.value.contact_enabled,
            contact_mode: form.value.contact_mode,
            contact_label: form.value.contact_label,
            contact_value: form.value.contact_value,
        });
        const data = res.data ?? {};
        form.value = {
            ...form.value,
            title: data.title ?? form.value.title,
            content: data.content ?? form.value.content,
            contact_label: data.contact_label ?? form.value.contact_label,
            contact_mode: (data.contact_mode ?? form.value.contact_mode) as ContactMode,
        };
        if (form.value.enabled) toast.enabled('商城公告已启用');
        else toast.disabled('商城公告已停用');
    } catch (err: unknown) {
        console.error('保存商城公告失败:', err);
        toast.error(getErrorMessage(err, '保存失败，请稍后重试'));
    } finally {
        saving.value = false;
    }
};

const triggerUpload = () => uploadInput.value?.click();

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

onMounted(() => { void load(); });
</script>

<template>
    <div data-testid="shop-announcement-panel" class="space-y-3 md:space-y-4">
        <Card class="app-content-panel shadow-none border-muted/50">
            <CardHeader class="pb-2">
                <div data-testid="shop-announcement-panel-header" class="flex items-center justify-between gap-2">
                    <CardTitle data-testid="shop-announcement-panel-title" class="min-w-0 truncate text-base font-bold flex items-center">
                        <Store class="w-4 h-4 mr-2 text-primary" /> 商城公告
                    </CardTitle>
                    <div class="flex shrink-0 items-center gap-2">
                        <Badge v-if="form.enabled" data-testid="shop-announcement-status" class="h-5 bg-green-500/10 text-green-600 text-[10px] border-transparent">已启用</Badge>
                        <Badge v-else data-testid="shop-announcement-status" variant="secondary" class="h-5 text-[10px]">已停用</Badge>
                        <Button variant="outline" size="sm" class="h-8 text-xs" :disabled="loading" @click="load()">
                            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': loading }" /> 刷新
                        </Button>
                    </div>
                </div>
            </CardHeader>
            <CardContent>
                <div class="flex items-start gap-2 rounded-lg border border-border/40 bg-background/45 px-3 py-2 text-xs text-muted-foreground">
                    <Megaphone class="mt-0.5 h-3.5 w-3.5 shrink-0 text-primary/70" />
                    <span>下面的预览会跟随当前编辑内容实时更新；保存后才会对商城游客生效。</span>
                </div>
            </CardContent>
        </Card>

        <ListLoadingState v-if="loading" message="加载商城公告配置中..." />
        <ListErrorState v-else-if="loadError" embedded title="商城公告配置暂时不可用" :message="loadError" @retry="load()" />
        <template v-else>
            <!-- 游客端公告预览：全宽 -->
            <Card data-testid="shop-announcement-live-preview" class="app-content-panel overflow-hidden shadow-none border-muted/50">
                <CardHeader class="border-b border-border/50 py-2.5">
                    <CardTitle class="flex items-center justify-between gap-2 text-xs font-bold uppercase tracking-wider text-muted-foreground">
                        <span class="flex items-center gap-2"><Store class="h-3.5 w-3.5 text-primary" /> 商城端预览</span>
                        <Badge variant="outline" class="h-5 text-[10px]">{{ form.enabled ? '游客可见' : '仅后台预览' }}</Badge>
                    </CardTitle>
                </CardHeader>
                <CardContent class="p-3 md:p-4">
                    <div data-testid="shop-announcement-preview-surface" class="overflow-hidden rounded-lg border border-border bg-background/40">
                        <div class="flex h-10 items-center border-b border-border px-3">
                            <div class="flex items-center text-sm font-bold tracking-tight text-foreground">
                                <Megaphone class="mr-2 h-4 w-4 shrink-0 text-primary" /> 公告
                            </div>
                        </div>
                        <div v-if="previewVisible" data-testid="shop-announcement-preview-content" class="min-h-[104px] max-h-[260px] overflow-y-auto p-3">
                            <div v-if="!form.enabled" class="mb-2 flex items-center gap-1.5 text-[10px] text-amber-600">
                                <AlertCircle class="h-3 w-3" /> 当前为停用草稿，仅后台预览
                            </div>
                            <h3 v-if="form.title.trim()" data-testid="shop-announcement-preview-title" class="mb-1.5 truncate text-sm font-bold text-foreground">{{ form.title }}</h3>
                            <div v-if="previewContent" data-testid="shop-announcement-preview-body" class="shop-announcement-rich-content break-words text-xs leading-relaxed text-muted-foreground" v-html="previewContent" />
                            <div v-if="previewSrc || contactHref" class="mt-2 flex flex-wrap items-center gap-2" :class="{ 'justify-center': !previewContent && !form.title.trim() }">
                                <img v-if="previewSrc" :src="previewSrc" :alt="contactLabel" class="h-24 w-24 rounded-md border border-border/60 bg-muted/10 object-contain p-1" loading="lazy" referrerpolicy="no-referrer" />
                                <Button v-else-if="contactHref" type="button" variant="outline" size="sm" class="h-8 text-xs" @click.prevent>
                                    <ExternalLink class="mr-1.5 h-3.5 w-3.5" /> {{ contactLabel }}
                                </Button>
                            </div>
                        </div>
                        <div v-else class="flex min-h-[104px] items-center justify-center">
                            <div class="text-center text-xs text-muted-foreground"><Megaphone class="mx-auto mb-2 h-8 w-8 text-muted-foreground/30" />暂无公告内容</div>
                        </div>
                    </div>
                </CardContent>
            </Card>

            <form data-testid="shop-announcement-form" class="grid gap-3 lg:grid-cols-2 lg:gap-4" @submit.prevent="save">
                <!-- 左侧：公告主体 -->
                <Card data-testid="shop-announcement-content-card" class="app-content-panel shadow-none border-muted/50">
                    <CardHeader class="pb-2">
                        <CardTitle class="flex items-center text-base font-bold"><Megaphone class="mr-2 h-4 w-4 text-primary" /> 公告内容</CardTitle>
                    </CardHeader>
                    <CardContent class="space-y-4">
                        <div data-testid="shop-announcement-enabled-row" class="flex items-center justify-between gap-3 rounded-lg border border-border/50 bg-background/60 px-3 py-2.5">
                            <div class="flex min-w-0 items-center gap-2"><Switch v-model="form.enabled" data-testid="shop-announcement-enabled-switch" /><Label class="cursor-pointer text-sm">在商城展示公告</Label></div>
                            <span class="shrink-0 text-[10px] text-muted-foreground">{{ form.enabled ? '游客可见' : '商城显示「暂无公告」' }}</span>
                        </div>
                        <div class="flex flex-col gap-1.5">
                            <Label for="shop-announcement-title" class="text-xs font-bold uppercase opacity-70">公告标题（可选）</Label>
                            <Input id="shop-announcement-title" v-model="form.title" data-testid="shop-announcement-title-input" class="h-9 text-sm" maxlength="200" placeholder="例如：今晚例行维护通知" />
                        </div>
                        <div data-testid="shop-announcement-content-row" class="flex flex-col gap-1.5">
                            <div class="flex items-center justify-between gap-2"><Label class="text-xs font-bold uppercase opacity-70">公告正文（支持基础格式）</Label><span class="text-[10px] text-muted-foreground">粗体 · 列表 · 安全链接</span></div>
                            <ShopAnnouncementRichTextEditor v-model="form.content" />
                        </div>
                    </CardContent>
                </Card>

                <!-- 右侧：客服入口 -->
                <Card data-testid="shop-announcement-contact-card" class="app-content-panel shadow-none border-muted/50">
                    <CardHeader class="pb-2"><CardTitle class="flex items-center text-base font-bold"><Store class="mr-2 h-4 w-4 text-primary" /> 联系客服</CardTitle></CardHeader>
                    <CardContent class="space-y-4">
                        <div data-testid="shop-announcement-contact-block" class="rounded-lg border border-border/50">
                            <div class="flex items-center justify-between gap-3 px-3 py-2.5">
                                <div class="flex min-w-0 items-center gap-2"><Switch v-model="form.contact_enabled" data-testid="shop-announcement-contact-switch" /><Label class="cursor-pointer text-sm">展示「联系客服」</Label></div>
                                <span class="text-[10px] text-muted-foreground">游客端公告下方显示</span>
                            </div>
                            <div v-if="form.contact_enabled" class="space-y-3 border-t border-border/50 px-3 py-3">
                                <div data-testid="shop-announcement-contact-mode-row" class="flex flex-col gap-1.5 sm:flex-row sm:items-center sm:gap-3">
                                    <Label class="text-xs font-bold uppercase opacity-70 sm:w-20 sm:shrink-0">方式</Label>
                                    <FilterTabs v-model="form.contact_mode" :options="contactModeOptions" ariaLabel="联系方式类型" test-id="shop-announcement-contact-mode-tabs" option-test-id-prefix="shop-announcement-contact-mode" list-class="h-8" trigger-class="h-6 px-2 text-xs" class="min-w-0" />
                                </div>
                                <div class="flex flex-col gap-1.5 sm:flex-row sm:items-center sm:gap-3">
                                    <Label for="shop-announcement-contact-label" class="text-xs font-bold uppercase opacity-70 sm:w-20 sm:shrink-0">按钮文案</Label>
                                    <Input id="shop-announcement-contact-label" v-model="form.contact_label" data-testid="shop-announcement-contact-label-input" class="h-9 text-sm sm:max-w-[240px]" maxlength="50" placeholder="联系客服" />
                                </div>
                                <div v-if="form.contact_mode === 'upload'" data-testid="shop-announcement-upload-row" class="flex flex-col gap-1.5 sm:flex-row sm:items-center sm:gap-3">
                                    <Label class="text-xs font-bold uppercase opacity-70 sm:w-20 sm:shrink-0">扫一扫图片</Label>
                                    <div class="flex min-w-0 flex-1 flex-wrap items-center gap-2">
                                        <input ref="uploadInput" type="file" class="hidden" accept="image/png,image/jpeg,image/webp" data-testid="shop-announcement-upload-input" @change="event => { const target = event.target as HTMLInputElement; const file = target.files?.[0]; if (file) void handleUpload(file); target.value = ''; }" />
                                        <Button type="button" variant="outline" size="sm" class="h-8 text-xs" :disabled="uploading" data-testid="shop-announcement-upload-button" @click="triggerUpload"><Loader2 v-if="uploading" class="mr-1.5 h-3.5 w-3.5 animate-spin" /><Upload v-else class="mr-1.5 h-3.5 w-3.5" />{{ form.contact_value ? '重新上传' : '上传图片' }}</Button>
                                        <span class="text-[10px] text-muted-foreground">png / jpg / webp，最大 5MB</span><Badge v-if="form.contact_value" variant="outline" class="h-5 max-w-full truncate text-[10px]"><ImageIcon class="mr-1 h-3 w-3" />已上传</Badge>
                                    </div>
                                </div>
                                <div v-else data-testid="shop-announcement-url-row" class="flex flex-col gap-1.5 sm:flex-row sm:items-center sm:gap-3">
                                    <Label for="shop-announcement-contact-value" class="text-xs font-bold uppercase opacity-70 sm:w-20 sm:shrink-0">{{ form.contact_mode === 'direct' ? '图片地址' : '跳转链接' }}</Label>
                                    <Input id="shop-announcement-contact-value" v-model="form.contact_value" data-testid="shop-announcement-contact-value-input" class="h-9 text-sm" maxlength="500" :placeholder="form.contact_mode === 'direct' ? 'https://example.com/qr.png' : 'https://example.com/support'" />
                                    <span v-if="form.contact_mode === 'direct'" class="flex items-center gap-1 text-[10px] text-muted-foreground sm:hidden"><ExternalLink class="h-3 w-3" /> 需 http(s) 图片直链</span>
                                </div>
                                <div v-if="isImageMode && previewSrc" data-testid="shop-announcement-preview-row" class="flex flex-col gap-1.5 sm:flex-row sm:gap-3"><Label class="text-xs font-bold uppercase opacity-70 sm:w-20 sm:shrink-0">预览</Label><div class="rounded-lg border border-border/50 bg-muted/10 p-2"><img :src="previewSrc" alt="客服二维码预览" data-testid="shop-announcement-preview-image" class="h-28 w-28 rounded object-contain" loading="lazy" referrerpolicy="no-referrer" @error="event => { (event.target as HTMLImageElement).style.opacity = '0.3'; }" /></div></div>
                                <div v-if="form.contact_mode === 'link'" class="flex items-start gap-2 text-[10px] text-muted-foreground"><AlertCircle class="mt-0.5 h-3 w-3 shrink-0" /><span>仅支持 http(s) 链接；商城端以按钮新窗口打开。</span></div>
                            </div>
                        </div>
                        <div data-testid="shop-announcement-footer" class="flex items-center justify-end gap-2 border-t border-border/50 pt-3">
                            <span v-if="form.enabled && !canSave" data-testid="shop-announcement-validation-hint" class="mr-auto flex items-center gap-1 text-[10px] text-amber-500"><AlertCircle class="h-3 w-3" />启用状态至少需要正文或有效联系方式</span>
                            <Button type="submit" size="sm" class="h-8 text-xs" :disabled="saving" data-testid="shop-announcement-save-button"><Loader2 v-if="saving" class="mr-1.5 h-3.5 w-3.5 animate-spin" /><Save v-else class="mr-1.5 h-3.5 w-3.5" />保存配置</Button>
                        </div>
                    </CardContent>
                </Card>
            </form>
        </template>
    </div>
</template>

<style scoped>
.shop-announcement-rich-content :deep(p) { margin: 0 0 0.5rem; }
.shop-announcement-rich-content :deep(p:last-child) { margin-bottom: 0; }
.shop-announcement-rich-content :deep(ul),
.shop-announcement-rich-content :deep(ol) { margin: 0.35rem 0; padding-left: 1.25rem; }
.shop-announcement-rich-content :deep(a) { color: hsl(var(--primary)); text-decoration: underline; text-underline-offset: 2px; }
</style>
