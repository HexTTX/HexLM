<script setup lang="ts">
// DataHostQuotaCard: the quota per person that turns data hosting on. Off it is a one-field form;
// on it shows the quota, the platform's bounds and what the line keeps, with edit and turn off.
// Editing reuses the form.
import { computed, ref, watch } from 'vue';
import { HardDrive, Loader2, Pencil, PowerOff } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { MEGABYTE, formatHostedBytes, usageShare, type DataHostLimits, type DataHostQuota } from '@/types/dataHost';
import { formatDateTime } from '@/utils/formatters';

const props = defineProps<{
    quota: DataHostQuota | null;
    limits: DataHostLimits;
    usedBytes: number;
    saving: boolean;
}>();

const emit = defineEmits<{
    save: [perUserBytes: number];
    disable: [];
}>();

const toast = useToast();
const editing = ref(false);
const megabytes = ref('');
const maxMegabytes = computed(() => Math.floor(props.limits.max_user_bytes / MEGABYTE));
const showForm = computed(() => !props.quota || editing.value);
const lineShare = computed(() => `${Math.round(usageShare(props.usedBytes, props.limits.max_line_bytes) * 1000) / 10}%`);

const updated = computed(() => {
    if (!props.quota) return '';
    const text = formatDateTime(props.quota.updated_at, 'datetime');
    return text.startsWith(`${new Date().getFullYear()}-`) ? text.slice(5) : text;
});

// A save that went through closes the form; the quota it returns is the new one.
watch(() => props.quota, quota => {
    editing.value = false;
    megabytes.value = String(quota ? Math.round(quota.per_user_bytes / MEGABYTE) : maxMegabytes.value);
}, { immediate: true });

function startEdit() {
    megabytes.value = String(props.quota ? Math.round(props.quota.per_user_bytes / MEGABYTE) : maxMegabytes.value);
    editing.value = true;
}

function submit() {
    const value = Number(megabytes.value.trim());
    if (!Number.isInteger(value) || value < 1 || value > maxMegabytes.value) {
        toast.warning(`每人额度填 1 到 ${maxMegabytes.value} 之间的整数`);
        return;
    }
    emit('save', value * MEGABYTE);
}
</script>

