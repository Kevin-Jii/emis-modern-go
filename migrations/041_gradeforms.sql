CREATE TABLE IF NOT EXISTS gradeform_records (
  record_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  form_type VARCHAR(24) NOT NULL,
  emg_seq BIGINT NOT NULL,
  fields JSON NOT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_gradeform_record_project (record_id, project_id),
  KEY idx_gradeform_patient_type (project_id, emg_seq, form_type, status, record_id),
  KEY idx_gradeform_department (project_id, department_id, status),
  KEY idx_gradeform_owner (project_id, owner_user_id, status),
  CONSTRAINT fk_gradeform_project FOREIGN KEY (project_id) REFERENCES projects(project_id) ON DELETE CASCADE,
  CONSTRAINT fk_gradeform_patient FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq) ON DELETE RESTRICT,
  CONSTRAINT chk_gradeform_type CHECK (form_type IN ('braden', 'rating', 'sys-assess')),
  CONSTRAINT chk_gradeform_status CHECK (status IN ('ACTIVE', 'DELETED')),
  CONSTRAINT chk_gradeform_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

UPDATE project_menus pm
SET pm.module_code = 'GRADEFORMS',
    pm.permission_code = CONCAT(pm.project_id, ':GRADEFORMS:0000'),
    pm.status = '0'
WHERE pm.path IN (
  'gradeforms',
  'gradeforms/rating-list',
  'gradeforms/braden-list',
  'gradeforms/sys-assess'
);
