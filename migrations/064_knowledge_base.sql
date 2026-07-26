CREATE TABLE IF NOT EXISTS knowledge_bases (
  knowledge_base_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  base_code VARCHAR(100) NOT NULL,
  base_name VARCHAR(150) NOT NULL,
  description VARCHAR(500) NULL,
  order_num INT NOT NULL DEFAULT 0,
  status CHAR(1) NOT NULL DEFAULT '0',
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_knowledge_bases_code (project_id, base_code),
  UNIQUE KEY uk_knowledge_bases_project (knowledge_base_id, project_id),
  KEY idx_knowledge_bases_list (project_id, status, order_num, knowledge_base_id),
  CONSTRAINT chk_knowledge_bases_status CHECK (status IN ('0', '1'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS knowledge_base_nodes (
  node_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  knowledge_base_id BIGINT NOT NULL,
  parent_id BIGINT NOT NULL DEFAULT 0,
  identifier VARCHAR(100) NULL,
  node_code VARCHAR(100) NOT NULL,
  node_name VARCHAR(150) NOT NULL,
  value_type VARCHAR(32) NOT NULL DEFAULT 'text',
  dictionary_type VARCHAR(100) NULL,
  order_num INT NOT NULL DEFAULT 0,
  status CHAR(1) NOT NULL DEFAULT '0',
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_knowledge_nodes_code (project_id, knowledge_base_id, node_code),
  UNIQUE KEY uk_knowledge_nodes_identifier (project_id, knowledge_base_id, identifier),
  UNIQUE KEY uk_knowledge_nodes_project (node_id, project_id, knowledge_base_id),
  KEY idx_knowledge_nodes_tree (project_id, knowledge_base_id, parent_id, order_num, node_id),
  CONSTRAINT fk_knowledge_nodes_base FOREIGN KEY (knowledge_base_id, project_id)
    REFERENCES knowledge_bases(knowledge_base_id, project_id) ON DELETE CASCADE,
  CONSTRAINT chk_knowledge_nodes_type CHECK (value_type IN ('text', 'date', 'time', 'number', 'list', 'single', 'multiple', 'system_dictionary')),
  CONSTRAINT chk_knowledge_nodes_status CHECK (status IN ('0', '1'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS knowledge_base_node_options (
  option_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  knowledge_base_id BIGINT NOT NULL,
  node_id BIGINT NOT NULL,
  option_text VARCHAR(255) NOT NULL,
  option_value VARCHAR(255) NOT NULL,
  order_num INT NOT NULL DEFAULT 0,
  status CHAR(1) NOT NULL DEFAULT '0',
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_knowledge_node_options_value (project_id, node_id, option_value),
  KEY idx_knowledge_node_options_list (project_id, node_id, status, order_num, option_id),
  CONSTRAINT fk_knowledge_node_options_node FOREIGN KEY (node_id, project_id, knowledge_base_id)
    REFERENCES knowledge_base_nodes(node_id, project_id, knowledge_base_id) ON DELETE CASCADE,
  CONSTRAINT chk_knowledge_node_options_status CHECK (status IN ('0', '1'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS department_knowledge_bases (
  project_id BIGINT NOT NULL,
  dept_id BIGINT NOT NULL,
  knowledge_base_id BIGINT NOT NULL,
  created_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (project_id, dept_id, knowledge_base_id),
  KEY idx_department_knowledge_bases_base (project_id, knowledge_base_id, dept_id),
  CONSTRAINT fk_department_knowledge_bases_department FOREIGN KEY (dept_id)
    REFERENCES departments(dept_id) ON DELETE CASCADE,
  CONSTRAINT fk_department_knowledge_bases_base FOREIGN KEY (knowledge_base_id, project_id)
    REFERENCES knowledge_bases(knowledge_base_id, project_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO permissions(permission_code, description)
VALUES ('system:knowledge-base:*', '维护项目知识库、节点选项和部门使用范围')
ON DUPLICATE KEY UPDATE description=VALUES(description);

INSERT INTO platform_menus (group_key, group_name, group_order, menu_name, path, permission_code, icon, order_num)
VALUES ('settings', '系统设置', 30, '知识库', '/knowledge-base', 'system:knowledge-base:read', 'LibraryBig', 15)
ON DUPLICATE KEY UPDATE
  group_name=VALUES(group_name),
  group_order=VALUES(group_order),
  path=VALUES(path),
  permission_code=VALUES(permission_code),
  icon=VALUES(icon),
  order_num=VALUES(order_num),
  visible='0',
  status='0';
