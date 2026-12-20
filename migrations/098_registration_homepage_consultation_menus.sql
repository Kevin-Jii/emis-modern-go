-- +goose Up
-- 将挂号表单、急诊首页和会诊登记注册到应用中心，并切换到 Vue 3 组件键。

INSERT INTO project_business_applications (
  project_id, application_key, name, short_name, description, icon_key,
  color, soft_color, order_num, enabled, default_path
)
SELECT
  project.project_id, seed.application_key, seed.name, seed.short_name,
  seed.description, seed.icon_key, seed.color, seed.soft_color,
  seed.order_num, 1, seed.default_path
FROM projects AS project
JOIN (
  SELECT 'registration' AS application_key, '挂号表单' AS name, '挂号' AS short_name,
    '犬伤、普通、发热和传染病登记' AS description, 'clipboard-plus' AS icon_key,
    '#0F766E' AS color, '#E6F4F1' AS soft_color, 8 AS order_num,
    '/registration/general-patients' AS default_path
  UNION ALL SELECT 'emergency-homepage', '急诊首页', '首页',
    '急诊就诊量、分诊等级和当日统计', 'monitor',
    '#1D4ED8', '#E8F0FE', 4, '/home/dashboard'
  UNION ALL SELECT 'consultation-registration', '会诊登记', '会诊',
    '会诊登记列表与审签状态', 'tickets',
    '#7C3AED', '#F3EEFF', 28, '/consultation-registration'
) AS seed ON 1 = 1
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
  project_id, application_id, menu_key, title, path, component_key,
  icon_key, group_name, permission_module, order_num, enabled,
  navigation_visible, patient_context_required
)
SELECT
  application.project_id, application.application_id, seed.menu_key, seed.title,
  seed.path, seed.component_key, seed.icon_key, seed.group_name,
  seed.permission_module, seed.order_num, 1, 1, 0
FROM project_business_applications AS application
JOIN (
  SELECT 'registration' AS application_key, 'registration-dog-injection' AS menu_key,
    '犬伤注射登记' AS title, '/registration/dog-injection' AS path,
    'registration-dog-injection' AS component_key, 'first-aid-kit' AS icon_key,
    '挂号业务' AS group_name, 'DOG_VACCINATION' AS permission_module, 10 AS order_num
  UNION ALL SELECT 'registration', 'registration-dog-outpatient', '犬伤门诊登记',
    '/registration/dog-outpatient', 'registration-dog-outpatient', 'user',
    '挂号业务', 'DOG_INJURY', 20
  UNION ALL SELECT 'registration', 'registration-general-patients', '普通患者登记',
    '/registration/general-patients', 'registration-general-patients', 'user',
    '挂号业务', 'GENERAL_REGISTRATION', 30
  UNION ALL SELECT 'registration', 'registration-fever', '发热患者登记',
    '/registration/triage-fever', 'registration-fever', 'activity',
    '挂号业务', 'FEVER_REGISTRATION', 40
  UNION ALL SELECT 'registration', 'registration-infectious', '传染病登记',
    '/registration/triage-infectious', 'registration-infectious', 'memo',
    '挂号业务', 'INFECTIOUS_REGISTRATION', 50
  UNION ALL SELECT 'emergency-homepage', 'emergency-homepage-dashboard', '急诊首页',
    '/home/dashboard', 'emergency-homepage', 'monitor',
    '急诊首页', '', 10
  UNION ALL SELECT 'consultation-registration', 'consultation-registration-list', '会诊登记',
    '/consultation-registration', 'consultation-registration', 'tickets',
    '会诊业务', 'NOT_MENU_CONSULTATION_REG', 10
) AS seed ON seed.application_key = application.application_key
WHERE NOT EXISTS (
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

UPDATE project_menus
SET
  component = CASE path
    WHEN 'registration/dog-injection' THEN 'registration-dog-injection'
    WHEN 'registration/dog-outpatient' THEN 'registration-dog-outpatient'
    WHEN 'registration/general-patients' THEN 'registration-general-patients'
    WHEN 'registration/triage-fever' THEN 'registration-fever'
    WHEN 'registration/triage-infectious' THEN 'registration-infectious'
    WHEN 'home/dashboard' THEN 'emergency-homepage'
    WHEN 'consultationReg' THEN 'consultation-registration'
    ELSE component
  END
WHERE path IN (
  'registration/dog-injection',
  'registration/dog-outpatient',
  'registration/general-patients',
  'registration/triage-fever',
  'registration/triage-infectious',
  'home/dashboard',
  'consultationReg'
);

-- +goose Down
DELETE FROM project_business_application_menus
WHERE menu_key IN (
  'registration-dog-injection',
  'registration-dog-outpatient',
  'registration-general-patients',
  'registration-fever',
  'registration-infectious',
  'emergency-homepage-dashboard',
  'consultation-registration-list'
);

DELETE FROM project_business_applications
WHERE application_key IN ('registration', 'emergency-homepage', 'consultation-registration');

UPDATE project_menus
SET component = CASE path
  WHEN 'registration/dog-injection' THEN 'menu-form-registration/registration-dog-injection/index.vue'
  WHEN 'registration/dog-outpatient' THEN 'menu-form-registration/registration-dog-outpatient/index.vue'
  WHEN 'registration/general-patients' THEN 'menu-form-registration/registration-general-patients/index.vue'
  WHEN 'registration/triage-fever' THEN 'menu-form-registration/registration-triage-fever/index.vue'
  WHEN 'registration/triage-infectious' THEN 'menu-form-registration/registration-triage-infectious/index-Sympotom.vue'
  WHEN 'home/dashboard' THEN 'views/emergency-homePage/homePage-index/index.vue'
  WHEN 'consultationReg' THEN 'not-menu-consultation-reg/index.vue'
  ELSE component
END
WHERE path IN (
  'registration/dog-injection',
  'registration/dog-outpatient',
  'registration/general-patients',
  'registration/triage-fever',
  'registration/triage-infectious',
  'home/dashboard',
  'consultationReg'
);
