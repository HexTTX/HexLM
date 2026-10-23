import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// The wide-screen columns of the appeal list: appeal, verdict and submitted time.
export const APPEAL_LIST_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_88px_150px]';

export const APPEAL_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '申诉' },
    { label: '结论', align: 'center' },
    { label: '提交时间' },
];
