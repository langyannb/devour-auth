-- 保留账号管理，只移除管理账号的 TOTP 与恢复码。
DELETE FROM admin_recovery_codes;
UPDATE admins SET totp_secret = NULL;
