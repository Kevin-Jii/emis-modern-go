-- +goose Up
-- 将人员维护剩余交接班菜单注册到系统设置应用，并切换到 Vue 3 组件键。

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
  seed.menu_key,
  seed.title,
  seed.path,
  seed.component_key,
  seed.icon_key,
  '组织配置',
  seed.permission_module,
  seed.order_num,
  1,
  1,
  0
FROM project_business_applications AS application
JOIN (
  SELECT 'settings-personnel-schedule' AS menu_key, '护士排班' AS title,
    '/personnel/schedules' AS path, 'personnel-schedule' AS component_key,
    'user' AS icon_key, 'PERSONNEL_SCHEDULE' AS permission_module, 41 AS order_num
  UNION ALL SELECT 'settings-personnel-shift-maintenance', '班次维护',
    '/personnel/shift-maintenance', 'personnel-shift-maintenance',
    'setting', 'PERSONNEL_SHIFT_MAINTENANCE', 42
  UNION ALL SELECT 'settings-personnel-doctor-handover', '医生交接',
    '/personnel/doctor-handover', 'personnel-doctor-handover',
    'user', 'PERSONNEL_DOCTOR_HANDOVER', 43
  UNION ALL SELECT 'settings-personnel-shift-change', '护士交接班',
    '/personnel/shift-changes', 'personnel-shift-change',
    'operation', 'PERSONNEL_SHIFT_CHANGE', 44
  UNION ALL SELECT 'settings-personnel-meeting-handover', '会议交接',
    '/personnel/meeting-handover', 'personnel-meeting-handover',
    'memo', 'PERSONNEL_MEETING_HANDOVER', 45
  UNION ALL SELECT 'settings-personnel-shift-document', '排班文书变更',
    '/personnel/shift-document-changes', 'personnel-shift-document',
    'document', 'PERSONNEL_SHIFT_DOCUMENT_CHANGE', 46
) AS seed
WHERE application.application_key = 'system-settings'
  AND NOT EXISTS (
    SELECT 1
    FROM project_business_application_menus AS existing
    WHERE existing.project_id = application.project_id
      AND (
        existing.path = seed.path
        OR (
          existing.application_id = application.application_id
          AND existing.menu_key = seed.menu_key
        )
      )
  );

UPDATE project_business_application_menus
SET
  component_key = CASE path
    WHEN '/personnel/schedules' THEN 'personnel-schedule'
    WHEN '/personnel/shift-maintenance' THEN 'personnel-shift-maintenance'
    WHEN '/personnel/doctor-handover' THEN 'personnel-doctor-handover'
    WHEN '/personnel/shift-changes' THEN 'personnel-shift-change'
    WHEN '/personnel/meeting-handover' THEN 'personnel-meeting-handover'
    WHEN '/personnel/shift-document-changes' THEN 'personnel-shift-document'
    ELSE component_key
  END,
  enabled = 1,
  navigation_visible = 1,
  version = version + 1
WHERE path IN (
  '/personnel/schedules',
  '/personnel/shift-maintenance',
  '/personnel/doctor-handover',
  '/personnel/shift-changes',
  '/personnel/meeting-handover',
  '/personnel/shift-document-changes'
);

INSERT INTO project_menus (
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  parent.project_id,
  parent.menu_id,
  seed.menu_name,
  seed.path,
  seed.component,
  'C',
  seed.module_code,
  CONCAT(parent.project_id, ':', seed.module_code, ':0000'),
  seed.icon,
  seed.order_num,
  '0',
  '0'
FROM project_menus AS parent
JOIN (
  SELECT '护士排班' AS menu_name, 'personnel/schedules' AS path,
    'personnel-schedule' AS component, 'PERSONNEL_SCHEDULE' AS module_code,
    'User' AS icon, 20 AS order_num
  UNION ALL SELECT '班次维护', 'personnel/shift-maintenance',
    'personnel-shift-maintenance', 'PERSONNEL_SHIFT_MAINTENANCE', 'Setting', 30
  UNION ALL SELECT '医生交接', 'personnel/doctor-handover',
    'personnel-doctor-handover', 'PERSONNEL_DOCTOR_HANDOVER', 'User', 40
  UNION ALL SELECT '护士交接班', 'personnel/shift-changes',
    'personnel-shift-change', 'PERSONNEL_SHIFT_CHANGE', 'Operation', 50
  UNION ALL SELECT '会议交接', 'personnel/meeting-handover',
    'personnel-meeting-handover', 'PERSONNEL_MEETING_HANDOVER', 'Memo', 60
  UNION ALL SELECT '排班文书变更', 'personnel/shift-document-changes',
    'personnel-shift-document', 'PERSONNEL_SHIFT_DOCUMENT_CHANGE', 'Document', 70
) AS seed
WHERE parent.menu_type = 'M'
  AND parent.path = 'personnel'
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = parent.project_id
      AND existing.path = seed.path
  );

UPDATE project_menus
SET
  component = CASE path
    WHEN 'personnel/schedules' THEN 'personnel-schedule'
    WHEN 'personnel/shift-maintenance' THEN 'personnel-shift-maintenance'
    WHEN 'personnel/doctor-handover' THEN 'personnel-doctor-handover'
    WHEN 'personnel/shift-changes' THEN 'personnel-shift-change'
    WHEN 'personnel/meeting-handover' THEN 'personnel-meeting-handover'
    WHEN 'personnel/shift-document-changes' THEN 'personnel-shift-document'
    ELSE component
  END,
  status = '0'
WHERE path IN (
  'personnel/schedules',
  'personnel/shift-maintenance',
  'personnel/doctor-handover',
  'personnel/shift-changes',
  'personnel/meeting-handover',
  'personnel/shift-document-changes',
  '/personnel/schedules',
  '/personnel/shift-maintenance',
  '/personnel/doctor-handover',
  '/personnel/shift-changes',
  '/personnel/meeting-handover',
  '/personnel/shift-document-changes'
);

-- +goose Down
DELETE FROM project_business_application_menus
WHERE menu_key IN (
  'settings-personnel-schedule',
  'settings-personnel-shift-maintenance',
  'settings-personnel-doctor-handover',
  'settings-personnel-shift-change',
  'settings-personnel-meeting-handover',
  'settings-personnel-shift-document'
);

DELETE FROM project_menus
WHERE path IN (
  'personnel/schedules',
  'personnel/shift-maintenance',
  'personnel/doctor-handover',
  'personnel/shift-changes',
  'personnel/meeting-handover',
  'personnel/shift-document-changes'
)
AND component IN (
  'personnel-schedule',
  'personnel-shift-maintenance',
  'personnel-doctor-handover',
  'personnel-shift-change',
  'personnel-meeting-handover',
  'personnel-shift-document'
);
