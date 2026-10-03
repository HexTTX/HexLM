// Wholesale (FD 三十二): orders the owner opens for his wholesalers, paid offline and minted on
// booking, the fetches of their card numbers, and what a wholesaler can buy.
import type { CardBatchCounts } from './cardBatch';
import type { Order } from './order';
import { formatFen, priceGrant } from './pricing';
import { wholesaleDiscountWords } from './agent';

/** A wholesale order with its packs, its cards and where they stand (`GET /agents/wholesale`). */
export interface WholesaleOrder extends Order {
    packs: number;
    pack_cards: number;
    cards: number;
    counts: CardBatchCounts;
    expires_at: string | null;
}

export interface WholesaleOrderListResponse {
    items: WholesaleOrder[];
    total: number;
}

export interface WholesaleLine {
    app_id: string;
    name: string;
}

/** A wholesaler an order can be opened for (`GET /agents/wholesale/buyers`). */
export interface WholesaleBuyer {
    id: string;
    name: string;
    discount_bps: number;
    min_qty: number | null;
    lines: WholesaleLine[];
}

/** A row a wholesaler can buy: one pack, the list price and his price (`GET /agents/wholesale/items`). */
export interface WholesaleItem {
    item_type: string;
    item_code: string;
    edition?: string;
    edition_name?: string;
    pack_cards: number;
    list_minor: number;
    unit_minor: number;
}

/** One time an agent fetched the numbers of a wholesale order (`GET /agents/wholesale/fetches`). */
export interface WholesaleFetch {
    id: string;
    agent_id: string;
    agent_name: string;
    purchase_id: string;
    order_code: string;
    app_id: string;
    app_name: string;
    item_words: string;
    count: number;
    ip: string;
    created_at: string;
}

export interface WholesaleFetchListResponse {
    items: WholesaleFetch[];
    total: number;
}

/** A wholesaler's terms and prices on one line (`GET /agent/wholesale/prices`). */
export interface WholesalePriceList {
    discount_bps: number | null;
    min_qty: number | null;
    items: WholesaleItem[];
}

export interface WholesaleCreatePayload {
    agent_id: string;
    app_id: string;
    item_type: string;
    item_code: string;
    edition: string;
    packs: number;
    note: string;
}

export type WholesaleTab = 'orders' | 'fetches';
export type WholesaleStatusFilter = 'all' | 'created' | 'fulfilled' | 'closed';

export const WHOLESALE_PAGE_SIZE = 15;
// One order mints at most this many cards.
export const WHOLESALE_CARDS_MAX = 1000;

export const WHOLESALE_STATUS_FILTERS: ReadonlyArray<{ value: WholesaleStatusFilter; label: string }> = [
    { value: 'all', label: '全部状态' },
    { value: 'created', label: '待支付' },
    { value: 'fulfilled', label: '已履约' },
    { value: 'closed', label: '已关闭' },
];

// How many cards one pack of an item mints: a rebind row's count, one for every other kind.
export function wholesalePackCards(itemType: string, itemCode: string): number {
    if (itemType !== 'ReBind') return 1;
    const count = Number(itemCode.split(':')[1] ?? '1');
    return Number.isInteger(count) && count > 0 ? count : 1;
}

// The cards an order mints: its packs times what a pack holds.
export function wholesaleCards(order: Pick<Order, 'item_type' | 'item_code' | 'quantity'>): number {
    return Math.max(order.quantity, 1) * wholesalePackCards(order.item_type, order.item_code);
}

// How much of an order: "× 20 张", or "× 4 份" for packs of several codes.
export function wholesaleAmountWords(order: Pick<Order, 'item_type' | 'item_code' | 'quantity'>): string {
    const packCards = wholesalePackCards(order.item_type, order.item_code);
    return packCards > 1 ? `× ${order.quantity} 份` : `× ${order.quantity} 张`;
}

// An item as the create dialog offers it: "月卡 · 30 天 · ¥15.92"; packs of several codes say
// how many a pack holds.
export function wholesaleItemWords(item: WholesaleItem): string {
    const words = priceGrant(item.item_type, item.item_code).words;
    const named = item.edition_name ? `${item.edition_name} · ${words}` : words;
    return `${named} · ${formatFen(item.unit_minor)}${item.pack_cards > 1 ? ' 一份' : ''}`;
}

export function wholesaleItemKey(item: Pick<WholesaleItem, 'item_type' | 'item_code' | 'edition'>): string {
    return `${item.item_type}|${item.item_code}|${item.edition ?? ''}`;
}

// A buyer's terms as the create dialog lists them: "八折 · 起订 10 张".
export function wholesaleTermsWords(discountBps: number, minQty: number | null): string {
    const discount = wholesaleDiscountWords(discountBps);
    return minQty ? `${discount} · 起订 ${minQty} 张` : discount;
}

// Where a batch's cards stand, the empty states left out: "未兑 12 · 已兑 8".
export function wholesaleCountsWords(counts: CardBatchCounts): string {
    const parts = [`未兑 ${counts.unused}`, `已兑 ${counts.redeemed}`];
    if (counts.expired > 0) parts.push(`过期 ${counts.expired}`);
    if (counts.revoked > 0) parts.push(`吊销 ${counts.revoked}`);
    return parts.join(' · ');
}
