import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// The wide-screen columns of the order list: order, amount, source, state and action. The column header
// and every row use the same template so their edges line up.
export const ORDER_LIST_COLUMNS = 'lg:grid-cols-[minmax(280px,1fr)_112px_104px_104px_88px]';

export const ORDER_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '订单' },
    { label: '金额', align: 'end' },
    { label: '来源', align: 'center' },
    { label: '状态', align: 'center' },
    { label: '操作', align: 'center' },
];

// The refund list: refund ask, amount, origin, state and action.
export const REFUND_LIST_COLUMNS = 'lg:grid-cols-[minmax(280px,1fr)_112px_104px_104px_88px]';

export const REFUND_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '退款申请' },
    { label: '金额', align: 'end' },
    { label: '发起方', align: 'center' },
    { label: '状态', align: 'center' },
    { label: '操作', align: 'center' },
];
