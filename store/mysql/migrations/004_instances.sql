CREATE TABLE IF NOT EXISTS cron_instances (
  namespace VARBINARY(128) NOT NULL,
  id VARBINARY(128) NOT NULL,
  hostname VARCHAR(255) NOT NULL,
  state ENUM('online','draining') NOT NULL,
  jobs JSON NOT NULL,
  heartbeat_at DATETIME(6) NOT NULL,
  PRIMARY KEY (namespace, id),
  KEY ix_heartbeat (namespace, heartbeat_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
