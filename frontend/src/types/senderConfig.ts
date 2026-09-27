/** Channels of the owner's sending services. */
export type SenderChannel = 'email' | 'sms';

/** Providers the console offers, in display order; SMTP is the only email provider. */
export type SenderProvider = 'smtp' | 'aliyun' | 'tencent' | 'juhe';

export const SENDER_PROVIDERS: readonly SenderProvider[] = ['smtp', 'aliyun', 'tencent', 'juhe'];

export const SENDER_PROVIDER_CHANNEL: Record<SenderProvider, SenderChannel> = {
    smtp: 'email',
    aliyun: 'sms',
    tencent: 'sms',
    juhe: 'sms',
};

export const SENDER_PROVIDER_LABELS: Record<SenderProvider, string> = {
    smtp: 'SMTP 邮件',
    aliyun: '阿里云短信',
    tencent: '腾讯云短信',
    juhe: '聚合数据短信',
};

export const SENDER_CHANNEL_LABELS: Record<SenderChannel, string> = {
    email: '邮件',
    sms: '短信',
};

export const isSenderProvider = (value: unknown): value is SenderProvider => SENDER_PROVIDERS.includes(value as SenderProvider);

/** One sending service as `GET /system/sender-configs` returns it; secrets are never sent back. */
export interface SenderConfigView {
    id: string;
    channel: SenderChannel;
    provider: SenderProvider;
    name: string;
    sender_name: string;
    endpoint: string;
    port: string;
    account: string;
    // The access key ID's last four characters, for telling keys apart
    access_key_hint: string;
    access_key_set: boolean;
    secret_set: boolean;
    template_id: string;
    app_id: string;
    region: string;
    template_var: string;
    enabled: boolean;
    updated_at: string;
}
