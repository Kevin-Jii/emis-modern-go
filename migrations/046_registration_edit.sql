CREATE TABLE IF NOT EXISTS registration_edit_details (
  project_id BIGINT NOT NULL,
  emg_seq BIGINT NOT NULL,
  fields JSON NOT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (project_id, emg_seq),
  KEY idx_registration_edit_department (project_id, department_id),
  KEY idx_registration_edit_owner (project_id, owner_user_id),
  CONSTRAINT fk_registration_edit_patient FOREIGN KEY (project_id, emg_seq)
    REFERENCES patients(project_id, emg_seq) ON DELETE CASCADE,
  CONSTRAINT chk_registration_edit_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO registration_edit_details (
  project_id, emg_seq, fields, department_id, owner_user_id
)
SELECT p.project_id, p.emg_seq, JSON_OBJECT(), p.department_id, p.owner_user_id
FROM patients p
ON DUPLICATE KEY UPDATE
  department_id = VALUES(department_id),
  owner_user_id = VALUES(owner_user_id);

CREATE TABLE IF NOT EXISTS registration_outcomes (
  sql_seq BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  emg_seq BIGINT NOT NULL,
  outcome_at DATETIME NOT NULL,
  status_code VARCHAR(32) NOT NULL DEFAULT '',
  department_code VARCHAR(100) NOT NULL DEFAULT '',
  bed_number VARCHAR(100) NOT NULL DEFAULT '',
  inpatient_number VARCHAR(100) NOT NULL DEFAULT '',
  description VARCHAR(500) NOT NULL DEFAULT '',
  nurse_user_id BIGINT NOT NULL DEFAULT 0,
  nurse_name VARCHAR(120) NOT NULL DEFAULT '',
  outcome_remark VARCHAR(1000) NOT NULL DEFAULT '',
  remark VARCHAR(1000) NOT NULL DEFAULT '',
  fields JSON NOT NULL,
  source_key VARCHAR(100) NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_registration_outcome_source (project_id, emg_seq, source_key),
  KEY idx_registration_outcome_patient (project_id, emg_seq, status, outcome_at, sql_seq),
  KEY idx_registration_outcome_department (project_id, department_id, status),
  KEY idx_registration_outcome_owner (project_id, owner_user_id, status),
  CONSTRAINT fk_registration_outcome_patient FOREIGN KEY (project_id, emg_seq)
    REFERENCES patients(project_id, emg_seq) ON DELETE CASCADE,
  CONSTRAINT chk_registration_outcome_status CHECK (status IN ('ACTIVE', 'DELETED')),
  CONSTRAINT chk_registration_outcome_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO registration_outcomes (
  project_id, emg_seq, outcome_at, status_code, department_code, bed_number,
  inpatient_number, description, nurse_name, fields, source_key,
  department_id, owner_user_id
)
SELECT
  p.project_id,
  p.emg_seq,
  STR_TO_DATE(p.sql_dat, '%Y-%m-%d %H:%i:%s'),
  p.cst_dsp_cod,
  p.emg_fk_code,
  COALESCE(NULLIF(p.emg_bed, ''), NULLIF(p.lq_bed_nam, ''), NULLIF(p.lg_bed_nam, ''), NULLIF(p.fss_bed_nam, ''), ''),
  p.sql_inpatient_num,
  p.cst_dsp_cod_name_new,
  p.pre_usr_nam,
  JSON_OBJECT(),
  'PATIENT_CURRENT',
  p.department_id,
  p.owner_user_id
FROM patients p
WHERE STR_TO_DATE(p.sql_dat, '%Y-%m-%d %H:%i:%s') IS NOT NULL
ON DUPLICATE KEY UPDATE
  department_id = VALUES(department_id),
  owner_user_id = VALUES(owner_user_id);

UPDATE project_menus pm
SET pm.module_code = 'REGISTRATION_EDIT',
    pm.permission_code = CONCAT(pm.project_id, ':REGISTRATION_EDIT:0000'),
    pm.status = '0'
WHERE pm.path = 'registration-edit/records'
   OR pm.component = 'views/menu-register-edit/index.vue';
