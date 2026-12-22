-- +goose Up

-- 清库重建种子对账（自愈）：修复「项目种子晚于菜单/应用种子」导致
-- 空库或半清库后菜单、应用、授权静默缺失的问题。全部语句幂等，
-- 只补缺失行、不覆盖运营期已改的 base_url/菜单内容（049/054 原种子
-- 的 ON DUPLICATE 口径除外，与原迁移保持一致）。
-- 前置修复在迁移 001（项目+admin 角色前置种入）与 Store.Seed
-- （项目/角色 ON DUPLICATE KEY 幂等）；本迁移负责已跑过旧迁移链
-- 的存量库对账补种。

-- 1) 项目与示例院区绑定对账
INSERT INTO projects(code, name, description, base_url, system_id, enabled)
VALUES
  ('emis-unified', '急诊综合系统', '急诊业务平台', 'http://127.0.0.1:9522', '2001705', 1),
  ('manager', '项目管理平台', '项目管理与配置平台', 'http://127.0.0.1:9527', 'manager', 1),
  ('first-aid', '急救中心', '急救专病与患者协同管理平台', 'http://127.0.0.1:8711', 'first-aid-web', 1),
  ('dynamic-form', '动态表单平台', '跨业务项目复用的动态表单设计与运行平台', 'http://127.0.0.1:8712', 'dynamic-form-web', 1)
ON DUPLICATE KEY UPDATE code = VALUES(code);

INSERT INTO campuses(code, name, description, enabled)
VALUES ('00000001', '示例院区', '用于承接已有示例项目的默认院区', 1)
ON DUPLICATE KEY UPDATE code = VALUES(code);

INSERT IGNORE INTO campus_projects(campus_id, project_id)
SELECT c.campus_id, p.project_id
FROM campuses c
JOIN projects p ON p.system_id IN ('2001705', 'manager', 'first-aid-web', 'dynamic-form-web')
WHERE c.code = '00000001';

-- 2) 种子角色：平台管理员 / 平台开发者 / 跨院区汇总
INSERT INTO roles(project_id, role_name, role_key, is_admin, can_delegate, data_scope, status, remark)
VALUES
  (0, '平台管理员', 'admin', 1, 1, 'ALL', '0', '统一身份认证平台管理员'),
  (0, '平台开发者', 'developer', 0, 0, 'SELF', '0', '维护项目接入和项目菜单，不含院区配置权限'),
  (0, '跨院区汇总', 'campus-summary', 0, 0, 'ALL', '0', '显式授权跨院区汇总查询（campus:summary:read）')
ON DUPLICATE KEY UPDATE role_name = VALUES(role_name), status = '0';

-- 3) permissions 行对账：平台菜单声明码 + 开发者通配 + 汇总码。
-- campus:summary:read 只能在此（及 finalizeAuthorizationSeed）种入，
-- 001 的历史兼容清理会删除 campus:% 权限行。
INSERT IGNORE INTO permissions(permission_code, description)
SELECT DISTINCT permission_code, menu_name FROM platform_menus
WHERE permission_code IS NOT NULL AND permission_code <> '';

INSERT INTO permissions(permission_code, description)
VALUES
  ('system:projects:*', '平台开发者权限'),
  ('system:project-menus:*', '平台开发者权限'),
  ('campus:summary:read', '跨院区汇总查询')
ON DUPLICATE KEY UPDATE description = VALUES(description);

INSERT IGNORE INTO role_permissions(role_id, permission_id)
SELECT r.role_id, p.permission_id
FROM roles r JOIN permissions p
  ON p.permission_code IN ('system:projects:*', 'system:project-menus:*')
WHERE r.project_id = 0 AND r.role_key = 'developer';

INSERT IGNORE INTO role_permissions(role_id, permission_id)
SELECT r.role_id, p.permission_id
FROM roles r JOIN permissions p ON p.permission_code = 'campus:summary:read'
WHERE r.project_id = 0 AND r.role_key = 'campus-summary';

-- 4) 049 应用中心种子补种（护理/医生/护士/文书/系统设置应用与菜单）
INSERT INTO project_business_applications(
  project_id, application_key, name, short_name, description, icon_key,
  color, soft_color, order_num, enabled, default_path
)
SELECT p.project_id, seed.application_key, seed.name, seed.short_name,
  seed.description, seed.icon_key, seed.color, seed.soft_color,
  seed.order_num, 1, seed.default_path
