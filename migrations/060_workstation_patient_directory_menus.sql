-- Add the shared patient directory as a real menu in both workstations.
-- The page and every patient operation use the PATIENT permission module.

INSERT INTO project_business_application_menus(
  project_id, application_id, menu_key, title, path, component_key,
  icon_key, group_name, permission_module, order_num, enabled,
  navigation_visible, patient_context_required
)
SELECT
  project.project_id,
  application.application_id,
  seed.menu_key,
  '患者列表',
  seed.path,
  seed.component_key,
  'list',
  seed.group_name,
  'PATIENT',
  5,
  1,
  1,
  0
FROM projects AS project
JOIN project_business_applications AS application
  ON application.project_id = project.project_id
JOIN (
  SELECT
    'doctor-workstation' AS application_key,
    'doctor-patient-directory' AS menu_key,
    '/doctor/patients' AS path,
    'doctor-patient-directory' AS component_key,
    '诊疗工作台' AS group_name
  UNION ALL
  SELECT
    'nurse-workstation',
    'nurse-patient-directory',
    '/nurse/patients',
    'nurse-patient-directory',
    '患者管理'
) AS seed
  ON seed.application_key = application.application_key
WHERE project.system_id = '2001705'
  AND project.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_business_application_menus AS existing
    WHERE existing.project_id = project.project_id
      AND (
        existing.path = seed.path
        OR (
          existing.application_id = application.application_id
          AND existing.menu_key = seed.menu_key
        )
      )
  );

UPDATE project_business_application_menus AS menu
JOIN project_business_applications AS application
  ON application.application_id = menu.application_id
 AND application.project_id = menu.project_id
SET
  menu.title = '患者列表',
  menu.component_key = CASE application.application_key
    WHEN 'doctor-workstation' THEN 'doctor-patient-directory'
    WHEN 'nurse-workstation' THEN 'nurse-patient-directory'
  END,
  menu.permission_module = 'PATIENT',
  menu.enabled = 1,
  menu.navigation_visible = 1,
  menu.patient_context_required = 0
WHERE (
    application.application_key = 'doctor-workstation'
    AND (menu.menu_key = 'doctor-patient-directory' OR menu.path = '/doctor/patients')
  ) OR (
    application.application_key = 'nurse-workstation'
    AND (menu.menu_key = 'nurse-patient-directory' OR menu.path = '/nurse/patients')
  );

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  project.project_id,
  parent.menu_id,
  '患者列表',
  seed.path,
  seed.component,
  'C',
  'PATIENT',
  CONCAT(project.project_id, ':PATIENT:0000'),
  'UsersRound',
  5,
  '0',
  '0'
FROM projects AS project
JOIN project_menus AS parent
  ON parent.project_id = project.project_id
 AND parent.menu_type = 'M'
JOIN (
  SELECT
    'doctor' AS parent_path,
    'doctor/patients' AS path,
    'doctor-patient-directory' AS component
  UNION ALL
  SELECT
    'nurse',
    'nurse/patients',
    'nurse-patient-directory'
) AS seed
  ON seed.parent_path = parent.path
WHERE project.system_id = '2001705'
  AND project.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = project.project_id
      AND existing.path = seed.path
  );

UPDATE project_menus AS menu
SET
  menu.menu_name = '患者列表',
  menu.component = CASE menu.path
    WHEN 'doctor/patients' THEN 'doctor-patient-directory'
    WHEN 'nurse/patients' THEN 'nurse-patient-directory'
  END,
  menu.menu_type = 'C',
  menu.module_code = 'PATIENT',
  menu.permission_code = CONCAT(menu.project_id, ':PATIENT:0000'),
  menu.visible = '0',
  menu.status = '0'
WHERE menu.path IN ('doctor/patients', 'nurse/patients');

-- Existing workstation roles receive the same operation mask and validity
-- window on the new patient menu. Explicit grants already configured by an
-- administrator are preserved.
INSERT IGNORE INTO role_menu_permissions(
  role_id, menu_id, permission_mask, valid_from, valid_until
)
SELECT
  source_grant.role_id,
  target_menu.menu_id,
  source_grant.permission_mask,
  source_grant.valid_from,
  source_grant.valid_until
FROM role_menu_permissions AS source_grant
JOIN project_menus AS source_menu
  ON source_menu.menu_id = source_grant.menu_id
JOIN project_menus AS target_menu
  ON target_menu.project_id = source_menu.project_id
 AND target_menu.path = 'doctor/patients'
WHERE source_menu.path = 'doctor/orders';

INSERT IGNORE INTO role_menu_permissions(
  role_id, menu_id, permission_mask, valid_from, valid_until
)
SELECT
  source_grant.role_id,
  target_menu.menu_id,
  source_grant.permission_mask,
  source_grant.valid_from,
  source_grant.valid_until
FROM role_menu_permissions AS source_grant
JOIN project_menus AS source_menu
  ON source_menu.menu_id = source_grant.menu_id
JOIN project_menus AS target_menu
  ON target_menu.project_id = source_menu.project_id
 AND target_menu.path = 'nurse/patients'
WHERE source_menu.path = 'nurse/order-execution';
