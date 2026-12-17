-- Dynamic forms / 动态表单平台共享能力 independent database baseline
-- (emis_forms). Extracted verbatim from migrations/firstaid/001_baseline.sql
-- in dynamic-form platform step 1: table names are kept
-- (first_aid_dynamic_forms / first_aid_dynamic_form_records) so existing
-- rows can be copied table-for-table from emis_firstaid without renaming.
-- project_id / created_by / updated_by are stable external platform IDs
-- with intentionally no cross-database foreign keys.

-- +goose Up

CREATE TABLE IF NOT EXISTS audit_logs (
  log_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT NULL,
  username VARCHAR(64) NULL,
  module VARCHAR(100) NOT NULL,
  action VARCHAR(100) NOT NULL,
  method VARCHAR(10) NOT NULL,
  path VARCHAR(500) NOT NULL,
  ip VARCHAR(64) NULL,
  detail JSON NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_audit_logs_create_time (create_time)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS first_aid_dynamic_forms (
  form_id VARCHAR(64) NOT NULL,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; no foreign key',
  form_code VARCHAR(64) NOT NULL,
  form_name VARCHAR(120) NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'draft',
  definition_json LONGTEXT NOT NULL,
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; no foreign key',
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (form_id),
  UNIQUE KEY uk_first_aid_form_code (form_code),
  KEY idx_first_aid_form_owner_project (project_id),
  KEY idx_first_aid_form_status (status, update_time),
  CONSTRAINT chk_first_aid_form_status CHECK (status IN ('draft', 'published', 'archived')),
  CONSTRAINT chk_first_aid_form_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS first_aid_dynamic_form_records (
  record_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; no foreign key',
  form_id VARCHAR(64) NOT NULL,
  form_code VARCHAR(64) NOT NULL,
  subject_type VARCHAR(32) NOT NULL,
  subject_id VARCHAR(128) NOT NULL,
  values_json LONGTEXT NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; no foreign key',
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  KEY idx_first_aid_record_subject (project_id, subject_type, subject_id, form_code, update_time),
  KEY idx_first_aid_record_form (project_id, form_id, status, update_time),
  KEY idx_first_aid_record_global_form (form_id, status, update_time),
  CONSTRAINT fk_first_aid_record_global_form FOREIGN KEY (form_id) REFERENCES first_aid_dynamic_forms(form_id) ON DELETE RESTRICT,
  CONSTRAINT chk_first_aid_record_status CHECK (status IN ('DRAFT', 'FINAL', 'VOID')),
  CONSTRAINT chk_first_aid_record_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- +goose Down

DROP TABLE IF EXISTS first_aid_dynamic_form_records;
DROP TABLE IF EXISTS first_aid_dynamic_forms;
DROP TABLE IF EXISTS audit_logs;
