<script setup lang="ts">
// StoreNotice: the notice on top of the current line's store page and the one way buyers
// reach the seller. The form sits on the left and a preview drawn like the store page on the right;
// nothing is kept until 保存. A picture uploaded here shows to buyers only once the notice is saved.
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';
import { AlertTriangle, Eye, ImageUp, Loader2, Megaphone, MessageCircle, Store } from 'lucide-vue-next';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Separator } from '@/components/ui/separator';
import { Switch } from '@/components/ui/switch';
import { useConfirm } from '@/composables/useConfirm';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { cn } from '@/lib/utils';
import { useAppStore } from '@/stores/app';
import {
    STORE_NOTICE_CONTACT_MODES, STORE_NOTICE_IMAGE_MAX, STORE_NOTICE_LABEL_DEFAULT, STORE_NOTICE_LABEL_MAX, STORE_NOTICE_TEXT_MAX,
    STORE_NOTICE_TITLE_MAX, blankStoreNotice, storeNoticeSettings,
    type StoreNoticeContactMode, type StoreNoticeResponse, type StoreNoticeSettings, type StoreNoticeView,
} from '@/types/storeNotice';
import { getErrorMessage } from '@/utils/errors';
import { isStoreNoticeWebAddress, sanitizeStoreNoticeHTML, storeNoticeTextLength } from '@/utils/storeNoticeHtml';
import StoreNoticeCard from '@/views/store/components/StoreNoticeCard.vue';
import StoreNoticeEditor from './components/StoreNoticeEditor.vue';

const IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/webp'];

const toast = useToast();
const { confirm } = useConfirm();
const appStore = useAppStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const scrollbarAlignment = useScrollbarContentAlignment();

const draft = reactive<StoreNoticeSettings>(blankStoreNotice());
const saved = ref<StoreNoticeSettings | null>(null);
const marketEnabled = ref(true);
const loading = ref(false);
const loadError = ref('');
const saving = ref(false);
const uploading = ref(false);
const previewOpen = ref(false);
const fileInput = ref<HTMLInputElement | null>(null);
// Pictures uploaded in this visit, shown from the browser: buyers can read them only once saved.
const localImages = reactive(new Map<string, string>());

function comparable(settings: StoreNoticeSettings) {
    return JSON.stringify({ ...settings, content: sanitizeStoreNoticeHTML(settings.content) });
}

const dirty = computed(() => saved.value !== null && comparable(draft) !== comparable(saved.value));
const titleLength = computed(() => [...draft.title.trim()].length);
const textLength = computed(() => storeNoticeTextLength(draft.content));

// What would stop the server from keeping the notice, in the order the form shows.
const contactProblem = computed(() => {
    if (draft.contact_mode !== 'upload' && draft.contact_value.trim() && !isStoreNoticeWebAddress(draft.contact_value.trim())) {
        return '地址要以 http:// 或 https:// 开头';
    }
    if (draft.contact_enabled && !draft.contact_value.trim()) {
        return draft.contact_mode === 'upload' ? '客服入口开着要先上传图片' : '客服入口开着要填地址';
    }
    return '';
});
const problem = computed(() => {
    if (titleLength.value > STORE_NOTICE_TITLE_MAX) return `标题最多 ${STORE_NOTICE_TITLE_MAX} 字`;
    if (textLength.value > STORE_NOTICE_TEXT_MAX) return `正文最多 ${STORE_NOTICE_TEXT_MAX} 字`;
    if (contactProblem.value) return contactProblem.value;
    if (draft.enabled && textLength.value === 0 && !draft.contact_enabled) return '公告开着要有正文或客服入口';
    return '';
});

const preview = computed<StoreNoticeView>(() => ({
    title: draft.title.trim(),
    content: textLength.value > 0 ? draft.content : '',
    contact: draft.contact_enabled && draft.contact_value.trim()
        ? {
            mode: draft.contact_mode,
            label: draft.contact_label.trim() || STORE_NOTICE_LABEL_DEFAULT,
            value: localImages.get(draft.contact_value) ?? draft.contact_value.trim(),
        }
        : undefined,
}));
const previewEmpty = computed(() => !preview.value.content && !preview.value.contact);

