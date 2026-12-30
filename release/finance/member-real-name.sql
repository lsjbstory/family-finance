-- Offline upgrade only. Select the verified Family Finance database first.
-- Retain all member IDs, nicknames and existing account and transaction rows.
ALTER TABLE family_member ADD COLUMN IF NOT EXISTS real_name VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE family_stock ADD COLUMN IF NOT EXISTS assignment TEXT NULL;
ALTER TABLE family_ticket ADD COLUMN IF NOT EXISTS favorite TINYINT(1) NOT NULL DEFAULT 0;
