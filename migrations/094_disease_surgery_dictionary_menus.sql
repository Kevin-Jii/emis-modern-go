-- +goose Up
-- 将疾病字典和手术字典注册到系统设置应用，并切换到 Vue 3 组件键。

INSERT INTO project_business_application_menus (
  project_id, application_id, menu_key, title, path, component_key,
  icon_key, group_name, permission_module, order_num, enabled,
  navigation_visible, patient_context_required
)
SELECT
  application.project_id, application.application_id, seed.menu_key, seed.title,
  seed.path, seed.component_key, seed.icon_key, '基础配置', '', seed.order_num, 1, 1, 0
FROM project_business_applications AS application
JOIN (
  SELECT 'settings-disease-dictionary' AS menu_key, '疾病字典' AS title,
    '/disease-dictionary' AS path, 'disease-dictionary' AS component_key,
    'collection' AS icon_key, 36 AS order_num
  UNION ALL SELECT 'settings-surgery-dictionary', '手术字典',
    '/surgery-dictionary', 'surgery-dictionary', 'first-aid-kit', 37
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
  component_key = CASE path
    WHEN '/disease-dictionary' THEN 'disease-dictionary'
    WHEN '/surgery-dictionary' THEN 'surgery-dictionary'
    ELSE component_key
  END,
  enabled = 1,
  navigation_visible = 1,
  version = version + 1
WHERE path IN ('/disease-dictionary', '/surgery-dictionary');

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
  SELECT '疾病字典' AS menu_name, 'disease-dictionary' AS path,
    'disease-dictionary' AS component, 'KNOWLEDGE_BASE' AS module_code,
    'Collection' AS icon, 36 AS order_num
  UNION ALL SELECT '手术字典', 'surgery-dictionary',
    'surgery-dictionary', 'KNOWLEDGE_BASE', 'FirstAidKit', 37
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
WHERE menu_key IN ('settings-disease-dictionary', 'settings-surgery-dictionary');

DELETE FROM project_menus
WHERE path IN ('disease-dictionary', 'surgery-dictionary')
  AND component IN ('disease-dictionary', 'surgery-dictionary');