function apply(response: StoreNoticeResponse) {
    const settings = storeNoticeSettings(response);
    Object.assign(draft, settings);
    saved.value = { ...settings };
    marketEnabled.value = response.market_enabled !== false;
}

function noticePath(suffix = '') {
    return `/lines/${encodeURIComponent(appStore.currentAppId || '')}/store-notice${suffix}`;
}

async function load() {
    const request = latestAppRequest.start();
    saved.value = null;
    loadError.value = '';
    if (!request.appId) {
        loading.value = false;
        return;
    }
    loading.value = true;
    try {
        const response = await api.get<StoreNoticeResponse>(`/lines/${encodeURIComponent(request.appId)}/store-notice`);
        if (request.isCurrent()) apply(response.data);
    } catch (err: unknown) {
        if (request.isCurrent()) loadError.value = getErrorMessage(err, '商城公告暂时读不到，请稍后再试');
    } finally {
        if (request.isCurrent()) loading.value = false;
    }
}

// Switching lines with unsaved changes asks first; staying puts the selector back on
// this line, and that move back loads nothing.
let returning = false;
watch(() => appStore.currentAppId, async (_next, previous) => {
    if (returning) {
        returning = false;
        return;
    }
    const previousLine = previous ? appStore.apps.some(app => app.app_id === previous) : false;
    if (dirty.value && previousLine) {
        const leave = await confirm({
            title: '切换软件线', message: '这条线的公告改动还没保存，切换后就没了。', type: 'warning', confirmText: '切换', cancelText: '继续编辑',
        });
        if (!leave) {
            returning = true;
            appStore.setCurrentApp(previous ?? null);
            return;
        }
    }
    void load();
}, { immediate: true });

function pickMode(mode: StoreNoticeContactMode) {
    if (draft.contact_mode === mode) return;
    draft.contact_mode = mode;
    // A picture name means nothing as an address, nor an address as a picture.
    draft.contact_value = saved.value?.contact_mode === mode ? saved.value.contact_value : '';
}

async function upload(event: Event) {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    if (!IMAGE_TYPES.includes(file.type)) {
        toast.warning('只收 png、jpg、webp 图片');
        return;
    }
    if (file.size > STORE_NOTICE_IMAGE_MAX) {
        toast.warning('图片不能超过 5MB');
        return;
    }
    const form = new FormData();
    form.append('file', file);
    uploading.value = true;
    try {
        const response = await api.post<{ url: string }>(noticePath('/image'), form);
        localImages.set(response.data.url, URL.createObjectURL(file));
        draft.contact_value = response.data.url;
        toast.success('图片已上传，保存后买家才看得到');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '图片上传失败，请稍后再试'));
    } finally {
        uploading.value = false;
    }
}

async function save() {
    if (!dirty.value || saving.value) return;
    if (problem.value) {
        toast.warning(problem.value);
        return;
    }
    saving.value = true;
    try {
        const response = await api.put<StoreNoticeResponse>(noticePath(), {
            ...draft, title: draft.title.trim(), contact_label: draft.contact_label.trim(), contact_value: draft.contact_value.trim(),
        });
        apply(response.data);
        toast.success('商城公告已保存');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败，请稍后再试'));
    } finally {
        saving.value = false;
    }
}

async function discard() {
    if (!dirty.value || !saved.value) return;
    const confirmed = await confirm({
        title: '放弃更改', message: '改动还没保存，放弃后回到上次保存的公告。', type: 'warning', confirmText: '放弃', cancelText: '继续编辑',
    });
    if (confirmed && saved.value) Object.assign(draft, saved.value);
}

onBeforeRouteLeave(async () => {
    if (!dirty.value) return true;
    return confirm({
        title: '离开商城公告', message: '改动还没保存，离开后就没了。', type: 'warning', confirmText: '离开', cancelText: '继续编辑',
    });
});

