CREATE TABLE IF NOT EXISTS cron_locks (
  lock_key VARBINARY(512) NOT NULL,
  owner VARBINARY(128) NOT NULL,
  token VARBINARY(128) NOT NULL,
  fencing_token BIGINT UNSIGNED NOT NULL,
  expires_at DATETIME(6) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  updated_at DATETIME(6) NOT NULL,
  PRIMARY KEY (lock_key),
  KEY ix_lock_expiry (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
