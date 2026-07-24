-- Register the dynamic form designer in the System Settings application.
-- The component key is resolved by the frontend application registry.

INSERT INTO project_business_application_menus (
  project_id,
  application_id,
  menu_key,
  title,
  path,
  component_key,
  icon_key,
  group_name,
  permission_module,
  order_num,
  enabled,
  navigation_visible,
  patient_context_required
)
SELECT
  application.project_id,
  application.application_id,
  'settings-dynamic-forms',
  '动态表单',
  '/system/dynamic-forms',
  'dynamic-form-designer',
  'memo',
  '应用中心',
  'DYNAMIC_FORM_DESIGNER',
  15,
  1,
  1,
  0
FROM project_business_applications AS application
WHERE application.application_key = 'system-settings'
  AND NOT EXISTS (
    SELECT 1
    FROM project_business_application_menus AS existing
    WHERE existing.application_id = application.application_id
      AND (
        existing.menu_key = 'settings-dynamic-forms'
        OR existing.path = '/system/dynamic-forms'
      )
  );

UPDATE project_business_application_menus AS menu
JOIN project_business_applications AS application
  ON application.application_id = menu.application_id
 AND application.project_id = menu.project_id
SET menu.menu_key = 'settings-dynamic-forms',
    menu.title = '动态表单',
    menu.path = '/system/dynamic-forms',
    menu.component_key = 'dynamic-form-designer',
    menu.icon_key = 'memo',
    menu.group_name = '应用中心',
    menu.permission_module = 'DYNAMIC_FORM_DESIGNER',
    menu.order_num = 15,
    menu.enabled = 1,
    menu.navigation_visible = 1,
    menu.patient_context_required = 0,
    menu.version = menu.version + 1
WHERE application.application_key = 'system-settings'
  AND (
    menu.menu_key = 'settings-dynamic-forms'
    OR menu.path = '/system/dynamic-forms'
  );

INSERT INTO project_menus (
  project_id,
  parent_id,
  menu_name,
  path,
  component,
  menu_type,
  module_code,
  permission_code,
  icon,
  order_num,
  visible,
  status
)
SELECT
  application.project_id,
  0,
  '动态表单设计器',
  'system/dynamic-forms',
  'dynamic-form-designer',
  'C',
  'DYNAMIC_FORM_DESIGNER',
  CONCAT(application.project_id, ':DYNAMIC_FORM_DESIGNER:0000'),
  'Memo',
  985,
  '0',
  '0'
FROM project_business_applications AS application
WHERE application.application_key = 'system-settings'
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = application.project_id
      AND (
        existing.module_code = 'DYNAMIC_FORM_DESIGNER'
        OR existing.path = 'system/dynamic-forms'
      )
  );

UPDATE project_menus AS menu
JOIN project_business_applications AS application
  ON application.project_id = menu.project_id
 AND application.application_key = 'system-settings'
SET menu.menu_name = '动态表单设计器',
    menu.path = 'system/dynamic-forms',
    menu.component = 'dynamic-form-designer',
    menu.menu_type = 'C',
    menu.module_code = 'DYNAMIC_FORM_DESIGNER',
    menu.permission_code = CONCAT(menu.project_id, ':DYNAMIC_FORM_DESIGNER:0000'),
    menu.icon = 'Memo',
    menu.order_num = 985,
    menu.visible = '0',
    menu.status = '0'
WHERE menu.module_code = 'DYNAMIC_FORM_DESIGNER'
   OR menu.path = 'system/dynamic-forms';

INSERT INTO role_menu_permissions (
  role_id,
  menu_id,
  permission_mask
)
SELECT
  role.role_id,
  menu.menu_id,
  127
FROM roles AS role
JOIN project_menus AS menu
  ON menu.project_id = role.project_id
 AND menu.module_code = 'DYNAMIC_FORM_DESIGNER'
WHERE role.is_admin = 1
  AND role.status = '0'
ON DUPLICATE KEY UPDATE
  permission_mask = 127;
