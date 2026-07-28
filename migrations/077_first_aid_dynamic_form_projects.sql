INSERT INTO projects(code, name, description, base_url, system_id, enabled)
VALUES
  ('first-aid', '急救中心', '急救专病与患者协同管理平台', 'http://127.0.0.1:8711', 'first-aid-web', 1),
  ('dynamic-form', '动态表单平台', '跨业务项目复用的动态表单设计与运行平台', 'http://127.0.0.1:8712', 'dynamic-form-web', 1)
ON DUPLICATE KEY UPDATE
  name=VALUES(name),
  description=VALUES(description),
  base_url=VALUES(base_url),
  enabled=VALUES(enabled);

INSERT IGNORE INTO campus_projects(campus_id, project_id)
SELECT campus.campus_id, project.project_id
FROM campuses campus
JOIN projects project ON project.system_id IN ('first-aid-web', 'dynamic-form-web')
WHERE campus.code='00000001' AND campus.enabled=1;

DELETE permission
FROM role_menu_permissions permission
JOIN project_menus menu ON menu.menu_id=permission.menu_id
JOIN projects project ON project.project_id=menu.project_id
WHERE menu.module_code IN ('FIRST_AID_APP', 'FIRST_AID_FORM_DESIGN', 'FIRST_AID_FORM_RECORD')
  AND project.system_id<>'first-aid-web';

DELETE menu
FROM project_menus menu
JOIN projects project ON project.project_id=menu.project_id
WHERE menu.module_code IN ('FIRST_AID_APP', 'FIRST_AID_FORM_DESIGN', 'FIRST_AID_FORM_RECORD')
  AND project.system_id<>'first-aid-web';

UPDATE project_menus menu
JOIN projects project ON project.project_id=menu.project_id AND project.system_id='first-aid-web'
SET menu.module_code='DYNAMIC_FORM_DESIGNER',
    menu.permission_code=CONCAT(menu.project_id, ':DYNAMIC_FORM_DESIGNER:0000'),
    menu.menu_name='动态表单',
    menu.path='first-aid/dynamic-forms',
    menu.component='first-aid-dynamic-forms',
    menu.icon='Memo',
    menu.order_num=1110,
    menu.visible='0',
    menu.status='0'
WHERE menu.module_code='FIRST_AID_FORM_DESIGN';

UPDATE project_menus menu
JOIN projects project ON project.project_id=menu.project_id AND project.system_id='first-aid-web'
SET menu.module_code='DYNAMIC_FORM_RECORD',
    menu.permission_code=CONCAT(menu.project_id, ':DYNAMIC_FORM_RECORD:0000'),
    menu.menu_name='动态表单记录',
    menu.path='first-aid/dynamic-form-records',
    menu.component='first-aid-dynamic-form-records',
    menu.icon='Tickets',
    menu.order_num=1120,
    menu.visible='1',
    menu.status='0'
WHERE menu.module_code='FIRST_AID_FORM_RECORD';

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT project.project_id, 0, seed.menu_name, seed.path, seed.component, 'C',
  seed.module_code, CONCAT(project.project_id, ':', seed.module_code, ':0000'),
  seed.icon, seed.order_num, seed.visible, '0'
FROM projects project
JOIN (
  SELECT '三大中心首页' AS menu_name, 'first-aid/dashboard' AS path,
    'first-aid-dashboard' AS component, 'FIRST_AID_APP' AS module_code,
    'Monitor' AS icon, 1100 AS order_num, '0' AS visible
  UNION ALL SELECT '动态表单', 'first-aid/dynamic-forms',
    'first-aid-dynamic-forms', 'DYNAMIC_FORM_DESIGNER', 'Memo', 1110, '0'
  UNION ALL SELECT '动态表单记录', 'first-aid/dynamic-form-records',
    'first-aid-dynamic-form-records', 'DYNAMIC_FORM_RECORD', 'Tickets', 1120, '1'
) seed ON 1=1
WHERE project.system_id='first-aid-web' AND project.enabled=1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus existing
    WHERE existing.project_id=project.project_id
      AND existing.module_code=seed.module_code
  );

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT project.project_id, 0, seed.menu_name, seed.path, seed.component, 'C',
  seed.module_code, CONCAT(project.project_id, ':', seed.module_code, ':0000'),
  seed.icon, seed.order_num, seed.visible, '0'
FROM projects project
JOIN (
  SELECT '表单设计' AS menu_name, 'dynamic-forms' AS path,
    'dynamic-form-designer' AS component, 'DYNAMIC_FORM_DESIGNER' AS module_code,
    'Memo' AS icon, 100 AS order_num, '0' AS visible
  UNION ALL SELECT '动态表单记录', 'dynamic-form-records',
    'dynamic-form-records', 'DYNAMIC_FORM_RECORD', 'Tickets', 110, '1'
) seed ON 1=1
WHERE project.system_id='dynamic-form-web' AND project.enabled=1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus existing
    WHERE existing.project_id=project.project_id
      AND existing.module_code=seed.module_code
  );

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT project.project_id, 0, '动态表单记录', 'system/dynamic-form-records',
  'dynamic-form-records', 'C', 'DYNAMIC_FORM_RECORD',
  CONCAT(project.project_id, ':DYNAMIC_FORM_RECORD:0000'),
  'Tickets', 986, '1', '0'
FROM projects project
WHERE project.system_id='2001705' AND project.enabled=1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus existing
    WHERE existing.project_id=project.project_id
      AND existing.module_code='DYNAMIC_FORM_RECORD'
  );

INSERT INTO role_menu_permissions(role_id, menu_id, permission_mask)
SELECT role.role_id, menu.menu_id, 127
FROM roles role
JOIN project_menus menu ON menu.project_id=role.project_id
JOIN projects project ON project.project_id=menu.project_id
WHERE role.is_admin=1
  AND role.status='0'
  AND project.system_id IN ('2001705', 'first-aid-web', 'dynamic-form-web')
  AND menu.module_code IN ('FIRST_AID_APP', 'DYNAMIC_FORM_DESIGNER', 'DYNAMIC_FORM_RECORD')
ON DUPLICATE KEY UPDATE permission_mask=127;
