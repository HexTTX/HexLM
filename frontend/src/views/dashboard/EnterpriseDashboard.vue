<script setup lang="ts">
// EnterpriseDashboard: four read-only panels on one organization: seat decisions by day, the seat
// trail, the device trail and the admin trail. The owner picks an organization of the current line;
// an enterprise admin sees the own one.
import { computed, onMounted, ref, watch } from 'vue';
import { useMediaQuery } from '@vueuse/core';
import { useRoute, useRouter } from 'vue-router';
import { AlertTriangle, BarChart3, Building2, ChevronRight, History, MonitorSmartphone, ScrollText } from 'lucide-vue-next';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { ORG_ADMIN_ROLE } from '@/config/org-menu';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useQueryDialog } from '@/composables/useQueryDialog';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { useUserStore } from '@/stores/user';
import { trailMachine, type AdminTrailRow, type DeviceTrailRow, type Enterprise, type SeatTrailRow, type SeatUsage } from '@/types/enterprise';
import { getErrorMessage } from '@/utils/errors';
import EnterpriseTrailDialog, { type EnterpriseTrailKind } from './components/EnterpriseTrailDialog.vue';
import EnterpriseUsageChart from './components/EnterpriseUsageChart.vue';
import { adminTrailMeta, deviceTrailMeta, seatTrailMeta } from './components/enterpriseTrail';

const PANEL_SIZE = 10;

const route = useRoute();
const router = useRouter();
const appStore = useAppStore();
const userStore = useUserStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);

const orgAdmin = computed(() => userStore.user?.role === ORG_ADMIN_ROLE);

// The owner's organizations of the current line, for the picker.
const enterprises = ref<Enterprise[]>([]);
const enterprisesLoading = ref(false);
const enterprisesError = ref('');
const selectedId = computed(() => {
    const id = typeof route.query.org === 'string' ? route.query.org : '';
    return enterprises.value.some(item => item.organization_id === id) ? id : enterprises.value[0]?.organization_id ?? '';
});
const base = computed(() => {
    if (orgAdmin.value) return '/org/enterprise';
    return selectedId.value ? `/license/enterprises/${encodeURIComponent(selectedId.value)}` : '';
});

const usage = ref<SeatUsage | null>(null);
const seatTrail = ref<SeatTrailRow[] | null>(null);
const deviceTrail = ref<DeviceTrailRow[] | null>(null);
const adminTrail = ref<AdminTrailRow[] | null>(null);
const panelErrors = ref<Record<string, string>>({});

const trail = useQueryDialog(['panel']);
const trailKind = computed<EnterpriseTrailKind | null>(() => {
    const panel = trail.openId.value;
    return panel === 'seats' || panel === 'devices' ? panel : null;
});

async function loadEnterprises() {
    const request = latestAppRequest.start();
    enterprisesError.value = '';
    if (!request.appId) {
        enterprises.value = [];
        return;
    }
    enterprisesLoading.value = true;
    try {
        const { data } = await api.get('/license/enterprises', { params: { app_id: request.appId } });
        if (!request.isCurrent()) return;
        enterprises.value = data.items || [];
    } catch (err: unknown) {
        if (!request.isCurrent()) return;
        enterprisesError.value = getErrorMessage(err, '企业暂时不可用，请稍后重试');
    } finally {
        if (request.isCurrent()) enterprisesLoading.value = false;
    }
}

async function loadPanel<T>(name: string, path: string, params: Record<string, number>, apply: (data: T) => void) {
    const from = base.value;
    try {
        const { data } = await api.get(`${from}${path}`, { params });
        if (from !== base.value) return;
        apply(data);
        panelErrors.value = { ...panelErrors.value, [name]: '' };
    } catch (err: unknown) {
        if (from !== base.value) return;
        panelErrors.value = { ...panelErrors.value, [name]: getErrorMessage(err, '暂时不可用，请稍后重试') };
    }
}

function loadPanels() {
    usage.value = null;
    seatTrail.value = deviceTrail.value = adminTrail.value = null;
    panelErrors.value = {};
    if (!base.value) return;
    void loadPanel<SeatUsage>('usage', '/dashboard/usage', {}, data => { usage.value = data; });
    void loadPanel<{ items: SeatTrailRow[] }>('seats', '/dashboard/seat-trail', { page: 1, page_size: PANEL_SIZE }, data => { seatTrail.value = data.items || []; });
    void loadPanel<{ items: DeviceTrailRow[] }>('devices', '/dashboard/device-trail', { page: 1, page_size: PANEL_SIZE }, data => { deviceTrail.value = data.items || []; });
    void loadPanel<{ items: AdminTrailRow[] }>('admins', '/dashboard/admin-trail', { limit: PANEL_SIZE }, data => { adminTrail.value = data.items || []; });
}

watch(base, loadPanels);
watch(() => appStore.currentAppId, () => {
    if (!orgAdmin.value) void loadEnterprises();
});

