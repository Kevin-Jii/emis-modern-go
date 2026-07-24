-- Register the migrated room-observation workspace in the project-owned
-- application center. The symbolic component key is resolved by the frontend.

INSERT INTO project_business_applications (
  project_id,
  application_key,
  name,
  short_name,
  description,
  icon_key,
  color,
  soft_color,
  order_num,
  enabled,
  default_path
)
SELECT
  project.project_id,
  'observation-room',
  '留观病区',
  '留观',
  '床位卡、留观患者与待分配患者管理',
  'monitor',
  '#0F766E',
  '#E7F5F2',
  25,
  1,
  '/observation-room/bed-cards'
FROM projects AS project
WHERE project.system_id = '2001705'
  AND project.enabled = 1
ON DUPLICATE KEY UPDATE
  name = VALUES(name),
  short_name = VALUES(short_name),
  description = VALUES(description),
  icon_key = VALUES(icon_key),
  color = VALUES(color),
  soft_color = VALUES(soft_color),
  order_num = VALUES(order_num),
  enabled = VALUES(enabled),
  default_path = VALUES(default_path),
  version = project_business_applications.version + 1;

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
  'observation-room-bed-cards',
  '床位卡',
  '/observation-room/bed-cards',
  'observation-room',
  'grid',
  '留观病区',
  'MENU_ROOM_OBSERVATION',
  10,
  1,
  1,
  0
FROM project_business_applications AS application
WHERE application.application_key = 'observation-room'
  AND NOT EXISTS (
    SELECT 1
    FROM project_business_application_menus AS existing
    WHERE existing.project_id = application.project_id
      AND (
        existing.path = '/observation-room/bed-cards'
        OR (
          existing.application_id = application.application_id
          AND existing.menu_key = 'observation-room-bed-cards'
        )
      )
  );

UPDATE project_business_application_menus AS menu
JOIN project_business_applications AS application
  ON application.project_id = menu.project_id
 AND application.application_id = menu.application_id
 AND application.application_key = 'observation-room'
SET
  menu.title = '床位卡',
  menu.path = '/observation-room/bed-cards',
  menu.component_key = 'observation-room',
  menu.icon_key = 'grid',
  menu.group_name = '留观病区',
  menu.permission_module = 'MENU_ROOM_OBSERVATION',
  menu.order_num = 10,
  menu.enabled = 1,
  menu.navigation_visible = 1,
  menu.patient_context_required = 0,
  menu.version = menu.version + 1
WHERE menu.menu_key = 'observation-room-bed-cards'
   OR menu.path = '/observation-room/bed-cards';

-- Keep the project RBAC tree aligned with the permission module enforced by
-- the room-observation REST handlers. Existing grants remain attached because
-- the legacy menu rows are updated in place.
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
  project.project_id,
  0,
  '留观病区',
  'observation-room',
  'Layout',
  'M',
  'MENU_ROOM_OBSERVATION',
  CONCAT(project.project_id, ':MENU_ROOM_OBSERVATION:0000'),
  'Hospital',
  120,
  '0',
  '0'
FROM projects AS project
WHERE project.system_id = '2001705'
  AND project.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = project.project_id
      AND existing.path = 'observation-room'
  );

UPDATE project_menus AS menu
JOIN projects AS project
  ON project.project_id = menu.project_id
 AND project.system_id = '2001705'
SET
  menu.module_code = 'MENU_ROOM_OBSERVATION',
  menu.permission_code = CONCAT(menu.project_id, ':MENU_ROOM_OBSERVATION:0000'),
  menu.status = '0'
WHERE menu.path = 'observation-room'
   OR menu.module_code IN ('menu_room_observation', 'MENU_ROOM_OBSERVATION');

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
  project.project_id,
  parent.menu_id,
  '床位卡',
  'observation-room/bed-cards',
  'observation-room',
  'C',
  'MENU_ROOM_OBSERVATION',
  CONCAT(project.project_id, ':MENU_ROOM_OBSERVATION:0000'),
  'Grid',
  5,
  '0',
  '0'
FROM projects AS project
JOIN project_menus AS parent
  ON parent.project_id = project.project_id
 AND parent.menu_type = 'M'
 AND parent.path = 'observation-room'
WHERE project.system_id = '2001705'
  AND project.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = project.project_id
      AND existing.path = 'observation-room/bed-cards'
  );

UPDATE project_menus AS menu
JOIN projects AS project
  ON project.project_id = menu.project_id
 AND project.system_id = '2001705'
SET
  menu.menu_name = '床位卡',
  menu.component = 'observation-room',
  menu.menu_type = 'C',
  menu.module_code = 'MENU_ROOM_OBSERVATION',
  menu.permission_code = CONCAT(menu.project_id, ':MENU_ROOM_OBSERVATION:0000'),
  menu.icon = 'Grid',
  menu.order_num = 5,
  menu.visible = '0',
  menu.status = '0'
WHERE menu.path = 'observation-room/bed-cards';

-- Project administrators receive the standard complete mask. Non-admin role
-- grants on the legacy observation rows continue to authorize this module.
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
 AND menu.path = 'observation-room/bed-cards'
WHERE role.is_admin = 1
  AND role.status = '0'
ON DUPLICATE KEY UPDATE
  permission_mask = VALUES(permission_mask);
