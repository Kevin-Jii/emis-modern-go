-- Expose the read-only green-channel patient list through the shared patient resource.
-- Legacy green-channel metadata editing remains outside this menu until its fields are normalized.

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id,
  parent.menu_id,
  '绿色通道',
  'pre-triage/greenway',
  'menu-room-preTriage/preTriage-greenWay/index.vue',
  'C',
  'PATIENT',
  CONCAT(p.project_id, ':PATIENT:0000'),
  'TrafficCone',
  30,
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
      AND pm.path = 'pre-triage/greenway'
  );

UPDATE project_menus pm
JOIN projects p ON p.project_id = pm.project_id AND p.system_id = '2001705'
SET
  pm.module_code = 'PATIENT',
  pm.permission_code = CONCAT(pm.project_id, ':PATIENT:0000'),
  pm.component = 'menu-room-preTriage/preTriage-greenWay/index.vue'
WHERE pm.menu_type = 'C'
  AND pm.path = 'pre-triage/greenway';
