-- Register the aesthetic outpatient workspace for every enabled project.
-- Seeds only fill missing rows so rerunning the migration never overwrites
-- project-specific application settings or manually adjusted role grants.

INSERT INTO project_business_applications (
  project_id, application_key, name, short_name, description, icon_key,
  color, soft_color, order_num, enabled, default_path
)
SELECT
  project.project_id,
  'aesthetic',
  '医美门诊',
  '医美',
  '客户、预约、咨询方案、收银、治疗、随访与经营分析',
  'sparkles',
  '#0F766E',
  '#E7F5F2',
  40,
  1,
  '/aesthetic/dashboard'
FROM projects AS project
WHERE project.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_business_applications AS existing
    WHERE existing.project_id = project.project_id
      AND existing.application_key = 'aesthetic'
  );

INSERT IGNORE INTO project_business_application_menus (
  project_id, application_id, parent_menu_id, node_type, menu_key, title,
  path, component_key, icon_key, group_name, permission_module,
  permission_mask, order_num, enabled, navigation_visible,
  patient_context_required
)
SELECT
  application.project_id,
  application.application_id,
  NULL,
  'PAGE',
  seed.menu_key,
  seed.title,
  seed.path,
  'aesthetic-web',
  seed.icon_key,
  seed.group_name,
  seed.permission_module,
  seed.permission_mask,
  seed.order_num,
  1,
  1,
  0
FROM project_business_applications AS application
JOIN (
  SELECT 'aesthetic-dashboard' AS menu_key, '运营首页' AS title,
    '/aesthetic/dashboard' AS path, 'monitor' AS icon_key,
    '经营分析' AS group_name, 'AESTHETIC_REPORT' AS permission_module,
    17 AS permission_mask, 10 AS order_num
  UNION ALL SELECT 'aesthetic-customers', '客户工作台',
    '/aesthetic/customers', 'user', '客户运营', 'AESTHETIC_CUSTOMER', 31, 20
  UNION ALL SELECT 'aesthetic-appointments', '预约日历',
    '/aesthetic/appointments', 'calendar', '预约管理', 'AESTHETIC_APPOINTMENT', 31, 30
  UNION ALL SELECT 'aesthetic-consultations', '咨询方案',
    '/aesthetic/consultations', 'memo', '医疗管理', 'AESTHETIC_CONSULTATION', 71, 40
  UNION ALL SELECT 'aesthetic-cashier', '收银台',
    '/aesthetic/cashier', 'tickets', '交易与财务', 'AESTHETIC_CASHIER', 87, 50
  UNION ALL SELECT 'aesthetic-treatments', '治疗执行',
    '/aesthetic/treatments', 'first-aid-kit', '医疗管理', 'AESTHETIC_TREATMENT', 71, 60
  UNION ALL SELECT 'aesthetic-follow-ups', '随访队列',
    '/aesthetic/follow-ups', 'phone', '客户运营', 'AESTHETIC_FOLLOWUP', 31, 70
  UNION ALL SELECT 'aesthetic-daily-close', '日结',
    '/aesthetic/daily-close', 'wallet', '交易与财务', 'AESTHETIC_CASHIER', 69, 80
  UNION ALL SELECT 'aesthetic-reports', '经营报表',
    '/aesthetic/reports', 'data-analysis', '经营分析', 'AESTHETIC_REPORT', 17, 90
  UNION ALL SELECT 'aesthetic-imports', '导入中心',
    '/aesthetic/imports', 'upload', '系统设置', 'AESTHETIC_IMPORT', 99, 100
  UNION ALL SELECT 'aesthetic-catalogs', '基础配置',
    '/aesthetic/catalogs', 'setting', '系统设置', 'AESTHETIC_CATALOG', 31, 110
) AS seed ON 1 = 1
WHERE application.application_key = 'aesthetic';

