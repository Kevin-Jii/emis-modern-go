-- Seed the project-level triage timeout rules page.
-- Its API permission module is shared with the legacy PRE_TRIAGE_REMINDER page.

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id,
  parent.menu_id,
  '分诊分级',
  'pre-triage/grade',
  'menu-pre-examination-triage/pre-triage-grade/index.vue',
  'C',
  'PRE_TRIAGE_REMINDER',
  CONCAT(p.project_id, ':PRE_TRIAGE_REMINDER:0000'),
  'AlarmClock',
  20,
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
      AND pm.path = 'pre-triage/grade'
  );

UPDATE project_menus pm
JOIN projects p ON p.project_id = pm.project_id AND p.system_id = '2001705'
SET
  pm.module_code = 'PRE_TRIAGE_REMINDER',
  pm.permission_code = CONCAT(pm.project_id, ':PRE_TRIAGE_REMINDER:0000'),
  pm.component = 'menu-pre-examination-triage/pre-triage-grade/index.vue'
WHERE pm.menu_type = 'C'
  AND pm.path = 'pre-triage/grade';
