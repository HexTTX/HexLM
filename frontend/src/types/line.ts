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
}

export type LinePinPolicy = 'strict' | 'permit';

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
    // false while the client protocol still enforces the legacy per-app rules
    enforced: boolean;
}

export const LINE_DEVICE_SESSION_KEYS = [
    'device_quota',
    'session_quota',
    'reissue_ttl_seconds',
    'rate_limit_rate',
    'grace_window_seconds',
    'pin_policy',
] as const satisfies readonly (keyof LineDeviceSessionSettings)[];

export type LineDeviceSessionKey = typeof LINE_DEVICE_SESSION_KEYS[number];
