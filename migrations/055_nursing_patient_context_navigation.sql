ALTER TABLE project_business_application_menus
  ADD COLUMN navigation_visible TINYINT(1) NOT NULL DEFAULT 1 AFTER enabled,
  ADD COLUMN patient_context_required TINYINT(1) NOT NULL DEFAULT 0 AFTER navigation_visible;

UPDATE project_business_application_menus menu
JOIN project_business_applications application
  ON application.application_id = menu.application_id
 AND application.project_id = menu.project_id
SET menu.navigation_visible = 0,
    menu.patient_context_required = 1,
    menu.version = menu.version + 1
WHERE application.application_key = 'nursing-management'
  AND menu.menu_key IN (
    'nursing-assessment',
    'nursing-records',
    'nursing-handover',
    'nursing-links'
  );

INSERT INTO project_business_application_menus(
  project_id, application_id, menu_key, title, path, component_key,
  icon_key, group_name, permission_module, order_num, enabled,
  navigation_visible, patient_context_required
)
SELECT p.project_id, application.application_id, seed.menu_key, seed.title,
  seed.path, seed.component_key, seed.icon_key, '患者护理单',
  seed.permission_module, seed.order_num, 1, 0, 1
FROM projects p
JOIN project_business_applications application
  ON application.project_id = p.project_id
 AND application.application_key = 'nursing-management'
JOIN (
  SELECT 'nursing-system-assessment' AS menu_key, '系统评估' AS title,
    '/menu_manage_nursing_nursing_sys_assessment' AS path,
    'nursing-assessment' AS component_key, 'data-analysis' AS icon_key,
    'NURSING_SYSTEM_ASSESSMENT' AS permission_module, 40 AS order_num
  UNION ALL
  SELECT 'nursing-drug-registration', '毒麻药品登记',
    '/menu_manage_nursing_nursing_drug_registration',
    'nursing-records', 'collection', 'NURSING_DRUG_REGISTRATION', 60
) seed ON 1 = 1
WHERE p.system_id = '2001705'
  AND p.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_business_application_menus existing
    WHERE existing.project_id = p.project_id
      AND existing.path = seed.path
  );

UPDATE project_business_applications
SET description = '患者护理评估、记录、交接与专项护理单',
    version = version + 1
WHERE application_key = 'nursing-management';

UPDATE project_menus menu
JOIN projects project ON project.project_id = menu.project_id
SET menu.visible = '1'
WHERE project.system_id = '2001705'
  AND menu.module_code IN (
  'NURSING_CONDITION_RECORD',
  'NURSING_HANDOVER',
  'NURSING_DRUG_REGISTRATION',
  'NURSING_SHEET_ASSESSMENT',
  'NURSING_SYSTEM_ASSESSMENT',
  'NURSING_EXTERNAL_LINK'
);
