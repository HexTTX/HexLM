import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// Wide-screen columns of the cloud lists. Each header and its rows share one template so their edges
// line up.

// Line variables: key, feature lock, value with note, last change and actions.
export const CLOUD_VAR_COLUMNS = 'lg:grid-cols-[minmax(180px,1fr)_132px_minmax(240px,2fr)_128px_128px]';
export const CLOUD_VAR_HEADINGS: readonly ListColumnHeading[] = [
    { label: '键名' },
    { label: '功能锁', align: 'center' },
    { label: '值' },
    { label: '更新时间', align: 'center' },
    { label: '操作', align: 'center' },
];

// Cloud functions: identifier, feature lock, where it sits at Aliyun (with the last failure) and actions.
export const FUNC_COLUMNS = 'lg:grid-cols-[minmax(200px,1fr)_132px_minmax(260px,2fr)_96px]';
export const FUNC_HEADINGS: readonly ListColumnHeading[] = [
    { label: '函数' },
    { label: '功能锁', align: 'center' },
    { label: '位置' },
    { label: '操作', align: 'center' },
];

// Telemetry events: when, event type, feature code, who and the custom fields.
export const TELEMETRY_EVENT_COLUMNS = 'lg:grid-cols-[120px_minmax(160px,1fr)_132px_minmax(140px,0.8fr)_minmax(200px,1.6fr)]';
export const TELEMETRY_EVENT_HEADINGS: readonly ListColumnHeading[] = [
    { label: '时间', align: 'center' },
    { label: '事件类型' },
    { label: '功能码', align: 'center' },
    { label: '用户' },
    { label: '自定义字段' },
];

// Push sends: priority, target, content, delivery counts and when it was sent.
export const PUSH_SEND_COLUMNS = 'lg:grid-cols-[84px_minmax(180px,1fr)_minmax(220px,1.5fr)_minmax(240px,1fr)_150px]';
export const PUSH_SEND_HEADINGS: readonly ListColumnHeading[] = [
    { label: '优先级', align: 'center' },
    { label: '发送对象' },
    { label: '内容' },
    { label: '送达情况', align: 'center' },
    { label: '发送时间', align: 'center' },
];

// Hosted links: key, feature lock, address with note, last change and actions.
export const LINK_HOST_COLUMNS = 'lg:grid-cols-[minmax(180px,1fr)_132px_minmax(240px,2fr)_128px_160px]';
export const LINK_HOST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '键名' },
    { label: '功能锁', align: 'center' },
    { label: '链接' },
    { label: '更新时间', align: 'center' },
    { label: '操作', align: 'center' },
];

// Data host usage rows: user, space used and actions.
export const DATA_HOST_USER_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_220px_72px]';
export const DATA_HOST_USER_HEADINGS: readonly ListColumnHeading[] = [
    { label: '用户' },
    { label: '已用空间', align: 'center' },
    { label: '操作', align: 'center' },
];
