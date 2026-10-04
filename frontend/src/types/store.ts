import { isAxiosError } from 'axios';
import { priceGrant } from '@/types/pricing';

/**
 * One thing a store sells (`GET /api/store/:storeId`). Edition is the code of the edition a row is
 * for, absent on the main line; features are what a TIME tier bundles, then what the edition opens.
 */
export interface StoreItem {
    item_type: string;
    item_code: string;
    edition?: string;
    edition_name?: string;
    amount_minor: number;  // Unit: fen
    features: string[];
    // On a running sale: the price it came down from, the part paid and when the sale ends.
    list_minor?: number;
    sale_rate_bps?: number;
    sale_ends_at?: string;
}

/** What a store page shows; a closed store lists nothing. */
export interface StoreView {
    store_id: string;
    line_name: string;
    line_icon: string;
    open: boolean;
    items: StoreItem[];
    wallets: string[];
    email_enabled: boolean;
    // Whether the line takes coupon codes now.
    coupons?: boolean;
}

/** What a buyer pays through: a QR payload to draw, or a page to open. */
export interface StorePayEntry {
    wallet: string;
    kind: 'qr' | 'url';
    content: string;
    expires_at: string;
}

export type StoreCardState = 'unused' | 'redeemed' | 'revoked' | 'expired';

/** One card of an order; the number is there only while the card can be redeemed. */
export interface StoreOrderCard {
    state: StoreCardState;
    code?: string;
    expires_at: string;
}

export type StoreOrderStatus = 'Created' | 'Paid' | 'Fulfilled' | 'Closed' | 'Refunded';

/** What an order page shows (`GET /api/order/:purchaseId`); what is set follows the status. */
export interface StoreOrderView {
    line_name: string;
    line_icon: string;
    item_type: string;
    item_code: string;
    edition_name?: string;
    amount_minor: number;  // Unit: fen
    // What a coupon or a sale took off; amount_minor is what was paid.
    discount_minor?: number;
    display_code: string;
    purchased_at: string;
    status: StoreOrderStatus;
    pay_deadline?: string;
    wallets?: string[];
    pay?: StorePayEntry;
    pay_lapsed?: boolean;
    stuck?: boolean;
    cards?: StoreOrderCard[];
    store_id?: string;
    // Once the cards are out: the latest refund ask and whether a new one may be made.
    refund?: StoreRefundView;
}

export type StoreRefundStatus = 'Pending' | 'Refunding' | 'Failed' | 'Rejected' | 'Refunded';

export interface StoreRefundView {
    status?: StoreRefundStatus;
    reason?: string;
    verdict?: string;
    submitted_at?: string;
    can_ask: boolean;
    window_hours: number;
}

export const STORE_REFUND_REASON_MAX = 200;

// What the buyer reads about their ask. A failed refund is the seller's to sort out; the channel's
// words stay on the console.
export const STORE_REFUND_STATUS_WORDS: Record<StoreRefundStatus, string> = {
    Pending: '已提交，等待卖家处理',
    Refunding: '卖家已同意，钱正在原路退回',
    Failed: '退款遇到问题，卖家正在处理',
    Rejected: '卖家没有同意',
    Refunded: '已退款',
};

export type StorePayMode = 'scan' | 'mobile';

export const STORE_WALLET_LABELS: Record<string, string> = {
    WeChat: '微信',
    Alipay: '支付宝',
};

export const STORE_CARD_STATE_LABELS: Record<StoreCardState, string> = {
    unused: '未兑换',
    redeemed: '已兑换',
    revoked: '已作废',
    expired: '已过期',
};

// The groups a store page shows, in order (FD 26.2).
const STORE_ITEM_GROUPS: ReadonlyArray<{ type: string; label: string }> = [
    { type: 'TIME', label: '时长' },
    { type: 'COIN', label: '点数' },
    { type: 'FeatCode', label: '功能' },
    { type: 'ReBind', label: '换机码' },
    { type: 'Freeze', label: '冻结' },
];

export interface StoreItemGroup {
    type: string;
    label: string;
    items: StoreItem[];
}

