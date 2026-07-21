-- Register the migrated scoring and assessment module in the project-owned
-- application center. Component keys are frontend allowlist symbols.

INSERT INTO project_business_applications(
  project_id, application_key, name, short_name, description, icon_key,
  color, soft_color, order_num, enabled, default_path
)
SELECT
  p.project_id, 'gradeforms', '评分评估', '评分',
  '患者分级评估、Braden 评分与系统评估记录', 'data-analysis',
  '#2878D0', '#EAF3FC', 35, 1, '/gradeforms/rating-list'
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
  p.project_id, application.application_id, seed.menu_key, seed.title,
  seed.path, seed.component_key, seed.icon_key, '评分评估', 'GRADEFORMS',
  seed.order_num, 1
FROM projects p
JOIN project_business_applications application
  ON application.project_id=p.project_id AND application.application_key='gradeforms'
JOIN (
  SELECT 'gradeforms-rating' AS menu_key, '分级评估' AS title,
    '/gradeforms/rating-list' AS path, 'gradeforms-rating' AS component_key,
    'data-analysis' AS icon_key, 10 AS order_num
  UNION ALL SELECT 'gradeforms-braden', 'Braden评分',
    '/gradeforms/braden-list', 'gradeforms-braden', 'memo', 20
  UNION ALL SELECT 'gradeforms-sys-assess', '系统评估',
    '/gradeforms/sys-assess', 'gradeforms-sys-assess', 'operation', 30
) seed ON 1=1
WHERE p.system_id='2001705' AND p.enabled=1
  AND NOT EXISTS (
    SELECT 1
    FROM project_business_application_menus conflicting
    WHERE conflicting.project_id=p.project_id
      AND conflicting.path=seed.path
      AND (
        conflicting.application_id<>application.application_id
        OR conflicting.menu_key<>seed.menu_key
      )
  )
ON DUPLICATE KEY UPDATE
  title=VALUES(title), path=VALUES(path), component_key=VALUES(component_key),
  icon_key=VALUES(icon_key), group_name=VALUES(group_name),
  permission_module=VALUES(permission_module), order_num=VALUES(order_num),
  enabled=VALUES(enabled);
