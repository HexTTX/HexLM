import type { ListColumnHeading } from '@/components/ListColumnHeader.vue';

// The wide-screen columns of the agent module's lists. Each list's column header and its rows use
// the same template, so every title sits over its column. Below lg the rows are flexible cards.

export const AGENT_LIST_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_96px_96px_96px]';
export const AGENT_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '游商' }, { label: '类型', align: 'center' }, { label: '状态', align: 'center' }, { label: '操作', align: 'center' },
];

export const GRADE_LIST_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_96px_minmax(140px,180px)_140px_88px]';
export const GRADE_LIST_HEADINGS: readonly ListColumnHeading[] = [
    { label: '游商' }, { label: '类型', align: 'center' }, { label: '档位', align: 'center' }, { label: '本期净成交', align: 'end' }, { label: '操作', align: 'center' },
];

export const PAYOUT_DUE_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_96px_140px_112px]';
export const PAYOUT_DUE_HEADINGS: readonly ListColumnHeading[] = [
    { label: '游商' }, { label: '类型', align: 'center' }, { label: '应付', align: 'end' }, { label: '操作', align: 'center' },
];

// The owner's commissions name the agent and carry the tier; an agent's own lead with the tier.
export const COMMISSION_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_120px_120px_96px_88px]';
export const COMMISSION_HEADINGS: readonly ListColumnHeading[] = [
    { label: '游商' }, { label: '来源', align: 'center' }, { label: '佣金', align: 'end' }, { label: '状态', align: 'center' }, { label: '操作', align: 'center' },
];
export const AGENT_COMMISSION_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_120px_96px]';
export const AGENT_COMMISSION_HEADINGS: readonly ListColumnHeading[] = [
    { label: '来源' }, { label: '佣金', align: 'end' }, { label: '状态', align: 'center' },
];

export const PAYOUT_RECORD_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_140px_88px]';
export const PAYOUT_RECORD_HEADINGS: readonly ListColumnHeading[] = [
    { label: '游商' }, { label: '金额', align: 'end' }, { label: '操作', align: 'center' },
];
export const AGENT_PAYOUT_RECORD_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_140px]';
export const AGENT_PAYOUT_RECORD_HEADINGS: readonly ListColumnHeading[] = [
    { label: '打款' }, { label: '金额', align: 'end' },
];

export const WHOLESALE_ORDER_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_120px_96px_112px]';
export const WHOLESALE_ORDER_HEADINGS: readonly ListColumnHeading[] = [
    { label: '批发单' }, { label: '金额', align: 'end' }, { label: '状态', align: 'center' }, { label: '操作', align: 'center' },
];

export const WHOLESALE_FETCH_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_120px_112px]';
export const WHOLESALE_FETCH_HEADINGS: readonly ListColumnHeading[] = [
    { label: '游商' }, { label: '张数', align: 'center' }, { label: '操作', align: 'center' },
];

export const STORE_LINK_COLUMNS = 'lg:grid-cols-[minmax(160px,1fr)_minmax(260px,2fr)_140px_176px]';
export const STORE_LINK_HEADINGS: readonly ListColumnHeading[] = [
    { label: '归属' }, { label: '链接' }, { label: '开通时间', align: 'center' }, { label: '操作', align: 'center' },
];

// The periods list sits in a dialog and a narrow card too, so its columns start at sm.
export const GRADE_PERIOD_COLUMNS = 'sm:grid-cols-[minmax(0,1fr)_140px_72px]';
export const GRADE_PERIOD_HEADINGS: readonly ListColumnHeading[] = [
    { label: '月份' }, { label: '净成交', align: 'end' }, { label: '变动', align: 'center' },
];
