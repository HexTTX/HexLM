/** A version is active until revoked; revocation is final. */
export type VersionStatus = 'active' | 'revoked';

export type VersionPlatform = 'all' | 'windows' | 'macos' | 'linux' | 'android' | 'ios';

export const VERSION_PLATFORM_LABELS: Record<VersionPlatform, string> = {
    all: '全平台',
    windows: 'Windows',
    macos: 'macOS',
    linux: 'Linux',
    android: 'Android',
    ios: 'iOS',
};

export const VERSION_PLATFORMS = Object.keys(VERSION_PLATFORM_LABELS) as VersionPlatform[];

export const VERSION_STATUS_LABELS: Record<VersionStatus, string> = {
    active: '有效',
    revoked: '已吊销',
};

/** The largest version code the server accepts. */
export const MAX_VERSION_CODE = 2147483647;

/** Semantic versioning 2.0, the same pattern the server checks. */
export const VERSION_NUMBER_PATTERN = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$/;

/** One published build of a line and the key pair its terminals trust; the private key never leaves the server. */
export interface AppVersion {
    version_id: string;
    app_id: string;
    version_number: string;
    version_code: number;
    /** "hlmv1:" and the two public keys; SDK builds embed the whole string. */
    public_key: string;
    status: VersionStatus;
    platform: VersionPlatform;
    title: string;
    notes: string;
    /** Fingerprint of the line's code signing key when the version was published; empty without one. */
    code_sign_fp: string;
    /** The package details are read from the signed manifest and stay empty until one is handed in. */
    download_url: string;
    digest: string;
    size_bytes: number;
    /** The lowest version code the package installs over; 0 leaves no lower bound. */
    min_version_code: number;
    created_at: string;
}

export interface PublishVersionForm {
    version_number: string;
    version_code: string;
    platform: VersionPlatform;
    title: string;
    notes: string;
}

/** The publish fields the form checks before sending. */
export type PublishVersionField = 'version_number' | 'version_code';

export interface RevokeVersionResult {
    version: AppVersion;
    ended_sessions: number;
}

export interface VersionListResult {
    items: AppVersion[];
    /** Fingerprint of the line's code signing key; empty while none is registered. */
    code_sign_fp: string;
}

export interface CodeSignKeyResult {
    code_sign_fp: string;
    previous_fp: string;
}

/** What a signed manifest says about the package, for the owner to compare before handing it in. */
export interface ManifestCheckResult {
    download_url: string;
    size_bytes: number;
    digest: string;
    min_version_code: number;
}

/** How many characters of the current fingerprint replacing a key asks for. */
export const CODE_SIGN_CONFIRM_CHARS = 8;

/** Whether an active version is offered as an upgrade: it has a manifest, can take one, or never can. */
export type PushState = 'ready' | 'missing' | 'blocked';

export interface PushStatus {
    state: PushState;
    /** Why a blocked version can take no manifest. */
    reason: string;
}

export const PUSH_STATE_LABELS: Record<PushState, string> = {
    ready: '可推送',
    missing: '未交清单',
    blocked: '不可推送',
};

/** The push status of a version, or null for a revoked one, which is never offered. */
export function pushStatus(version: AppVersion, lineFingerprint: string): PushStatus | null {
    if (version.status !== 'active') return null;
    if (version.download_url) return { state: 'ready', reason: '' };
    if (!version.code_sign_fp) return { state: 'blocked', reason: '发布时还没登记代码签名公钥' };
    if (version.code_sign_fp !== lineFingerprint) return { state: 'blocked', reason: '发布时用的是换钥之前的公钥' };
    return { state: 'missing', reason: '' };
}

/** The command that signs a manifest for this version; the owner fills in the link and the package. */
export function signCommand(version: AppVersion): string {
    return [
        'hexlm-codesign sign',
        `-software ${version.app_id}`,
        `-version ${version.version_id}`,
        `-number ${version.version_number}`,
        `-code ${version.version_code}`,
        `-platform ${version.platform}`,
        '-url <下载直链>',
        '-package <安装包>',
    ].join(' ');
}

export function platformLabel(platform: string): string {
    return VERSION_PLATFORM_LABELS[platform as VersionPlatform] ?? platform;
}

/**
 * The code a new version of a platform must beat, revoked ones included: the largest of that platform
 * and of builds for all platforms, or of the whole line for a build for all platforms.
 */
export function largestVersionCode(versions: readonly AppVersion[], platform: VersionPlatform = 'all'): number {
    return versions
        .filter(version => platform === 'all' || version.platform === platform || version.platform === 'all')
        .reduce((largest, version) => Math.max(largest, version.version_code), 0);
}

/** The 32 bytes of a code signing public key written as standard base64, or null when it is not one. */
export function decodeCodeSignKey(publicKey: string): Uint8Array<ArrayBuffer> | null {
    try {
        const raw = Uint8Array.from(atob(publicKey.trim()), char => char.charCodeAt(0));
        return raw.length === 32 ? raw : null;
    } catch {
        return null;
    }
}

/** The fingerprint of a code signing public key as the server computes it. */
export async function codeSignFingerprint(raw: Uint8Array<ArrayBuffer>): Promise<string> {
    // Plain http on a LAN address has no crypto.subtle; the server shows the fingerprint after saving.
    if (!globalThis.crypto?.subtle) return '';
    const digest = new Uint8Array(await globalThis.crypto.subtle.digest('SHA-256', raw));
    return Array.from(digest.slice(0, 16), byte => byte.toString(16).padStart(2, '0')).join('');
}

/** Standard base64 of raw bytes, for the files a manifest hand-in carries. */
export function bytesToBase64(bytes: Uint8Array): string {
    let binary = '';
    bytes.forEach(byte => { binary += String.fromCharCode(byte); });
    return btoa(binary);
}
