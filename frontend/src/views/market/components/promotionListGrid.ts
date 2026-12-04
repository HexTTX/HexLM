import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// The wide-screen columns of the two promotion lists. The column header and every row use the same
// template so their edges line up.

// Coupons: code and name over the terms, uses, state and actions.
export const COUPON_LIST_COLUMNS = 'lg:grid-cols-[minmax(280px,1fr)_128px_96px_128px]';

export const COUPON_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '优惠券' },
    { label: '用量', align: 'center' },
    { label: '状态', align: 'center' },
    { label: '操作', align: 'center' },
];

// Limited-time sales: name over the terms, state and actions.
export const SALE_LIST_COLUMNS = 'lg:grid-cols-[minmax(280px,1fr)_96px_96px]';

export const SALE_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '限时折扣' },
    { label: '状态', align: 'center' },
    { label: '操作', align: 'center' },
];
