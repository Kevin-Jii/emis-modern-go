-- The hidden print route has no visible menu entry, but it still needs an
-- explicit project permission so the capability boundary is not anonymous.
-- 0001 is the Query bit, and the client-side payload remains parent-owned DOM.

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, custom_action, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id,
  0,
  '嵌入页面打印',
  'iframePrint',
  'not-menu-iframe-print',
  'F',
  'NOT_MENU_IFRAME_PRINT',
  '0001',
  CONCAT(p.project_id, ':NOT_MENU_IFRAME_PRINT:0001'),
  'Printer',
  9990,
  '1',
  '0'
FROM projects p
WHERE p.enabled = 1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus pm
    WHERE pm.project_id = p.project_id
      AND pm.menu_type = 'F'
      AND pm.module_code = 'NOT_MENU_IFRAME_PRINT'
  );

UPDATE project_menus pm
JOIN projects p ON p.project_id = pm.project_id
SET
  pm.module_code = 'NOT_MENU_IFRAME_PRINT',
  pm.custom_action = '0001',
  pm.permission_code = CONCAT(pm.project_id, ':NOT_MENU_IFRAME_PRINT:0001'),
  pm.component = 'not-menu-iframe-print',
  pm.visible = '1',
  pm.status = '0'
WHERE pm.menu_type = 'F'
  AND pm.path = 'iframePrint';
