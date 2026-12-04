/******************************************************************************
 *  File: frontend/src/views/dashboard/DashboardOverview.vue
 *  Description: Vue component 请求次数 for 请求次数, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { defineAsyncComponent, ref, computed, onMounted, onUnmounted, watch } from 'vue';
import { useRouter } from 'vue-router';
import api from '@/lib/axios';
import { Card, CardContent } from '@/components/ui/card';
import { Button, TooltipButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import { Label } from '@/components/ui/label';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import {
    Package, AppWindow, Loader2, Plus, Megaphone, ChevronRight,
    AlertTriangle, ArrowUp, ArrowDown, TrendingUp, Trash2, Settings, Upload, Power,
    MapPin, Users, BarChart3, ClipboardPaste, KeyRound
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import { useSafeTimers, type SafeTimeoutHandle } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { usePermission } from '@/composables/usePermission';
import { useUserStore } from '@/stores/user';
import { useAppStore } from '@/stores/app';
import ThemedTooltipText from '@/components/ThemedTooltipText.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import { getErrorMessage } from '@/utils/errors';

const DashboardEChart = defineAsyncComponent(() => import('./components/DashboardEChart.vue'));

interface GeoJsonFeature {
    properties?: {
        name?: string;
    };
    [key: string]: unknown;
}

interface GeoJsonData {
    features?: GeoJsonFeature[];
    [key: string]: unknown;
}

const router = useRouter();
const toast = useToast();
const userStore = useUserStore();
const appStore = useAppStore();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();
const dashboardOverviewScrollbarAlignment = useScrollbarContentAlignment();
const regionListScrollbarAlignment = useScrollbarContentAlignment({ paddingMode: true });

const isAgent = computed(() => userStore.user?.role === 'agent');
const apiBase = computed(() => isAgent.value ? '/agent' : '');

interface App {
    name: string;
    description: string;
    version: string;
    app_id: string;
    status: 'active' | 'inactive' | 'maintenance';
    created_at: string;
    icon?: string;
    user_count?: number;
    online_count?: number;
}

const apps = ref<App[]>([]);
const loading = ref(false);
let themeObserver: MutationObserver | null = null;
let componentActive = true;
let appsRequestSeq = 0;
let trendsRequestSeq = 0;
let regionRequestSeq = 0;
let userStatsRequestSeq = 0;
let appsRequestController: AbortController | null = null;
let trendsRequestController: AbortController | null = null;
let regionRequestController: AbortController | null = null;
let userStatsRequestController: AbortController | null = null;

const isRequestCanceled = (error: unknown, signal: AbortSignal) => signal.aborted || (error as { code?: string } | null)?.code === 'ERR_CANCELED';

const isLatestRequest = (requestSeq: number, currentSeq: number) => componentActive && requestSeq === currentSeq;

type EChartsRegisterMap = typeof import('echarts/core')['registerMap'];
let registerMapLoader: Promise<EChartsRegisterMap> | null = null;

const getRegisterMap = async () => {
    registerMapLoader ??= Promise.all([
        import('echarts/core'),
        import('echarts/lib/component/geo')
    ]).then(([core]) => {
        return core.registerMap;
    });
    return registerMapLoader;
};

const { can } = usePermission();
const canManageApps = computed(() => !isAgent.value && can('app:update'));

const fetchApps = async () => {
    if (!isAgent.value && !can('app:view')) {
        apps.value = [];
        loading.value = false;
        return;
    }
    const requestSeq = ++appsRequestSeq;
    appsRequestController?.abort();
    const requestController = new AbortController();
    appsRequestController = requestController;
    loading.value = true;
    try {
        const res = await api.get(`${apiBase.value}/apps`, { signal: requestController.signal });
        if (!isLatestRequest(requestSeq, appsRequestSeq)) return;
        apps.value = res?.data || [];
    } catch (error) {
        if (isRequestCanceled(error, requestController.signal)) return;
        if (!isLatestRequest(requestSeq, appsRequestSeq)) return;
        console.error('Failed to fetch apps', error);
    } finally {
        if (isLatestRequest(requestSeq, appsRequestSeq)) {
            loading.value = false;
        }
        if (appsRequestController === requestController) appsRequestController = null;
    }
};

onMounted(() => {
    mapThemeColors.value = getMapThemeColors();
    fetchApps();
    if (typeof MutationObserver !== 'undefined') {
        themeObserver = new MutationObserver(() => {
            mapThemeColors.value = getMapThemeColors();
        });
        themeObserver.observe(document.documentElement, {
            attributes: true,
            attributeFilter: ['class', 'style']
        });
    }
    narrowMql = window.matchMedia('(max-width: 1023px)');
    onNarrowMqlChange(narrowMql);
    narrowMql.addEventListener('change', onNarrowMqlChange);
});

onUnmounted(() => {
    appsRequestController?.abort();
    trendsRequestController?.abort();
    regionRequestController?.abort();
    userStatsRequestController?.abort();
    geoMapRequestController?.abort();
    appsRequestController = null;
    trendsRequestController = null;
    regionRequestController = null;
    userStatsRequestController = null;
    geoMapRequestController = null;
    componentActive = false;
    appsRequestSeq += 1;
    trendsRequestSeq += 1;
    regionRequestSeq += 1;
    userStatsRequestSeq += 1;
    clearBaseMapRetry();
    themeObserver?.disconnect();
    themeObserver = null;
    narrowMql?.removeEventListener('change', onNarrowMqlChange);
    narrowMql = null;
});

// 时间选择器
const periods = [
    { value: '1h', label: '1H' },
    { value: '6h', label: '6H' },
    { value: '24h', label: '24H' },
    { value: '7d', label: '7D' },
    { value: '30d', label: '30D' }
] as const;

const regionScopeOptions = [
    { value: 'domestic', label: '国内' },
    { value: 'international', label: '海外' },
] as const;

const PERIOD_STORAGE_KEY = 'dashboard_selected_period';
const selectedPeriod = ref(localStorage.getItem(PERIOD_STORAGE_KEY) || '24h');

watch(selectedPeriod, (v) => {
    localStorage.setItem(PERIOD_STORAGE_KEY, v);
});

// 应用勾选状态
const STORAGE_KEY = 'dashboard_checked_apps';

const checkedAppIds = ref<Set<string>>(new Set());

const initCheckedApps = () => {
    try {
        const saved = localStorage.getItem(STORAGE_KEY);
        if (saved) {
            const parsed = JSON.parse(saved) as string[];
            checkedAppIds.value = new Set(parsed);
            return;
        }
    } catch { /* ignore */ }
    checkedAppIds.value = new Set(apps.value.map(a => a.app_id));
};

const saveCheckedApps = () => {
    localStorage.setItem(STORAGE_KEY, JSON.stringify([...checkedAppIds.value]));
};

const toggleCheck = (appId: string) => {
    const s = new Set(checkedAppIds.value);
    if (s.has(appId)) {
        s.delete(appId);
    } else {
        s.add(appId);
    }
    checkedAppIds.value = s;
    saveCheckedApps();
};

// 应用状态切换
// Disabling drops every online session of the line, so it needs a confirmation;
// enabling only restores service and switches immediately.
const disableTarget = ref<App | null>(null);
const disablingApp = ref(false);

const DISABLE_NOTICE = '在线用户立即掉线，启用前无法登录';

const enableApp = async (app: App) => {
    const oldStatus = app.status;
    app.status = 'active';
    try {
        await api.put(`/apps/${app.app_id}/status`, { status: 'active' });
        toast.enabled(`${app.name}已启用`);
    } catch (err: unknown) {
        app.status = oldStatus;
        toast.error(getErrorMessage(err, '状态切换失败'));
    }
};

const toggleAppStatus = (app: App) => {
    if (app.status === 'active') {
        disableTarget.value = app;
        return;
    }
    void enableApp(app);
};

const closeDisableDialog = (open: boolean) => {
    if (open || disablingApp.value) return;
    disableTarget.value = null;
};

const confirmDisableApp = async () => {
    const app = disableTarget.value;
    if (!app || disablingApp.value) return;
    disablingApp.value = true;
    try {
        await api.put(`/apps/${app.app_id}/status`, { status: 'inactive' });
        app.status = 'inactive';
        toast.disabled(`${app.name}已禁用`);
        disableTarget.value = null;
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '状态切换失败'));
    } finally {
        disablingApp.value = false;
    }
};

// 图标上传
const iconFileInput = ref<HTMLInputElement | null>(null);
const uploadingIconAppId = ref<string | null>(null);

const triggerIconUpload = (app: App) => {
    if (!manageMode.value) return;
    uploadingIconAppId.value = app.app_id;
    iconFileInput.value?.click();
};

const handleIconUpload = async (event: Event) => {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    if (!file || !uploadingIconAppId.value) return;

    const validTypes = ['image/svg+xml', 'image/png', 'image/jpeg'];
    if (!validTypes.includes(file.type)) {
        toast.error('仅支持 SVG/PNG/JPG 格式');
        input.value = '';
        return;
    }
    if (file.size > 512 * 1024) {
        toast.error('图标文件不能超过 512KB');
        input.value = '';
        return;
    }

    const reader = new FileReader();
    reader.onload = async () => {
        const dataUrl = reader.result as string;
        try {
            await api.put(`/apps/${uploadingIconAppId.value}`, { icon: dataUrl });
            const app = apps.value.find(a => a.app_id === uploadingIconAppId.value);
            if (app) app.icon = dataUrl;
            toast.success('图标已更新');
        } catch {
            toast.error('图标上传失败');
        }
        uploadingIconAppId.value = null;
    };
    reader.readAsDataURL(file);
    input.value = '';
};

