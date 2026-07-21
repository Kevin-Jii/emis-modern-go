CREATE TABLE IF NOT EXISTS pre_triage_form_parameters (
  parameter_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  parameter_type VARCHAR(16) NOT NULL DEFAULT '1',
  param_code VARCHAR(80) NOT NULL,
  info VARCHAR(150) NOT NULL,
  is_required TINYINT(1) NOT NULL DEFAULT 0,
  is_show TINYINT(1) NOT NULL DEFAULT 1,
  is_alert TINYINT(1) NOT NULL DEFAULT 0,
  display_order INT NOT NULL DEFAULT 0,
  status VARCHAR(16) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_pre_triage_form_parameter (project_id, parameter_type, param_code),
  KEY idx_pre_triage_form_parameter_list (project_id, parameter_type, status, display_order),
  CONSTRAINT chk_pre_triage_form_parameter_code CHECK (param_code REGEXP '^[A-Za-z][A-Za-z0-9_]{0,79}$'),
  CONSTRAINT chk_pre_triage_form_parameter_status CHECK (status IN ('ACTIVE', 'DISABLED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
