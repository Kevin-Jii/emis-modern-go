-- +goose Up
ALTER TABLE customers
  ADD COLUMN preferred_name VARCHAR(100) NOT NULL DEFAULT '' AFTER full_name,
  ADD COLUMN wechat_id VARCHAR(100) NOT NULL DEFAULT '' AFTER mobile,
  ADD COLUMN identity_number VARCHAR(100) NOT NULL DEFAULT '' AFTER mpi_patient_id,
  ADD COLUMN membership_level VARCHAR(40) NOT NULL DEFAULT '' AFTER source,
  ADD COLUMN allergy_notes VARCHAR(2000) NOT NULL DEFAULT '' AFTER membership_level,
  ADD COLUMN risk_notes VARCHAR(2000) NOT NULL DEFAULT '' AFTER allergy_notes,
  ADD COLUMN tags_json JSON NULL AFTER risk_notes,
  ADD COLUMN version BIGINT UNSIGNED NOT NULL DEFAULT 1 AFTER status,
  ADD COLUMN mobile_dedupe VARCHAR(50) GENERATED ALWAYS AS (NULLIF(TRIM(mobile), '')) STORED AFTER version,
  ADD KEY idx_customers_project_wechat (project_id, wechat_id),
  ADD UNIQUE KEY uk_customers_project_mobile (project_id, mobile_dedupe),
  ADD CONSTRAINT chk_customers_version CHECK (version > 0);

CREATE TABLE catalog_items (
  catalog_item_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  item_code VARCHAR(64) NOT NULL,
  item_name VARCHAR(200) NOT NULL,
  category_code VARCHAR(64) NOT NULL DEFAULT '',
  description VARCHAR(2000) NOT NULL DEFAULT '',
  price DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  duration_minutes INT UNSIGNED NOT NULL DEFAULT 0,
  tax_category_code VARCHAR(64) NOT NULL DEFAULT '',
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  deleted_at DATETIME(6) NULL,
  PRIMARY KEY (catalog_item_id),
  UNIQUE KEY uk_catalog_items_project_code (project_id, item_code),
  UNIQUE KEY uk_catalog_items_project_id (project_id, catalog_item_id),
  KEY idx_catalog_items_project_category (project_id, category_code, status),
  KEY idx_catalog_items_project_name (project_id, item_name),
  CONSTRAINT chk_catalog_items_duration CHECK (duration_minutes <= 1440),
  CONSTRAINT chk_catalog_items_price CHECK (price >= 0),
  CONSTRAINT chk_catalog_items_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE packages (
  package_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  package_code VARCHAR(64) NOT NULL,
  package_name VARCHAR(200) NOT NULL,
  description VARCHAR(2000) NOT NULL DEFAULT '',
  price DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  valid_days INT UNSIGNED NOT NULL DEFAULT 0,
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  deleted_at DATETIME(6) NULL,
  PRIMARY KEY (package_id),
  UNIQUE KEY uk_packages_project_code (project_id, package_code),
  UNIQUE KEY uk_packages_project_id (project_id, package_id),
  KEY idx_packages_project_status (project_id, status, updated_at),
  CONSTRAINT chk_packages_price CHECK (price >= 0),
  CONSTRAINT chk_packages_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE package_items (
  package_item_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  package_id BIGINT UNSIGNED NOT NULL,
  catalog_item_id BIGINT UNSIGNED NOT NULL,
  quantity DECIMAL(12,2) UNSIGNED NOT NULL DEFAULT 1,
  unit_price DECIMAL(18,2) NOT NULL DEFAULT 0.00 COMMENT 'Price snapshot in CNY',
  sort_order INT NOT NULL DEFAULT 0,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (package_item_id),
  UNIQUE KEY uk_package_items_project_id (project_id, package_item_id),
  UNIQUE KEY uk_package_items_catalog (project_id, package_id, catalog_item_id),
  KEY idx_package_items_catalog (project_id, catalog_item_id),
  CONSTRAINT fk_package_items_package FOREIGN KEY (project_id, package_id)
    REFERENCES packages(project_id, package_id) ON DELETE CASCADE,
  CONSTRAINT fk_package_items_catalog FOREIGN KEY (project_id, catalog_item_id)
    REFERENCES catalog_items(project_id, catalog_item_id) ON DELETE RESTRICT,
  CONSTRAINT chk_package_items_quantity CHECK (quantity > 0),
  CONSTRAINT chk_package_items_price CHECK (unit_price >= 0),
  CONSTRAINT chk_package_items_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS package_items;
DROP TABLE IF EXISTS packages;
DROP TABLE IF EXISTS catalog_items;

ALTER TABLE customers
  DROP CONSTRAINT chk_customers_version,
  DROP INDEX uk_customers_project_mobile,
  DROP INDEX idx_customers_project_wechat,
  DROP COLUMN mobile_dedupe,
  DROP COLUMN version,
  DROP COLUMN tags_json,
  DROP COLUMN risk_notes,
  DROP COLUMN allergy_notes,
  DROP COLUMN membership_level,
  DROP COLUMN identity_number,
  DROP COLUMN wechat_id,
  DROP COLUMN preferred_name;
