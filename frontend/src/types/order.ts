import type { CardRedeemer } from '@/types/cardBatch';
import { formatFen, priceGrant } from '@/types/pricing';

export type OrderStatus = 'Created' | 'Paid' | 'Fulfilled' | 'Closed' | 'Refunded';
export type OrderStatusGroup = 'all' | 'created' | 'paid' | 'fulfilled' | 'closed' | 'refunded';
// The entry an order came through, named the way the card page names a batch's source.
export type OrderSource = 'shop' | 'in_app' | 'direct' | 'wholesale';
export type OrderSourceFilter = 'all' | OrderSource;
export type OrderBuyerKind = 'user' | 'ad' | 'org';
// A seat order either renews an organization for one period or adds seats up to its end date.
export type SeatAction = 'renew' | 'add';

/** One order as the order page shows it (`GET /market/orders`). */
export interface Order {
    purchase_id: string;
    order_code: string;
    app_id: string;
    app_name: string;
    source: OrderSource;
    item_type: string;
    item_code: string;
    item_words: string;
    amount_minor: number; // Unit: fen
    currency: string;
    status: OrderStatus;
    // A console order a day old without its money.
    overdue: boolean;
    purchased_at: string;
    paid_at: string | null;
    fulfilled_at: string | null;
    pay_channel: string;
    wallet: string;
    out_trade_no: string;
    // The channel's transaction number, or the offline reference a console order was booked with.
    platform_txn_id: string;
    buyer: CardRedeemer | null;
    advertiser: string;
    // The wholesaler of a wholesale order, named even after he was deleted; quantity is its packs.
    buyer_agent_id: string;
    buyer_agent_name: string;
    // The organization of a seat order, named even after it was deleted; quantity is its seats.
    buyer_org_id: string;
    buyer_org_name: string;
    quantity: number;
    // What a level perk, a coupon or a sale took off; amount_minor is what was left to pay. The perk
    // is Level or Upgrade on an in-app order that took one, empty otherwise.
    discount_minor: number;
    perk_kind?: string;
    coupon_code: string;
    sale_name: string;
    // The agent a shop or in-app order is recorded for, named even after he was deleted.
    sold_by_agent_id: string;
    sold_by_agent_name: string;
    created_by_name: string;
    note: string;
    card_total: number;
    card_redeemed: number;
    refund_ask_id: string;
    refund_status: string;
}

export interface OrderListResponse {
    items: Order[];
    total: number;
}

/** A price row a console order can sell (`GET /market/orders/items`). */
export interface OrderItem {
    item_type: string;
    item_code: string;
    edition?: string;
    edition_name?: string;
    amount_minor: number;
    features: string[];
}

export const ORDER_PAGE_SIZE = 15;
export const ORDER_NOTE_MAX = 150;
export const ORDER_ADVERTISER_MAX = 50;
export const OFFLINE_REF_MAX = 64;
export const SEAT_ORDER_SEATS_MAX = 10000;

export const ORDER_STATUS_GROUPS: ReadonlyArray<{ value: OrderStatusGroup; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'created', label: '待支付' },
    { value: 'paid', label: '已收款' },
    { value: 'fulfilled', label: '已履约' },
    { value: 'closed', label: '已关闭' },
    { value: 'refunded', label: '已退款' },
];

export const ORDER_SOURCE_FILTERS: ReadonlyArray<{ value: OrderSourceFilter; label: string }> = [
    { value: 'all', label: '全部入口' },
    { value: 'shop', label: '网店' },
    { value: 'in_app', label: '端内' },
    { value: 'direct', label: '后台开单' },
    { value: 'wholesale', label: '批发' },
];

export const ORDER_STATUS_LABELS: Record<OrderStatus, string> = {
    Created: '待支付',
    Paid: '已收款',
    Fulfilled: '已履约',
    Closed: '已关闭',
    Refunded: '已退款',
};

/**
 * Badge tones by state: money in but nothing out yet warns, done is green, ended is outlined. A
 * console order overdue for its money takes the warning tone under its own label.
 */
