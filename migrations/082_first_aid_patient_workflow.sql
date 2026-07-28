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
  CONSTRAINT fk_first_aid_patient_project
    FOREIGN KEY (project_id) REFERENCES projects(project_id) ON DELETE CASCADE,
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
  CONSTRAINT fk_first_aid_encounter_project
    FOREIGN KEY (project_id) REFERENCES projects(project_id) ON DELETE CASCADE,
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

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT project.project_id, 0, '急救患者管理', 'first-aid/patients',
  'first-aid-patients', 'C', 'FIRST_AID_PATIENT',
  CONCAT(project.project_id, ':FIRST_AID_PATIENT:0000'),
  'User', 1105, '1', '0'
FROM projects project
WHERE project.system_id='first-aid-web' AND project.enabled=1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus existing
    WHERE existing.project_id=project.project_id
      AND existing.module_code='FIRST_AID_PATIENT'
  );

INSERT INTO role_menu_permissions(role_id, menu_id, permission_mask)
SELECT role.role_id, menu.menu_id, 127
FROM roles role
JOIN project_menus menu
  ON menu.project_id=role.project_id
 AND menu.module_code='FIRST_AID_PATIENT'
JOIN projects project
  ON project.project_id=menu.project_id
 AND project.system_id='first-aid-web'
WHERE role.is_admin=1 AND role.status='0'
ON DUPLICATE KEY UPDATE permission_mask=127;
