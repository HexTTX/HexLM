import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// The wide-screen columns of the session monitor: user, device & version, IP & location,
// sign-in time, last heartbeat, status and actions. Header and every row share this template.
export const SESSION_LIST_COLUMNS = 'lg:grid-cols-[minmax(0,1.15fr)_minmax(0,1.25fr)_minmax(0,1.1fr)_112px_96px_72px_64px]';

export const SESSION_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '用户' },
    { label: '设备 · 版本' },
    { label: 'IP 与归属地' },
    { label: '登录', align: 'center' },
    { label: '最近心跳', align: 'center' },
    { label: '状态', align: 'center' },
    { label: '操作', align: 'center' },
];
