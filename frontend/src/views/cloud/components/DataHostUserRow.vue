<script setup lang="ts">
// DataHostUserRow: what one person keeps, with how full their quota is; past it after the owner
// lowered the quota, the usage shows in the warning colour.
import { computed } from 'vue';
import { FolderOpen } from 'lucide-vue-next';
import { TooltipButton } from '@/components/ui/button';
import { formatHostedBytes, usageShare, type DataHostUsage } from '@/types/dataHost';
import { endUserDisplayName } from '@/types/endUser';
import { formatDateTime } from '@/utils/formatters';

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
    <div data-testid="data-host-user-row" class="flex items-center gap-3 px-3 py-2.5 md:px-4">
        <div class="min-w-0 flex-1 space-y-0.5">
            <p data-testid="data-host-user-name" class="truncate text-sm font-semibold text-foreground">{{ name }}</p>
            <p data-testid="data-host-user-meta" class="truncate text-xs text-muted-foreground">
                {{ usage.object_count }} 个文件<span class="hidden sm:inline"> · 最近上传 {{ lastUpload }}</span>
            </p>
        </div>
        <div data-testid="data-host-user-usage" class="flex w-28 shrink-0 flex-col items-end gap-1 sm:w-40">
            <span data-testid="data-host-user-used" class="whitespace-nowrap text-xs" :class="over ? 'text-warning' : 'text-foreground'">
                {{ formatHostedBytes(usage.used_bytes) }}<template v-if="quotaBytes > 0"> / {{ formatHostedBytes(quotaBytes) }}</template>
            </span>
            <span v-if="quotaBytes > 0" class="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                <span data-testid="data-host-user-bar" class="block h-full rounded-full" :class="over ? 'bg-warning' : 'bg-primary'" :style="{ width: share }" />
            </span>
        </div>
        <TooltipButton data-testid="data-host-user-open" label="查看文件" variant="ghost" size="icon" class="h-8 w-8 shrink-0" @click="emit('open', usage)">
            <FolderOpen class="h-3.5 w-3.5" />
        </TooltipButton>
    </div>
</template>
