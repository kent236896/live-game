-- 0004 应用密钥改由后台写入数据库。回滚会删除已保存的 AppSecret 和推送签名密钥。
ALTER TABLE lg_admin_apps
  ADD COLUMN app_secret VARCHAR(128) NOT NULL DEFAULT '',
  ADD COLUMN push_secret VARCHAR(128) NOT NULL DEFAULT '';

INSERT INTO lg_schema_migrations (version, applied_at)
VALUES ('0004_app_secrets', CAST(UNIX_TIMESTAMP(NOW(3)) * 1000 AS SIGNED));
