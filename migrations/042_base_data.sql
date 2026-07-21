-- Dynamic base-data models are an explicit project-scoped whitelist. No
-- business or medical records are seeded by this migration.
CREATE TABLE IF NOT EXISTS base_data_models (
  model_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  model_code VARCHAR(64) NOT NULL,
  model_name VARCHAR(150) NOT NULL,
  approval_mode VARCHAR(16) NOT NULL DEFAULT 'NONE',
  approval_dependency VARCHAR(128) NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_base_data_models_code (project_id, model_code),
  UNIQUE KEY uk_base_data_models_project (model_id, project_id),
  KEY idx_base_data_models_status (project_id, status, model_code),
  CONSTRAINT chk_base_data_model_code CHECK (model_code REGEXP '^[A-Za-z][A-Za-z0-9_]{0,63}$'),
  CONSTRAINT chk_base_data_model_approval CHECK (approval_mode IN ('NONE', 'EXTERNAL')),
  CONSTRAINT chk_base_data_model_status CHECK (status IN ('ACTIVE', 'DISABLED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS base_data_model_fields (
  field_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  model_id BIGINT NOT NULL,
  field_code VARCHAR(64) NOT NULL,
  field_name VARCHAR(150) NOT NULL,
  data_type VARCHAR(16) NOT NULL DEFAULT 'string',
  is_required TINYINT(1) NOT NULL DEFAULT 0,
  is_writable TINYINT(1) NOT NULL DEFAULT 1,
  is_list_visible TINYINT(1) NOT NULL DEFAULT 1,
  list_condition_type CHAR(1) NULL,
  dictionary_code VARCHAR(100) NULL,
  display_order INT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_base_data_model_fields_code (project_id, model_id, field_code),
  KEY idx_base_data_model_fields_order (project_id, model_id, display_order, field_id),
  CONSTRAINT fk_base_data_model_fields_model FOREIGN KEY (model_id, project_id)
    REFERENCES base_data_models(model_id, project_id) ON DELETE CASCADE,
  CONSTRAINT chk_base_data_field_code CHECK (field_code REGEXP '^[A-Za-z][A-Za-z0-9_]{0,63}$'),
  CONSTRAINT chk_base_data_field_type CHECK (data_type IN ('string', 'number', 'integer', 'boolean', 'date', 'datetime', 'json')),
  CONSTRAINT chk_base_data_condition_type CHECK (list_condition_type IS NULL OR list_condition_type IN ('1', '2', '3'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS base_data_records (
  record_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  model_id BIGINT NOT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  data_json JSON NOT NULL,
  approval_state VARCHAR(16) NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_base_data_records_project (record_id, project_id, model_id),
  KEY idx_base_data_records_list (project_id, model_id, status, record_id),
  KEY idx_base_data_records_department (project_id, model_id, department_id),
  KEY idx_base_data_records_owner (project_id, model_id, owner_user_id),
  CONSTRAINT fk_base_data_records_model FOREIGN KEY (model_id, project_id)
    REFERENCES base_data_models(model_id, project_id),
  CONSTRAINT chk_base_data_record_status CHECK (status IN ('ACTIVE', 'DELETED')),
  CONSTRAINT chk_base_data_record_approval CHECK (approval_state IS NULL OR approval_state IN ('0', '1', '2', '3', '4', '6'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
