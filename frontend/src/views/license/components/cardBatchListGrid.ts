import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// The wide-screen columns of the card batch list: batch, source, counts, redeem deadline, handler,
// created time and actions. The column header and every row use the same template.
export const CARD_BATCH_LIST_COLUMNS = 'lg:grid-cols-[minmax(220px,1.4fr)_96px_minmax(220px,1.3fr)_112px_minmax(120px,0.9fr)_150px_56px]';

export const CARD_BATCH_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '批次' },
    { label: '来源', align: 'center' },
    { label: '卡数', align: 'center' },
    { label: '兑换期限', align: 'center' },
    { label: '经办', align: 'center' },
    { label: '创建时间', align: 'center' },
    { label: '' },
];
