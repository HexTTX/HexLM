// One event type of the telemetry summary.
export interface TelemetryTypeCount {
    event_type: string;
    events: number;
    users: number;
}

// One reported event as the query page shows it.
export interface TelemetryEvent {
    event_id: string;
    event_type: string;
    feat_code: string;
    extra: Record<string, string>;
    occurred_at: string;
    ingested_at: string;
    end_user_id: string;
    // The user name, else the dog serial, else the start of the identity ID.
    user_label: string;
    // An enterprise shared credential has no user profile to open.
    shared: boolean;
}

export type TelemetryRange = 1 | 7 | 30 | 0;

export const TELEMETRY_RANGES: ReadonlyArray<{ value: string; label: string }> = [
    { value: '1', label: '今天' },
    { value: '7', label: '近 7 天' },
    { value: '30', label: '近 30 天' },
    { value: '0', label: '全部' },
];

// telemetryExtraText puts the event's own fields on one line as key=value pairs, in key order.
export function telemetryExtraText(extra: Record<string, string>): string {
    return Object.keys(extra).sort((a, b) => a.localeCompare(b)).map(key => `${key}=${extra[key]}`).join(' ');
}

// formatEventTime shows when an event happened to the second, without the year.
export function formatEventTime(value: string): string {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return '-';
    const pad = (part: number) => String(part).padStart(2, '0');
    return `${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}
