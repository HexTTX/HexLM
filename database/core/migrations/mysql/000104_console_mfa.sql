-- Console account MFA credentials: TOTP (with recovery codes) and WebAuthn Passkeys.
CREATE TABLE IF NOT EXISTS console_totp_credentials (
    id VARCHAR(64) PRIMARY KEY,
    principal_type VARCHAR(16) NOT NULL,
    principal_id VARCHAR(64) NOT NULL,
    secret_encrypted TEXT NOT NULL,
    enabled TINYINT(1) NOT NULL DEFAULT 0,
    recovery_codes_json TEXT NOT NULL,
    last_used_step BIGINT NOT NULL DEFAULT 0,
    enabled_at DATETIME(3) NULL,
    last_used_at DATETIME(3) NULL,
    created_at DATETIME(3) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    UNIQUE KEY idx_console_totp_principal (principal_type, principal_id)
);

CREATE TABLE IF NOT EXISTS console_passkeys (
    id VARCHAR(64) PRIMARY KEY,
    principal_type VARCHAR(16) NOT NULL,
    principal_id VARCHAR(64) NOT NULL,
    name VARCHAR(128) NOT NULL,
    credential_id VARCHAR(512) NOT NULL,
    public_key_cose TEXT NOT NULL,
    algorithm INT NOT NULL,
    sign_count BIGINT UNSIGNED NOT NULL DEFAULT 0,
    transports VARCHAR(255) NOT NULL DEFAULT '',
    aaguid VARCHAR(64) NOT NULL DEFAULT '',
    backup_eligible TINYINT(1) NOT NULL DEFAULT 0,
    backup_state TINYINT(1) NOT NULL DEFAULT 0,
    last_used_at DATETIME(3) NULL,
    created_at DATETIME(3) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    UNIQUE KEY idx_console_passkey_cred_id (credential_id(255)),
    KEY idx_console_passkey_principal (principal_type, principal_id)
);