-- RBAC modules are separate from application navigation. This keeps ORDER
-- authorization independent from cashier operations even though both are
-- presented in the same frontend workstation.
INSERT INTO project_menus (
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  project.project_id,
  0,
  seed.menu_name,
  seed.path,
  'aesthetic-web',
  'C',
  seed.module_code,
  CONCAT(project.project_id, ':', seed.module_code, ':0000'),
  seed.icon,
  seed.order_num,
  '1',
  '0'
FROM projects AS project
JOIN (
  SELECT '医美客户授权' AS menu_name, 'aesthetic/customers' AS path,
    'AESTHETIC_CUSTOMER' AS module_code, 'User' AS icon, 1400 AS order_num
  UNION ALL SELECT '医美目录授权', 'aesthetic/catalogs',
    'AESTHETIC_CATALOG', 'Collection', 1410
  UNION ALL SELECT '医美预约授权', 'aesthetic/appointments',
    'AESTHETIC_APPOINTMENT', 'Calendar', 1420
  UNION ALL SELECT '医美咨询授权', 'aesthetic/consultations',
    'AESTHETIC_CONSULTATION', 'Memo', 1430
  UNION ALL SELECT '医美治疗授权', 'aesthetic/treatments',
    'AESTHETIC_TREATMENT', 'FirstAidKit', 1440
  UNION ALL SELECT '医美订单授权', 'aesthetic/orders-permission',
    'AESTHETIC_ORDER', 'List', 1450
  UNION ALL SELECT '医美收银授权', 'aesthetic/cashier',
    'AESTHETIC_CASHIER', 'Tickets', 1460
  UNION ALL SELECT '医美随访授权', 'aesthetic/follow-ups',
    'AESTHETIC_FOLLOWUP', 'Phone', 1470
  UNION ALL SELECT '医美报表授权', 'aesthetic/reports',
    'AESTHETIC_REPORT', 'DataAnalysis', 1480
  UNION ALL SELECT '医美导入授权', 'aesthetic/imports',
    'AESTHETIC_IMPORT', 'Upload', 1490
) AS seed ON 1 = 1
WHERE project.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus AS existing
    WHERE existing.project_id = project.project_id
      AND existing.module_code = seed.module_code
  );

-- Role templates are intentionally unassigned. Project administrators can
-- assign users after reviewing each project's staffing and data scope.
INSERT INTO roles (
  project_id, parent_role_id, role_name, role_key, is_admin, role_level,
  can_delegate, data_scope, status, remark
)
SELECT
  project.project_id,
  0,
  seed.role_name,
  seed.role_key,
  0,
  seed.role_level,
  seed.can_delegate,
  seed.data_scope,
  '0',
  '医美门诊标准角色模板；上线前按项目复核并分配人员'
FROM projects AS project
JOIN (
  SELECT '医美门诊负责人' AS role_name, 'aesthetic_clinic_manager' AS role_key,
    20 AS role_level, 1 AS can_delegate, 'ALL' AS data_scope
  UNION ALL SELECT '医美咨询师', 'aesthetic_consultant', 30, 0, 'DEPARTMENT'
  UNION ALL SELECT '医美收银员', 'aesthetic_cashier', 30, 0, 'DEPARTMENT'
  UNION ALL SELECT '医美治疗人员', 'aesthetic_practitioner', 30, 0, 'DEPARTMENT'
  UNION ALL SELECT '医美随访专员', 'aesthetic_followup_specialist', 30, 0, 'DEPARTMENT'
) AS seed ON 1 = 1
WHERE project.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM roles AS existing
    WHERE existing.project_id = project.project_id
      AND existing.role_key = seed.role_key
  );

-- Existing project administrators receive the complete seven-bit standard
-- mask. Bitwise OR preserves any custom high bits already assigned.
INSERT INTO role_menu_permissions (role_id, menu_id, permission_mask)
SELECT role.role_id, menu.menu_id, 127
FROM roles AS role
JOIN project_menus AS menu
  ON menu.project_id = role.project_id
 AND menu.module_code IN (
   'AESTHETIC_CUSTOMER', 'AESTHETIC_CATALOG', 'AESTHETIC_APPOINTMENT',
   'AESTHETIC_CONSULTATION', 'AESTHETIC_TREATMENT', 'AESTHETIC_ORDER',
   'AESTHETIC_CASHIER', 'AESTHETIC_FOLLOWUP', 'AESTHETIC_REPORT',
   'AESTHETIC_IMPORT'
 )