function warnUnload(event: BeforeUnloadEvent) {
    if (dirty.value) event.preventDefault();
}

onMounted(() => window.addEventListener('beforeunload', warnUnload));
onBeforeUnmount(() => {
    window.removeEventListener('beforeunload', warnUnload);
    localImages.forEach(url => URL.revokeObjectURL(url));
});
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <Button
            data-testid="store-notice-preview-open"
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="!saved"
            @click="previewOpen = true"
        >
            <Eye class="mr-1.5 h-3.5 w-3.5" /> 预览
        </Button>
    </Teleport>

    <div data-testid="store-notice-page" class="flex flex-1 min-h-0 flex-col overflow-hidden p-3 md:p-4 animate-in fade-in duration-300">
        <div :ref="scrollbarAlignment.setScrollContainer" data-testid="store-notice-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="store-notice-content" class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!appStore.currentAppId" data-testid="store-notice-empty-lines" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                <ListLoadingState v-else-if="loading" />
                <ListErrorState v-else-if="!saved" title="商城公告暂时不可用" :message="loadError" @retry="load" />
                <template v-else>
                    <p v-if="!marketEnabled" data-testid="store-notice-store-off" class="flex items-center gap-2 rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning">
                        <Store class="h-3.5 w-3.5 shrink-0" />
                        <span class="hidden sm:inline">这条线的商城没开，买家看不到公告</span>
                        <span class="sm:hidden">商城没开，买家看不到公告</span>
                    </p>

                    <div data-testid="store-notice-layout">
                        <Card data-testid="store-notice-form" class="app-content-panel shadow-none border-muted">
                            <CardContent class="space-y-4 p-4">
                                <div class="flex items-center justify-between gap-3 border-b border-border/60 pb-3">
                                    <div class="min-w-0">
                                        <div class="flex items-center gap-2">
                                            <Megaphone class="h-4 w-4 text-primary" />
                                            <p class="text-sm font-semibold text-foreground">公告</p>
                                            <Badge
                                                variant="outline"
                                                :class="cn('h-5 whitespace-nowrap px-1.5 text-[11px] font-normal', draft.enabled ? 'border-primary/40 bg-primary/10 text-primary' : 'border-border/70 text-muted-foreground')"
                                            >
                                                {{ draft.enabled ? '已开启' : '未开启' }}
                                            </Badge>
                                        </div>
                                        <p class="mt-0.5 text-xs text-muted-foreground">
                                            <span class="hidden sm:inline">开着时显示在网店页线名下面，商品上方</span>
                                            <span class="sm:hidden">开着时显示在网店顶上</span>
                                        </p>
                                    </div>
                                    <Switch id="store-notice-enabled" v-model="draft.enabled" data-testid="store-notice-enabled" aria-label="公告开关" />
                                </div>

                                <div class="space-y-1.5">
                                    <div class="flex h-5 items-center justify-between">
                                        <Label for="store-notice-title" class="text-xs font-medium text-muted-foreground">标题（选填）</Label>
                                        <span data-testid="store-notice-title-count" :class="cn('font-mono text-[11px] tabular-nums', titleLength > STORE_NOTICE_TITLE_MAX ? 'text-destructive' : 'text-muted-foreground')">
                                            {{ titleLength }} / {{ STORE_NOTICE_TITLE_MAX }}
                                        </span>
                                    </div>
                                    <Input id="store-notice-title" v-model="draft.title" data-testid="store-notice-title-input" placeholder="空着显示为“公告”" :aria-invalid="titleLength > STORE_NOTICE_TITLE_MAX" class="app-control-panel h-9" />
                                </div>

                                <div class="space-y-1.5">
                                    <Label class="text-xs font-medium text-muted-foreground">正文</Label>
                                    <StoreNoticeEditor v-model="draft.content" />
                                    <p data-testid="store-notice-text-count" :class="cn('text-right font-mono text-[11px] tabular-nums', textLength > STORE_NOTICE_TEXT_MAX ? 'text-destructive' : 'text-muted-foreground')">
                                        已写 {{ textLength }} / {{ STORE_NOTICE_TEXT_MAX }} 字
                                    </p>
                                </div>

                                <Separator />

                                <div class="flex items-center justify-between gap-3">
                                    <div class="min-w-0">
                                        <div class="flex items-center gap-2">
                                            <MessageCircle class="h-4 w-4 text-primary" />
                                            <p class="text-sm font-semibold text-foreground">客服入口</p>
                                            <Badge
                                                variant="outline"
                                                :class="cn('h-5 whitespace-nowrap px-1.5 text-[11px] font-normal', draft.contact_enabled ? 'border-primary/40 bg-primary/10 text-primary' : 'border-border/70 text-muted-foreground')"
                                            >
                                                {{ draft.contact_enabled ? '已开启' : '未开启' }}
                                            </Badge>
                                        </div>
                                        <p class="mt-0.5 text-xs text-muted-foreground">
                                            <span class="hidden sm:inline">网店页与订单页上的一个按钮，买家点开找你</span>
                                            <span class="sm:hidden">网店与订单页上的一个按钮</span>
                                        </p>
                                    </div>
                                    <Switch id="store-notice-contact" v-model="draft.contact_enabled" data-testid="store-notice-contact-enabled" aria-label="客服入口开关" />
                                </div>

                                <div data-testid="store-notice-contact-fields" class="grid gap-4 md:grid-cols-2">
                                    <fieldset class="space-y-1.5 md:col-span-2">
                                        <legend class="flex h-5 items-center text-xs font-medium text-muted-foreground">方式</legend>
                                        <div class="grid grid-cols-3 gap-2" role="radiogroup" aria-label="客服入口方式">
                                            <button
                                                v-for="mode in STORE_NOTICE_CONTACT_MODES"
                                                :key="mode.value"
                                                type="button"
                                                role="radio"
                                                :aria-checked="draft.contact_mode === mode.value"
                                                :data-testid="`store-notice-mode-${mode.value}`"
                                                :class="cn(
                                                    'h-9 rounded-md border text-xs font-medium transition-colors',
                                                    draft.contact_mode === mode.value ? 'border-primary/50 bg-primary/10 text-primary' : 'app-control-panel border-border/70 text-muted-foreground hover:border-primary/40 hover:text-foreground',
                                                )"
                                                @click="pickMode(mode.value)"
                                            >
                                                {{ mode.label }}
                                            </button>
                                        </div>
                                    </fieldset>

                                    <div class="space-y-1.5">
                                        <Label for="store-notice-label" class="flex h-5 items-center text-xs font-medium text-muted-foreground">按钮文字</Label>
                                        <Input id="store-notice-label" v-model="draft.contact_label" data-testid="store-notice-label" :maxlength="STORE_NOTICE_LABEL_MAX" :placeholder="STORE_NOTICE_LABEL_DEFAULT" class="app-control-panel h-9" />
                                    </div>

                                    <div v-if="draft.contact_mode === 'upload'" class="space-y-1.5">
                                        <span class="flex h-5 items-center text-xs font-medium text-muted-foreground">扫码图</span>
                                        <div class="flex h-9 items-center gap-2">
                                            <Button data-testid="store-notice-upload" variant="outline" size="sm" class="app-control-panel h-9 text-xs" :disabled="uploading" @click="fileInput?.click()">
                                                <Loader2 v-if="uploading" class="mr-1.5 h-3.5 w-3.5 animate-spin" />
                                                <ImageUp v-else class="mr-1.5 h-3.5 w-3.5" />
                                                {{ draft.contact_value ? '换一张' : '上传图片' }}
                                            </Button>
                                            <img
                                                v-if="draft.contact_value"
                                                data-testid="store-notice-upload-thumb"
                                                :src="localImages.get(draft.contact_value) ?? draft.contact_value"
                                                alt="扫码图"
                                                class="h-9 w-9 rounded border border-border bg-white object-contain"
                                            />
                                            <span class="hidden truncate text-[11px] text-muted-foreground xl:inline">png、jpg、webp，5MB 以内</span>
                                        </div>
                                        <input ref="fileInput" data-testid="store-notice-file" type="file" accept="image/png,image/jpeg,image/webp" class="hidden" @change="upload" />
                                    </div>
                                    <div v-else class="space-y-1.5">
                                        <Label for="store-notice-value" class="flex h-5 items-center text-xs font-medium text-muted-foreground">{{ draft.contact_mode === 'direct' ? '图片地址' : '跳转地址' }}</Label>
                                        <Input
                                            id="store-notice-value"
                                            v-model="draft.contact_value"
                                            data-testid="store-notice-value"
                                            type="url"
                                            inputmode="url"
                                            maxlength="500"
                                            placeholder="https://"
                                            :aria-invalid="Boolean(contactProblem)"
                                            class="app-control-panel h-9 font-mono text-xs"
                                        />
                                    </div>
                                    <p v-if="contactProblem" data-testid="store-notice-contact-problem" class="text-xs text-destructive md:col-span-2">{{ contactProblem }}</p>
                                </div>
                            </CardContent>
                        </Card>
                    </div>
                </template>
            </div>
        </div>

        <Teleport to="#page-footer-actions" defer>
            <div data-testid="store-notice-footer" class="flex w-full items-center justify-between gap-2 sm:justify-end">
                <Button data-testid="store-notice-mobile-preview-open" variant="ghost" size="sm" class="h-8 px-3 text-xs sm:hidden" :disabled="!saved" @click="previewOpen = true">
                    <Eye class="mr-1.5 h-3.5 w-3.5" />预览
                </Button>
                <div class="flex items-center gap-2">
                    <Button data-testid="store-notice-discard" variant="ghost" size="sm" class="hidden h-8 px-3 text-xs hover:bg-destructive/5 hover:text-destructive sm:inline-flex" :disabled="!dirty || saving" @click="discard">
                        放弃更改
                    </Button>
                    <Button
                        data-testid="store-notice-save"
                        size="sm"
                        class="h-8 px-5 text-xs font-medium bg-primary text-primary-foreground transition-colors hover:bg-primary/90"
                        :disabled="!dirty || saving"
                        @click="save"
                    >
                        <Loader2 v-if="saving" class="mr-1.5 h-3.5 w-3.5 animate-spin" />
                        保存
                    </Button>
                </div>
            </div>
        </Teleport>

        <Dialog :open="previewOpen" @update:open="previewOpen = $event">
            <DialogContent data-testid="store-notice-preview-dialog" class="max-w-[480px]">
                <DialogHeader class="border-b border-border/60 pb-3">
                    <div class="flex items-center gap-2">
                        <DialogTitle class="flex items-center gap-2 text-base"><Eye class="h-4 w-4 text-primary" /> 公告预览</DialogTitle>
                        <Badge
                            variant="outline"
                            :class="cn('h-5 whitespace-nowrap px-1.5 text-[11px] font-normal', draft.enabled ? 'border-primary/40 bg-primary/10 text-primary' : 'border-border/70 text-muted-foreground')"
                        >
                            {{ draft.enabled ? '已开启' : '未开启' }}
                        </Badge>
                    </div>
                    <DialogDescription class="text-xs">{{ draft.enabled ? '买家在网店页顶部看到的展示效果' : '公告当前未开启，买家暂时看不到这一块' }}</DialogDescription>
                </DialogHeader>
                <div data-testid="store-notice-preview">
                    <StoreNoticeCard v-if="!previewEmpty" :notice="preview" />
                    <p v-else data-testid="store-notice-preview-empty" class="rounded-lg border border-dashed border-border py-8 text-center text-xs text-muted-foreground">还没有正文或客服入口</p>
                </div>
            </DialogContent>
        </Dialog>
    </div>
</template>