onMounted(() => {
    if (orgAdmin.value) {
        loadPanels();
    } else {
        void loadEnterprises();
    }
});

// Picking another organization replaces the address entry; back still leaves the page.
function pick(id: string) {
    void router.replace({ query: { ...route.query, org: id } });
}

function openSeatRecords() {
    if (orgAdmin.value) {
        void router.push({ path: '/org-portal/enterprise', query: { tab: 'seats' } });
    } else {
        void router.push({ path: '/license/enterprises', query: { org: selectedId.value, tab: 'seats' } });
    }
}

// The whole admin trail is the operation log: the enterprise admin's own, or the owner's narrowed to this organization.
function openOperationLog() {
    if (orgAdmin.value) {
        void router.push('/org-portal/logs');
    } else {
        void router.push({ path: '/audit/logs', query: { org: selectedId.value } });
    }
}

const todayLine = computed(() => usage.value ? `今天在用 ${usage.value.in_use}/${usage.value.seat_cap} · 今天拒绝 ${usage.value.refused_today} 次` : '');
const todayShort = computed(() => usage.value ? `在用 ${usage.value.in_use}/${usage.value.seat_cap} · 拒 ${usage.value.refused_today}` : '');
const noEnterprises = computed(() => !orgAdmin.value && !enterprisesLoading.value && !enterprisesError.value && enterprises.value.length === 0);

const isHeaderPickerViewport = useMediaQuery('(min-width: 768px)');
const { hasAppHeaderActions } = useTeleportTargetAvailability();
const teleportPickerToHeader = computed(() => isHeaderPickerViewport.value && hasAppHeaderActions.value);
</script>

