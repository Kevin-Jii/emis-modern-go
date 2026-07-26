-- Model application navigation as real directory/page nodes and keep custom
-- button codes append-only in a dedicated table.

ALTER TABLE project_business_application_menus
  MODIFY COLUMN path VARCHAR(180) NULL,
  MODIFY COLUMN component_key VARCHAR(64) NOT NULL DEFAULT '',
  ADD COLUMN parent_menu_id BIGINT NULL AFTER application_id,
  ADD COLUMN node_type VARCHAR(16) NOT NULL DEFAULT 'PAGE' AFTER parent_menu_id,
  ADD COLUMN permission_mask BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER permission_module,
  ADD KEY idx_project_business_menu_parent (project_id, application_id, parent_menu_id);

CREATE TABLE IF NOT EXISTS project_business_application_menu_buttons (
  button_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  menu_id BIGINT NOT NULL,
  button_code VARCHAR(64) NOT NULL,
  button_name VARCHAR(80) NOT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_project_business_menu_button_code (project_id, menu_id, button_code),
  KEY idx_project_business_menu_button (project_id, menu_id, button_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- The former nursing-management application is now part of the nurse
-- workstation. Route paths and permission modules remain unchanged.
UPDATE project_business_application_menus AS menu
JOIN project_business_applications AS source_application
  ON source_application.application_id = menu.application_id
 AND source_application.project_id = menu.project_id
JOIN project_business_applications AS target_application
  ON target_application.project_id = source_application.project_id
 AND target_application.application_key = 'nurse-workstation'
SET menu.application_id = target_application.application_id
WHERE source_application.application_key = 'nursing-management';

UPDATE project_business_applications AS application
SET application.enabled = 0
WHERE application.application_key = 'nursing-management'
  AND NOT EXISTS (
    SELECT 1
    FROM project_business_application_menus AS menu
    WHERE menu.project_id = application.project_id
      AND menu.application_id = application.application_id
  );

-- Convert every existing business group into a stable directory node. CRC32
-- keeps the generated key symbolic and deterministic for existing Chinese names.
INSERT INTO project_business_application_menus (
  project_id, application_id, parent_menu_id, node_type, menu_key, title,
  path, component_key, icon_key, group_name, permission_module,
  permission_mask, order_num, enabled, navigation_visible,
  patient_context_required
)
SELECT
  grouped.project_id,
  grouped.application_id,
  NULL,
  'DIRECTORY',
  CONCAT('directory-', LOWER(HEX(CRC32(grouped.group_name)))),
  grouped.group_name,
  NULL,
  '',
  'collection',
  '',
  '',
  0,
  GREATEST(grouped.first_order - 1, 0),
  1,
  1,
  0
FROM (
  SELECT project_id, application_id, group_name, MIN(order_num) AS first_order
  FROM project_business_application_menus
  WHERE node_type = 'PAGE' AND group_name <> ''
  GROUP BY project_id, application_id, group_name
) AS grouped
WHERE NOT EXISTS (
  SELECT 1
  FROM project_business_application_menus AS directory
  WHERE directory.project_id = grouped.project_id
    AND directory.application_id = grouped.application_id
    AND directory.node_type = 'DIRECTORY'
    AND directory.title = grouped.group_name
);

UPDATE project_business_application_menus AS page
JOIN project_business_application_menus AS directory
  ON directory.project_id = page.project_id
 AND directory.application_id = page.application_id
 AND directory.node_type = 'DIRECTORY'
 AND directory.title = page.group_name
SET page.parent_menu_id = directory.menu_id
WHERE page.node_type = 'PAGE'
  AND page.parent_menu_id IS NULL;