<template>
    <Card data-testid="data-host-quota-card" class="app-content-panel overflow-hidden shadow-none border-muted">
        <div class="flex min-h-11 items-center justify-between gap-2 border-b border-border/60 px-4 py-2">
            <div class="flex min-w-0 items-center gap-2">
                <HardDrive class="h-4 w-4 shrink-0 text-primary" />
                <h2 data-testid="data-host-quota-title" class="truncate text-sm font-semibold">托管额度</h2>
                <Badge
                    variant="outline"
                    :class="[
                        'h-5 shrink-0 whitespace-nowrap text-[10px] shadow-none',
                        quota ? 'border-transparent bg-success/15 text-success' : 'border-border/70 text-muted-foreground',
                    ]"
                >
                    {{ quota ? '已开启' : '未开启' }}
                </Badge>
            </div>
            <div v-if="!showForm" data-testid="data-host-quota-actions" class="flex shrink-0 items-center gap-1">
                <TooltipButton data-testid="data-host-quota-edit" label="修改额度" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="startEdit">
                    <Pencil class="h-3.5 w-3.5" />
                </TooltipButton>
                <TooltipButton data-testid="data-host-quota-disable" label="关闭数据托管" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-destructive" @click="emit('disable')">
                    <PowerOff class="h-3.5 w-3.5" />
                </TooltipButton>
            </div>
        </div>
        <CardContent class="space-y-3 p-4">

            <form v-if="showForm" data-testid="data-host-quota-form" class="flex flex-col gap-3 sm:flex-row sm:items-end" @submit.prevent="submit">
                <div class="space-y-1.5 sm:w-40 sm:shrink-0">
                    <Label for="data-host-quota-input" class="block text-xs font-medium text-muted-foreground">每人额度（MB）</Label>
                    <Input
                        id="data-host-quota-input"
                        v-model="megabytes"
                        data-testid="data-host-quota-input"
                        inputmode="numeric"
                        autocomplete="off"
                        :class="['app-control-panel h-9 w-full min-w-0 rounded-md font-mono sm:h-8', dialogInputClass]"
                    />
                </div>
                <div class="flex min-w-0 flex-1 items-center justify-between gap-3 sm:min-h-8">
                    <p data-testid="data-host-quota-hint" class="min-w-0 text-[11px] text-muted-foreground">
                        <span class="hidden sm:inline">单文件最大 {{ formatHostedBytes(limits.max_file_bytes) }}，每人最多 {{ limits.max_user_objects }} 个文件，全线合计 {{ formatHostedBytes(limits.max_line_bytes) }}；文件加密存在本机</span>
                        <span class="sm:hidden">单文件 {{ formatHostedBytes(limits.max_file_bytes) }}，每人 {{ limits.max_user_objects }} 个</span>
                    </p>
                    <div class="flex shrink-0 items-center gap-2">
                        <Button v-if="quota" data-testid="data-host-quota-cancel" type="button" variant="outline" class="h-9 sm:h-8 sm:px-3" :disabled="saving" @click="editing = false">取消</Button>
                        <Button data-testid="data-host-quota-save" type="submit" class="h-9 sm:h-8 sm:px-3" :disabled="saving">
                            <Loader2 v-if="saving" class="w-4 h-4 mr-2 animate-spin" />
                            {{ quota ? '保存' : '开启' }}
                        </Button>
                    </div>
                </div>
            </form>

            <p v-if="showForm && usedBytes > 0" data-testid="data-host-quota-kept" class="text-xs tabular-nums text-muted-foreground">
                全线已用 <span class="font-mono">{{ formatHostedBytes(usedBytes) }} / {{ formatHostedBytes(limits.max_line_bytes) }}</span>，已存的文件留着
            </p>
            <dl
                v-else-if="quota && !showForm"
                data-testid="data-host-quota-facts"
                class="grid grid-flow-row-dense grid-cols-2 gap-x-4 gap-y-2.5 text-sm lg:grid-flow-row lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_minmax(0,2fr)_minmax(0,0.9fr)]"
            >
                <div class="min-w-0">
                    <dt class="text-[11px] text-muted-foreground">每人额度</dt>
                    <dd data-testid="data-host-quota-per-user" class="mt-0.5 truncate font-mono text-xs tabular-nums text-foreground">{{ formatHostedBytes(quota.per_user_bytes) }}</dd>
                </div>
                <div class="min-w-0">
                    <dt class="text-[11px] text-muted-foreground">单文件上限</dt>
                    <dd data-testid="data-host-quota-file" class="mt-0.5 truncate font-mono text-xs tabular-nums text-foreground">{{ formatHostedBytes(limits.max_file_bytes) }}</dd>
                </div>
                <div class="min-w-0">
                    <dt class="text-[11px] text-muted-foreground">每人文件数</dt>
                    <dd data-testid="data-host-quota-objects" class="mt-0.5 truncate font-mono text-xs tabular-nums text-foreground">{{ limits.max_user_objects }} 个</dd>
                </div>
                <div class="col-span-2 min-w-0 lg:col-span-1">
                    <dt class="text-[11px] text-muted-foreground">全线已用</dt>
                    <dd class="mt-0.5 flex min-w-0 items-center gap-2">
                        <span data-testid="data-host-quota-line" class="shrink-0 font-mono text-xs tabular-nums text-foreground">{{ formatHostedBytes(usedBytes) }} / {{ formatHostedBytes(limits.max_line_bytes) }}</span>
                        <span class="h-1.5 min-w-0 flex-1 overflow-hidden rounded-full bg-muted">
                            <span data-testid="data-host-quota-line-bar" class="block h-full rounded-full bg-primary" :style="{ width: lineShare }" />
                        </span>
                    </dd>
                </div>
                <div class="min-w-0">
                    <dt class="text-[11px] text-muted-foreground">更新时间</dt>
                    <dd data-testid="data-host-quota-updated" class="mt-0.5 truncate font-mono text-xs tabular-nums text-muted-foreground">{{ updated }}</dd>
                </div>
            </dl>
        </CardContent>
    </Card>
</template>
