CREATE TABLE IF NOT EXISTS timeline_definitions (
  timeline_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  timeline_code VARCHAR(64) NOT NULL,
  timeline_name VARCHAR(120) NOT NULL,
  description VARCHAR(500) NOT NULL DEFAULT '',
  status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
  definition_json JSON NOT NULL,
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_timeline_definition_code (project_id, timeline_code),
  UNIQUE KEY uk_timeline_definition_project (timeline_id, project_id),
  KEY idx_timeline_definition_status (project_id, status, update_time, timeline_id),
  CONSTRAINT fk_timeline_definition_project FOREIGN KEY (project_id) REFERENCES projects(project_id) ON DELETE CASCADE,
  CONSTRAINT chk_timeline_definition_status CHECK (status IN ('DRAFT', 'PUBLISHED', 'DISABLED')),
  CONSTRAINT chk_timeline_definition_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO project_business_application_menus (
  project_id, application_id, parent_menu_id, node_type, menu_key, title,
  path, component_key, icon_key, group_name, permission_module,
  permission_mask, order_num, enabled, navigation_visible, patient_context_required
)
SELECT application.project_id, application.application_id, NULL, 'PAGE',
  'settings-timelines', '时间轴维护', '/system/timelines',
  'timeline-maintenance', 'operation', '应用中心', 'TIMELINE_MAINTENANCE',
  0, 18, 1, 1, 0
FROM project_business_applications application
WHERE application.application_key='system-settings'
  AND NOT EXISTS (
    SELECT 1 FROM project_business_application_menus current
    WHERE current.application_id=application.application_id
      AND (current.menu_key='settings-timelines' OR current.path='/system/timelines')
  );

UPDATE project_business_application_menus menu
JOIN project_business_applications application
  ON application.application_id=menu.application_id
 AND application.project_id=menu.project_id
SET menu.parent_menu_id=NULL,
    menu.node_type='PAGE',
    menu.menu_key='settings-timelines',
    menu.title='时间轴维护',
    menu.path='/system/timelines',
    menu.component_key='timeline-maintenance',
    menu.icon_key='operation',
    menu.group_name='应用中心',
    menu.permission_module='TIMELINE_MAINTENANCE',
    menu.permission_mask=0,
    menu.order_num=18,
    menu.enabled=1,
    menu.navigation_visible=1,
    menu.patient_context_required=0,
    menu.version=menu.version+1
WHERE application.application_key='system-settings'
  AND (menu.menu_key='settings-timelines' OR menu.path='/system/timelines');

INSERT INTO project_menus (
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT application.project_id, 0, '时间轴维护', 'system/timelines',
  'timeline-maintenance', 'C', 'TIMELINE_MAINTENANCE',
  CONCAT(application.project_id, ':TIMELINE_MAINTENANCE:0000'),
  'Operation', 984, '0', '0'
FROM project_business_applications application
WHERE application.application_key='system-settings'
  AND NOT EXISTS (
    SELECT 1 FROM project_menus current
    WHERE current.project_id=application.project_id
      AND (current.module_code='TIMELINE_MAINTENANCE' OR current.path='system/timelines')
  );

UPDATE project_menus menu
JOIN project_business_applications application
  ON application.project_id=menu.project_id
 AND application.application_key='system-settings'
SET menu.menu_name='时间轴维护',
    menu.path='system/timelines',
    menu.component='timeline-maintenance',
    menu.menu_type='C',
    menu.module_code='TIMELINE_MAINTENANCE',
    menu.permission_code=CONCAT(menu.project_id, ':TIMELINE_MAINTENANCE:0000'),
    menu.icon='Operation',
    menu.order_num=984,
    menu.visible='0',
    menu.status='0'
WHERE menu.module_code='TIMELINE_MAINTENANCE' OR menu.path='system/timelines';

INSERT INTO role_menu_permissions (role_id, menu_id, permission_mask)
SELECT role.role_id, menu.menu_id, 127
FROM roles role
JOIN project_menus menu
  ON menu.project_id=role.project_id
 AND menu.module_code='TIMELINE_MAINTENANCE'
WHERE role.is_admin=1 AND role.status='0'
ON DUPLICATE KEY UPDATE permission_mask=127;
