-- Register the legacy consultation sign-in entry point and its project-scoped
-- permission module. The business data source remains intentionally disabled
-- in Go until the legacy HIS/EMIS transaction contract is verified.
INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id,
  0,
  '会诊登记',
  'consultationReg',
  'not-menu-consultation-reg/index.vue',
  'C',
  'NOT_MENU_CONSULTATION_REG',
  CONCAT(p.project_id, ':NOT_MENU_CONSULTATION_REG:0000'),
  'ClipboardPlus',
  60,
  '1',
  '0'
FROM projects p
WHERE p.system_id = '2001705'
  AND p.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus pm
    WHERE pm.project_id = p.project_id
      AND pm.menu_type = 'C'
      AND pm.path = 'consultationReg'
  );

UPDATE project_menus pm
JOIN projects p ON p.project_id = pm.project_id AND p.system_id = '2001705'
SET
  pm.module_code = 'NOT_MENU_CONSULTATION_REG',
  pm.permission_code = CONCAT(pm.project_id, ':NOT_MENU_CONSULTATION_REG:0000'),
  pm.component = 'not-menu-consultation-reg/index.vue'
WHERE pm.menu_type = 'C'
  AND pm.path = 'consultationReg';
