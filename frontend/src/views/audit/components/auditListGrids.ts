import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// Wide-screen columns of the sales ledger: kind, the entry and its details, amount and the open
// button. The agent's own ledger opens nothing, so it has no button column.
export const LEDGER_LIST_COLUMNS = 'lg:grid-cols-[80px_minmax(0,1fr)_128px_80px]';
export const LEDGER_AGENT_LIST_COLUMNS = 'lg:grid-cols-[80px_minmax(0,1fr)_128px]';

export const LEDGER_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '类型', align: 'center' },
    { label: '明细' },
    { label: '金额', align: 'end' },
    { label: '操作', align: 'center' },
];
export const LEDGER_AGENT_LIST_HEADINGS: readonly ListColumnHeading[] = LEDGER_LIST_HEADINGS.slice(0, 3);

// Wide-screen columns of the code send log: time, line, purpose, channel, contact and result.
export const CODE_LOG_LIST_COLUMNS = 'lg:grid-cols-[150px_minmax(120px,1fr)_64px_minmax(130px,1fr)_minmax(140px,1fr)_minmax(200px,1.4fr)]';

export const CODE_LOG_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '时间', align: 'center' },
    { label: '软件线' },
    { label: '用途', align: 'center' },
    { label: '通道' },
    { label: '号码' },
    { label: '结果' },
];

// Wide-screen columns of the payment cases: kind, where and when it was found, amount and the
// handle button.
export const PAY_CASE_LIST_COLUMNS = 'lg:grid-cols-[104px_minmax(0,1fr)_148px_80px]';

export const PAY_CASE_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '种类', align: 'center' },
    { label: '差异' },
    { label: '金额', align: 'end' },
    { label: '操作', align: 'center' },
];
