-- +goose Up
CREATE TABLE treatment_attachments (
  treatment_attachment_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  treatment_record_id BIGINT UNSIGNED NOT NULL,
  file_id BIGINT NOT NULL COMMENT 'External platform file identifier; intentionally no foreign key',
  file_sha256 CHAR(64) NOT NULL,
  purpose VARCHAR(40) NOT NULL,
  business_type VARCHAR(40) NOT NULL DEFAULT 'TREATMENT',
  business_id BIGINT UNSIGNED NOT NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (treatment_attachment_id),
  UNIQUE KEY uk_treatment_attachments_project_id (project_id, treatment_attachment_id),
  UNIQUE KEY uk_treatment_attachments_evidence (project_id, treatment_record_id, file_id, purpose),
  KEY idx_treatment_attachments_business (project_id, business_type, business_id),
  CONSTRAINT fk_treatment_attachments_record FOREIGN KEY (project_id, treatment_record_id)
    REFERENCES treatment_records(project_id, treatment_record_id) ON DELETE RESTRICT,
  CONSTRAINT chk_treatment_attachments_business CHECK (
    business_type = 'TREATMENT' AND business_id = treatment_record_id
  ),
  CONSTRAINT chk_treatment_attachments_purpose CHECK (
    purpose IN ('CONSENT', 'BEFORE_PHOTO', 'AFTER_PHOTO', 'CLINICAL_DOCUMENT')
  ),
  CONSTRAINT chk_treatment_attachments_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS treatment_attachments;
