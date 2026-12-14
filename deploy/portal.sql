SET NAMES utf8mb4;
-- Run once after migrate_short_codes.py. All timestamps are Unix seconds.
CREATE TABLE durl_user (
 id BIGINT PRIMARY KEY AUTO_INCREMENT, username VARCHAR(32) NOT NULL UNIQUE,
 password_hash VARCHAR(100) NOT NULL, frozen BOOLEAN NOT NULL DEFAULT 0,
 trial_remaining TINYINT NOT NULL DEFAULT 1 CHECK(trial_remaining IN (0,1)),
 trial_expired_at BIGINT NOT NULL, random_remaining INT UNSIGNED NOT NULL DEFAULT 0,
 custom_remaining INT UNSIGNED NOT NULL DEFAULT 0, created_at BIGINT NOT NULL,
 session_hash CHAR(64) UNIQUE, session_until BIGINT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE durl_invite_code (
 id BIGINT PRIMARY KEY AUTO_INCREMENT, code_hash CHAR(64) NOT NULL UNIQUE,
 mask VARCHAR(32) NOT NULL, status ENUM('ready','used','void') NOT NULL DEFAULT 'ready',
 used_by BIGINT, used_at BIGINT, created_at BIGINT NOT NULL, remark VARCHAR(200) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE durl_redeem_code LIKE durl_invite_code;
ALTER TABLE durl_redeem_code ADD COLUMN kind ENUM('random','custom') NOT NULL,
 ADD COLUMN quantity INT UNSIGNED NOT NULL CHECK(quantity>0);
CREATE TABLE durl_quota_log (
 id BIGINT PRIMARY KEY AUTO_INCREMENT, user_id BIGINT NOT NULL,
 quota_type ENUM('trial','random','custom') NOT NULL, delta BIGINT NOT NULL, balance_after BIGINT NOT NULL,
 action VARCHAR(20) NOT NULL, reason VARCHAR(200) NOT NULL, ref_id BIGINT NOT NULL,
 operator VARCHAR(100) NOT NULL, request_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 payload_hash CHAR(64) NOT NULL, created_at BIGINT NOT NULL,
 UNIQUE KEY once_only(user_id,action,request_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE durl_settings (id INT PRIMARY KEY, purchase VARCHAR(500) NOT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO durl_settings VALUES(1,'请联系发放邀请码的管理员购买对应兑换码。');
ALTER TABLE durl_url ADD COLUMN user_id BIGINT NULL,
 ADD COLUMN code_type VARCHAR(12) NULL, ADD COLUMN quota_type VARCHAR(12) NULL,
 ADD COLUMN remark VARCHAR(200) NOT NULL DEFAULT '', ADD COLUMN is_disabled BOOLEAN NOT NULL DEFAULT 0,
 ADD INDEX owner_links(user_id,id);
