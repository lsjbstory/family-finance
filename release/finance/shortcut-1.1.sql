-- Offline only. Stop the application and verify a restorable backup first.
-- MariaDB DDL commits implicitly. Never advance the marker on a partial migration.
DELIMITER //
BEGIN NOT ATOMIC
    DECLARE n INT;
    DECLARE v INT;
    DECLARE expected INT;
    SELECT version,tables_count INTO v,expected FROM finance_install WHERE id=1;
    SELECT COUNT(*) INTO n FROM information_schema.tables WHERE table_schema=DATABASE();
    IF v IS NULL OR v<>1 OR n<>expected OR
       EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema=DATABASE()
              AND (table_name IN ('family_shortcut_grant','family_shortcut_receipt') OR engine<>'InnoDB' OR engine IS NULL)) THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='Expected intact Family Finance V1.0';
    END IF;
    CREATE TABLE family_shortcut_grant (
        member_id BIGINT PRIMARY KEY, family_id BIGINT NOT NULL, uid BIGINT NOT NULL,
        digest CHAR(64) NOT NULL, suffix CHAR(6) NOT NULL, expires BIGINT NOT NULL,
        accounts TEXT NOT NULL, UNIQUE KEY UQE_family_shortcut_grant_digest(digest)
    ) ENGINE=InnoDB;
    CREATE TABLE family_shortcut_receipt (
        request_key CHAR(64) PRIMARY KEY, payload CHAR(64) NOT NULL,
        fingerprint CHAR(64) NOT NULL, entry_id VARCHAR(20) NOT NULL,
        KEY IDX_family_shortcut_receipt_fingerprint(fingerprint)
    ) ENGINE=InnoDB;
    UPDATE finance_install SET version=2,tables_count=expected+2 WHERE id=1 AND version=1 AND tables_count=expected;
END//
DELIMITER ;
