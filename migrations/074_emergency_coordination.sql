-- Six priority emergency modules share one project-scoped record/event base.
-- Each module keeps an independent permission code and state machine in Go.

CREATE TABLE IF NOT EXISTS emergency_coordination_records (
  record_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  record_kind VARCHAR(32) NOT NULL,
  record_code VARCHAR(80) NOT NULL,
  emg_seq BIGINT NOT NULL,
  title VARCHAR(200) NOT NULL,
  status VARCHAR(32) NOT NULL,
  priority INT NOT NULL DEFAULT 3,
  current_node VARCHAR(100) NOT NULL DEFAULT '',
  location VARCHAR(150) NOT NULL DEFAULT '',
  assigned_user_id BIGINT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  due_at DATETIME NULL,
  occurred_at DATETIME NOT NULL,
  closed_at DATETIME NULL,
  details JSON NOT NULL,
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_emergency_coordination_code (project_id, record_kind, record_code),
  UNIQUE KEY uk_emergency_coordination_record_project (record_id, project_id),
  KEY idx_emergency_coordination_patient (project_id, emg_seq, record_kind, status),
  KEY idx_emergency_coordination_worklist (project_id, record_kind, status, priority, due_at, record_id),
  KEY idx_emergency_coordination_scope (project_id, department_id, owner_user_id),
  KEY idx_emergency_coordination_assignee (project_id, assigned_user_id, status),
  CONSTRAINT fk_emergency_coordination_project FOREIGN KEY (project_id) REFERENCES projects(project_id) ON DELETE CASCADE,
  CONSTRAINT fk_emergency_coordination_patient FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq) ON DELETE RESTRICT,
  CONSTRAINT fk_emergency_coordination_assignee FOREIGN KEY (assigned_user_id) REFERENCES users(user_id) ON DELETE SET NULL,
  CONSTRAINT chk_emergency_coordination_kind CHECK (record_kind IN (
    'PATIENT_FLOW', 'TRIAGE_QUEUE', 'GREEN_PATHWAY', 'CRITICAL_VALUE', 'RESUSCITATION', 'DISPOSITION'
  )),
  CONSTRAINT chk_emergency_coordination_priority CHECK (priority BETWEEN 1 AND 5),
  CONSTRAINT chk_emergency_coordination_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS emergency_coordination_events (
  event_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  record_id BIGINT NOT NULL,
  event_type VARCHAR(64) NOT NULL,
  from_status VARCHAR(32) NOT NULL DEFAULT '',
  to_status VARCHAR(32) NOT NULL DEFAULT '',
  node VARCHAR(100) NOT NULL DEFAULT '',
  note VARCHAR(2000) NOT NULL DEFAULT '',
  details JSON NOT NULL,
  actor_user_id BIGINT NOT NULL,
  actor_name VARCHAR(100) NOT NULL DEFAULT '',
  event_at DATETIME NOT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_emergency_coordination_event_timeline (project_id, record_id, event_at, event_id),
  KEY idx_emergency_coordination_event_actor (project_id, actor_user_id, event_at),
  CONSTRAINT fk_emergency_coordination_event_record FOREIGN KEY (record_id, project_id)
    REFERENCES emergency_coordination_records(record_id, project_id) ON DELETE CASCADE,
  CONSTRAINT fk_emergency_coordination_event_actor FOREIGN KEY (actor_user_id) REFERENCES users(user_id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO project_business_applications(
  project_id, application_key, name, short_name, description, icon_key,
  color, soft_color, order_num, enabled, default_path
)
SELECT project.project_id, 'emergency-coordination', '急诊协同', '协同',
  '患者流转、候诊分诊、绿色通道、危急值、抢救与转归协同',
  'activity', '#B42318', '#FEECEB', 5, 1, '/emergency/flows'
FROM projects project
WHERE project.system_id='2001705' AND project.enabled=1
ON DUPLICATE KEY UPDATE
  name=VALUES(name), short_name=VALUES(short_name), description=VALUES(description),
  icon_key=VALUES(icon_key), color=VALUES(color), soft_color=VALUES(soft_color),
  order_num=VALUES(order_num), enabled=VALUES(enabled), default_path=VALUES(default_path),
  version=project_business_applications.version+1;

INSERT INTO project_business_application_menus(
  project_id, application_id, parent_menu_id, node_type, menu_key, title,
  path, component_key, icon_key, group_name, permission_module,
  permission_mask, order_num, enabled, navigation_visible, patient_context_required
)
SELECT application.project_id, application.application_id, NULL, 'DIRECTORY',
  'emergency-core-directory', '急诊核心', NULL, '', 'activity', '', '', 0, 1, 1, 1, 0
FROM project_business_applications application
WHERE application.application_key='emergency-coordination'
  AND NOT EXISTS (
    SELECT 1 FROM project_business_application_menus current
    WHERE current.application_id=application.application_id
      AND current.menu_key='emergency-core-directory'
  );

INSERT INTO project_business_application_menus(
  project_id, application_id, parent_menu_id, node_type, menu_key, title,
  path, component_key, icon_key, group_name, permission_module,
  permission_mask, order_num, enabled, navigation_visible, patient_context_required
)
SELECT application.project_id, application.application_id, directory.menu_id, 'PAGE',
  seed.menu_key, seed.title, seed.path, seed.component_key, seed.icon_key,
  '急诊核心', seed.permission_module, 0, seed.order_num, 1, 1, 0
FROM project_business_applications application
JOIN project_business_application_menus directory
  ON directory.application_id=application.application_id
 AND directory.project_id=application.project_id
 AND directory.menu_key='emergency-core-directory'
JOIN (
  SELECT 'emergency-flows' AS menu_key, '患者流转中心' AS title, '/emergency/flows' AS path,
    'emergency-patient-flow' AS component_key, 'route' AS icon_key, 'EMERGENCY_FLOW' AS permission_module, 10 AS order_num
  UNION ALL SELECT 'emergency-triage-queue', '候诊叫号与二次分诊', '/emergency/triage-queue',
    'emergency-triage-queue', 'list', 'EMERGENCY_TRIAGE_QUEUE', 20
  UNION ALL SELECT 'emergency-green-pathways', '绿色通道路径', '/emergency/green-pathways',
    'emergency-green-pathway', 'timer', 'EMERGENCY_PATHWAY', 30
  UNION ALL SELECT 'emergency-critical-values', '危急值闭环', '/emergency/critical-values',
    'emergency-critical-value', 'bell', 'EMERGENCY_CRITICAL_VALUE', 40
  UNION ALL SELECT 'emergency-resuscitations', '抢救事件与复苏记录', '/emergency/resuscitations',
    'emergency-resuscitation', 'activity', 'EMERGENCY_RESUSCITATION', 50
  UNION ALL SELECT 'emergency-dispositions', '转归与床位协同', '/emergency/dispositions',
    'emergency-disposition', 'switch', 'EMERGENCY_DISPOSITION', 60
) seed ON 1=1
WHERE application.application_key='emergency-coordination'
  AND NOT EXISTS (
    SELECT 1 FROM project_business_application_menus current
    WHERE current.project_id=application.project_id AND current.path=seed.path
  );

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT project.project_id, 0, '急诊协同', 'emergency', 'Layout', 'M',
  'EMERGENCY_COORDINATION', CONCAT(project.project_id, ':EMERGENCY_COORDINATION:0000'),
  'Activity', 4, '0', '0'
FROM projects project
WHERE project.system_id='2001705' AND project.enabled=1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus current
    WHERE current.project_id=project.project_id AND current.path='emergency'
  );

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT project.project_id, parent.menu_id, seed.title, seed.path, seed.component_key, 'C',
  seed.permission_module, CONCAT(project.project_id, ':', seed.permission_module, ':0000'),
  seed.icon_key, seed.order_num, '0', '0'
FROM projects project
JOIN project_menus parent
  ON parent.project_id=project.project_id AND parent.path='emergency' AND parent.menu_type='M'
JOIN (
  SELECT '患者流转中心' AS title, 'emergency/flows' AS path, 'emergency-patient-flow' AS component_key,
    'EMERGENCY_FLOW' AS permission_module, 'Route' AS icon_key, 10 AS order_num
  UNION ALL SELECT '候诊叫号与二次分诊', 'emergency/triage-queue', 'emergency-triage-queue',
    'EMERGENCY_TRIAGE_QUEUE', 'List', 20
  UNION ALL SELECT '绿色通道路径', 'emergency/green-pathways', 'emergency-green-pathway',
    'EMERGENCY_PATHWAY', 'Timer', 30
  UNION ALL SELECT '危急值闭环', 'emergency/critical-values', 'emergency-critical-value',
    'EMERGENCY_CRITICAL_VALUE', 'Bell', 40
  UNION ALL SELECT '抢救事件与复苏记录', 'emergency/resuscitations', 'emergency-resuscitation',
    'EMERGENCY_RESUSCITATION', 'Activity', 50
  UNION ALL SELECT '转归与床位协同', 'emergency/dispositions', 'emergency-disposition',
    'EMERGENCY_DISPOSITION', 'Switch', 60
) seed ON 1=1
WHERE project.system_id='2001705' AND project.enabled=1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus current
    WHERE current.project_id=project.project_id AND current.path=seed.path
  );

INSERT INTO role_menu_permissions(role_id, menu_id, permission_mask)
SELECT role.role_id, menu.menu_id, 127
FROM roles role
JOIN project_menus menu ON menu.project_id=role.project_id
WHERE role.is_admin=1 AND role.status='0'
  AND menu.module_code IN (
    'EMERGENCY_FLOW', 'EMERGENCY_TRIAGE_QUEUE', 'EMERGENCY_PATHWAY',
    'EMERGENCY_CRITICAL_VALUE', 'EMERGENCY_RESUSCITATION', 'EMERGENCY_DISPOSITION'
  )
ON DUPLICATE KEY UPDATE permission_mask=VALUES(permission_mask);
