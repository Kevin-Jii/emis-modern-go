CREATE TABLE IF NOT EXISTS equipment_devices (
  device_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  device_type_code VARCHAR(100) NOT NULL,
  device_no VARCHAR(100) NOT NULL,
  order_num INT NOT NULL DEFAULT 1,
  device_state VARCHAR(20) NOT NULL DEFAULT 'AVAILABLE',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  active_device TINYINT GENERATED ALWAYS AS (
    CASE WHEN status = 'ACTIVE' THEN 1 ELSE NULL END
  ) STORED,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_equipment_device_project (device_id, project_id),
  UNIQUE KEY uk_equipment_device_number (project_id, device_type_code, device_no, active_device),
  KEY idx_equipment_device_state (project_id, status, device_state, order_num),
  KEY idx_equipment_device_department (project_id, department_id),
  KEY idx_equipment_device_owner (project_id, owner_user_id),
  CONSTRAINT fk_equipment_device_project FOREIGN KEY (project_id) REFERENCES projects(project_id) ON DELETE CASCADE,
  CONSTRAINT chk_equipment_device_order CHECK (order_num > 0),
  CONSTRAINT chk_equipment_device_state CHECK (device_state IN ('AVAILABLE', 'LOANED', 'REPAIRING'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS equipment_loans (
  loan_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  device_id BIGINT NOT NULL,
  borrower_name VARCHAR(150) NOT NULL,
  borrower_phone VARCHAR(50) NOT NULL DEFAULT '',
  lent_at DATETIME NOT NULL,
  lender_user_id BIGINT NOT NULL,
  lender_name VARCHAR(150) NOT NULL,
  returned_at DATETIME NULL,
  receiver_user_id BIGINT NULL,
  receiver_name VARCHAR(150) NULL,
  loan_state VARCHAR(20) NOT NULL DEFAULT 'BORROWED',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  active_loan TINYINT GENERATED ALWAYS AS (
    CASE WHEN status = 'ACTIVE' AND loan_state = 'BORROWED' THEN 1 ELSE NULL END
  ) STORED,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_equipment_loan_active (project_id, device_id, active_loan),
  KEY idx_equipment_loan_project_time (project_id, lent_at, loan_id),
  KEY idx_equipment_loan_state (project_id, status, loan_state),
  KEY idx_equipment_loan_department (project_id, department_id),
  KEY idx_equipment_loan_owner (project_id, owner_user_id),
  CONSTRAINT fk_equipment_loan_device FOREIGN KEY (device_id, project_id) REFERENCES equipment_devices(device_id, project_id) ON DELETE CASCADE,
  CONSTRAINT chk_equipment_loan_state CHECK (loan_state IN ('BORROWED', 'RETURNED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS equipment_repairs (
  repair_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  device_id BIGINT NOT NULL,
  sent_at DATETIME NOT NULL,
  sender_user_id BIGINT NOT NULL,
  sender_name VARCHAR(150) NOT NULL,
  completed_at DATETIME NULL,
  confirmer_user_id BIGINT NULL,
  confirmer_name VARCHAR(150) NULL,
  repair_state VARCHAR(20) NOT NULL DEFAULT 'IN_PROGRESS',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  active_repair TINYINT GENERATED ALWAYS AS (
    CASE WHEN status = 'ACTIVE' AND repair_state = 'IN_PROGRESS' THEN 1 ELSE NULL END
  ) STORED,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_equipment_repair_active (project_id, device_id, active_repair),
  KEY idx_equipment_repair_project_time (project_id, sent_at, repair_id),
  KEY idx_equipment_repair_state (project_id, status, repair_state),
  KEY idx_equipment_repair_department (project_id, department_id),
  KEY idx_equipment_repair_owner (project_id, owner_user_id),
  CONSTRAINT fk_equipment_repair_device FOREIGN KEY (device_id, project_id) REFERENCES equipment_devices(device_id, project_id) ON DELETE CASCADE,
  CONSTRAINT chk_equipment_repair_state CHECK (repair_state IN ('IN_PROGRESS', 'COMPLETED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
