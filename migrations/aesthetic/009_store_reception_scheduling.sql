-- +goose Up
CREATE TABLE aesthetic_stores (
  aesthetic_store_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  store_code VARCHAR(64) NOT NULL,
  store_name VARCHAR(200) NOT NULL,
  external_store_id BIGINT NOT NULL COMMENT 'External platform store identifier; intentionally no foreign key',
  external_org_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform organization identifier; intentionally no foreign key',
  external_department_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform department identifier; intentionally no foreign key',
  timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Shanghai',
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  deleted_at DATETIME(6) NULL,
  PRIMARY KEY (aesthetic_store_id),
  UNIQUE KEY uk_aesthetic_stores_project_id (project_id, aesthetic_store_id),
  UNIQUE KEY uk_aesthetic_stores_project_code (project_id, store_code),
  UNIQUE KEY uk_aesthetic_stores_external_store (project_id, external_store_id),
  KEY idx_aesthetic_stores_org (project_id, external_org_id, status),
  CONSTRAINT chk_aesthetic_stores_external_id CHECK (external_store_id > 0),
  CONSTRAINT chk_aesthetic_stores_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='Medical-aesthetic store projection; platform identifiers are stored without cross-service foreign keys';

CREATE TABLE customer_ownerships (
  customer_ownership_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  customer_id BIGINT UNSIGNED NOT NULL,
  aesthetic_store_id BIGINT UNSIGNED NOT NULL COMMENT 'Customer ownership store; independent from the store serving a visit',
  ownership_type VARCHAR(24) NOT NULL DEFAULT 'PRIMARY',
  effective_at DATETIME(6) NOT NULL,
  effective_until DATETIME(6) NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (customer_ownership_id),
  UNIQUE KEY uk_customer_ownerships_project_id (project_id, customer_ownership_id),
  UNIQUE KEY uk_customer_ownerships_scope (
    project_id, customer_ownership_id, customer_id, aesthetic_store_id
  ),
  KEY idx_customer_ownerships_customer (project_id, customer_id, status, effective_at),
  KEY idx_customer_ownerships_store (project_id, aesthetic_store_id, status, effective_at),
  CONSTRAINT fk_customer_ownerships_customer FOREIGN KEY (project_id, customer_id)
    REFERENCES customers(project_id, customer_id) ON DELETE RESTRICT,
  CONSTRAINT fk_customer_ownerships_store FOREIGN KEY (project_id, aesthetic_store_id)
    REFERENCES aesthetic_stores(project_id, aesthetic_store_id) ON DELETE RESTRICT,
  CONSTRAINT chk_customer_ownerships_dates CHECK (
    effective_until IS NULL OR effective_until > effective_at
  ),
  CONSTRAINT chk_customer_ownerships_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='Historical customer ownership; ownership store is not inferred from service location';

CREATE TABLE customer_service_relations (
  customer_service_relation_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  customer_id BIGINT UNSIGNED NOT NULL,
  customer_ownership_id BIGINT UNSIGNED NULL,
  ownership_store_id BIGINT UNSIGNED NULL COMMENT 'Ownership-store snapshot; separate from service_store_id',
  service_store_id BIGINT UNSIGNED NOT NULL COMMENT 'Store providing this service; independent from customer ownership',
  business_type VARCHAR(40) NOT NULL DEFAULT 'VISIT',
  business_id VARCHAR(100) NOT NULL DEFAULT '',
  external_served_by_user_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  served_at DATETIME(6) NOT NULL,
  ended_at DATETIME(6) NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (customer_service_relation_id),
  UNIQUE KEY uk_customer_service_relations_project_id (project_id, customer_service_relation_id),
  UNIQUE KEY uk_customer_service_relations_scope (
    project_id, customer_service_relation_id, customer_id, service_store_id
  ),
  KEY idx_customer_service_relations_customer (project_id, customer_id, served_at),
  KEY idx_customer_service_relations_service_store (project_id, service_store_id, served_at),
  KEY idx_customer_service_relations_business (project_id, business_type, business_id),
  CONSTRAINT fk_customer_service_relations_customer FOREIGN KEY (project_id, customer_id)
    REFERENCES customers(project_id, customer_id) ON DELETE RESTRICT,
  CONSTRAINT fk_customer_service_relations_ownership
    FOREIGN KEY (project_id, customer_ownership_id, customer_id, ownership_store_id)
    REFERENCES customer_ownerships(project_id, customer_ownership_id, customer_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  CONSTRAINT fk_customer_service_relations_service_store FOREIGN KEY (project_id, service_store_id)
    REFERENCES aesthetic_stores(project_id, aesthetic_store_id) ON DELETE RESTRICT,
  CONSTRAINT chk_customer_service_relations_ownership CHECK (
    (customer_ownership_id IS NULL AND ownership_store_id IS NULL)
    OR (customer_ownership_id IS NOT NULL AND ownership_store_id IS NOT NULL)
  ),
  CONSTRAINT chk_customer_service_relations_dates CHECK (ended_at IS NULL OR ended_at > served_at),
  CONSTRAINT chk_customer_service_relations_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='Per-service customer relation with explicit ownership-store and serving-store identities';

CREATE TABLE visit_receptions (
  visit_reception_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  reception_no VARCHAR(64) NOT NULL,
  customer_id BIGINT UNSIGNED NOT NULL,
  customer_service_relation_id BIGINT UNSIGNED NOT NULL,
  service_store_id BIGINT UNSIGNED NOT NULL,
  appointment_id BIGINT UNSIGNED NULL,
  external_receptionist_user_id BIGINT NOT NULL COMMENT 'External platform user identifier; intentionally no foreign key',
  external_department_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform department identifier; intentionally no foreign key',
  arrived_at DATETIME(6) NOT NULL,
  completed_at DATETIME(6) NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'WAITING',
  notes VARCHAR(1000) NOT NULL DEFAULT '',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (visit_reception_id),
  UNIQUE KEY uk_visit_receptions_project_id (project_id, visit_reception_id),
  UNIQUE KEY uk_visit_receptions_project_no (project_id, reception_no),
  KEY idx_visit_receptions_store_queue (project_id, service_store_id, status, arrived_at),
  KEY idx_visit_receptions_customer (project_id, customer_id, arrived_at),
  KEY idx_visit_receptions_appointment (project_id, appointment_id),
  CONSTRAINT fk_visit_receptions_service_relation
    FOREIGN KEY (project_id, customer_service_relation_id, customer_id, service_store_id)
    REFERENCES customer_service_relations(
      project_id, customer_service_relation_id, customer_id, service_store_id
    ) ON DELETE RESTRICT,
  CONSTRAINT fk_visit_receptions_appointment FOREIGN KEY (project_id, appointment_id)
    REFERENCES appointments(project_id, appointment_id) ON DELETE RESTRICT,
  CONSTRAINT chk_visit_receptions_receptionist CHECK (external_receptionist_user_id > 0),
  CONSTRAINT chk_visit_receptions_dates CHECK (completed_at IS NULL OR completed_at >= arrived_at),
  CONSTRAINT chk_visit_receptions_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE shift_definitions (
  shift_definition_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  aesthetic_store_id BIGINT UNSIGNED NOT NULL,
  shift_code VARCHAR(64) NOT NULL,
  shift_name VARCHAR(100) NOT NULL,
  start_time TIME NOT NULL,
  end_time TIME NOT NULL,
  spans_next_day TINYINT(1) NOT NULL DEFAULT 0,
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (shift_definition_id),
  UNIQUE KEY uk_shift_definitions_project_id (project_id, shift_definition_id),
  UNIQUE KEY uk_shift_definitions_scope (project_id, shift_definition_id, aesthetic_store_id),
  UNIQUE KEY uk_shift_definitions_store_code (project_id, aesthetic_store_id, shift_code),
  CONSTRAINT fk_shift_definitions_store FOREIGN KEY (project_id, aesthetic_store_id)
    REFERENCES aesthetic_stores(project_id, aesthetic_store_id) ON DELETE RESTRICT,
  CONSTRAINT chk_shift_definitions_times CHECK (
    (spans_next_day = 0 AND end_time > start_time)
    OR (spans_next_day = 1 AND end_time <= start_time)
  ),
  CONSTRAINT chk_shift_definitions_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE employee_schedules (
  employee_schedule_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  aesthetic_store_id BIGINT UNSIGNED NOT NULL,
  shift_definition_id BIGINT UNSIGNED NOT NULL,
  external_employee_user_id BIGINT NOT NULL COMMENT 'External platform user identifier; intentionally no foreign key',
  external_department_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform department identifier; intentionally no foreign key',
  schedule_date DATE NOT NULL,
  scheduled_start DATETIME(6) NOT NULL,
  scheduled_end DATETIME(6) NOT NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'SCHEDULED',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (employee_schedule_id),
  UNIQUE KEY uk_employee_schedules_project_id (project_id, employee_schedule_id),
  UNIQUE KEY uk_employee_schedules_scope (
    project_id, employee_schedule_id, aesthetic_store_id, shift_definition_id
  ),
  UNIQUE KEY uk_employee_schedules_employee_start (
    project_id, external_employee_user_id, scheduled_start
  ),
  KEY idx_employee_schedules_store_date (project_id, aesthetic_store_id, schedule_date, status),
  KEY idx_employee_schedules_department_date (project_id, external_department_id, schedule_date),
  CONSTRAINT fk_employee_schedules_shift
    FOREIGN KEY (project_id, shift_definition_id, aesthetic_store_id)
    REFERENCES shift_definitions(project_id, shift_definition_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  CONSTRAINT chk_employee_schedules_employee CHECK (external_employee_user_id > 0),
  CONSTRAINT chk_employee_schedules_times CHECK (scheduled_end > scheduled_start),
  CONSTRAINT chk_employee_schedules_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE resources
  ADD COLUMN aesthetic_store_id BIGINT UNSIGNED NULL AFTER department_id,
  ADD UNIQUE KEY uk_resources_store_scope (project_id, resource_id, aesthetic_store_id),
  ADD KEY idx_resources_store (project_id, aesthetic_store_id, resource_type, status),
  ADD CONSTRAINT fk_resources_aesthetic_store FOREIGN KEY (project_id, aesthetic_store_id)
    REFERENCES aesthetic_stores(project_id, aesthetic_store_id) ON DELETE RESTRICT;

ALTER TABLE resource_work_schedules
  ADD COLUMN aesthetic_store_id BIGINT UNSIGNED NULL AFTER resource_id,
  ADD COLUMN shift_definition_id BIGINT UNSIGNED NULL AFTER aesthetic_store_id,
  ADD COLUMN employee_schedule_id BIGINT UNSIGNED NULL AFTER shift_definition_id,
  ADD KEY idx_work_schedules_store_date (project_id, aesthetic_store_id, schedule_date, status),
  ADD KEY idx_work_schedules_employee (project_id, employee_schedule_id, schedule_date),
  ADD CONSTRAINT fk_work_schedules_aesthetic_store FOREIGN KEY (project_id, aesthetic_store_id)
    REFERENCES aesthetic_stores(project_id, aesthetic_store_id) ON DELETE RESTRICT,
  ADD CONSTRAINT fk_work_schedules_resource_store
    FOREIGN KEY (project_id, resource_id, aesthetic_store_id)
    REFERENCES resources(project_id, resource_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  ADD CONSTRAINT fk_work_schedules_shift
    FOREIGN KEY (project_id, shift_definition_id, aesthetic_store_id)
    REFERENCES shift_definitions(project_id, shift_definition_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  ADD CONSTRAINT fk_work_schedules_employee
    FOREIGN KEY (project_id, employee_schedule_id, aesthetic_store_id, shift_definition_id)
    REFERENCES employee_schedules(
      project_id, employee_schedule_id, aesthetic_store_id, shift_definition_id
    ) ON DELETE RESTRICT,
  ADD CONSTRAINT chk_work_schedules_staff_association CHECK (
    aesthetic_store_id IS NOT NULL
    OR (shift_definition_id IS NULL AND employee_schedule_id IS NULL)
  );

-- +goose Down
ALTER TABLE resource_work_schedules
  DROP FOREIGN KEY fk_work_schedules_employee,
  DROP FOREIGN KEY fk_work_schedules_shift,
  DROP FOREIGN KEY fk_work_schedules_resource_store,
  DROP FOREIGN KEY fk_work_schedules_aesthetic_store,
  DROP CONSTRAINT chk_work_schedules_staff_association;

ALTER TABLE resource_work_schedules
  DROP INDEX idx_work_schedules_employee,
  DROP INDEX idx_work_schedules_store_date,
  DROP COLUMN employee_schedule_id,
  DROP COLUMN shift_definition_id,
  DROP COLUMN aesthetic_store_id;

ALTER TABLE resources
  DROP FOREIGN KEY fk_resources_aesthetic_store,
  DROP INDEX idx_resources_store,
  DROP INDEX uk_resources_store_scope,
  DROP COLUMN aesthetic_store_id;

DROP TABLE IF EXISTS employee_schedules;
DROP TABLE IF EXISTS shift_definitions;
DROP TABLE IF EXISTS visit_receptions;
DROP TABLE IF EXISTS customer_service_relations;
DROP TABLE IF EXISTS customer_ownerships;
DROP TABLE IF EXISTS aesthetic_stores;
