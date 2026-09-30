/** Per-line device and session settings (`GET/PATCH /lines/:sid`). */
export interface LineDeviceSessionSettings {
    device_quota: number;
    // null = no hard cap on concurrently online devices
    session_quota: number | null;
    // Unit: second; null = platform default
    reissue_ttl_seconds: number | null;
    // Unit: request per minute; null = platform default
    rate_limit_rate: number | null;
    // Unit: second; only non-zero when the line allows hardware-key login
    grace_window_seconds: number;
    pin_policy: LinePinPolicy;
    // Free device switches per reset period (single-device mode)
    free_rebind_quota: number;
    // Reset period length, counted in rebind_reset_unit
    rebind_reset_count: number;
    rebind_reset_unit: LineRebindResetUnit;
    // What happens once the free switches are used up
    rebind_overflow: LineRebindOverflow;
    // Deducted per switch on point-billed lines
    rebind_cost_points: number;
    // Unit: second; deducted per switch on time-billed lines
    rebind_cost_seconds: number;
    // What a new device login does once the multi-device cap is full
    device_overflow: LineDeviceOverflow;
    // Minimum gap between device swaps once the multi-device cap is full; 0 = no limit
    device_switch_count: number;
    device_switch_unit: LineDeviceSwitchUnit;
    // free: free switches only, then reject; paid: every switch is paid; mixed: free first, then paid
    rebind_strategy: LineRebindStrategy;
}

export type LinePinPolicy = 'strict' | 'permit';
export type LineRebindResetUnit = 'month' | 'quarter' | 'year';
export type LineRebindOverflow = 'deduct' | 'purchase';
export type LineDeviceOverflow = 'reject' | 'evict';
export type LineDeviceSwitchUnit = 'day' | 'week' | 'month';
export type LineRebindStrategy = 'free' | 'paid' | 'mixed';

export interface LineDeviceSessionLine extends LineDeviceSessionSettings {
    software_id: string;
    name: string;
    login_mode: string;
}

/** Platform bounds returned alongside the line so the form can show defaults and limits. */
export interface LineDeviceSessionLimits {
    rate_limit_rate_default: number;
    rate_limit_rate_max: number;
    grace_window_max_seconds: number;
    reissue_ttl_min_seconds: number;
    reissue_ttl_max_seconds: number;
}

export interface LineDeviceSessionResponse {
    line: LineDeviceSessionLine;
    limits: LineDeviceSessionLimits;
    // false until the terminal protocol reads every setting here; the grace window is still stored only
    enforced: boolean;
}

export const LINE_DEVICE_SESSION_KEYS = [
    'device_quota',
    'session_quota',
    'reissue_ttl_seconds',
    'rate_limit_rate',
    'grace_window_seconds',
    'pin_policy',
    'free_rebind_quota',
    'rebind_reset_count',
    'rebind_reset_unit',
    'rebind_overflow',
    'rebind_cost_points',
    'rebind_cost_seconds',
    'device_overflow',
    'device_switch_count',
    'device_switch_unit',
    'rebind_strategy',
] as const satisfies readonly (keyof LineDeviceSessionSettings)[];

export type LineDeviceSessionKey = typeof LINE_DEVICE_SESSION_KEYS[number];
