// The cloud functions of a line: the platform never runs the owner's code, it only trades the
// line's Aliyun account for a short credential that calls one function.

// The line's Aliyun account as the console sees it; the secret never comes back, only its tail.
export interface FuncAccount {
    provider: string;
    key_id_masked: string;
    secret_tail: string;
    role_arn: string;
    updated_at: string;
}

export interface CloudFunction {
    id: string;
    app_id: string;
    // The owner's name for the function, which clients ask a credential for.
    function_id: string;
    region: string;
    function_name: string;
    // The feature a terminal needs to get a credential; empty when open to all.
    required_feat: string;
    // The vendor's code and message from the last failed trade; cleared when the function is edited.
    last_failure: string;
    last_failed_at: string | null;
    created_at: string;
    updated_at: string;
}

export interface FuncOverview {
    account: FuncAccount | null;
    items: CloudFunction[];
    max_functions: number;
}

export const DEFAULT_MAX_FUNCTIONS = 100;

// The outcome of trading the account once.
export type FuncAccountTest =
    | { ok: true; expires_at: string }
    | { ok: false; error_code: string; message: string };

// The server's rules, checked before asking it.
const KEY_ID = /^[A-Za-z0-9]{8,128}$/;
const ROLE_ARN = /^acs:ram::\d{6,32}:role\/[A-Za-z0-9._-]{1,64}$/;
const FUNCTION_ID = /^[A-Za-z0-9_-]{1,64}$/;
const REGION = /^[a-z]{2,4}(-[a-z0-9]+){1,3}$/;
const FUNCTION_NAME = /^[A-Za-z_][A-Za-z0-9_-]{0,127}$/;

export const funcKeyIdValid = (value: string) => KEY_ID.test(value);
export const funcRoleArnValid = (value: string) => ROLE_ARN.test(value);
export const funcSecretValid = (value: string) => value.length > 0 && value.length <= 128 && !/\s/.test(value);
export const funcIdValid = (value: string) => FUNCTION_ID.test(value);
export const funcRegionValid = (value: string) => REGION.test(value);
export const funcNameValid = (value: string) => FUNCTION_NAME.test(value);

// splitFailure separates the vendor's code from its message; the server stores them as "Code message".
export function splitFailure(failure: string): { code: string; message: string } {
    const text = failure.trim();
    const space = text.indexOf(' ');
    if (space < 0) return { code: text, message: '' };
    return { code: text.slice(0, space), message: text.slice(space + 1).trim() };
}
