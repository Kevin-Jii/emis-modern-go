-- +goose Up
CREATE TABLE aesthetic_organizations (
  organization_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  parent_organization_id BIGINT UNSIGNED NULL,
  organization_code VARCHAR(64) NOT NULL,
  organization_name VARCHAR(200) NOT NULL,
  organization_type VARCHAR(24) NOT NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (organization_id),
  UNIQUE KEY uk_aesthetic_organizations_project_id (project_id, organization_id),
  UNIQUE KEY uk_aesthetic_organizations_code (project_id, organization_code),
  KEY idx_aesthetic_organizations_parent (project_id, parent_organization_id, status),
  KEY idx_aesthetic_organizations_type (project_id, organization_type, status),
  CONSTRAINT chk_aesthetic_organizations_type CHECK (organization_type IN ('GROUP','BRAND','HEADQUARTERS')),
  CONSTRAINT chk_aesthetic_organizations_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO aesthetic_organizations(
  project_id,parent_organization_id,organization_code,organization_name,organization_type,status,version,
  created_by,updated_by,created_at,updated_at
)
SELECT DISTINCT project_id,NULL,CONCAT('ORG-MIG-',project_id),'默认机构','GROUP','ACTIVE',1,
       0,0,CURRENT_TIMESTAMP(6),CURRENT_TIMESTAMP(6)
FROM aesthetic_stores;

ALTER TABLE aesthetic_organizations
  ADD CONSTRAINT fk_aesthetic_organizations_parent FOREIGN KEY (project_id, parent_organization_id)
    REFERENCES aesthetic_organizations(project_id, organization_id) ON DELETE RESTRICT;

ALTER TABLE aesthetic_stores
  ADD COLUMN organization_id BIGINT UNSIGNED NULL AFTER project_id;

UPDATE aesthetic_stores s
JOIN aesthetic_organizations o
  ON o.project_id=s.project_id AND o.organization_code=CONCAT('ORG-MIG-',s.project_id)
SET s.organization_id=o.organization_id;

ALTER TABLE aesthetic_stores
  MODIFY COLUMN organization_id BIGINT UNSIGNED NOT NULL,
  ADD UNIQUE KEY uk_aesthetic_stores_organization_scope (project_id, aesthetic_store_id, organization_id),
  ADD KEY idx_aesthetic_stores_organization (project_id, organization_id, status),
  ADD CONSTRAINT fk_aesthetic_stores_organization FOREIGN KEY (project_id, organization_id)
    REFERENCES aesthetic_organizations(project_id, organization_id) ON DELETE RESTRICT;

CREATE TABLE aesthetic_departments (
  aesthetic_department_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  organization_id BIGINT UNSIGNED NOT NULL,
  aesthetic_store_id BIGINT UNSIGNED NOT NULL,
  parent_department_id BIGINT UNSIGNED NULL,
  department_code VARCHAR(64) NOT NULL,
  department_name VARCHAR(200) NOT NULL,
  department_type VARCHAR(32) NOT NULL,
  platform_department_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform department identifier; intentionally no cross-service foreign key',
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (aesthetic_department_id),
  UNIQUE KEY uk_aesthetic_departments_project_id (project_id, aesthetic_department_id),
  UNIQUE KEY uk_aesthetic_departments_scope (project_id, aesthetic_department_id, aesthetic_store_id, organization_id),
  UNIQUE KEY uk_aesthetic_departments_store_code (project_id, aesthetic_store_id, department_code),
  KEY idx_aesthetic_departments_parent (project_id, parent_department_id, status),
  KEY idx_aesthetic_departments_platform (project_id, platform_department_id, status),
  CONSTRAINT fk_aesthetic_departments_store
    FOREIGN KEY (project_id, aesthetic_store_id, organization_id)
    REFERENCES aesthetic_stores(project_id, aesthetic_store_id, organization_id) ON DELETE RESTRICT,
  CONSTRAINT fk_aesthetic_departments_parent
    FOREIGN KEY (project_id, parent_department_id, aesthetic_store_id, organization_id)
    REFERENCES aesthetic_departments(project_id, aesthetic_department_id, aesthetic_store_id, organization_id)
    ON DELETE RESTRICT,
  CONSTRAINT chk_aesthetic_departments_type CHECK (
    department_type IN ('CUSTOMER_SERVICE','CONSULTATION','MEDICAL','NURSING','OPERATIONS','OTHER')
  ),
  CONSTRAINT chk_aesthetic_departments_platform CHECK (platform_department_id >= 0),
  CONSTRAINT chk_aesthetic_departments_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE aesthetic_employees (
  aesthetic_employee_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  organization_id BIGINT UNSIGNED NOT NULL,
  aesthetic_store_id BIGINT UNSIGNED NOT NULL,
  aesthetic_department_id BIGINT UNSIGNED NOT NULL,
  platform_user_id BIGINT NOT NULL COMMENT 'External platform user identifier; intentionally no cross-service foreign key',
  employee_no VARCHAR(64) NOT NULL,
  employee_name VARCHAR(200) NOT NULL,
  position_type VARCHAR(32) NOT NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (aesthetic_employee_id),
  UNIQUE KEY uk_aesthetic_employees_project_id (project_id, aesthetic_employee_id),
  UNIQUE KEY uk_aesthetic_employees_store_scope (project_id, aesthetic_employee_id, aesthetic_store_id),
  UNIQUE KEY uk_aesthetic_employees_department_scope (
    project_id, aesthetic_employee_id, aesthetic_department_id, aesthetic_store_id, organization_id
  ),
  UNIQUE KEY uk_aesthetic_employees_store_no (project_id, aesthetic_store_id, employee_no),
  UNIQUE KEY uk_aesthetic_employees_platform_store (project_id, platform_user_id, aesthetic_store_id),
  KEY idx_aesthetic_employees_department (project_id, aesthetic_department_id, position_type, status),
  CONSTRAINT fk_aesthetic_employees_department
    FOREIGN KEY (project_id, aesthetic_department_id, aesthetic_store_id, organization_id)
    REFERENCES aesthetic_departments(project_id, aesthetic_department_id, aesthetic_store_id, organization_id)
    ON DELETE RESTRICT,
  CONSTRAINT chk_aesthetic_employees_platform_user CHECK (platform_user_id > 0),
  CONSTRAINT chk_aesthetic_employees_position CHECK (
    position_type IN ('STEWARD','CONSULTANT','DOCTOR','NURSE','THERAPIST','ASSISTANT','MANAGER','OPERATIONS')
  ),
  CONSTRAINT chk_aesthetic_employees_status CHECK (status IN ('ACTIVE','INACTIVE','LEFT')),
  CONSTRAINT chk_aesthetic_employees_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE customer_service_assignments (
  customer_service_assignment_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  customer_id BIGINT UNSIGNED NOT NULL,
  customer_ownership_id BIGINT UNSIGNED NOT NULL,
  ownership_store_id BIGINT UNSIGNED NOT NULL,
  aesthetic_employee_id BIGINT UNSIGNED NOT NULL,
  service_role VARCHAR(24) NOT NULL,
  is_primary TINYINT(1) NOT NULL DEFAULT 0,
  effective_at DATETIME(6) NOT NULL,
  effective_until DATETIME(6) NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (customer_service_assignment_id),
  UNIQUE KEY uk_customer_service_assignments_project_id (project_id, customer_service_assignment_id),
  UNIQUE KEY uk_customer_service_assignments_identity (
    project_id, customer_id, aesthetic_employee_id, service_role, effective_at
  ),
  KEY idx_customer_service_assignments_customer (project_id, customer_id, status, service_role, is_primary),
  KEY idx_customer_service_assignments_employee (project_id, aesthetic_employee_id, status, effective_at),
  CONSTRAINT fk_customer_service_assignments_ownership
    FOREIGN KEY (project_id, customer_ownership_id, customer_id, ownership_store_id)
    REFERENCES customer_ownerships(project_id, customer_ownership_id, customer_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  CONSTRAINT fk_customer_service_assignments_employee
    FOREIGN KEY (project_id, aesthetic_employee_id, ownership_store_id)
    REFERENCES aesthetic_employees(project_id, aesthetic_employee_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  CONSTRAINT chk_customer_service_assignments_role CHECK (
    service_role IN ('STEWARD','CONSULTANT','DOCTOR','NURSE','THERAPIST')
  ),
  CONSTRAINT chk_customer_service_assignments_dates CHECK (
    effective_until IS NULL OR effective_until > effective_at
  ),
  CONSTRAINT chk_customer_service_assignments_status CHECK (status IN ('ACTIVE','ENDED')),
  CONSTRAINT chk_customer_service_assignments_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE department_schedules (
  department_schedule_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  aesthetic_store_id BIGINT UNSIGNED NOT NULL,
  aesthetic_department_id BIGINT UNSIGNED NOT NULL,
  shift_definition_id BIGINT UNSIGNED NOT NULL,
  schedule_date DATE NOT NULL,
  required_staff_count INT UNSIGNED NOT NULL,
  notes VARCHAR(1000) NOT NULL DEFAULT '',
  status VARCHAR(24) NOT NULL DEFAULT 'SCHEDULED',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (department_schedule_id),
  UNIQUE KEY uk_department_schedules_project_id (project_id, department_schedule_id),
  UNIQUE KEY uk_department_schedules_plan (
    project_id, aesthetic_department_id, shift_definition_id, schedule_date
  ),
  KEY idx_department_schedules_store_date (project_id, aesthetic_store_id, schedule_date, status),
  CONSTRAINT fk_department_schedules_department
    FOREIGN KEY (project_id, aesthetic_department_id, aesthetic_store_id)
    REFERENCES aesthetic_departments(project_id, aesthetic_department_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  CONSTRAINT fk_department_schedules_shift
    FOREIGN KEY (project_id, shift_definition_id, aesthetic_store_id)
    REFERENCES shift_definitions(project_id, shift_definition_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  CONSTRAINT chk_department_schedules_staff CHECK (required_staff_count > 0),
  CONSTRAINT chk_department_schedules_status CHECK (status IN ('SCHEDULED','CANCELLED')),
  CONSTRAINT chk_department_schedules_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE customer_service_assignment_transfer_batches (
  transfer_batch_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  idempotency_key VARCHAR(128) NOT NULL,
  request_hash CHAR(64) NOT NULL,
  from_employee_id BIGINT UNSIGNED NOT NULL,
  to_employee_id BIGINT UNSIGNED NOT NULL,
  ownership_store_id BIGINT UNSIGNED NOT NULL,
  effective_at DATETIME(6) NOT NULL,
  reason VARCHAR(500) NOT NULL,
  transferred_count INT UNSIGNED NOT NULL DEFAULT 0,
  result_json JSON NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'COMPLETED',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (transfer_batch_id),
  UNIQUE KEY uk_assignment_transfer_batches_project_id (project_id, transfer_batch_id),
  UNIQUE KEY uk_assignment_transfer_batches_idempotency (project_id, idempotency_key),
  KEY idx_assignment_transfer_batches_store (project_id, ownership_store_id, created_at),
  CONSTRAINT fk_assignment_transfer_batches_from_employee
    FOREIGN KEY (project_id, from_employee_id, ownership_store_id)
    REFERENCES aesthetic_employees(project_id, aesthetic_employee_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  CONSTRAINT fk_assignment_transfer_batches_to_employee
    FOREIGN KEY (project_id, to_employee_id, ownership_store_id)
    REFERENCES aesthetic_employees(project_id, aesthetic_employee_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  CONSTRAINT chk_assignment_transfer_batches_employees CHECK (from_employee_id <> to_employee_id),
  CONSTRAINT chk_assignment_transfer_batches_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE employee_schedules
  ADD COLUMN aesthetic_employee_id BIGINT UNSIGNED NULL AFTER shift_definition_id,
  ADD KEY idx_employee_schedules_local_employee (project_id, aesthetic_employee_id, schedule_date, status),
  ADD CONSTRAINT fk_employee_schedules_local_employee
    FOREIGN KEY (project_id, aesthetic_employee_id, aesthetic_store_id)
    REFERENCES aesthetic_employees(project_id, aesthetic_employee_id, aesthetic_store_id)
    ON DELETE RESTRICT;

ALTER TABLE visit_receptions
  ADD COLUMN receptionist_employee_id BIGINT UNSIGNED NULL AFTER appointment_id,
  ADD COLUMN temporary_steward_employee_id BIGINT UNSIGNED NULL AFTER receptionist_employee_id,
  ADD KEY idx_visit_receptions_receptionist (project_id, receptionist_employee_id, arrived_at),
  ADD KEY idx_visit_receptions_temporary_steward (project_id, temporary_steward_employee_id, arrived_at),
  ADD CONSTRAINT fk_visit_receptions_receptionist
    FOREIGN KEY (project_id, receptionist_employee_id, service_store_id)
    REFERENCES aesthetic_employees(project_id, aesthetic_employee_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  ADD CONSTRAINT fk_visit_receptions_temporary_steward
    FOREIGN KEY (project_id, temporary_steward_employee_id, service_store_id)
    REFERENCES aesthetic_employees(project_id, aesthetic_employee_id, aesthetic_store_id)
    ON DELETE RESTRICT;

-- +goose Down
ALTER TABLE visit_receptions
  DROP FOREIGN KEY fk_visit_receptions_temporary_steward,
  DROP FOREIGN KEY fk_visit_receptions_receptionist,
  DROP INDEX idx_visit_receptions_temporary_steward,
  DROP INDEX idx_visit_receptions_receptionist,
  DROP COLUMN temporary_steward_employee_id,
  DROP COLUMN receptionist_employee_id;

ALTER TABLE employee_schedules
  DROP FOREIGN KEY fk_employee_schedules_local_employee,
  DROP INDEX idx_employee_schedules_local_employee,
  DROP COLUMN aesthetic_employee_id;

DROP TABLE department_schedules;
DROP TABLE customer_service_assignment_transfer_batches;
DROP TABLE customer_service_assignments;
DROP TABLE aesthetic_employees;
DROP TABLE aesthetic_departments;

ALTER TABLE aesthetic_stores
  DROP FOREIGN KEY fk_aesthetic_stores_organization,
  DROP INDEX idx_aesthetic_stores_organization,
  DROP INDEX uk_aesthetic_stores_organization_scope,
  DROP COLUMN organization_id;

DROP TABLE aesthetic_organizations;
