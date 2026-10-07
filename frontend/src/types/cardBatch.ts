import { TIME_TIER_LABELS, type EndUserListItem } from '@/types/endUser';

/** Where a batch of cards came from; a batch is the order the cards hang off. */
export type CardBatchSource = 'shop' | 'in_app' | 'wholesale' | 'trial_issue' | 'direct' | 'invite';

export type CardBatchSourceFilter = 'all' | CardBatchSource;

export const CARD_BATCH_SOURCE_FILTERS: ReadonlyArray<{ value: CardBatchSourceFilter; label: string }> = [
    { value: 'all', label: '全部批次' },
    { value: 'shop', label: '商城订单' },
    // Rebind codes bought in the client; other in-app items grant without cards.
    { value: 'in_app', label: '端内购买' },
    // Rebind codes of console orders, minted once the offline payment is booked.
    { value: 'direct', label: '后台开单' },
    { value: 'wholesale', label: '游商批发' },
    { value: 'trial_issue', label: '发放试用' },
    // One trial card for an inviter whose invitee first paid.
    { value: 'invite', label: '邀请奖励' },
];

export const CARD_BATCH_SOURCE_LABELS: Record<CardBatchSource, string> = {
    shop: '商城',
    in_app: '端内',
    wholesale: '批发',
    trial_issue: '试用',
    direct: '开单',
    invite: '邀请',
};

/** Where one card stands; revoked wins over redeemed, the same order the server uses. */
export type CardState = 'unused' | 'redeemed' | 'expired' | 'revoked';

export const CARD_STATES: readonly CardState[] = ['unused', 'redeemed', 'expired', 'revoked'];

export const CARD_STATE_LABELS: Record<CardState, string> = {
    unused: '未兑',
    redeemed: '已兑',
    expired: '过期',
    revoked: '吊销',
};

export type CardStateFilter = 'all' | CardState;

export const CARD_STATE_FILTERS: ReadonlyArray<{ value: CardStateFilter; label: string }> = [
    { value: 'all', label: '全部卡片' },
    { value: 'unused', label: '尚未兑换' },
    { value: 'redeemed', label: '已经兑换' },
    { value: 'expired', label: '逾期作废' },
    { value: 'revoked', label: '已被吊销' },
];

export interface CardBatchGrant {
    kind: 'time' | 'coin' | 'freeze' | 'feat';
    tier: string;
    minutes: number;  // Set for time and freeze
    permanent: boolean;
    coins: number;
    feat?: string;  // The feature a feat grant unlocks for good
}

export interface CardBatchCounts {
    total: number;
    unused: number;
    redeemed: number;
    expired: number;
    revoked: number;
}

/** One batch row; card numbers never arrive. */
export interface CardBatch {
    id: string;
    app_id: string;
    order_no: string;  // 8-character display code of the order
    source: CardBatchSource;
    kind: 'paid' | 'trial' | '';
    item_type: string;  // TIME, COIN, ReBind, Freeze, FeatCode, SeatPack, BizAd or PhysGoods
    item_code: string;  // e.g. Mont, Time-Cstm:90, King:1000
    grant: CardBatchGrant | null;
    counts: CardBatchCounts;
    expires_at: string | null;
    handler_kind: 'agent' | 'operator' | '';
    handler_name: string;
    remark: string;
    created_at: string;
    edition_name?: string;  // the edition the cards are for; absent for the main line
}

export type CardRedeemer = Pick<EndUserListItem, 'id' | 'mode' | 'user_name' | 'email_masked' | 'phone_masked' | 'dog_serial'>;

export interface CardBatchCard {
    id: string;
    index: number;
    state: CardState;
    expires_at: string;
    redeemed_at: string | null;
    revoked_at: string | null;
    redeemed_by: CardRedeemer | null;
}

export interface CardLookup {
    card: CardBatchCard;
    batch: CardBatch;
}

export interface TrialCardAllowance {
    // live is every free grant still out on the line: cards live trial cards plus gifts sign-up
    // gifts still being used; the cap bounds the sum.
    live: number;
    cards: number;
    gifts: number;
    cap: number;
    remaining: number;
    grant_kind: 'time' | 'coin';
    redeem_ttl_days: number;
}

export interface CardRevokeResult {
    revoked: number;
    reclaimed: number;
    /** Identities whose free device switches stopped because a rebind card they used was revoked. */
    restricted?: number;
}

/** Fixed time tiers a trial card may grant; permanent time is never free. */
export const TRIAL_TIME_TIERS: readonly string[] = ['Days', 'Week', 'Mont', 'Seas', 'Year'];

export const TRIAL_CUSTOM_TIME_TIER = 'Time-Cstm';

/** What each card of a batch gives, in words, its edition first; falls back to the raw item code. */
export function cardBatchGrantText(batch: Pick<CardBatch, 'grant' | 'item_code' | 'edition_name'>): string {
    const words = cardBatchGrantWords(batch);
    return batch.edition_name ? `${batch.edition_name} · ${words}` : words;
}

function cardBatchGrantWords(batch: Pick<CardBatch, 'grant' | 'item_code'>): string {
    const grant = batch.grant;
    // A rebind order mints one card per switch, whatever count the order bought.
    if (!grant && batch.item_code.startsWith('ReBind:')) return '换机 1 次';
    if (!grant) return batch.item_code || '未知内容';
    if (grant.kind === 'coin') return `${grant.coins} 币`;
    if (grant.kind === 'freeze') return `冻结 ${formatMinutes(grant.minutes)}`;
    if (grant.kind === 'feat') return grant.feat ? `功能买断 ${grant.feat}` : batch.item_code || '未知内容';
    if (grant.permanent) return TIME_TIER_LABELS.Life || '永久';
    if (grant.tier === TRIAL_CUSTOM_TIME_TIER) return formatMinutes(grant.minutes);
    return TIME_TIER_LABELS[grant.tier] || formatMinutes(grant.minutes);
}

/** A length in minutes in the largest whole unit: days, then hours, else minutes. */
export function formatMinutes(minutes: number): string {
    if (minutes > 0 && minutes % 1440 === 0) return `${minutes / 1440} 天`;
    if (minutes > 0 && minutes % 60 === 0) return `${minutes / 60} 小时`;
    return `${minutes} 分钟`;
}

/** The revocation summary a toast shows. */
export function cardRevokeSummary(result: CardRevokeResult): string {
    const reclaimed = result.reclaimed > 0 ? `，其中 ${result.reclaimed} 张已兑换、权益已扣回` : '';
    const restricted = result.restricted ? `，${result.restricted} 人已限制免费换机` : '';
    return `已吊销 ${result.revoked} 张${reclaimed}${restricted}`;
}
