CREATE TABLE IF NOT EXISTS departments (
  dept_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL DEFAULT 0,
  parent_id BIGINT NOT NULL DEFAULT 0,
  dept_name VARCHAR(100) NOT NULL,
  dept_code VARCHAR(128) NULL,
  order_num INT NOT NULL DEFAULT 0,
  status CHAR(1) NOT NULL DEFAULT '0',
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_departments_project_name_parent (project_id, parent_id, dept_name),
  UNIQUE KEY uk_departments_code (dept_code),
  KEY idx_departments_project_id (project_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS users (
  user_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_name VARCHAR(64) NOT NULL,
  employee_no VARCHAR(64) NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  nick_name VARCHAR(100) NOT NULL,
  real_name VARCHAR(100) NOT NULL,
  dept_id BIGINT NULL,
  phonenumber VARCHAR(32) NULL,
  email VARCHAR(128) NULL,
  avatar VARCHAR(500) NULL,
  sex CHAR(1) NOT NULL DEFAULT '0',
  status CHAR(1) NOT NULL DEFAULT '0',
  hospital_code VARCHAR(32) NULL,
  hospital_rdn VARCHAR(128) NULL,
  hospital_name VARCHAR(128) NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_users_user_name (user_name),
  UNIQUE KEY uk_users_employee_no (employee_no),
  KEY idx_users_dept_id (dept_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS roles (
  role_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL DEFAULT 0,
  parent_role_id BIGINT NOT NULL DEFAULT 0,
  role_name VARCHAR(100) NOT NULL,
  role_key VARCHAR(100) NOT NULL,
  is_admin TINYINT(1) NOT NULL DEFAULT 0,
  role_level INT NOT NULL DEFAULT 0,
  can_delegate TINYINT(1) NOT NULL DEFAULT 0,
  data_scope VARCHAR(32) NOT NULL DEFAULT 'DEPARTMENT',
  valid_from DATETIME NULL,
  valid_until DATETIME NULL,
  status CHAR(1) NOT NULL DEFAULT '0',
  remark VARCHAR(500) NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_roles_project_role_key (project_id, role_key),
  KEY idx_roles_project_id (project_id),
  KEY idx_roles_parent_role_id (parent_role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS user_roles (
  user_id BIGINT NOT NULL,
  role_id BIGINT NOT NULL,
  valid_from DATETIME NULL,
  valid_until DATETIME NULL,
  PRIMARY KEY (user_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS campuses (
  campus_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  code VARCHAR(100) NOT NULL,
  name VARCHAR(150) NOT NULL,
  description VARCHAR(500) NULL,
  enabled TINYINT(1) NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_campuses_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS projects (
  project_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  code VARCHAR(100) NOT NULL,
  name VARCHAR(150) NOT NULL,
  description VARCHAR(500) NULL,
  base_url VARCHAR(500) NULL,
  system_id VARCHAR(100) NOT NULL,
  enabled TINYINT(1) NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_projects_code (code),
  UNIQUE KEY uk_projects_system_id (system_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS campus_projects (
  campus_id BIGINT NOT NULL,
  project_id BIGINT NOT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (campus_id, project_id),
  KEY idx_campus_projects_project_id (project_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS patients (
  patient_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  emg_seq BIGINT NOT NULL,
  bingrenid VARCHAR(100) NOT NULL DEFAULT '',
  vst_cad VARCHAR(100) NOT NULL DEFAULT '',
  mzh VARCHAR(100) NOT NULL DEFAULT '',
  binganhao VARCHAR(100) NOT NULL DEFAULT '',
  sql_inpatient_num VARCHAR(100) NOT NULL DEFAULT '',
  cst_nam VARCHAR(100) NOT NULL DEFAULT '',
  cst_sex_cod VARCHAR(32) NOT NULL DEFAULT '',
  cst_sex_cod_name VARCHAR(32) NOT NULL DEFAULT '',
  id_nbr VARCHAR(100) NOT NULL DEFAULT '',
  phe_nbr VARCHAR(64) NOT NULL DEFAULT '',
  cst_adr VARCHAR(255) NOT NULL DEFAULT '',
  bth_dat VARCHAR(32) NOT NULL DEFAULT '',
  cst_age VARCHAR(32) NOT NULL DEFAULT '',
  cst_age_cod VARCHAR(32) NOT NULL DEFAULT '',
  cst_age_code_nam VARCHAR(32) NOT NULL DEFAULT '',
  emg_dat VARCHAR(32) NOT NULL DEFAULT '',
  emg_dep_cod VARCHAR(32) NOT NULL DEFAULT '',
  emg_dep_cod_name VARCHAR(100) NOT NULL DEFAULT '',
  emg_are_cod_name VARCHAR(100) NOT NULL DEFAULT '',
  emg_fk_code VARCHAR(32) NOT NULL DEFAULT '',
  emg_fk_cod_name VARCHAR(100) NOT NULL DEFAULT '',
  pre_dgn_cod TEXT,
  his_ys_zd TEXT,
  cst_dsp_cod VARCHAR(32) NOT NULL DEFAULT '',
  cst_dsp_cod_name VARCHAR(100) NOT NULL DEFAULT '',
  cst_dsp_cod_name_new VARCHAR(100) NOT NULL DEFAULT '',
  cst_hzqx VARCHAR(32) NOT NULL DEFAULT '',
  cst_hzqx_name VARCHAR(100) NOT NULL DEFAULT '',
  classification VARCHAR(32) NOT NULL DEFAULT '',
  classification_name VARCHAR(100) NOT NULL DEFAULT '',
  arv_chl_cod VARCHAR(32) NOT NULL DEFAULT '',
  arv_chl_cod_name VARCHAR(100) NOT NULL DEFAULT '',
  grn_chl VARCHAR(32) NOT NULL DEFAULT '',
  grn_chl_name VARCHAR(100) NOT NULL DEFAULT '',
  hl_num VARCHAR(32) NOT NULL DEFAULT '',
  ws_num VARCHAR(32) NOT NULL DEFAULT '',
  rq_date VARCHAR(32) NOT NULL DEFAULT '',
  rg_date VARCHAR(32) NOT NULL DEFAULT '',
  sql_dat VARCHAR(32) NOT NULL DEFAULT '',
  hzqx_dat VARCHAR(32) NOT NULL DEFAULT '',
  jhsj VARCHAR(32) NOT NULL DEFAULT '',
  jzsj VARCHAR(32) NOT NULL DEFAULT '',
  doc_dat VARCHAR(32) NOT NULL DEFAULT '',
  rcsj VARCHAR(32) NOT NULL DEFAULT '',
  lg_zlsj_str VARCHAR(64) NOT NULL DEFAULT '',
  lq_zlsj_str VARCHAR(64) NOT NULL DEFAULT '',
  lq_bed_nam VARCHAR(64) NOT NULL DEFAULT '',
  fss_bed_nam VARCHAR(64) NOT NULL DEFAULT '',
  lg_bed_nam VARCHAR(64) NOT NULL DEFAULT '',
  frlg_bed_nam VARCHAR(64) NOT NULL DEFAULT '',
  cy_bed VARCHAR(64) NOT NULL DEFAULT '',
  bed_num VARCHAR(64) NOT NULL DEFAULT '',
  emg_bed VARCHAR(64) NOT NULL DEFAULT '',
  pre_usr_nam VARCHAR(100) NOT NULL DEFAULT '',
  doctor_name VARCHAR(100) NOT NULL DEFAULT '',
  mod_usr_nam VARCHAR(100) NOT NULL DEFAULT '',
  shenqianr_name VARCHAR(100) NOT NULL DEFAULT '',
  shenqian_status VARCHAR(32) NOT NULL DEFAULT '',
  sz_status VARCHAR(32) NOT NULL DEFAULT '',
  no_write_ws VARCHAR(32) NOT NULL DEFAULT '',
  lssy_flag VARCHAR(32) NOT NULL DEFAULT '',
  new_emis_flag VARCHAR(32) NOT NULL DEFAULT '',
  state VARCHAR(32) NOT NULL DEFAULT '',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_patients_project_emg_seq (project_id, emg_seq),
  KEY idx_patients_project_emg_date (project_id, emg_dat),
  KEY idx_patients_project_name (project_id, cst_nam),
  KEY idx_patients_project_card (project_id, vst_cad),
  KEY idx_patients_project_department (project_id, department_id),
  KEY idx_patients_project_owner (project_id, owner_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

UPDATE IGNORE campuses SET code = '00000001' WHERE code = 'DEMO-CAMPUS';

INSERT INTO campuses(code, name, description, enabled)
VALUES ('00000001', '示例院区', '用于承接已有示例项目的默认院区', 1)
ON DUPLICATE KEY UPDATE name = VALUES(name), enabled = 1;

-- 清库重建种子前置：项目必须在后续菜单/应用种子迁移（003 起按
-- system_id 匹配 projects）之前存在，否则空库跑迁移时种子全部
-- 匹配不到项目、静默插入 0 行。运行时 Store.Seed 只补管理员用户，
-- 项目插入走 ON DUPLICATE KEY 与此处及 077 幂等共存。
INSERT INTO projects(code, name, description, base_url, system_id, enabled)
VALUES
  ('emis-unified', '急诊综合系统', '急诊业务平台', 'http://127.0.0.1:9522', '2001705', 1),
  ('manager', '项目管理平台', '项目管理与配置平台', 'http://127.0.0.1:9527', 'manager', 1),
  ('first-aid', '急救中心', '急救专病与患者协同管理平台', 'http://127.0.0.1:8711', 'first-aid-web', 1),
  ('dynamic-form', '动态表单平台', '跨业务项目复用的动态表单设计与运行平台', 'http://127.0.0.1:8712', 'dynamic-form-web', 1)
ON DUPLICATE KEY UPDATE code = VALUES(code);

-- 平台管理员角色前置种入，Seed 建 admin 用户时按 role_key 复用，
-- 后续迁移的角色-菜单授权种子也能匹配到管理员角色。
INSERT INTO roles(project_id, role_name, role_key, is_admin, can_delegate, data_scope, status, remark)
VALUES (0, '平台管理员', 'admin', 1, 1, 'ALL', '0', '统一身份认证平台管理员')
ON DUPLICATE KEY UPDATE role_name = VALUES(role_name), is_admin = 1,
  can_delegate = 1, data_scope = 'ALL', status = '0';

INSERT IGNORE INTO campus_projects(campus_id, project_id)
SELECT c.campus_id, p.project_id
FROM campuses c
JOIN projects p ON p.system_id IN ('2001705', 'manager', 'first-aid-web', 'dynamic-form-web')
WHERE c.code = '00000001';

CREATE TABLE IF NOT EXISTS project_menus (
  menu_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  parent_id BIGINT NOT NULL DEFAULT 0,
  menu_name VARCHAR(150) NOT NULL,
  path VARCHAR(255) NOT NULL,
  component VARCHAR(255) NULL,
  menu_type CHAR(1) NOT NULL DEFAULT 'C',
  module_code VARCHAR(64) NULL,
  custom_action VARCHAR(64) NULL,
  permission_code VARCHAR(255) NULL,
  icon VARCHAR(100) NULL,
  order_num INT NOT NULL DEFAULT 0,
  visible CHAR(1) NOT NULL DEFAULT '0',
  status CHAR(1) NOT NULL DEFAULT '0',
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  KEY idx_project_menus_project_id (project_id),
  KEY idx_project_menus_parent_id (parent_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS platform_menus (
  menu_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  group_key VARCHAR(64) NOT NULL,
  group_name VARCHAR(100) NOT NULL,
  group_order INT NOT NULL DEFAULT 0,
  menu_name VARCHAR(150) NOT NULL,
  path VARCHAR(255) NOT NULL,
  permission_code VARCHAR(255) NULL,
  icon VARCHAR(100) NULL,
  order_num INT NOT NULL DEFAULT 0,
  visible CHAR(1) NOT NULL DEFAULT '0',
  status CHAR(1) NOT NULL DEFAULT '0',
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_platform_menus_group_name (group_key, menu_name),
  KEY idx_platform_menus_group_order (group_order, order_num, menu_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

UPDATE platform_menus
SET menu_name = '项目管理', permission_code = 'system:projects:read', icon = 'LayoutGrid'
WHERE path = '/projects';

INSERT INTO platform_menus (group_key, group_name, group_order, menu_name, path, permission_code, icon, order_num)
VALUES
  ('assets', '项目资产', 10, '院区配置', '/campuses', 'system:campuses:read', 'Building2', 10),
  ('assets', '项目资产', 10, '项目管理', '/projects', 'system:projects:read', 'LayoutGrid', 20),
  ('assets', '项目资产', 10, '菜单管理', '/project-menus', 'system:project-menus:read', 'ListTree', 30),
  ('governance', '权限治理', 20, '用户与工号', '/users', 'system:users:read', 'Users', 10),
  ('governance', '权限治理', 20, '角色权限', '/roles', 'project:roles:read', 'ShieldCheck', 20),
  ('governance', '权限治理', 20, '部门管理', '/departments', 'project:departments:read', 'Network', 30),
  ('settings', '系统设置', 30, '数据字典', '/dictionaries', 'system:dictionaries:read', 'BookOpen', 10),
  ('settings', '系统设置', 30, '文件管理', '/files', 'system:files:read', 'FolderOpen', 20),
  ('settings', '系统设置', 30, '配置管理', '/configs', 'system:configs:read', 'SlidersHorizontal', 30),
  ('settings', '系统设置', 30, '系统日志', '/logs', 'system:logs:read', 'ScrollText', 40)
ON DUPLICATE KEY UPDATE
  group_name = VALUES(group_name),
  group_order = VALUES(group_order),
  path = VALUES(path),
  permission_code = VALUES(permission_code),
  icon = VALUES(icon),
  order_num = VALUES(order_num),
  visible = '0',
  status = '0';

CREATE TABLE IF NOT EXISTS permissions (
  permission_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  permission_code VARCHAR(255) NOT NULL,
  description VARCHAR(255) NULL,
  UNIQUE KEY uk_permissions_code (permission_code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS role_permissions (
  role_id BIGINT NOT NULL,
  permission_id BIGINT NOT NULL,
  PRIMARY KEY (role_id, permission_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT IGNORE INTO permissions(permission_code, description)
SELECT
  CASE
    WHEN permission_code = 'system:campus-menus:read' THEN 'system:project-menus:read'
    WHEN permission_code = 'system:campus-menus:*' THEN 'system:project-menus:*'
    ELSE CONCAT('project:', SUBSTRING(permission_code, 8))
  END,
  description
FROM permissions
WHERE permission_code LIKE 'campus:%' OR permission_code LIKE 'system:campus-menus:%';

INSERT IGNORE INTO role_permissions(role_id, permission_id)
SELECT rp.role_id, replacement.permission_id
FROM role_permissions rp
JOIN permissions legacy ON legacy.permission_id = rp.permission_id
JOIN permissions replacement ON replacement.permission_code = CASE
  WHEN legacy.permission_code = 'system:campus-menus:read' THEN 'system:project-menus:read'
  WHEN legacy.permission_code = 'system:campus-menus:*' THEN 'system:project-menus:*'
  ELSE CONCAT('project:', SUBSTRING(legacy.permission_code, 8))
END
WHERE legacy.permission_code LIKE 'campus:%' OR legacy.permission_code LIKE 'system:campus-menus:%';

DELETE rp
FROM role_permissions rp
JOIN permissions legacy ON legacy.permission_id = rp.permission_id
WHERE legacy.permission_code LIKE 'campus:%' OR legacy.permission_code LIKE 'system:campus-menus:%';

DELETE FROM permissions
WHERE permission_code LIKE 'campus:%' OR permission_code LIKE 'system:campus-menus:%';

CREATE TABLE IF NOT EXISTS role_menu_permissions (
  role_id BIGINT NOT NULL,
  menu_id BIGINT NOT NULL,
  permission_mask BIGINT UNSIGNED NOT NULL DEFAULT 0,
  valid_from DATETIME NULL,
  valid_until DATETIME NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (role_id, menu_id),
  KEY idx_role_menu_permissions_menu_id (menu_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS role_delegations (
  delegation_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  grantor_role_id BIGINT NOT NULL,
  grantee_role_id BIGINT NOT NULL,
  can_manage_roles TINYINT(1) NOT NULL DEFAULT 1,
  valid_from DATETIME NULL,
  valid_until DATETIME NULL,
  status CHAR(1) NOT NULL DEFAULT '0',
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_role_delegations_roles (project_id, grantor_role_id, grantee_role_id),
  KEY idx_role_delegations_grantee (grantee_role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS role_departments (
  role_id BIGINT NOT NULL,
  dept_id BIGINT NOT NULL,
  binding_code VARCHAR(128) NOT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (role_id, dept_id),
  UNIQUE KEY uk_role_departments_binding_code (binding_code),
  KEY idx_role_departments_dept_id (dept_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS dict_types (
  dict_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  dict_name VARCHAR(100) NOT NULL,
  dict_type VARCHAR(100) NOT NULL,
  status CHAR(1) NOT NULL DEFAULT '0',
  remark VARCHAR(500) NULL,
  UNIQUE KEY uk_dict_types_type (dict_type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS dict_data (
  dict_code BIGINT PRIMARY KEY AUTO_INCREMENT,
  dict_sort INT NOT NULL DEFAULT 0,
  dict_label VARCHAR(100) NOT NULL,
  dict_value VARCHAR(100) NOT NULL,
  dict_type VARCHAR(100) NOT NULL,
  status CHAR(1) NOT NULL DEFAULT '0',
  remark VARCHAR(500) NULL,
  KEY idx_dict_data_type (dict_type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS files (
  file_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  original_name VARCHAR(255) NOT NULL,
  object_key VARCHAR(500) NOT NULL,
  url VARCHAR(1000) NOT NULL,
  content_type VARCHAR(150) NULL,
  size_bytes BIGINT NOT NULL DEFAULT 0,
  uploaded_by BIGINT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS configs (
  config_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  config_name VARCHAR(150) NOT NULL,
  config_key VARCHAR(150) NOT NULL,
  config_value TEXT NULL,
  config_type CHAR(1) NOT NULL DEFAULT 'Y',
  remark VARCHAR(500) NULL,
  UNIQUE KEY uk_configs_key (config_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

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

CREATE TABLE IF NOT EXISTS auth_tokens (
  token VARCHAR(128) PRIMARY KEY,
  user_id BIGINT NOT NULL,
  expires_at DATETIME NOT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_auth_tokens_user_id (user_id),
  KEY idx_auth_tokens_expires_at (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
