-- Idempotent upgrade of default 3-day windows; never restore consumed quota.
START TRANSACTION;
UPDATE durl_user SET trial_expired_at=created_at+1209600
 WHERE trial_expired_at=created_at+259200;
UPDATE durl_url SET expiration_time=create_time+604800,update_time=UNIX_TIMESTAMP()
 WHERE quota_type='trial' AND is_del=0 AND expiration_time=create_time+259200;
COMMIT;