/** Groups items by type, cheapest first within a group; empty groups are left out. */
export function groupStoreItems(items: StoreItem[]): StoreItemGroup[] {
    return STORE_ITEM_GROUPS
        .map(group => ({
            ...group,
            items: items.filter(item => item.item_type === group.type).sort((a, b) => a.amount_minor - b.amount_minor),
        }))
        .filter(group => group.items.length > 0);
}

/** Names an item the way the console's price list does, such as "月卡 · 30 天". */
export function storeItemWords(itemType: string, itemCode: string): string {
    return priceGrant(itemType, itemCode).words;
}

/** Names an item with its edition first, such as "专业版 · 月卡 · 30 天". */
export function storeItemTitle(item: { item_type: string; item_code: string; edition_name?: string }): string {
    const words = storeItemWords(item.item_type, item.item_code);
    return item.edition_name ? `${item.edition_name} · ${words}` : words;
}

export function storeItemKey(item: Pick<StoreItem, 'item_type' | 'item_code' | 'edition'>): string {
    return `${item.item_type}:${item.item_code}:${item.edition ?? ''}`;
}

export function formatYuan(amountMinor: number): string {
    return `¥${(amountMinor / 100).toFixed(2)}`;
}

const MOBILE_AGENT = /Android|iPhone|iPad|iPod|Mobile|HarmonyOS/i;

/** Phones pay on the wallet's mobile page, computers scan. */
export function detectPayMode(userAgent: string): StorePayMode {
    return MOBILE_AGENT.test(userAgent) ? 'mobile' : 'scan';
}

/** Names the chat app whose built-in browser cannot pay, if the page is open in one. */
export function inAppBrowser(userAgent: string): 'WeChat' | 'QQ' | null {
    if (/MicroMessenger/i.test(userAgent)) return 'WeChat';
    if (/\bQQ\//i.test(userAgent)) return 'QQ';
    return null;
}

/** A line icon is drawn only when it is an image address; otherwise the page shows a letter. */
export function storeIconImage(icon: string): string {
    const value = icon.trim();
    return /^(https?:\/\/|data:image\/|\/)/i.test(value) ? value : '';
}

/**
 * The contract error of a store request: its code, the words the server chose, and what a rate
 * limited answer (when to retry) or a question (its ID and picture) carries in detail.
 */
export interface StoreRequestError {
    status: number;
    code: number;
    message: string;
    retryAfter: string;
    humanId: string;
    humanImage: string;
}

function detailText(detail: Record<string, unknown> | undefined, key: string): string {
    const value = detail?.[key];
    return typeof value === 'string' ? value : '';
}

export function storeRequestError(err: unknown): StoreRequestError {
    if (isAxiosError(err)) {
        const data = err.response?.data as { code?: unknown; message?: unknown; detail?: Record<string, unknown> } | undefined;
        return {
            status: err.response?.status ?? 0,
            code: typeof data?.code === 'number' ? data.code : 0,
            message: typeof data?.message === 'string' ? data.message : '',
            retryAfter: detailText(data?.detail, 'retryAfter'),
            humanId: detailText(data?.detail, 'humanId'),
            humanImage: detailText(data?.detail, 'humanImage'),
        };
    }
    return { status: 0, code: 0, message: '', retryAfter: '', humanId: '', humanImage: '' };
}

/** Code 55: the wallet cannot be used right now; the order stays and another wallet may work. */
export const STORE_PAY_UNAVAILABLE = 55;
/** Code 64: too many tries from this network; detail says when to try again. */
export const STORE_RATE_LIMITED = 64;
/** Code 66: answer the picture check first; detail carries the question. */
export const STORE_HUMAN_CHECK = 66;
/** The header a request carries its answer in, written "<question id>:<answer>". */
export const STORE_HUMAN_PROOF_HEADER = 'X-Human-Proof';

/** Seconds until a rate limited request may be tried again; a minute when the answer said nothing. */
export function storeRetrySeconds(retryAfter: string, now = Date.now()): number {
    const until = Date.parse(retryAfter);
    return Number.isNaN(until) ? 60 : Math.max(1, Math.ceil((until - now) / 1000));
}

/** What an item would cost through a store now (`POST /api/store/:storeId/quote`). */
export interface StoreQuote {
    list_minor: number;
    discount_minor: number;
    amount_minor: number;
    sale_ends_at?: string;
}

export const STORE_COUPON_INVALID = 59;
export const STORE_COUPON_CODE_MAX = 32;
