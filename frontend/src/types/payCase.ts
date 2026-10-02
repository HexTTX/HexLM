import { formatFen } from '@/types/pricing';

export type PayCaseKind = 'LocalMissing' | 'RemoteMissing' | 'ClosedButPaid' | 'AmountMismatch' | 'RefundMissing' | 'FulfillStuck';
export type PayCaseStatus = 'Open' | 'Resolved';
export type PayCaseFoundBy = 'Callback' | 'Query' | 'Recon' | 'Fulfill';

/** One payment case with the local purchase beside the channel's side (`GET /ledger/pay-cases`). */
export interface PayCase {
    pay_case_id: string;
    kind: PayCaseKind;
    found_by: PayCaseFoundBy;
    status: PayCaseStatus;
    merchant_config_id: string;
    merchant_name: string;
    pay_channel: string;
    merchant_id: string;
    // Empty when no local purchase matches, as for a payment the channel has and we do not.
    app_id: string;
    app_name: string;
    purchase_id: string;
    display_code: string;
    purchase_status: string;
    local_amount_minor: number | null; // Unit: fen
    remote_amount_minor: number | null; // Unit: fen
    out_trade_no: string;
    platform_txn_id: string;
    pay_started_at: string | null;
    paid_at: string | null;
    detail: string;
    found_at: string;
    resolution: string;
    resolved_by_name: string;
    resolved_at: string | null;
}

export interface PayCaseListResponse {
    items: PayCase[];
    total: number;
    max_resolution_chars: number;
}

/** How far reconciliation got for one merchant config (`GET /ledger/recon-runs`). */
export interface ReconProgress {
    merchant_config_id: string;
    name: string;
    pay_channel: string;
    wallet: string;
    // False for aggregator configs: their statements cannot be matched line by line.
    reconciled: boolean;
    done_through: string;
    failed_date: string;
    failed_reason: string;
    failed_attempts: number;
}

export const PAY_CASE_RESOLUTION_MAX = 200;
export const PAY_CASE_PAGE_SIZE = 15;

export const PAY_CASE_KIND_LABELS: Record<PayCaseKind, string> = {
    LocalMissing: '本地缺单',
    RemoteMissing: '平台缺单',
    ClosedButPaid: '已关已付',
    AmountMismatch: '金额不符',
    RefundMissing: '退款缺记',
    FulfillStuck: '履约受阻',
};

export const PAY_CASE_FOUND_BY_LABELS: Record<PayCaseFoundBy, string> = {
    Callback: '回调',
    Query: '查单',
    Recon: '对账',
    Fulfill: '履约',
};

export const PURCHASE_STATUS_LABELS: Record<string, string> = {
    Created: '待支付',
    Paid: '已收款',
    Fulfilled: '已履约',
    Closed: '已关闭',
    Refunded: '已退款',
};

// What to check for each kind, after the handling the design gives each difference.
export const PAY_CASE_HINTS: Record<PayCaseKind, string> = {
    LocalMissing: '渠道收了钱，本地没有这一单。到商户后台核对这笔钱，要补发走后台开单，要退在商户后台原路退。',
    RemoteMissing: '本地记着已收款，渠道却查无此单。到商户后台核对这笔钱是否真的到账，没到账的要收回已发的权益。',
    ClosedButPaid: '这一单已关闭，渠道又收到了钱。核对后要么补发走后台开单，要么点"原路退款"。',
    AmountMismatch: '两边金额对不上，这一单停着不发。到商户后台核对这笔钱，补发走后台开单，退钱走退款。',
    RefundMissing: '渠道已经退了款，本地这一单还没记成已退款。核对是谁退的，确认后点"补记已退"收回权益。',
    FulfillStuck: '钱到了，权益多次发不出去。查明原因后重新发放，发不了的点"原路退款"。',
};

// Phone wording of the hints, short enough for one line at 390px.
export const PAY_CASE_HINTS_SHORT: Record<PayCaseKind, string> = {
    LocalMissing: '渠道收了钱、本地没这一单，核对后补发或原路退',
    RemoteMissing: '本地已收款、渠道查无此单，核对钱是否到账',
    ClosedButPaid: '单已关又收到钱，核对后补发或原路退款',
    AmountMismatch: '两边金额对不上，核对后补发或退钱',
    RefundMissing: '渠道已退款、本地没记，核对后补记已退',
    FulfillStuck: '权益发不出去，查明后重发或原路退',
};
export const PAY_CASE_STATUS_FILTERS = [
    { value: 'Open', label: '未结' },
    { value: 'Resolved', label: '已结' },
    { value: 'all', label: '全部' },
] as const;

export const PAY_CASE_KIND_FILTERS = [
    { value: 'all', label: '全部种类' },
    ...(Object.keys(PAY_CASE_KIND_LABELS) as PayCaseKind[]).map(kind => ({ value: kind, label: PAY_CASE_KIND_LABELS[kind] })),
];

// payCaseAmountText shows both sides when both are known, otherwise the side that is.
export function payCaseAmountText(item: Pick<PayCase, 'local_amount_minor' | 'remote_amount_minor'>): string {
    const local = item.local_amount_minor;
    const remote = item.remote_amount_minor;
    if (local !== null && remote !== null) return `本地 ${formatFen(local)} / 渠道 ${formatFen(remote)}`;
    if (local !== null) return `本地 ${formatFen(local)}`;
    if (remote !== null) return `渠道 ${formatFen(remote)}`;
    return '';
}

// shortBillDate turns 2026-10-01 into 10-01 for the progress lines.
export function shortBillDate(date: string): string {
    return date.length === 10 ? date.slice(5) : date;
}

export type ReconProgressState = 'skipped' | 'failed' | 'done' | 'pending';

// reconProgressState decides what a progress line says: aggregators are not reconciled, a recent
// day that did not get done comes first, then the latest day done.
export function reconProgressState(item: ReconProgress): ReconProgressState {
    if (!item.reconciled) return 'skipped';
    if (item.failed_date) return 'failed';
    if (item.done_through) return 'done';
    return 'pending';
}
