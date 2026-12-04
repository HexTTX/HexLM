import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// The wide-screen columns of the 收款配置 list: config, status, last test, daily cap and actions. The
// column header and every row use the same template so their edges line up.
export const MERCHANT_LIST_COLUMNS = 'lg:grid-cols-[minmax(240px,1fr)_76px_88px_144px_120px]';

export const MERCHANT_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '收款配置' },
    { label: '状态', align: 'center' },
    { label: '测通', align: 'center' },
    { label: '每日限额', align: 'end' },
    { label: '操作', align: 'center' },
];
