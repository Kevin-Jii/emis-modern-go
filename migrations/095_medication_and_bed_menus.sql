-- +goose Up
-- 将药品管理和床位管理注册到系统设置应用，并切换到 Vue 3 组件键。

INSERT INTO project_business_application_menus (
  project_id, application_id, menu_key, title, path, component_key,
  icon_key, group_name, permission_module, order_num, enabled,
  navigation_visible, patient_context_required
)
SELECT
  application.project_id, application.application_id, seed.menu_key, seed.title,
  seed.path, seed.component_key, seed.icon_key, '基础配置', seed.permission_module,
  seed.order_num, 1, 1, 0
FROM project_business_applications AS application
JOIN (
  SELECT 'settings-medications' AS menu_key, '药品管理' AS title,
    '/medications' AS path, 'medication-manage' AS component_key,
    'first-aid-kit' AS icon_key, '' AS permission_module, 38 AS order_num
  UNION ALL SELECT 'settings-beds', '床位管理',
    '/basic-manage-bed', 'basic-manage-bed', 'grid', 'MENU_ROOM_OBSERVATION', 39
) AS seed
WHERE application.application_key = 'system-settings'
  AND NOT EXISTS (
    SELECT 1
    FROM project_business_application_menus AS existing
    WHERE existing.project_id = application.project_id
      AND (
        existing.path = seed.path
        OR (
          existing.application_id = application.application_id
          AND existing.menu_key = seed.menu_key
        )
      )
  );

UPDATE project_business_application_menus
SET
  component_key = CASE
    WHEN path IN ('/medications', '/basic-manage-medical')
      OR component_key IN (
        'views/menu-manage-basic/basic-manage-medical/index.vue',
        'views/menu-basic-manage/basic-manage-medical/index.vue'
      ) THEN 'medication-manage'
    WHEN path IN ('/basic-manage-bed')
      OR component_key IN (
        'views/menu-manage-basic/basic-manage-bed/index.vue',
        'views/menu-basic-manage/basic-manage-bed/index.vue'
      ) THEN 'basic-manage-bed'
    ELSE component_key
  END,
  permission_module = CASE
    WHEN path IN ('/basic-manage-bed')
      OR component_key IN (
        'views/menu-manage-basic/basic-manage-bed/index.vue',
        'views/menu-basic-manage/basic-manage-bed/index.vue'
      ) THEN 'MENU_ROOM_OBSERVATION'
    ELSE permission_module
  END,
  enabled = 1,
  navigation_visible = 1,
  version = version + 1
WHERE path IN ('/medications', '/basic-manage-medical', '/basic-manage-bed')
   OR component_key IN (
     'views/menu-manage-basic/basic-manage-medical/index.vue',
     'views/menu-basic-manage/basic-manage-medical/index.vue',
     'views/menu-manage-basic/basic-manage-bed/index.vue',
     'views/menu-basic-manage/basic-manage-bed/index.vue'
   );

INSERT INTO project_menus (
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  project.project_id, 0, seed.menu_name, seed.path, seed.component, 'C',
  seed.module_code, CONCAT(project.project_id, ':', seed.module_code, ':0000'),
  seed.icon, seed.order_num, '0', '0'
FROM projects AS project
JOIN (
  SELECT '药品管理' AS menu_name, 'medications' AS path,
    'medication-manage' AS component, 'MEDICATIONS' AS module_code,
    'FirstAidKit' AS icon, 38 AS order_num
  UNION ALL SELECT '床位管理', 'basic-manage-bed',
    'basic-manage-bed', 'MENU_ROOM_OBSERVATION', 'Grid', 39
) AS seed ON 1 = 1
WHERE project.system_id = '2001705'
  AND project.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = project.project_id
      AND existing.path = seed.path
  );

-- +goose Down
DELETE FROM project_business_application_menus
WHERE menu_key IN ('settings-medications', 'settings-beds');

DELETE FROM project_menus
WHERE path IN ('medications', 'basic-manage-bed')
  AND component IN ('medication-manage', 'basic-manage-bed');
