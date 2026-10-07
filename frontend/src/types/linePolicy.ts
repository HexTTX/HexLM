/** Sign-up settings of one line (`GET/PUT /lines/:sid/signup`), including the line's sign-up switch. */
export interface LineSignupPolicy {
    // full opens sign-up; bind_only only lets existing identities add a key. off exists in storage only.
    oauth_signup: LineOAuthSignup;
    signup_mode: LineSignupMode;
    // Comma-separated, in the fixed order wechat, qq, douyin
    scan_issuers: string;
    // Comma-separated, in the fixed order email, phone
    account_kinds: string;
    // 0 = off; otherwise 90, 365 or 730
    idle_purge_days: number;
    agreement_url: string;
    gift_enabled: boolean;
    // Granted once to a new identity: minutes on time-billed lines, coins on coin-billed lines
    gift_minutes: number;
    gift_coin: number;
    // Business dates (YYYY-MM-DD); empty leaves that side open
    gift_start: string;
    gift_end: string;
    // Invite reward: once an invited user first pays, the inviter gets one trial card of this many
    // minutes or coins, at most invite_monthly_cap a month (1-100).
    invite_enabled: boolean;
    invite_minutes: number;
    invite_coin: number;
    invite_monthly_cap: number;
}

export type LineSignupMode = 'scan' | 'account' | 'mixed';

export type LineOAuthSignup = 'off' | 'bind_only' | 'full';

export const LINE_SIGNUP_KEYS = [
    'oauth_signup',
    'signup_mode',
    'scan_issuers',
    'account_kinds',
    'idle_purge_days',
    'agreement_url',
    'gift_enabled',
    'gift_minutes',
    'gift_coin',
    'gift_start',
    'gift_end',
    'invite_enabled',
    'invite_minutes',
    'invite_coin',
    'invite_monthly_cap',
] as const satisfies readonly (keyof LineSignupPolicy)[];

export const DEFAULT_LINE_SIGNUP: LineSignupPolicy = {
    oauth_signup: 'bind_only',
    signup_mode: 'scan',
    scan_issuers: 'wechat,qq',
    account_kinds: 'email,phone',
    idle_purge_days: 0,
    agreement_url: '',
    gift_enabled: false,
    gift_minutes: 0,
    gift_coin: 0,
    gift_start: '',
    gift_end: '',
    invite_enabled: false,
    invite_minutes: 0,
    invite_coin: 0,
    invite_monthly_cap: 5,
};

/** Storefront settings of one line (`GET/PUT /lines/:sid/store`); the refund switch stays on the app. */
export interface LineStorePolicy {
    refund_window_hours: number;
}

export const LINE_STORE_KEYS = ['refund_window_hours'] as const satisfies readonly (keyof LineStorePolicy)[];

export const DEFAULT_LINE_STORE: LineStorePolicy = {
    refund_window_hours: 24,
};

/** One product line above the main line; list order is the rank, lowest first. Level perks use 0 for off. */
export interface LineEdition {
    // Empty for an edition the server has not saved yet
    edition_id: string;
    code: string;
    name: string;
    kind: 'sale' | 'beta';
    device_bonus: number;
    session_bonus: number;
    rebind_bonus: number;
    feat_codes: string[];
    discount_level: number;
    discount_rate: number;
    upgrade_level: number;
    upgrade_rate: number;
    trial_level: number;
    trial_days: number;
    beta_min_level: number;
}

/** Product lines of one line (`GET/PUT /lines/:sid/editions`); the main line's discount lives in the level settings. */
export interface LineEditionSet {
    base_feat_codes: string[];
    editions: LineEdition[];
}

export const LINE_EDITION_KEYS = ['base_feat_codes', 'editions'] as const satisfies readonly (keyof LineEditionSet)[];

export const DEFAULT_LINE_EDITIONS: LineEditionSet = {
    base_feat_codes: [],
    editions: [],
};

/** User level settings of one line (`GET/PUT /lines/:sid/level`), including the main line's level discount. */
export interface LineLevelPolicy {
    level_count: number;
    strategy: LineLevelStrategy;
    // Feature monitoring; without it normal and advanced use rewards are not counted
    telemetry_scoring: boolean;
    normal_points: number;
    normal_monthly_cap: number;
    advanced_points: number;
    advanced_monthly_cap: number;
    // One point per this many yuan paid; 0 = off
    yuan_per_point: number;
    renewal_points: number;
    // Every seniority_months of subscription earns seniority_points; 0 months = off
    seniority_months: number;
    seniority_points: number;
    points_cap: number;
    daily_active_points: number;
    weekly_active_points: number;
    active_monthly_cap: number;
    lapse_reset_days: number;
    hold_days: number;
    idle_decay_days: number;
    idle_decay_percent: number;
    // Lowest level that gets the main line discount; 0 = off
    main_discount_level: number;
    // Share of the price paid, in percent
    main_discount_rate: number;
}

export type LineLevelStrategy = 'step' | 'gentle' | 'accelerate';

export const LINE_LEVEL_KEYS = [
    'level_count',
    'strategy',
    'telemetry_scoring',
    'normal_points',
    'normal_monthly_cap',
    'advanced_points',
    'advanced_monthly_cap',
    'yuan_per_point',
    'renewal_points',
    'seniority_months',
    'seniority_points',
    'points_cap',
    'daily_active_points',
    'weekly_active_points',
    'active_monthly_cap',
    'lapse_reset_days',
    'hold_days',
    'idle_decay_days',
    'idle_decay_percent',
    'main_discount_level',
    'main_discount_rate',
] as const satisfies readonly (keyof LineLevelPolicy)[];

// The gentle preset plus the lifecycle defaults; matches the server's defaults.
export const DEFAULT_LINE_LEVEL: LineLevelPolicy = {
    level_count: 5,
    strategy: 'gentle',
    telemetry_scoring: true,
    normal_points: 2,
    normal_monthly_cap: 100,
    advanced_points: 5,
    advanced_monthly_cap: 100,
    yuan_per_point: 1,
    renewal_points: 80,
    seniority_months: 3,
    seniority_points: 100,
    points_cap: 3000,
    daily_active_points: 2,
    weekly_active_points: 10,
    active_monthly_cap: 100,
    lapse_reset_days: 7,
    hold_days: 30,
    idle_decay_days: 30,
    idle_decay_percent: 10,
    main_discount_level: 3,
    main_discount_rate: 95,
};
