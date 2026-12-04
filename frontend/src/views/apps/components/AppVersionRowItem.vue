<script setup lang="ts">
// AppVersionRowItem: one version of a line, as a table row on a wide list or a card on a narrow one.
// An active version shows whether it is offered as an upgrade and, while it can, takes a manifest.
import { computed } from 'vue';
import { Ban, Copy, FileCheck2, FileText, Trash2 } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { platformLabel, PUSH_STATE_LABELS, pushStatus, VERSION_STATUS_LABELS, type AppVersion, type PushState } from '@/types/version';
import { formatDateTime, formatFileSize } from '@/utils/formatters';
import { VERSION_TABLE_COLUMNS } from './appVersionGrid';

const props = defineProps<{
    version: AppVersion;
    layout: 'table' | 'card';
    busy: boolean;
    // The fingerprint of the line's code signing key; empty while none is registered.
    lineFingerprint: string;
}>();

const emit = defineEmits<{
    'copy-public-key': [version: AppVersion];
    'copy-version-id': [version: AppVersion];
    revoke: [version: AppVersion];
    delete: [version: AppVersion];
    manifest: [version: AppVersion];
}>();

const revoked = computed(() => props.version.status === 'revoked');
const statusClass = computed(() => revoked.value ? 'bg-destructive/10 text-destructive' : 'bg-success/10 text-success');
const publishedDate = computed(() => formatDateTime(props.version.created_at, 'date'));
const notes = computed(() => props.version.notes.trim());

const push = computed(() => pushStatus(props.version, props.lineFingerprint));
const pushClass: Record<PushState, string> = {
    ready: 'bg-success/10 text-success',
    missing: 'bg-warning/10 text-warning',
    blocked: 'bg-muted text-muted-foreground',
};
const pushDetail = computed(() => {
    const status = push.value;
    if (!status) return '';
    if (status.state === 'blocked') return status.reason;
    if (status.state === 'missing') return '打包签好清单后交上来，交过才推送';
    const lowest = props.version.min_version_code > 0 ? `版本码 ${props.version.min_version_code}` : '不限';
    return `直链 ${props.version.download_url} · ${formatFileSize(props.version.size_bytes)} · 最低起装 ${lowest}`;
});
// Only a build published under the key in use can take a manifest: its terminals embed that key.
const canHandIn = computed(() => !revoked.value && props.version.code_sign_fp !== '' && props.version.code_sign_fp === props.lineFingerprint);
const handInLabel = computed(() => props.version.download_url ? '重交清单…' : '交清单…');
</script>

