// The business board's revenue break (FD 三十五): a range's receipts and refunds by item, refunds
// counted against the item they undo, the total the sales ledger's receipts less its refunds.
import { formatFen, PRICE_ITEM_TYPE_LABELS, type PriceItemType } from './pricing';

export interface RevenueSummary {
    receipt_count: number;
    receipt_minor: number;
    refund_count: number;
    refund_minor: number; // Positive
    net_minor: number;
}

/** One item of one line (`GET /ledger/revenue`, `GET /agent/ledger/revenue`). */
export interface RevenueItem extends RevenueSummary {
    app_id: string;
    app_name: string;
    item_type: string;
    item_code: string; // A seat order by its period, Seat:days
    edition_name: string;
    words: string; // Edition first: 专业版 · 月卡 · 30 天
}

/** The items of one item type, highest net first. */
export interface RevenueGroup {
    item_type: string;
    net_minor: number;
    items: RevenueItem[];
}

export interface RevenueBreak {
    from: string; // YYYY-MM-DD, business days, both ends included
    to: string;
    summary: RevenueSummary;
    groups: RevenueGroup[];
}

export const EMPTY_REVENUE_SUMMARY: RevenueSummary = { receipt_count: 0, receipt_minor: 0, refund_count: 0, refund_minor: 0, net_minor: 0 };

export function revenueTypeLabel(itemType: string): string {
    return PRICE_ITEM_TYPE_LABELS[itemType as PriceItemType] ?? itemType;
}

// An item's part of the total net, or null when it is not drawn: nothing is shared out of a total
// that is not above zero, and an item that lost money has no part.
export function revenueShare(netMinor: number, totalMinor: number): number | null {
    if (totalMinor <= 0 || netMinor <= 0) return null;
    return Math.min(1, netMinor / totalMinor);
}

// A share in whole percent; a sliver that would round to nothing still shows.
export function shareWords(share: number): string {
    const percent = Math.round(share * 100);
    return percent === 0 ? '<1%' : `${percent}%`;
}

// The small line under an item: the line when several are shown, the receipts and the refunds,
// the refunds left out when there were none.
export function revenueItemMeta(item: Pick<RevenueItem, 'app_name' | 'receipt_count' | 'receipt_minor' | 'refund_count' | 'refund_minor'>, withLine: boolean): string {
    const parts: string[] = [];
    if (withLine && item.app_name) parts.push(item.app_name);
    if (item.receipt_count > 0) parts.push(`${item.receipt_count} 笔`, `收 ${formatFen(item.receipt_minor)}`);
    if (item.refund_count > 0) parts.push(`退 ${formatFen(item.refund_minor)}`);
    return parts.join(' · ');
}
