-- +goose Up
CREATE TABLE treatment_records (
  treatment_record_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  record_no VARCHAR(64) NOT NULL,
  customer_id BIGINT UNSIGNED NOT NULL,
  appointment_id BIGINT UNSIGNED NULL,
  order_item_id BIGINT UNSIGNED NULL,
  treatment_plan_item_id BIGINT UNSIGNED NULL,
  catalog_item_id BIGINT UNSIGNED NOT NULL,
  practitioner_user_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  assistant_user_ids_json JSON NULL COMMENT 'External platform user identifiers; intentionally no foreign key',
  treatment_started_at DATETIME(6) NOT NULL,
  treatment_ended_at DATETIME(6) NULL,
  treatment_site VARCHAR(200) NOT NULL DEFAULT '',
  parameters_json JSON NULL,
  procedure_notes TEXT NULL,
  outcome_notes TEXT NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'DRAFT',
  signed_at DATETIME(6) NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (treatment_record_id),
  UNIQUE KEY uk_treatment_records_project_no (project_id, record_no),
  UNIQUE KEY uk_treatment_records_project_id (project_id, treatment_record_id),
  KEY idx_treatment_records_customer_time (project_id, customer_id, treatment_started_at),
  KEY idx_treatment_records_appointment (project_id, appointment_id),
  KEY idx_treatment_records_order_item (project_id, order_item_id),
  KEY idx_treatment_records_plan_item (project_id, treatment_plan_item_id),
  KEY idx_treatment_records_catalog (project_id, catalog_item_id),
  CONSTRAINT fk_treatment_records_customer FOREIGN KEY (project_id, customer_id)
    REFERENCES customers(project_id, customer_id) ON DELETE RESTRICT,
  CONSTRAINT fk_treatment_records_appointment FOREIGN KEY (project_id, appointment_id)
    REFERENCES appointments(project_id, appointment_id) ON DELETE RESTRICT,
  CONSTRAINT fk_treatment_records_order_item FOREIGN KEY (project_id, order_item_id)
    REFERENCES order_items(project_id, order_item_id) ON DELETE RESTRICT,
  CONSTRAINT fk_treatment_records_plan_item FOREIGN KEY (project_id, treatment_plan_item_id)
    REFERENCES treatment_plan_items(project_id, treatment_plan_item_id) ON DELETE RESTRICT,
  CONSTRAINT fk_treatment_records_catalog FOREIGN KEY (project_id, catalog_item_id)
    REFERENCES catalog_items(project_id, catalog_item_id) ON DELETE RESTRICT,
  CONSTRAINT chk_treatment_records_time CHECK (
    treatment_ended_at IS NULL OR treatment_ended_at >= treatment_started_at
  ),
  CONSTRAINT chk_treatment_records_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE treatment_signatures (
  treatment_signature_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  treatment_record_id BIGINT UNSIGNED NOT NULL,
  signer_role VARCHAR(40) NOT NULL,
  signer_user_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  signer_name VARCHAR(100) NOT NULL,
  signature_method VARCHAR(40) NOT NULL,
  signature_digest CHAR(64) NOT NULL,
  signed_content_hash CHAR(64) NOT NULL,
  signer_ip VARCHAR(64) NOT NULL,
  user_agent VARCHAR(500) NOT NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'VALID',
  signed_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  revoked_at DATETIME(6) NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (treatment_signature_id),
  UNIQUE KEY uk_treatment_signatures_project_id (project_id, treatment_signature_id),
  UNIQUE KEY uk_treatment_signatures_digest (project_id, treatment_record_id, signer_role, signature_digest),
  KEY idx_treatment_signatures_record (project_id, treatment_record_id, signed_at),
  CONSTRAINT fk_treatment_signatures_record FOREIGN KEY (project_id, treatment_record_id)
    REFERENCES treatment_records(project_id, treatment_record_id) ON DELETE RESTRICT,
  CONSTRAINT chk_treatment_signatures_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE treatment_corrections (
  treatment_correction_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  treatment_record_id BIGINT UNSIGNED NOT NULL,
  correction_no VARCHAR(64) NOT NULL,
  reason VARCHAR(1000) NOT NULL,
  before_json JSON NOT NULL,
  after_json JSON NOT NULL,
  requested_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  approved_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  status VARCHAR(24) NOT NULL DEFAULT 'PENDING',
  requested_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  approved_at DATETIME(6) NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (treatment_correction_id),
  UNIQUE KEY uk_treatment_corrections_project_no (project_id, correction_no),
  UNIQUE KEY uk_treatment_corrections_project_id (project_id, treatment_correction_id),
  KEY idx_treatment_corrections_record (project_id, treatment_record_id, requested_at),
  KEY idx_treatment_corrections_status (project_id, status, requested_at),
  CONSTRAINT fk_treatment_corrections_record FOREIGN KEY (project_id, treatment_record_id)
    REFERENCES treatment_records(project_id, treatment_record_id) ON DELETE RESTRICT,
  CONSTRAINT chk_treatment_corrections_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE follow_ups (
  follow_up_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  customer_id BIGINT UNSIGNED NOT NULL,
  treatment_record_id BIGINT UNSIGNED NULL,
  follow_up_type VARCHAR(40) NOT NULL,
  channel VARCHAR(32) NOT NULL DEFAULT '',
  due_at DATETIME(6) NOT NULL,
  assignee_user_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  status VARCHAR(24) NOT NULL DEFAULT 'PENDING',
  outcome VARCHAR(2000) NOT NULL DEFAULT '',
  completed_at DATETIME(6) NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (follow_up_id),
  UNIQUE KEY uk_follow_ups_project_id (project_id, follow_up_id),
  KEY idx_follow_ups_customer_due (project_id, customer_id, due_at),
  KEY idx_follow_ups_assignee_due (project_id, assignee_user_id, status, due_at),
  KEY idx_follow_ups_record (project_id, treatment_record_id),
  CONSTRAINT fk_follow_ups_customer FOREIGN KEY (project_id, customer_id)
    REFERENCES customers(project_id, customer_id) ON DELETE RESTRICT,
  CONSTRAINT fk_follow_ups_record FOREIGN KEY (project_id, treatment_record_id)
    REFERENCES treatment_records(project_id, treatment_record_id) ON DELETE RESTRICT,
  CONSTRAINT chk_follow_ups_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS follow_ups;
DROP TABLE IF EXISTS treatment_corrections;
DROP TABLE IF EXISTS treatment_signatures;
DROP TABLE IF EXISTS treatment_records;
