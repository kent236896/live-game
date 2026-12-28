-- 回滚 0002。会删除应用绑定、配置历史和审计记录，执行前先备份。
DROP TABLE IF EXISTS lg_admin_audits;
DROP TABLE IF EXISTS lg_admin_releases;
DROP TABLE IF EXISTS lg_admin_drafts;
DROP TABLE IF EXISTS lg_admin_apps;
DELETE FROM lg_schema_migrations WHERE version = '0002_admin';
