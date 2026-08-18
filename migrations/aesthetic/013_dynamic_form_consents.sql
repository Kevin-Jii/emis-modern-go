-- +goose Up
ALTER TABLE consent_templates
  MODIFY COLUMN file_id BIGINT NULL COMMENT 'Optional external platform file identifier for legacy PDF templates',
  MODIFY COLUMN file_sha256 CHAR(64) NULL,
  ADD COLUMN dynamic_form_id VARCHAR(128) NULL AFTER file_sha256,
  ADD COLUMN dynamic_form_version INT UNSIGNED NULL AFTER dynamic_form_id,
  ADD COLUMN definition_snapshot JSON NULL AFTER dynamic_form_version,
  ADD COLUMN definition_sha256 CHAR(64) NULL AFTER definition_snapshot,
  ADD UNIQUE KEY uk_consent_templates_dynamic_form_version (project_id, dynamic_form_id, dynamic_form_version),
  ADD CONSTRAINT chk_consent_templates_source CHECK (
    (file_id IS NOT NULL AND file_sha256 IS NOT NULL AND dynamic_form_id IS NULL)
    OR
    (file_id IS NULL AND file_sha256 IS NULL AND dynamic_form_id IS NOT NULL
      AND dynamic_form_version IS NOT NULL AND definition_snapshot IS NOT NULL AND definition_sha256 IS NOT NULL)
  );

ALTER TABLE consent_signatures
  MODIFY COLUMN file_id BIGINT NULL COMMENT 'Optional external platform signed document identifier for legacy PDF signatures',
  MODIFY COLUMN file_sha256 CHAR(64) NULL,
  ADD COLUMN dynamic_form_id VARCHAR(128) NULL AFTER file_sha256,
  ADD COLUMN dynamic_form_version INT UNSIGNED NULL AFTER dynamic_form_id,
  ADD COLUMN definition_snapshot JSON NULL AFTER dynamic_form_version,
  ADD COLUMN definition_sha256 CHAR(64) NULL AFTER definition_snapshot,
  ADD COLUMN form_data JSON NULL AFTER definition_sha256,
  ADD COLUMN form_data_sha256 CHAR(64) NULL AFTER form_data,
  ADD CONSTRAINT chk_consent_signatures_source CHECK (
    (file_id IS NOT NULL AND file_sha256 IS NOT NULL AND dynamic_form_id IS NULL)
    OR
    (file_id IS NULL AND file_sha256 IS NULL AND dynamic_form_id IS NOT NULL
      AND dynamic_form_version IS NOT NULL AND definition_snapshot IS NOT NULL
      AND definition_sha256 IS NOT NULL AND form_data IS NOT NULL AND form_data_sha256 IS NOT NULL)
  );

-- +goose Down
DROP PROCEDURE IF EXISTS guard_dynamic_form_consent_rollback;
-- +goose StatementBegin
CREATE PROCEDURE guard_dynamic_form_consent_rollback()
BEGIN
  IF EXISTS (SELECT 1 FROM consent_signatures WHERE dynamic_form_id IS NOT NULL LIMIT 1)
     OR EXISTS (SELECT 1 FROM consent_templates WHERE dynamic_form_id IS NOT NULL LIMIT 1) THEN
    SIGNAL SQLSTATE '45000'
      SET MESSAGE_TEXT = 'cannot roll back dynamic-form consent migration while clinical consent data exists';
  END IF;
END;
-- +goose StatementEnd
CALL guard_dynamic_form_consent_rollback();
DROP PROCEDURE guard_dynamic_form_consent_rollback;

ALTER TABLE consent_signatures
  DROP CHECK chk_consent_signatures_source,
  DROP COLUMN form_data_sha256,
  DROP COLUMN form_data,
  DROP COLUMN definition_sha256,
  DROP COLUMN definition_snapshot,
  DROP COLUMN dynamic_form_version,
  DROP COLUMN dynamic_form_id,
  MODIFY COLUMN file_id BIGINT NOT NULL COMMENT 'External platform signed consent file identifier; intentionally no foreign key',
  MODIFY COLUMN file_sha256 CHAR(64) NOT NULL;

ALTER TABLE consent_templates
  DROP CHECK chk_consent_templates_source,
  DROP INDEX uk_consent_templates_dynamic_form_version,
  DROP COLUMN definition_sha256,
  DROP COLUMN definition_snapshot,
  DROP COLUMN dynamic_form_version,
  DROP COLUMN dynamic_form_id,
  MODIFY COLUMN file_id BIGINT NOT NULL COMMENT 'External platform file identifier; intentionally no foreign key',
  MODIFY COLUMN file_sha256 CHAR(64) NOT NULL;
