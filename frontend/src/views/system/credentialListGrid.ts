import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// The columns of the 登录应用 and 发信通道 lists from sm up, in the order the cells show (the rows
// reorder their cells with sm:order). The column header and every row use the same template.

export const OAUTH_APP_COLUMNS = 'sm:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)_minmax(0,1.6fr)_76px_80px]';

export const OAUTH_APP_HEADINGS: readonly ListColumnHeading[] = [
    { label: '平台' },
    { label: 'AppID' },
    { label: '回调地址' },
    { label: '状态', align: 'center' },
    { label: '操作', align: 'center' },
];

export const SENDER_CONFIG_COLUMNS = 'sm:grid-cols-[minmax(0,1.3fr)_minmax(0,1.7fr)_76px_112px]';

export const SENDER_CONFIG_HEADINGS: readonly ListColumnHeading[] = [
    { label: '发信服务' },
    { label: '发件信息' },
    { label: '状态', align: 'center' },
    { label: '操作', align: 'center' },
];
