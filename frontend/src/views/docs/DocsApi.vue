/******************************************************************************
 *  File: frontend/src/views/docs/DocsApi.vue
 *  Description: Vue component DocsApi for DocsApi, with script setup and template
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
import { ref, computed, onBeforeUnmount, onMounted, watch, type ComponentPublicInstance } from 'vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import FilterTabs from '@/components/FilterTabs.vue';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import {
    Dialog,
    DialogContent,
    DialogHeader,
    DialogTitle,
    DialogFooter,
} from '@/components/ui/dialog';
import {
    Code2, Search, ChevronRight, ChevronDown, Copy, Lock,
    CheckCircle, AlertCircle, ArrowLeft, ArrowRight, CircleHelp, Hash, Loader2, MessageSquare,
    ShieldCheck, CircleDot, Activity, Database, CircleX, GitBranch, AlertTriangle,
    Edit2, Shuffle, RefreshCw
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { useToast } from '@/composables/useToast';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import api, { docsApi } from '@/lib/axios';
import { getErrorMessage, getLoadErrorMessage } from '@/utils/errors';

const toast = useToast();
const { isWideDesktopViewport } = useAdminViewport();
const docsApiScrollbarAlignment = useScrollbarContentAlignment();
const docsApiContentScroll = ref<HTMLElement | null>(null);
const docsApiDetailPane = ref<HTMLElement | null>(null);
const isCompactDocsViewport = ref(false);
const compactScrollbarCompensationStyle = computed(() => {
    if (!isCompactDocsViewport.value || docsApiScrollbarAlignment.scrollbarWidth.value === 0) return undefined;
    return { marginRight: `-${docsApiScrollbarAlignment.scrollbarWidth.value}px` };
});

function syncCompactDocsViewport() {
    isCompactDocsViewport.value = window.innerWidth < 768;
    syncDocsApiScrollContainer();
}

function syncDocsApiScrollContainer() {
    docsApiScrollbarAlignment.setScrollContainer(
        isCompactDocsViewport.value ? docsApiContentScroll.value : docsApiDetailPane.value
    );
}

function setDocsApiContentScroll(element: Element | ComponentPublicInstance | null) {
    docsApiContentScroll.value = element instanceof HTMLElement ? element : null;
    syncDocsApiScrollContainer();
}

function setDocsApiDetailPane(element: Element | ComponentPublicInstance | null) {
    docsApiDetailPane.value = element instanceof HTMLElement ? element : null;
    syncDocsApiScrollContainer();
}

interface ApiParam {
    name: string;
    type: string;
    required: boolean;
    location?: 'header' | 'query' | 'path' | 'body';
    schema?: string;
    requirement?: 'required' | 'conditional' | 'optional';
    help?: string;
    constraint?: ApiFieldConstraint;
    desc: string;
}

interface ApiFieldConstraint {
    enum?: string[];
    format?: string;
    minimum?: number;
    maximum?: number;
    unit?: string;
    sensitive?: boolean;
}

interface ApiResponseSchemaField {
    name: string;
    type: string;
    required: boolean;
    desc?: string;
    help?: string;
    constraint?: ApiFieldConstraint;
    fields?: ApiResponseSchemaField[];
}

interface ApiEndpointWorkflowLink {
    path: string;
    name: string;
    label: string;
}

interface ApiEndpointWorkflow {
    previous?: ApiEndpointWorkflowLink[];
    next?: ApiEndpointWorkflowLink[];
}

interface ApiEndpointErrorGuidance {
    code: number;
    condition: string;
    action: string;
}

interface ApiEndpointExamples {
    request?: string;
    success: string;
    failure: string;
    failure_code: number;
}

interface ApiEndpointLifecycle {
    since: string;
    deprecated?: boolean;
    deprecation_message?: string;
    replacement_path?: string;
}

interface ApiEndpoint {
    method: 'GET' | 'POST' | 'PUT' | 'DELETE';
    path: string;
    name: string;
    desc: string;
    auth: boolean;
    auth_profile?: 'client_bootstrap';
    session_requirement?: 'none';
    request_payload_mode?: ApiPayloadMode;
    response_payload_mode?: ApiPayloadMode;
    params?: ApiParam[];
    response?: string;
    response_schema?: ApiResponseSchemaField[];
    workflow?: ApiEndpointWorkflow;
    error_guidance?: ApiEndpointErrorGuidance[];
    examples?: ApiEndpointExamples;
    lifecycle?: ApiEndpointLifecycle;
}

type ApiScope = 'client' | 'admin';
type ApiPayloadMode = 'plain' | 'encrypted';

interface ApiGroup {
    id: string;
    name: string;
    desc: string;
    scope?: ApiScope;
    endpoints: ApiEndpoint[];
}

interface ErrorCodeGroup {
    group: string;
    range: string;
    codes: ErrorCode[];
}

interface ErrorCode {
    code: number;
    message: string;
}

interface HeaderInfo {
    name: string;
    required: boolean;
    desc: string;
}

interface SignAlgorithm {
    name: string;
    steps: string[];
    example: string;
}

interface App {
    app_id: string;
    name: string;
}

// 数据
const loading = ref(true);
const isRefreshing = ref(false);
const loadError = ref('');
const apiGroups = ref<ApiGroup[]>([]);
const errorCodes = ref<ErrorCodeGroup[]>([]);
const headers = ref<HeaderInfo[]>([]);
const signAlgorithm = ref<SignAlgorithm | null>(null);

// 状态码映射相关
const apps = ref<App[]>([]);
const appsLoadError = ref('');
const selectedAppId = ref<string>('__global__');
const mappings = ref<Record<number, number>>({});
const loadingMappings = ref(false);
const mappingsLoadError = ref('');
const editDialogOpen = ref(false);
const editingCode = ref<ErrorCode | null>(null);
const editingMappedCode = ref<number>(0);
const saving = ref(false);
const generating = ref(false);

// 状态
const searchQuery = ref('');
const expandedGroups = ref<string[]>(['auth']);
const selectedEndpoint = ref<ApiEndpoint | null>(null);
const expandedResponseFields = ref<Set<string>>(new Set());
const noRequestFieldsExpanded = ref(false);
const activeTab = ref<'endpoints' | 'errors' | 'auth'>('endpoints');
const activeScope = ref<ApiScope>('client');
const scopeOptions: Array<{ value: ApiScope; label: string }> = [
    { value: 'client', label: '应用接口' },
    { value: 'admin', label: '管理接口' },
];
const scopeTabOptions = scopeOptions.map(option => ({
    value: option.value,
    label: option.label.replace('接口', ''),
}));
const methodOrder: Record<ApiEndpoint['method'], number> = {
    GET: 0,
    POST: 1,
    PUT: 2,
    DELETE: 3,
};

const clientGroupOrder = ['public', 'session', 'account', 'password', 'cloud'];
const clientGroupOrderMap = new Map(clientGroupOrder.map((id, index) => [id, index]));
const clientGroupNames: Record<string, string> = {
    public: '客户端配置',
    session: '账号与会话',
    account: '授权与余额',
    password: '密码与验证',
    cloud: '云配置数据',
};
const clientEndpointNames: Record<string, string> = {
    '/public/client/config': '获取应用配置',
};
const clientEndpointOrder: Record<string, string[]> = {
    public: [
        '/public/client/config',
        '/client/version',
        '/client/service/status',
        '/client/announcements',
        '/client/announcements/:id/read',
        '/client/announcements/:id/confirm',
        '/client/error-mappings',
        '/client/errors/report',
    ],
    session: [
        '/client/register',
        '/client/trial-login',
        '/client/login',
        '/client/verify',
        '/client/user',
        '/client/license/status',
        '/client/heartbeat',
        '/client/logout',
    ],
    account: [
        '/client/account/check',
        '/client/query/account',
        '/client/card/check',
        '/client/query/card',
        '/client/device/switch/check',
        '/client/device/switch',
        '/client/recharge/preview',
        '/client/recharge',
        '/client/deduct',
        '/client/unbind',
    ],
    password: [
        '/client/auth/capabilities',
        '/client/auth/methods',
        '/client/send-code',
        '/client/reset/request',
        '/client/reset/verify',
        '/client/reset/password',
        '/client/change-password',
        '/client/forget-password',
    ],
    cloud: [
        '/client/configs',
        '/client/configs/:key',
        '/client/pushes',
        '/client/pushes/:id/read',
        '/client/storage',
        '/client/storage/:key',
    ],
};
const clientEndpointOrderMaps = Object.fromEntries(
    Object.entries(clientEndpointOrder).map(([groupId, paths]) => [
        groupId,
        new Map(paths.map((path, index) => [path, index])),
    ])
) as Record<string, Map<string, number>>;

const methodColors: Record<string, { text: string; bg: string }> = {
    GET: { text: 'text-green-600', bg: 'bg-green-500/10' },
    POST: { text: 'text-blue-600', bg: 'bg-blue-500/10' },
    PUT: { text: 'text-amber-600', bg: 'bg-amber-500/10' },
    DELETE: { text: 'text-red-600', bg: 'bg-red-500/10' }
};

interface ApiResponseSchemaRow extends ApiResponseSchemaField {
    depth: number;
    path: string;
    expandable: boolean;
}

function endpointKey(endpoint: ApiEndpoint) {
    return `${endpoint.method}:${endpoint.path}`;
}

function isSelectedEndpoint(endpoint: ApiEndpoint) {
    if (!selectedEndpoint.value) return false;
    return endpointKey(selectedEndpoint.value) === endpointKey(endpoint);
}

function normalizeApiGroups(groups: ApiGroup[]) {
    return groups.map(group => {
        const scope = group.scope || (group.id?.startsWith('admin-') ? 'admin' : 'client');
        const endpointOrderMap = scope === 'client' ? clientEndpointOrderMaps[group.id] : undefined;

        return {
            ...group,
            name: scope === 'client' ? (clientGroupNames[group.id] || group.name) : group.name,
            scope,
            endpoints: [...group.endpoints].map(endpoint => ({
                ...endpoint,
                name: scope === 'client' ? (clientEndpointNames[endpoint.path] || endpoint.name) : endpoint.name,
            })).sort((a, b) => {
                if (endpointOrderMap) {
                    const orderDiff = (endpointOrderMap.get(a.path) ?? Number.MAX_SAFE_INTEGER) -
                        (endpointOrderMap.get(b.path) ?? Number.MAX_SAFE_INTEGER);
                    if (orderDiff !== 0) return orderDiff;
                }

                const methodDiff = methodOrder[a.method] - methodOrder[b.method];
                if (methodDiff !== 0) return methodDiff;

                const pathDiff = a.path.localeCompare(b.path);
                if (pathDiff !== 0) return pathDiff;

                return a.name.localeCompare(b.name);
            }),
        };
    }).sort((a, b) => {
        if (a.scope === 'client' && b.scope === 'client') {
            return (clientGroupOrderMap.get(a.id) ?? Number.MAX_SAFE_INTEGER) -
                (clientGroupOrderMap.get(b.id) ?? Number.MAX_SAFE_INTEGER);
        }

        return 0;
    });
}

const hasApiDocsContent = computed(() =>
    apiGroups.value.length > 0 ||
    errorCodes.value.length > 0 ||
    headers.value.length > 0 ||
    signAlgorithm.value !== null
);

// 获取接口文档
async function fetchApiDocs(refresh = false) {
    const hadCachedContent = hasApiDocsContent.value;
    if (refresh && hadCachedContent) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
    }
    loadError.value = '';
    try {
        const res = await docsApi.get('/api');
        if (res.data) {
            apiGroups.value = normalizeApiGroups(res.data.groups || []);
            errorCodes.value = res.data.error_codes || [];
            headers.value = res.data.headers || [];
            signAlgorithm.value = res.data.sign_algorithm || null;

            expandedGroups.value = scopedGroups.value.slice(0, 2).map(group => group.id);
            setSelectedEndpoint(filteredEndpoints.value[0] || null);
        }
        return true;
    } catch (error) {
        console.error('获取接口文档失败:', error);
        loadError.value = getLoadErrorMessage('接口文档');
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
}

// 获取应用列表
async function fetchApps() {
    appsLoadError.value = '';
    try {
        const res = await api.get('/apps');
        if (res.data) {
            // API 返回的是数组
            apps.value = Array.isArray(res.data) ? res.data : (res.data.apps || []);
        }
    } catch (error) {
        console.error('获取应用列表失败:', error);
        appsLoadError.value = '应用列表加载失败，当前仅支持查看原始状态码';
    }
}

// 获取状态码映射
async function fetchMappings() {
    if (!selectedAppId.value || selectedAppId.value === '__global__') {
        mappings.value = {};
        mappingsLoadError.value = '';
        return;
    }

    loadingMappings.value = true;
    mappingsLoadError.value = '';
    try {
        const res = await api.get(`/system/error-code-mappings?app_id=${selectedAppId.value}`);
        if (res.data) {
            mappings.value = res.data.mappings || {};
        }
    } catch (error) {
        console.error('获取映射失败:', error);
        mappings.value = {};
        mappingsLoadError.value = '映射加载失败，当前显示原始状态码';
        toast.error('获取映射失败');
    } finally {
        loadingMappings.value = false;
    }
}

async function refreshDocs() {
    const loaded = await fetchApiDocs(true);
    if (loaded) {
        toast.success('接口文档已刷新');
    }
}

async function refreshApps() {
    await fetchApps();
    if (!appsLoadError.value) {
        toast.success('应用列表已刷新');
    }
}

async function refreshMappings() {
    await fetchMappings();
    if (!mappingsLoadError.value) {
        toast.success('状态码映射已刷新');
    }
}

// 生成随机映射
async function generateMappings() {
    if (!selectedAppId.value || selectedAppId.value === '__global__') return;

    generating.value = true;
    try {
        const res = await api.post(`/system/error-code-mappings/generate?app_id=${selectedAppId.value}`);
        if (res.data) {
            mappings.value = res.data.mappings || {};
            toast.success('已生成随机映射');
        }
    } catch (error) {
        console.error('生成映射失败:', error);
        toast.error('生成映射失败');
    } finally {
        generating.value = false;
    }
}

// 打开编辑对话框
function openEditDialog(err: ErrorCode) {
    editingCode.value = err;
    editingMappedCode.value = mappings.value[err.code] || err.code;
    editDialogOpen.value = true;
}

// 保存单个映射
async function saveMapping() {
    if (!selectedAppId.value || selectedAppId.value === '__global__' || !editingCode.value) return;

    saving.value = true;
    try {
        await api.post('/system/error-code-mappings', {
            app_id: selectedAppId.value,
            original_code: editingCode.value.code,
            mapped_code: editingMappedCode.value,
        });
        mappings.value[editingCode.value.code] = editingMappedCode.value;
        toast.success('保存成功');
        editDialogOpen.value = false;
    } catch (error: unknown) {
        console.error('保存映射失败:', error);
        toast.error(getErrorMessage(error, '保存失败'));
    } finally {
        saving.value = false;
    }
}

// 删除映射
async function deleteMapping(code: number) {
    if (!selectedAppId.value || selectedAppId.value === '__global__') return;

    try {
        await api.delete(`/system/error-code-mappings?app_id=${selectedAppId.value}&original_code=${code}`);
        delete mappings.value[code];
        toast.deleted('已删除映射');
    } catch (error) {
        console.error('删除映射失败:', error);
        toast.error('删除失败');
    }
}

// 监听应用选择变化
watch(selectedAppId, () => {
    if (activeTab.value === 'errors') {
        fetchMappings();
    }
});

// 获取显示的状态码（映射后或原始）
function getDisplayCode(code: number): number {
    if (selectedAppId.value && selectedAppId.value !== '__global__' && mappings.value[code]) {
        return mappings.value[code];
    }
    return code;
}

// 检查是否有映射
function hasMapping(code: number): boolean {
    return !!(selectedAppId.value && selectedAppId.value !== '__global__' && mappings.value[code] !== undefined);
}

const scopedGroups = computed(() =>
    apiGroups.value.filter(group => (group.scope || 'client') === activeScope.value)
);

const filteredGroups = computed(() => {
    if (!searchQuery.value.trim()) return scopedGroups.value;
    const kw = searchQuery.value.toLowerCase();
    return scopedGroups.value.map(group => ({
        ...group,
        endpoints: group.endpoints.filter(e =>
            group.name.toLowerCase().includes(kw) ||
            group.desc.toLowerCase().includes(kw) ||
            e.name.toLowerCase().includes(kw) ||
            e.path.toLowerCase().includes(kw) ||
            e.desc.toLowerCase().includes(kw)
        )
    })).filter(g => g.endpoints.length > 0);
});

const filteredEndpoints = computed(() =>
    filteredGroups.value.flatMap(group => group.endpoints)
);

const isSearchActive = computed(() => !!searchQuery.value.trim());

const totalEndpoints = computed(() =>
    scopedGroups.value.reduce((sum, g) => sum + g.endpoints.length, 0)
);

const endpointCountLabel = computed(() => {
    if (!searchQuery.value.trim()) {
        return `${totalEndpoints.value} 个`;
    }

    return `${filteredEndpoints.value.length} / ${totalEndpoints.value}`;
});

const isClientBootstrapEndpoint = computed(() =>
    selectedEndpoint.value?.auth_profile === 'client_bootstrap'
);
const responseSchemaFields = computed<ApiResponseSchemaRow[]>(() => {
    const flatten = (fields: ApiResponseSchemaField[], depth = 0, prefix = ''): ApiResponseSchemaRow[] =>
        fields.flatMap(field => {
            const path = prefix ? `${prefix}.${field.name}` : field.name;
            const expandable = (field.fields?.length || 0) > 0;
            const row: ApiResponseSchemaRow = { ...field, depth, path, expandable };
            const childRows = expandable && expandedResponseFields.value.has(path)
                ? flatten(field.fields || [], depth + 1, path)
                : [];

            return [row, ...childRows];
        });

    return flatten(selectedEndpoint.value?.response_schema || []);
});

const workflowSections = computed(() => {
    const workflow = selectedEndpoint.value?.workflow;
    if (!workflow) return [];

    return [
        { key: 'previous', title: '前置接口', links: workflow.previous || [] },
        { key: 'next', title: '后续接口', links: workflow.next || [] },
    ].filter(section => section.links.length > 0);
});

const endpointErrorGuidance = computed(() => selectedEndpoint.value?.error_guidance || []);
const lifecycleReplacementEndpoint = computed(() => {
    const replacementPath = selectedEndpoint.value?.lifecycle?.replacement_path;
    if (!replacementPath) return null;
    for (const group of apiGroups.value) {
        const endpoint = group.endpoints.find(item => item.path === replacementPath);
        if (endpoint) return endpoint;
    }
    return null;
});
const activeEndpointExample = ref<'request' | 'success' | 'failure'>('request');
const endpointExampleTabs = computed(() => {
    const examples = selectedEndpoint.value?.examples;
    if (!examples) return [];

    return [
        examples.request ? { key: 'request' as const, label: '最小请求', content: examples.request } : null,
        { key: 'success' as const, label: '成功响应', content: examples.success },
        { key: 'failure' as const, label: `业务拒绝 ${examples.failure_code}`, content: examples.failure },
    ].filter((tab): tab is { key: 'request' | 'success' | 'failure'; label: string; content: string } => tab !== null && Boolean(tab.content));
});
const activeEndpointExampleContent = computed(() =>
    endpointExampleTabs.value.find(tab => tab.key === activeEndpointExample.value)?.content || endpointExampleTabs.value[0]?.content || ''
);

const requirementLabel = (requirement?: ApiParam['requirement']) => {
    if (requirement === 'conditional') return '条件必填';
    if (requirement === 'optional') return '可选';
    return '必填';
};

const requirementClass = (requirement?: ApiParam['requirement']) => {
    if (requirement === 'conditional') return 'border-amber-500/30 bg-amber-500/10 text-amber-600';
    if (requirement === 'optional') return 'border-border/60 bg-muted text-muted-foreground';
    return 'border-primary/20 bg-primary/10 text-primary';
};

const paramLocationLabel = (param: ApiParam) => {
    if (param.location === 'header' || param.type === 'header') return '请求头';
    if (param.location === 'query' || param.type === 'query') return '查询参数';
    if (param.location === 'path' || param.type === 'path') return '路径参数';
    return '请求体';
};

const paramSchema = (param: ApiParam) =>
    param.schema || (['header', 'query', 'path', 'body'].includes(param.type) ? 'string' : param.type);

const fieldConstraintLabels = (constraint?: ApiFieldConstraint) => {
    if (!constraint) return [];

    const labels: Array<{ text: string; sensitive?: boolean }> = [];
    if (constraint.enum?.length) labels.push({ text: constraint.enum.join(' | ') });
    if (constraint.format) labels.push({ text: constraint.format });
    if (constraint.minimum !== undefined || constraint.maximum !== undefined) {
        const minimum = constraint.minimum !== undefined ? `>= ${constraint.minimum}` : '';
        const maximum = constraint.maximum !== undefined ? `<= ${constraint.maximum}` : '';
        labels.push({ text: [minimum, maximum].filter(Boolean).join('，') });
    }
    if (constraint.unit) labels.push({ text: constraint.unit });
    if (constraint.sensitive) labels.push({ text: '敏感', sensitive: true });
    return labels;
};

const payloadModeLabel = (mode: ApiPayloadMode, direction: 'request' | 'response') =>
    `${mode === 'encrypted' ? '密文' : '明文'}${direction === 'request' ? '请求' : '响应'}`;

const payloadModeClass = (mode: ApiPayloadMode) =>
    mode === 'encrypted'
        ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600'
        : 'border-amber-500/30 bg-amber-500/10 text-amber-600';

const topLevelFieldIcon = (name: string) => {
    if (name === 'code' || name === 'total' || name === 'count') return Hash;
    if (name === 'message' || name === 'description') return MessageSquare;
    if (name === 'authorized' || name === 'authenticated') return ShieldCheck;
    if (name === 'success' || name === 'ok' || name === 'available') return CheckCircle;
    if (name === 'error' || name === 'errors') return CircleX;
    if (name === 'status' || name.endsWith('_status')) return Activity;
    if (name === 'data') return Database;
    return CircleDot;
};

const setSelectedEndpoint = (endpoint: ApiEndpoint | null) => {
    selectedEndpoint.value = endpoint;
    expandedResponseFields.value = new Set();
    noRequestFieldsExpanded.value = false;
    activeEndpointExample.value = endpoint?.examples?.request ? 'request' : 'success';
};

const toggleResponseField = (path: string) => {
    const expanded = new Set(expandedResponseFields.value);
    if (expanded.has(path)) {
        expanded.delete(path);
    } else {
        expanded.add(path);
    }
    expandedResponseFields.value = expanded;
};

const syncSelectedEndpoint = (endpoints: ApiEndpoint[]) => {
    if (endpoints.length === 0) {
        setSelectedEndpoint(null);
        return;
    }

    if (!selectedEndpoint.value || !endpoints.some(endpoint => endpointKey(endpoint) === endpointKey(selectedEndpoint.value!))) {
        setSelectedEndpoint(endpoints[0] || null);
    }
};

watch(filteredEndpoints, (endpoints) => {
    if (activeTab.value !== 'endpoints') {
        return;
    }

    syncSelectedEndpoint(endpoints);
}, { immediate: true });

watch(activeScope, () => {
    expandedGroups.value = filteredGroups.value.slice(0, 2).map(group => group.id);
    syncSelectedEndpoint(filteredEndpoints.value);
});

// 监听 tab 变化
watch(activeTab, (newTab) => {
    if (newTab === 'endpoints') {
        syncSelectedEndpoint(filteredEndpoints.value);
        return;
    }

    if (newTab === 'errors' && apps.value.length === 0) {
        fetchApps();
    }
    if (newTab === 'errors' && selectedAppId.value) {
        fetchMappings();
    }
});

const toggleGroup = (id: string) => {
    if (isSearchActive.value) {
        return;
    }

    const idx = expandedGroups.value.indexOf(id);
    if (idx >= 0) expandedGroups.value.splice(idx, 1);
    else expandedGroups.value.push(id);
};

const isGroupExpanded = (id: string) =>
    isSearchActive.value || expandedGroups.value.includes(id);

const toggleErrorCodesTab = () => {
    activeTab.value = activeTab.value === 'errors' ? 'endpoints' : 'errors';
};

const selectEndpoint = (endpoint: ApiEndpoint) => {
    setSelectedEndpoint(endpoint);
};

const selectWorkflowEndpoint = (path: string) => {
    for (const group of apiGroups.value) {
        const endpoint = group.endpoints.find(item => item.path === path);
        if (!endpoint) continue;

        activeScope.value = group.scope || 'client';
        activeTab.value = 'endpoints';
        setSelectedEndpoint(endpoint);
        return;
    }
};

const copyText = (text: string) => {
    navigator.clipboard.writeText(text);
    toast.success('已复制');
};

const formatJson = (jsonStr: string) => {
    try {
        return JSON.stringify(JSON.parse(jsonStr), null, 2);
    } catch {
        return jsonStr;
    }
};

onMounted(() => {
    syncCompactDocsViewport();
    window.addEventListener('resize', syncCompactDocsViewport);
    fetchApiDocs();
});

onBeforeUnmount(() => {
    window.removeEventListener('resize', syncCompactDocsViewport);
});
</script>

<template>
    <div
        data-testid="docs-api-page"
        class="grid min-h-0 flex-1 grid-rows-[auto_minmax(0,1fr)] gap-3 overflow-hidden p-3 animate-in fade-in duration-300 md:grid-cols-[21rem_minmax(0,1fr)] md:grid-rows-[auto_minmax(0,1fr)] md:gap-0 md:p-0"
    >
        <!-- 加载状态 -->
        <div v-if="loading" class="col-span-full row-span-full flex items-center justify-center">
            <Loader2 class="w-8 h-8 animate-spin text-muted-foreground" />
        </div>

        <div v-else-if="loadError && !hasApiDocsContent" class="col-span-full row-span-full p-4">
            <ListErrorState
                title="接口文档暂时不可用"
                :message="loadError"
                @retry="refreshDocs"
            />
        </div>

        <template v-else>
            <Teleport v-if="isWideDesktopViewport" to="#page-header-actions" defer>
                <div
                    data-testid="docs-api-desktop-scope-switch"
                    class="w-36 shrink-0"
                >
                    <FilterTabs
                        v-model="activeScope"
                        :options="scopeTabOptions"
                        ariaLabel="筛选接口范围"
                        test-id="docs-api-desktop-scope-tabs"
                        class="w-full"
                        list-class="grid w-full grid-cols-2 rounded-lg border border-border/50 bg-background/70 p-1"
                        trigger-class="px-2 py-1.5 text-xs"
                    />
                </div>
            </Teleport>

            <div data-testid="docs-api-search-toolbar" class="px-0 pt-0 md:col-start-1 md:row-start-1 md:pt-3 md:pb-4 md:pl-4 md:pr-0 md:py-4">
                <div class="flex flex-nowrap items-center gap-2">
                    <div class="relative min-w-0 flex-1">
                        <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                        <Label for="docs-api-search" class="sr-only">搜索接口</Label>
                        <Input id="docs-api-search" v-model="searchQuery" placeholder="搜索接口..." class="app-control-panel h-8 pl-9 pr-16" />
                        <span class="absolute right-3 top-1/2 -translate-y-1/2 text-[10px] text-muted-foreground">
                            {{ endpointCountLabel }}
                        </span>
                    </div>
                    <TooltipButton
                        variant="outline"
                        size="sm"
                        class="h-8 w-8 shrink-0 px-0"
                        :class="activeTab === 'errors' ? 'border-primary bg-primary/10 text-primary' : ''"
                        @click="toggleErrorCodesTab"
                        label="状态码"
                    >
                        <AlertCircle class="w-3.5 h-3.5" />
                    </TooltipButton>
                    <Button variant="outline" size="sm" class="hidden h-8 shrink-0 text-xs md:inline-flex" @click="refreshDocs" :disabled="isRefreshing">
                        <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': isRefreshing }" />
                    </Button>
                    <div data-testid="docs-api-mobile-scope-switch" class="grid w-28 shrink-0 sm:w-36 md:hidden">
                        <FilterTabs
                            v-model="activeScope"
                            :options="scopeTabOptions"
                            ariaLabel="筛选接口范围"
                            test-id="docs-api-mobile-scope-tabs"
                            class="w-full"
                            list-class="hexlm-filter-tabs-list--compact grid h-8 w-full grid-cols-2 rounded-lg border border-border/50 bg-background/70 px-0.5 py-px"
                            trigger-class="h-7 px-2 py-0 text-xs"
                        />
                    </div>
                </div>
            </div>

            <div data-testid="docs-api-inline-scope-switch" class="hidden w-36 shrink-0 md:col-start-2 md:row-start-1 md:mt-3 md:mr-4 md:grid md:justify-self-end xl:hidden">
                <FilterTabs
                    v-model="activeScope"
                    :options="scopeTabOptions"
                    ariaLabel="筛选接口范围"
                    test-id="docs-api-inline-scope-tabs"
                    class="w-full"
                    list-class="hexlm-filter-tabs-list--compact grid h-8 w-full grid-cols-2 rounded-lg border border-border/50 bg-background/70 px-0.5 py-px"
                    trigger-class="h-7 px-2 py-0 text-xs"
                />
            </div>

            <div :ref="setDocsApiContentScroll" data-testid="docs-api-content-scroll" class="-mx-3 flex min-h-0 min-w-0 flex-col overflow-x-hidden overflow-y-auto px-3 md:contents">
            <!-- 左侧接口列表 -->
            <div
                data-testid="docs-api-sidebar"
                class="flex min-h-0 w-full shrink-0 flex-col md:col-start-1 md:row-start-2 md:w-[21rem] md:shrink-0"
            >
                <div data-testid="docs-api-nav-card" :style="compactScrollbarCompensationStyle" class="app-content-panel flex min-h-0 flex-none flex-col rounded-xl border border-border/70 md:ml-4 md:flex-1 md:rounded-md">
                    <!-- 快捷导航 -->
                <div data-testid="docs-api-nav-tabs" class="flex border-b md:rounded-t-md md:overflow-hidden">
                    <Tabs v-model="activeTab" class="w-full">
                        <TabsList
                            data-testid="docs-api-nav-tab-list"
                            class="grid w-full grid-cols-2 rounded-none border-0 bg-transparent p-1"
                        >
                            <TabsTrigger value="endpoints" class="py-2 text-xs" @click="activeTab = 'endpoints'">
                                接口列表
                            </TabsTrigger>
                            <TabsTrigger value="auth" class="py-2 text-xs" @click="activeTab = 'auth'">
                                返值解读
                            </TabsTrigger>
                        </TabsList>
                    </Tabs>
                </div>

                    <div data-testid="docs-api-list-scroll" class="max-h-[32vh] overflow-y-auto p-2 md:max-h-none md:flex-1 md:pl-2">
                    <div v-if="activeTab === 'endpoints' && filteredGroups.length === 0" class="h-full flex items-center justify-center px-4 text-center text-muted-foreground">
                        <p class="text-sm">没有找到匹配的接口</p>
                    </div>

                    <div v-for="group in filteredGroups" :key="group.id" class="mb-2">
                        <button @click="toggleGroup(group.id)"
                            class="w-full flex items-center justify-between p-2 rounded-lg hover:bg-background/70 transition-colors">
                            <div class="flex items-center space-x-2 min-w-0">
                                <component :is="isGroupExpanded(group.id) ? ChevronDown : ChevronRight"
                                    class="w-4 h-4 text-muted-foreground shrink-0" />
                                <span class="font-medium text-sm truncate">{{ group.name }}</span>
                            </div>
                            <Badge variant="secondary" class="text-[10px] shrink-0">{{ group.endpoints.length }}</Badge>
                        </button>

                        <Transition name="collapse-panel-fade">
                        <div
                            v-if="isGroupExpanded(group.id)"
                            class="collapse-panel-transition collapse-panel-fade ml-4 space-y-1"
                            :data-testid="`docs-api-group-${group.id}`"
                        >
                            <button v-for="endpoint in group.endpoints" :key="endpointKey(endpoint)" @click="selectEndpoint(endpoint)"
                                :class="cn('w-full flex items-center space-x-2 p-2 rounded-lg text-left transition-colors',
                                    isSelectedEndpoint(endpoint) ? 'bg-primary/10' : 'hover:bg-background/70')">
                                <Badge :class="cn('w-14 shrink-0 justify-center px-0 text-[10px] font-mono', methodColors[endpoint.method]?.bg || '', methodColors[endpoint.method]?.text || '')">
                                    {{ endpoint.method }}
                                </Badge>
                                <div class="min-w-0 flex-1 text-sm truncate">{{ endpoint.name }}</div>
                                <Badge v-if="endpoint.lifecycle?.deprecated" variant="outline" class="shrink-0 border-amber-500/30 bg-amber-500/10 text-[9px] text-amber-600">已废弃</Badge>
                                <Badge v-else-if="endpoint.lifecycle?.since" variant="secondary" class="shrink-0 text-[9px]">v{{ endpoint.lifecycle.since }}</Badge>
                                <Lock v-if="endpoint.auth" class="w-3 h-3 text-amber-500 shrink-0" />
                            </button>
                        </div>
                        </Transition>
                    </div>
                    </div>
                </div>
            </div>

            <!-- 右侧详情 -->
            <div :ref="setDocsApiDetailPane" data-testid="docs-api-detail-pane" class="min-w-0 flex-1 overflow-visible px-0 py-3 md:col-start-2 md:row-start-2 md:min-h-0 md:overflow-y-auto md:pb-4 md:pl-4 md:pr-4 md:pt-0 xl:pb-4 xl:pl-4 xl:pr-4 xl:pt-0">
                <div :ref="docsApiScrollbarAlignment.setContentContainer" class="min-w-0">
                <StaleDataAlert
                    v-if="loadError"
                    class="mb-4"
                    title="当前显示的是上次成功加载的接口文档"
                    :message="loadError"
                    @retry="refreshDocs"
                />

                <!-- 接口详情 -->
                <div v-if="activeTab === 'endpoints' && selectedEndpoint" data-testid="docs-api-unified-detail" class="space-y-4">
                    <Card class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-4">
                            <div class="mb-3 flex min-w-0 items-start justify-between gap-3">
                                <div data-testid="docs-api-endpoint-header" class="flex min-w-0 flex-wrap items-center gap-2 md:flex-nowrap md:justify-between">
                                    <Badge :class="cn('font-mono', methodColors[selectedEndpoint.method]?.bg || '', methodColors[selectedEndpoint.method]?.text || '')">
                                        {{ selectedEndpoint.method }}
                                    </Badge>
                                    <h3 class="shrink-0 text-lg font-bold">{{ selectedEndpoint.name }}</h3>
                                    <p class="min-w-0 text-sm leading-6 text-muted-foreground">{{ selectedEndpoint.desc }}</p>
                                </div>
                                <Badge
                                    v-if="selectedEndpoint.request_payload_mode"
                                    :data-testid="isClientBootstrapEndpoint ? 'docs-api-bootstrap-request-mode' : undefined"
                                    :class="cn('shrink-0 text-[10px]', payloadModeClass(selectedEndpoint.request_payload_mode))"
                                >
                                    {{ payloadModeLabel(selectedEndpoint.request_payload_mode, 'request') }}
                                </Badge>
                                <Badge v-else-if="selectedEndpoint.auth" variant="outline" class="shrink-0 text-[10px]">
                                    <Lock class="mr-1 h-3 w-3" /> 需要认证
                                </Badge>
                            </div>
                            <div data-testid="docs-api-endpoint-path-row" class="flex min-w-0 items-center gap-2 rounded-lg border border-border/50 bg-background/70 p-3 md:gap-0 md:space-x-2">
                                <code data-testid="docs-api-endpoint-path-code" class="min-w-0 flex-1 overflow-x-auto whitespace-nowrap font-mono text-sm md:overflow-visible md:whitespace-normal">{{ selectedEndpoint.path }}</code>
                                <TooltipButton label="复制路径" variant="ghost" size="icon" class="h-7 w-7" @click="copyText(selectedEndpoint.path)">
                                    <Copy class="w-4 h-4" />
                                </TooltipButton>
                            </div>
                            <div v-if="selectedEndpoint.lifecycle?.since" data-testid="docs-api-endpoint-lifecycle" class="mt-3 flex flex-wrap items-center gap-2 border-t border-border/50 pt-3 text-xs text-muted-foreground">
                                <Badge variant="secondary" class="text-[10px]">始于 v{{ selectedEndpoint.lifecycle.since }}</Badge>
                                <Badge v-if="selectedEndpoint.lifecycle.deprecated" variant="outline" class="border-amber-500/30 bg-amber-500/10 text-[10px] text-amber-600">已废弃</Badge>
                                <span v-if="selectedEndpoint.lifecycle.deprecation_message" class="min-w-0 flex-1 leading-5">{{ selectedEndpoint.lifecycle.deprecation_message }}</span>
                                <Button
                                    v-if="lifecycleReplacementEndpoint"
                                    variant="outline"
                                    size="sm"
                                    class="h-7 max-w-full gap-1 px-2 text-xs"
                                    @click="selectWorkflowEndpoint(lifecycleReplacementEndpoint.path)"
                                >
                                    <ChevronRight class="h-3 w-3 shrink-0" />
                                    <span class="truncate">{{ lifecycleReplacementEndpoint.name }}</span>
                                </Button>
                            </div>
                            <div v-if="workflowSections.length" data-testid="docs-api-endpoint-workflow" class="mt-3 flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-border/50 pt-3">
                                <div v-for="section in workflowSections" :key="section.key" :data-testid="`docs-api-workflow-${section.key}`" class="flex flex-wrap items-center gap-1.5">
                                    <span class="flex items-center gap-1 text-xs text-muted-foreground">
                                        <GitBranch class="h-3.5 w-3.5" />
                                        {{ section.title }}
                                    </span>
                                    <Button
                                        v-for="link in section.links"
                                        :key="link.path"
                                        variant="outline"
                                        size="sm"
                                        class="h-7 max-w-full gap-1 px-2 text-xs"
                                        @click="selectWorkflowEndpoint(link.path)"
                                    >
                                        <component :is="section.key === 'previous' ? ArrowLeft : ChevronRight" class="h-3 w-3 shrink-0" />
                                        <span class="truncate">{{ link.name }}</span>
                                    </Button>
                                </div>
                            </div>
                        </CardContent>
                    </Card>

                    <Card v-if="endpointErrorGuidance.length" data-testid="docs-api-endpoint-error-guidance" class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-4">
                            <h4 class="mb-3 flex items-center font-bold">
                                <AlertTriangle class="mr-2 h-4 w-4 text-amber-600" /> 常见失败
                            </h4>
                            <div class="overflow-x-auto md:overflow-visible">
                                <table class="w-full min-w-[620px] text-sm md:min-w-0">
                                    <thead class="bg-muted/30">
                                        <tr class="text-xs text-muted-foreground">
                                            <th class="w-20 p-2 text-left font-medium">状态码</th>
                                            <th class="p-2 text-left font-medium">触发条件</th>
                                            <th class="p-2 text-left font-medium">处理建议</th>
                                        </tr>
                                    </thead>
                                    <tbody class="divide-y">
                                        <tr v-for="guidance in endpointErrorGuidance" :key="guidance.code">
                                            <td class="p-2"><Badge variant="secondary" class="font-mono text-[10px]">{{ guidance.code }}</Badge></td>
                                            <td class="p-2 text-muted-foreground">{{ guidance.condition }}</td>
                                            <td class="p-2 text-muted-foreground">{{ guidance.action }}</td>
                                        </tr>
                                    </tbody>
                                </table>
                            </div>
                        </CardContent>
                    </Card>

                    <Card v-if="endpointExampleTabs.length" data-testid="docs-api-endpoint-examples" class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-4">
                            <div class="mb-3 flex flex-wrap items-center justify-between gap-3">
                                <div class="flex items-center gap-2">
                                    <h4 class="flex items-center font-bold">
                                        <Code2 class="mr-2 h-4 w-4 text-primary" /> 可复制示例
                                    </h4>
                                    <Badge
                                        v-if="selectedEndpoint.request_payload_mode === 'encrypted'"
                                        :class="cn('text-[10px]', payloadModeClass(selectedEndpoint.request_payload_mode))"
                                    >
                                        加密前业务 JSON
                                    </Badge>
                                </div>
                                <Button variant="outline" size="sm" class="h-7 text-xs" @click="copyText(activeEndpointExampleContent)">
                                    <Copy class="mr-1 h-3 w-3" /> 复制
                                </Button>
                            </div>
                            <div class="mb-3 border-b border-border/50 pb-3">
                                <Tabs v-model="activeEndpointExample" class="w-full">
                                    <TabsList
                                        data-testid="docs-api-example-tabs"
                                        class="flex flex-wrap gap-1 rounded-none border-0 bg-transparent p-0"
                                    >
                                        <TabsTrigger
                                            v-for="tab in endpointExampleTabs"
                                            :key="tab.key"
                                            :value="tab.key"
                                            :data-testid="`docs-api-example-tab-${tab.key}`"
                                            class="h-7 px-3 text-xs"
                                            @click="activeEndpointExample = tab.key"
                                        >
                                            {{ tab.label }}
                                        </TabsTrigger>
                                    </TabsList>
                                </Tabs>
                            </div>
                            <pre class="min-w-0 overflow-x-auto rounded-lg bg-zinc-950 p-4 font-mono text-sm text-zinc-100"><code>{{ formatJson(activeEndpointExampleContent) }}</code></pre>
                            <p v-if="selectedEndpoint.request_payload_mode === 'encrypted'" class="mt-2 text-xs leading-5 text-muted-foreground">
                                发送前需按当前接口协议加密并生成对应请求头，不能将此 JSON 直接作为实发密文。
                            </p>
                        </CardContent>
                    </Card>

                    <!-- 请求参数 -->
                    <Card v-if="selectedEndpoint.params && selectedEndpoint.params.length > 0" class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-4">
                            <h4 class="font-bold mb-3 flex items-center">
                                <ArrowRight class="w-4 h-4 mr-2 text-primary" /> 请求字段
                            </h4>
                            <div
                                data-testid="docs-api-unified-request-fields"
                                class="overflow-x-auto md:overflow-visible"
                            >
                                <div data-testid="docs-api-params-table-wrap" class="overflow-x-auto md:overflow-visible">
                                <table class="w-full min-w-[680px] text-sm md:min-w-0">
                                    <thead class="bg-muted/30">
                                        <tr class="text-xs text-muted-foreground">
                                            <th class="text-left p-2 font-medium">字段</th>
                                            <th class="text-center p-2 font-medium">位置</th>
                                            <th class="text-center p-2 font-medium">数据类型</th>
                                            <th class="text-center p-2 font-medium">必填</th>
                                            <th class="text-left p-2 font-medium">说明</th>
                                            <th class="w-10 p-2"><span class="sr-only">字段说明</span></th>
                                        </tr>
                                    </thead>
                                    <tbody class="divide-y">
                                        <tr v-for="param in selectedEndpoint.params" :key="param.name">
                                            <td class="p-2"><code class="font-mono text-primary">{{ param.name }}</code></td>
                                            <td class="p-2 text-center"><Badge variant="secondary" class="text-[10px]">{{ paramLocationLabel(param) }}</Badge></td>
                                            <td class="p-2 text-center"><Badge variant="secondary" class="text-[10px]">{{ paramSchema(param) }}</Badge></td>
                                            <td class="p-2 text-center"><Badge :class="cn('text-[10px]', requirementClass(param.requirement || (param.required ? 'required' : 'optional')))">{{ requirementLabel(param.requirement || (param.required ? 'required' : 'optional')) }}</Badge></td>
                                            <td class="p-2 text-muted-foreground">
                                                <div>{{ param.desc }}</div>
                                                <div v-if="fieldConstraintLabels(param.constraint).length" class="mt-1 flex flex-wrap gap-1">
                                                    <Badge
                                                        v-for="constraint in fieldConstraintLabels(param.constraint)"
                                                        :key="constraint.text"
                                                        :class="cn('h-4 border-border/60 bg-muted px-1 text-[9px] font-normal text-muted-foreground', constraint.sensitive && 'border-destructive/30 bg-destructive/10 text-destructive')"
                                                    >
                                                        {{ constraint.text }}
                                                    </Badge>
                                                </div>
                                            </td>
                                            <td class="p-2 text-right">
                                                <TooltipButton
                                                    v-if="param.help"
                                                    :data-testid="isClientBootstrapEndpoint ? `docs-api-bootstrap-header-help-${param.name}` : undefined"
                                                    :label="param.help"
                                                    variant="ghost"
                                                    size="icon"
                                                    class="h-6 w-6 text-muted-foreground hover:text-foreground"
                                                >
                                                    <CircleHelp class="h-3.5 w-3.5" />
                                                </TooltipButton>
                                            </td>
                                        </tr>
                                    </tbody>
                                </table>
                                </div>
                            </div>
                        </CardContent>
                    </Card>
                    <Card v-else data-testid="docs-api-no-request-fields" class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-4">
                            <div class="flex items-center justify-between gap-3">
                                <h4 class="flex items-center font-bold">
                                    <ArrowRight class="mr-2 h-4 w-4 text-primary" /> 请求字段
                                </h4>
                                <TooltipButton
                                    data-testid="docs-api-no-request-fields-toggle"
                                    :label="noRequestFieldsExpanded ? '收起请求字段说明' : '展开请求字段说明'"
                                    variant="ghost"
                                    size="icon"
                                    class="h-7 w-7 shrink-0"
                                    @click="noRequestFieldsExpanded = !noRequestFieldsExpanded"
                                >
                                    <ChevronDown v-if="noRequestFieldsExpanded" class="h-4 w-4" />
                                    <ChevronRight v-else class="h-4 w-4" />
                                </TooltipButton>
                            </div>
                            <ListEmptyState v-if="noRequestFieldsExpanded" class="mt-3" :icon="ArrowRight" message="该接口无需请求字段" compact />
                        </CardContent>
                    </Card>
                </div>

                <!-- 返值解读 -->
                <div v-else-if="activeTab === 'auth'" class="space-y-4">
                    <div v-if="selectedEndpoint" data-testid="docs-api-return-overview">
                        <Card class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-4">
                                <div class="mb-3 flex min-w-0 items-start justify-between gap-3">
                                    <div data-testid="docs-api-endpoint-header" class="flex min-w-0 flex-wrap items-center gap-2">
                                        <Badge :class="cn('font-mono', methodColors[selectedEndpoint.method]?.bg || '', methodColors[selectedEndpoint.method]?.text || '')">
                                            {{ selectedEndpoint.method }}
                                        </Badge>
                                        <h3 class="shrink-0 text-lg font-bold">{{ selectedEndpoint.name }}</h3>
                                        <p class="min-w-0 text-sm leading-6 text-muted-foreground">{{ selectedEndpoint.desc }}</p>
                                    </div>
                                    <Badge
                                        v-if="selectedEndpoint.response_payload_mode"
                                        data-testid="docs-api-bootstrap-response-mode"
                                        :class="cn('shrink-0 text-[10px]', payloadModeClass(selectedEndpoint.response_payload_mode))"
                                    >
                                        {{ payloadModeLabel(selectedEndpoint.response_payload_mode, 'response') }}
                                    </Badge>
                                </div>
                                <div data-testid="docs-api-endpoint-path-row" class="flex min-w-0 items-center gap-2 rounded-lg border border-border/50 bg-background/70 p-3 md:gap-0 md:space-x-2">
                                    <code data-testid="docs-api-endpoint-path-code" class="min-w-0 flex-1 overflow-x-auto whitespace-nowrap font-mono text-sm md:overflow-visible md:whitespace-normal">{{ selectedEndpoint.path }}</code>
                                    <TooltipButton label="复制路径" variant="ghost" size="icon" class="h-7 w-7" @click="copyText(selectedEndpoint.path)">
                                        <Copy class="w-4 h-4" />
                                    </TooltipButton>
                                </div>
                            </CardContent>
                        </Card>

                        <Card v-if="selectedEndpoint.response_schema?.length" class="app-content-panel mt-4 shadow-none border-muted">
                            <CardContent class="p-4">
                                <h4 class="mb-3 flex items-center font-bold">
                                    <CheckCircle class="mr-2 h-4 w-4 text-green-500" /> 返回值
                                </h4>
                                <div data-testid="docs-api-return-response-fields" class="overflow-x-auto">
                                    <table class="w-full min-w-[540px] table-fixed text-sm md:min-w-0">
                                        <colgroup>
                                            <col class="w-[46%]" />
                                            <col class="w-[14%]" />
                                            <col />
                                            <col class="w-10" />
                                        </colgroup>
                                        <thead class="bg-muted/30">
                                            <tr class="text-xs text-muted-foreground">
                                                <th class="p-2 text-left font-medium">字段</th>
                                                <th class="p-2 text-left font-medium">数据类型</th>
                                                <th class="p-2 text-left font-medium">说明</th>
                                                <th class="w-10 p-2"><span class="sr-only">字段说明</span></th>
                                            </tr>
                                        </thead>
                                        <tbody class="divide-y">
                                            <tr v-for="field in responseSchemaFields" :key="field.path">
                                                <td class="p-2">
                                                    <div :class="cn('flex items-center gap-1', field.depth === 1 ? 'pl-4' : field.depth > 1 ? 'pl-8' : '')">
                                                        <TooltipButton
                                                            v-if="field.expandable"
                                                            :data-testid="`docs-api-response-toggle-${field.path}`"
                                                            :label="expandedResponseFields.has(field.path) ? `收起 ${field.name}` : `展开 ${field.name}`"
                                                            variant="ghost"
                                                            size="icon"
                                                            class="h-5 w-5 shrink-0"
                                                            @click="toggleResponseField(field.path)"
                                                        >
                                                            <ChevronDown v-if="expandedResponseFields.has(field.path)" class="h-3.5 w-3.5" />
                                                            <ChevronRight v-else class="h-3.5 w-3.5" />
                                                        </TooltipButton>
                                                        <template v-else>
                                                            <component
                                                                v-if="field.depth === 0"
                                                                :is="topLevelFieldIcon(field.name)"
                                                                :data-testid="`docs-api-response-field-icon-${field.name}`"
                                                                class="h-4 w-4 shrink-0 text-primary"
                                                                aria-hidden="true"
                                                            />
                                                        </template>
                                                        <code class="font-mono text-primary">{{ field.name }}</code>
                                                    </div>
                                                </td>
                                                <td class="p-2 text-left"><Badge variant="secondary" class="text-[10px]">{{ field.type }}</Badge></td>
                                                <td class="p-2 text-muted-foreground">
                                                    <div>{{ field.desc || '-' }}</div>
                                                    <div v-if="fieldConstraintLabels(field.constraint).length" class="mt-1 flex flex-wrap gap-1">
                                                        <Badge
                                                            v-for="constraint in fieldConstraintLabels(field.constraint)"
                                                            :key="constraint.text"
                                                            :class="cn('h-4 border-border/60 bg-muted px-1 text-[9px] font-normal text-muted-foreground', constraint.sensitive && 'border-destructive/30 bg-destructive/10 text-destructive')"
                                                        >
                                                            {{ constraint.text }}
                                                        </Badge>
                                                    </div>
                                                </td>
                                                <td class="p-2 text-right">
                                                    <TooltipButton
                                                        v-if="field.help"
                                                        :data-testid="`docs-api-response-field-help-${field.path}`"
                                                        :label="field.help"
                                                        variant="ghost"
                                                        size="icon"
                                                        class="h-6 w-6 text-muted-foreground hover:text-foreground"
                                                    >
                                                        <CircleHelp class="h-3.5 w-3.5" />
                                                    </TooltipButton>
                                                </td>
                                            </tr>
                                        </tbody>
                                    </table>
                                </div>
                            </CardContent>
                        </Card>
                        <Card v-else-if="selectedEndpoint.response" data-testid="docs-api-return-example" class="app-content-panel mt-4 shadow-none border-muted">
                            <CardContent class="p-4">
                                <div class="mb-3 flex items-center justify-between gap-3">
                                    <h4 class="flex items-center font-bold">
                                        <CheckCircle class="mr-2 h-4 w-4 text-green-500" /> 响应示例
                                    </h4>
                                    <Button variant="outline" size="sm" class="h-7 text-xs" @click="copyText(selectedEndpoint.response)">
                                        <Copy class="mr-1 h-3 w-3" /> 复制
                                    </Button>
                                </div>
                                <pre class="min-w-0 overflow-x-auto rounded-lg bg-zinc-950 p-4 font-mono text-sm text-zinc-100"><code>{{ formatJson(selectedEndpoint.response) }}</code></pre>
                            </CardContent>
                        </Card>
                    </div>
                </div>

                 <!-- 状态码 -->
                 <div v-else-if="activeTab === 'errors'" class="space-y-4">
                     <Card class="app-content-panel shadow-none border-muted">
                         <CardContent class="p-4">
                             <!-- 标题栏和应用选择 -->
                             <div data-testid="docs-api-error-header" class="mb-4 flex flex-col gap-3 md:flex-row md:items-center md:justify-between md:gap-0">
                                 <h4 class="font-bold flex items-center">
                                     <AlertCircle class="w-4 h-4 mr-2 text-amber-500" /> 状态码说明
                                 </h4>
                                 <div data-testid="docs-api-error-actions" class="grid grid-cols-[minmax(0,1fr)_auto] gap-2 md:flex md:items-center">
                                     <div data-testid="docs-api-app-select-trigger" class="min-w-0 w-full md:w-48">
                                         <Label id="docs-api-status-mapping-app-label" for="docs-api-status-mapping-app" class="sr-only">选择应用查看映射</Label>
                                         <Select id="docs-api-status-mapping-app" v-model="selectedAppId">
                                             <SelectTrigger id="docs-api-status-mapping-app-trigger" aria-labelledby="docs-api-status-mapping-app-label" class="h-8 w-full">
                                                 <SelectValue placeholder="选择应用查看映射" />
                                             </SelectTrigger>
                                             <SelectContent>
                                                 <SelectItem value="__global__">全局（原始状态码）</SelectItem>
                                                 <SelectItem v-for="app in apps" :key="app.app_id" :value="app.app_id">
                                                     {{ app.name }}
                                                 </SelectItem>
                                             </SelectContent>
                                         </Select>
                                     </div>
                                     <Button
                                         data-testid="docs-api-refresh-status-button"
                                         variant="outline"
                                         size="sm"
                                         class="app-control-panel order-2 h-8 w-8 shrink-0 justify-center px-0 md:order-3 md:w-auto md:px-3"
                                         @click="selectedAppId === '__global__' ? refreshApps() : refreshMappings()"
                                         :disabled="loadingMappings"
                                     >
                                         <RefreshCw class="w-3 h-3 md:mr-1" :class="{ 'animate-spin': loadingMappings }" />
                                         <span data-testid="docs-api-refresh-status-label" class="sr-only md:not-sr-only">
                                             {{ selectedAppId === '__global__' ? '刷新应用' : '刷新映射' }}
                                         </span>
                                     </Button>
                                     <Button
                                         v-if="selectedAppId !== '__global__'"
                                         variant="outline"
                                         size="sm"
                                         class="order-3 col-span-2 h-8 w-full justify-center md:order-2 md:col-span-1 md:w-auto"
                                         @click="generateMappings"
                                         :disabled="generating"
                                     >
                                         <Shuffle v-if="!generating" class="w-3 h-3 mr-1" />
                                         <RefreshCw v-else class="w-3 h-3 mr-1 animate-spin" />
                                         生成随机映射
                                     </Button>
                                 </div>
                             </div>

                             <!-- 映射说明 -->
                             <div v-if="selectedAppId !== '__global__'" class="mb-4 p-3 bg-blue-500/10 rounded-lg text-sm text-blue-600">
                                 <strong>映射模式：</strong>显示的是对外传输的状态码，客户端可通过映射表还原真实含义。
                             </div>

                             <div v-if="appsLoadError" class="mb-4 p-3 bg-amber-500/10 rounded-lg text-sm text-amber-600">
                                 <div class="flex items-center justify-between gap-3">
                                     <span>{{ appsLoadError }}</span>
                                     <Button variant="outline" size="sm" class="h-7 text-xs" @click="refreshApps">
                                         <RefreshCw class="w-3 h-3 mr-1" />
                                         重试
                                     </Button>
                                 </div>
                             </div>

                             <div v-if="mappingsLoadError" class="mb-4 p-3 bg-amber-500/10 rounded-lg text-sm text-amber-600">
                                 <div class="flex items-center justify-between gap-3">
                                     <span>{{ mappingsLoadError }}</span>
                                     <Button variant="outline" size="sm" class="h-7 text-xs" @click="refreshMappings">
                                         <RefreshCw class="w-3 h-3 mr-1" />
                                         重试
                                     </Button>
                                 </div>
                             </div>

                             <!-- 加载中 -->
                             <div v-if="loadingMappings" class="flex items-center justify-center py-8">
                                 <Loader2 class="w-6 h-6 animate-spin text-muted-foreground" />
                             </div>

                             <!-- 状态码列表 -->
                             <ListEmptyState v-else-if="errorCodes.length === 0" :icon="AlertCircle" message="暂无状态码说明" compact />

                             <div v-else v-for="group in errorCodes" :key="group.group" class="mb-6 last:mb-0">
                                 <div class="flex items-center justify-between mb-3">
                                     <h5 class="font-bold text-sm">{{ group.group }}</h5>
                                     <Badge variant="secondary" class="text-[10px]">{{ group.range }}</Badge>
                                 </div>
                                 <div data-testid="docs-api-error-code-grid" class="grid grid-cols-1 gap-2 md:grid-cols-2">
                                     <div v-for="err in group.codes" :key="err.code"
                                         :class="cn('group relative flex min-w-0 items-center justify-between gap-3 rounded-lg border p-3',
                                             err.code === 100 ? 'border-green-500/20 bg-green-500/10' : 'border-border/50 bg-background/70')">
                                         <div class="flex min-w-0 items-center gap-2">
                                             <code :class="cn('font-mono font-medium',
                                                 err.code === 100 ? 'text-green-600' : '',
                                                 hasMapping(err.code) ? 'text-primary' : '')">
                                                 {{ getDisplayCode(err.code) }}
                                             </code>
                                             <Badge v-if="hasMapping(err.code)" variant="outline" class="text-[9px] h-4 px-1">
                                                 映射
                                             </Badge>
                                         </div>
                                         <span class="min-w-0 text-sm text-muted-foreground">{{ err.message }}</span>

                                         <!-- 编辑按钮（仅选中应用时显示） -->
                                         <TooltipButton
                                             v-if="selectedAppId !== '__global__'"
                                             variant="ghost"
                                             size="icon"
                                             label="编辑映射"
                                             class="h-6 w-6 opacity-0 group-hover:opacity-100 transition-opacity"
                                             @click="openEditDialog(err)"
                                         >
                                             <Edit2 class="w-3 h-3" />
                                         </TooltipButton>
                                     </div>
                                 </div>
                             </div>
                         </CardContent>
                     </Card>
                 </div>

                <!-- 空状态 -->
                <div v-else class="h-full flex items-center justify-center">
                    <div class="text-center text-muted-foreground">
                        <Code2 class="w-12 h-12 mx-auto mb-4 opacity-30" />
                        <p>选择左侧接口查看详情</p>
                    </div>
                </div>
                </div>
            </div>
            </div>
        </template>
    </div>

    <!-- 编辑映射对话框 -->
    <Dialog v-model:open="editDialogOpen">
        <DialogContent class="sm:max-w-md">
            <DialogHeader>
                <DialogTitle>编辑状态码映射</DialogTitle>
            </DialogHeader>
            <div class="space-y-4 py-4">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <div class="flex items-center justify-between gap-4">
                        <div>
                            <div class="text-xs text-muted-foreground">原始状态码</div>
                            <code class="font-mono font-bold text-lg">{{ editingCode?.code }}</code>
                        </div>
                        <div class="text-muted-foreground">→</div>
                        <div>
                            <Label for="docs-api-mapped-code" class="text-xs text-muted-foreground">映射状态码</Label>
                            <Input
                                id="docs-api-mapped-code"
                                v-model.number="editingMappedCode"
                                type="number"
                                class="w-24 text-center font-mono"
                                :min="1000"
                                :max="9999"
                            />
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        映射配置
                    </span>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9 text-sm text-muted-foreground">
                    <p><strong>说明：</strong>{{ editingCode?.message }}</p>
                    <p class="mt-2 text-xs">建议映射值范围：1000-9999，避免与原始状态码冲突</p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                        规则说明
                    </span>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" @click="editDialogOpen = false">取消</Button>
                <Button
                    v-if="hasMapping(editingCode?.code || 0)"
                    variant="destructive"
                    @click="deleteMapping(editingCode?.code || 0); editDialogOpen = false"
                >
                    删除映射
                </Button>
                <Button @click="saveMapping" :disabled="saving">
                    <Loader2 v-if="saving" class="w-4 h-4 mr-2 animate-spin" />
                    保存
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
