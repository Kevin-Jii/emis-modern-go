-- Health-education catalog used by the workstation patient education form.
-- The column names mirror the existing EMIS contract so hospitals can import
-- their maintained itemno/parentno hierarchy without remapping clinical data.
-- Education object/timing/content/method/result options continue to come from
-- project_dictionary_items type codes JYDX, JYSJ, JYNR, JYFF, and JYXG.

CREATE TABLE IF NOT EXISTS patient_health_education_items (
  item_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  item_no VARCHAR(64) NOT NULL,
  parent_no VARCHAR(64) NOT NULL DEFAULT '00100',
  item_name VARCHAR(255) NOT NULL,
  spell_code VARCHAR(100) NOT NULL DEFAULT '',
  enable_state TINYINT NOT NULL DEFAULT 1,
  show_order INT NOT NULL DEFAULT 0,
  content VARCHAR(4000) NOT NULL DEFAULT '',
  remark VARCHAR(2000) NOT NULL DEFAULT '',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_patient_health_education_item (project_id, item_no),
  KEY idx_patient_health_education_parent (project_id, parent_no, enable_state, show_order, item_no),
  KEY idx_patient_health_education_item_department (project_id, department_id),
  KEY idx_patient_health_education_item_owner (project_id, owner_user_id),
  CONSTRAINT fk_patient_health_education_item_project
    FOREIGN KEY (project_id) REFERENCES projects(project_id) ON DELETE CASCADE,
  CONSTRAINT chk_patient_health_education_item_state CHECK (enable_state IN (0, 1, 3)),
  CONSTRAINT chk_patient_health_education_item_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
