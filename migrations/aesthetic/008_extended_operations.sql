-- +goose Up
CREATE TABLE consultations (
  consultation_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  consultation_no VARCHAR(64) NOT NULL,
  customer_id BIGINT UNSIGNED NOT NULL,
  appointment_id BIGINT UNSIGNED NULL,
  consultant_user_id BIGINT NOT NULL DEFAULT 0,
  needs_summary VARCHAR(2000) NOT NULL DEFAULT '',
  contraindications VARCHAR(2000) NOT NULL DEFAULT '',
  recommendation VARCHAR(2000) NOT NULL DEFAULT '',
  status VARCHAR(24) NOT NULL DEFAULT 'DRAFT',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (consultation_id),
  UNIQUE KEY uk_consultations_project_no (project_id, consultation_no),
  UNIQUE KEY uk_consultations_project_id (project_id, consultation_id),
  KEY idx_consultations_customer (project_id, customer_id, created_at),
  CONSTRAINT fk_consultations_customer FOREIGN KEY (project_id, customer_id)
    REFERENCES customers(project_id, customer_id) ON DELETE RESTRICT,
  CONSTRAINT fk_consultations_appointment FOREIGN KEY (project_id, appointment_id)
    REFERENCES appointments(project_id, appointment_id) ON DELETE RESTRICT,
  CONSTRAINT chk_consultations_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE treatment_plans
  ADD COLUMN consultation_id BIGINT UNSIGNED NULL AFTER customer_id,
  ADD KEY idx_treatment_plans_consultation (project_id, consultation_id),
  ADD CONSTRAINT fk_treatment_plans_consultation FOREIGN KEY (project_id, consultation_id)
    REFERENCES consultations(project_id, consultation_id) ON DELETE RESTRICT;

CREATE TABLE customer_packages (
  customer_package_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  customer_id BIGINT UNSIGNED NOT NULL,
  package_id BIGINT UNSIGNED NOT NULL,
  source_order_id BIGINT UNSIGNED NULL,
  purchased_quantity DECIMAL(12,2) NOT NULL,
  remaining_quantity DECIMAL(12,2) NOT NULL,
  valid_from DATE NOT NULL,
  valid_until DATE NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (customer_package_id),
  UNIQUE KEY uk_customer_packages_project_id (project_id, customer_package_id),
  KEY idx_customer_packages_customer (project_id, customer_id, status, valid_until),
  CONSTRAINT fk_customer_packages_customer FOREIGN KEY (project_id, customer_id)
    REFERENCES customers(project_id, customer_id) ON DELETE RESTRICT,
  CONSTRAINT fk_customer_packages_package FOREIGN KEY (project_id, package_id)
    REFERENCES packages(project_id, package_id) ON DELETE RESTRICT,
  CONSTRAINT fk_customer_packages_order FOREIGN KEY (project_id, source_order_id)
    REFERENCES orders(project_id, order_id) ON DELETE RESTRICT,
  CONSTRAINT chk_customer_packages_quantity CHECK (
    purchased_quantity > 0 AND remaining_quantity >= 0 AND remaining_quantity <= purchased_quantity
  ),
  CONSTRAINT chk_customer_packages_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE account_ledger (
  ledger_entry_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  entry_no VARCHAR(64) NOT NULL,
  customer_id BIGINT UNSIGNED NOT NULL,
  order_id BIGINT UNSIGNED NOT NULL,
  payment_id BIGINT UNSIGNED NULL,
  refund_id BIGINT UNSIGNED NULL,
  entry_type VARCHAR(24) NOT NULL,
  direction VARCHAR(12) NOT NULL,
  amount DECIMAL(18,2) NOT NULL,
  currency CHAR(3) NOT NULL DEFAULT 'CNY',
  business_date DATE NOT NULL,
  reference_no VARCHAR(128) NOT NULL DEFAULT '',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (ledger_entry_id),
  UNIQUE KEY uk_account_ledger_project_no (project_id, entry_no),
  UNIQUE KEY uk_account_ledger_project_id (project_id, ledger_entry_id),
  KEY idx_account_ledger_date (project_id, business_date, entry_type),
  KEY idx_account_ledger_customer (project_id, customer_id, created_at),
  CONSTRAINT fk_account_ledger_customer FOREIGN KEY (project_id, customer_id)
    REFERENCES customers(project_id, customer_id) ON DELETE RESTRICT,
  CONSTRAINT fk_account_ledger_order FOREIGN KEY (project_id, order_id)
    REFERENCES orders(project_id, order_id) ON DELETE RESTRICT,
  CONSTRAINT fk_account_ledger_payment FOREIGN KEY (project_id, payment_id)
    REFERENCES payments(project_id, payment_id) ON DELETE RESTRICT,
  CONSTRAINT fk_account_ledger_refund FOREIGN KEY (project_id, refund_id)
    REFERENCES refunds(project_id, refund_id) ON DELETE RESTRICT,
  CONSTRAINT chk_account_ledger_amount CHECK (amount > 0),
  CONSTRAINT chk_account_ledger_direction CHECK (direction IN ('CREDIT','DEBIT')),
  CONSTRAINT chk_account_ledger_source CHECK (
    (entry_type='PAYMENT' AND payment_id IS NOT NULL AND refund_id IS NULL)
    OR (entry_type='REFUND' AND refund_id IS NOT NULL AND payment_id IS NOT NULL)
  ),
  CONSTRAINT chk_account_ledger_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Append-only financial ledger';

CREATE TABLE resource_work_schedules (
  work_schedule_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  resource_id BIGINT UNSIGNED NOT NULL,
  schedule_date DATE NOT NULL,
  start_time TIME NOT NULL,
  end_time TIME NOT NULL,
  capacity INT UNSIGNED NOT NULL DEFAULT 1,
  status VARCHAR(24) NOT NULL DEFAULT 'AVAILABLE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (work_schedule_id),
  UNIQUE KEY uk_work_schedules_project_id (project_id, work_schedule_id),
  UNIQUE KEY uk_work_schedules_resource_time (project_id, resource_id, schedule_date, start_time, end_time),
  CONSTRAINT fk_work_schedules_resource FOREIGN KEY (project_id, resource_id)
    REFERENCES resources(project_id, resource_id) ON DELETE RESTRICT,
  CONSTRAINT chk_work_schedules_time CHECK (end_time > start_time),
  CONSTRAINT chk_work_schedules_capacity CHECK (capacity > 0),
  CONSTRAINT chk_work_schedules_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE consent_templates (
  consent_template_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  template_code VARCHAR(64) NOT NULL,
  template_name VARCHAR(200) NOT NULL,
  template_revision INT UNSIGNED NOT NULL,
  file_id BIGINT NOT NULL COMMENT 'External platform file identifier; intentionally no foreign key',
  file_sha256 CHAR(64) NOT NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (consent_template_id),
  UNIQUE KEY uk_consent_templates_project_id (project_id, consent_template_id),
  UNIQUE KEY uk_consent_templates_revision (project_id, template_code, template_revision),
  CONSTRAINT chk_consent_templates_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE consent_signatures (
  consent_signature_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  consent_template_id BIGINT UNSIGNED NOT NULL,
  customer_id BIGINT UNSIGNED NOT NULL,
  treatment_record_id BIGINT UNSIGNED NULL,
  file_id BIGINT NOT NULL COMMENT 'External platform signed consent file identifier; intentionally no foreign key',
  file_sha256 CHAR(64) NOT NULL,
  signer_user_id BIGINT NOT NULL DEFAULT 0,
  signer_name VARCHAR(100) NOT NULL,
  signer_role VARCHAR(40) NOT NULL,
  signature_method VARCHAR(40) NOT NULL,
  signature_digest CHAR(64) NOT NULL,
  signed_content_hash CHAR(64) NOT NULL,
  signer_ip VARCHAR(64) NOT NULL,
  user_agent VARCHAR(500) NOT NULL,
  signed_at DATETIME(6) NOT NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'VALID',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (consent_signature_id),
  UNIQUE KEY uk_consent_signatures_project_id (project_id, consent_signature_id),
  UNIQUE KEY uk_consent_signatures_digest (project_id, consent_template_id, customer_id, signature_digest),
  CONSTRAINT fk_consent_signatures_template FOREIGN KEY (project_id, consent_template_id)
    REFERENCES consent_templates(project_id, consent_template_id) ON DELETE RESTRICT,
  CONSTRAINT fk_consent_signatures_customer FOREIGN KEY (project_id, customer_id)
    REFERENCES customers(project_id, customer_id) ON DELETE RESTRICT,
  CONSTRAINT fk_consent_signatures_treatment FOREIGN KEY (project_id, treatment_record_id)
    REFERENCES treatment_records(project_id, treatment_record_id) ON DELETE RESTRICT,
  CONSTRAINT chk_consent_signatures_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE daily_closure_reopen_requests (
  reopen_request_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  daily_closure_id BIGINT UNSIGNED NOT NULL,
  reason VARCHAR(1000) NOT NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'PENDING',
  requested_by BIGINT NOT NULL,
  requested_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  approved_by BIGINT NOT NULL DEFAULT 0,
  approved_at DATETIME(6) NULL,
  approval_reason VARCHAR(1000) NOT NULL DEFAULT '',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  PRIMARY KEY (reopen_request_id),
  UNIQUE KEY uk_reopen_requests_project_id (project_id, reopen_request_id),
  KEY idx_reopen_requests_closure (project_id, daily_closure_id, status),
  CONSTRAINT fk_reopen_requests_closure FOREIGN KEY (project_id, daily_closure_id)
    REFERENCES daily_closures(project_id, daily_closure_id) ON DELETE RESTRICT,
  CONSTRAINT chk_reopen_requests_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE import_jobs
  ADD COLUMN commit_idempotency_key VARCHAR(128) NULL AFTER idempotency_key,
  ADD COLUMN commit_request_hash CHAR(64) NULL AFTER commit_idempotency_key,
  ADD COLUMN previewed_at DATETIME(6) NULL AFTER error_summary,
  ADD COLUMN committed_at DATETIME(6) NULL AFTER previewed_at,
  ADD UNIQUE KEY uk_import_jobs_commit_idempotency (project_id, commit_idempotency_key);

CREATE TABLE import_job_rows (
  import_job_row_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  import_job_id BIGINT UNSIGNED NOT NULL,
  `row_number` BIGINT UNSIGNED NOT NULL,
  raw_json JSON NOT NULL,
  validation_status VARCHAR(24) NOT NULL,
  error_code VARCHAR(64) NOT NULL DEFAULT '',
  error_message VARCHAR(1000) NOT NULL DEFAULT '',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (import_job_row_id),
  UNIQUE KEY uk_import_job_rows_project_id (project_id, import_job_row_id),
  UNIQUE KEY uk_import_job_rows_number (project_id, import_job_id, `row_number`),
  KEY idx_import_job_rows_status (project_id, import_job_id, validation_status),
  CONSTRAINT fk_import_job_rows_job FOREIGN KEY (project_id, import_job_id)
    REFERENCES import_jobs(project_id, import_job_id) ON DELETE CASCADE,
  CONSTRAINT chk_import_job_rows_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS import_job_rows;
ALTER TABLE import_jobs
  DROP INDEX uk_import_jobs_commit_idempotency,
  DROP COLUMN committed_at,
  DROP COLUMN previewed_at,
  DROP COLUMN commit_request_hash,
  DROP COLUMN commit_idempotency_key;
DROP TABLE IF EXISTS daily_closure_reopen_requests;
DROP TABLE IF EXISTS consent_signatures;
DROP TABLE IF EXISTS consent_templates;
DROP TABLE IF EXISTS resource_work_schedules;
DROP TABLE IF EXISTS account_ledger;
DROP TABLE IF EXISTS customer_packages;
ALTER TABLE treatment_plans
  DROP FOREIGN KEY fk_treatment_plans_consultation,
  DROP INDEX idx_treatment_plans_consultation,
  DROP COLUMN consultation_id;
DROP TABLE IF EXISTS consultations;