FROM projects p
JOIN (
  SELECT 'nursing-management' AS application_key, '护理管理' AS name, '护理' AS short_name,
    '护理评估、记录、交接与护理单管理' AS description, 'user-filled' AS icon_key,
    '#2878D0' AS color, '#EAF3FC' AS soft_color, 10 AS order_num,
    '/nursingManage' AS default_path
  UNION ALL SELECT 'doctor-workstation', '医生工作站', '医生',
    '医嘱开立、医嘱撤销与费用撤销', 'first-aid-kit', '#6B57B8', '#F0EDFB', 20,
    '/doctor/orders'
  UNION ALL SELECT 'nurse-workstation', '护士工作站', '护士',
    '医嘱执行、计费、交班与护理统计', 'user-filled', '#16856F', '#E8F6F2', 30,
    '/nurse/fee-cancellations'
  UNION ALL SELECT 'document-center', '文书管理', '文书',
    '临床文书、模板版本与打印任务', 'document', '#B36A1B', '#FBF1E5', 40,
    '/documents/records'
  UNION ALL SELECT 'system-settings', '系统设置', '设置',
    '应用、字典、设备与人员基础配置', 'setting', '#546273', '#EEF1F4', 50,
    '/application-center/config'
) seed ON 1=1
WHERE p.system_id='2001705' AND p.enabled=1
ON DUPLICATE KEY UPDATE application_key=VALUES(application_key);

INSERT INTO project_business_application_menus(
  project_id, application_id, menu_key, title, path, component_key,
  icon_key, group_name, permission_module, order_num, enabled
)
SELECT p.project_id, application.application_id, seed.menu_key, seed.title,
  seed.path, seed.component_key, seed.icon_key, seed.group_name,
  seed.permission_module, seed.order_num, 1
FROM projects p
JOIN project_business_applications application
  ON application.project_id=p.project_id
