-- Console account MFA credentials: TOTP (with recovery codes) and WebAuthn Passkeys.
CREATE TABLE IF NOT EXISTS console_totp_credentials (
    id VARCHAR(64) PRIMARY KEY,
    principal_type VARCHAR(16) NOT NULL,
    principal_id VARCHAR(64) NOT NULL,
    secret_encrypted TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    recovery_codes_json TEXT NOT NULL DEFAULT '[]',
    last_used_step BIGINT NOT NULL DEFAULT 0,
    enabled_at TIMESTAMP WITH TIME ZONE NULL,
    last_used_at TIMESTAMP WITH TIME ZONE NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_console_totp_principal
    ON console_totp_credentials (principal_type, principal_id);

CREATE TABLE IF NOT EXISTS console_passkeys (
    id VARCHAR(64) PRIMARY KEY,
    principal_type VARCHAR(16) NOT NULL,
    principal_id VARCHAR(64) NOT NULL,
    name VARCHAR(128) NOT NULL,
    credential_id VARCHAR(512) NOT NULL,
    public_key_cose TEXT NOT NULL,
    algorithm INTEGER NOT NULL,
    sign_count BIGINT NOT NULL DEFAULT 0,
    transports VARCHAR(255) NOT NULL DEFAULT '',
    aaguid VARCHAR(64) NOT NULL DEFAULT '',
    backup_eligible BOOLEAN NOT NULL DEFAULT FALSE,
    backup_state BOOLEAN NOT NULL DEFAULT FALSE,
    last_used_at TIMESTAMP WITH TIME ZONE NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_console_passkey_cred_id
    ON console_passkeys (credential_id);

CREATE INDEX IF NOT EXISTS idx_console_passkey_principal
    ON console_passkeys (principal_type, principal_id);
