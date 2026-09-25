// Paths into the 系统设置 page. Credentials from outside services live only there, as tabs;
// old entry points redirect to these paths instead of keeping their own copies.
export const SYSTEM_SETTINGS_PATH = '/system/settings';

export const PAYMENT_CHANNELS_TAB_PATH = `${SYSTEM_SETTINGS_PATH}?tab=payments`;
export const SENDER_TAB_PATH = `${SYSTEM_SETTINGS_PATH}?tab=sender`;

// Adding and editing a payment config happen inside the 收款配置 tab, picked by the query,
// so the settings list stays on screen the whole time.
export const PAYMENT_CHANNEL_ADD_PATH = `${PAYMENT_CHANNELS_TAB_PATH}&view=add`;
export const paymentChannelEditPath = (id: string) => `${PAYMENT_CHANNELS_TAB_PATH}&view=edit&id=${encodeURIComponent(id)}`;