watch(() => apps.value, (newApps) => {
    if (newApps.length > 0 && checkedAppIds.value.size === 0) {
        const saved = localStorage.getItem(STORAGE_KEY);
        if (!saved) {
            checkedAppIds.value = new Set(newApps.map(a => a.app_id));
            saveCheckedApps();
        }
    }
}, { immediate: true });

watch(() => apps.value, () => {
    if (apps.value.length > 0) {
        initCheckedApps();
    }
}, { once: true });

// 趋势数据
interface TrendPoint {
    time: string;
    requests: number;
    users: number;
    ips: number;
}

const trendPoints = ref<TrendPoint[]>([]);
const trendLoading = ref(false);
const hasTrendPoints = computed(() => trendPoints.value.length > 0);

const checkedAppIdsArray = computed(() => [...checkedAppIds.value].filter(id => apps.value.some(a => a.app_id === id)));

const fetchTrends = async () => {
    if (checkedAppIdsArray.value.length === 0) {
        trendsRequestController?.abort();
        trendsRequestController = null;
        trendsRequestSeq += 1;
        trendPoints.value = [];
        trendLoading.value = false;
        return;
    }
    const requestSeq = ++trendsRequestSeq;
    trendsRequestController?.abort();
    const requestController = new AbortController();
    trendsRequestController = requestController;
    trendLoading.value = true;
    try {
        const res = await api.get(`${apiBase.value}/dashboard/trends`, {
            signal: requestController.signal,
            params: {
                app_ids: checkedAppIdsArray.value.join(','),
                period: selectedPeriod.value
            }
        });
        if (!isLatestRequest(requestSeq, trendsRequestSeq)) return;
        const pts = res?.data?.points || [];
        trendPoints.value = pts;
    } catch (error) {
        if (isRequestCanceled(error, requestController.signal)) return;
        if (!isLatestRequest(requestSeq, trendsRequestSeq)) return;
        console.error('Failed to fetch trends', error);
        trendPoints.value = [];
    } finally {
        if (isLatestRequest(requestSeq, trendsRequestSeq)) {
            trendLoading.value = false;
        }
        if (trendsRequestController === requestController) trendsRequestController = null;
    }
};

let trendDebounceTimer: SafeTimeoutHandle | null = null;

const debouncedFetchTrends = () => {
    clearSafeTimeout(trendDebounceTimer);
    trendDebounceTimer = setSafeTimeout(fetchTrends, 200);
};

watch([selectedPeriod, checkedAppIdsArray], debouncedFetchTrends, { immediate: true });

// ECharts 配置
const formatTimeLabel = (time: string) => {
    const d = new Date(time);
    if (selectedPeriod.value === '7d' || selectedPeriod.value === '30d') {
        return `${(d.getMonth() + 1).toString().padStart(2, '0')}-${d.getDate().toString().padStart(2, '0')}`;
    }
    return `${d.getHours().toString().padStart(2, '0')}:${d.getMinutes().toString().padStart(2, '0')}`;
};

const chartOption = computed(() => ({
    tooltip: {
        trigger: 'axis',
        backgroundColor: 'hsl(var(--popover))',
        borderColor: 'hsl(var(--border))',
        textStyle: { color: 'hsl(var(--popover-foreground))', fontSize: 12 }
    },
    legend: {
        data: ['请求次数', '请求人数', '请求IP'],
        bottom: 0,
        textStyle: { color: 'hsl(var(--muted-foreground))', fontSize: 12 },
        icon: 'roundRect',
        itemWidth: 12,
        itemHeight: 3
    },
    grid: { left: 10, right: 16, top: 10, bottom: 36, outerBoundsMode: 'same', outerBoundsContain: 'axisLabel' },
    xAxis: {
        type: 'category',
        data: trendPoints.value.map(p => formatTimeLabel(p.time)),
        boundaryGap: false,
        axisLine: { lineStyle: { color: 'hsl(var(--border))' } },
        axisLabel: { color: 'hsl(var(--muted-foreground))', fontSize: 10 },
        axisTick: { show: false }
    },
    yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: 'hsl(var(--border))', type: 'dashed' } },
        axisLabel: { color: 'hsl(var(--muted-foreground))', fontSize: 10 }
    },
    series: [
        {
            name: '请求次数',
            type: 'line',
            data: trendPoints.value.map(p => p.requests),
            smooth: true,
            showSymbol: false,
            lineStyle: { width: 2, color: '#3b82f6' },
            itemStyle: { color: '#3b82f6' },
            areaStyle: { color: 'rgba(59, 130, 246, 0.08)' }
        },
        {
            name: '请求人数',
            type: 'line',
            data: trendPoints.value.map(p => p.users),
            smooth: true,
            showSymbol: false,
            lineStyle: { width: 2, color: '#22c55e' },
            itemStyle: { color: '#22c55e' },
            areaStyle: { color: 'rgba(34, 197, 94, 0.08)' }
        },
        {
            name: '请求IP',
            type: 'line',
            data: trendPoints.value.map(p => p.ips),
            smooth: true,
            showSymbol: false,
            lineStyle: { width: 2, color: '#f97316' },
            itemStyle: { color: '#f97316' },
            areaStyle: { color: 'rgba(249, 115, 22, 0.08)' }
        }
    ]
}));

// === 三卡片数据 ===

interface RegionItem {
    name: string;
    count: number;
    percent: number;
}

interface RegionDistribution {
    regions: RegionItem[];
    total: number;
}

interface UserStats {
    total_users: number;
    active_users: number;
    new_users: number;
    online_users: number;
}

const regionScope = ref<'domestic' | 'international'>('domestic');
const regionData = ref<RegionDistribution>({ regions: [], total: 0 });
const regionLoading = ref(false);

const userStats = ref<UserStats>({ total_users: 0, active_users: 0, new_users: 0, online_users: 0 });
const userStatsLoading = ref(false);

const fetchRegionDistribution = async () => {
    if (checkedAppIdsArray.value.length === 0) {
        regionRequestController?.abort();
        regionRequestController = null;
        regionRequestSeq += 1;
        regionData.value = { regions: [], total: 0 };
        regionLoading.value = false;
        return;
    }
    const requestSeq = ++regionRequestSeq;
    regionRequestController?.abort();
    const requestController = new AbortController();
    regionRequestController = requestController;
    regionLoading.value = true;
    try {
        const res = await api.get(`${apiBase.value}/dashboard/region-distribution`, {
            signal: requestController.signal,
            params: {
                app_ids: checkedAppIdsArray.value.join(','),
                period: selectedPeriod.value,
                scope: regionScope.value,
                ...(selectedProvince.value ? { province: selectedProvince.value } : {})
            }
        });
        if (!isLatestRequest(requestSeq, regionRequestSeq)) return;
        const rd = res?.data?.regions ? res.data : { regions: [], total: 0 };
        regionData.value = rd;
        loadCurrentMapWhenNeeded();
    } catch (error) {
        if (isRequestCanceled(error, requestController.signal)) return;
        if (!isLatestRequest(requestSeq, regionRequestSeq)) return;
        regionData.value = { regions: [], total: 0 };
    } finally {
        if (isLatestRequest(requestSeq, regionRequestSeq)) {
            regionLoading.value = false;
        }
        if (regionRequestController === requestController) regionRequestController = null;
    }
};

const fetchUserStats = async () => {
    if (checkedAppIdsArray.value.length === 0) {
        userStatsRequestController?.abort();
        userStatsRequestController = null;
        userStatsRequestSeq += 1;
        userStats.value = { total_users: 0, active_users: 0, new_users: 0, online_users: 0 };
        userStatsLoading.value = false;
        return;
    }
    const requestSeq = ++userStatsRequestSeq;
    userStatsRequestController?.abort();
    const requestController = new AbortController();
    userStatsRequestController = requestController;
    userStatsLoading.value = true;
    try {
        const res = await api.get(`${apiBase.value}/dashboard/user-stats`, {
            signal: requestController.signal,
            params: {
                app_ids: checkedAppIdsArray.value.join(','),
                period: selectedPeriod.value
            }
        });
        if (!isLatestRequest(requestSeq, userStatsRequestSeq)) return;
        const d = res?.data;
        const us = {
            total_users: d?.total_users ?? 0,
            active_users: d?.active_users ?? 0,
            new_users: d?.new_users ?? 0,
            online_users: d?.online_users ?? 0
        };
        userStats.value = us;
    } catch (error) {
        if (isRequestCanceled(error, requestController.signal)) return;
        if (!isLatestRequest(requestSeq, userStatsRequestSeq)) return;
        userStats.value = { total_users: 0, active_users: 0, new_users: 0, online_users: 0 };
    } finally {
        if (isLatestRequest(requestSeq, userStatsRequestSeq)) {
            userStatsLoading.value = false;
        }
        if (userStatsRequestController === requestController) userStatsRequestController = null;
    }
};

// Online people are listed by the session monitor; offline ones have no session to list, so their
// shortcut opens the user profiles instead.
type DashboardUserTarget = 'online' | 'offline';

const openSessionMonitor = (target: DashboardUserTarget) => {
    const selectedIds = checkedAppIdsArray.value;
    const firstSelectedId = selectedIds[0];
    if (firstSelectedId && (!appStore.currentAppId || !selectedIds.includes(appStore.currentAppId))) {
        appStore.setCurrentApp(firstSelectedId);
    }
    router.push({ path: target === 'online' ? '/license/monitor' : '/license/users' });
};

let cardsDebounceTimer: SafeTimeoutHandle | null = null;

