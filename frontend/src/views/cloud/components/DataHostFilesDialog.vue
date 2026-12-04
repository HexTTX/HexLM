<script setup lang="ts">
// DataHostFilesDialog: the files one person keeps, by key, size and upload time; the console can
// delete one but never read it.
import { computed, ref, watch } from 'vue';
import { FolderOpen, Trash2, X } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { TooltipButton } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { formatHostedBytes, type DataHostObject, type DataHostUsage } from '@/types/dataHost';
import { endUserDisplayName } from '@/types/endUser';
import { getErrorMessage } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import { focusDetailDialog } from '@/views/license/components/detailDialogClass';

const props = defineProps<{
    appId: string;
    // The person whose files to show; null closes the dialog.
    usage: DataHostUsage | null;
}>();

const emit = defineEmits<{
    close: [];
    changed: [];
}>();

const toast = useToast();
const objects = ref<DataHostObject[] | null>(null);
const loadError = ref('');
const removing = ref<DataHostObject | null>(null);
const deleting = ref(false);

const name = computed(() => {
    if (!props.usage) return '';
    return props.usage.user ? endUserDisplayName(props.usage.user) : '已注销的用户';
});
const used = computed(() => (objects.value ?? []).reduce((sum, object) => sum + object.size_bytes, 0));

function shortTime(value: string) {
    const text = formatDateTime(value, 'datetime');
    return text.startsWith(`${new Date().getFullYear()}-`) ? text.slice(5) : text;
}

async function load() {
    const usage = props.usage;
    if (!usage) return;
    loadError.value = '';
    try {
        const response = await api.get(`/cloud/storage/users/${encodeURIComponent(usage.end_user_id)}/objects`, { params: { app_id: props.appId } });
        if (props.usage === usage) objects.value = response.data.items || [];
    } catch (err: unknown) {
        if (props.usage === usage) loadError.value = getErrorMessage(err, '文件清单暂时读不到');
    }
}

watch(() => props.usage, usage => {
    objects.value = null;
    removing.value = null;
    if (usage) void load();
}, { immediate: true });

async function confirmRemove() {
    const target = removing.value;
    if (!target) return;
    deleting.value = true;
    try {
        await api.delete(`/cloud/storage/objects/${encodeURIComponent(target.object_id)}`);
        toast.success('已删除');
        removing.value = null;
        emit('changed');
        await load();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败，请稍后重试'));
    } finally {
        deleting.value = false;
    }
}
</script>

<template>
    <Dialog :open="Boolean(usage)" @update:open="open => { if (!open) emit('close'); }">
        <DialogContent data-testid="data-host-files-dialog" :show-close="false" class="max-w-[600px] gap-4 outline-none sm:p-6" @open-auto-focus="focusDetailDialog">
            <div data-testid="data-host-files-header" class="flex min-w-0 items-start gap-3 border-b border-border/60 pb-3">
                <FolderOpen class="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                <div class="min-w-0 flex-1">
                    <DialogTitle data-testid="data-host-files-title" class="truncate text-base font-semibold">{{ name }}</DialogTitle>
                    <DialogDescription data-testid="data-host-files-meta" class="mt-1 truncate text-xs tabular-nums">
                        <template v-if="objects">{{ objects.length }} 个文件 · 已用 <span class="font-mono">{{ formatHostedBytes(used) }}</span></template>
                        <template v-else>文件清单</template>
                    </DialogDescription>
                </div>
                <TooltipButton data-testid="data-host-files-close" label="关闭" variant="ghost" size="icon" class="h-8 w-8 shrink-0 text-muted-foreground hover:text-foreground" @click="emit('close')">
                    <X class="w-4 h-4" />
                </TooltipButton>
            </div>

            <ListErrorState v-if="loadError && !objects" title="文件清单暂时不可用" :message="loadError" @retry="load" />
            <ListLoadingState v-else-if="!objects" />
            <ListEmptyState v-else-if="objects.length === 0" data-testid="data-host-files-empty" :icon="FolderOpen" message="没有文件了" compact />
            <div v-else data-testid="data-host-files-list" class="max-h-[60vh] divide-y divide-border/50 overflow-y-auto rounded-md border border-border/60 bg-muted/15">
                <div v-for="object in objects" :key="object.object_id" data-testid="data-host-file-row" class="flex items-center gap-2 px-3 py-2 transition-colors hover:bg-muted/30">
                    <div class="min-w-0 flex-1">
                        <HoverTooltip :content="object.key" content-class="break-all font-mono text-[11px]">
                            <p data-testid="data-host-file-key" class="truncate font-mono text-sm text-foreground">{{ object.key }}</p>
                        </HoverTooltip>
                        <p data-testid="data-host-file-meta" class="mt-0.5 truncate font-mono text-xs tabular-nums text-muted-foreground">{{ formatHostedBytes(object.size_bytes) }} · {{ shortTime(object.uploaded_at) }}</p>
                    </div>
                    <TooltipButton data-testid="data-host-file-delete" label="删除文件" variant="ghost" size="icon" class="h-8 w-8 shrink-0 text-muted-foreground hover:text-destructive" @click="removing = object">
                        <Trash2 class="h-3.5 w-3.5" />
                    </TooltipButton>
                </div>
            </div>
        </DialogContent>
    </Dialog>

    <ActionConfirmDialog
        :open="removing !== null"
        data-test-id="data-host-file-delete"
        :icon="Trash2"
        icon-class="text-destructive"
        title="删除文件"
        :description="`删除 ${removing?.key ?? ''}`"
        notice="删除后这个文件就没了，用户那边也取不回"
        notice-short="删后用户也取不回"
        confirm-text="删除"
        confirm-variant="destructive"
        :is-processing="deleting"
        @update:open="open => { if (!open && !deleting) removing = null; }"
        @confirm="confirmRemove"
    />
</template>
