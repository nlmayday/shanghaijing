-- 账号级测试标记（P2-B17；README §8.3；DEC-2026-151①）。排在 P2 所有资产表迁移之前（P2-S03）。
-- 回填：登录标识以 bot_ 开头的已有账号标为测试账号，其余不动。可重复执行。
ALTER TABLE accounts ADD COLUMN IF NOT EXISTS is_test boolean NOT NULL DEFAULT false;

UPDATE accounts SET is_test = true
WHERE NOT is_test
  AND account_id IN (
      SELECT account_id FROM account_credentials
      WHERE method = 'PASSWORD' AND lower(identifier) LIKE 'bot\_%'
  );