const debouncedFetchCards = () => {
    clearSafeTimeout(cardsDebounceTimer);
    cardsDebounceTimer = setSafeTimeout(() => {
        fetchRegionDistribution();
        fetchUserStats();
    }, 250);
};

watch([selectedPeriod, checkedAppIdsArray], debouncedFetchCards, { immediate: true });
watch(regionScope, () => {
    selectedProvince.value = null;
    fetchRegionDistribution();
    void loadCurrentMapWhenNeeded();
});

// === 地图 ===
const registeredMapNames = new Set<string>();
const provinceCityNameCache = new Map<string, string[]>();
const mapLoading = ref(false);
const mapReady = ref(false);
const selectedProvince = ref<string | null>(null);
let chinaMapLoadPromise: Promise<boolean> | null = null;
let geoMapRequestController: AbortController | null = null;
const BASE_MAP_RETRY_DELAY_MS = 1000;
const BASE_MAP_MAX_RETRIES = 3;
let baseMapRetryTimer: SafeTimeoutHandle | null = null;
let baseMapRetryKey = '';
let baseMapRetryAttempts = 0;

// Responsive map zoom for narrow viewports
const isNarrowViewport = ref(false);
let narrowMql: MediaQueryList | null = null;

const onNarrowMqlChange = (e: MediaQueryListEvent | MediaQueryList) => {
    isNarrowViewport.value = e.matches;
};

const provinceAdcodes: Record<string, number> = {
    '北京市': 110000, '天津市': 120000, '河北省': 130000, '山西省': 140000,
    '内蒙古自治区': 150000, '辽宁省': 210000, '吉林省': 220000, '黑龙江省': 230000,
    '上海市': 310000, '江苏省': 320000, '浙江省': 330000, '安徽省': 340000,
    '福建省': 350000, '江西省': 360000, '山东省': 370000, '河南省': 410000,
    '湖北省': 420000, '湖南省': 430000, '广东省': 440000, '广西壮族自治区': 450000,
    '海南省': 460000, '重庆市': 500000, '四川省': 510000, '贵州省': 520000,
    '云南省': 530000, '西藏自治区': 540000, '陕西省': 610000, '甘肃省': 620000,
    '青海省': 630000, '宁夏回族自治区': 640000, '新疆维吾尔自治区': 650000,
    '台湾省': 710000, '香港特别行政区': 810000, '澳门特别行政区': 820000,
};

interface GeoMapParams {
    adcode?: number;
    full?: boolean;
    world?: boolean;
}

const isGeoMapRequestActive = (requestController: AbortController) =>
    componentActive && !requestController.signal.aborted;

const getGeoMapErrorStatus = (error: unknown) =>
    (error as { status?: number; response?: { status?: number } })?.status
    ?? (error as { response?: { status?: number } })?.response?.status;

const shouldRetryGeoMapRequest = (
    error: unknown,
    requestController: AbortController,
    attempt: number,
    retries: number,
) => isGeoMapRequestActive(requestController)
    && !isRequestCanceled(error, requestController.signal)
    && getGeoMapErrorStatus(error) !== 404
    && attempt < retries;

const fetchGeoJSONWithRetry = async (
    params: GeoMapParams,
    retries: number,
    requestController: AbortController,
): Promise<GeoJsonData | null> => {
    for (let attempt = 0; attempt <= retries; attempt++) {
        if (!isGeoMapRequestActive(requestController)) return null;
        try {
            const res = await api.get(`${apiBase.value}/dashboard/geo-map`, {
                params,
                signal: requestController.signal,
            });
            return isGeoMapRequestActive(requestController) ? res.data as GeoJsonData : null;
        } catch (error) {
            if (!shouldRetryGeoMapRequest(error, requestController, attempt, retries)) return null;
            await new Promise(resolve => setTimeout(resolve, 500));
        }
    }
    return null;
};

const fetchGeoJSON = async (params: GeoMapParams, retries = 2): Promise<GeoJsonData | null> => {
    if (!componentActive) return null;
    geoMapRequestController?.abort();
    const requestController = new AbortController();
    geoMapRequestController = requestController;
    try {
        return await fetchGeoJSONWithRetry(params, retries, requestController);
    } finally {
        if (geoMapRequestController === requestController) geoMapRequestController = null;
    }
};

const featureNames = (data: GeoJsonData): string[] =>
    (data.features || [])
        .map(f => f.properties?.name)
        .filter((name: string | undefined): name is string => !!name);

const loadMap = async (name: string, adcode: number, full = false) => {
    if (!componentActive) return false;
    if (registeredMapNames.has(name)) return true;
    const data = await fetchGeoJSON({ adcode, full });
    if (!data || !componentActive) return false;
    const registerMap = await getRegisterMap();
    if (!componentActive) return false;
    registerMap(name, data as unknown as Parameters<EChartsRegisterMap>[1]);
    registeredMapNames.add(name);
    if (name.startsWith('province_')) {
        const cities = featureNames(data);
        if (cities.length > 0) {
            provinceCityNameCache.set(name, cities);
        }
    }
    return true;
};

const worldMapReady = ref(false);
let worldMapLoadPromise: Promise<boolean> | null = null;

const cnToEnCountry: Record<string, string> = {
    '中国': 'China', '美国': 'United States', '日本': 'Japan', '韩国': 'Korea',
    '朝鲜': 'Dem. Rep. Korea', '新加坡': 'Singapore', '德国': 'Germany', '英国': 'United Kingdom',
    '加拿大': 'Canada', '澳大利亚': 'Australia', '法国': 'France', '俄罗斯': 'Russia',
    '巴西': 'Brazil', '印度': 'India', '泰国': 'Thailand', '越南': 'Vietnam',
    '马来西亚': 'Malaysia', '印度尼西亚': 'Indonesia', '菲律宾': 'Philippines',
    '荷兰': 'Netherlands', '瑞典': 'Sweden', '瑞士': 'Switzerland', '意大利': 'Italy',
    '西班牙': 'Spain', '墨西哥': 'Mexico', '阿根廷': 'Argentina', '智利': 'Chile',
    '哥伦比亚': 'Colombia', '秘鲁': 'Peru', '委内瑞拉': 'Venezuela', '古巴': 'Cuba',
    '南非': 'South Africa', '埃及': 'Egypt', '尼日利亚': 'Nigeria', '肯尼亚': 'Kenya',
    '摩洛哥': 'Morocco', '阿尔及利亚': 'Algeria', '埃塞俄比亚': 'Ethiopia',
    '坦桑尼亚': 'Tanzania', '土耳其': 'Turkey', '伊朗': 'Iran', '伊拉克': 'Iraq',
    '沙特阿拉伯': 'Saudi Arabia', '阿联酋': 'United Arab Emirates', '以色列': 'Israel',
    '巴基斯坦': 'Pakistan', '孟加拉国': 'Bangladesh', '斯里兰卡': 'Sri Lanka',
    '缅甸': 'Myanmar', '柬埔寨': 'Cambodia', '老挝': 'Lao PDR', '蒙古': 'Mongolia',
    '尼泊尔': 'Nepal', '阿富汗': 'Afghanistan', '波兰': 'Poland', '乌克兰': 'Ukraine',
    '罗马尼亚': 'Romania', '捷克': 'Czech Rep.', '匈牙利': 'Hungary', '奥地利': 'Austria',
    '比利时': 'Belgium', '丹麦': 'Denmark', '芬兰': 'Finland', '挪威': 'Norway',
    '爱尔兰': 'Ireland', '葡萄牙': 'Portugal', '希腊': 'Greece', '保加利亚': 'Bulgaria',
    '塞尔维亚': 'Serbia', '克罗地亚': 'Croatia', '斯洛伐克': 'Slovakia',
    '斯洛文尼亚': 'Slovenia', '白俄罗斯': 'Belarus', '立陶宛': 'Lithuania',
    '拉脱维亚': 'Latvia', '爱沙尼亚': 'Estonia', '冰岛': 'Iceland', '卢森堡': 'Luxembourg',
    '新西兰': 'New Zealand', '巴布亚新几内亚': 'Papua New Guinea',
    '哈萨克斯坦': 'Kazakhstan', '乌兹别克斯坦': 'Uzbekistan', '吉尔吉斯斯坦': 'Kyrgyzstan',
    '塔吉克斯坦': 'Tajikistan', '土库曼斯坦': 'Turkmenistan',
    '格鲁吉亚': 'Georgia', '亚美尼亚': 'Armenia', '阿塞拜疆': 'Azerbaijan',
    '约旦': 'Jordan', '黎巴嫩': 'Lebanon', '叙利亚': 'Syria', '也门': 'Yemen',
    '阿曼': 'Oman', '卡塔尔': 'Qatar', '科威特': 'Kuwait', '巴林': 'Bahrain',
    '利比亚': 'Libya', '突尼斯': 'Tunisia', '苏丹': 'Sudan', '南苏丹': 'S. Sudan',
    '刚果(金)': 'Dem. Rep. Congo', '刚果(布)': 'Congo',
    '安哥拉': 'Angola', '莫桑比克': 'Mozambique', '加纳': 'Ghana', '喀麦隆': 'Cameroon',
    '乌干达': 'Uganda', '马达加斯加': 'Madagascar', '塞内加尔': 'Senegal',
    '阿尔巴尼亚': 'Albania', '波黑': 'Bosnia and Herz.', '黑山': 'Montenegro',
    '北马其顿': 'Macedonia', '摩尔多瓦': 'Moldova', '塞浦路斯': 'Cyprus',
    '马耳他': 'Malta', '列支敦士登': 'Liechtenstein', '安道尔': 'Andorra',
    '巴哈马': 'Bahamas', '巴巴多斯': 'Barbados', '牙买加': 'Jamaica',
    '特立尼达和多巴哥': 'Trinidad and Tobago', '多米尼加': 'Dominican Rep.',
    '哥斯达黎加': 'Costa Rica', '巴拿马': 'Panama', '危地马拉': 'Guatemala',
    '洪都拉斯': 'Honduras', '萨尔瓦多': 'El Salvador', '尼加拉瓜': 'Nicaragua',
    '伯利兹': 'Belize', '海地': 'Haiti', '圭亚那': 'Guyana', '苏里南': 'Suriname',
    '厄瓜多尔': 'Ecuador', '玻利维亚': 'Bolivia', '巴拉圭': 'Paraguay', '乌拉圭': 'Uruguay',
    '不丹': 'Bhutan', '文莱': 'Brunei', '东帝汶': 'Timor-Leste', '斐济': 'Fiji',
    '所罗门群岛': 'Solomon Is.', '瓦努阿图': 'Vanuatu', '萨摩亚': 'Samoa', '汤加': 'Tonga',
    '博茨瓦纳': 'Botswana', '纳米比亚': 'Namibia', '津巴布韦': 'Zimbabwe',
    '赞比亚': 'Zambia', '马拉维': 'Malawi', '卢旺达': 'Rwanda', '布隆迪': 'Burundi',
    '索马里': 'Somalia', '厄立特里亚': 'Eritrea', '吉布提': 'Djibouti',
    '毛里塔尼亚': 'Mauritania', '马里': 'Mali', '尼日尔': 'Niger', '乍得': 'Chad',
    '布基纳法索': 'Burkina Faso', '几内亚': 'Guinea', '几内亚比绍': 'Guinea-Bissau',
    '塞拉利昂': 'Sierra Leone', '利比里亚': 'Liberia', '多哥': 'Togo', '贝宁': 'Benin',
    '加蓬': 'Gabon', '赤道几内亚': 'Eq. Guinea', '中非': 'Central African Rep.',
    '科特迪瓦': "Côte d'Ivoire", '冈比亚': 'Gambia', '莱索托': 'Lesotho',
    '斯威士兰': 'Swaziland', '毛里求斯': 'Mauritius', '佛得角': 'Cape Verde',
    '塞舌尔': 'Seychelles', '科摩罗': 'Comoros',
    '巴勒斯坦': 'Palestine', '格陵兰': 'Greenland', '波多黎各': 'Puerto Rico',
    '新喀里多尼亚': 'New Caledonia', '西撒哈拉': 'W. Sahara',
};

