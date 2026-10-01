<script setup lang="ts">
// EnterpriseTrailDialog: the whole seat trail or device trail of an organization, a page at a time.
import { computed, ref, watch } from 'vue';
import { ChevronLeft, ChevronRight, History, MonitorSmartphone } from 'lucide-vue-next';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import api from '@/lib/axios';
import { trailMachine, type DeviceTrailRow, type SeatTrailRow } from '@/types/enterprise';
import { getErrorMessage } from '@/utils/errors';
import { deviceTrailMeta, seatTrailMeta } from './enterpriseTrail';

export type EnterpriseTrailKind = 'seats' | 'devices';

const PAGE_SIZE = 20;

const props = defineProps<{
    kind: EnterpriseTrailKind | null;
    // Base path of the organization's API: the owner's names it, the enterprise admin's is fixed.
    base: string;
}>();

const emit = defineEmits<{
    close: [];
}>();

const rows = ref<Array<SeatTrailRow | DeviceTrailRow> | null>(null);
const total = ref(0);
const page = ref(1);
const loadError = ref('');

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
const title = computed(() => props.kind === 'devices' ? '设备轨迹' : '席位轨迹');

async function load() {
    const kind = props.kind;
    if (!kind) return;
    loadError.value = '';
    try {
        const path = kind === 'devices' ? 'device-trail' : 'seat-trail';
        const { data } = await api.get(`${props.base}/dashboard/${path}`, { params: { page: page.value, page_size: PAGE_SIZE } });
        if (kind !== props.kind) return;
        rows.value = data.items || [];
        total.value = data.total || 0;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '轨迹暂时不可用，请稍后重试');
    }
}

watch(() => props.kind, kind => {
    rows.value = null;
    page.value = 1;
    if (kind) void load();
}, { immediate: true });

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void load();
}

function meta(row: SeatTrailRow | DeviceTrailRow): string {
    return props.kind === 'devices' ? deviceTrailMeta(row as DeviceTrailRow) : seatTrailMeta(row as SeatTrailRow);
}

function key(row: SeatTrailRow | DeviceTrailRow): string {
    return 'grant_id' in row ? row.grant_id : row.chain_id;
}
</script>

<template>
    <Dialog :open="Boolean(kind)" @update:open="open => { if (!open) emit('close'); }">
        <DialogContent data-testid="enterprise-trail-dialog" class="flex max-h-[85vh] max-w-[720px] flex-col sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center gap-2">
                    <component :is="kind === 'devices' ? MonitorSmartphone : History" class="h-4 w-4 text-primary" />
                    {{ title }}
                </DialogTitle>
                <DialogDescription>共 {{ total }} 条，最新的在前</DialogDescription>
            </DialogHeader>
            <div class="min-h-0 flex-1 overflow-y-auto">
                <ListErrorState v-if="loadError" title="轨迹暂时不可用" :message="loadError" @retry="load" />
                <ListLoadingState v-else-if="!rows" />
                <ListEmptyState v-else-if="rows.length === 0" :icon="kind === 'devices' ? MonitorSmartphone : History" message="还没有记录" compact />
                <Card v-else class="shadow-none border-border/60">
                    <CardContent class="divide-y p-0">
                        <div v-for="row in rows" :key="key(row)" data-testid="enterprise-trail-row" class="px-4 py-2.5 text-sm">
                            <p class="truncate text-foreground">{{ trailMachine(row) }}</p>
                            <p class="truncate text-xs text-muted-foreground">{{ meta(row) }}</p>
                        </div>
                    </CardContent>
                </Card>
            </div>
            <div v-if="totalPages > 1" class="flex items-center justify-end gap-2 text-sm">
                <Button data-testid="enterprise-trail-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                    <ChevronLeft class="w-4 h-4" />
                </Button>
                <span>{{ page }} / {{ totalPages }}</span>
                <Button data-testid="enterprise-trail-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                    <ChevronRight class="w-4 h-4" />
                </Button>
            </div>
        </DialogContent>
    </Dialog>
</template>
