/** One sign-up or recovery code request in the owner's send log (`GET /system/code-logs`). */
export interface CodeLog {
    log_id: string;
    created_at: string;
    app_id: string;
    app_name: string;
    purpose: CodeLogPurpose;
    channel: CodeLogChannel;
    // The sending service used; empty when nothing was sent or the service was deleted since.
    sender_name: string;
    contact_masked: string;
    result: CodeLogResult;
    // The provider's answer when the send failed.
    reason: string;
}

export type CodeLogPurpose = 'signup' | 'recover';
export type CodeLogChannel = 'email' | 'sms';
// skipped: a recovery request for a contact no account verified, answered as if a code went out.
export type CodeLogResult = 'queued' | 'sent' | 'failed' | 'skipped';

/** Code requests of the last 30 days (`GET /system/code-logs/stats`). */
export interface CodeLogStats {
    sms: number;
    email: number;
    failed: number;
}

export const CODE_LOG_PURPOSE_LABELS: Record<CodeLogPurpose, string> = { signup: '注册', recover: '找回' };
export const CODE_LOG_CHANNEL_LABELS: Record<CodeLogChannel, string> = { email: '邮件', sms: '短信' };
export const CODE_LOG_RESULT_LABELS: Record<CodeLogResult, string> = {
    queued: '发送中', sent: '已发送', failed: '发送失败', skipped: '未发送',
};
export const CODE_LOG_RESULT_CLASSES: Record<CodeLogResult, string> = {
    queued: 'bg-primary/10 text-primary',
    sent: 'bg-success/10 text-success',
    failed: 'bg-destructive/10 text-destructive',
    skipped: 'bg-muted text-muted-foreground',
};

// Filter choices; "all" stands for no filter, since a select item cannot carry an empty value.
export const CODE_LOG_PURPOSE_FILTERS = [
    { value: 'all', label: '全部用途' },
    { value: 'signup', label: '注册' },
    { value: 'recover', label: '找回' },
] as const;
export const CODE_LOG_CHANNEL_FILTERS = [
    { value: 'all', label: '全部通道' },
    { value: 'sms', label: '短信' },
    { value: 'email', label: '邮件' },
] as const;
export const CODE_LOG_RESULT_FILTERS = [
    { value: 'all', label: '全部结果' },
    { value: 'sent', label: '已发送' },
    { value: 'failed', label: '发送失败' },
    { value: 'skipped', label: '未发送' },
] as const;
