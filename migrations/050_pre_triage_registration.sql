-- Add the migrated pre-triage workspace to the project-owned application center.

INSERT INTO project_business_applications(
  project_id, application_key, name, short_name, description, icon_key,
  color, soft_color, order_num, enabled, default_path
)
SELECT
  p.project_id, 'pre-triage', '预检分诊', '预检',
  '预检登记、分级评估与生命体征采集', 'first-aid-kit',
  '#D76A2A', '#FFF1E8', 5, 1, '/triage/pre-registration'
FROM projects p
WHERE p.system_id='2001705' AND p.enabled=1
ON DUPLICATE KEY UPDATE
  name=VALUES(name), short_name=VALUES(short_name), description=VALUES(description),
  icon_key=VALUES(icon_key), color=VALUES(color), soft_color=VALUES(soft_color),
  order_num=VALUES(order_num), enabled=VALUES(enabled), default_path=VALUES(default_path);

INSERT INTO project_business_application_menus(
  project_id, application_id, menu_key, title, path, component_key,
  icon_key, group_name, permission_module, order_num, enabled
)
SELECT
  p.project_id, application.application_id, 'pre-triage-registration',
  '预检登记', '/triage/pre-registration', 'pre-triage-registration',
  'first-aid-kit', '预检业务', 'PRE_TRIAGE', 10, 1
FROM projects p
JOIN project_business_applications application
  ON application.project_id=p.project_id AND application.application_key='pre-triage'
WHERE p.system_id='2001705' AND p.enabled=1
ON DUPLICATE KEY UPDATE
  title=VALUES(title), component_key=VALUES(component_key), icon_key=VALUES(icon_key),
  group_name=VALUES(group_name), permission_module=VALUES(permission_module),
  order_num=VALUES(order_num), enabled=VALUES(enabled);

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id, parent.menu_id, '预检登记', 'pre-triage/register',
  'pre-triage-registration', 'C', 'PRE_TRIAGE',
  CONCAT(p.project_id, ':PRE_TRIAGE:0000'), 'FirstAidKit', 5, '0', '0'
FROM projects p
JOIN project_menus parent
  ON parent.project_id=p.project_id AND parent.menu_type='M' AND parent.path='pre-triage'
WHERE p.system_id='2001705' AND p.enabled=1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus existing
    WHERE existing.project_id=p.project_id AND existing.path='pre-triage/register'
  );

UPDATE project_menus pm
JOIN projects p ON p.project_id=pm.project_id AND p.system_id='2001705'
SET pm.menu_name='预检登记', pm.component='pre-triage-registration',
    pm.module_code='PRE_TRIAGE',
    pm.permission_code=CONCAT(pm.project_id, ':PRE_TRIAGE:0000'),
    pm.status='0'
WHERE pm.path='pre-triage/register';
