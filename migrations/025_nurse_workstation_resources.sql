CREATE TABLE IF NOT EXISTS nurse_workstation_records (
  record_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  record_type VARCHAR(40) NOT NULL,
  emg_seq BIGINT NOT NULL DEFAULT 0,
  patient_id BIGINT NOT NULL DEFAULT 0,
  visit_card VARCHAR(100) NOT NULL DEFAULT '',
  patient_name VARCHAR(150) NOT NULL DEFAULT '',
  business_no VARCHAR(100) NOT NULL DEFAULT '',
  occurred_at DATETIME NOT NULL,
  record_state VARCHAR(30) NOT NULL DEFAULT 'ACTIVE',
  fields JSON NOT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_nurse_record_project (record_id, project_id),
  KEY idx_nurse_record_resource_time (project_id, record_type, status, occurred_at, record_id),
  KEY idx_nurse_record_patient (project_id, emg_seq, record_type, status),
  KEY idx_nurse_record_visit_card (project_id, visit_card, record_type, status),
  KEY idx_nurse_record_business_no (project_id, record_type, business_no),
  KEY idx_nurse_record_department (project_id, department_id),
  KEY idx_nurse_record_owner (project_id, owner_user_id),
  CONSTRAINT fk_nurse_record_project FOREIGN KEY (project_id) REFERENCES projects(project_id) ON DELETE CASCADE,
  CONSTRAINT chk_nurse_record_resource CHECK (record_type IN (
    'orders', 'executions', 'charges', 'shifts', 'shift-templates',
    'inspections', 'consultations', 'handovers', 'documents', 'advice-groups'
  )),
  CONSTRAINT chk_nurse_record_state CHECK (record_state IN (
    'ACTIVE', 'PENDING', 'EXECUTED', 'SPLIT', 'CHARGED', 'VERIFIED', 'COMPLETED', 'CANCELLED'
  ))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
