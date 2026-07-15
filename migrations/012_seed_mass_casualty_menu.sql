-- Seed the Vue 3 group-injury event page into each EMIS business project.
-- The child menu owns the PRE_TRIAGE_INJURY permission module used by the REST API.

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id,
  0,
  '预检分诊',
  'pre-triage',
  'Layout',
  'M',
  'PRE_TRIAGE',
  CONCAT(p.project_id, ':PRE_TRIAGE:0000'),
  'Siren',
  20,
  '0',
  '0'
FROM projects p
WHERE p.system_id = '2001705'
  AND p.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus pm
    WHERE pm.project_id = p.project_id
      AND pm.menu_type = 'M'
      AND pm.path = 'pre-triage'
  );

UPDATE project_menus pm
JOIN projects p ON p.project_id = pm.project_id AND p.system_id = '2001705'
SET
  pm.module_code = 'PRE_TRIAGE',
  pm.permission_code = CONCAT(pm.project_id, ':PRE_TRIAGE:0000')
WHERE pm.menu_type = 'M'
  AND pm.path = 'pre-triage';

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id,
  parent.menu_id,
  '群伤事件',
  'pre-triage/injury',
  'menu-pre-examination-triage/pre-triage-injury/index.vue',
  'C',
  'PRE_TRIAGE_INJURY',
  CONCAT(p.project_id, ':PRE_TRIAGE_INJURY:0000'),
  'TriangleAlert',
  10,
  '0',
  '0'
FROM projects p
JOIN project_menus parent
  ON parent.project_id = p.project_id
 AND parent.menu_type = 'M'
 AND parent.path = 'pre-triage'
WHERE p.system_id = '2001705'
  AND p.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus pm
    WHERE pm.project_id = p.project_id
      AND pm.menu_type = 'C'
      AND pm.path = 'pre-triage/injury'
  );

UPDATE project_menus pm
JOIN projects p ON p.project_id = pm.project_id AND p.system_id = '2001705'
SET
  pm.module_code = 'PRE_TRIAGE_INJURY',
  pm.permission_code = CONCAT(pm.project_id, ':PRE_TRIAGE_INJURY:0000'),
  pm.component = 'menu-pre-examination-triage/pre-triage-injury/index.vue'
WHERE pm.menu_type = 'C'
  AND pm.path = 'pre-triage/injury';
