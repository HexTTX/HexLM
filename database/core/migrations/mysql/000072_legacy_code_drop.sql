-- Legacy verification and sign-up tables nothing reads or writes any more: verification codes and
-- their delivery locks, email and SMS send logs, registration logs and the device blacklist. Verify
-- codes and code send logs (000071) replace them; there is no data to carry over. The two settings
-- rows whose options were removed go with them.

DROP TABLE IF EXISTS verification_code_delivery_locks;
DROP TABLE IF EXISTS verification_codes;
DROP TABLE IF EXISTS email_logs;
DROP TABLE IF EXISTS sms_logs;
DROP TABLE IF EXISTS register_logs;
DROP TABLE IF EXISTS device_blacklist;

DELETE FROM system_configs WHERE `key` IN ('challenge_scenes', 'registration_ip_daily_limit');