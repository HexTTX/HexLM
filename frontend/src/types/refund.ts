import type { CardRedeemer } from '@/types/cardBatch';

export type RefundStatus = 'Pending' | 'Refunding' | 'Failed' | 'Refunded' | 'Rejected';
export type RefundOrigin = 'Buyer' | 'Owner' | 'PayCase';
export type RefundStatusGroup = 'pending' | 'refunding' | 'failed' | 'ended';

/** One refund ask with the order it refunds (`GET /market/refunds`). */
export interface RefundAsk {
    ask_id: string;
    display_code: string;
    origin: RefundOrigin;
    status: RefundStatus;
    reason: string;
    verdict: string;
    submitted_at: string;
    created_by_name: string;
    reviewed_by_name: string;
    reviewed_at: string | null;
    out_refund_no: string;
    // What the channel said when it turned the refund down; shown only once the ask failed.
    fail_reason: string;
    resolved_at: string | null;
    reclaimed_at: string | null;
    pay_case_id: string;
    purchase_id: string;
    order_code: string;
    app_id: string;
    app_name: string;
    channel: string; // Store, InApp or Direct
    item_type: string;
    item_words: string;
    amount_minor: number; // Unit: fen
    currency: string;
    pay_channel: string;
    wallet: string;
    paid_at: string | null;
    purchase_status: string;
    buyer: CardRedeemer | null; // the in-app or console buyer; store orders are anonymous
    card_total: number;
    card_redeemed: number;
}

export interface RefundCounts {
    pending: number;
    failed: number;
}

export interface RefundListResponse {
    items: RefundAsk[];
    total: number;
    counts: RefundCounts;
}

/** An order found by its number in the start dialog (`GET /market/refunds/orders`). */
export interface RefundCandidate {
    purchase_id: string;
    order_code: string;
    app_name: string;
    channel: string;
    item_words: string;
    amount_minor: number;
    paid_at: string | null;
    can_refund: boolean;
    block: string;
    open_ask_id: string;
}

export const REFUND_PAGE_SIZE = 15;
export const REFUND_TEXT_MAX = 200;

export const REFUND_STATUS_GROUPS: ReadonlyArray<{ value: RefundStatusGroup; label: string }> = [
    { value: 'pending', label: '待审' },
    { value: 'refunding', label: '退款中' },
    { value: 'failed', label: '退款失败' },
    { value: 'ended', label: '已结束' },
];

export const REFUND_STATUS_LABELS: Record<RefundStatus, string> = {
    Pending: '待审',
    Refunding: '退款中',
    Failed: '退款失败',
    Refunded: '已退',
    Rejected: '已驳回',
};

export const REFUND_ORIGIN_LABELS: Record<RefundOrigin, string> = {
    Buyer: '买家申请',
    Owner: '后台发起',
    PayCase: '差异转入',
};

export const REFUND_CHANNEL_LABELS: Record<string, string> = {
    Store: '网店',
    InApp: '端内',
    Direct: '后台开单',
};

// A console order was paid offline: its refund is booked once the money went back the same way.
export function refundedOffline(order: Pick<RefundCandidate, 'channel'>): boolean {
    return order.channel === 'Direct';
}

// Why an order found in the start dialog cannot be refunded from there.
export const REFUND_BLOCK_LABELS: Record<string, string> = {
    not_paid_online: '没走在线支付（批发或发卡）',
    not_fulfilled: '还没履约',
    refunded: '已经退款',
    under_way: '已有退款申请在处理',
};

/** Badge tones by state: waiting on the owner warns, failure is destructive, success is green. */
export const REFUND_STATUS_CLASSES: Record<RefundStatus, string> = {
    Pending: 'border-transparent bg-warning/10 text-warning',
    Refunding: 'border-transparent bg-muted text-muted-foreground',
    Failed: 'border-transparent bg-destructive/10 text-destructive',
    Refunded: 'border-transparent bg-success/10 text-success',
    Rejected: 'border-border/70 bg-transparent font-normal text-muted-foreground',
};

/**
 * What a successful refund takes back, in the owner's words. Cards that were not
 * redeemed are simply voided; an order whose grant never went out has nothing to take back.
 */
export function refundReclaimWords(ask: Pick<RefundAsk, 'item_type' | 'channel' | 'purchase_status' | 'card_total'>, short = false): string {
    if (ask.purchase_status === 'Paid' || ask.purchase_status === 'Closed') return short ? '没发出过权益，不用收回。' : '这一单没发出过权益，退成后不用收回。';
    if (ask.item_type === 'BizAd') return short ? '广告单只记账，不用收回。' : '广告单只记了一笔账，没发过东西，不用收回。';
    if (ask.item_type === 'SeatPack') return short ? '加购减席位，续期退一个周期。' : '加购单减回加的席位；续期单把到期日退回一个周期，席位不动。';
    if (ask.item_type === 'ReBind') return short ? '换机码作废，用过的停免费换机。' : '换机码全部作废，用过的人停掉免费换机。';
    const taken: Record<string, [string, string]> = {
        TIME: ['扣回这一单给的时长，最多扣到现在', '扣回时长'],
        COIN: ['扣回这一单给的点数，最多扣到零', '扣回点数'],
        Freeze: ['扣回这一单的冻结时长，进行中的冻结当场结束', '扣回冻结'],
        FeatCode: ['买断的功能锁回', '锁回功能'],
    };
    const [full, brief] = taken[ask.item_type] ?? ['收回这一单给的权益', '收回权益'];
    if (ask.card_total > 0) return short ? `未兑的卡作废，已兑的${brief}。` : `没兑的卡当场作废；兑过的从兑换的人身上${full}。`;
    return short ? `从买家身上${brief}。` : `从买家身上${full}。`;
}