JOIN (
  SELECT 'nursing-management' AS application_key, 'nursing-overview' AS menu_key,
    '护理管理' AS title, '/nursingManage' AS path, 'nursing-management' AS component_key,
    'data-analysis' AS icon_key, '护理业务' AS group_name,
    'MENU_MANAGE_NURSING' AS permission_module, 10 AS order_num
  UNION ALL SELECT 'nursing-management', 'nursing-assessment', '护理评估',
    '/menu_manage_nursing_nursing_sheet_assessment', 'nursing-assessment', 'memo',
    '护理业务', 'NURSING_SHEET_ASSESSMENT', 20
  UNION ALL SELECT 'nursing-management', 'nursing-records', '护理记录',
    '/menu_manage_nursing_nursing_sheet_condition_condition_record_sheet', 'nursing-records',
    'tickets', '护理业务', 'NURSING_CONDITION_RECORD', 30
  UNION ALL SELECT 'nursing-management', 'nursing-handover', '护理交接',
    '/menu_manage_nursing_nursing_sheet_handover', 'nursing-records', 'operation',
    '护理业务', 'NURSING_HANDOVER', 40
  UNION ALL SELECT 'nursing-management', 'nursing-links', '护理单链接',
    '/menu_manage_nursing_nursing_third_link', 'nursing-third-link', 'collection',
    '扩展功能', 'NURSING_EXTERNAL_LINK', 50

  UNION ALL SELECT 'doctor-workstation', 'doctor-orders', '医嘱管理',
    '/doctor/orders', 'doctor-workstation', 'first-aid-kit', '诊疗工作台', 'DOCTOR_ORDER', 10
  UNION ALL SELECT 'doctor-workstation', 'doctor-order-revocations', '医嘱撤销',
    '/doctor/order-revocations', 'doctor-workstation', 'operation', '诊疗工作台',
    'DOCTOR_ORDER_REVOCATION', 20
  UNION ALL SELECT 'doctor-workstation', 'doctor-fee-cancellations', '费用撤销',
    '/doctor/fee-cancellations', 'doctor-workstation', 'tickets', '诊疗工作台',
    'DOCTOR_FEE_CANCELLATION', 30

  UNION ALL SELECT 'nurse-workstation', 'fee-cancellations', '费用撤销',
    '/nurse/fee-cancellations', 'nurse-workstation', 'list', '执行与计费',
    'NURSE_FEE_CANCELLATION', 10
  UNION ALL SELECT 'nurse-workstation', 'order-records', '医嘱执行记录',
    '/nurse/order-records', 'nurse-workstation', 'operation', '执行与计费',
    'NURSE_ORDER_RECORD', 20
  UNION ALL SELECT 'nurse-workstation', 'order-execution', '医嘱执行',
    '/nurse/order-execution', 'nurse-workstation', 'tickets', '执行与计费',
    'NURSE_ORDER_EXECUTION', 30
  UNION ALL SELECT 'nurse-workstation', 'order-splitting', '医嘱拆分',
    '/nurse/order-splitting', 'nurse-workstation', 'memo', '执行与计费',
    'NURSE_ORDER_SPLIT', 40
  UNION ALL SELECT 'nurse-workstation', 'billing-checks', '计费核对',
    '/nurse/billing-checks', 'nurse-workstation', 'data-analysis', '执行与计费',
    'NURSE_BILLING_CHECK', 50
  UNION ALL SELECT 'nurse-workstation', 'department-statistics', '科室统计',
    '/nurse/department-statistics', 'nurse-workstation', 'list', '交班与文书',
    'NURSE_DEPARTMENT_STATISTICS', 60
  UNION ALL SELECT 'nurse-workstation', 'shift-changes', '护士交班',
    '/nurse/shift-changes', 'nurse-workstation', 'operation', '交班与文书',
    'NURSE_SHIFT_CHANGE', 70
  UNION ALL SELECT 'nurse-workstation', 'cost-entry', '费用录入',
    '/nurse/cost-entry', 'nurse-workstation', 'tickets', '交班与文书',
    'NURSE_COST_ENTRY', 80
  UNION ALL SELECT 'nurse-workstation', 'document-printing', '文书打印',
    '/nurse/document-printing', 'nurse-workstation', 'memo', '交班与文书',
    'NURSE_DOCUMENT_PRINT', 90
  UNION ALL SELECT 'nurse-workstation', 'expense-inquiries', '费用查询',
    '/nurse/expense-inquiries', 'nurse-workstation', 'data-analysis', '交班与文书',
    'NURSE_EXPENSE_INQUIRY', 100
  UNION ALL SELECT 'nurse-workstation', 'drug-handover', '药品交接',
    '/nurse/drug-handover', 'nurse-workstation', 'list', '查询与统计',
    'NURSE_DRUG_HANDOVER', 110
  UNION ALL SELECT 'nurse-workstation', 'handover-statistics', '交接统计',
    '/nurse/handover-statistics', 'nurse-workstation', 'operation', '查询与统计',
    'NURSE_HANDOVER_STATISTICS', 120
  UNION ALL SELECT 'nurse-workstation', 'infusion-labels', '输液贴',
    '/nurse/infusion-labels', 'nurse-workstation', 'tickets', '查询与统计',
    'NURSE_INFUSION_LABEL', 130
  UNION ALL SELECT 'nurse-workstation', 'infusion-formulas', '输液配方',
    '/nurse/infusion-formulas', 'nurse-workstation', 'memo', '查询与统计',
    'NURSE_INFUSION_FORMULA', 140
  UNION ALL SELECT 'nurse-workstation', 'inspection-inquiries', '检查查询',
    '/nurse/inspection-inquiries', 'nurse-workstation', 'data-analysis', '查询与统计',
    'NURSE_INSPECTION_INQUIRY', 150
  UNION ALL SELECT 'nurse-workstation', 'long-term-orders', '长期医嘱',
    '/nurse/long-term-orders', 'nurse-workstation', 'list', '查询与统计',
    'NURSE_LONG_TERM_ORDER', 160
  UNION ALL SELECT 'nurse-workstation', 'statistics', '护理统计',
    '/nurse/statistics', 'nurse-workstation', 'operation', '查询与统计',
    'NURSE_STATISTICS', 170
  UNION ALL SELECT 'nurse-workstation', 'consultations', '护理会诊',
    '/nurse/consultations', 'nurse-workstation', 'tickets', '查询与统计',
    'NURSE_CONSULTATION', 180

  UNION ALL SELECT 'document-center', 'document-records', '临床文书',
    '/documents/records', 'document-platform', 'document', '文书中心', 'DOCUMENT_CENTER', 10
  UNION ALL SELECT 'document-center', 'document-templates', '文书模板',
    '/documents/templates', 'document-platform', 'files', '文书中心', 'DOCUMENT_CENTER', 20
  UNION ALL SELECT 'document-center', 'document-print', '打印任务',
    '/documents/print-jobs', 'document-platform', 'monitor', '文书中心', 'DOCUMENT_CENTER', 30

  UNION ALL SELECT 'system-settings', 'settings-applications', '应用配置',
    '/application-center/config', 'application-center-config', 'grid', '应用中心',
    'APPLICATION_CENTER_CONFIG', 10
  UNION ALL SELECT 'system-settings', 'settings-dictionaries', '业务字典',
    '/basic-manage-dictionary', 'basic-dictionary', 'collection', '基础配置',
    'MENU_BASIC_MANAGE', 20
  UNION ALL SELECT 'system-settings', 'settings-devices', '设备维护',
    '/basic-device-manage', 'basic-device', 'setting', '基础配置', 'BASIC_DEVICE', 30
  UNION ALL SELECT 'system-settings', 'settings-personnel', '人员维护',
    '/personnel/basic-information', 'personnel-maintenance', 'user', '组织配置',
    'PERSONNEL_BASIC_INFO', 40
) seed ON seed.application_key=application.application_key
WHERE p.system_id='2001705' AND p.enabled=1
  AND NOT EXISTS (
    SELECT 1 FROM project_business_application_menus existing
    WHERE existing.project_id=p.project_id AND existing.path=seed.path
  );