<template>
    <div
        data-testid="app-version-row"
        :data-version-id="version.version_id"
        :class="layout === 'table'
            ? `grid ${VERSION_TABLE_COLUMNS} items-center gap-x-2 px-3 py-2 text-sm`
            : 'space-y-1.5 px-3 py-3 text-sm'"
    >
        <template v-if="layout === 'table'">
            <div class="flex min-w-0 items-center gap-2">
                <HoverTooltip v-if="version.title || notes" :content="notes" side="bottom">
                    <span data-testid="app-version-title" class="inline-flex min-w-0 items-center gap-1 text-sm font-medium text-foreground">
                        <span v-if="version.title" class="truncate">{{ version.title }}</span>
                        <FileText v-if="notes" data-testid="app-version-notes-mark" class="h-3.5 w-3.5 shrink-0 text-muted-foreground/70" />
                    </span>
                </HoverTooltip>
                <span
                    data-testid="app-version-number"
                    :class="['shrink-0 font-mono font-semibold', version.title ? 'text-xs text-muted-foreground' : 'text-sm text-foreground']"
                >{{ version.version_number }}</span>
                <!-- The version ID is a copyable identifier of the version itself, so it stays beside the number. -->
                <HoverTooltip content="复制版本 ID">
                    <button
                        type="button"
                        data-testid="app-version-id"
                        class="inline-flex h-4 shrink-0 items-center rounded-md bg-secondary px-1.5 font-mono text-[10px] text-secondary-foreground hover:bg-primary/10 hover:text-primary"
                        @click="emit('copy-version-id', version)"
                    >{{ version.version_id }}</button>
                </HoverTooltip>
            </div>
            <span data-testid="app-version-code" class="text-center font-mono text-xs text-muted-foreground">{{ version.version_code }}</span>
            <span data-testid="app-version-platform" class="truncate text-center text-xs text-muted-foreground">{{ platformLabel(version.platform) }}</span>
            <!-- The version state and upgrade push state sit side by side on the full-width table. -->
            <div data-testid="app-version-status-cell" class="flex min-w-0 items-center justify-center gap-1.5">
                <Badge data-testid="app-version-status" :class="['h-5 shrink-0 border-transparent text-xs shadow-none', statusClass]">{{ VERSION_STATUS_LABELS[version.status] }}</Badge>
                <HoverTooltip v-if="push" :content="pushDetail">
                    <Badge data-testid="app-version-push" :data-push-state="push.state" :class="['h-5 shrink-0 border-transparent text-xs shadow-none', pushClass[push.state]]">{{ PUSH_STATE_LABELS[push.state] }}</Badge>
                </HoverTooltip>
            </div>
            <span data-testid="app-version-date" class="text-center font-mono text-xs text-muted-foreground">{{ publishedDate }}</span>
            <div class="flex items-center justify-center gap-1">
                <TooltipButton data-testid="app-version-copy-key" label="复制公钥" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('copy-public-key', version)">
                    <Copy class="h-4 w-4" />
                </TooltipButton>
                <TooltipButton v-if="canHandIn" data-testid="app-version-manifest" :label="handInLabel" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" :disabled="busy" @click="emit('manifest', version)">
                    <FileCheck2 class="h-4 w-4" />
                </TooltipButton>
                <TooltipButton
                    v-if="!revoked"
                    data-testid="app-version-revoke"
                    label="吊销版本"
                    variant="ghost"
                    size="icon"
                    class="h-8 w-8 text-destructive hover:bg-destructive/10 hover:text-destructive"
                    :disabled="busy"
                    @click="emit('revoke', version)"
                >
                    <Ban class="h-4 w-4" />
                </TooltipButton>
                <TooltipButton
                    v-else
                    data-testid="app-version-delete"
                    label="删除版本"
                    variant="ghost"
                    size="icon"
                    class="h-8 w-8 text-destructive hover:bg-destructive/10 hover:text-destructive"
                    :disabled="busy"
                    @click="emit('delete', version)"
                >
                    <Trash2 class="h-4 w-4" />
                </TooltipButton>
            </div>
        </template>

        <template v-else>
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="app-version-number" class="truncate font-mono font-semibold text-foreground">{{ version.version_number }}</span>
                <Badge data-testid="app-version-status" :class="['h-5 shrink-0 border-transparent text-xs shadow-none', statusClass]">{{ VERSION_STATUS_LABELS[version.status] }}</Badge>
                <HoverTooltip v-if="push" :content="pushDetail">
                    <Badge data-testid="app-version-push" :data-push-state="push.state" :class="['h-5 shrink-0 border-transparent text-xs shadow-none', pushClass[push.state]]">{{ PUSH_STATE_LABELS[push.state] }}</Badge>
                </HoverTooltip>
                <div class="ml-auto flex shrink-0 items-center gap-1">
                    <TooltipButton data-testid="app-version-copy-key" label="复制公钥" variant="ghost" size="icon" class="h-10 w-10 sm:h-8 sm:w-8 text-muted-foreground hover:text-foreground" @click="emit('copy-public-key', version)">
                        <Copy class="h-4 w-4" />
                    </TooltipButton>
                    <TooltipButton
                        v-if="canHandIn"
                        data-testid="app-version-manifest"
                        :label="handInLabel"
                        variant="ghost"
                        size="icon"
                        class="h-10 w-10 sm:h-8 sm:w-8 text-muted-foreground hover:text-foreground"
                        :disabled="busy"
                        @click="emit('manifest', version)"
                    >
                        <FileCheck2 class="h-4 w-4" />
                    </TooltipButton>
                    <TooltipButton
                        v-if="!revoked"
                        data-testid="app-version-revoke"
                        label="吊销版本"
                        variant="ghost"
                        size="icon"
                        class="h-10 w-10 sm:h-8 sm:w-8 text-destructive hover:bg-destructive/10 hover:text-destructive"
                        :disabled="busy"
                        @click="emit('revoke', version)"
                    >
                        <Ban class="h-4 w-4" />
                    </TooltipButton>
                    <TooltipButton
                        v-else
                        data-testid="app-version-delete"
                        label="删除版本"
                        variant="ghost"
                        size="icon"
                        class="h-10 w-10 sm:h-8 sm:w-8 text-destructive hover:bg-destructive/10 hover:text-destructive"
                        :disabled="busy"
                        @click="emit('delete', version)"
                    >
                        <Trash2 class="h-4 w-4" />
                    </TooltipButton>
                </div>
            </div>
            <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
                <!-- The transparent padding gives the small badge a 40px tap target on phones. -->
                <button
                    type="button"
                    data-testid="app-version-id"
                    :aria-label="`复制版本 ID ${version.version_id}`"
                    class="group -my-3 shrink-0 py-3 sm:my-0 sm:py-0"
                    @click="emit('copy-version-id', version)"
                >
                    <span class="inline-flex h-4 items-center rounded-md bg-secondary px-1.5 font-mono text-[10px] text-secondary-foreground group-hover:bg-primary/10 group-hover:text-primary">{{ version.version_id }}</span>
                </button>
                <span data-testid="app-version-meta" class="min-w-0 truncate">
                    版本码 <span class="font-mono">{{ version.version_code }}</span> · {{ platformLabel(version.platform) }} · <span class="font-mono">{{ publishedDate }}</span>
                </span>
            </div>
            <p v-if="version.title" data-testid="app-version-title" class="truncate text-xs text-foreground/80">{{ version.title }}</p>
            <p v-if="notes" data-testid="app-version-notes" class="line-clamp-2 whitespace-pre-line text-xs text-muted-foreground">{{ notes }}</p>
        </template>
    </div>
</template>
