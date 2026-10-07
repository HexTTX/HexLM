import type { CardBatchGrant } from '@/types/cardBatch';
import type { OAuthIssuer } from '@/types/oauthApp';
import { SESSION_STATUS_CLASSES, SESSION_STATUS_LABELS, type SessionStatus } from '@/types/session';

/** How an identity signs in; fixed when the identity is created. */
export type EndUserMode = 'account' | 'onecard' | 'hardkey' | 'oauthid';

export const END_USER_MODES: readonly EndUserMode[] = ['account', 'onecard', 'hardkey', 'oauthid'];

export const END_USER_MODE_LABELS: Record<EndUserMode, string> = {
    account: '账号',
    onecard: '卡密',
    hardkey: '硬件狗',
    oauthid: '第三方',
};

/** Where an identity's rights stand; paused means a freeze card is running. */
export type EndUserState = 'active' | 'expired' | 'paused';

/** The status filter adds held, which cuts across the three states. */
export type EndUserStatusFilter = 'all' | EndUserState | 'held';

export const END_USER_STATUS_FILTERS: ReadonlyArray<{ value: EndUserStatusFilter; label: string }> = [
    { value: 'all', label: '全部用户' },
    { value: 'active', label: '权益有效' },
    { value: 'expired', label: '权益过期' },
    { value: 'paused', label: '暂停计时' },
    { value: 'held', label: '人工冻结' },
];

export const END_USER_STATE_LABELS: Record<EndUserState, string> = {
    active: '有效',
    expired: '过期',
    paused: '暂停计时',
};

/** Fields the list searches by; contacts and card numbers only match exactly. */
export type EndUserSearchField = 'user_name' | 'email' | 'phone' | 'card' | 'dog' | 'id';

export const END_USER_SEARCH_FIELDS: ReadonlyArray<{ value: EndUserSearchField; label: string; placeholder: string }> = [
    { value: 'user_name', label: '用户名', placeholder: '输入用户名的一部分' },
    { value: 'email', label: '邮箱', placeholder: '输入完整邮箱' },
    { value: 'phone', label: '手机', placeholder: '输入完整手机号' },
    { value: 'card', label: '卡号', placeholder: '输入完整卡号' },
    { value: 'dog', label: '狗号', placeholder: '输入完整狗号' },
    { value: 'id', label: '身份 ID', placeholder: '输入完整身份 ID' },
];

export const TIME_TIER_LABELS: Record<string, string> = {
    'Time-Cstm': '自定时长',
    Days: '天卡',
    Week: '周卡',
    Mont: '月卡',
    Seas: '季卡',
    Year: '年卡',
    Life: '永久',
};

export interface EndUserEntitlement {
    expires_at: string | null;
    active_tier: string;
    permanent: boolean;
    coin_balance: number;
    freeze_until: string | null;
    trial_grant: boolean;
    active_edition_id: string | null;
}

/** One identity row; contacts arrive masked and card numbers never arrive. */
export interface EndUserListItem {
    id: string;
    app_id: string;
    mode: EndUserMode;
    user_name: string | null;
    email_masked: string;
    phone_masked: string;
    // The serial printed on a hardware key; the console names and finds dogs by it.
    dog_serial: string | null;
    level: number;
    created_at: string;
    last_seen_at: string | null;
    state: EndUserState;
    held: boolean;
    entitlement: EndUserEntitlement;
    // Third-party keys in the order the platforms are shown; the platform's ID of the person stays on the server.
    oauth_bindings: EndUserOAuthBinding[];
    // Whether the identity's line takes account sign-ins, which setting an account needs.
    account_login_open: boolean;
}

/** Why a pure third-party identity cannot be given an account on its line. */
export const ACCOUNT_LOGIN_CLOSED = '这条线没开账密登录';

/** One third-party key of an identity. */
export interface EndUserOAuthBinding {
    issuer: OAuthIssuer;
    bound_at: string;
}

export interface EndUserHold {
    record_id: string;
    occurred_at: string;
}

/** The renewal window an identity is in: its in-app orders are recorded for the agent until then. */
export interface EndUserRenewWindow {
    agent_id: string;
    agent_name: string;
    agent_active: boolean;
    since: string;
    until: string;
}

export interface EndUserProfile extends EndUserListItem {
    // The dog's public key as hex and the algorithm it signs with; only hardware keys have them.
    dog_id: string | null;
    dog_key_ver: DogKeyVersion | null;
    organization_id: string | null;
    has_password: boolean;
    contact_verified_at: string | null;
    level_points: number;
    promo_opt_out: boolean;
    hold: EndUserHold | null;
    active_edition_name: string | null;
    // Owners only; left out when the identity is in no window.
    renew_window?: EndUserRenewWindow;
    // Owners only: whose invite code the identity signed up with, and whom it invited.
    invites?: EndUserInvites;
}

export interface EndUserInvites {
    invited_by: EndUserListItem | null;
    invited: number;
    // Invite rewards that went out as trial cards.
    rewarded: number;
}

export interface EndUserLevelTrial {
    // Empty once the edition was deleted.
    edition_name: string;
    ends_at: string;
}

