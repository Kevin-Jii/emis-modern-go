-- +goose Up
CREATE TABLE resources (
  resource_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  resource_code VARCHAR(64) NOT NULL,
  resource_type VARCHAR(32) NOT NULL,
  resource_name VARCHAR(200) NOT NULL,
  external_user_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  department_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform department identifier; intentionally no foreign key',
  location VARCHAR(200) NOT NULL DEFAULT '',
  slot_minutes INT UNSIGNED NOT NULL DEFAULT 15,
  capacity INT UNSIGNED NOT NULL DEFAULT 1,
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  deleted_at DATETIME(6) NULL,
  PRIMARY KEY (resource_id),
  UNIQUE KEY uk_resources_project_code (project_id, resource_code),
  UNIQUE KEY uk_resources_project_id (project_id, resource_id),
  KEY idx_resources_project_type (project_id, resource_type, status),
  KEY idx_resources_external_user (project_id, external_user_id, status),
  CONSTRAINT chk_resources_slot_minutes CHECK (slot_minutes BETWEEN 5 AND 1440),
  CONSTRAINT chk_resources_capacity CHECK (capacity > 0),
  CONSTRAINT chk_resources_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE appointments
  MODIFY COLUMN status VARCHAR(24) NOT NULL DEFAULT 'REQUESTED',
  ADD COLUMN consultant_user_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key' AFTER provider_user_id,
  ADD COLUMN checked_in_at DATETIME(6) NULL AFTER status,
  ADD COLUMN completed_at DATETIME(6) NULL AFTER checked_in_at,
  ADD COLUMN cancelled_at DATETIME(6) NULL AFTER completed_at,
  ADD COLUMN cancellation_reason VARCHAR(500) NOT NULL DEFAULT '' AFTER cancelled_at,
  ADD COLUMN version BIGINT UNSIGNED NOT NULL DEFAULT 1 AFTER cancellation_reason,
  ADD UNIQUE KEY uk_appointments_project_id (project_id, appointment_id),
  ADD CONSTRAINT chk_appointments_time CHECK (scheduled_end > scheduled_start),
  ADD CONSTRAINT chk_appointments_version CHECK (version > 0);

CREATE TABLE appointment_resources (
  appointment_resource_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  appointment_id BIGINT UNSIGNED NOT NULL,
  resource_id BIGINT UNSIGNED NOT NULL,
  reservation_status VARCHAR(24) NOT NULL DEFAULT 'BOOKED',
  held_until DATETIME(6) NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (appointment_resource_id),
  UNIQUE KEY uk_appointment_resources_project_id (project_id, appointment_resource_id),
  UNIQUE KEY uk_appointment_resources_binding (project_id, appointment_id, resource_id),
  UNIQUE KEY uk_appointment_resources_scope (project_id, appointment_resource_id, appointment_id, resource_id),
  KEY idx_appointment_resources_resource (project_id, resource_id, reservation_status),
  CONSTRAINT fk_appointment_resources_appointment FOREIGN KEY (project_id, appointment_id)
    REFERENCES appointments(project_id, appointment_id) ON DELETE CASCADE,
  CONSTRAINT fk_appointment_resources_resource FOREIGN KEY (project_id, resource_id)
    REFERENCES resources(project_id, resource_id) ON DELETE RESTRICT,
  CONSTRAINT chk_appointment_resources_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE appointment_resource_slots (
  slot_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  appointment_resource_id BIGINT UNSIGNED NOT NULL,
  appointment_id BIGINT UNSIGNED NOT NULL,
  resource_id BIGINT UNSIGNED NOT NULL,
  slot_start DATETIME(6) NOT NULL,
  slot_end DATETIME(6) NOT NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (slot_id),
  UNIQUE KEY uk_appointment_slots_project_id (project_id, slot_id),
  UNIQUE KEY uk_appointment_slots_resource_time (project_id, resource_id, slot_start),
  KEY idx_appointment_slots_appointment (project_id, appointment_id, slot_start),
  CONSTRAINT fk_appointment_slots_binding
    FOREIGN KEY (project_id, appointment_resource_id, appointment_id, resource_id)
    REFERENCES appointment_resources(project_id, appointment_resource_id, appointment_id, resource_id)
    ON DELETE CASCADE,
  CONSTRAINT chk_appointment_slots_time CHECK (slot_end > slot_start),
  CONSTRAINT chk_appointment_slots_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='Materialize every resource slot covered by an appointment; the unique key rejects concurrent overlap';

ALTER TABLE treatment_plans
  ADD COLUMN appointment_id BIGINT UNSIGNED NULL AFTER customer_id,
  ADD COLUMN consultant_user_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key' AFTER owner_user_id,
  ADD COLUMN valid_until DATE NULL AFTER consultant_user_id,
  ADD COLUMN approved_at DATETIME(6) NULL AFTER valid_until,
  ADD UNIQUE KEY uk_treatment_plans_project_id (project_id, treatment_plan_id),
  ADD KEY idx_treatment_plans_appointment (project_id, appointment_id),
  ADD CONSTRAINT fk_treatment_plans_appointment FOREIGN KEY (project_id, appointment_id)
    REFERENCES appointments(project_id, appointment_id) ON DELETE RESTRICT,
  ADD CONSTRAINT chk_treatment_plans_version CHECK (version > 0);

CREATE TABLE treatment_plan_items (
  treatment_plan_item_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  treatment_plan_id BIGINT UNSIGNED NOT NULL,
  catalog_item_id BIGINT UNSIGNED NOT NULL,
  package_id BIGINT UNSIGNED NULL,
  quantity DECIMAL(12,2) UNSIGNED NOT NULL DEFAULT 1,
  list_price DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  discount DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  final_price DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  notes VARCHAR(1000) NOT NULL DEFAULT '',
  sort_order INT NOT NULL DEFAULT 0,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (treatment_plan_item_id),
  UNIQUE KEY uk_treatment_plan_items_project_id (project_id, treatment_plan_item_id),
  KEY idx_treatment_plan_items_plan (project_id, treatment_plan_id, sort_order),
  KEY idx_treatment_plan_items_catalog (project_id, catalog_item_id),
  KEY idx_treatment_plan_items_package (project_id, package_id),
  CONSTRAINT fk_treatment_plan_items_plan FOREIGN KEY (project_id, treatment_plan_id)
    REFERENCES treatment_plans(project_id, treatment_plan_id) ON DELETE CASCADE,
  CONSTRAINT fk_treatment_plan_items_catalog FOREIGN KEY (project_id, catalog_item_id)
    REFERENCES catalog_items(project_id, catalog_item_id) ON DELETE RESTRICT,
  CONSTRAINT fk_treatment_plan_items_package FOREIGN KEY (project_id, package_id)
    REFERENCES packages(project_id, package_id) ON DELETE RESTRICT,
  CONSTRAINT chk_treatment_plan_items_quantity CHECK (quantity > 0),
  CONSTRAINT chk_treatment_plan_items_price CHECK (
    list_price >= 0 AND discount >= 0 AND final_price >= 0
    AND discount <= list_price AND final_price = list_price - discount
  ),
  CONSTRAINT chk_treatment_plan_items_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS treatment_plan_items;

ALTER TABLE treatment_plans
  DROP CONSTRAINT chk_treatment_plans_version,
  DROP FOREIGN KEY fk_treatment_plans_appointment,
  DROP INDEX idx_treatment_plans_appointment,
  DROP INDEX uk_treatment_plans_project_id,
  DROP COLUMN approved_at,
  DROP COLUMN valid_until,
  DROP COLUMN consultant_user_id,
  DROP COLUMN appointment_id;

DROP TABLE IF EXISTS appointment_resource_slots;
DROP TABLE IF EXISTS appointment_resources;

ALTER TABLE appointments
  DROP CONSTRAINT chk_appointments_version,
  DROP CONSTRAINT chk_appointments_time,
  DROP INDEX uk_appointments_project_id,
  DROP COLUMN version,
  DROP COLUMN cancellation_reason,
  DROP COLUMN cancelled_at,
  DROP COLUMN completed_at,
  DROP COLUMN checked_in_at,
  DROP COLUMN consultant_user_id;

ALTER TABLE appointments
  MODIFY COLUMN status VARCHAR(24) NOT NULL DEFAULT 'SCHEDULED';

DROP TABLE IF EXISTS resources;
