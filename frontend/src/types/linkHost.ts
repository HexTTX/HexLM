// A hosted link of a line as the console shows it. The server stores the address only and never
// visits it.
export interface LinkHost {
    entry_id: string;
    key: string;
    target_url: string;
    // The feature a terminal needs to fetch the link; empty when it is open to all.
    required_feat: string;
    // The owner's own note; terminals never receive it.
    note: string;
    updated_at: string;
}

export interface LinkHostLimits {
    max_entries: number;
    max_url_chars: number;
    max_key_chars: number;
    max_note_chars: number;
}

export const DEFAULT_LINK_HOST_LIMITS: LinkHostLimits = {
    max_entries: 200,
    max_url_chars: 2048,
    max_key_chars: 64,
    max_note_chars: 100,
};

// linkUrlValid matches the server's rule: a complete http or https address without spaces or
// credentials, within the length.
export function linkUrlValid(raw: string, maxChars: number): boolean {
    if (!raw || [...raw].length > maxChars || /\s/.test(raw)) return false;
    try {
        const parsed = new URL(raw);
        return (parsed.protocol === 'http:' || parsed.protocol === 'https:') && parsed.host !== '' && !parsed.username && !parsed.password;
    } catch {
        return false;
    }
}
