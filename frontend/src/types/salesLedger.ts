import { PAY_CHANNEL_LABELS, PAY_WALLET_LABELS, type PayChannel, type PayWallet } from '@/types/merchantConfig';
import type { OrderSource } from '@/types/order';
import { formatFen } from '@/types/pricing';

export type LedgerKind = 'receipt' | 'refund' | 'commission';
export type LedgerKindFilter = 'all' | LedgerKind;

/**
 * One sum of money in the sales ledger (`GET /ledger/sales`); a refund and a commission payout have
 * a negative amount. A payout row has no order: it names the agent paid and the transfer.
 */
export interface LedgerEntry {
    kind: LedgerKind;
    at: string;
    amount_minor: number; // Unit: fen, negative for a refund
    currency: string;
    purchase_id: string;
    order_code: string;
    app_id: string;
    app_name: string;
    source: OrderSource;
    item_words: string;
    pay_channel: string;
    wallet: string;
    merchant_name: string;
    // Paid offline on a console order; no merchant config took it.
    offline: boolean;
    out_trade_no: string;
    platform_txn_id: string;
    ask_id: string;
    out_refund_no: string;
    refund_reason: string;
    agent_id: string;
    agent_name: string;
    payout_ref: string;
    payout_count: number;
}

export interface LedgerSummary {
    receipt_count: number;
    receipt_minor: number;
    refund_count: number;
    refund_minor: number; // Positive
    commission_count: number;
    commission_minor: number; // Positive
    net_minor: number;
}

export interface LedgerPage {
    items: LedgerEntry[];
    total: number;
    summary: LedgerSummary;
    from: string; // YYYY-MM-DD, business days, both ends included
    to: string;
}

/** A merchant config the channel filter offers (`GET /ledger/sales/merchants`). */
export interface LedgerMerchant {
    merchant_config_id: string;
    name: string;
    pay_channel: string;
    wallet: string;
}

export const LEDGER_PAGE_SIZE = 15;
export const LEDGER_RANGE_MAX_DAYS = 366;
// The merchant filter for console orders paid offline.
export const LEDGER_MERCHANT_OFFLINE = 'offline';

export const LEDGER_KIND_FILTERS: ReadonlyArray<{ value: LedgerKindFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'receipt', label: '收款' },
    { value: 'refund', label: '退款' },
    { value: 'commission', label: '佣金' },
];

// An agent's own ledger has no payouts.
export const AGENT_LEDGER_KIND_FILTERS = LEDGER_KIND_FILTERS.filter(option => option.value !== 'commission');

export const LEDGER_KIND_LABELS: Record<LedgerKind, string> = {
    receipt: '收款',
    refund: '退款',
    commission: '佣金',
};

// signedFen shows a ledger amount with its direction: +¥29.90 in, −¥29.90 out.
export function signedFen(minor: number): string {
    return `${minor < 0 ? '−' : '+'}${formatFen(Math.abs(minor))}`;
}

// How a row's money moved: the wallet and the channel, or offline.
export function ledgerChannelWords(entry: Pick<LedgerEntry, 'offline' | 'wallet' | 'pay_channel'>): string {
    if (entry.offline) return '线下';
    const wallet = PAY_WALLET_LABELS[entry.wallet as PayWallet];
    const channel = PAY_CHANNEL_LABELS[entry.pay_channel as PayChannel] ?? entry.pay_channel;
    return wallet && channel ? `${wallet} · ${channel}` : channel || '—';
}

// The number a row is matched by at the channel or the bank: the transaction for a receipt, the
// refund number for a refund, the transfer for a payout.
export function ledgerReference(entry: Pick<LedgerEntry, 'kind' | 'offline' | 'platform_txn_id' | 'out_refund_no' | 'payout_ref'>): string {
    if (entry.kind === 'receipt') return entry.platform_txn_id;
    if (entry.kind === 'commission') return entry.payout_ref;
    if (entry.offline) return '线下已退';
    return entry.out_refund_no;
}

// A month as the first and last day, from the first day of a month and a step in months.
export function shiftMonth(firstDay: string, months: number): { from: string; to: string } {
    const [year, month] = firstDay.split('-').map(Number) as [number, number];
    const index = year * 12 + (month - 1) + months;
    const shiftedYear = Math.floor(index / 12);
    const shiftedMonth = index % 12 + 1;
    const lastDay = new Date(Date.UTC(shiftedYear, shiftedMonth, 0)).getUTCDate();
    const pad = (value: number) => String(value).padStart(2, '0');
    return {
        from: `${shiftedYear}-${pad(shiftedMonth)}-01`,
        to: `${shiftedYear}-${pad(shiftedMonth)}-${pad(lastDay)}`,
    };
}

// Whether a range is exactly one calendar month.
export function isWholeMonth(from: string, to: string): boolean {
    return from.endsWith('-01') && shiftMonth(from, 0).to === to;
}

// monthWords names a month: 2026 年 10 月.
export function monthWords(firstDay: string): string {
    const [year, month] = firstDay.split('-');
    return `${year} 年 ${Number(month)} 月`;
}

// rangeWords names a chosen range, the years left out when both ends fall in the given year.
export function rangeWords(from: string, to: string, currentYear: string): string {
    const short = (day: string) => (day.startsWith(`${currentYear}-`) ? day.slice(5) : day);
    return from.slice(0, 4) === currentYear && to.slice(0, 4) === currentYear ? `${short(from)} 至 ${short(to)}` : `${from} 至 ${to}`;
}

// The days a range covers, both ends included; NaN for a date that does not read.
export function rangeDays(from: string, to: string): number {
    const start = Date.parse(`${from}T00:00:00Z`);
    const end = Date.parse(`${to}T00:00:00Z`);
    return Math.round((end - start) / 86_400_000) + 1;
}