-- The configuration permission remains in the project's RBAC menu tree. The
-- actual application-center navigation is read from the two tables above.
INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT p.project_id, 0, '应用中心配置', '/application-center/config',
  'application-center-config', 'C', 'APPLICATION_CENTER_CONFIG',
  CONCAT(p.project_id, ':APPLICATION_CENTER_CONFIG:0000'), 'Grid', 990, '0', '0'
FROM projects p
WHERE p.system_id='2001705' AND p.enabled=1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus existing
    WHERE existing.project_id=p.project_id
      AND existing.module_code='APPLICATION_CENTER_CONFIG'
  );

-- 5) 054 评分评估应用种子补种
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

-- 6) 空 permission_module 对齐：优先按同项目 project_menus 的
-- module_code（路径尾段匹配），仍为空则由 menu_key 派生大写下划线码，
-- 保证应用菜单权限模块不为空、授权树可分组。
UPDATE project_business_application_menus menu
JOIN project_menus pm
  ON pm.project_id = menu.project_id
 AND pm.module_code IS NOT NULL AND pm.module_code <> ''
 AND (pm.path = TRIM(LEADING '/' FROM menu.path) OR pm.path = menu.path)
SET menu.permission_module = pm.module_code
WHERE menu.permission_module = '';

UPDATE project_business_application_menus
SET permission_module = UPPER(REPLACE(menu_key, '-', '_'))
WHERE permission_module = '';

-- 7) 049/054 RBAC 行：管理员角色对补种菜单的授权行（mask 127 全位），
-- 与 077 等迁移给 is_admin 角色补授权的口径一致。
INSERT INTO role_menu_permissions(role_id, menu_id, permission_mask)
SELECT role.role_id, menu.menu_id, 127
FROM roles role
JOIN projects project ON project.system_id = '2001705'
JOIN project_menus menu ON menu.project_id = project.project_id
WHERE role.is_admin = 1 AND role.status = '0'
  AND (role.project_id = 0 OR role.project_id = project.project_id)
  AND menu.module_code IN (
    'APPLICATION_CENTER_CONFIG', 'MENU_MANAGE_NURSING',
    'NURSING_SHEET_ASSESSMENT', 'NURSING_CONDITION_RECORD',
    'NURSING_HANDOVER', 'NURSING_EXTERNAL_LINK', 'DOCTOR_ORDER',
    'DOCTOR_ORDER_REVOCATION', 'DOCTOR_FEE_CANCELLATION',
    'NURSE_FEE_CANCELLATION', 'NURSE_ORDER_RECORD',
    'NURSE_ORDER_EXECUTION', 'NURSE_ORDER_SPLIT', 'NURSE_BILLING_CHECK',
    'NURSE_DEPARTMENT_STATISTICS', 'NURSE_SHIFT_CHANGE',
    'NURSE_COST_ENTRY', 'NURSE_DOCUMENT_PRINT', 'NURSE_EXPENSE_INQUIRY',
    'NURSE_DRUG_HANDOVER', 'NURSE_HANDOVER_STATISTICS',
    'NURSE_INFUSION_LABEL', 'NURSE_INFUSION_FORMULA',
    'NURSE_INSPECTION_INQUIRY', 'NURSE_LONG_TERM_ORDER',
    'NURSE_STATISTICS', 'NURSE_CONSULTATION', 'DOCUMENT_CENTER',
    'MENU_BASIC_MANAGE', 'BASIC_DEVICE', 'PERSONNEL_BASIC_INFO',
    'GRADEFORMS'
  )
ON DUPLICATE KEY UPDATE permission_mask = 127;

-- 8) layout 自愈（与 101 同口径，防补种菜单落回 standard）
UPDATE project_menus SET layout = 'bigscreen' WHERE path = 'home/dashboard';
UPDATE project_business_application_menus SET layout = 'bigscreen'
WHERE menu_key = 'emergency-homepage-dashboard' OR path = '/home/dashboard';
UPDATE project_menus SET layout = 'fullscreen' WHERE path = 'pre-triage/register';
UPDATE project_business_application_menus SET layout = 'fullscreen'
WHERE menu_key = 'pre-triage-registration' OR path = '/triage/pre-registration';

-- +goose Down
-- 对账补种不回滚删行（会误删运营数据）；回滚仅为占位。
SELECT 1;