const enToCnCountry: Record<string, string> = Object.fromEntries(
    Object.entries(cnToEnCountry).map(([cn, en]) => [en, cn])
);

const loadWorldMap = async () => {
    if (!componentActive) return false;
    if (registeredMapNames.has('world')) {
        worldMapReady.value = true;
        return true;
    }
    if (worldMapLoadPromise) return worldMapLoadPromise;
    mapLoading.value = true;
    worldMapLoadPromise = (async () => {
        try {
            const data = await fetchGeoJSON({ world: true });
            if (!data || !componentActive) return false;
            const registerMap = await getRegisterMap();
            if (!componentActive) return false;
            registerMap('world', data as unknown as Parameters<EChartsRegisterMap>[1]);
            registeredMapNames.add('world');
            worldMapReady.value = true;
            return true;
        } catch {
            return false;
        }
    })();
    try {
        return await worldMapLoadPromise;
    } finally {
        worldMapLoadPromise = null;
        if (componentActive) mapLoading.value = false;
    }
};

const resolveHSL = (cssVar: string, fallback: string): string => {
    try {
        const val = getComputedStyle(document.documentElement).getPropertyValue(cssVar).trim();
        if (!val) return fallback;
        const parts = val.split(/\s+/);
        return parts.length >= 3 ? `hsl(${parts[0]}, ${parts[1]}, ${parts[2]})` : fallback;
    } catch { return fallback; }
};

interface MapThemeColors {
    tooltipBackground: string;
    border: string;
    tooltipText: string;
    mutedText: string;
    muted: string;
    visualMapPrimary: string;
    emphasisPrimary: string;
}

const mapThemeColors = ref<MapThemeColors>({
    tooltipBackground: '#ffffff',
    border: '#cbd5e1',
    tooltipText: '#0f172a',
    mutedText: '#64748b',
    muted: '#e2e8f0',
    visualMapPrimary: '#3b82f6',
    emphasisPrimary: '#60a5fa'
});

const getMapThemeColors = (): MapThemeColors => ({
    tooltipBackground: resolveHSL('--popover', '#ffffff'),
    border: resolveHSL('--border', '#cbd5e1'),
    tooltipText: resolveHSL('--popover-foreground', '#0f172a'),
    mutedText: resolveHSL('--muted-foreground', '#64748b'),
    muted: resolveHSL('--muted', '#e2e8f0'),
    visualMapPrimary: resolveHSL('--primary', '#3b82f6'),
    emphasisPrimary: resolveHSL('--primary', '#60a5fa')
});

const normalizePlaceName = (value: string) => value.trim().replace(/(维吾尔自治区|壮族自治区|回族自治区|特别行政区|自治区|省|市|地区|盟)$/u, '');

const currentMapName = computed(() => {
    if (regionScope.value === 'international') return 'world';
    if (!selectedProvince.value) return 'china';
    const adcode = provinceAdcodes[selectedProvince.value];
    return adcode ? `province_${adcode}` : 'china';
});

const mapDisplayData = computed(() => displayRegions.value.map(region => ({
    name: regionScope.value === 'international'
        ? (cnToEnCountry[region.name] || region.name)
        : region.name,
    value: region.count,
})));

const mapSeriesView = () => {
    const view: Record<string, unknown> = {};
    if (regionScope.value === 'domestic' && !selectedProvince.value) {
        view.zoom = isNarrowViewport.value ? 1.2 : 1.6;
        view.center = [105, 36];
    }
    if (regionScope.value === 'international') {
        view.nameMap = enToCnCountry;
    }
    return view;
};

const mapChartOption = computed(() => {
    const themeColors = mapThemeColors.value;
    const regions = displayRegions.value;
    const maxVal = Math.max(...regions.map(r => r.count), 1);

    return {
        tooltip: {
            trigger: 'item',
            backgroundColor: themeColors.tooltipBackground,
            borderColor: themeColors.border,
            textStyle: { color: themeColors.tooltipText, fontSize: 12 },
            formatter: (p: { name: string; value?: number }) =>
                `${p.name}: ${(p.value || 0).toLocaleString()}`
        },
        visualMap: {
            min: 0,
            max: maxVal,
            left: 4,
            bottom: 4,
            text: ['高', '低'],
            textStyle: { color: themeColors.mutedText, fontSize: 9 },
            inRange: { color: [themeColors.muted, themeColors.visualMapPrimary] },
            itemWidth: 8,
            itemHeight: 50
        },
        series: [{
            type: 'map',
            map: currentMapName.value,
            roam: false,
            ...mapSeriesView(),
            label: { show: false },
            emphasis: {
                label: { show: true, fontSize: 10, color: '#fff' },
                itemStyle: { areaColor: themeColors.emphasisPrimary }
            },
            itemStyle: {
                borderColor: themeColors.border,
                borderWidth: 0.5,
                areaColor: themeColors.muted
            },
            select: { disabled: true },
            data: mapDisplayData.value,
        }]
    };
});

const provinceCityRegions = computed(() => {
    if (!selectedProvince.value) return null;
    const mapName = currentMapName.value;
    const cities = provinceCityNameCache.get(mapName);
    if (!cities || cities.length === 0) return null;
    const countByCity = new Map(
        (regionData.value.regions || []).map(region => [normalizePlaceName(region.name), region])
    );
    return cities.map(name => {
        const region = countByCity.get(normalizePlaceName(name));
        return region ? { ...region, name } : { name, count: 0, percent: 0 };
    });
});

const displayRegions = computed(() => {
    if (selectedProvince.value && provinceCityRegions.value) return provinceCityRegions.value;
    return regionData.value.regions || [];
});

const loadProvinceMap = async (name: string) => {
    if (!componentActive || regionScope.value === 'international' || selectedProvince.value) {
        return;
    }

    const adcode = provinceAdcodes[name];
    if (!adcode) {
        return;
    }

    const mapName = `province_${adcode}`;
    mapLoading.value = true;
    try {
        const loaded = await loadMap(mapName, adcode, true) || await loadMap(mapName, adcode, false);
        if (loaded) {
            selectedProvince.value = name;
            await fetchRegionDistribution();
        }
    } finally {
        if (componentActive) {
            mapLoading.value = false;
        }
    }
};

const resetProvince = () => {
    selectedProvince.value = null;
    void fetchRegionDistribution();
};

const handleRegionClick = async (name: string) => {
    await loadProvinceMap(name);
};

const handleMapClick = async (params: { seriesType?: string; name?: string }) => {
    if (params.seriesType === 'map' && params.name) {
        await loadProvinceMap(params.name);
    }
};

