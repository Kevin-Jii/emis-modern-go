-- Map the read-only pre-triage patient list to the project patient REST page.
-- Patient details, editing, printing, and outcome writes remain separate legacy work.

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id,
  parent.menu_id,
  '预检患者列表',
  'pre-triage/patients',
  'menu-pre-examination-triage/pre-triage-patient/patient-list/index.vue',
  'C',
  'PATIENT',
  CONCAT(p.project_id, ':PATIENT:0000'),
  'UsersRound',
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
      AND pm.path = 'pre-triage/patients'
  );

UPDATE project_menus pm
JOIN projects p ON p.project_id = pm.project_id AND p.system_id = '2001705'
SET
  pm.module_code = 'PATIENT',
  pm.permission_code = CONCAT(pm.project_id, ':PATIENT:0000'),
  pm.component = 'menu-pre-examination-triage/pre-triage-patient/patient-list/index.vue'
WHERE pm.menu_type = 'C'
  AND pm.path = 'pre-triage/patients';
