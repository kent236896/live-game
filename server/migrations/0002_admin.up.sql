-- 0002 运营后台。依赖 0001_fulfillment_outbox 创建的 lg_schema_migrations。

CREATE TABLE lg_admin_apps (
  alias VARCHAR(48) NOT NULL,
  official_app_id VARCHAR(64) NOT NULL DEFAULT '',
  official_key VARCHAR(64) GENERATED ALWAYS AS (NULLIF(official_app_id, '')) STORED,
  game VARCHAR(32) NOT NULL,
  enabled TINYINT(1) NOT NULL DEFAULT 0,
  secret_ref VARCHAR(96) NOT NULL DEFAULT '',
  revision BIGINT NOT NULL,
  published BIGINT NOT NULL DEFAULT 0,
  created_at BIGINT NOT NULL,
  updated_at BIGINT NOT NULL,
  PRIMARY KEY (alias),
  UNIQUE KEY uk_admin_official (official_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE lg_admin_drafts (
  app VARCHAR(48) NOT NULL,
  body MEDIUMBLOB NOT NULL,
  revision BIGINT NOT NULL,
  base BIGINT NOT NULL DEFAULT 0,
  updated_by VARCHAR(64) NOT NULL,
  updated_at BIGINT NOT NULL,
  PRIMARY KEY (app)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE lg_admin_releases (
  app VARCHAR(48) NOT NULL,
  version BIGINT NOT NULL,
  body MEDIUMBLOB NOT NULL,
  source VARCHAR(16) NOT NULL,
  from_version BIGINT NOT NULL DEFAULT 0,
  note VARCHAR(200) NOT NULL DEFAULT '',
  published_by VARCHAR(64) NOT NULL,
  published_at BIGINT NOT NULL,
  PRIMARY KEY (app, version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE lg_admin_audits (
  id BIGINT NOT NULL AUTO_INCREMENT,
  at BIGINT NOT NULL,
  actor VARCHAR(64) NOT NULL,
  action VARCHAR(48) NOT NULL,
  app VARCHAR(48) NOT NULL DEFAULT '',
  target VARCHAR(128) NOT NULL DEFAULT '',
  outcome VARCHAR(16) NOT NULL,
  detail VARCHAR(255) NOT NULL DEFAULT '',
  PRIMARY KEY (id),
  KEY idx_admin_audit_app (app, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

INSERT INTO lg_schema_migrations (version, applied_at)
VALUES ('0002_admin', CAST(UNIX_TIMESTAMP(NOW(3)) * 1000 AS SIGNED));
