-- First aid / 院前急救 independent database baseline.
-- This baseline captures the fully evolved schema of service-owned
-- tables after historical shared-database migrations. Identifiers such
-- as project_id, user_id, department_id and role_id are stored as
-- stable external IDs and intentionally have no cross-database foreign keys.
-- Platform-owned tables and menu/permission seeds stay in the platform
-- migration directory. Configuration backfills that selected from
-- projects or patients are omitted; use cmd/split-shared-db to copy
-- existing business rows out of a shared database.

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

CREATE TABLE IF NOT EXISTS first_aid_patients (
  patient_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  mpi_patient_id VARCHAR(100) NULL,
  medical_record_no VARCHAR(100) NOT NULL DEFAULT '',
  patient_name VARCHAR(100) NOT NULL,
  gender VARCHAR(20) NOT NULL DEFAULT '',
  birth_date DATE NULL,
  identity_number VARCHAR(100) NOT NULL DEFAULT '',
  phone VARCHAR(50) NOT NULL DEFAULT '',
  address VARCHAR(500) NOT NULL DEFAULT '',
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  deleted_at DATETIME NULL,
  UNIQUE KEY uk_first_aid_patient_mpi (project_id, mpi_patient_id),
  KEY idx_first_aid_patient_name (project_id, patient_name),
  KEY idx_first_aid_patient_medical_record (project_id, medical_record_no),
  CONSTRAINT chk_first_aid_patient_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS first_aid_encounters (
  encounter_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  patient_id BIGINT NOT NULL,
  center_type VARCHAR(20) NOT NULL,
  legacy_emg_seq VARCHAR(64) NULL,
  visit_no VARCHAR(100) NOT NULL DEFAULT '',
  arrived_at DATETIME NOT NULL,
  diagnosis VARCHAR(1000) NOT NULL DEFAULT '',
  status VARCHAR(24) NOT NULL DEFAULT 'REGISTERED',
  remark VARCHAR(1000) NOT NULL DEFAULT '',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  deleted_at DATETIME NULL,
  UNIQUE KEY uk_first_aid_encounter_legacy (project_id, center_type, legacy_emg_seq),
  KEY idx_first_aid_encounter_center_time (project_id, center_type, arrived_at),
  KEY idx_first_aid_encounter_center_status (project_id, center_type, status, arrived_at),
  KEY idx_first_aid_encounter_patient (project_id, patient_id, arrived_at),
  KEY idx_first_aid_encounter_visit (project_id, visit_no),
  KEY idx_first_aid_encounter_department (project_id, department_id),
  KEY idx_first_aid_encounter_owner (project_id, owner_user_id),
  CONSTRAINT fk_first_aid_encounter_patient
    FOREIGN KEY (patient_id) REFERENCES first_aid_patients(patient_id) ON DELETE RESTRICT,
  CONSTRAINT chk_first_aid_encounter_center
    CHECK (center_type IN ('chest-pain', 'stroke', 'trauma')),
  CONSTRAINT chk_first_aid_encounter_status
    CHECK (status IN ('REGISTERED', 'IN_TREATMENT', 'COMPLETED', 'ARCHIVED')),
  CONSTRAINT chk_first_aid_encounter_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS first_aid_encounter_events (
  event_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  encounter_id BIGINT NOT NULL,
  event_type VARCHAR(40) NOT NULL,
  from_status VARCHAR(24) NOT NULL DEFAULT '',
  to_status VARCHAR(24) NOT NULL DEFAULT '',
  note VARCHAR(1000) NOT NULL DEFAULT '',
  actor_id BIGINT NOT NULL DEFAULT 0,
  actor_name VARCHAR(100) NOT NULL DEFAULT '',
  occurred_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_first_aid_encounter_event_time (encounter_id, occurred_at, event_id),
  CONSTRAINT fk_first_aid_encounter_event
    FOREIGN KEY (encounter_id) REFERENCES first_aid_encounters(encounter_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- +goose Down

DROP TABLE IF EXISTS first_aid_encounter_events;
DROP TABLE IF EXISTS first_aid_encounters;
DROP TABLE IF EXISTS first_aid_patients;
DROP TABLE IF EXISTS first_aid_dynamic_form_records;
DROP TABLE IF EXISTS first_aid_dynamic_forms;
DROP TABLE IF EXISTS audit_logs;
