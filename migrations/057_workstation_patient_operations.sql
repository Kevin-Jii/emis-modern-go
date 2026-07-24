-- Patient-list operations shared by the doctor and nurse workstations.
-- Existing clinical resources stay in their owning tables. This migration
-- adds only patient lifecycle metadata and the two resources that did not
-- previously have durable storage.

ALTER TABLE patients
  ADD COLUMN version BIGINT NOT NULL DEFAULT 1 AFTER owner_user_id,
  ADD COLUMN signed_by_user_id BIGINT NOT NULL DEFAULT 0 AFTER version,
  ADD COLUMN signed_at DATETIME NULL AFTER signed_by_user_id,
  ADD COLUMN deleted_by_user_id BIGINT NOT NULL DEFAULT 0 AFTER signed_at,
  ADD COLUMN deleted_at DATETIME NULL AFTER deleted_by_user_id,
  ADD KEY idx_patients_project_active (project_id, deleted_at, emg_dat),
  ADD CONSTRAINT chk_patients_version CHECK (version > 0);

CREATE TABLE IF NOT EXISTS patient_health_education_records (
  education_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  emg_seq BIGINT NOT NULL,
  education_at DATETIME NOT NULL,
  education_content VARCHAR(2000) NOT NULL,
  education_item VARCHAR(2000) NOT NULL DEFAULT '',
  education_object VARCHAR(500) NOT NULL,
  education_timing VARCHAR(500) NOT NULL,
  education_method VARCHAR(500) NOT NULL,
  education_result VARCHAR(500) NOT NULL,
  remark VARCHAR(2000) NOT NULL DEFAULT '',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_patient_health_education_project (education_id, project_id),
  KEY idx_patient_health_education_patient (project_id, emg_seq, status, education_at, education_id),
  KEY idx_patient_health_education_department (project_id, department_id, status),
  KEY idx_patient_health_education_owner (project_id, owner_user_id, status),
  CONSTRAINT fk_patient_health_education_patient
    FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq) ON DELETE RESTRICT,
  CONSTRAINT chk_patient_health_education_status CHECK (status IN ('ACTIVE', 'DELETED')),
  CONSTRAINT chk_patient_health_education_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS patient_print_jobs (
  print_job_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  emg_seq BIGINT NOT NULL,
  print_type VARCHAR(32) NOT NULL,
  payload JSON NOT NULL,
  requested_by_user_id BIGINT NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'READY',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_patient_print_job_project (print_job_id, project_id),
  KEY idx_patient_print_job_patient (project_id, emg_seq, print_type, create_time),
  KEY idx_patient_print_job_requester (requested_by_user_id, create_time),
  CONSTRAINT fk_patient_print_job_patient
    FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq) ON DELETE RESTRICT,
  CONSTRAINT fk_patient_print_job_requester
    FOREIGN KEY (requested_by_user_id) REFERENCES users(user_id) ON DELETE RESTRICT,
  CONSTRAINT chk_patient_print_job_type CHECK (print_type IN ('WRISTBAND', 'MEDICAL_ORDER')),
  CONSTRAINT chk_patient_print_job_status CHECK (status IN ('READY', 'PRINTED', 'FAILED', 'CANCELLED')),
  CONSTRAINT chk_patient_print_job_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