<template>
    <div data-testid="enterprise-dashboard" class="flex flex-1 min-h-0 flex-col gap-3 overflow-y-auto p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <template v-if="!orgAdmin">
            <Card v-if="!appStore.currentAppId" class="app-content-panel shadow-none border-muted">
                <CardContent class="p-0">
                    <ListEmptyState :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                </CardContent>
            </Card>
            <ListLoadingState v-else-if="enterprisesLoading && enterprises.length === 0" />
            <ListErrorState v-else-if="enterprisesError" title="企业暂时不可用" :message="enterprisesError" @retry="loadEnterprises" />
            <Card v-else-if="noEnterprises" class="app-content-panel shadow-none border-muted">
                <CardContent class="p-0">
                    <ListEmptyState data-testid="enterprise-dashboard-empty" :icon="Building2" message="这条线还没有企业" compact>
                        <Button variant="outline" size="sm" @click="router.push('/license/enterprises')">去企业用户</Button>
                    </ListEmptyState>
                </CardContent>
            </Card>
            <Teleport v-else to="#app-header-actions" :disabled="!teleportPickerToHeader" defer>
                <div
                    data-testid="enterprise-dashboard-picker"
                    :class="teleportPickerToHeader ? 'w-40 shrink-0' : 'w-full sm:w-56'"
                >
                    <label id="enterprise-dashboard-org-label" class="sr-only">选择企业</label>
                    <Select :model-value="selectedId" @update:model-value="value => pick(String(value))">
                        <SelectTrigger
                            data-testid="enterprise-dashboard-org-select"
                            :class="teleportPickerToHeader
                                ? 'app-control-panel h-8 w-full min-w-0 text-xs'
                                : 'app-control-panel h-9 w-full min-w-0 text-xs sm:h-8'"
                            aria-labelledby="enterprise-dashboard-org-label"
                        >
                            <Building2 class="w-3.5 h-3.5 mr-2 shrink-0 text-muted-foreground" />
                            <SelectValue placeholder="选择企业" />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem
                                v-for="item in enterprises"
                                :key="item.organization_id"
                                :value="item.organization_id"
                                class="text-xs"
                            >
                                {{ item.name }}
                            </SelectItem>
                        </SelectContent>
                    </Select>
                </div>
            </Teleport>
        </template>

        <template v-if="base">
            <Card data-testid="enterprise-panel-usage" class="app-content-panel min-w-0 shrink-0 shadow-none border-muted">
                <CardContent class="space-y-3 p-4">
                    <div class="flex items-center justify-between gap-2">
                        <h3 class="flex min-w-0 items-center gap-2 text-sm font-semibold text-foreground">
                            <BarChart3 class="h-4 w-4 shrink-0 text-primary" />
                            <span class="shrink-0">席位记录</span>
                            <span data-testid="enterprise-usage-today" class="truncate text-xs font-normal text-muted-foreground">
                                <span class="sm:hidden">{{ todayShort }}</span>
                                <span class="hidden sm:inline">{{ todayLine }}</span>
                            </span>
                        </h3>
                        <Button data-testid="enterprise-panel-usage-more" variant="ghost" size="sm" class="h-7 shrink-0 px-2 text-xs text-muted-foreground" @click="openSeatRecords">
                            更多 <ChevronRight class="ml-0.5 h-3.5 w-3.5" />
                        </Button>
                    </div>
                    <ListErrorState v-if="panelErrors.usage" title="席位记录暂时不可用" :message="panelErrors.usage" @retry="loadPanels" />
                    <ListLoadingState v-else-if="!usage" />
                    <EnterpriseUsageChart v-else :days="usage.days" />
                </CardContent>
            </Card>

            <div class="grid shrink-0 gap-3 md:gap-4 lg:grid-cols-3">
                <Card data-testid="enterprise-panel-seats" class="app-content-panel min-w-0 shadow-none border-muted">
                    <CardContent class="space-y-2 p-4">
                        <div class="flex items-center justify-between gap-2">
                            <h3 class="flex items-center gap-2 text-sm font-semibold text-foreground"><History class="h-4 w-4 text-primary" />席位轨迹</h3>
                            <Button data-testid="enterprise-panel-seats-more" variant="ghost" size="sm" class="h-7 px-2 text-xs text-muted-foreground" @click="trail.open('seats')">
                                更多 <ChevronRight class="ml-0.5 h-3.5 w-3.5" />
                            </Button>
                        </div>
                        <ListErrorState v-if="panelErrors.seats" title="席位轨迹暂时不可用" :message="panelErrors.seats" @retry="loadPanels" />
                        <ListLoadingState v-else-if="!seatTrail" />
                        <p v-else-if="seatTrail.length === 0" class="py-6 text-center text-xs text-muted-foreground">还没有记录</p>
                        <div v-else class="divide-y">
                            <div v-for="row in seatTrail" :key="row.grant_id" data-testid="enterprise-seat-trail-row" class="py-2 text-sm">
                                <p class="truncate text-foreground">{{ trailMachine(row) }}</p>
                                <p class="truncate text-xs text-muted-foreground">{{ seatTrailMeta(row) }}</p>
                            </div>
                        </div>
                    </CardContent>
                </Card>

                <Card data-testid="enterprise-panel-devices" class="app-content-panel min-w-0 shadow-none border-muted">
                    <CardContent class="space-y-2 p-4">
                        <div class="flex items-center justify-between gap-2">
                            <h3 class="flex items-center gap-2 text-sm font-semibold text-foreground"><MonitorSmartphone class="h-4 w-4 text-primary" />设备轨迹</h3>
                            <Button data-testid="enterprise-panel-devices-more" variant="ghost" size="sm" class="h-7 px-2 text-xs text-muted-foreground" @click="trail.open('devices')">
                                更多 <ChevronRight class="ml-0.5 h-3.5 w-3.5" />
                            </Button>
                        </div>
                        <ListErrorState v-if="panelErrors.devices" title="设备轨迹暂时不可用" :message="panelErrors.devices" @retry="loadPanels" />
                        <ListLoadingState v-else-if="!deviceTrail" />
                        <p v-else-if="deviceTrail.length === 0" class="py-6 text-center text-xs text-muted-foreground">还没有记录</p>
                        <div v-else class="divide-y">
                            <div v-for="row in deviceTrail" :key="row.chain_id" data-testid="enterprise-device-trail-row" class="py-2 text-sm">
                                <p class="truncate text-foreground">{{ trailMachine(row) }}</p>
                                <p class="truncate text-xs text-muted-foreground">{{ deviceTrailMeta(row) }}</p>
                            </div>
                        </div>
                    </CardContent>
                </Card>

                <Card data-testid="enterprise-panel-admins" class="app-content-panel min-w-0 shadow-none border-muted">
                    <CardContent class="space-y-2 p-4">
                        <div class="flex items-center justify-between gap-2">
                            <h3 class="flex items-center gap-2 text-sm font-semibold text-foreground"><ScrollText class="h-4 w-4 text-primary" />管理留痕</h3>
                            <Button data-testid="enterprise-panel-admins-more" variant="ghost" size="sm" class="h-7 px-2 text-xs text-muted-foreground" @click="openOperationLog">
                                更多 <ChevronRight class="ml-0.5 h-3.5 w-3.5" />
                            </Button>
                        </div>
                        <ListErrorState v-if="panelErrors.admins" title="管理留痕暂时不可用" :message="panelErrors.admins" @retry="loadPanels" />
                        <ListLoadingState v-else-if="!adminTrail" />
                        <p v-else-if="adminTrail.length === 0" class="py-6 text-center text-xs text-muted-foreground">还没有记录</p>
                        <div v-else class="divide-y">
                            <div v-for="row in adminTrail" :key="row.log_id" data-testid="enterprise-admin-trail-row" class="py-2 text-sm">
                                <p class="truncate text-foreground">{{ row.detail || row.action }}</p>
                                <p class="truncate text-xs text-muted-foreground">{{ adminTrailMeta(row) }}</p>
                            </div>
                        </div>
                    </CardContent>
                </Card>
            </div>
        </template>
    </div>

    <EnterpriseTrailDialog :kind="trailKind" :base="base" @close="trail.close" />
</template>
