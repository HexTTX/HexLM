// Coupons and limited-time sales of a line (FD 三十六): a coupon is one code many buyers use, a sale
// sells chosen price rows at a rate between two moments. Both take effect on store and in-app orders.
import { parsePercentToBps, wholesaleDiscountWords } from './agent';
import { formatFen } from './pricing';

export type CouponKind = 'Amount' | 'Rate';
export type PromotionState = 'active' | 'upcoming' | 'paused' | 'ended' | 'used_up';
export type CouponStateFilter = 'all' | PromotionState;
export type PromotionTab = 'coupons' | 'sales';

/** A coupon as the console lists it (`GET /market/coupons`). */
export interface Coupon {
    coupon_id: string;
    app_id: string;
    code: string;
    name: string;
    kind: CouponKind;
    off_minor: number | null;
    rate_bps: number | null; // What the buyer pays: 8000 is 80%
    cap_minor: number | null;
    min_spend_minor: number | null;
    total_limit: number | null;
    per_user_limit: number | null;
    used_count: number;
    status: 'Active' | 'Paused';
    start_at: string;
    end_at: string;
    created_at: string;
    updated_at: string;
    price_ids: string[]; // Empty takes every row sold in the store or the app
    state: PromotionState;
}

export interface CouponListResponse {
    items: Coupon[];
    promotion_enabled: boolean;
}

/** A limited-time sale as the console lists it (`GET /market/sales`). */
export interface PriceSale {
    sale_id: string;
    app_id: string;
    name: string;
    rate_bps: number;
    start_at: string;
    end_at: string;
    created_at: string;
    updated_at: string;
    price_ids: string[];
    state: PromotionState;
}

export interface SaleListResponse {
    items: PriceSale[];
    promotion_enabled: boolean;
}

export const COUPON_CODE_PATTERN = /^[A-Za-z0-9]{4,32}$/;
export const PROMOTION_NAME_MAX = 30;
export const COUPON_TOTAL_LIMIT_MAX = 1_000_000;
export const COUPON_USER_LIMIT_MAX = 1000;

export const PROMOTION_TABS: ReadonlyArray<{ value: PromotionTab; label: string }> = [
    { value: 'coupons', label: '优惠券码' },
    { value: 'sales', label: '限时折扣' },
];

export const COUPON_STATE_FILTERS: ReadonlyArray<{ value: CouponStateFilter; label: string }> = [
    { value: 'all', label: '全部状态' },
    { value: 'active', label: '生效中' },
    { value: 'upcoming', label: '未开始' },
    { value: 'paused', label: '已暂停' },
    { value: 'ended', label: '已结束' },
    { value: 'used_up', label: '已用完' },
];

export const COUPON_STATE_LABELS: Record<PromotionState, string> = {
    active: '生效中',
    upcoming: '未开始',
    paused: '已暂停',
    ended: '已结束',
    used_up: '已用完',
};

// A sale under way reads as one going on, not as one in force.
export const SALE_STATE_LABELS: Record<PromotionState, string> = { ...COUPON_STATE_LABELS, active: '进行中' };

/** Badge tones: running is green, waiting or paused is muted, over is outlined, used up warns. */
export const PROMOTION_STATE_CLASSES: Record<PromotionState, string> = {
    active: 'border-transparent bg-success/10 text-success',
    upcoming: 'border-transparent bg-muted text-muted-foreground',
    paused: 'border-transparent bg-muted text-muted-foreground',
    ended: 'border-border/70 bg-transparent font-normal text-muted-foreground',
    used_up: 'border-transparent bg-warning/10 text-warning',
};

// What a coupon takes off: 减 ¥10.00, or 八折 with its cap.
export function couponOffWords(coupon: Pick<Coupon, 'kind' | 'off_minor' | 'rate_bps' | 'cap_minor'>): string {
    if (coupon.kind === 'Amount') return `减 ${formatFen(coupon.off_minor ?? 0)}`;
    const rate = wholesaleDiscountWords(coupon.rate_bps ?? 10000);
    return coupon.cap_minor ? `${rate}，最多减 ${formatFen(coupon.cap_minor)}` : rate;
}

// Which rows a coupon or sale takes.
export function priceScopeWords(priceIDs: string[]): string {
    return priceIDs.length === 0 ? '全部价目' : `${priceIDs.length} 行价目`;
}

const pad = (value: number) => String(value).padStart(2, '0');

// A moment the way rows show it: 10-01 08:00, with the year when it is not this year's.
export function momentWords(value: string, thisYear = new Date().getFullYear()): string {
    const date = new Date(value);
    const day = `${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
    return date.getFullYear() === thisYear ? day : `${date.getFullYear()}-${day}`;
}

export function periodWords(start: string, end: string, thisYear?: number): string {
    return `${momentWords(start, thisYear)} 至 ${momentWords(end, thisYear)}`;
}

// How much of a coupon has gone: 已用 12 / 100, or the count alone without a limit.
export function couponUseWords(coupon: Pick<Coupon, 'used_count' | 'total_limit'>): string {
    return coupon.total_limit ? `已用 ${coupon.used_count} / ${coupon.total_limit}` : `已用 ${coupon.used_count}`;
}

// The small line under a coupon; phones keep what it takes off and its term.
export function couponMeta(coupon: Coupon, short = false, thisYear?: number): string {
    const parts = [couponOffWords(coupon)];
    if (!short) {
        if (coupon.min_spend_minor) parts.push(`满 ${formatFen(coupon.min_spend_minor)}`);
        parts.push(priceScopeWords(coupon.price_ids));
    }
    parts.push(periodWords(coupon.start_at, coupon.end_at, thisYear));
    return parts.join(' · ');
}

export function saleMeta(sale: PriceSale, short = false, thisYear?: number): string {
    const parts = [wholesaleDiscountWords(sale.rate_bps)];
    if (!short) parts.push(priceScopeWords(sale.price_ids));
    parts.push(periodWords(sale.start_at, sale.end_at, thisYear));
    return parts.join(' · ');
}

// A rate typed as the part of the price paid: 80 is 八折, 1 to 99 with up to two decimals.
export function parsePayRate(text: string): number | null {
    const bps = parsePercentToBps(text);
    return bps !== null && bps >= 100 && bps <= 9900 ? bps : null;
}

// The rate field's text for a stored rate: 8000 reads 80, 8550 reads 85.5.
export function payRateText(bps: number): string {
    return String(Number((bps / 100).toFixed(2)));
}

// A datetime-local field's value for a moment, in the browser's time.
export function toLocalInput(value: string | Date): string {
    const date = new Date(value);
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

// A datetime-local field's value as an instant, or null when it does not read.
export function fromLocalInput(text: string): string | null {
    if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(text)) return null;
    const date = new Date(text);
    return Number.isNaN(date.getTime()) ? null : date.toISOString();
}
