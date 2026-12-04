import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// The wide-screen columns of the price list: grant, edition, price, sale entries and actions. The
// column header and every row use the same template so their edges line up.
export const PRICE_LIST_COLUMNS = 'lg:grid-cols-[minmax(220px,1fr)_140px_136px_minmax(220px,1fr)_96px]';

export const PRICE_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '内容' },
    { label: '版本', align: 'center' },
    { label: '价格', align: 'end' },
    { label: '售卖入口' },
    { label: '操作', align: 'center' },
];
