-- +goose Up
-- 将知识库管理注册到系统设置应用，并切换到 Vue 3 组件键。

INSERT INTO project_business_application_menus (
  project_id, application_id, menu_key, title, path, component_key,
  icon_key, group_name, permission_module, order_num, enabled,
  navigation_visible, patient_context_required
)
SELECT
  application.project_id, application.application_id, 'settings-knowledge-base', '知识库',
  '/knowledge-base', 'knowledge-base-manage', 'collection', '基础配置', '',
  34, 1, 1, 0
FROM project_business_applications AS application
WHERE application.application_key = 'system-settings'
  AND NOT EXISTS (
    SELECT 1
    FROM project_business_application_menus AS existing
    WHERE existing.project_id = application.project_id
      AND (
        existing.path = '/knowledge-base'
        OR (
          existing.application_id = application.application_id
          AND existing.menu_key = 'settings-knowledge-base'
        )
      )
  );

UPDATE project_business_application_menus
SET
  component_key = 'knowledge-base-manage',
  enabled = 1,
  navigation_visible = 1,
  version = version + 1
WHERE path = '/knowledge-base';

INSERT INTO project_menus (
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  project.project_id, 0, '知识库', 'knowledge-base',
  'knowledge-base-manage', 'C', 'KNOWLEDGE_BASE',
  CONCAT(project.project_id, ':KNOWLEDGE_BASE:0000'),
  'Collection', 34, '0', '0'
FROM projects AS project
WHERE project.system_id = '2001705'
  AND project.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = project.project_id
      AND existing.path = 'knowledge-base'
  );

-- +goose Down
DELETE FROM project_business_application_menus
WHERE menu_key = 'settings-knowledge-base';

DELETE FROM project_menus
WHERE path = 'knowledge-base'
  AND component = 'knowledge-base-manage';
