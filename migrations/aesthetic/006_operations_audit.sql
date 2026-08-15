-- +goose Up
CREATE TABLE daily_closures (
  daily_closure_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  business_date DATE NOT NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'OPEN',
  order_count BIGINT UNSIGNED NOT NULL DEFAULT 0,
  payment_count BIGINT UNSIGNED NOT NULL DEFAULT 0,
  gross DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  refund DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  net DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  lock_token CHAR(36) NULL,
  locked_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  locked_at DATETIME(6) NULL,
  reopened_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  reopened_at DATETIME(6) NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (daily_closure_id),
  UNIQUE KEY uk_daily_closures_project_date (project_id, business_date),
  UNIQUE KEY uk_daily_closures_project_id (project_id, daily_closure_id),
  UNIQUE KEY uk_daily_closures_lock_token (project_id, lock_token),
  KEY idx_daily_closures_status (project_id, status, business_date),
  CONSTRAINT chk_daily_closures_totals CHECK (gross >= 0 AND refund >= 0 AND net = gross - refund),
  CONSTRAINT chk_daily_closures_lock CHECK (
    (status = 'LOCKED' AND lock_token IS NOT NULL AND locked_at IS NOT NULL)
    OR status <> 'LOCKED'
  ),
  CONSTRAINT chk_daily_closures_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='Lock the project/date row with SELECT FOR UPDATE before posting financial transactions';

CREATE TABLE import_jobs (
  import_job_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  operation_type VARCHAR(64) NOT NULL,
  idempotency_key VARCHAR(128) NOT NULL,
  source_type VARCHAR(40) NOT NULL,
  source_file_name VARCHAR(500) NOT NULL DEFAULT '',
  source_digest CHAR(64) NOT NULL DEFAULT '',
  status VARCHAR(24) NOT NULL DEFAULT 'PENDING',
  total_rows BIGINT UNSIGNED NOT NULL DEFAULT 0,
  processed_rows BIGINT UNSIGNED NOT NULL DEFAULT 0,
  succeeded_rows BIGINT UNSIGNED NOT NULL DEFAULT 0,
  failed_rows BIGINT UNSIGNED NOT NULL DEFAULT 0,
  checkpoint_json JSON NULL,
  error_summary VARCHAR(2000) NOT NULL DEFAULT '',
  started_at DATETIME(6) NULL,
  completed_at DATETIME(6) NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (import_job_id),
  UNIQUE KEY uk_import_jobs_project_id (project_id, import_job_id),
  UNIQUE KEY uk_import_jobs_idempotency (project_id, operation_type, idempotency_key),
  KEY idx_import_jobs_status (project_id, status, created_at),
  KEY idx_import_jobs_digest (project_id, source_digest),
  CONSTRAINT chk_import_jobs_counts CHECK (
    processed_rows <= total_rows
    AND succeeded_rows + failed_rows <= processed_rows
  ),
  CONSTRAINT chk_import_jobs_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE audit_logs (
  audit_log_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  aggregate_type VARCHAR(80) NOT NULL,
  aggregate_id VARCHAR(100) NOT NULL,
  action VARCHAR(80) NOT NULL,
  actor_user_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  actor_name VARCHAR(100) NOT NULL DEFAULT '',
  request_id VARCHAR(100) NOT NULL DEFAULT '',
  trace_id VARCHAR(100) NOT NULL DEFAULT '',
  source_ip VARCHAR(64) NOT NULL DEFAULT '',
  before_json JSON NULL,
  after_json JSON NULL,
  metadata_json JSON NULL,
  occurred_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  PRIMARY KEY (audit_log_id),
  UNIQUE KEY uk_audit_logs_project_id (project_id, audit_log_id),
  KEY idx_audit_logs_aggregate (project_id, aggregate_type, aggregate_id, occurred_at),
  KEY idx_audit_logs_actor (project_id, actor_user_id, occurred_at),
  KEY idx_audit_logs_request (project_id, request_id),
  CONSTRAINT chk_audit_logs_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='Append-only business audit trail';

ALTER TABLE outbox_events
  ADD COLUMN idempotency_key VARCHAR(128) NULL AFTER event_type,
  ADD COLUMN version BIGINT UNSIGNED NOT NULL DEFAULT 1 AFTER attempts,
  ADD UNIQUE KEY uk_outbox_project_event (project_id, event_id),
  ADD UNIQUE KEY uk_outbox_idempotency (project_id, idempotency_key),
  ADD CONSTRAINT chk_outbox_version CHECK (version > 0);

-- +goose Down
ALTER TABLE outbox_events
  DROP CONSTRAINT chk_outbox_version,
  DROP INDEX uk_outbox_idempotency,
  DROP INDEX uk_outbox_project_event,
  DROP COLUMN version,
  DROP COLUMN idempotency_key;

DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS import_jobs;
DROP TABLE IF EXISTS daily_closures;
