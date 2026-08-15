-- +goose Up

-- The exchange API is not navigation. This hidden action gives each project an
-- explicit permission that administrators can grant only to integration users.
INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, custom_action, permission_code, icon, order_num, visible, status
)
SELECT
  project.project_id, 0, '第三方信息交换', 'thirdPartyExchange', 'third-party-exchange', 'F',
  'THIRD_PARTY_EXCHANGE', 'EXECUTE', CONCAT(project.project_id, ':THIRD_PARTY_EXCHANGE:EXECUTE'),
  'Connection', 0, '0', '0'
FROM projects AS project
WHERE project.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = project.project_id
      AND existing.menu_type = 'F'
      AND existing.module_code = 'THIRD_PARTY_EXCHANGE'
      AND existing.custom_action = 'EXECUTE'
  );
