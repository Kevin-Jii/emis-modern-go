-- +goose Up
-- 将基础管理中的表单、文书模板和文书打印接到已有动态表单与文书中心页面。
-- 组件键必须是前端白名单中的符号名，不保存旧 Vue 路径。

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
  seed.menu_key,
  seed.title,
  seed.path,
  seed.component_key,
  seed.icon_key,
  seed.group_name,
  seed.permission_module,
  seed.order_num,
  1,
  seed.navigation_visible,
  0
FROM project_business_applications AS application
JOIN (
  SELECT
    'settings-basic-forms' AS menu_key,
    '表单管理' AS title,
    '/basic-manage-form' AS path,
    'dynamic-form-designer' AS component_key,
    'memo' AS icon_key,
    '基础配置' AS group_name,
    'DYNAMIC_FORM_DESIGNER' AS permission_module,
    21 AS order_num,
    1 AS navigation_visible
  UNION ALL SELECT
    'settings-basic-templates',
    '文书模板',
    '/basic-manage-templates',
    'document-platform',
    'files',
    '基础配置',
    'DOCUMENT_CENTER',
    22,
    1
  UNION ALL SELECT
    'settings-basic-template-designer',
    '模板设计器',
    '/basic-manage-templates/designer',
    'document-template-designer',
    'document',
    '基础配置',
    'DOCUMENT_CENTER',
    23,
    0
  UNION ALL SELECT
    'settings-basic-doc-print',
    '文书打印',
    '/basic-doc-print',
    'document-platform',
    'monitor',
    '基础配置',
    'DOCUMENT_CENTER',
    24,
    1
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
  seed.menu_name,
  seed.path,
  seed.component,
  'C',
  seed.module_code,
  CONCAT(application.project_id, ':', seed.module_code, ':0000'),
  seed.icon,
  seed.order_num,
  '0',
  '0'
FROM project_business_applications AS application
JOIN (
  SELECT
    '表单管理' AS menu_name,
    'basic-manage-form' AS path,
    'dynamic-form-designer' AS component,
    'DYNAMIC_FORM_DESIGNER' AS module_code,
    'Memo' AS icon,
    981 AS order_num
  UNION ALL SELECT
    '文书模板',
    'basic-manage-templates',
    'document-platform',
    'DOCUMENT_CENTER',
    'Files',
    982
  UNION ALL SELECT
    '模板设计器',
    'basic-manage-templates/designer',
    'document-template-designer',
    'DOCUMENT_CENTER',
    'Document',
    983
  UNION ALL SELECT
    '文书打印',
    'basic-doc-print',
    'document-platform',
    'DOCUMENT_CENTER',
    'Monitor',
    984
) AS seed
WHERE application.application_key = 'system-settings'
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = application.project_id
      AND existing.path = seed.path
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
 AND menu.path IN (
   'basic-manage-form',
   'basic-manage-templates',
   'basic-manage-templates/designer',
   'basic-doc-print'
 )
WHERE role.is_admin = 1
  AND role.status = '0'
ON DUPLICATE KEY UPDATE
  permission_mask = 127;

-- +goose Down
DELETE FROM role_menu_permissions
WHERE menu_id IN (
  SELECT menu_id FROM project_menus
  WHERE path IN (
    'basic-manage-form',
    'basic-manage-templates',
    'basic-manage-templates/designer',
    'basic-doc-print'
  )
);

DELETE FROM project_menus
WHERE path IN (
  'basic-manage-form',
  'basic-manage-templates',
  'basic-manage-templates/designer',
  'basic-doc-print'
);

DELETE FROM project_business_application_menus
WHERE menu_key IN (
  'settings-basic-forms',
  'settings-basic-templates',
  'settings-basic-template-designer',
  'settings-basic-doc-print'
)
   OR path IN (
     '/basic-manage-form',
     '/basic-manage-templates',
     '/basic-manage-templates/designer',
     '/basic-doc-print'
   );
