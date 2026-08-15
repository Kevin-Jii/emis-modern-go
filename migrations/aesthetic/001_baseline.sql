-- +goose Up
CREATE TABLE IF NOT EXISTS customers (
  customer_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  customer_no VARCHAR(64) NOT NULL,
  mpi_patient_id VARCHAR(100) NULL COMMENT 'External MPI identifier; intentionally no foreign key',
  full_name VARCHAR(100) NOT NULL,
  mobile VARCHAR(50) NOT NULL DEFAULT '',
  gender VARCHAR(20) NOT NULL DEFAULT '',
  birth_date DATE NULL,
  source VARCHAR(64) NOT NULL DEFAULT '',
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  deleted_at DATETIME(6) NULL,
  PRIMARY KEY (customer_id),
  UNIQUE KEY uk_customers_project_no (project_id, customer_no),
  UNIQUE KEY uk_customers_project_id (project_id, customer_id),
  KEY idx_customers_project_name (project_id, full_name),
  KEY idx_customers_project_mobile (project_id, mobile),
  KEY idx_customers_project_mpi (project_id, mpi_patient_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS appointments (
  appointment_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  customer_id BIGINT UNSIGNED NOT NULL,
  appointment_no VARCHAR(64) NOT NULL,
  appointment_type VARCHAR(40) NOT NULL DEFAULT 'CONSULTATION',
  scheduled_start DATETIME(6) NOT NULL,
  scheduled_end DATETIME(6) NOT NULL,
  provider_user_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  department_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform department identifier; intentionally no foreign key',
  status VARCHAR(24) NOT NULL DEFAULT 'SCHEDULED',
  notes VARCHAR(1000) NOT NULL DEFAULT '',
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (appointment_id),
  UNIQUE KEY uk_appointments_project_no (project_id, appointment_no),
  KEY idx_appointments_customer_time (customer_id, scheduled_start),
  KEY idx_appointments_project_schedule (project_id, scheduled_start, status),
  KEY idx_appointments_project_provider (project_id, provider_user_id, scheduled_start),
  CONSTRAINT fk_appointments_customer FOREIGN KEY (project_id, customer_id)
    REFERENCES customers(project_id, customer_id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS treatment_plans (
  treatment_plan_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  customer_id BIGINT UNSIGNED NOT NULL,
  plan_no VARCHAR(64) NOT NULL,
  title VARCHAR(200) NOT NULL,
  summary TEXT NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'DRAFT',
  owner_user_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (treatment_plan_id),
  UNIQUE KEY uk_treatment_plans_project_no (project_id, plan_no),
  KEY idx_treatment_plans_customer (customer_id, created_at),
  KEY idx_treatment_plans_project_status (project_id, status, updated_at),
  CONSTRAINT fk_treatment_plans_customer FOREIGN KEY (project_id, customer_id)
    REFERENCES customers(project_id, customer_id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS outbox_events (
  event_id CHAR(36) NOT NULL,
  aggregate_type VARCHAR(80) NOT NULL,
  aggregate_id VARCHAR(100) NOT NULL,
  event_type VARCHAR(120) NOT NULL,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  payload JSON NOT NULL,
  occurred_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  available_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  published_at DATETIME(6) NULL,
  attempts INT UNSIGNED NOT NULL DEFAULT 0,
  last_error VARCHAR(1000) NOT NULL DEFAULT '',
  PRIMARY KEY (event_id),
  KEY idx_outbox_pending (published_at, available_at, occurred_at),
  KEY idx_outbox_aggregate (aggregate_type, aggregate_id, occurred_at),
  KEY idx_outbox_project (project_id, occurred_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS outbox_events;
DROP TABLE IF EXISTS treatment_plans;
DROP TABLE IF EXISTS appointments;
DROP TABLE IF EXISTS customers;
