-- 0001 履约事务发件箱。依赖已存在的 lg_rooms、lg_events。
-- 由 npm run db:update 或启动时自动迁移执行，也可人工执行。

CREATE TABLE lg_schema_migrations (
  version VARCHAR(64) NOT NULL,
  applied_at BIGINT NOT NULL,
  PRIMARY KEY (version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE lg_fulfill_rooms (
  id VARCHAR(64) NOT NULL,
  app_id TEXT NOT NULL,
  room_id TEXT NOT NULL,
  session_id VARCHAR(64) NOT NULL DEFAULT '',
  PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE lg_fulfill_sessions (
  id VARCHAR(64) NOT NULL,
  room_key VARCHAR(64) NOT NULL,
  app_id TEXT NOT NULL,
  room_id TEXT NOT NULL,
  game_key VARCHAR(150) NOT NULL,
  token_hash VARCHAR(64) NOT NULL,
  active TINYINT(1) NOT NULL,
  generation BIGINT NOT NULL DEFAULT 0,
  seq BIGINT NOT NULL DEFAULT 0,
  created_at BIGINT NOT NULL,
  closed_at BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  UNIQUE KEY uk_fulfill_session_token (token_hash),
  KEY idx_fulfill_session_room (room_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE lg_platform_events (
  id VARCHAR(64) NOT NULL,
  room_key VARCHAR(64) NOT NULL,
  session_id VARCHAR(64) NOT NULL,
  app_id TEXT NOT NULL,
  room_id TEXT NOT NULL,
  msg_type VARCHAR(32) NOT NULL,
  msg_id TEXT NOT NULL,
  fingerprint VARCHAR(64) NOT NULL,
  payload MEDIUMBLOB NOT NULL,
  business VARCHAR(16) NOT NULL,
  reason VARCHAR(255) NOT NULL DEFAULT '',
  game_version BIGINT NOT NULL DEFAULT 0,
  received_at BIGINT NOT NULL,
  PRIMARY KEY (id),
  KEY idx_platform_event_room (room_key),
  KEY idx_platform_event_session (session_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE lg_deliveries (
  id VARCHAR(64) NOT NULL,
  room_key VARCHAR(64) NOT NULL,
  session_id VARCHAR(64) NOT NULL,
  seq BIGINT NOT NULL,
  state VARCHAR(16) NOT NULL,
  attempts INT NOT NULL DEFAULT 0,
  next_at BIGINT NOT NULL DEFAULT 0,
  deadline_at BIGINT NOT NULL DEFAULT 0,
  received_at BIGINT NOT NULL DEFAULT 0,
  received_client_at BIGINT NOT NULL DEFAULT 0,
  processed_at BIGINT NOT NULL DEFAULT 0,
  processed_client_at BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  UNIQUE KEY uk_delivery_session_seq (session_id, seq),
  KEY idx_delivery_state_deadline (state, deadline_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE lg_ack_reports (
  id VARCHAR(72) NOT NULL,
  event_id VARCHAR(64) NOT NULL,
  room_key VARCHAR(64) NOT NULL,
  session_id VARCHAR(64) NOT NULL,
  ack_type BIGINT NOT NULL,
  state VARCHAR(16) NOT NULL,
  next_at BIGINT NOT NULL DEFAULT 0,
  client_time BIGINT NOT NULL DEFAULT 0,
  attempts INT NOT NULL DEFAULT 0,
  lease_owner VARCHAR(64) NOT NULL DEFAULT '',
  lease_until BIGINT NOT NULL DEFAULT 0,
  last_fail VARCHAR(32) NOT NULL DEFAULT '',
  last_code VARCHAR(32) NOT NULL DEFAULT '',
  done_at BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  UNIQUE KEY uk_ack_event_type (event_id, ack_type),
  KEY idx_ack_due (state, next_at),
  KEY idx_ack_lease (state, lease_until),
  KEY idx_ack_session (session_id, state)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE lg_fulfill_reviews (
  id VARCHAR(128) NOT NULL,
  event_id VARCHAR(64) NOT NULL,
  room_key VARCHAR(64) NOT NULL,
  app_id TEXT NOT NULL,
  category VARCHAR(32) NOT NULL,
  subject VARCHAR(72) NOT NULL,
  detail VARCHAR(255) NOT NULL DEFAULT '',
  state VARCHAR(16) NOT NULL,
  created_at BIGINT NOT NULL,
  resolved_at BIGINT NOT NULL DEFAULT 0,
  resolution VARCHAR(32) NOT NULL DEFAULT '',
  operator VARCHAR(64) NOT NULL DEFAULT '',
  note VARCHAR(255) NOT NULL DEFAULT '',
  PRIMARY KEY (id),
  KEY idx_review_event (event_id),
  KEY idx_review_state (state, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

INSERT INTO lg_schema_migrations (version, applied_at)
VALUES ('0001_fulfillment_outbox', CAST(UNIX_TIMESTAMP(NOW(3)) * 1000 AS SIGNED));
