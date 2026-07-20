-- Keep the legacy third-party login entry out of navigation while exposing
-- an explicit project-scoped custom permission for the REST boundary.
INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, custom_action, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id, 0, '第三方登录入口', 'thirdLogin', 'not-third-login', 'F',
  'NOT_THIRD_LOGIN', 'ENTRY', CONCAT(p.project_id, ':NOT_THIRD_LOGIN:ENTRY'),
  'LogIn', 0, '0', '0'
FROM projects p
WHERE p.enabled = 1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus pm
    WHERE pm.project_id = p.project_id AND pm.menu_type = 'F'
      AND pm.module_code = 'NOT_THIRD_LOGIN' AND pm.custom_action = 'ENTRY'
  );
