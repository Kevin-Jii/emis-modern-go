ALTER TABLE document_templates
  ADD COLUMN header_html MEDIUMTEXT NULL AFTER margins_json,
  ADD COLUMN footer_html MEDIUMTEXT NULL AFTER header_html;
