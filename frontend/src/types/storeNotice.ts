/** How a store notice offers the seller's contact. */
export type StoreNoticeContactMode = 'upload' | 'direct' | 'link';

/** The way to reach the seller a store page shows; an empty label reads "联系客服". */
export interface StoreNoticeContact {
    mode: StoreNoticeContactMode;
    label: string;
    value: string;
}

/** What a store page shows of the notice (`GET /api/store/:storeId/notice`); empty when none. */
export interface StoreNoticeView {
    title?: string;
    content?: string;
    contact?: StoreNoticeContact;
}

/** The notice of a line as the editor keeps it (`/lines/:sid/store-notice`). */
export interface StoreNoticeSettings {
    enabled: boolean;
    title: string;
    content: string;
    contact_enabled: boolean;
    contact_mode: StoreNoticeContactMode;
    contact_label: string;
    contact_value: string;
}

/** What the editor reads: the saved notice and whether the line's store is open at all. */
export interface StoreNoticeResponse extends StoreNoticeSettings {
    updated_at: string;
    market_enabled: boolean;
}

// Limits of a notice.
export const STORE_NOTICE_TITLE_MAX = 200;
export const STORE_NOTICE_TEXT_MAX = 5000;
export const STORE_NOTICE_LABEL_MAX = 50;
export const STORE_NOTICE_IMAGE_MAX = 5 * 1024 * 1024;
export const STORE_NOTICE_LABEL_DEFAULT = '联系客服';

export const STORE_NOTICE_CONTACT_MODES: ReadonlyArray<{ value: StoreNoticeContactMode; label: string }> = [
    { value: 'upload', label: '扫码图' },
    { value: 'direct', label: '图片直链' },
    { value: 'link', label: '跳转链接' },
];

export function blankStoreNotice(): StoreNoticeSettings {
    return {
        enabled: false, title: '', content: '', contact_enabled: false, contact_mode: 'link', contact_label: '', contact_value: '',
    };
}

/** The editable part of what the server answered. */
export function storeNoticeSettings(response: StoreNoticeSettings): StoreNoticeSettings {
    return {
        enabled: response.enabled,
        title: response.title ?? '',
        content: response.content ?? '',
        contact_enabled: response.contact_enabled,
        contact_mode: response.contact_mode || 'link',
        contact_label: response.contact_label ?? '',
        contact_value: response.contact_value ?? '',
    };
}
