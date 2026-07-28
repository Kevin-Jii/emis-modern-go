-- Register notification maintenance in the System Settings application.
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
  'settings-notifications',
  '消息通知维护',
  '/system/notifications',
  'notification-maintenance',
  'bell',
  '应用中心',
  'NOTIFICATION_MANAGEMENT',
  20,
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
        existing.menu_key = 'settings-notifications'
        OR existing.path = '/system/notifications'
      )
  );

UPDATE project_business_application_menus AS menu
JOIN project_business_applications AS application
  ON application.application_id = menu.application_id
 AND application.project_id = menu.project_id
SET menu.menu_key = 'settings-notifications',
    menu.title = '消息通知维护',
    menu.path = '/system/notifications',
    menu.component_key = 'notification-maintenance',
    menu.icon_key = 'bell',
    menu.group_name = '应用中心',
    menu.permission_module = 'NOTIFICATION_MANAGEMENT',
    menu.order_num = 20,
    menu.enabled = 1,
    menu.navigation_visible = 1,
    menu.patient_context_required = 0,
    menu.version = menu.version + 1
WHERE application.application_key = 'system-settings'
  AND (
    menu.menu_key = 'settings-notifications'
    OR menu.path = '/system/notifications'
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
  '消息通知维护',
  'system/notifications',
  'notification-maintenance',
  'C',
  'NOTIFICATION_MANAGEMENT',
  CONCAT(application.project_id, ':NOTIFICATION_MANAGEMENT:0000'),
  'Bell',
  986,
  '0',
  '0'
FROM project_business_applications AS application
WHERE application.application_key = 'system-settings'
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = application.project_id
      AND (
        existing.module_code IN ('NOTIFICATION_MANAGEMENT', 'NOTIFICATION_CENTER')
        OR existing.path = 'system/notifications'
      )
  );

UPDATE project_menus AS menu
JOIN project_business_applications AS application
  ON application.project_id = menu.project_id
 AND application.application_key = 'system-settings'
SET menu.menu_name = '消息通知维护',
    menu.path = 'system/notifications',
    menu.component = 'notification-maintenance',
    menu.menu_type = 'C',
    menu.module_code = 'NOTIFICATION_MANAGEMENT',
    menu.permission_code = CONCAT(menu.project_id, ':NOTIFICATION_MANAGEMENT:0000'),
    menu.icon = 'Bell',
    menu.order_num = 986,
    menu.visible = '0',
    menu.status = '0'
WHERE menu.module_code IN ('NOTIFICATION_MANAGEMENT', 'NOTIFICATION_CENTER')
   OR menu.path = 'system/notifications';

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
 AND menu.module_code = 'NOTIFICATION_MANAGEMENT'
WHERE role.is_admin = 1
  AND role.status = '0'
ON DUPLICATE KEY UPDATE
  permission_mask = 127;
