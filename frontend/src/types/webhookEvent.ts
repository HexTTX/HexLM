// Outbound events (FD 37): each line may point one endpoint of its owner's own systems at HexLM
// and receive the events it subscribes to, signed, at least once.

export type WebhookEventType =
    | 'SessionOpened'
    | 'TimeExpiringSoon'
    | 'TimeExpired'
    | 'DeviceRebound'
    | 'EnforcementApplied'
    | 'PurchaseFulfilled'
    | 'AppealResolved';

export type WebhookDeliveryStatus = 'Pending' | 'Done' | 'Dead';

export interface WebhookConfigView {
    endpoint_url: string;
    events: WebhookEventType[];
    enabled: boolean;
    paused_until?: string;
    updated_at: string;
}

export interface WebhookLastDelivery {
    event_type: WebhookEventType;
    at: string;
    status: WebhookDeliveryStatus;
    result: string;
}

/** One line on the 网络钩子 tab (`GET /system/webhooks`). */
export interface WebhookLine {
    app_id: string;
    name: string;
    config: WebhookConfigView | null;
    last_delivery: WebhookLastDelivery | null;
}

export interface WebhookLinesResponse {
    lines: WebhookLine[];
    event_types: WebhookEventType[];
}

export interface WebhookSaveResponse {
    config: WebhookConfigView;
    // Only when the endpoint was just made: shown once, never again.
    signing_secret?: string;
}

export interface WebhookTestResult {
    event_id: string;
    status_code?: number;
    elapsed_ms: number;
    error?: string;
}

/** One event on its way, or delivered, to a line's endpoint. */
export interface WebhookDelivery {
    event_id: string;
    app_id: string;
    event_type: WebhookEventType;
    status: WebhookDeliveryStatus;
    attempts: number;
    next_retry_at?: string;
    last_attempt_at?: string;
    last_result: string;
    created_at: string;
    payload?: string;
}

export interface WebhookDeliveriesResponse {
    items: WebhookDelivery[];
    next_cursor: string;
}

export interface WebhookEventOption {
    value: WebhookEventType;
    label: string;
    // One line under the label on the subscription tile.
    hint: string;
}

// The closed event list, in the order the console shows it.
export const WEBHOOK_EVENTS: readonly WebhookEventOption[] = [
    { value: 'SessionOpened', label: '会话建立', hint: '每次登录一条，量最大' },
    { value: 'TimeExpiringSoon', label: '时长将尽', hint: '跟端内到期提醒同一时候' },
    { value: 'TimeExpired', label: '时长耗尽', hint: '时长到期之后' },
    { value: 'DeviceRebound', label: '设备换绑', hint: '换机腾出旧设备的位置' },
    { value: 'EnforcementApplied', label: '处置生效', hint: '冻结、限速、限制换机等' },
    { value: 'PurchaseFulfilled', label: '订单履约', hint: '权益已发放，不带金额' },
    { value: 'AppealResolved', label: '申诉已裁决', hint: '随申诉上线' },
];

export const WEBHOOK_EVENT_LABELS: Record<WebhookEventType, string> = Object.fromEntries(
    WEBHOOK_EVENTS.map(event => [event.value, event.label]),
) as Record<WebhookEventType, string>;

export const DELIVERY_STATUS_LABELS: Record<WebhookDeliveryStatus, string> = {
    Pending: '待投递',
    Done: '已完成',
    Dead: '已死信',
};

export const DELIVERY_STATUS_CLASSES: Record<WebhookDeliveryStatus, string> = {
    Pending: 'border-primary/40 text-primary',
    Done: 'border-success/40 bg-success/10 text-success',
    Dead: 'border-destructive/40 bg-destructive/10 text-destructive',
};

export const DELIVERY_STATUS_FILTERS = [
    { value: 'all', label: '全部' },
    { value: 'Pending', label: '待投递' },
    { value: 'Done', label: '已完成' },
    { value: 'Dead', label: '已死信' },
] as const;

/** The endpoint state a row shows: off, paused by the breaker until a time, or on. */
export type WebhookLineState = 'none' | 'disabled' | 'paused' | 'enabled';

export function webhookLineState(line: WebhookLine, now = new Date()): WebhookLineState {
    if (!line.config) return 'none';
    if (!line.config.enabled) return 'disabled';
    if (line.config.paused_until && new Date(line.config.paused_until) > now) return 'paused';
    return 'enabled';
}

export const LINE_STATE_LABELS: Record<Exclude<WebhookLineState, 'none'>, string> = {
    enabled: '启用',
    disabled: '停用',
    paused: '暂停投递',
};

export const LINE_STATE_CLASSES: Record<Exclude<WebhookLineState, 'none'>, string> = {
    enabled: 'border-success/40 bg-success/10 text-success',
    disabled: 'border-muted text-muted-foreground',
    paused: 'border-warning/40 bg-warning/10 text-warning',
};

/** The state badge of a configured line's endpoint, or null when the line has none. */
export function lineStateBadge(line: WebhookLine, now = new Date()): { label: string; className: string } | null {
    const state = webhookLineState(line, now);
    return state === 'none' ? null : { label: LINE_STATE_LABELS[state], className: LINE_STATE_CLASSES[state] };
}

const pad = (value: number) => String(value).padStart(2, '0');

/** A moment in local time: "10-04 12:05", with the year only when it is not this one. */
export function eventMomentWords(iso: string, thisYear = new Date().getFullYear()): string {
    const at = new Date(iso);
    if (Number.isNaN(at.getTime())) return '';
    const day = `${pad(at.getMonth() + 1)}-${pad(at.getDate())} ${pad(at.getHours())}:${pad(at.getMinutes())}`;
    return at.getFullYear() === thisYear ? day : `${at.getFullYear()}-${day}`;
}

/** What the last try came to, for a row: the status code an endpoint answered, or the reason. */
export function deliveryResultWords(result: string): string {
    return /^\d{3}$/.test(result) ? `回了 ${result}` : result;
}

/** The status column of a delivery: when it goes next, when it went, or that it is dead. */
export function deliveryStatusWords(delivery: WebhookDelivery, thisYear?: number): string {
    switch (delivery.status) {
        case 'Pending':
            return delivery.next_retry_at ? `${eventMomentWords(delivery.next_retry_at, thisYear)} 重投` : '排队中';
        case 'Done':
            return delivery.last_attempt_at ? `${eventMomentWords(delivery.last_attempt_at, thisYear)} 投完` : '已完成';
        default:
            return `投了 ${delivery.attempts} 次`;
    }
}

/** The payload as indented JSON, or as received when it does not parse. */
export function prettyPayload(payload?: string): string {
    if (!payload) return '';
    try {
        return JSON.stringify(JSON.parse(payload), null, 2);
    } catch {
        return payload;
    }
}

export const WEBHOOK_ENDPOINT_MAX = 512;

/** Whether an address is worth sending to the server: an https URL with a host. */
export function looksLikeHttpsEndpoint(value: string): boolean {
    try {
        const url = new URL(value.trim());
        return url.protocol === 'https:' && Boolean(url.hostname);
    } catch {
        return false;
    }
}
