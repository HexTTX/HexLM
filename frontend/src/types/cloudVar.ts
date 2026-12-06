// A line cloud variable as the dynamic configuration page shows it. User keys are the end users'
// own and never reach the console.
export interface CloudVar {
    entry_id: string;
    key: string;
    value: string;
    // The feature a terminal needs to read the key; empty when the key is open to all.
    required_feat: string;
    // The owner's own note; terminals never receive it.
    note: string;
    updated_at: string;
}

// The bounds the editor checks before it asks the server.
export interface CloudVarLimits {
    max_keys: number;
    max_value_bytes: number;
    max_key_chars: number;
    max_note_chars: number;
}

export const DEFAULT_CLOUD_VAR_LIMITS: CloudVarLimits = {
    max_keys: 200,
    max_value_bytes: 16 * 1024,
    max_key_chars: 64,
    max_note_chars: 100,
};

const KEY_PATTERN = /^[A-Za-z0-9._-]+$/;

// cloudVarKeyValid matches the server's rule: letters, digits, dot, underscore and hyphen.
export function cloudVarKeyValid(key: string, maxChars: number): boolean {
    return key.length > 0 && key.length <= maxChars && KEY_PATTERN.test(key);
}

export function utf8Bytes(text: string): number {
    return new TextEncoder().encode(text).length;
}

// formatKilobytes shows a byte count the way the editor counts it against its bound.
export function formatKilobytes(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    const kilobytes = bytes / 1024;
    return `${Number.isInteger(kilobytes) ? kilobytes : kilobytes.toFixed(1)} KB`;
}

// jsonState tells whether a value that looks like JSON parses; values that do not start with an
// object or an array are plain text and get no verdict.
export function jsonState(value: string): 'valid' | 'invalid' | null {
    const head = value.trimStart()[0];
    if (head !== '{' && head !== '[') return null;
    try {
        JSON.parse(value);
        return 'valid';
    } catch {
        return 'invalid';
    }
}

// lineFeatureCodes reads `GET /lines/:sid/feat-codes`: every code the line uses, from its editions,
// its tier bundles and its single feature sales, so a code sold on its own can also lock a key.
export function lineFeatureCodes(response: { feat_codes?: unknown }): string[] {
    const codes = Array.isArray(response.feat_codes) ? response.feat_codes : [];
    return [...new Set(codes.filter((code): code is string => typeof code === 'string' && code !== ''))].sort((a, b) => a.localeCompare(b));
}
