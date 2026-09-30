/** Issuers of the owner's third-party sign-in apps, in the order the console shows them. */
export type OAuthIssuer = 'wechat' | 'qq' | 'douyin';

export const OAUTH_ISSUERS: readonly OAuthIssuer[] = ['wechat', 'qq', 'douyin'];

export const OAUTH_ISSUER_LABELS: Record<OAuthIssuer, string> = {
    wechat: '微信',
    qq: 'QQ',
    douyin: '抖音',
};

export const isOAuthIssuer = (value: unknown): value is OAuthIssuer => OAUTH_ISSUERS.includes(value as OAuthIssuer);

/** Where the owner registers each kind of app, shown under the platform name. */
export const OAUTH_ISSUER_HINTS: Record<OAuthIssuer, string> = {
    wechat: '微信开放平台 · 网站应用',
    qq: 'QQ 互联 · 网站应用',
    douyin: '抖音开放平台 · 网站应用',
};

/** One issuer as `GET /system/oauth-apps` returns it; the secret itself is never sent back. */
export interface OAuthAppView {
    issuer: OAuthIssuer;
    configured: boolean;
    app_id: string;
    secret_set: boolean;
    enabled: boolean;
    // Absolute when the server knows its public address, otherwise a path; empty until saved
    callback_url: string;
    updated_at: string | null;
    // Identities across the owner's lines that hold a key of this platform; they must bind again
    // if the app is replaced, so the console warns before that.
    bound_count: number;
}
