CREATE TABLE IF NOT EXISTS cron_jobs (
  namespace VARBINARY(128) NOT NULL,
  job_name VARBINARY(128) NOT NULL,
  schedule VARCHAR(512) NOT NULL,
  timezone VARCHAR(128) NOT NULL,
  enabled BOOLEAN NOT NULL,
  version BIGINT UNSIGNED NOT NULL,
  timeout_ns BIGINT NOT NULL,
  concurrency_policy ENUM('forbid','allow','queue') NOT NULL,
  retry_config JSON NOT NULL,
  created_at DATETIME(6) NOT NULL,
  updated_at DATETIME(6) NOT NULL,
  PRIMARY KEY (namespace, job_name),
  CHECK (version > 0),
  CHECK (timeout_ns >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
