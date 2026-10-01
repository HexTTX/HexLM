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
    /** The lowest version code the package installs over; 0 means any. */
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

export function platformLabel(platform: string): string {
    return VERSION_PLATFORM_LABELS[platform as VersionPlatform] ?? platform;
}

/** The code a new version must beat: the largest on the line, revoked ones included. */
export function largestVersionCode(versions: readonly AppVersion[]): number {
    return versions.reduce((largest, version) => Math.max(largest, version.version_code), 0);
}
