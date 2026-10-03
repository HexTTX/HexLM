// Commissions (FD 三十三): what agents earn on the orders recorded for them, this month's payouts
// and the marks that settle them.
import type { AgentKind } from './agent';
import { formatFen } from './pricing';

export type CommissionStatus = 'Locked' | 'Settlable' | 'Settled' | 'Revoked';
export type CommissionStatusFilter = 'all' | 'locked' | 'settlable' | 'settled' | 'revoked';
export type CommissionTier = 'Seller' | 'Upline1' | 'Upline2';
export type CommissionTab = 'queue' | 'commissions' | 'payouts';
export type AgentCommissionTab = 'commissions' | 'payouts';

/** What one agent is owed in this month's payout (`GET /agents/commissions/queue`). */
export interface PayoutDue {
    agent_id: string;
    agent_name: string;
    agent_kind: AgentKind;
    count: number;
    amount_minor: number; // Unit: fen, clawbacks taken off
    clawback_count: number;
    clawback_minor: number; // Negative
    earliest_at: string;
}

export interface PayoutQueueResponse {
    items: PayoutDue[];
    cutoff: string; // The first instant of the month in the business time zone
}

/** A payout marked paid, with the count and total the owner saw (`POST /agents/commissions/payouts`). */
export interface PayoutMarkPayload {
    agent_id: string;
    payout_ref: string;
    count: number;
    amount_minor: number;
}

/** One commission (`GET /agents/commissions`, `GET /agent/commissions`). */
export interface CommissionView {
    commission_id: string;
    // Empty on an agent's share of a downline's sale, with the order number and what was bought.
    purchase_id: string;
    order_code: string;
    app_id: string;
    app_name: string;
    item_words: string;
    order_amount_minor: number;
    // Empty on an agent's own page.
    agent_id: string;
    agent_name: string;
    tier: CommissionTier;
    clawback: boolean;
    amount_minor: number; // Unit: fen, negative for a clawback
    status: CommissionStatus;
    accrued_at: string;
    settlable_at: string;
    settled_at: string | null;
    payout_ref: string;
}

export interface CommissionListResponse {
    items: CommissionView[];
    total: number;
}

/** An agent's totals: in the guard period, due and not paid, paid so far. */
export interface CommissionSummary {
    locked_minor: number;
    due_minor: number;
    paid_minor: number;
}

export interface AgentCommissionListResponse extends CommissionListResponse {
    summary: CommissionSummary;
}

/** One payout mark (`GET /agents/commissions/payouts`, `GET /agent/commissions/payouts`). */
export interface PayoutRecord {
    agent_id?: string;
    agent_name?: string;
    payout_ref: string;
    count: number;
    amount_minor: number;
    settled_at: string;
    settled_by?: string;
    settled_by_name?: string;
}

export interface PayoutRecordListResponse {
    items: PayoutRecord[];
    total: number;
}

export const COMMISSION_PAGE_SIZE = 15;
export const PAYOUT_REF_MAX = 64;

export const COMMISSION_STATUS_FILTERS: ReadonlyArray<{ value: CommissionStatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'locked', label: '锁定' },
    { value: 'settlable', label: '可结' },
    { value: 'settled', label: '已结' },
    { value: 'revoked', label: '已冲销' },
];

export const COMMISSION_STATUS_LABELS: Record<CommissionStatus, string> = {
    Locked: '锁定',
    Settlable: '可结',
    Settled: '已结',
    Revoked: '已冲销',
};

/** Badge tones: locked is neutral, settlable waits for money, settled is done, revoked is outlined. */
export const COMMISSION_STATUS_CLASSES: Record<CommissionStatus, string> = {
    Locked: 'border-transparent bg-muted text-muted-foreground',
    Settlable: 'border-transparent bg-warning/10 text-warning',
    Settled: 'border-transparent bg-success/10 text-success',
    Revoked: 'border-border/70 bg-transparent font-normal text-muted-foreground',
};

export const COMMISSION_TIER_LABELS: Record<CommissionTier, string> = {
    Seller: '本人卖出',
    Upline1: '下级卖出',
    Upline2: '二级下级卖出',
};

// A commission's amount with its sign: a clawback is written −¥1.50.
export function commissionFen(minor: number): string {
    return minor < 0 ? `−${formatFen(-minor)}` : formatFen(minor);
}

// What a row says about where it stands: the day a locked one turns settlable, or the transfer
// a settled one was paid with.
export function commissionNote(item: Pick<CommissionView, 'status' | 'settlable_at' | 'payout_ref'>, monthDay: (at: string) => string): string {
    if (item.status === 'Locked') return `到 ${monthDay(item.settlable_at)} 可结`;
    if (item.status === 'Settled' && item.payout_ref) return `流水号 ${item.payout_ref}`;
    return '';
}
