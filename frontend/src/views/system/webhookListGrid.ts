import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// The wide-screen columns of the 网络钩子 lists. The column header and every row use the same
// template so their edges line up.

// Lines: line and events, endpoint, state, last delivery and actions.
export const WEBHOOK_LINE_COLUMNS = 'lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.5fr)_88px_minmax(0,1.1fr)_112px]';

export const WEBHOOK_LINE_HEADINGS: readonly ListColumnHeading[] = [
    { label: '软件线' },
    { label: '接收地址' },
    { label: '状态', align: 'center' },
    { label: '最近一次投递' },
    { label: '操作', align: 'center' },
];

// Deliveries: event ID over its line and timing, event type, state with its time, and redeliver.
export const WEBHOOK_DELIVERY_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_128px_160px_56px]';

export const WEBHOOK_DELIVERY_HEADINGS: readonly ListColumnHeading[] = [
    { label: '事件' },
    { label: '类型' },
    { label: '状态', align: 'end' },
    { label: '操作', align: 'center' },
];
