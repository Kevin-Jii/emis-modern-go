CREATE TABLE IF NOT EXISTS medications (
  medication_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  drug_code VARCHAR(100) NOT NULL,
  drug_name VARCHAR(200) NOT NULL,
  generic_name VARCHAR(200) NULL,
  pinyin_code VARCHAR(100) NULL,
  specification VARCHAR(150) NULL,
  dosage_form VARCHAR(100) NULL,
  unit VARCHAR(50) NULL,
  manufacturer VARCHAR(255) NULL,
  approval_number VARCHAR(150) NULL,
  category VARCHAR(100) NULL,
  status CHAR(1) NOT NULL DEFAULT '0',
  remark VARCHAR(500) NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_medications_project_code (project_id, drug_code),
  KEY idx_medications_project_name (project_id, drug_name),
  KEY idx_medications_project_generic_name (project_id, generic_name),
  KEY idx_medications_project_pinyin (project_id, pinyin_code),
  KEY idx_medications_project_status (project_id, status, medication_id),
  CONSTRAINT chk_medications_status CHECK (status IN ('0', '1'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO permissions(permission_code, description)
VALUES ('system:medications:*', '维护项目药品主数据')
ON DUPLICATE KEY UPDATE description=VALUES(description);

INSERT INTO platform_menus(group_key, group_name, group_order, menu_name, path, permission_code, icon, order_num)
VALUES ('settings', '系统设置', 30, '药品管理', '/medications', 'system:medications:read', 'PillBottle', 18)
ON DUPLICATE KEY UPDATE
  group_name=VALUES(group_name),
  group_order=VALUES(group_order),
  path=VALUES(path),
  permission_code=VALUES(permission_code),
  icon=VALUES(icon),
  order_num=VALUES(order_num),
  visible='0',
  status='0';
