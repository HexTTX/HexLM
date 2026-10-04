// Paths into the 系统设置 page. Credentials from outside services live only there, as tabs;
// old entry points redirect to these paths instead of keeping their own copies.
export const SYSTEM_SETTINGS_PATH = '/system/settings';

export const PAYMENTS_TAB_PATH = `${SYSTEM_SETTINGS_PATH}?tab=payments`;
export const SENDER_TAB_PATH = `${SYSTEM_SETTINGS_PATH}?tab=sender`;
export const OAUTH_TAB_PATH = `${SYSTEM_SETTINGS_PATH}?tab=oauth`;
export const WEBHOOKS_TAB_PATH = `${SYSTEM_SETTINGS_PATH}?tab=webhooks`;

// The send log is a page of its own next to 系统设置; the 发信通道 tab links to it.
export const CODE_LOGS_PATH = '/system/code-logs';

// Adding and editing a merchant config happen inside the 收款配置 tab, picked by the query,
// so the settings list stays on screen the whole time.
export const MERCHANT_ADD_PATH = `${PAYMENTS_TAB_PATH}&view=add`;
export const merchantEditPath = (id: string) => `${PAYMENTS_TAB_PATH}&view=edit&id=${encodeURIComponent(id)}`;

// The 发信通道 tab works the same way.
export const SENDER_ADD_PATH = `${SENDER_TAB_PATH}&view=add`;
export const senderEditPath = (id: string) => `${SENDER_TAB_PATH}&view=edit&id=${encodeURIComponent(id)}`;

// The 登录应用 tab works the same way; a sign-in app is named by its platform.
export const OAUTH_APP_ADD_PATH = `${OAUTH_TAB_PATH}&view=add`;
export const oauthAppEditPath = (issuer: string) => `${OAUTH_TAB_PATH}&view=edit&id=${encodeURIComponent(issuer)}`;

// The 网络钩子 tab holds one endpoint per line, edited in place and named by the line, and a second
// view with the events delivered to them.
export const webhookEditPath = (appId: string) => `${WEBHOOKS_TAB_PATH}&view=edit&id=${encodeURIComponent(appId)}`;
export const WEBHOOK_DELIVERIES_PATH = `${WEBHOOKS_TAB_PATH}&view=deliveries`;
