CREATE TABLE IF NOT EXISTS first_aid_dynamic_forms (
  form_id VARCHAR(64) NOT NULL,
  project_id BIGINT NOT NULL,
  form_code VARCHAR(64) NOT NULL,
  form_name VARCHAR(120) NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'draft',
  definition_json LONGTEXT NOT NULL,
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (project_id, form_id),
  UNIQUE KEY uk_first_aid_form_project_code (project_id, form_code),
  KEY idx_first_aid_form_project_status (project_id, status, update_time),
  CONSTRAINT fk_first_aid_form_project FOREIGN KEY (project_id) REFERENCES projects(project_id) ON DELETE CASCADE,
  CONSTRAINT chk_first_aid_form_status CHECK (status IN ('draft', 'published', 'archived')),
  CONSTRAINT chk_first_aid_form_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS first_aid_dynamic_form_records (
  record_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  form_id VARCHAR(64) NOT NULL,
  form_code VARCHAR(64) NOT NULL,
  subject_type VARCHAR(32) NOT NULL,
  subject_id VARCHAR(128) NOT NULL,
  values_json LONGTEXT NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  KEY idx_first_aid_record_subject (project_id, subject_type, subject_id, form_code, update_time),
  KEY idx_first_aid_record_form (project_id, form_id, status, update_time),
  CONSTRAINT fk_first_aid_record_form FOREIGN KEY (project_id, form_id)
    REFERENCES first_aid_dynamic_forms(project_id, form_id) ON DELETE RESTRICT,
  CONSTRAINT chk_first_aid_record_status CHECK (status IN ('DRAFT', 'FINAL', 'VOID')),
  CONSTRAINT chk_first_aid_record_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO project_menus (
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT project.project_id, 0, seed.menu_name, seed.path, seed.component, 'C',
  seed.module_code, CONCAT(project.project_id, ':', seed.module_code, ':0000'),
  seed.icon, seed.order_num, '0', '0'
FROM projects project
JOIN (
  SELECT '急救中心工作台' AS menu_name, 'first-aid/dashboard' AS path,
    'first-aid-dashboard' AS component, 'FIRST_AID_APP' AS module_code,
    'Monitor' AS icon, 1100 AS order_num
  UNION ALL SELECT '急救动态表单', 'first-aid/dynamic-forms',
    'first-aid-dynamic-forms', 'FIRST_AID_FORM_DESIGN', 'Memo', 1110
  UNION ALL SELECT '急救表单记录', 'first-aid/dynamic-form-records',
    'first-aid-dynamic-form-records', 'FIRST_AID_FORM_RECORD', 'Tickets', 1120
) seed ON 1=1
WHERE project.enabled=1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus existing
    WHERE existing.project_id=project.project_id
      AND existing.module_code=seed.module_code
  );

INSERT INTO role_menu_permissions (role_id, menu_id, permission_mask)
SELECT role.role_id, menu.menu_id, 127
FROM roles role
JOIN project_menus menu
  ON menu.project_id=role.project_id
 AND menu.module_code IN ('FIRST_AID_APP', 'FIRST_AID_FORM_DESIGN', 'FIRST_AID_FORM_RECORD')
WHERE role.is_admin=1 AND role.status='0'
ON DUPLICATE KEY UPDATE permission_mask=127;
