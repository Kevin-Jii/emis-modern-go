ALTER TABLE document_templates
  ADD COLUMN template_type VARCHAR(100) NOT NULL DEFAULT '' AFTER description,
  ADD COLUMN department_id BIGINT NOT NULL DEFAULT 0 AFTER template_type,
  ADD COLUMN department_name VARCHAR(200) NOT NULL DEFAULT '' AFTER department_id,
  ADD COLUMN sort_order INT NOT NULL DEFAULT 0 AFTER department_name,
  ADD COLUMN enabled TINYINT(1) NOT NULL DEFAULT 1 AFTER sort_order,
  ADD COLUMN protected_fields_json JSON NULL AFTER enabled,
  ADD KEY idx_document_templates_project_maintenance
    (project_id, enabled, template_type, department_id, sort_order, template_id);

UPDATE document_templates
SET protected_fields_json = JSON_ARRAY()
WHERE protected_fields_json IS NULL;
