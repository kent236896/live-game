CREATE TABLE lg_team_rooms (
 game_key VARCHAR(150) PRIMARY KEY,
 app_id VARCHAR(128) NOT NULL,
 room_id VARCHAR(128) NOT NULL,
 anchor TEXT NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE lg_team_jobs (
 id BIGINT AUTO_INCREMENT PRIMARY KEY,
 game_key VARCHAR(150) NOT NULL,
 dedup CHAR(64) NOT NULL UNIQUE,
 payload BLOB NOT NULL,
 attempts INT NOT NULL DEFAULT 0,
 due BIGINT NOT NULL DEFAULT 0,
 done TINYINT NOT NULL DEFAULT 0,
 KEY team_pending (done,due,id),
 KEY team_order (game_key,done,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE lg_follow_state (
 id CHAR(64) PRIMARY KEY,
 anchor CHAR(64) NOT NULL,
 stamp BIGINT NOT NULL,
 action INT NOT NULL,
 notice VARCHAR(64) NOT NULL,
 shown BIGINT NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
INSERT INTO lg_schema_migrations (version, applied_at)
VALUES ('0003_interactions', CAST(UNIX_TIMESTAMP(NOW(3)) * 1000 AS SIGNED));
