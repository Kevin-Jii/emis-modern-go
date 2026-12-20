-- +goose Up
-- 将基础管理健康教育目录注册到系统设置应用。
-- 组件键必须是前端白名单中的符号名，不保存旧 Vue 路径。
-- 目录数据继续使用既有 patient_health_education_items，不新增业务表。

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
  'settings-health-education-catalog',
  '健康教育',
  '/basic-manage-education',
  'health-education-catalog',
  'collection',
  '基础配置',
  'PATIENT',
  25,
  1,
  1,
  0
FROM project_business_applications AS application
WHERE application.application_key = 'system-settings'
  AND NOT EXISTS (
    SELECT 1
    FROM project_business_application_menus AS existing
    WHERE existing.project_id = application.project_id
      AND (
        existing.path = '/basic-manage-education'
        OR (
          existing.application_id = application.application_id
          AND existing.menu_key = 'settings-health-education-catalog'
        )
      )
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
  '健康教育',
  'basic-manage-education',
  'health-education-catalog',
  'C',
  'PATIENT',
  CONCAT(application.project_id, ':PATIENT:0000'),
  'Collection',
  985,
  '0',
  '0'
FROM project_business_applications AS application
WHERE application.application_key = 'system-settings'
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = application.project_id
      AND existing.path = 'basic-manage-education'
  );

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
 AND menu.path = 'basic-manage-education'
WHERE role.is_admin = 1
  AND role.status = '0'
ON DUPLICATE KEY UPDATE
  permission_mask = 127;

-- +goose Down
DELETE FROM role_menu_permissions
WHERE menu_id IN (
  SELECT menu_id FROM project_menus
  WHERE path = 'basic-manage-education'
);

DELETE FROM project_menus
WHERE path = 'basic-manage-education'
  AND component = 'health-education-catalog';

DELETE FROM project_business_application_menus
WHERE menu_key = 'settings-health-education-catalog'
   OR path = '/basic-manage-education';
