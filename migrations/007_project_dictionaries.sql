CREATE TABLE IF NOT EXISTS project_dictionary_types (
  dictionary_type_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  type_code VARCHAR(100) NOT NULL,
  type_name VARCHAR(150) NOT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status CHAR(1) NOT NULL DEFAULT '0',
  version BIGINT NOT NULL DEFAULT 1,
  remark VARCHAR(500) NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_project_dictionary_types_code (project_id, type_code),
  KEY idx_project_dictionary_types_department (project_id, department_id),
  KEY idx_project_dictionary_types_owner (project_id, owner_user_id),
  KEY idx_project_dictionary_types_status (project_id, status, type_code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS project_dictionary_items (
  dictionary_item_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  dictionary_type_id BIGINT NOT NULL,
  type_code VARCHAR(100) NOT NULL,
  info_code VARCHAR(100) NOT NULL,
  info VARCHAR(255) NOT NULL,
  parent_code VARCHAR(100) NOT NULL DEFAULT '',
  order_num INT NOT NULL DEFAULT 0,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status CHAR(1) NOT NULL DEFAULT '0',
  version BIGINT NOT NULL DEFAULT 1,
  remark VARCHAR(500) NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_project_dictionary_items_code (project_id, type_code, info_code),
  KEY idx_project_dictionary_items_type (project_id, type_code, status, order_num),
  KEY idx_project_dictionary_items_department (project_id, department_id),
  KEY idx_project_dictionary_items_owner (project_id, owner_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Existing platform dictionaries are copied as independent project data once.
-- Subsequent project edits never mutate dict_types or dict_data.
INSERT INTO project_dictionary_types (
  project_id, type_code, type_name, status, remark
)
SELECT p.project_id, dt.dict_type, dt.dict_name, dt.status, dt.remark
FROM projects p, dict_types dt
ON DUPLICATE KEY UPDATE
  type_name = VALUES(type_name),
  status = VALUES(status),
  remark = VALUES(remark);

INSERT INTO project_dictionary_items (
  project_id, dictionary_type_id, type_code, info_code, info,
  order_num, status, remark
)
SELECT
  pdt.project_id,
  pdt.dictionary_type_id,
  dd.dict_type,
  dd.dict_value,
  dd.dict_label,
  dd.dict_sort,
  dd.status,
  dd.remark
FROM project_dictionary_types pdt
JOIN dict_data dd ON dd.dict_type = pdt.type_code
ON DUPLICATE KEY UPDATE
  dictionary_type_id = VALUES(dictionary_type_id),
  info = VALUES(info),
  order_num = VALUES(order_num),
  status = VALUES(status),
  remark = VALUES(remark);
