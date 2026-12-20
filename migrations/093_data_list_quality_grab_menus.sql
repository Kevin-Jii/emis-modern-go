-- +goose Up
-- 将数据列表、指标质量和抢救留观患者列表注册到应用中心，并切换到 Vue 3 组件键。

INSERT INTO project_business_applications (
  project_id, application_key, name, short_name, description, icon_key,
  color, soft_color, order_num, enabled, default_path
)
SELECT
  project.project_id, seed.application_key, seed.name, seed.short_name,
  seed.description, seed.icon_key, seed.color, seed.soft_color,
  seed.order_num, 1, seed.default_path
FROM projects AS project
JOIN (
  SELECT 'quota-quality' AS application_key, '指标质量' AS name, '质控' AS short_name,
    '急诊质量指标报表查询与导出' AS description, 'data-analysis' AS icon_key,
    '#1D4ED8' AS color, '#E8F0FE' AS soft_color, 26 AS order_num,
    '/quality/indicators' AS default_path
  UNION ALL SELECT 'grab-observation', '抢救留观', '抢救',
    '抢救与留观患者列表查询', 'first-aid-kit',
    '#B45309', '#FBF1E5', 27, '/grab-patient-list'
) AS seed ON 1 = 1
WHERE project.system_id = '2001705'
  AND project.enabled = 1
ON DUPLICATE KEY UPDATE
  name = VALUES(name),
  short_name = VALUES(short_name),
  description = VALUES(description),
  icon_key = VALUES(icon_key),
  color = VALUES(color),
  soft_color = VALUES(soft_color),
  order_num = VALUES(order_num),
  enabled = VALUES(enabled),
  default_path = VALUES(default_path),
  version = project_business_applications.version + 1;

INSERT INTO project_business_application_menus (
  project_id, application_id, menu_key, title, path, component_key,
  icon_key, group_name, permission_module, order_num, enabled,
  navigation_visible, patient_context_required
)
SELECT
  application.project_id, application.application_id, seed.menu_key, seed.title,
  seed.path, seed.component_key, seed.icon_key, seed.group_name,
  seed.permission_module, seed.order_num, 1, 1, 0
FROM project_business_applications AS application
JOIN (
  SELECT 'system-settings' AS application_key, 'settings-data-list' AS menu_key,
    '数据列表' AS title, '/data/list' AS path, 'menu-data-list' AS component_key,
    'list' AS icon_key, '基础配置' AS group_name, 'MENU_DATA_LIST' AS permission_module,
    35 AS order_num
  UNION ALL SELECT 'quota-quality', 'quality-indicators', '指标质量',
    '/quality/indicators', 'quota-quality', 'data-analysis', '质控报表',
    'MENU_QUOTA_QUALITY', 10
  UNION ALL SELECT 'grab-observation', 'grab-patient-list', '抢救留观患者',
    '/grab-patient-list', 'grab-observation-room', 'list', '患者列表',
    'PATIENT', 10
) AS seed ON seed.application_key = application.application_key
WHERE NOT EXISTS (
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
  component_key = CASE path
    WHEN '/data/list' THEN 'menu-data-list'
    WHEN '/quality/indicators' THEN 'quota-quality'
    WHEN '/grab-patient-list' THEN 'grab-observation-room'
    ELSE component_key
  END,
  permission_module = CASE path
    WHEN '/data/list' THEN 'MENU_DATA_LIST'
    WHEN '/quality/indicators' THEN 'MENU_QUOTA_QUALITY'
    WHEN '/grab-patient-list' THEN 'PATIENT'
    ELSE permission_module
  END,
  enabled = 1,
  navigation_visible = 1,
  version = version + 1
WHERE path IN ('/data/list', '/quality/indicators', '/grab-patient-list');

INSERT INTO project_menus (
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  project.project_id, 0, seed.menu_name, seed.path, seed.component, seed.menu_type,
  seed.module_code, CONCAT(project.project_id, ':', seed.module_code, ':0000'),
  seed.icon, seed.order_num, '0', '0'
FROM projects AS project
JOIN (
  SELECT '数据列表' AS menu_name, 'data/list' AS path, 'menu-data-list' AS component,
    'C' AS menu_type, 'MENU_DATA_LIST' AS module_code, 'List' AS icon, 50 AS order_num
  UNION ALL SELECT '指标质量', 'quality/indicators', 'quota-quality',
    'C', 'MENU_QUOTA_QUALITY', 'ChartNoAxesCombined', 100
  UNION ALL SELECT '抢救与留观', 'grab-patient-list', 'grab-observation-room',
    'C', 'PATIENT', 'Bed', 60
) AS seed ON 1 = 1
WHERE project.system_id = '2001705'
  AND project.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = project.project_id
      AND existing.path = seed.path
  );

UPDATE project_menus
SET
  component = CASE path
    WHEN 'data/list' THEN 'menu-data-list'
    WHEN 'quality/indicators' THEN 'quota-quality'
    WHEN 'grab-patient-list' THEN 'grab-observation-room'
    ELSE component
  END,
  module_code = CASE path
    WHEN 'data/list' THEN 'MENU_DATA_LIST'
    WHEN 'quality/indicators' THEN 'MENU_QUOTA_QUALITY'
    WHEN 'grab-patient-list' THEN 'PATIENT'
    ELSE module_code
  END,
  permission_code = CASE path
    WHEN 'data/list' THEN CONCAT(project_id, ':MENU_DATA_LIST:0000')
    WHEN 'quality/indicators' THEN CONCAT(project_id, ':MENU_QUOTA_QUALITY:0000')
    WHEN 'grab-patient-list' THEN CONCAT(project_id, ':PATIENT:0000')
    ELSE permission_code
  END,
  status = '0'
WHERE path IN ('data/list', 'quality/indicators', 'grab-patient-list');

INSERT INTO role_menu_permissions (role_id, menu_id, permission_mask)
SELECT role.role_id, menu.menu_id, 127
FROM roles AS role
JOIN project_menus AS menu
  ON menu.project_id = role.project_id
 AND menu.path IN ('data/list', 'quality/indicators', 'grab-patient-list')
WHERE role.is_admin = 1
  AND role.status = '0'
ON DUPLICATE KEY UPDATE
  permission_mask = VALUES(permission_mask);

-- +goose Down
DELETE FROM project_business_application_menus
WHERE menu_key IN ('settings-data-list', 'quality-indicators', 'grab-patient-list');

DELETE FROM project_business_applications
WHERE application_key IN ('quota-quality', 'grab-observation');
