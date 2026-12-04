<script setup lang="ts">
// DataHostUserRow: what one person keeps, with how full their quota is; past it after the owner
// lowered the quota, the usage shows in the warning colour.
import { computed } from 'vue';
import { FolderOpen, UserX } from 'lucide-vue-next';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import { TooltipButton } from '@/components/ui/button';
import { formatHostedBytes, usageShare, type DataHostUsage } from '@/types/dataHost';
import { endUserDisplayName } from '@/types/endUser';
import { formatDateTime } from '@/utils/formatters';
import { DATA_HOST_USER_COLUMNS } from './cloudListGrids';

const props = defineProps<{
    usage: DataHostUsage;
    // The quota per person; zero while the line takes no uploads.
    quotaBytes: number;
}>();

const emit = defineEmits<{
    open: [usage: DataHostUsage];
}>();

const name = computed(() => (props.usage.user ? endUserDisplayName(props.usage.user) : '已注销的用户'));
const over = computed(() => props.quotaBytes > 0 && props.usage.used_bytes > props.quotaBytes);
const share = computed(() => `${Math.round(usageShare(props.usage.used_bytes, props.quotaBytes) * 1000) / 10}%`);
const lastUpload = computed(() => formatDateTime(props.usage.last_uploaded_at, 'datetime').slice(5));
</script>

<template>
    <div
        data-testid="data-host-user-row"
        role="button"
        tabindex="0"
        :class="['flex cursor-pointer items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 focus-visible:bg-muted/40 focus-visible:outline-none md:px-4 lg:grid lg:items-stretch lg:gap-0 lg:px-0 lg:py-0', DATA_HOST_USER_COLUMNS]"
        @click="emit('open', usage)"
        @keydown.enter="emit('open', usage)"
    >
        <div class="flex min-w-0 flex-1 items-center gap-2.5 lg:px-3 lg:py-2">
            <IdenticonAvatar
                v-if="usage.user"
                :seed="usage.user.id"
                size="sm"
                :label="`${name}头像`"
                class="shrink-0"
            />
            <div
                v-else
                aria-hidden="true"
                class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-border/60 bg-muted/30 text-muted-foreground/55"
            >
                <UserX class="h-4 w-4" />
            </div>
            <div class="min-w-0 flex-1 space-y-0.5">
                <p data-testid="data-host-user-name" :class="['truncate text-sm font-semibold', usage.user ? 'text-foreground' : 'text-muted-foreground/70']">{{ name }}</p>
                <p data-testid="data-host-user-meta" class="truncate text-xs tabular-nums text-muted-foreground">
                    {{ usage.object_count }} 个文件<span class="hidden sm:inline"> · 最近上传 <span class="font-mono">{{ lastUpload }}</span></span>
                </p>
            </div>
        </div>
        <div data-testid="data-host-user-usage" class="flex w-28 shrink-0 flex-col items-end justify-center gap-1 sm:w-40 lg:w-auto lg:items-center lg:px-3 lg:py-2">
            <span data-testid="data-host-user-used" class="whitespace-nowrap font-mono text-xs tabular-nums" :class="over ? 'text-warning' : 'text-foreground'">
                {{ formatHostedBytes(usage.used_bytes) }}<template v-if="quotaBytes > 0"> / {{ formatHostedBytes(quotaBytes) }}</template>
            </span>
            <span v-if="quotaBytes > 0" class="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                <span data-testid="data-host-user-bar" class="block h-full rounded-full" :class="over ? 'bg-warning' : 'bg-primary'" :style="{ width: share }" />
            </span>
        </div>
        <div class="flex shrink-0 items-center justify-end lg:justify-center lg:px-2 lg:py-2" @click.stop @keydown.enter.stop>
            <TooltipButton data-testid="data-host-user-open" label="查看文件" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('open', usage)">
                <FolderOpen class="h-3.5 w-3.5" />
            </TooltipButton>
        </div>
    </div>
</template>
