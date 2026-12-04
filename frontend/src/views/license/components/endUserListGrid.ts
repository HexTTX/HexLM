import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// The wide-screen columns of the profile list: identity, level, sign-in mode, rights, state, last seen
// and actions. The column header and every row use the same template so their edges line up.
export const END_USER_LIST_COLUMNS = 'lg:grid-cols-[minmax(220px,1.5fr)_80px_88px_minmax(200px,1.3fr)_minmax(150px,1fr)_150px_56px]';

export const END_USER_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '用户' },
    { label: '等级', align: 'center' },
    { label: '方式', align: 'center' },
    { label: '权益' },
    { label: '状态', align: 'center' },
    { label: '最近认证' },
    { label: '' },
];