export const ORDER_STATUS_CLASSES: Record<OrderStatus, string> = {
    Created: 'border-transparent bg-muted text-muted-foreground',
    Paid: 'border-transparent bg-warning/10 text-warning',
    Fulfilled: 'border-transparent bg-success/10 text-success',
    Closed: 'border-border/70 bg-transparent font-normal text-muted-foreground',
    Refunded: 'border-border/70 bg-transparent font-normal text-muted-foreground',
};

export const ORDER_OVERDUE_LABEL = '该催收';
export const ORDER_OVERDUE_CLASS = 'border-transparent bg-warning/10 text-warning';

// Refund asks still open on an order; a new refund waits until they are done.
export const REFUND_UNDER_WAY = ['Pending', 'Refunding', 'Failed'];

// What a console order sells to a person; ads go to advertisers only.
export const ORDER_USER_ITEM_TYPES = ['TIME', 'COIN', 'ReBind', 'Freeze', 'FeatCode'];

export function isConsoleOrder(order: Pick<Order, 'source'>): boolean {
    return order.source === 'direct' || order.source === 'wholesale';
}

// The key the item select stores for a row: type, code and edition together.
export function orderItemKey(item: OrderItem): string {
    return `${item.item_type}|${item.item_code}|${item.edition ?? ''}`;
}

// What an item sells, its edition first, the way the order list names it.
export function orderItemWords(item: OrderItem): string {
    const words = priceGrant(item.item_type, item.item_code).words;
    return item.edition_name ? `${item.edition_name} · ${words}` : words;
}

/** What a seat order's item code records: a renewal is Seat:period, an add-on SeatAdd:period:remaining. */
export interface SeatOrderTerms {
    add: boolean;
    periodDays: number;
    remainingDays: number;
}

export function parseSeatOrderCode(itemCode: string): SeatOrderTerms | null {
    const renewal = /^Seat:([1-9]\d*)$/.exec(itemCode);
    if (renewal) return { add: false, periodDays: Number(renewal[1]), remainingDays: 0 };
    const addOn = /^SeatAdd:([1-9]\d*):([1-9]\d*)$/.exec(itemCode);
    return addOn ? { add: true, periodDays: Number(addOn[1]), remainingDays: Number(addOn[2]) } : null;
}

const PERK_LABELS: Record<string, string> = { Level: '等级折扣', Upgrade: '升级优惠' };

// The promotion line of an order: the level perk first, then the coupon or the sale, and what they
// took off together; empty without one.
export function orderDiscountLine(order: Pick<Order, 'discount_minor' | 'perk_kind' | 'coupon_code' | 'sale_name'>): string {
    if (!order.discount_minor) return '';
    const off = `减 ${formatFen(order.discount_minor)}`;
    const perk = PERK_LABELS[order.perk_kind ?? ''] ?? '';
    const promotion = order.coupon_code ? `券 ${order.coupon_code}` : order.sale_name ? `限时折扣 ${order.sale_name}` : '';
    const source = [perk, promotion].filter(Boolean).join(' + ');
    return source ? `${source} ${off}` : off;
}

/** The seat line of a seat order: "N 席 · D 天" for a renewal, "加 N 席 · 按剩余 R 天折算" for an add-on. */
export function seatOrderLine(order: Pick<Order, 'item_type' | 'item_code' | 'quantity'>): string {
    if (order.item_type !== 'SeatPack') return '';
    const terms = parseSeatOrderCode(order.item_code);
    if (!terms) return '';
    return terms.add ? `加 ${order.quantity} 席 · 按剩余 ${terms.remainingDays} 天折算` : `${order.quantity} 席 · ${terms.periodDays} 天`;
}

/** Days left to an end date, a part of a day counting whole, the way the server prices an add-on. */
export function seatRemainingDays(expiresAt: string | null, now = Date.now()): number {
    if (!expiresAt) return 0;
    const left = new Date(expiresAt).getTime() - now;
    return left > 0 ? Math.ceil(left / 86_400_000) : 0;
}

/** The amount of a seat order in fen: the unit times the seats, an add-on that times the days left over the period, half up. */
export function seatOrderAmount(unitMinor: number, seats: number, periodDays: number, remainingDays: number | null): number {
    if (remainingDays === null) return unitMinor * seats;
    return Math.floor((2 * unitMinor * seats * remainingDays + periodDays) / (2 * periodDays));
}