// One settled business day of the identity's points.
export interface EndUserLevelDay {
    day: string;
    earned: number;
    deducted: number;
    balance: number;
    level: number;
}

// The identity's user level as the daily settlement left it. enabled is false on a line without
// user levels and for an enterprise identity; the gap is left out at the top level.
export interface EndUserLevel {
    enabled: boolean;
    level: number;
    points: number;
    next_gap?: number;
    held_until?: string;
    trials: EndUserLevelTrial[];
    ledger: EndUserLevelDay[];
}

export interface EndUserRedemption {
    id: string;
    purchase_id: string;
    grant: CardBatchGrant | null;
    kind: 'paid' | 'trial';
    redeemed_at: string | null;
    order_no: string;
    item_type: string;
    item_code: string;
    source: string;  // shop, wholesale, trial_issue or direct
}

export interface EndUserEnforcement {
    record_id: string;
    action: string;
    triggered_by_tag: string;
    occurred_at: string;
    expires_at: string | null;
    status: string;
    released_at: string | null;
}

/** The identity's trust score now, with what each recent signal still takes off. */
export interface EndUserTrustScore {
    score: number;
    // quota_abuse or bot_traffic; empty while nothing is off
    tag: string;
    signals: Array<{ signal_id: string; type: string; occurred_at: string; deducted: number }>;
}

/** A bound device runs a session that is online or lost, or is offline: bound with no session. */
export type EndUserDeviceStatus = SessionStatus | 'offline';

export const END_USER_DEVICE_STATUS_LABELS: Record<EndUserDeviceStatus, string> = {
    ...SESSION_STATUS_LABELS,
    offline: '离线',
};

export const END_USER_DEVICE_STATUS_CLASSES: Record<EndUserDeviceStatus, string> = {
    ...SESSION_STATUS_CLASSES,
    offline: 'bg-muted text-muted-foreground',
};

/** One device the identity has bound: a live device chain, with the session on it when there is one. */
export interface EndUserDevice {
    chain_id: string;
    device_id: string;
    device_info: string;
    bound_at: string;
    expires_at: string;
    status: EndUserDeviceStatus;
    ip: string;
    location: string;
    carrier: string;
    last_heartbeat_at: string | null;
    session_expires_at: string | null;
}

/** Where the identity stands with its device slots and free switches. */
export interface EndUserDeviceSummary {
    bound: number;
    /** Null for enterprise identities, which the device quota does not bind. */
    quota: number | null;
    /** Null when the line only sells switches. */
    free_used: number | null;
    free_quota: number | null;
    /** Set while the switch interval holds the next free switch back. */
    next_free_at: string | null;
}

/** The bound devices, earliest bound first: the first is the one a switch replaces. */
export interface EndUserDevices {
    items: EndUserDevice[];
    summary: EndUserDeviceSummary;
}

export const ENFORCEMENT_ACTION_LABELS: Record<string, string> = {
    hold: '人工冻结',
    notify: '提醒',
    throttle: '限速',
    restrict_device: '限制换机',
    drop: '断开',
    revoke: '吊销',
};

export const ENFORCEMENT_TAG_LABELS: Record<string, string> = {
    manual_hold: '会长操作',
    refund_reclaim: '退款回收',
    card_revoke: '吊销卡密',
    protocol_anomaly: '协议异常',
    quota_abuse: '配额滥用',
    bot_traffic: '机器流量',
};

/**
 * Whether the owner may lift the record from the enforcement list: a running risk enforcement or
 * the restriction a revoked or refunded rebind card left. A manual hold is lifted by thawing instead.
 */
export function enforcementReleasable(record: Pick<EndUserEnforcement, 'action' | 'triggered_by_tag' | 'status'>): boolean {
    return record.status === 'active' && record.action !== 'hold'
        && ['protocol_anomaly', 'card_revoke', 'refund_reclaim', 'quota_abuse', 'bot_traffic'].includes(record.triggered_by_tag);
}

export const ENFORCEMENT_STATUS_LABELS: Record<string, string> = {
    active: '生效中',
    degraded: '已降级',
    released: '已解除',
    expired: '已到期',
};

/** The algorithms a hardware key signs with, as the server names them. */
export type DogKeyVersion = 'ed25519' | 'p256' | 'sm2';

export const DOG_KEY_VERSIONS: ReadonlyArray<{ value: DogKeyVersion; label: string }> = [
    { value: 'ed25519', label: 'Ed25519' },
    { value: 'p256', label: 'P-256' },
    { value: 'sm2', label: 'SM2' },
];

/** The name the console shows for an identity: the user name, else a masked contact, else the kind. */
export function endUserDisplayName(user: Pick<EndUserListItem, 'mode' | 'user_name' | 'email_masked' | 'phone_masked' | 'dog_serial'>): string {
    if (user.user_name) return user.user_name;
    if (user.email_masked) return user.email_masked;
    if (user.phone_masked) return user.phone_masked;
    if (user.mode === 'hardkey') return user.dog_serial || '硬件狗用户';
    if (user.mode === 'onecard') return '卡密用户';
    if (user.mode === 'oauthid') return '第三方用户';
    return '账号用户';
}
