DROP TABLE IF EXISTS lg_follow_state;
DROP TABLE IF EXISTS lg_team_jobs;
DROP TABLE IF EXISTS lg_team_rooms;
DELETE FROM lg_schema_migrations WHERE version = '0003_interactions';
