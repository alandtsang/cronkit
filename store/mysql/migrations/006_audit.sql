CREATE TABLE IF NOT EXISTS cron_audit_logs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  namespace VARBINARY(128) NOT NULL,
  job_name VARBINARY(128) NULL,
  actor VARCHAR(256) NOT NULL,
  action VARCHAR(128) NOT NULL,
  request_id VARBINARY(128) NOT NULL,
  before_data JSON NULL,
  after_data JSON NULL,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (id),
  KEY ix_audit (namespace, created_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