const initChinaMap = async () => {
    if (!componentActive) return false;
    if (registeredMapNames.has('china')) { mapReady.value = true; return true; }
    if (chinaMapLoadPromise) return chinaMapLoadPromise;
    mapLoading.value = true;
    chinaMapLoadPromise = (async () => {
        const data = await fetchGeoJSON({ adcode: 100000, full: true });
        if (!data || !componentActive) {
            if (componentActive) mapReady.value = false;
            return false;
        }
        if (data.features) {
            data.features = data.features.filter(f =>
                f.properties?.name !== '南海诸岛'
            );
        }
        const registerMap = await getRegisterMap();
        if (!componentActive) return false;
        registerMap('china', data as unknown as Parameters<EChartsRegisterMap>[1]);
        registeredMapNames.add('china');
        mapReady.value = true;
        return true;
    })();
    try {
        return await chinaMapLoadPromise;
    } catch {
        if (componentActive) mapReady.value = false;
        return false;
    } finally {
        chinaMapLoadPromise = null;
        if (componentActive) mapLoading.value = false;
    }
};

const shouldLoadBaseMap = computed(() => checkedAppIdsArray.value.length > 0);

function currentBaseMapKey() {
    return regionScope.value === 'international' ? 'world' : 'china';
}

function currentBaseMapReady() {
    return regionScope.value === 'international' ? worldMapReady.value : mapReady.value;
}

function clearBaseMapRetry() {
    clearSafeTimeout(baseMapRetryTimer);
    baseMapRetryTimer = null;
}

function scheduleBaseMapRetry(key: string) {
    if (!componentActive || !shouldLoadBaseMap.value || currentBaseMapKey() !== key || currentBaseMapReady()) return;
    if (baseMapRetryKey !== key) {
        baseMapRetryKey = key;
        baseMapRetryAttempts = 0;
    }
    if (baseMapRetryAttempts >= BASE_MAP_MAX_RETRIES) return;

    baseMapRetryAttempts += 1;
    clearBaseMapRetry();
    baseMapRetryTimer = setSafeTimeout(() => {
        baseMapRetryTimer = null;
        if (!componentActive || !shouldLoadBaseMap.value || currentBaseMapKey() !== key || currentBaseMapReady()) return;
        void loadCurrentMapWhenNeeded();
    }, BASE_MAP_RETRY_DELAY_MS * baseMapRetryAttempts);
}

async function loadCurrentMapWhenNeeded() {
    clearBaseMapRetry();
    if (!componentActive || !shouldLoadBaseMap.value) return;
    const key = currentBaseMapKey();
    const loaded = regionScope.value === 'international'
        ? await loadWorldMap()
        : await initChinaMap();
    if (!componentActive) return;
    if (loaded) {
        baseMapRetryKey = key;
        baseMapRetryAttempts = 0;
        return;
    }
    scheduleBaseMapRetry(key);
}

watch(shouldLoadBaseMap, loadCurrentMapWhenNeeded, { immediate: true });

// The store notice page follows the line selector, so it opens on this line.
const openStoreNotice = (appId: string) => {
    appStore.setCurrentApp(appId);
    void router.push('/market/notice');
};

// 排序
const moveApp = async (index: number, direction: 'up' | 'down') => {
    const targetIndex = direction === 'up' ? index - 1 : index + 1;
    if (targetIndex < 0 || targetIndex >= apps.value.length) return;

    const newApps = [...apps.value];
    const temp = newApps[index]!;
    newApps[index] = newApps[targetIndex]!;
    newApps[targetIndex] = temp;
    apps.value = newApps;

    try {
        const orders = newApps.map((app, idx) => ({ id: app.app_id, sort_order: idx }));
        await api.post('apps/sort', { orders });
        toast.success('排序已保存');
    } catch {
        toast.error('保存排序失败');
        await fetchApps();
    }
};

// 创建应用
const isCreateDialogOpen = ref(false);
const creating = ref(false);
const createSuccess = ref(false);
const newAppForm = ref({ name: '', description: '' });
// 应用描述为可选字段，默认折叠，需要时展开
const showAppDescription = ref(false);
const createPrereleaseVersion = ref(true);
const createPrereleaseVersionTooltip = computed(() =>
    createPrereleaseVersion.value ? '自动发布 0.0.1 预发版本' : '不自动发布 0.0.1 预发版本'
);
const nameInputShake = ref(false);

const handleCreateApp = async () => {
    if (!newAppForm.value.name.trim()) {
        nameInputShake.value = true;
        setSafeTimeout(() => nameInputShake.value = false, 500);
        return;
    }
    creating.value = true;
    try {
        const res = await api.post<{ app_id?: string }>('apps', newAppForm.value);
        const createdAppID = res.data?.app_id;
        if (createPrereleaseVersion.value && createdAppID) {
            try {
                await api.post(`/apps/${createdAppID}/versions`, {
                    version_number: '0.0.1',
                    version_code: 1,
                    platform: 'all',
                    title: '预发版本',
                    notes: '创建应用时自动发布的预发版本'
                });
            } catch (error: unknown) {
                toast.error(getErrorMessage(error, '应用已创建，预发版本发布失败'));
            }
        }
        createSuccess.value = true;
        setSafeTimeout(() => {
            isCreateDialogOpen.value = false;
            setSafeTimeout(() => {
                createSuccess.value = false;
                newAppForm.value = { name: '', description: '' };
                createPrereleaseVersion.value = true;
            }, 300);
        }, 600);
        toast.success('应用创建成功');
        await fetchApps();
        await appStore.refreshApps();
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '创建失败'));
    } finally {
        creating.value = false;
    }
};

// 删除应用
const manageMode = ref(false);
const deleting = ref(false);
// The delete dialog is mounted only while a target exists (same pattern as the disable dialog).
const appToDelete = ref<App | null>(null);
const deleteConfirmInput = ref('');
const DELETE_NOTICE = '授权与用户数据一并清除，不可恢复';

const confirmDeleteApp = (app: App) => {
    appToDelete.value = app;
    deleteConfirmInput.value = '';
};

const resetDeleteDialogState = () => {
    appToDelete.value = null;
    deleteConfirmInput.value = '';
    deleting.value = false;
};

const closeDeleteDialog = (open: boolean) => {
    if (open || deleting.value) return;
    resetDeleteDialogState();
};

const handleDeleteApp = async () => {
    const target = appToDelete.value;
    if (!target || deleting.value || deleteConfirmInput.value !== target.name) return;
    deleting.value = true;
    try {
        await api.delete(`/apps/${target.app_id}`);
        const deletedAppId = target.app_id;
        apps.value = apps.value.filter(a => a.app_id !== deletedAppId);
        appStore.removeApp(deletedAppId);
        const s = new Set(checkedAppIds.value);
        s.delete(deletedAppId);
        checkedAppIds.value = s;
        saveCheckedApps();
        toast.deleted('应用已删除');
        resetDeleteDialogState();
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '删除失败'));
    } finally {
        deleting.value = false;
    }
};
</script>

