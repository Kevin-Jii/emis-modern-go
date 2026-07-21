-- Project-owned application-center metadata. Component keys are symbolic and
-- are resolved through the deployed frontend allowlist and no import path is stored.

CREATE TABLE IF NOT EXISTS project_business_applications (
  application_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  application_key VARCHAR(64) NOT NULL,
  name VARCHAR(80) NOT NULL,
  short_name VARCHAR(30) NOT NULL DEFAULT '',
  description VARCHAR(300) NOT NULL DEFAULT '',
  icon_key VARCHAR(64) NOT NULL,
  color CHAR(7) NOT NULL,
  soft_color CHAR(7) NOT NULL,
  order_num INT NOT NULL DEFAULT 0,
  enabled TINYINT(1) NOT NULL DEFAULT 1,
  default_path VARCHAR(180) NOT NULL DEFAULT '',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_project_business_app_key (project_id, application_key),
  KEY idx_project_business_app_order (project_id, enabled, order_num, application_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS project_business_application_menus (
  menu_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  application_id BIGINT NOT NULL,
  menu_key VARCHAR(64) NOT NULL,
  title VARCHAR(80) NOT NULL,
  path VARCHAR(180) NOT NULL,
  component_key VARCHAR(64) NOT NULL,
  icon_key VARCHAR(64) NOT NULL,
  group_name VARCHAR(60) NOT NULL DEFAULT '',
  permission_module VARCHAR(64) NOT NULL DEFAULT '',
  order_num INT NOT NULL DEFAULT 0,
  enabled TINYINT(1) NOT NULL DEFAULT 1,
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_project_business_menu_key (application_id, menu_key),
  UNIQUE KEY uk_project_business_menu_path (project_id, path),
  KEY idx_project_business_menu_order (project_id, application_id, enabled, order_num, menu_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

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
