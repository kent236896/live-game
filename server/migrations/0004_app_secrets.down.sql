-- 回滚 0004。会删除后台保存的应用密钥，执行前先备份。
ALTER TABLE lg_admin_apps
  DROP COLUMN push_secret,
  DROP COLUMN app_secret;
DELETE FROM lg_schema_migrations WHERE version = '0004_app_secrets';