<template>
    <div data-testid="dashboard-overview-page" class="flex flex-1 min-h-0 flex-col overflow-hidden p-3 md:p-4 animate-in fade-in duration-300">
        <div
            :ref="dashboardOverviewScrollbarAlignment.setScrollContainer"
            data-testid="dashboard-overview-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div
                :ref="dashboardOverviewScrollbarAlignment.setContentContainer"
                data-testid="dashboard-overview-content"
                class="flex min-h-full min-w-0 flex-col xl:h-full xl:min-h-0"
            >
                <!-- 加载状态 -->
                <div v-if="loading" class="flex items-center justify-center py-24">
                    <Loader2 class="w-6 h-6 animate-spin text-muted-foreground" />
                </div>

                <!-- 两面板布局 -->
                <div v-else data-testid="dashboard-overview-grid" class="grid grid-cols-1 gap-3 sm:gap-4 xl:min-h-0 xl:flex-1 xl:grid-cols-10">
            <!-- 左侧：地区分布 + 统计卡片 (70%) -->
            <div class="xl:col-span-7 min-h-0 flex flex-col gap-3 md:gap-4">
                <!-- 地区分布卡片 -->
                <Card data-testid="dashboard-region-card" class="app-content-panel shadow-none border-muted min-h-[420px] sm:h-[360px] xl:min-h-0 xl:flex-1 flex flex-col">
                    <CardContent class="p-3 md:p-4 flex-1 min-h-0 flex flex-col">
                        <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
                            <div class="flex items-center gap-2">
                                <MapPin class="w-4 h-4 text-muted-foreground" />
                                <span class="text-sm font-bold">地区分布</span>
                                <button v-if="selectedProvince" type="button" @click="resetProvince"
                                    class="text-xs text-primary hover:underline">← 返回全国</button>
                            </div>
                            <FilterTabs
                                :model-value="regionScope"
                                :options="regionScopeOptions"
                                ariaLabel="筛选地区范围"
                                test-id="dashboard-region-scope"
                                option-test-id-prefix="dashboard-region-scope-tab"
                                list-class="h-auto flex-wrap gap-1 rounded-md"
                                trigger-class="px-2 py-0.5 text-[11px]"
                                @update:model-value="value => { regionScope = value as 'domestic' | 'international'; selectedProvince = null }"
                            />
                        </div>
                        <div v-if="regionLoading" class="flex items-center justify-center py-6 text-muted-foreground">
                            <Loader2 class="w-4 h-4 animate-spin" />
                        </div>
                        <div v-else class="flex-1 min-h-0 flex flex-col gap-3 sm:flex-row sm:gap-4">
                            <!-- 左侧：列表（sm:min-h-0 防城市列表撑开卡片；内容 padding 避开覆盖式滚动条，不遮挡行尾百分比） -->
                            <div
                                :ref="regionListScrollbarAlignment.setScrollContainer"
                                data-testid="dashboard-region-list"
                                class="w-full max-h-40 overflow-y-auto overflow-x-hidden sm:max-h-none sm:min-h-0 sm:w-[30%]"
                            >
                                <div v-if="displayRegions.length === 0" class="h-full flex items-center justify-center text-xs text-muted-foreground">
                                    暂无数据
                                </div>
                                <div v-else :ref="regionListScrollbarAlignment.setContentContainer" data-testid="dashboard-region-list-content" class="space-y-2">
                                    <div v-for="(region, idx) in displayRegions" :key="region.name"
                                    :class="cn('flex items-center gap-2 text-xs', regionScope === 'domestic' && !selectedProvince && 'cursor-pointer hover:bg-muted/50 rounded')"
                                    @click="handleRegionClick(region.name)">
                                    <span class="w-4 text-muted-foreground text-right">{{ idx + 1 }}</span>
                                    <span class="flex-1 truncate">{{ region.name }}</span>
                                    <span class="text-muted-foreground tabular-nums">{{ region.count }}</span>
                                    <div class="w-16 h-1.5 rounded-full bg-muted overflow-hidden">
                                        <div class="h-full rounded-full bg-primary/60" :style="{ width: region.percent + '%' }"></div>
                                    </div>
                                    <span class="w-10 text-right text-muted-foreground tabular-nums">{{ region.percent }}%</span>
                                </div>
                                </div>
                            </div>
                            <!-- 右侧：地图 -->
                            <div data-testid="dashboard-region-map-panel" class="w-full h-[250px] min-h-[240px] sm:h-full sm:min-h-[220px] sm:w-[70%]">
                                <div v-if="mapLoading" class="h-full flex items-center justify-center">
                                    <Loader2 class="w-4 h-4 animate-spin text-muted-foreground" />
                                </div>
                                <DashboardEChart v-else-if="(mapReady && regionScope === 'domestic') || (worldMapReady && regionScope === 'international')"
                                    :key="currentMapName"
                                    :option="mapChartOption"
                                    :autoresize="true"
                                    class="h-full w-full"
                                    @click="handleMapClick" />
                                <div v-else class="h-full flex items-center justify-center text-xs text-muted-foreground">
                                    暂无地图
                                </div>
                            </div>
                        </div>
                    </CardContent>
                </Card>

                <!-- 用户状态 + 请求趋势（1:2） -->
                <div data-testid="dashboard-chart-grid" class="grid min-h-[460px] grid-cols-1 gap-3 sm:min-h-0 sm:h-[220px] sm:grid-cols-3 sm:gap-4">
                    <!-- 用户状态卡片 (1/3) -->
                    <Card class="app-content-panel shadow-none border-muted min-h-[210px] sm:min-h-0 flex flex-col">
                        <CardContent class="p-3 md:p-4 flex-1 min-h-0 flex flex-col">
                            <div class="flex items-center justify-between mb-3">
                                <div class="flex items-center gap-2">
                                    <Users class="w-4 h-4 text-muted-foreground" />
                                    <span class="text-sm font-bold">用户状态</span>
                                </div>
                                <span class="text-xs text-muted-foreground tabular-nums">{{ userStats.total_users.toLocaleString() }} 用户</span>
                            </div>
                            <div v-if="userStatsLoading" class="flex-1 flex items-center justify-center text-muted-foreground">
                                <Loader2 class="w-4 h-4 animate-spin" />
                            </div>
                            <div v-else-if="userStats.total_users === 0" class="flex-1 flex items-center justify-center text-xs text-muted-foreground">
                                暂无数据
                            </div>
                            <div v-else class="flex-1 flex flex-col justify-center gap-3">
                                <!-- 在线/离线 -->
                                <div class="space-y-1">
                                    <div class="flex items-center justify-between text-xs">
                                        <span class="text-muted-foreground">在线 / 离线</span>
                                        <span class="tabular-nums">
                                            <TooltipProvider>
                                                <Tooltip>
                                                    <TooltipTrigger as-child>
                                                        <button
                                                            type="button"
                                                            class="rounded px-1 text-green-600 transition-colors hover:bg-green-500/10 hover:text-green-700"
                                                            :aria-label="`在线会话 ${userStats.online_users.toLocaleString()}`"
                                                            @click="openSessionMonitor('online')">
                                                            {{ userStats.online_users.toLocaleString() }}
                                                        </button>
                                                    </TooltipTrigger>
                                                    <TooltipContent side="bottom" class="text-xs">查看在线会话</TooltipContent>
                                                </Tooltip>
                                            </TooltipProvider>
                                            <span class="text-muted-foreground"> / </span>
                                            <TooltipProvider>
                                                <Tooltip>
                                                    <TooltipTrigger as-child>
                                                        <button
                                                            type="button"
                                                            class="rounded px-1 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
                                                            :aria-label="`离线用户 ${(userStats.total_users - userStats.online_users).toLocaleString()}`"
                                                            @click="openSessionMonitor('offline')">
                                                            {{ (userStats.total_users - userStats.online_users).toLocaleString() }}
                                                        </button>
                                                    </TooltipTrigger>
                                                    <TooltipContent side="bottom" class="text-xs">查看用户档案</TooltipContent>
                                                </Tooltip>
                                            </TooltipProvider>
                                        </span>
                                    </div>
                                    <div class="w-full h-4 rounded-md bg-muted overflow-hidden flex">
                                        <TooltipProvider>
                                            <Tooltip>
                                                <TooltipTrigger as-child>
                                                    <button type="button" class="h-full cursor-pointer border-0 bg-green-500 p-0 transition-all duration-500"
                                                        :aria-label="`在线: ${userStats.online_users.toLocaleString()}`"
                                                        @click="openSessionMonitor('online')"
                                                        :style="{ width: (userStats.online_users / userStats.total_users * 100) + '%' }">
                                                    </button>
                                                </TooltipTrigger>
                                                <TooltipContent side="bottom" class="text-xs">
                                                    在线: {{ userStats.online_users.toLocaleString() }}
                                                </TooltipContent>
                                            </Tooltip>
                                        </TooltipProvider>
                                        <TooltipProvider>
                                            <Tooltip>
                                                <TooltipTrigger as-child>
                                                    <button type="button" class="h-full flex-1 cursor-pointer border-0 bg-transparent p-0"
                                                        @click="openSessionMonitor('offline')"
                                                        :aria-label="`离线: ${(userStats.total_users - userStats.online_users).toLocaleString()}`">
                                                    </button>
                                                </TooltipTrigger>
                                                <TooltipContent side="bottom" class="text-xs">
                                                    离线: {{ (userStats.total_users - userStats.online_users).toLocaleString() }}
                                                </TooltipContent>
                                            </Tooltip>
                                        </TooltipProvider>
                                    </div>
                                </div>
                                <!-- 活跃/休眠 -->
                                <div class="space-y-1">
                                    <div class="flex items-center justify-between text-xs">
                                        <span class="text-muted-foreground">活跃 / 休眠</span>
                                        <span class="tabular-nums">{{ userStats.active_users.toLocaleString() }} / {{ (userStats.total_users - userStats.active_users).toLocaleString() }}</span>
                                    </div>
                                    <div class="w-full h-4 rounded-md bg-muted overflow-hidden flex">
                                        <TooltipProvider>
                                            <Tooltip>
                                                <TooltipTrigger as-child>
                                                    <div
                                                        class="h-full bg-blue-500 transition-all duration-500"
                                                        :style="{ width: (userStats.active_users / userStats.total_users * 100) + '%' }"
                                                        data-testid="dashboard-active-users-tooltip"
                                                    />
                                                </TooltipTrigger>
                                                <TooltipContent side="top" class="text-xs">活跃: {{ userStats.active_users.toLocaleString() }}</TooltipContent>
                                            </Tooltip>
                                        </TooltipProvider>
                                        <TooltipProvider>
                                            <Tooltip>
                                                <TooltipTrigger as-child>
                                                    <div class="h-full flex-1" data-testid="dashboard-inactive-users-tooltip" />
                                                </TooltipTrigger>
                                                <TooltipContent side="top" class="text-xs">休眠: {{ (userStats.total_users - userStats.active_users).toLocaleString() }}</TooltipContent>
                                            </Tooltip>
                                        </TooltipProvider>
                                    </div>
                                </div>
                                <!-- 期间注册 -->
                                <div class="space-y-1">
                                    <div class="flex items-center justify-between text-xs">
                                        <span class="text-muted-foreground">期间注册</span>
                                        <span class="tabular-nums">{{ userStats.new_users.toLocaleString() }} / {{ userStats.total_users.toLocaleString() }}</span>
                                    </div>
                                    <div class="w-full h-4 rounded-md bg-muted overflow-hidden flex">
                                        <TooltipProvider>
                                            <Tooltip>
                                                <TooltipTrigger as-child>
                                                    <div
                                                        class="h-full bg-orange-500 transition-all duration-500"
                                                        :style="{ width: Math.min(userStats.new_users / userStats.total_users * 100, 100) + '%' }"
                                                        data-testid="dashboard-new-users-tooltip"
                                                    />
                                                </TooltipTrigger>
                                                <TooltipContent side="top" class="text-xs">新注册: {{ userStats.new_users.toLocaleString() }}</TooltipContent>
                                            </Tooltip>
                                        </TooltipProvider>
                                        <TooltipProvider>
                                            <Tooltip>
                                                <TooltipTrigger as-child>
                                                    <div class="h-full flex-1" data-testid="dashboard-existing-users-tooltip" />
                                                </TooltipTrigger>
                                                <TooltipContent side="top" class="text-xs">存量用户: {{ (userStats.total_users - userStats.new_users).toLocaleString() }}</TooltipContent>
                                            </Tooltip>
                                        </TooltipProvider>
                                    </div>
                                </div>
                            </div>
                        </CardContent>
                    </Card>

                    <!-- 请求趋势卡片 (2/3) -->
                    <Card class="app-content-panel shadow-none border-muted min-h-[230px] sm:col-span-2 sm:min-h-0 flex flex-col">
                        <CardContent class="p-3 md:p-4 flex-1 min-h-0 flex flex-col">
                            <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
                                <div class="flex items-center gap-2">
                                    <TrendingUp class="w-4 h-4 text-muted-foreground" />
                                    <span class="text-sm font-bold">请求趋势</span>
                                </div>
                                <FilterTabs
                                    :model-value="selectedPeriod"
                                    :options="periods"
                                    ariaLabel="筛选请求趋势时间范围"
                                    test-id="dashboard-period-tabs"
                                    option-test-id-prefix="dashboard-period-tab"
                                    list-class="h-auto gap-1 rounded-lg"
                                    trigger-class="px-2 py-0.5 text-xs"
                                    @update:model-value="value => selectedPeriod = value"
                                />
                            </div>

                            <div v-if="checkedAppIdsArray.length === 0"
                                class="flex-1 flex items-center justify-center text-xs text-muted-foreground">
                                暂无数据
                            </div>
                            <div v-else-if="trendLoading"
                                class="flex-1 flex items-center justify-center">
                                <Loader2 class="w-5 h-5 animate-spin text-muted-foreground" />
                            </div>
                            <div v-else-if="!hasTrendPoints"
                                class="flex-1 flex items-center justify-center text-xs text-muted-foreground">
                                暂无数据
                            </div>
                            <DashboardEChart v-else
                                :option="chartOption"
                                :autoresize="true"
                                class="flex-1 min-h-0 w-full" />
                        </CardContent>
                    </Card>
                </div>
            </div>

            <!-- 右侧：应用列表 (30%) -->
            <Card data-testid="dashboard-app-list-card" class="app-content-panel shadow-none border-muted min-h-[320px] xl:col-span-3 xl:h-full xl:overflow-hidden">
                <CardContent class="flex h-full flex-col p-3 md:p-4">
                    <div class="flex items-center justify-between mb-3">
                        <div class="flex items-center gap-2">
                            <Package class="w-4 h-4 text-muted-foreground" />
                            <span class="text-sm font-bold">应用列表</span>
                        </div>
                        <Button v-if="canManageApps && apps.length > 0" variant="ghost" size="sm" class="h-7 px-2 text-xs"
                            @click="manageMode = !manageMode">
                            <Settings class="w-3 h-3 mr-1" />
                            {{ manageMode ? '完成' : '管理' }}
                        </Button>
                    </div>

                    <div class="min-h-0 flex-1 space-y-2 overflow-y-auto">
                        <div v-if="apps.length === 0" data-testid="dashboard-app-empty-state" class="flex h-full min-h-[180px] items-center justify-center rounded-lg border border-dashed border-border/60 bg-muted/10 px-4 text-center">
                            <div class="space-y-2">
                                <div class="mx-auto flex h-10 w-10 items-center justify-center rounded-lg bg-primary/10 text-primary">
                                    <AppWindow class="h-5 w-5" />
                                </div>
                                <p class="text-sm font-medium">暂无应用</p>
                                <p class="text-xs text-muted-foreground">
                                    {{ isAgent ? '请联系管理员为您分配应用授权' : canManageApps ? '添加应用后会在这里显示管理入口' : '当前角色无应用编辑权限' }}
                                </p>
                            </div>
                        </div>
                        <div v-for="(app, index) in apps" :key="app.app_id"
                            :data-testid="`dashboard-app-row-${app.app_id}`"
                            class="flex min-h-[50px] items-center gap-3 pr-2 rounded-lg transition-colors hover:bg-muted/50 sm:h-[50px]">
                            <!-- 50x50 图标卡片（管理模式下点击上传图标） -->
                            <div @click="manageMode && triggerIconUpload(app)"
                                :class="cn(
                                    'flex-shrink-0 w-[50px] h-[50px] rounded-lg border-2 flex items-center justify-center transition-all overflow-hidden',
                                    'border-muted bg-background',
                                    manageMode ? 'cursor-pointer hover:border-dashed hover:border-primary/50' : 'cursor-default',
                                    app.status !== 'active' && 'opacity-50'
                                )">
                                <Transition name="dashboard-app-icon-fade" mode="out-in">
                                    <div
                                        :key="app.icon ? 'custom-icon' : manageMode ? 'upload-icon' : 'initial-icon'"
                                        class="dashboard-app-icon-transition dashboard-app-icon-fade flex h-full w-full items-center justify-center"
                                        :data-testid="`dashboard-app-icon-transition-${app.app_id}`"
                                    >
                                        <img v-if="app.icon" :src="app.icon" :alt="app.name" class="w-full h-full object-cover rounded-md" />
                                        <Upload v-else-if="manageMode" class="w-4 h-4 text-muted-foreground" />
                                        <span v-else class="text-lg font-bold text-muted-foreground select-none">{{ app.name.charAt(0) }}</span>
                                    </div>
                                </Transition>
                            </div>

                            <!-- 右侧内容区 -->
                            <div class="flex min-w-0 flex-1 items-center justify-between gap-2">
                                <div class="min-w-0">
                                    <ThemedTooltipText
                                        :text="app.name"
                                        :tooltip="app.name"
                                        :tooltip-test-id="`dashboard-app-name-tooltip-${app.app_id}`"
                                        text-class="text-sm font-medium truncate block leading-5"
                                    />
                                    <ThemedTooltipText
                                        :text="`${app.app_id} · ${app.version || '-'}`"
                                        :tooltip="`${app.app_id} · ${app.version || '-'}`"
                                        :tooltip-test-id="`dashboard-app-meta-tooltip-${app.app_id}`"
                                        text-class="block truncate text-[11px] font-mono text-muted-foreground leading-4"
                                    />
                                </div>
                                <div class="flex shrink-0 items-center justify-end gap-1">
                                    <Transition name="dashboard-app-actions-fade" mode="out-in">
                                        <div
                                            :key="manageMode ? 'manage-actions' : 'default-actions'"
                                            class="dashboard-app-actions-transition dashboard-app-actions-fade flex shrink-0 items-center justify-end gap-1"
                                            :data-testid="`dashboard-app-actions-transition-${app.app_id}`"
                                        >
                                            <TooltipProvider>
                                                <template v-if="!manageMode">
                                                    <Tooltip v-if="canManageApps">
                                                        <TooltipTrigger as-child>
                                                            <Button variant="ghost" size="sm"
                                                                :class="cn('h-7 w-7 justify-center gap-1 px-1.5 text-[11px] flex-shrink-0 sm:w-auto', app.status === 'active' ? 'text-primary hover:text-primary/80' : 'text-muted-foreground hover:text-foreground')"
                                                                :data-testid="`dashboard-app-status-toggle-${app.app_id}`"
                                                                :aria-label="app.status === 'active' ? '禁用应用' : '启用应用'"
                                                                @click="toggleAppStatus(app)">
                                                                <Power class="w-3 h-3" />
                                                                <span class="hidden sm:inline">{{ app.status === 'active' ? '禁用' : '启用' }}</span>
                                                            </Button>
                                                        </TooltipTrigger>
                                                        <TooltipContent side="bottom" class="text-xs">
                                                            {{ app.status === 'active' ? '禁用应用' : '启用应用' }}
                                                        </TooltipContent>
                                                    </Tooltip>
                                                    <Tooltip>
                                                        <TooltipTrigger as-child>
                                                            <Button variant="ghost" size="sm"
                                                                :class="cn('h-7 w-7 justify-center gap-1 px-1.5 text-[11px] flex-shrink-0 sm:w-auto', checkedAppIds.has(app.app_id) ? 'text-primary hover:text-primary' : 'text-muted-foreground hover:text-foreground')"
                                                                :aria-label="checkedAppIds.has(app.app_id) ? '移出统计' : '加入统计'"
                                                                @click="toggleCheck(app.app_id)">
                                                                <BarChart3 class="w-3 h-3" />
                                                                <span class="hidden sm:inline">{{ checkedAppIds.has(app.app_id) ? '移出' : '加入' }}</span>
                                                            </Button>
                                                        </TooltipTrigger>
                                                        <TooltipContent side="bottom" class="text-xs">
                                                            {{ checkedAppIds.has(app.app_id) ? '移出统计' : '加入统计' }}
                                                        </TooltipContent>
                                                    </Tooltip>

                                                    <!-- 配置 -->
                                                    <Tooltip>
                                                        <TooltipTrigger as-child>
                                                            <Button variant="ghost" size="sm" class="h-7 w-7 justify-center gap-1 px-1.5 text-[11px] sm:w-auto"
                                                                aria-label="应用配置"
                                                                @click="router.push('/apps/info?id=' + app.app_id)"
                                                                :disabled="app.status !== 'active'">
                                                                <ChevronRight class="w-3 h-3" />
                                                                <span class="hidden sm:inline">配置</span>
                                                            </Button>
                                                        </TooltipTrigger>
                                                        <TooltipContent side="bottom" class="text-xs">应用配置</TooltipContent>
                                                    </Tooltip>
                                                </template>

                                                <template v-else-if="canManageApps">
                                                    <Tooltip>
                                                        <TooltipTrigger as-child>
                                                            <Button variant="ghost" size="sm"
                                                                class="h-7 w-7 justify-center gap-1 px-1.5 text-[11px] text-destructive hover:text-destructive hover:bg-destructive/10 sm:w-auto"
                                                                aria-label="删除应用"
                                                                @click="confirmDeleteApp(app)">
                                                                <Trash2 class="w-3 h-3" />
                                                                <span class="hidden sm:inline">删除</span>
                                                            </Button>
                                                        </TooltipTrigger>
                                                        <TooltipContent side="bottom" class="text-xs">删除应用</TooltipContent>
                                                    </Tooltip>
                                                    <Tooltip>
                                                        <TooltipTrigger as-child>
                                                            <Button variant="ghost" size="sm" class="h-7 w-7 justify-center gap-1 px-1.5 text-[11px] sm:w-auto"
                                                                aria-label="上移"
                                                                :disabled="index === 0"
                                                                @click="moveApp(index, 'up')">
                                                                <ArrowUp class="w-3 h-3" />
                                                                <span class="hidden sm:inline">上移</span>
                                                            </Button>
                                                        </TooltipTrigger>
                                                        <TooltipContent side="bottom" class="text-xs">上移</TooltipContent>
                                                    </Tooltip>
                                                    <Tooltip>
                                                        <TooltipTrigger as-child>
                                                            <Button variant="ghost" size="sm" class="h-7 w-7 justify-center gap-1 px-1.5 text-[11px] sm:w-auto"
                                                                aria-label="下移"
                                                                :disabled="index === apps.length - 1"
                                                                @click="moveApp(index, 'down')">
                                                                <ArrowDown class="w-3 h-3" />
                                                                <span class="hidden sm:inline">下移</span>
                                                            </Button>
                                                        </TooltipTrigger>
                                                        <TooltipContent side="bottom" class="text-xs">下移</TooltipContent>
                                                    </Tooltip>
                                                    <Tooltip>
                                                        <TooltipTrigger as-child>
                                                            <Button variant="ghost" size="sm" class="h-7 w-7 justify-center gap-1 px-1.5 text-[11px] sm:w-auto"
                                                                aria-label="商城公告"
                                                                @click="openStoreNotice(app.app_id)"
                                                                :disabled="app.status !== 'active'">
                                                                <Megaphone class="w-3 h-3" />
                                                                <span class="hidden sm:inline">公告</span>
                                                            </Button>
                                                        </TooltipTrigger>
                                                        <TooltipContent side="bottom" class="text-xs">商城公告</TooltipContent>
                                                    </Tooltip>
                                                </template>
                                            </TooltipProvider>
                                        </div>
                                    </Transition>
                                </div>
                            </div>
                        </div>
                    </div>

                    <!-- 隐藏的文件上传 input -->
                    <Label for="dashboard-app-icon-upload" class="sr-only">上传应用图标</Label>
                    <input id="dashboard-app-icon-upload" ref="iconFileInput" type="file" accept=".svg,.png,.jpg,.jpeg"
                        class="hidden" @change="handleIconUpload" />

                    <!-- 添加应用按钮 -->
                    <Button v-if="canManageApps" data-testid="dashboard-add-app-button" size="sm"
                        class="w-full mt-3 h-8 text-xs"
                        @click="isCreateDialogOpen = true">
                        <Plus class="w-3 h-3 mr-1" /> 添加应用
                    </Button>
                </CardContent>
            </Card>
                </div>
            </div>
        </div>
    </div>

    <!-- 创建应用弹窗 -->
    <Dialog :open="isCreateDialogOpen" @update:open="v => !createSuccess && (isCreateDialogOpen = v)">
        <DialogContent :show-close="false" :class="cn('max-w-md transition-all duration-300', createSuccess && 'border-green-500 ring-2 ring-green-500/30 success-fade-out')">
            <DialogHeaderRow test-id="dashboard-create-app" :icon="Plus" title="创建新应用" description="填写应用名称，密钥创建后自动生成" />
            <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 py-3">
                <div class="space-y-4">
                    <div class="space-y-1.5">
                        <Label for="dashboard-create-app-name" class="text-xs font-bold opacity-70 uppercase">应用名称</Label>
                        <div class="flex items-center gap-2">
                            <Input id="dashboard-create-app-name" v-model="newAppForm.name" placeholder="例如：我的应用"
                                :class="cn(dialogInputClass, 'h-9 min-w-0 flex-1 sm:h-8', nameInputShake && 'shake-warning border-yellow-500 ring-2 ring-yellow-500/30')" />
                            <TooltipProvider>
                                <Tooltip>
                                    <TooltipTrigger as-child>
                                        <button
                                            type="button"
                                            :aria-label="createPrereleaseVersionTooltip"
                                            :class="cn(
                                                'inline-flex h-9 shrink-0 items-center gap-2 rounded-md border px-2.5 text-[11px] font-bold uppercase tracking-wide transition-colors sm:h-8',
                                                createPrereleaseVersion
                                                    ? 'border-primary/30 bg-primary/10 text-primary hover:bg-primary/15'
                                                    : 'border-border/60 bg-background/70 text-muted-foreground hover:bg-muted/50'
                                            )"
                                            @click="createPrereleaseVersion = !createPrereleaseVersion">
                                            <KeyRound class="h-3 w-3" />
                                            <span>预发版本</span>
                                        </button>
                                    </TooltipTrigger>
                                    <TooltipContent side="bottom" class="text-xs">
                                        {{ createPrereleaseVersionTooltip }}
                                    </TooltipContent>
                                </Tooltip>
                            </TooltipProvider>
                        </div>
                    </div>
                    <div class="space-y-1.5">
                        <button
                            type="button"
                            class="flex items-center gap-1 text-xs font-bold uppercase opacity-70 transition-colors hover:text-foreground"
                            data-testid="dashboard-create-app-description-toggle"
                            @click="showAppDescription = !showAppDescription"
                        >
                            <ChevronRight class="h-3.5 w-3.5 transition-transform" :class="showAppDescription && 'rotate-90'" />
                            应用描述 (可选)
                        </button>
                        <Label v-if="showAppDescription" for="dashboard-create-app-description" class="sr-only">应用描述</Label>
                        <Textarea v-if="showAppDescription" id="dashboard-create-app-description" v-model="newAppForm.description" :class="dialogTextareaClass" placeholder="简单描述该应用的用途..." rows="3" />
                    </div>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="isCreateDialogOpen = false" :disabled="createSuccess">取消</Button>
                <Button class="sm:h-8 sm:px-3 sm:py-0" @click="handleCreateApp" :disabled="creating || createSuccess">
                    <Loader2 v-if="creating" class="w-4 h-4 mr-2 animate-spin" />
                    立即创建
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- Mounted only while a target exists (same as the user profile action dialogs), so the exit phase never renders an empty name. -->
    <ActionConfirmDialog
        v-if="disableTarget"
        :open="true"
        title="确认禁用"
        :description="`确定要对「${disableTarget.name}」执行禁用操作`"
        :notice="DISABLE_NOTICE"
        confirm-text="确认禁用"
        confirm-variant="destructive"
        :is-processing="disablingApp"
        :icon="Power"
        icon-class="text-destructive"
        data-test-id="dashboard-app-disable-confirm"
        @update:open="closeDisableDialog"
        @confirm="confirmDisableApp"
    >
        <template v-if="typeof disableTarget.online_count === 'number'" #aside>
            当前在线 <span class="font-mono font-bold text-foreground">{{ disableTarget.online_count }}</span> 人
        </template>
    </ActionConfirmDialog>

    <!-- 删除应用确认弹窗 -->
    <ActionConfirmDialog
        v-if="appToDelete"
        :open="true"
        title="确认删除"
        :description="`确定要对「${appToDelete.name}」执行删除操作`"
        :notice="DELETE_NOTICE"
        confirm-text="确认删除"
        confirm-variant="destructive"
        :confirm-disabled="deleteConfirmInput !== appToDelete.name"
        :is-processing="deleting"
        :icon="AlertTriangle"
        icon-class="text-destructive"
        data-test-id="dashboard-app-delete-confirm"
        @update:open="closeDeleteDialog"
        @confirm="handleDeleteApp"
    >
        <template v-if="typeof appToDelete.user_count === 'number'" #aside>
            共 <span class="font-mono font-bold text-foreground">{{ appToDelete.user_count }}</span> 名用户
        </template>
        <template #body>
            <Label for="dashboard-delete-confirmation" class="block text-xs font-bold text-muted-foreground">
                请输入 <span class="font-bold text-foreground select-none">{{ appToDelete.name }}</span> 以确认
            </Label>
            <div class="mt-2 flex items-center gap-2">
                <Input id="dashboard-delete-confirmation" v-model="deleteConfirmInput" placeholder="输入应用名称..." :class="[dialogInputClass, 'h-9 min-w-0 flex-1 focus-visible:ring-destructive']" @keyup.enter="handleDeleteApp" />
                <TooltipButton
                    variant="outline"
                    size="icon"
                    class="h-9 w-9 shrink-0"
                    label="填入应用名称"
                    @click="deleteConfirmInput = appToDelete.name">
                    <ClipboardPaste class="h-4 w-4" />
                </TooltipButton>
            </div>
        </template>
    </ActionConfirmDialog>

</template>

<style scoped>
.dashboard-app-actions-fade-enter-active,
.dashboard-app-actions-fade-leave-active {
    transition: opacity 180ms ease, transform 180ms ease;
}

.dashboard-app-actions-fade-enter-from,
.dashboard-app-actions-fade-leave-to {
    opacity: 0;
    transform: translateX(8px);
}

.dashboard-app-icon-fade-enter-active,
.dashboard-app-icon-fade-leave-active {
    transition: opacity 160ms ease, transform 160ms ease;
}

.dashboard-app-icon-fade-enter-from,
.dashboard-app-icon-fade-leave-to {
    opacity: 0;
    transform: scale(0.92);
}
</style>
