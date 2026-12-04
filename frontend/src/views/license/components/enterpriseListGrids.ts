import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// Wide-screen columns of the member list in an enterprise: member, source, state and actions. The
// action column is fixed so the buttons of every row end on one edge.
export const ENTERPRISE_MEMBER_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_112px_84px_128px]';

export const ENTERPRISE_MEMBER_HEADINGS: readonly ListColumnHeading[] = [
    { label: '成员' },
    { label: '来源', align: 'center' },
    { label: '状态', align: 'center' },
    { label: '' },
];

// Wide-screen columns of the shared credentials: credential, mode and actions.
export const ENTERPRISE_CREDENTIAL_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_96px_128px]';

export const ENTERPRISE_CREDENTIAL_HEADINGS: readonly ListColumnHeading[] = [
    { label: '凭据' },
    { label: '模式', align: 'center' },
    { label: '' },
];
