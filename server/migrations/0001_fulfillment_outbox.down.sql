-- 回滚 0001。会删除全部去重、投递、上报和核对记录，执行前先阅读 README.md 并备份。
DROP TABLE IF EXISTS lg_fulfill_reviews;
DROP TABLE IF EXISTS lg_ack_reports;
DROP TABLE IF EXISTS lg_deliveries;
DROP TABLE IF EXISTS lg_platform_events;
DROP TABLE IF EXISTS lg_fulfill_sessions;
DROP TABLE IF EXISTS lg_fulfill_rooms;
DROP TABLE IF EXISTS lg_schema_migrations;
