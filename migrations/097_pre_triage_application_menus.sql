-- +goose Up
-- 将预检分诊已迁移页面注册到预检分诊应用，并切换到 Vue 3 组件键。

INSERT INTO project_business_application_menus (
  project_id, application_id, menu_key, title, path, component_key,
  icon_key, group_name, permission_module, order_num, enabled,
  navigation_visible, patient_context_required
)
SELECT
  application.project_id, application.application_id, seed.menu_key, seed.title,
  seed.path, seed.component_key, seed.icon_key, '预检业务', seed.permission_module,
  seed.order_num, 1, 1, 0
FROM project_business_applications AS application
JOIN (
  SELECT 'pre-triage-patients' AS menu_key, '预检患者列表' AS title,
    '/pre-triage/patients' AS path, 'pre-triage-patients' AS component_key,
    'user' AS icon_key, 'PATIENT' AS permission_module, 20 AS order_num
  UNION ALL SELECT 'pre-triage-injury', '群伤事件',
    '/pre-triage/injury', 'mass-casualty-events',
    'first-aid-kit', 'PRE_TRIAGE_INJURY', 30
  UNION ALL SELECT 'pre-triage-grade', '分诊分级',
    '/pre-triage/grade', 'triage-timeout-rules',
    'timer', 'PRE_TRIAGE_REMINDER', 40
  UNION ALL SELECT 'pre-triage-greenway', '绿色通道',
    '/pre-triage/greenway', 'green-way-patients',
    'activity', 'PATIENT', 50
  UNION ALL SELECT 'pre-triage-reminder', '候诊超时提醒',
    '/pre-triage/reminder', 'triage-timeout-reminders',
    'bell', 'PRE_TRIAGE_REMINDER', 60
  UNION ALL SELECT 'pre-triage-equipment', '设备租借维修',
    '/pre-triage/equipment', 'equipment-lease',
    'setting', 'PRE_TRIAGE_LEASE', 70
) AS seed
WHERE application.application_key = 'pre-triage'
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
    WHEN '/pre-triage/patients' THEN 'pre-triage-patients'
    WHEN '/pre-triage/injury' THEN 'mass-casualty-events'
    WHEN '/pre-triage/grade' THEN 'triage-timeout-rules'
    WHEN '/pre-triage/greenway' THEN 'green-way-patients'
    WHEN '/pre-triage/reminder' THEN 'triage-timeout-reminders'
    WHEN '/pre-triage/equipment' THEN 'equipment-lease'
    ELSE component_key
  END,
  enabled = 1,
  navigation_visible = 1,
  version = version + 1
WHERE path IN (
  '/pre-triage/patients',
  '/pre-triage/injury',
  '/pre-triage/grade',
  '/pre-triage/greenway',
  '/pre-triage/reminder',
  '/pre-triage/equipment'
);

UPDATE project_menus
SET
  component = CASE path
    WHEN 'pre-triage/patients' THEN 'pre-triage-patients'
    WHEN 'pre-triage/injury' THEN 'mass-casualty-events'
    WHEN 'pre-triage/grade' THEN 'triage-timeout-rules'
    WHEN 'pre-triage/greenway' THEN 'green-way-patients'
    WHEN 'pre-triage/reminder' THEN 'triage-timeout-reminders'
    WHEN 'pre-triage/equipment' THEN 'equipment-lease'
    ELSE component
  END
WHERE path IN (
  'pre-triage/patients',
  'pre-triage/injury',
  'pre-triage/grade',
  'pre-triage/greenway',
  'pre-triage/reminder',
  'pre-triage/equipment'
);

-- +goose Down
DELETE FROM project_business_application_menus
WHERE menu_key IN (
  'pre-triage-patients',
  'pre-triage-injury',
  'pre-triage-grade',
  'pre-triage-greenway',
  'pre-triage-reminder',
  'pre-triage-equipment'
);

UPDATE project_menus
SET component = CASE path
  WHEN 'pre-triage/patients' THEN 'menu-pre-examination-triage/pre-triage-patient/patient-list/index.vue'
  WHEN 'pre-triage/injury' THEN 'menu-pre-examination-triage/pre-triage-injury/index.vue'
  WHEN 'pre-triage/grade' THEN 'menu-pre-examination-triage/pre-triage-grade/index.vue'
  WHEN 'pre-triage/greenway' THEN 'menu-room-preTriage/preTriage-greenWay/index.vue'
  WHEN 'pre-triage/reminder' THEN 'menu-pre-examination-triage/pre-triage-reminder/index.vue'
  WHEN 'pre-triage/equipment' THEN 'menu-pre-examination-triage/pre-lease-record/index.vue'
  ELSE component
END
WHERE path IN (
  'pre-triage/patients',
  'pre-triage/injury',
  'pre-triage/grade',
  'pre-triage/greenway',
  'pre-triage/reminder',
  'pre-triage/equipment'
);