WHERE role.is_admin = 1
  AND role.status = '0'
ON DUPLICATE KEY UPDATE
  permission_mask = role_menu_permissions.permission_mask | VALUES(permission_mask);

INSERT INTO role_menu_permissions (role_id, menu_id, permission_mask)
SELECT role.role_id, menu.menu_id, grant_seed.permission_mask
FROM roles AS role
JOIN (
  SELECT 'aesthetic_clinic_manager' AS role_key, 'AESTHETIC_CUSTOMER' AS module_code, 127 AS permission_mask
  UNION ALL SELECT 'aesthetic_clinic_manager', 'AESTHETIC_CATALOG', 127
  UNION ALL SELECT 'aesthetic_clinic_manager', 'AESTHETIC_APPOINTMENT', 127
  UNION ALL SELECT 'aesthetic_clinic_manager', 'AESTHETIC_CONSULTATION', 127
  UNION ALL SELECT 'aesthetic_clinic_manager', 'AESTHETIC_TREATMENT', 127
  UNION ALL SELECT 'aesthetic_clinic_manager', 'AESTHETIC_ORDER', 127
  UNION ALL SELECT 'aesthetic_clinic_manager', 'AESTHETIC_CASHIER', 127
  UNION ALL SELECT 'aesthetic_clinic_manager', 'AESTHETIC_FOLLOWUP', 127
  UNION ALL SELECT 'aesthetic_clinic_manager', 'AESTHETIC_REPORT', 127
  UNION ALL SELECT 'aesthetic_clinic_manager', 'AESTHETIC_IMPORT', 127

  UNION ALL SELECT 'aesthetic_consultant', 'AESTHETIC_CUSTOMER', 7
  UNION ALL SELECT 'aesthetic_consultant', 'AESTHETIC_CATALOG', 1
  UNION ALL SELECT 'aesthetic_consultant', 'AESTHETIC_APPOINTMENT', 7
  UNION ALL SELECT 'aesthetic_consultant', 'AESTHETIC_CONSULTATION', 71
  UNION ALL SELECT 'aesthetic_consultant', 'AESTHETIC_TREATMENT', 1
  UNION ALL SELECT 'aesthetic_consultant', 'AESTHETIC_ORDER', 3
  UNION ALL SELECT 'aesthetic_consultant', 'AESTHETIC_FOLLOWUP', 7
  UNION ALL SELECT 'aesthetic_consultant', 'AESTHETIC_REPORT', 17

  UNION ALL SELECT 'aesthetic_cashier', 'AESTHETIC_CUSTOMER', 1
  UNION ALL SELECT 'aesthetic_cashier', 'AESTHETIC_ORDER', 5
  UNION ALL SELECT 'aesthetic_cashier', 'AESTHETIC_CASHIER', 87
  UNION ALL SELECT 'aesthetic_cashier', 'AESTHETIC_REPORT', 17

  UNION ALL SELECT 'aesthetic_practitioner', 'AESTHETIC_CUSTOMER', 1
  UNION ALL SELECT 'aesthetic_practitioner', 'AESTHETIC_APPOINTMENT', 5
  UNION ALL SELECT 'aesthetic_practitioner', 'AESTHETIC_CONSULTATION', 1
  UNION ALL SELECT 'aesthetic_practitioner', 'AESTHETIC_TREATMENT', 71
  UNION ALL SELECT 'aesthetic_practitioner', 'AESTHETIC_FOLLOWUP', 7

  UNION ALL SELECT 'aesthetic_followup_specialist', 'AESTHETIC_CUSTOMER', 1
  UNION ALL SELECT 'aesthetic_followup_specialist', 'AESTHETIC_TREATMENT', 1
  UNION ALL SELECT 'aesthetic_followup_specialist', 'AESTHETIC_FOLLOWUP', 7
) AS grant_seed ON grant_seed.role_key = role.role_key
JOIN project_menus AS menu
  ON menu.project_id = role.project_id
 AND menu.module_code = grant_seed.module_code
WHERE role.status = '0'
ON DUPLICATE KEY UPDATE
  permission_mask = role_menu_permissions.permission_mask | VALUES(permission_mask);
