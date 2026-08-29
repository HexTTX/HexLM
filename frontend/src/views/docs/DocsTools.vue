/******************************************************************************
 *  File: frontend/src/views/docs/DocsTools.vue
 *  Description: Vue component 仪表盘统计 for 仪表盘统计, with script setup and template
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
import { ref, watch, computed, onMounted, onUnmounted, type ComponentPublicInstance } from 'vue';
import { storeToRefs } from 'pinia';
import { Label } from '@/components/ui/label';
import FilterTabs from '@/components/FilterTabs.vue';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import {
    Clock, CheckCircle, XCircle,
    RefreshCw, AlertTriangle, Package
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { useToast } from '@/composables/useToast';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useAppStore } from '@/stores/app';
import { useUserStore } from '@/stores/user';
import {
    useDocsToolsHistoryStore,
    type DocsToolsHistory as RequestHistory,
    type DocsToolsHistorySnapshot as RequestHistorySnapshot,
} from '@/stores/docsToolsHistory';
import api, { docsApi, toolApi } from '@/lib/axios';
import { formatHttpErrorResponse, getErrorStatus } from '@/utils/errors';
import {
    base64ToBytes,
    createX25519KeyPair,
    decryptLightweightBody,
    decryptX25519Body,
    decryptX25519BodyWithSharedSecret,
    encryptLightweightBody,
    encryptX25519Body,
    secureRandomBase64Url,
    signRequest,
} from '@/utils/clientCrypto';
import DocsRequestEditorPanel from './components/DocsRequestEditorPanel.vue';
import DocsResponsePanel from './components/DocsResponsePanel.vue';
import DocsHistoryPanel from './components/DocsHistoryPanel.vue';
import DocsHistoryDetailDialog from './components/DocsHistoryDetailDialog.vue';

const toast = useToast();
const appStore = useAppStore();
const userStore = useUserStore();
const historyStore = useDocsToolsHistoryStore();
const docsToolsScrollbarAlignment = useScrollbarContentAlignment();
const docsToolsMobileScroll = ref<HTMLElement | null>(null);
const docsToolsContentScroll = ref<HTMLElement | null>(null);
const isCompactDocsToolsViewport = ref(false);

function syncDocsToolsScrollContainer() {
    docsToolsScrollbarAlignment.setScrollContainer(
        isCompactDocsToolsViewport.value ? docsToolsMobileScroll.value : docsToolsContentScroll.value
    );
}

function syncCompactDocsToolsViewport() {
    isCompactDocsToolsViewport.value = window.innerWidth < 768;
    syncDocsToolsScrollContainer();
}

function setDocsToolsMobileScroll(element: Element | ComponentPublicInstance | null) {
    docsToolsMobileScroll.value = element instanceof HTMLElement ? element : null;
    syncDocsToolsScrollContainer();
}

function setDocsToolsContentScroll(element: Element | ComponentPublicInstance | null) {
    docsToolsContentScroll.value = element instanceof HTMLElement ? element : null;
    syncDocsToolsScrollContainer();
}

const docsToolsHistoryCardStyle = computed<Record<string, string> | undefined>(() => {
    if (!isCompactDocsToolsViewport.value) {
        return undefined;
    }

    return {
        marginRight: `calc(0.75rem - ${docsToolsScrollbarAlignment.scrollbarWidth.value}px)`,
    };
});

type ApiScope = 'client' | 'admin';
type ClientEncryptionMode = 'plain' | 'stone' | 'lightweight' | 'static' | 'dynamic';
type ToolProgressType = 'info' | 'success' | 'warning' | 'error' | 'processing';
type PayloadEncoding = 'plaintext' | 'ciphertext';

interface ApiParam {
    name: string;
    type?: string;
    required?: boolean;
    desc?: string;
}

interface ApiPathItem {
    method: 'GET' | 'POST' | 'PUT' | 'DELETE';
    path: string;
    name: string;
    auth?: boolean;
    scope?: ApiScope;
    params?: ApiParam[];
}

interface ApiDocGroup {
    id?: string;
    scope?: ApiScope;
    endpoints?: ApiPathItem[];
}

interface ClientAppVersion {
    id: string;
    version: string;
    version_key?: string;
    title?: string;
    status?: string;
    platform?: string;
}

interface RequestSnapshot {
    path: string;
    body?: string;
    headers: Record<string, string>;
    transport: 'api' | 'toolApi';
}

interface ClientCryptoContext {
    mode: 'static' | 'dynamic';
    appId: string;
    timestamp: string;
    privateKey: Uint8Array;
    sharedSecret: Uint8Array;
}

interface ToolProgressState {
    visible: boolean;
    message: string;
    type: ToolProgressType;
    percent: number;
    indeterminate: boolean;
    retracting: boolean;
}

const HISTORY_STORAGE_KEY = 'hexlm_api_tools_history';
const TOOL_PROGRESS_HIDE_DELAY = 3000;

const methods = ['GET', 'POST', 'PUT', 'DELETE'];
const selectedMethod = ref('GET');
const selectedPath = ref('/public/client/config');
const activeScope = ref<ApiScope>('client');
const scopeOptions: Array<{ value: ApiScope; label: string }> = [
    { value: 'client', label: '应用接口' },
    { value: 'admin', label: '管理接口' },
];
const scopeTabOptions = scopeOptions.map(option => ({
    value: option.value,
    label: option.label.replace('接口', ''),
}));
const requestBody = ref(`{
    "page": 1,
    "page_size": 10
}`);
const clientDeviceId = ref('HEXON-LBNC');
const clientVersionId = ref('1.0.0');
const clientSessionToken = ref('');
const clientKeyLifecycle = ref<'request' | 'session'>('request');
const clientEncryptionMode = ref<ClientEncryptionMode>('plain');
const clientEncryptionModeLoading = ref(false);
const clientEncryptionModeLoadError = ref('');
const clientConsultKey = ref('');
const clientVersions = ref<ClientAppVersion[]>([]);
const clientVersionsLoading = ref(false);
const clientVersionsLoadError = ref('');
const lastClientCryptoContext = ref<ClientCryptoContext | null>(null);
let clientVersionsRequestId = 0;
let clientAppConfigRequestId = 0;

// 本地兜底接口列表
const fallbackApiPaths: ApiPathItem[] = [
    { method: 'GET', path: '/api/v1/dashboard/stats', name: '仪表盘统计' },
    { method: 'GET', path: '/api/v1/dashboard/realtime', name: '实时数据' },
    { method: 'GET', path: '/api/v1/system/about', name: '系统信息' },
    { method: 'GET', path: '/api/v1/system/metrics', name: '系统指标' },
    { method: 'GET', path: '/api/v1/system/services', name: '服务状态' },
    { method: 'GET', path: '/api/v1/apps', name: '应用列表' },
    { method: 'GET', path: '/api/v1/license/users/stats', name: '用户统计' },
    { method: 'GET', path: '/api/v1/license/cards/stats', name: '卡密统计' },
    { method: 'GET', path: '/ping', name: 'Ping测试' },
];

const apiPaths = ref<ApiPathItem[]>(fallbackApiPaths);
const allApiPaths = ref<ApiPathItem[]>([
    { method: 'GET', path: '/public/client/config', name: '客户端配置', scope: 'client' },
    { method: 'GET', path: '/client/version', name: '版本检查', scope: 'client' },
    { method: 'GET', path: '/client/announcements', name: '公告列表', scope: 'client' },
    { method: 'GET', path: '/client/error-mappings', name: '状态码映射', scope: 'client' },
    { method: 'GET', path: '/ping', name: 'Ping测试', scope: 'client' },
    ...fallbackApiPaths.map(item => ({ ...item, scope: 'admin' as ApiScope })),
]);
const fallbackScopedApiPaths = allApiPaths.value;
const apiPathKeyword = ref('');
const loadingApiPaths = ref(false);

const responseData = ref<string | null>(null);
const responseStatus = ref<'success' | 'error' | null>(null);
const responseStatusCode = ref<number>(0);
const responseTime = ref<number>(0);
const responseDecryptNotice = ref('');
const requestPayloadEncoding = ref<PayloadEncoding | null>(null);
const responsePayloadEncoding = ref<PayloadEncoding | null>(null);
const isLoading = ref(false);
const toolProgress = ref<ToolProgressState>({
    visible: false,
    message: '',
    type: 'info',
    percent: 0,
    indeterminate: false,
    retracting: false,
});
let toolProgressTimer: ReturnType<typeof setTimeout> | undefined;

const createHistorySnapshot = (item: RequestHistory): RequestHistorySnapshot => ({
    id: item.id,
    actualPath: item.actualPath,
    actualBody: item.actualBody,
    headers: item.headers,
    transport: item.transport,
    status: item.status,
    statusCode: item.statusCode,
    time: item.time,
    responseBody: item.responseBody,
    responseDecryptNotice: item.responseDecryptNotice,
    requestPayloadEncoding: item.requestPayloadEncoding,
    responsePayloadEncoding: item.responsePayloadEncoding,
    timestamp: item.timestamp,
});

const applyHistorySnapshot = (item: RequestHistory, snapshot: RequestHistorySnapshot): RequestHistory => ({
    ...item,
    id: snapshot.id,
    actualPath: snapshot.actualPath,
    actualBody: snapshot.actualBody,
    headers: snapshot.headers,
    transport: snapshot.transport,
    status: snapshot.status,
    statusCode: snapshot.statusCode,
    time: snapshot.time,
    responseBody: snapshot.responseBody,
    responseDecryptNotice: snapshot.responseDecryptNotice,
    requestPayloadEncoding: snapshot.requestPayloadEncoding,
    responsePayloadEncoding: snapshot.responsePayloadEncoding,
    timestamp: snapshot.timestamp,
});

const toHistoryPathSummary = (path?: string) => path?.split('?', 1)[0] || '';

const sensitiveHistoryKeyPattern = /token|password|secret|api[_-]?key|authorization|cookie|csrf|signature|^sign$|private[_-]?key|public[_-]?key|credential/i;
const persistedHistoryHeaderNames = new Set([
    'accept',
    'content-type',
    'x-app-id',
    'x-device-id',
    'x-key-lifecycle',
    'x-version-id',
]);

const redactHistoryData = (value: unknown): unknown => {
    if (Array.isArray(value)) {
        return value.map(redactHistoryData);
    }

    if (value && typeof value === 'object') {
        return Object.fromEntries(Object.entries(value).map(([key, entry]) => [
            key,
            sensitiveHistoryKeyPattern.test(key) ? '[REDACTED]' : redactHistoryData(entry),
        ]));
    }

    return value;
};

const toRedactedHistoryPayload = (value?: string): string | undefined => {
    if (!value) {
        return undefined;
    }

    try {
        return JSON.stringify(redactHistoryData(JSON.parse(value)), null, 2);
    } catch {
        return undefined;
    }
};

const toPersistedHistoryHeaders = (headers?: Record<string, string>): Record<string, string> | undefined => {
    if (!headers) {
        return undefined;
    }

    const safeHeaders = Object.fromEntries(Object.entries(headers).filter(([name]) =>
        persistedHistoryHeaderNames.has(name.toLowerCase())
    ));
    return Object.keys(safeHeaders).length > 0 ? safeHeaders : undefined;
};

// 刷新后的历史仅保存可读摘要，令牌、签名和原始密文不会落盘。
const toPersistedHistorySnapshot = (snapshot: RequestHistorySnapshot): RequestHistorySnapshot => ({
    id: snapshot.id,
    actualPath: toHistoryPathSummary(snapshot.actualPath) || undefined,
    headers: toPersistedHistoryHeaders(snapshot.headers),
    status: snapshot.status,
    statusCode: snapshot.statusCode,
    time: snapshot.time,
    responseBody: toRedactedHistoryPayload(snapshot.responseBody),
    requestPayloadEncoding: snapshot.requestPayloadEncoding,
    responsePayloadEncoding: snapshot.responsePayloadEncoding,
    timestamp: snapshot.timestamp,
});

const toPersistedHistoryItem = (item: RequestHistory): RequestHistory => {
    const snapshots = Array.isArray(item.snapshots) && item.snapshots.length > 0
        ? item.snapshots
        : [createHistorySnapshot(item)];

    return {
        id: item.id,
        method: item.method,
        name: item.name,
        path: toHistoryPathSummary(item.path),
        body: toRedactedHistoryPayload(item.body),
        actualPath: toHistoryPathSummary(item.actualPath) || undefined,
        count: item.count,
        status: item.status,
        statusCode: item.statusCode,
        time: item.time,
        transport: item.transport,
        requestPayloadEncoding: item.requestPayloadEncoding,
        responsePayloadEncoding: item.responsePayloadEncoding,
        timestamp: item.timestamp,
        snapshots: snapshots.map(toPersistedHistorySnapshot),
    };
};

// 从 localStorage 加载历史记录
const loadHistory = (): RequestHistory[] => {
    try {
        const saved = localStorage.getItem(HISTORY_STORAGE_KEY);
        if (!saved) {
            return [];
        }

        const parsed = JSON.parse(saved);
        if (!Array.isArray(parsed)) {
            return [];
        }

        const persistedHistory = parsed.map((item: RequestHistory) => toPersistedHistoryItem(item));
        localStorage.setItem(HISTORY_STORAGE_KEY, JSON.stringify(persistedHistory));

        return persistedHistory.map((item: RequestHistory) => {
            const snapshots = Array.isArray(item.snapshots) && item.snapshots.length > 0
                ? item.snapshots
                : [createHistorySnapshot(item)];
            const latestSnapshot = snapshots[0] ?? createHistorySnapshot(item);

            return {
                ...applyHistorySnapshot(item, latestSnapshot),
                snapshots,
                count: snapshots.length,
            };
        });
    } catch {
        return [];
    }
};

// 保存历史记录到 localStorage
const saveHistory = (history: RequestHistory[]) => {
    try {
        localStorage.setItem(HISTORY_STORAGE_KEY, JSON.stringify(history.map(toPersistedHistoryItem)));
    } catch {
        // 忽略存储错误
    }
};

const historyOwnerKey = `${userStore.user?.id || userStore.user?.username || 'anonymous'}:${userStore.token}`;
historyStore.restore(historyOwnerKey, loadHistory);
const { history: requestHistory } = storeToRefs(historyStore);
const historyDetailOpen = ref(false);
const historyDetailIndex = ref(0);
const historySnapshotIndex = ref(0);
const historyDetailTab = ref<'request' | 'response'>('request');

const selectedHistoryDetail = computed(() => requestHistory.value[historyDetailIndex.value] || null);
const selectedHistorySnapshots = computed(() => {
    const current = selectedHistoryDetail.value;
    if (!current) {
        return [];
    }

    return Array.isArray(current.snapshots) && current.snapshots.length > 0
        ? current.snapshots
        : [createHistorySnapshot(current)];
});
const selectedHistorySnapshot = computed(() =>
    selectedHistorySnapshots.value[historySnapshotIndex.value] || selectedHistorySnapshots.value[0] || null
);
const canViewOlderHistory = computed(() =>
    historySnapshotIndex.value < selectedHistorySnapshots.value.length - 1
);
const canViewNewerHistory = computed(() => historySnapshotIndex.value > 0);
const historyDetailPositionLabel = computed(() =>
    selectedHistorySnapshots.value.length > 0
        ? `${historySnapshotIndex.value + 1} / ${selectedHistorySnapshots.value.length}`
        : '0 / 0'
);

// 监听历史变化，自动保存
watch(requestHistory, (newHistory) => {
    saveHistory(newHistory);
}, { deep: true });

const clearToolProgressTimer = () => {
    if (toolProgressTimer) {
        clearTimeout(toolProgressTimer);
        toolProgressTimer = undefined;
    }
};

const showToolProgress = (
    message: string,
    type: ToolProgressType = 'processing',
    percent = type === 'processing' ? 20 : 100,
    autoHide = type !== 'processing'
) => {
    clearToolProgressTimer();
    toolProgress.value = {
        visible: true,
        message,
        type,
        percent: Math.min(Math.max(percent, 0), 100),
        indeterminate: type === 'processing' && percent <= 0,
        retracting: autoHide,
    };

    if (autoHide) {
        toolProgressTimer = setTimeout(() => {
            toolProgress.value.visible = false;
            toolProgressTimer = undefined;
        }, TOOL_PROGRESS_HIDE_DELAY);
    }
};

watch([allApiPaths, activeScope], () => {
    apiPaths.value = allApiPaths.value.filter(item => (item.scope || 'client') === activeScope.value);
    const selectedInScope = apiPaths.value.some(item => item.method === selectedMethod.value && item.path === selectedPath.value.trim());
    if (!selectedInScope && apiPaths.value[0]) {
        selectedMethod.value = apiPaths.value[0].method;
        selectedPath.value = apiPaths.value[0].path;
    }
}, { immediate: true });

const filteredApiPaths = computed(() => {
    const keyword = apiPathKeyword.value.trim().toLowerCase();
    if (!keyword) {
        return apiPaths.value;
    }

    return apiPaths.value.filter(item =>
        item.name.toLowerCase().includes(keyword) ||
        item.path.toLowerCase().includes(keyword) ||
        item.method.toLowerCase().includes(keyword)
    );
});

const quickApiCountLabel = computed(() => {
    if (!apiPathKeyword.value.trim()) {
        return `${apiPaths.value.length} 个`;
    }

    return `${filteredApiPaths.value.length} / ${apiPaths.value.length}`;
});

const trimmedPath = computed(() => selectedPath.value.trim());
const pathValidationMessage = computed(() => {
    if (!trimmedPath.value) {
        return '请输入接口路径';
    }

    if (!trimmedPath.value.startsWith('/')) {
        return '请输入以 / 开头的相对路径';
    }

    if (/\/:[^/]+/.test(trimmedPath.value)) {
        return '请先将路径中的占位参数替换为实际值';
    }

    return '';
});

const selectedAppId = computed(() => appStore.currentAppId || '');
const selectedClientVersion = computed(() =>
    clientVersions.value.find(item => item.version === clientVersionId.value.trim())
);
const selectedClientVersionKey = computed(() => selectedClientVersion.value?.version_key || '');
const isAppSelectorDisabled = computed(() => activeScope.value === 'admin');
const isClientPath = (path: string) =>
    path === '/ping' ||
    path.startsWith('/ping?') ||
    path.startsWith('/client') ||
    path.startsWith('/public/client');
const isClientAuthPath = (path: string) => path.startsWith('/client');
const shouldShowClientProtocol = computed(() => isClientPath(trimmedPath.value));
const canSendRequest = computed(() =>
    !isLoading.value &&
    !pathValidationMessage.value
);
const matchedApiItem = computed(() =>
    apiPaths.value.find(item => item.method === selectedMethod.value && item.path === trimmedPath.value)
);
const requestHintMessage = computed(() => {
    if (pathValidationMessage.value || !trimmedPath.value) {
        return '';
    }

    if (shouldShowClientProtocol.value && clientEncryptionModeLoadError.value) {
        return clientEncryptionModeLoadError.value;
    }

    if (matchedApiItem.value) {
        return matchedApiItem.value.auth
            ? `已匹配快捷接口：${matchedApiItem.value.name}，需要登录认证`
            : `已匹配快捷接口：${matchedApiItem.value.name}`;
    }

    return '当前为自定义接口路径，不在快捷列表中';
});

const normalizeClientEncryptionMode = (mode: unknown): ClientEncryptionMode | null => {
    if (mode === 'plain' || mode === 'stone' || mode === 'lightweight' || mode === 'static' || mode === 'dynamic') {
        return mode;
    }

    return null;
};

const loadClientAppConfig = async () => {
    const appId = selectedAppId.value;
    if (!appId || !shouldShowClientProtocol.value) {
        return;
    }

    const requestId = ++clientAppConfigRequestId;
    clientEncryptionModeLoading.value = true;
    clientEncryptionModeLoadError.value = '';

    try {
        const res = await api.get(`/apps/${appId}`);
        if (requestId !== clientAppConfigRequestId) {
            return;
        }

        const mode = normalizeClientEncryptionMode(res.data?.encryption_mode);
        if (!mode) {
            clientEncryptionModeLoadError.value = '当前应用配置无效，暂不能发送客户端请求';
            return;
        }

        clientEncryptionMode.value = mode;
        clientConsultKey.value = String(res.data?.x25519_public_key || res.data?.consult_key || '');
        if ((mode === 'static' || mode === 'dynamic') && !clientConsultKey.value) {
            clientEncryptionModeLoadError.value = '当前应用配置无效，暂不能发送客户端请求';
            return;
        }
    } catch {
        if (requestId !== clientAppConfigRequestId) {
            return;
        }

        clientEncryptionModeLoadError.value = '应用配置加载失败，暂不能发送客户端请求';
    } finally {
        if (requestId === clientAppConfigRequestId) {
            clientEncryptionModeLoading.value = false;
        }
    }
};

const selectDefaultClientVersion = () => {
    if (clientVersions.value.length === 0) {
        return;
    }

    const currentVersion = clientVersionId.value.trim();
    const hasCurrentVersion = clientVersions.value.some(item => item.version === currentVersion);
    if (hasCurrentVersion) {
        return;
    }

    const activeVersion = clientVersions.value.find(item => item.status === 'active');
    clientVersionId.value = activeVersion?.version || clientVersions.value[0]?.version || clientVersionId.value;
};

const loadClientVersions = async () => {
    const appId = selectedAppId.value;
    if (!appId || !shouldShowClientProtocol.value) {
        return;
    }

    const requestId = ++clientVersionsRequestId;
    clientVersionsLoading.value = true;
    clientVersionsLoadError.value = '';

    try {
        const res = await api.get(`/apps/${appId}/versions`);
        if (requestId !== clientVersionsRequestId) {
            return;
        }

        clientVersions.value = Array.isArray(res.data?.items) ? res.data.items : [];
        selectDefaultClientVersion();
    } catch {
        if (requestId !== clientVersionsRequestId) {
            return;
        }

        clientVersions.value = [];
        clientVersionsLoadError.value = '版本列表加载失败';
    } finally {
        if (requestId === clientVersionsRequestId) {
            clientVersionsLoading.value = false;
        }
    }
};

watch([selectedAppId, shouldShowClientProtocol], ([appId, showProtocol]) => {
    if (!appId || !showProtocol) {
        return;
    }

    loadClientVersions();
    loadClientAppConfig();
}, { immediate: true });

const sampleValueFactories: Array<{
    matches: (name: string) => boolean;
    value: () => unknown;
}> = [
    { matches: name => name === 'app_id', value: () => selectedAppId.value || 'app_001' },
    { matches: name => name === 'device_id', value: () => clientDeviceId.value },
    { matches: name => name === 'device_info', value: () => 'Windows 11' },
    { matches: name => name === 'client_version', value: () => clientVersionId.value },
    { matches: name => name.includes('password'), value: () => 'Test123456' },
    { matches: name => name === 'authcode' || name === 'username', value: () => 'test' },
    { matches: name => name.includes('email'), value: () => 'test@example.com' },
    { matches: name => name.includes('phone'), value: () => '13800000000' },
    { matches: name => name.includes('token'), value: () => 'token_xxx' },
    { matches: name => name.includes('card'), value: () => 'CARD-XXXX-XXXX' },
];

const getSampleValueForParam = (param: ApiParam) => {
    const name = param.name.toLowerCase();
    const type = (param.type || '').toLowerCase();
    const namedFactory = sampleValueFactories.find(factory => factory.matches(name));
    if (namedFactory) {
        return namedFactory.value();
    }
    if (name.includes('code') || name.includes('captcha')) {
        return '';
    }
    if (type === 'number' || type === 'integer') {
        return name.includes('page') ? 1 : 0;
    }
    if (type === 'boolean') {
        return false;
    }
    if (type === 'array') {
        return [];
    }
    if (type === 'object') {
        return Object.create(null);
    }
    return param.required ? `${param.name}_value` : '';
};

const buildRequestBodyFromParams = (apiItem: ApiPathItem) => {
    if (!canEditBody(apiItem.method) || !Array.isArray(apiItem.params) || apiItem.params.length === 0) {
        return '';
    }

    const pathParamNames = new Set(
        Array.from(apiItem.path.matchAll(/\/:([^/]+)/g)).map(match => match[1])
    );
    const bodyParams = apiItem.params.filter(param =>
        param.name &&
        !pathParamNames.has(param.name) &&
        !param.name.toLowerCase().startsWith('x-') &&
        param.name.toLowerCase() !== 'authorization'
    );
    if (bodyParams.length === 0) {
        return '';
    }

    const sample = bodyParams.reduce<Record<string, unknown>>((acc, param) => {
        acc[param.name] = getSampleValueForParam(param);
        return acc;
    }, {});
    return JSON.stringify(sample, null, 4);
};

const selectApi = (apiItem: ApiPathItem) => {
    selectedMethod.value = apiItem.method;
    selectedPath.value = apiItem.path;
    const nextBody = buildRequestBodyFromParams(apiItem);
    if (nextBody) {
        requestBody.value = nextBody;
        showToolProgress('已自动填入请求体样例', 'success');
    }
};

const getGroupScope = (group: ApiDocGroup): ApiScope =>
    group.scope || (group.id?.startsWith('admin-') ? 'admin' : 'client');

const normalizeApiPaths = (groups: ApiDocGroup[]): ApiPathItem[] => {
    const seen = new Set<string>();
    const items = groups
        .flatMap(group => (group.endpoints || []).map(endpoint => ({
            ...endpoint,
            scope: getGroupScope(group),
        })))
        .filter(endpoint => endpoint.scope === 'admin' || endpoint.path.startsWith('/client') || endpoint.path.startsWith('/public') || endpoint.path === '/ping')
        .filter(endpoint => {
            const key = `${endpoint.scope}:${endpoint.method}:${endpoint.path}`;
            if (seen.has(key)) {
                return false;
            }
            seen.add(key);
            return true;
        });

    return items.length > 0 ? items : allApiPaths.value;
};

const fetchApiPaths = async () => {
    loadingApiPaths.value = true;

    try {
        const res = await docsApi.get('/api');
        const groups = Array.isArray(res.data?.groups) ? res.data.groups : [];
        const items = normalizeApiPaths(groups);

        if (items.length > 0) {
            allApiPaths.value = items;
        } else {
            allApiPaths.value = fallbackScopedApiPaths;
        }
    } catch {
        allApiPaths.value = fallbackScopedApiPaths;
    } finally {
        loadingApiPaths.value = false;
    }
};

const canEditBody = (method: string) => ['POST', 'PUT', 'DELETE'].includes(method);
const stringifySnapshotBody = (body: unknown) => {
    if (body === undefined) {
        return '';
    }

    if (typeof body === 'string') {
        return body;
    }

    return JSON.stringify(body, null, 2);
};

const tryFormatJsonForDisplay = (value: string) => {
    try {
        return JSON.stringify(JSON.parse(value), null, 2);
    } catch {
        return null;
    }
};

const parseJsonForDisplay = (value: string) => tryFormatJsonForDisplay(value) || value;

const detectPlaintextResponse = (data: unknown) => {
    if (typeof data !== 'string') {
        return JSON.stringify(data, null, 2);
    }

    const directJson = tryFormatJsonForDisplay(data);
    if (directJson) {
        return directJson;
    }

    try {
        const base64Json = tryFormatJsonForDisplay(new TextDecoder().decode(base64ToBytes(data)));
        return base64Json || null;
    } catch {
        return null;
    }
};

const getResponsePayloadEncoding = (response: { data: unknown; headers?: unknown }): PayloadEncoding => {
    const isEncryptedResponse = getResponseHeader(response.headers, 'x-encrypted').toLowerCase() === 'true';
    return isEncryptedResponse && !detectPlaintextResponse(response.data) ? 'ciphertext' : 'plaintext';
};

const updateRequestPayloadEncoding = (snapshot?: RequestSnapshot) => {
    const encryptedMode = clientEncryptionMode.value === 'lightweight'
        || clientEncryptionMode.value === 'static'
        || clientEncryptionMode.value === 'dynamic';
    requestPayloadEncoding.value = snapshot?.transport === 'toolApi'
        && isClientAuthPath(snapshot.path)
        && encryptedMode
        ? 'ciphertext'
        : 'plaintext';
};

const formatHistoryDetailValue = (value: unknown) => {
    if (value === undefined || value === null || value === '') {
        return '无';
    }

    if (typeof value === 'string') {
        return parseJsonForDisplay(value);
    }

    return JSON.stringify(value, null, 2);
};

const captureClientSessionToken = (displayText: string) => {
    try {
        const parsed = JSON.parse(displayText) as { data?: { token?: unknown }; token?: unknown };
        const token = parsed.data?.token ?? parsed.token;
        if (typeof token === 'string' && token.trim()) {
            clientSessionToken.value = token.trim();
        }
    } catch {
        // 非 JSON 响应无需处理。
    }
};

const openHistoryDetail = (item?: RequestHistory) => {
    const nextIndex = item
        ? requestHistory.value.findIndex(historyItem => historyItem.id === item.id)
        : 0;
    historyDetailIndex.value = Math.max(0, nextIndex);
    historySnapshotIndex.value = 0;
    historyDetailTab.value = 'request';
    historyDetailOpen.value = requestHistory.value.length > 0;
};

const showOlderHistory = () => {
    if (canViewOlderHistory.value) {
        historySnapshotIndex.value += 1;
    }
};

const showNewerHistory = () => {
    if (canViewNewerHistory.value) {
        historySnapshotIndex.value -= 1;
    }
};

const createClientNonce = () => secureRandomBase64Url(16);

const buildClientProtocolHeaders = () => {
    const headers: Record<string, string> = {};

    if (selectedAppId.value) {
        headers['X-App-ID'] = selectedAppId.value;
    }
    headers['X-Timestamp'] = Math.floor(Date.now() / 1000).toString();
    headers['X-Nonce'] = createClientNonce();

    const deviceId = clientDeviceId.value.trim();
    if (deviceId) {
        headers['X-Device-ID'] = deviceId;
    }

    const versionId = clientVersionId.value.trim();
    if (versionId) {
        headers['X-Version-ID'] = versionId;
    }

    const sessionToken = clientSessionToken.value.trim();
    if (sessionToken) {
        headers['X-Session-Token'] = sessionToken;
    }

    if (clientKeyLifecycle.value) {
        headers['X-Key-Lifecycle'] = clientKeyLifecycle.value;
    }

    return headers;
};

const serializeRequestPlaintext = (body: unknown) => body === undefined ? '' : JSON.stringify(body);

const applyRequestSign = (path: string, plaintext: string, headers: Record<string, string>) => {
    const mode = clientEncryptionMode.value;
    // plain/stone 后端跳过 X-Sign 校验，签名仅对加密模式生效
    if (mode !== 'lightweight' && mode !== 'static' && mode !== 'dynamic') {
        return;
    }
    const versionKey = selectedClientVersionKey.value;
    if (!versionKey) {
        throw new Error('当前应用版本缺少 version_key，无法生成请求签名');
    }
    const timestamp = headers['X-Timestamp'];
    const nonce = headers['X-Nonce'];
    if (!timestamp || !nonce) {
        return;
    }
    const requestPath = path.split('?', 1)[0] || path;
    const signBody = plaintext || headers['X-Response-Pub-Key'] || '';
    headers['X-Sign'] = signRequest(requestPath, signBody, timestamp, nonce, versionKey);
};

const buildRawRequestConfig = (path: string, method = selectedMethod.value) => {
    const headers: Record<string, string> = isClientPath(path) ? buildClientProtocolHeaders() : {};

    if (method !== 'GET') {
        const csrfToken = localStorage.getItem('csrf_token');
        if (csrfToken) {
            headers['X-CSRF-Token'] = csrfToken;
        }
    }

    return { headers };
};

const prepareClientProtocolBody = async (path: string, body: unknown, headers: Record<string, string>) => {
    if (!isClientPath(path)) {
        return body;
    }

    if (clientEncryptionMode.value === 'lightweight') {
        if (body === undefined) {
            return body;
        }
        const versionKey = selectedClientVersionKey.value;
        if (!versionKey) {
            throw new Error('当前应用配置无效，暂不能发送客户端请求');
        }

        return encryptLightweightBody(JSON.stringify(body), versionKey);
    }

    if (clientEncryptionMode.value === 'static' || clientEncryptionMode.value === 'dynamic') {
        const appId = headers['X-App-ID'] || selectedAppId.value;
        const timestamp = headers['X-Timestamp'];
        if (!appId || !timestamp || !clientConsultKey.value) {
            throw new Error('当前应用配置无效，暂不能发送客户端请求');
        }

        if (body === undefined) {
            if (!isClientAuthPath(path)) {
                return body;
            }
            const keypair = createX25519KeyPair();
            headers['X-Response-Pub-Key'] = keypair.publicKey;
            lastClientCryptoContext.value = {
                mode: clientEncryptionMode.value,
                appId,
                timestamp,
                privateKey: keypair.privateKey,
                sharedSecret: new Uint8Array(),
            };
            return body;
        }

        const encrypted = await encryptX25519Body(
            JSON.stringify(body),
            clientConsultKey.value,
            appId,
            timestamp,
            clientEncryptionMode.value,
        );
        lastClientCryptoContext.value = {
            mode: clientEncryptionMode.value,
            appId,
            timestamp,
            privateKey: encrypted.privateKey,
            sharedSecret: encrypted.sharedSecret,
        };
        return encrypted.body;
    }

    return body;
};

const getResponseHeader = (headers: unknown, name: string) => {
    if (!headers || typeof headers !== 'object') {
        return '';
    }

    const headersWithGet = headers as { get?: (key: string) => unknown } & Record<string, unknown>;
    const directValue = headersWithGet.get?.(name) ?? headersWithGet[name] ?? headersWithGet[name.toLowerCase()];
    if (Array.isArray(directValue)) {
        return String(directValue[0] || '');
    }

    return directValue === undefined || directValue === null ? '' : String(directValue);
};

const getResponseBodyText = (data: unknown) => {
    if (typeof data === 'string') {
        return data;
    }

    return JSON.stringify(data);
};

const formatResponseData = async (response: { data: unknown; headers?: unknown }) => {
    const encryptedHeader = getResponseHeader(response.headers, 'x-encrypted').toLowerCase();
    const responseMode = getResponseHeader(response.headers, 'x-encryption-mode') as ClientEncryptionMode | '';
    const isEncryptedResponse = encryptedHeader === 'true';

    if (!isEncryptedResponse) {
        responseDecryptNotice.value = '';
        return JSON.stringify(response.data, null, 2);
    }

    const plaintextResponse = detectPlaintextResponse(response.data);
    if (plaintextResponse) {
        responseDecryptNotice.value = '响应头标记为加密，但正文为明文，未执行自动解密';
        return plaintextResponse;
    }

    if (responseMode === 'lightweight') {
        const versionKey = selectedClientVersionKey.value;
        if (!versionKey) {
            responseDecryptNotice.value = '响应已加密，但当前版本缺少 version_key，无法自动解密';
            return getResponseBodyText(response.data);
        }

        try {
            const plaintext = decryptLightweightBody(getResponseBodyText(response.data), versionKey);
            responseDecryptNotice.value = '已自动解密 lightweight 响应';
            return parseJsonForDisplay(plaintext);
        } catch {
            responseDecryptNotice.value = '响应已加密，但自动解密失败';
            return getResponseBodyText(response.data);
        }
    }

    if (responseMode === 'static' || responseMode === 'dynamic') {
        const context = lastClientCryptoContext.value;
        if (!context || context.mode !== responseMode) {
            responseDecryptNotice.value = '响应已加密，但缺少本次请求密钥上下文，无法自动解密';
            return getResponseBodyText(response.data);
        }

        try {
            const responseLifecycle = getResponseHeader(response.headers, 'x-key-lifecycle');
            const responseTimestamp = getResponseHeader(response.headers, 'x-timestamp') || context.timestamp;
            const plaintext = responseMode === 'dynamic' && responseLifecycle === 'session'
                ? await decryptX25519BodyWithSharedSecret(
                    getResponseBodyText(response.data),
                    context.sharedSecret,
                    context.appId,
                    responseTimestamp,
                    responseMode,
                )
                : await decryptX25519Body(
                    getResponseBodyText(response.data),
                    context.privateKey,
                    context.appId,
                    responseTimestamp,
                    responseMode,
                );
            responseDecryptNotice.value = `已自动解密 ${responseMode} 响应`;
            return parseJsonForDisplay(plaintext);
        } catch {
            responseDecryptNotice.value = '响应已加密，但自动解密失败';
            return getResponseBodyText(response.data);
        }
    }

    responseDecryptNotice.value = `响应为 ${responseMode || '未知模式'} 加密，暂不能自动解密`;
    return getResponseBodyText(response.data);
};

const getErrorResponseForDecryption = (error: unknown): { data: unknown; headers?: unknown } | null => {
    if (!error || typeof error !== 'object' || !('response' in error)) {
        return null;
    }

    const response = (error as { response?: { data?: unknown; headers?: unknown } }).response;
    if (!response || getResponseHeader(response.headers, 'x-encrypted').toLowerCase() !== 'true') {
        return null;
    }

    return { data: response.data, headers: response.headers };
};

const isPlainRecord = (value: unknown): value is Record<string, unknown> =>
    typeof value === 'object' && value !== null && !Array.isArray(value);

const hasAppIdInPath = (path: string) => {
    const queryStart = path.indexOf('?');
    if (queryStart === -1) {
        return false;
    }

    return new URLSearchParams(path.slice(queryStart + 1)).has('app_id');
};

const appendAppIdToPath = (path: string, appId: string) => {
    if (hasAppIdInPath(path)) {
        return path;
    }

    const queryStart = path.indexOf('?');
    const basePath = queryStart === -1 ? path : path.slice(0, queryStart);
    const query = queryStart === -1 ? '' : path.slice(queryStart + 1);
    const params = new URLSearchParams(query);
    params.set('app_id', appId);
    const nextQuery = params.toString();
    return nextQuery ? `${basePath}?${nextQuery}` : basePath;
};

const shouldAppendAppIdToRequest = (path: string) =>
    isClientPath(path) || matchedApiItem.value?.params?.some(param => param.name === 'app_id');

const prepareAppScopedRequest = (path: string, body: unknown, method = selectedMethod.value) => {
    const appId = selectedAppId.value;
    if (!appId || hasAppIdInPath(path) || !shouldAppendAppIdToRequest(path)) {
        return { path, body };
    }

    const hasBodyAppId = isPlainRecord(body) && Object.prototype.hasOwnProperty.call(body, 'app_id');
    if (hasBodyAppId) {
        return { path, body };
    }

    if (method === 'GET' || method === 'DELETE') {
        return { path: appendAppIdToPath(path, appId), body };
    }

    if (isPlainRecord(body)) {
        return { path, body: { ...body, app_id: appId } };
    }

    return { path: appendAppIdToPath(path, appId), body };
};

const sendByMethod = (
    client: typeof api | typeof toolApi,
    path: string,
    body: unknown,
    config?: Record<string, unknown>,
    method = selectedMethod.value,
) => {
    switch (method) {
        case 'GET':
            return client.get(path, config);
        case 'POST':
            return client.post(path, body, config);
        case 'PUT':
            return client.put(path, body, config);
        case 'DELETE':
            return body === undefined
                ? client.delete(path, config)
                : client.delete(path, { ...(config || {}), data: body });
        default:
            return client.get(path, config);
    }
};

interface PreparedRequestBody {
    valid: boolean;
    value: unknown;
}

const parseRequestBody = (): PreparedRequestBody => {
    if (!canEditBody(selectedMethod.value) || !requestBody.value.trim()) {
        return { valid: true, value: undefined };
    }

    try {
        return { valid: true, value: JSON.parse(requestBody.value) };
    } catch {
        showToolProgress('请求体 JSON 格式错误', 'warning');
        return { valid: false, value: undefined };
    }
};

interface PreparedRequest {
    client: typeof api | typeof toolApi;
    path: string;
    body: unknown;
    config?: Record<string, unknown>;
    snapshot: RequestSnapshot;
}

const prepareClientRequest = async (
    path: string,
    body: unknown,
): Promise<PreparedRequest> => {
    const config = buildRawRequestConfig(path);
    const plaintext = serializeRequestPlaintext(body);
    const encryptedBody = await prepareClientProtocolBody(path, body, config.headers);
    applyRequestSign(path, plaintext, config.headers);
    return {
        client: toolApi,
        path,
        body: encryptedBody,
        config,
        snapshot: {
            path,
            body: stringifySnapshotBody(encryptedBody),
            headers: config.headers,
            transport: 'toolApi',
        },
    };
};

const prepareApiRequest = async (
    path: string,
    body: unknown,
): Promise<PreparedRequest> => ({
    client: api,
    path,
    body,
    snapshot: {
        path,
        body: stringifySnapshotBody(body),
        headers: {},
        transport: 'api',
    },
});

const ensureClientProtocolReady = async () => {
    if (!shouldShowClientProtocol.value) {
        return true;
    }

    if (!selectedAppId.value) {
        showToolProgress('请先选择应用', 'warning');
        return false;
    }

    showToolProgress('正在获取应用配置', 'processing', 34);
    await loadClientAppConfig();
    await loadClientVersions();

    if (clientEncryptionModeLoadError.value) {
        showToolProgress(clientEncryptionModeLoadError.value, 'error');
        return false;
    }

    if (clientEncryptionMode.value !== 'plain' && clientEncryptionMode.value !== 'stone' && !selectedClientVersionKey.value) {
        showToolProgress('当前应用版本配置无效', 'error');
        return false;
    }

    showToolProgress('应用配置已就绪', 'processing', 52);
    return true;
};

const needsClientSession = () =>
    shouldShowClientProtocol.value &&
    !!matchedApiItem.value?.auth &&
    !clientSessionToken.value.trim() &&
    !['/client/login', '/client/trial-login'].includes(trimmedPath.value);

const performAutoTrialLogin = async () => {
    let path = '/client/trial-login';
    let body: unknown = {
        device_id: clientDeviceId.value,
        device_info: 'Windows 11',
        client_version: clientVersionId.value,
    };
    ({ path, body } = prepareAppScopedRequest(path, body, 'POST'));

    const config = buildRawRequestConfig(path, 'POST');
    const plaintext = serializeRequestPlaintext(body);
    const encryptedBody = await prepareClientProtocolBody(path, body, config.headers);
    applyRequestSign(path, plaintext, config.headers);
    const response = await toolApi.post(path, encryptedBody, config);
    const displayText = await formatResponseData(response);
    captureClientSessionToken(displayText);

    if (!clientSessionToken.value.trim()) {
        throw new Error('自动登录响应缺少会话令牌');
    }
};

const resetResponseState = () => {
    responseData.value = null;
    responseStatus.value = null;
    responseStatusCode.value = 0;
    responseTime.value = 0;
    responseDecryptNotice.value = '';
    requestPayloadEncoding.value = null;
    responsePayloadEncoding.value = null;
    lastClientCryptoContext.value = null;
};

const prepareRequest = async (path: string, body: unknown): Promise<PreparedRequest> => {
    if (path.startsWith('/api/v1')) {
        const normalizedPath = path.replace(/^\/api\/v1/, '') || '/';
        return prepareApiRequest(normalizedPath, body);
    }

    return prepareClientRequest(path, body);
};

const showRequestError = async (error: unknown, snapshot?: RequestSnapshot) => {
    const encryptedResponse = getErrorResponseForDecryption(error);
    responsePayloadEncoding.value = encryptedResponse
        ? getResponsePayloadEncoding(encryptedResponse)
        : 'plaintext';
    responseData.value = encryptedResponse
        ? await formatResponseData(encryptedResponse)
        : formatHttpErrorResponse(error);
    updateRequestPayloadEncoding(snapshot);
};

const sendRequest = async () => {
    if (pathValidationMessage.value) {
        showToolProgress(pathValidationMessage.value, 'warning');
        return;
    }

    isLoading.value = true;
    resetResponseState();
    const startTime = Date.now();
    let snapshot: RequestSnapshot | undefined;

    try {
        showToolProgress('正在准备请求', 'processing', 14);
        if (shouldShowClientProtocol.value && !(await ensureClientProtocolReady())) {
            return;
        }

        if (needsClientSession()) {
            showToolProgress('未登录，正在自动登录', 'processing', 66);
            try {
                await performAutoTrialLogin();
                showToolProgress('自动登录成功，继续发送请求', 'processing', 76);
            } catch {
                showToolProgress('自动登录失败，请先调用登录接口', 'error');
                return;
            }
        }

        const parsedBody = parseRequestBody();
        if (!parsedBody.valid) {
            return;
        }
        const prepared = prepareAppScopedRequest(trimmedPath.value, parsedBody.value);
        let request: PreparedRequest;
        try {
            request = await prepareRequest(prepared.path, prepared.body);
        } catch (error) {
            showToolProgress(error instanceof Error ? error.message : '客户端请求加密失败', 'error');
            return;
        }
        snapshot = request.snapshot;
        const response = await sendByMethod(request.client, request.path, request.body, request.config);
        const endTime = Date.now();
        responseTime.value = endTime - startTime;
        responseStatus.value = 'success';
        responseStatusCode.value = response.status;
        updateRequestPayloadEncoding(snapshot);
        responsePayloadEncoding.value = getResponsePayloadEncoding(response);
        responseData.value = await formatResponseData(response);
        captureClientSessionToken(responseData.value);
        showToolProgress('请求完成', 'success');
        addToHistory('success', response.status, snapshot);
    } catch (error: unknown) {
        responseTime.value = Date.now() - startTime;
        responseStatus.value = 'error';
        responseStatusCode.value = getErrorStatus(error) || 0;
        await showRequestError(error, snapshot);
        showToolProgress('请求失败', 'error');
        addToHistory('error', getErrorStatus(error) || 0, snapshot);
    } finally {
        isLoading.value = false;
    }
};

const addToHistory = (status: 'success' | 'error', statusCode: number, snapshot?: RequestSnapshot) => {
    const nextId = Date.now();
    const nextTimestamp = new Date().toLocaleTimeString('zh-CN', { hour12: false });
    const nextItem: RequestHistory = {
        id: nextId,
        method: selectedMethod.value,
        name: matchedApiItem.value?.name,
        path: trimmedPath.value,
        body: canEditBody(selectedMethod.value) ? requestBody.value : '',
        actualPath: snapshot?.path,
        actualBody: snapshot?.body,
        headers: snapshot?.headers,
        transport: snapshot?.transport,
        count: 1,
        status,
        statusCode,
        time: responseTime.value,
        responseBody: responseData.value || '',
        responseDecryptNotice: responseDecryptNotice.value || '',
        requestPayloadEncoding: requestPayloadEncoding.value || undefined,
        responsePayloadEncoding: responsePayloadEncoding.value || undefined,
        timestamp: nextTimestamp
    };
    const nextSnapshot = createHistorySnapshot(nextItem);
    nextItem.snapshots = [nextSnapshot];

    const latestItem = requestHistory.value[0];
    if (
        latestItem &&
        latestItem.method === nextItem.method &&
        latestItem.path === nextItem.path &&
        (latestItem.body || '') === (nextItem.body || '')
    ) {
        if (!latestItem.name && nextItem.name) {
            latestItem.name = nextItem.name;
        }
        const snapshots = Array.isArray(latestItem.snapshots) && latestItem.snapshots.length > 0
            ? latestItem.snapshots
            : [createHistorySnapshot(latestItem)];
        latestItem.snapshots = [nextSnapshot, ...snapshots].slice(0, 20);
        latestItem.count = latestItem.snapshots.length;
        Object.assign(latestItem, applyHistorySnapshot(latestItem, nextSnapshot));
        return;
    }

    requestHistory.value.unshift(nextItem);

    if (requestHistory.value.length > 20) {
        requestHistory.value.pop();
    }
};

const copyResponse = () => {
    if (responseData.value) {
        navigator.clipboard.writeText(responseData.value);
        toast.success('已复制');
    }
};

const clearHistory = () => {
    requestHistory.value = [];
    localStorage.removeItem(HISTORY_STORAGE_KEY);
    historyDetailOpen.value = false;
    historyDetailIndex.value = 0;
    historySnapshotIndex.value = 0;
    toast.success('历史已清空');
};

const removeHistoryItem = (id: number) => {
    const nextHistory = requestHistory.value.filter(item => item.id !== id);
    if (nextHistory.length === requestHistory.value.length) {
        return;
    }

    requestHistory.value = nextHistory;
    if (requestHistory.value.length === 0) {
        historyDetailOpen.value = false;
        historyDetailIndex.value = 0;
        historySnapshotIndex.value = 0;
    } else if (historyDetailIndex.value >= requestHistory.value.length) {
        historyDetailIndex.value = requestHistory.value.length - 1;
        historySnapshotIndex.value = 0;
    }
    toast.deleted('已删除历史记录');
};

const formatBody = () => {
    try {
        const parsed = JSON.parse(requestBody.value);
        requestBody.value = JSON.stringify(parsed, null, 4);
        toast.success('格式化成功');
    } catch {
        toast.warning('JSON格式错误');
    }
};

onMounted(() => {
    syncCompactDocsToolsViewport();
    window.addEventListener('resize', syncCompactDocsToolsViewport);
    if (appStore.apps.length === 0) {
        appStore.refreshApps();
    }
    fetchApiPaths();
});

onUnmounted(() => {
    window.removeEventListener('resize', syncCompactDocsToolsViewport);
    clearToolProgressTimer();
});
</script>

<template>
    <div data-testid="docs-tools-page" class="flex min-h-0 flex-1 flex-col overflow-hidden animate-in fade-in duration-300 md:flex-row">
        <Teleport to="body">
            <Transition name="tool-progress">
                <div
                    v-if="toolProgress.visible"
                    class="pointer-events-none fixed top-4 left-1/2 z-[100] w-[min(90vw,28rem)] -translate-x-1/2"
                    aria-live="polite"
                >
                    <div
                        :class="cn(
                            'overflow-hidden rounded-lg border bg-popover/95 px-3 py-2 shadow-lg backdrop-blur-md',
                            toolProgress.type === 'success' && 'border-green-500/30',
                            toolProgress.type === 'warning' && 'border-amber-500/30',
                            toolProgress.type === 'error' && 'border-red-500/30',
                            (toolProgress.type === 'info' || toolProgress.type === 'processing') && 'border-blue-500/30'
                        )"
                    >
                        <div class="mb-2 flex items-center justify-between gap-3 text-xs font-medium text-popover-foreground">
                            <span class="flex min-w-0 items-center gap-2">
                                <span
                                    :class="cn(
                                        'flex h-6 w-6 shrink-0 items-center justify-center rounded-md',
                                        toolProgress.type === 'success' && 'bg-green-500/10 text-green-500',
                                        toolProgress.type === 'warning' && 'bg-amber-500/10 text-amber-500',
                                        toolProgress.type === 'error' && 'bg-red-500/10 text-red-500',
                                        (toolProgress.type === 'info' || toolProgress.type === 'processing') && 'bg-blue-500/10 text-blue-500'
                                    )"
                                >
                                    <component
                                        :is="
                                            toolProgress.type === 'success'
                                                ? CheckCircle
                                                : toolProgress.type === 'error'
                                                    ? XCircle
                                                    : toolProgress.type === 'warning'
                                                        ? AlertTriangle
                                                        : toolProgress.type === 'processing'
                                                            ? RefreshCw
                                                            : Clock
                                        "
                                        :class="cn('h-4 w-4', toolProgress.type === 'processing' && 'animate-spin')"
                                    />
                                </span>
                                <span class="min-w-0 truncate">{{ toolProgress.message }}</span>
                            </span>
                            <span
                                v-if="!toolProgress.indeterminate"
                                class="shrink-0 tabular-nums text-muted-foreground"
                            >
                                {{ toolProgress.percent }}%
                            </span>
                        </div>
                        <progress
                            class="sr-only"
                            role="progressbar"
                            :aria-label="toolProgress.message"
                            :aria-valuemin="0"
                            :aria-valuemax="100"
                            :aria-valuenow="toolProgress.indeterminate ? undefined : toolProgress.percent"
                            :max="100"
                            :value="toolProgress.indeterminate ? undefined : toolProgress.percent"
                        />
                        <div class="h-1.5 overflow-hidden rounded-full bg-muted" aria-hidden="true">
                            <div
                                :class="cn(
                                    'h-full rounded-full transition-all duration-300 ease-out',
                                    toolProgress.type === 'success' && 'bg-green-500',
                                    toolProgress.type === 'warning' && 'bg-amber-500',
                                    toolProgress.type === 'error' && !toolProgress.retracting && 'bg-red-500',
                                    (toolProgress.type === 'info' || toolProgress.type === 'processing') && 'bg-blue-500',
                                    toolProgress.indeterminate && 'tool-progress-bar-indeterminate',
                                    toolProgress.retracting && toolProgress.type !== 'error' && 'tool-progress-bar-retract',
                                    toolProgress.retracting && toolProgress.type === 'error' && 'tool-progress-bar-wave-retract'
                                )"
                                :style="toolProgress.indeterminate ? undefined : { width: toolProgress.retracting ? '100%' : `${toolProgress.percent}%` }"
                            />
                        </div>
                    </div>
                </div>
            </Transition>
        </Teleport>

        <Teleport to="#page-header-actions" defer>
            <Label id="docs-tools-app-selector-label" for="docs-tools-app-selector" class="sr-only">选择应用</Label>
            <Select
                v-if="!appStore.loading && appStore.apps.length > 0"
                id="docs-tools-app-selector"
                :model-value="appStore.currentAppId || ''"
                :disabled="isAppSelectorDisabled"
                @update:model-value="(value) => appStore.setCurrentApp(value ? String(value) : null)"
            >
                <SelectTrigger
                    id="docs-tools-app-selector-trigger"
                    aria-labelledby="docs-tools-app-selector-label"
                    :class="cn(
                        'mr-2 h-8 w-36 text-xs sm:mr-0 sm:min-w-0 sm:flex-1 xl:mr-2 xl:w-36 xl:flex-none',
                        isAppSelectorDisabled && 'cursor-not-allowed opacity-60'
                    )"
                >
                    <Package class="w-3.5 h-3.5 mr-2 text-muted-foreground" />
                    <SelectValue placeholder="选择应用" />
                </SelectTrigger>
                <SelectContent>
                    <SelectItem
                        v-for="app in appStore.apps"
                        :key="app.app_id"
                        :value="app.app_id"
                        class="text-xs"
                    >
                        {{ app.name }}
                    </SelectItem>
                </SelectContent>
            </Select>
            <div v-else-if="appStore.loading" class="mr-2 flex h-8 w-36 shrink-0 items-center justify-center text-xs text-muted-foreground sm:mr-0 sm:min-w-0 sm:flex-1 xl:mr-2 xl:w-36 xl:flex-none">
                加载中...
            </div>
            <div class="mr-2 w-36 shrink-0 sm:mr-0 max-sm:translate-x-2">
                <FilterTabs
                    v-model="activeScope"
                    :options="scopeTabOptions"
                    ariaLabel="筛选接口范围"
                    test-id="docs-tools-scope-tabs"
                    class="w-full"
                    list-class="grid w-full grid-cols-2 rounded-lg border border-border/50 bg-background/70 p-1"
                    trigger-class="px-2 py-1.5 text-xs"
                />
            </div>
        </Teleport>

        <div data-testid="docs-tools-compact-top-spacer" aria-hidden="true" class="h-3 shrink-0 max-sm:h-1.5 md:hidden"></div>

        <div
            :ref="setDocsToolsMobileScroll"
            data-testid="docs-tools-mobile-scroll"
            class="min-h-0 flex-1 overflow-x-hidden overflow-y-auto md:contents"
        >
            <!-- 左侧请求区 -->
            <div data-testid="docs-tools-request-section" class="flex min-w-0 w-full flex-col border-r-0 md:flex-1">
                <div :ref="setDocsToolsContentScroll" data-testid="docs-tools-content-scroll" class="flex-1 overflow-visible px-3 pb-3 pt-0 md:overflow-y-auto md:p-4">
                    <div :ref="docsToolsScrollbarAlignment.setContentContainer" data-testid="docs-tools-content" class="min-w-0 space-y-4">
                        <DocsRequestEditorPanel
                            v-model:selected-method="selectedMethod"
                            v-model:selected-path="selectedPath"
                            v-model:request-body="requestBody"
                            v-model:api-path-keyword="apiPathKeyword"
                            :methods="methods"
                            :filtered-api-paths="filteredApiPaths"
                            :quick-api-count-label="quickApiCountLabel"
                            :loading-api-paths="loadingApiPaths"
                            :can-send-request="canSendRequest"
                            :is-loading="isLoading"
                            :path-validation-message="pathValidationMessage"
                            :request-hint-message="requestHintMessage"
                            :show-request-body="canEditBody(selectedMethod)"
                            @select-api="selectApi"
                            @send-request="sendRequest"
                            @format-body="formatBody"
                        />

                        <DocsResponsePanel
                            :response-data="responseData"
                            :response-status="responseStatus"
                            :response-status-code="responseStatusCode"
                            :response-time="responseTime"
                            :request-payload-encoding="requestPayloadEncoding"
                            :response-payload-encoding="responsePayloadEncoding"
                            :is-loading="isLoading"
                            @copy-response="copyResponse"
                        />
                    </div>
                </div>
            </div>

            <DocsHistoryPanel
                :request-history="requestHistory"
                :history-card-style="docsToolsHistoryCardStyle"
                @clear-history="clearHistory"
                @remove-history-item="removeHistoryItem"
                @open-history-detail="openHistoryDetail"
            />
        </div>

        <DocsHistoryDetailDialog
            v-model:open="historyDetailOpen"
            v-model:history-detail-tab="historyDetailTab"
            :selected-history-detail="selectedHistoryDetail"
            :selected-history-snapshot="selectedHistorySnapshot"
            :history-detail-position-label="historyDetailPositionLabel"
            :can-view-older-history="canViewOlderHistory"
            :can-view-newer-history="canViewNewerHistory"
            :format-history-detail-value="formatHistoryDetailValue"
            @show-older-history="showOlderHistory"
            @show-newer-history="showNewerHistory"
        />
    </div>
</template>

<style scoped>
.tool-progress-enter-active {
    animation: tool-progress-in 0.22s ease-out;
}

.tool-progress-leave-active {
    animation: tool-progress-out 0.18s ease-in forwards;
}

.tool-progress-bar-indeterminate {
    width: 42%;
    animation: tool-progress-indeterminate 1.1s ease-in-out infinite;
}

.tool-progress-bar-retract {
    transform-origin: left center;
    animation: tool-progress-retract 3s linear forwards;
}

.tool-progress-bar-wave-retract {
    background-color: transparent;
    background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='24' height='6' viewBox='0 0 24 6'%3E%3Cpath d='M0 3 Q3 0 6 3 T12 3 T18 3 T24 3' fill='none' stroke='%23ef4444' stroke-width='2' stroke-linecap='round'/%3E%3C/svg%3E");
    background-repeat: repeat-x;
    background-size: 24px 6px;
    transform-origin: left center;
    animation: tool-progress-wave-retract 3s linear forwards;
}

@keyframes tool-progress-in {
    from {
        opacity: 0;
        transform: translate(-50%, -12px) scale(0.96);
    }
    to {
        opacity: 1;
        transform: translate(-50%, 0) scale(1);
    }
}

@keyframes tool-progress-out {
    from {
        opacity: 1;
        transform: translate(-50%, 0) scale(1);
    }
    to {
        opacity: 0;
        transform: translate(-50%, -8px) scale(0.96);
    }
}

@keyframes tool-progress-retract {
    from {
        transform: scaleX(1);
    }
    to {
        transform: scaleX(0);
    }
}

@keyframes tool-progress-wave-retract {
    from {
        background-position-x: 0;
        transform: scaleX(1);
    }
    to {
        background-position-x: -96px;
        transform: scaleX(0);
    }
}

@keyframes tool-progress-indeterminate {
    0% {
        transform: translateX(-120%);
    }
    50% {
        transform: translateX(70%);
    }
    100% {
        transform: translateX(240%);
    }
}
</style>
