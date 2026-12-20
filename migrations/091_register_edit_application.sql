-- +goose Up
-- 将登记编辑菜单切换到 Vue 3 组件键 register-edit，并要求患者就诊序号。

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
  'registration-edit-records',
  '登记编辑',
  '/registration-edit/records',
  'register-edit',
  'clipboard-plus',
  '预检分诊',
  'REGISTRATION_EDIT',
  25,
  1,
  1,
  1
FROM project_business_applications AS application
WHERE application.application_key = 'pre-triage'
  AND NOT EXISTS (
    SELECT 1
    FROM project_business_application_menus AS existing
    WHERE existing.project_id = application.project_id
      AND (
        existing.path = '/registration-edit/records'
        OR (
          existing.application_id = application.application_id
          AND existing.menu_key = 'registration-edit-records'
        )
      )
  );

UPDATE project_business_application_menus
SET
  title = '登记编辑',
  path = '/registration-edit/records',
  component_key = 'register-edit',
  permission_module = 'REGISTRATION_EDIT',
  enabled = 1,
  navigation_visible = 1,
  patient_context_required = 1,
  version = version + 1
WHERE path IN ('/registration-edit/records', 'registration-edit/records', '/registerEdit/edit')
   OR component_key IN ('views/menu-register-edit/index.vue', 'menu-register-edit', 'register-edit');

UPDATE project_menus
SET
  menu_name = '登记编辑',
  path = 'registration-edit/records',
  component = 'register-edit',
  module_code = 'REGISTRATION_EDIT',
  permission_code = CONCAT(project_id, ':REGISTRATION_EDIT:0000'),
  status = '0'
WHERE path IN ('registration-edit/records', '/registration-edit/records')
   OR component IN ('views/menu-register-edit/index.vue', 'src/views/menu-register-edit/index.vue');

-- +goose Down
UPDATE project_business_application_menus
SET
  component_key = 'views/menu-register-edit/index.vue',
  patient_context_required = 0,
  version = version + 1
WHERE path = '/registration-edit/records'
  AND component_key = 'register-edit';

UPDATE project_menus
SET component = 'views/menu-register-edit/index.vue'
WHERE path = 'registration-edit/records'
  AND component = 'register-edit';
