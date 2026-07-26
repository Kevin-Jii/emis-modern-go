-- Complete the doctor order-entry resource without reintroducing legacy JSON
-- endpoints. Medication and service catalogs stay project-scoped.

ALTER TABLE medications
  ADD COLUMN system_code VARCHAR(100) NOT NULL DEFAULT '' AFTER category,
  ADD COLUMN system_name VARCHAR(150) NOT NULL DEFAULT '' AFTER system_code,
  ADD COLUMN dose_unit VARCHAR(50) NOT NULL DEFAULT '' AFTER system_name,
  ADD COLUMN package_unit VARCHAR(50) NOT NULL DEFAULT '' AFTER dose_unit,
  ADD COLUMN conversion_ratio DECIMAL(14,4) NOT NULL DEFAULT 1 AFTER package_unit,
  ADD COLUMN default_dosage DECIMAL(14,4) NOT NULL DEFAULT 0 AFTER conversion_ratio,
  ADD COLUMN default_route_code VARCHAR(100) NOT NULL DEFAULT '' AFTER default_dosage,
  ADD COLUMN default_route_name VARCHAR(150) NOT NULL DEFAULT '' AFTER default_route_code,
  ADD COLUMN default_frequency_code VARCHAR(100) NOT NULL DEFAULT '' AFTER default_route_name,
  ADD COLUMN default_frequency_name VARCHAR(150) NOT NULL DEFAULT '' AFTER default_frequency_code,
  ADD COLUMN price DECIMAL(14,4) NOT NULL DEFAULT 0 AFTER default_frequency_name,
  ADD COLUMN inventory_quantity DECIMAL(14,4) NOT NULL DEFAULT 0 AFTER price,
  ADD COLUMN skin_test_required TINYINT(1) NOT NULL DEFAULT 0 AFTER inventory_quantity,
  ADD COLUMN warning_flag INT NOT NULL DEFAULT 0 AFTER skin_test_required,
  ADD KEY idx_medications_order_entry (project_id, status, system_code, drug_name);

CREATE TABLE IF NOT EXISTS doctor_order_catalog_items (
  catalog_item_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  item_kind VARCHAR(16) NOT NULL,
  item_code VARCHAR(100) NOT NULL,
  item_name VARCHAR(200) NOT NULL,
  pinyin_code VARCHAR(100) NOT NULL DEFAULT '',
  system_code VARCHAR(100) NOT NULL DEFAULT '',
  system_name VARCHAR(150) NOT NULL DEFAULT '',
  specification VARCHAR(150) NOT NULL DEFAULT '',
  dosage_form VARCHAR(100) NOT NULL DEFAULT '',
  dosage_unit VARCHAR(50) NOT NULL DEFAULT '',
  quantity_unit VARCHAR(50) NOT NULL DEFAULT '',
  conversion_ratio DECIMAL(14,4) NOT NULL DEFAULT 1,
  default_dosage DECIMAL(14,4) NOT NULL DEFAULT 0,
  default_route_code VARCHAR(100) NOT NULL DEFAULT '',
  default_route_name VARCHAR(150) NOT NULL DEFAULT '',
  default_frequency_code VARCHAR(100) NOT NULL DEFAULT '',
  default_frequency_name VARCHAR(150) NOT NULL DEFAULT '',
  price DECIMAL(14,4) NOT NULL DEFAULT 0,
  skin_test_required TINYINT(1) NOT NULL DEFAULT 0,
  warning_flag INT NOT NULL DEFAULT 0,
  status CHAR(1) NOT NULL DEFAULT '0',
  remark VARCHAR(500) NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_doctor_order_catalog_code (project_id, item_kind, item_code),
  KEY idx_doctor_order_catalog_search (project_id, item_kind, status, system_code, item_name),
  CONSTRAINT chk_doctor_order_catalog_kind CHECK (item_kind IN ('SERVICE', 'TEXT')),
  CONSTRAINT chk_doctor_order_catalog_status CHECK (status IN ('0', '1'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO dict_types(dict_name, dict_type, status, remark)
SELECT seed.dict_name, seed.dict_type, '0', '医生医嘱开设标准选项'
FROM (
  SELECT '医嘱剂量单位' AS dict_name, 'JLDW' AS dict_type
  UNION ALL SELECT '医嘱给药方式', 'YIZHU_GYFS'
  UNION ALL SELECT '医嘱执行频次', 'YIZHU_PL'
  UNION ALL SELECT '医嘱领药频次', 'YIZHU_LYPC'
  UNION ALL SELECT '医生嘱托', 'YIZHU_YSZT_COD'
  UNION ALL SELECT '药房系统', 'YFXTXH'
) seed
WHERE NOT EXISTS (SELECT 1 FROM dict_types current WHERE current.dict_type=seed.dict_type);

INSERT INTO dict_data(dict_sort, dict_label, dict_value, dict_type, status, remark)
SELECT seed.sort_num, seed.label, seed.value_code, seed.type_code, '0', '医生医嘱开设标准选项'
FROM (
  SELECT 10 AS sort_num, '毫克' AS label, 'mg' AS value_code, 'JLDW' AS type_code
  UNION ALL SELECT 20, '克', 'g', 'JLDW'
  UNION ALL SELECT 30, '微克', 'ug', 'JLDW'
  UNION ALL SELECT 40, '毫升', 'mL', 'JLDW'
  UNION ALL SELECT 50, '升', 'L', 'JLDW'
  UNION ALL SELECT 60, '片', '片', 'JLDW'
  UNION ALL SELECT 70, '粒', '粒', 'JLDW'
  UNION ALL SELECT 80, '袋', '袋', 'JLDW'
  UNION ALL SELECT 90, '支', '支', 'JLDW'
  UNION ALL SELECT 100, '瓶', '瓶', 'JLDW'
  UNION ALL SELECT 10, '口服', 'PO', 'YIZHU_GYFS'
  UNION ALL SELECT 20, '静脉注射', 'IV', 'YIZHU_GYFS'
  UNION ALL SELECT 30, '静脉滴注', 'IVGTT', 'YIZHU_GYFS'
  UNION ALL SELECT 40, '肌内注射', 'IM', 'YIZHU_GYFS'
  UNION ALL SELECT 50, '皮下注射', 'SC', 'YIZHU_GYFS'
  UNION ALL SELECT 60, '外用', 'TOPICAL', 'YIZHU_GYFS'
  UNION ALL SELECT 70, '雾化吸入', 'NEB', 'YIZHU_GYFS'
  UNION ALL SELECT 10, '立即', 'ONCE', 'YIZHU_PL'
  UNION ALL SELECT 20, '每日一次', 'QD', 'YIZHU_PL'
  UNION ALL SELECT 30, '每日两次', 'BID', 'YIZHU_PL'
  UNION ALL SELECT 40, '每日三次', 'TID', 'YIZHU_PL'
  UNION ALL SELECT 50, '每日四次', 'QID', 'YIZHU_PL'
  UNION ALL SELECT 60, '每4小时', 'Q4H', 'YIZHU_PL'
  UNION ALL SELECT 70, '每6小时', 'Q6H', 'YIZHU_PL'
  UNION ALL SELECT 80, '每8小时', 'Q8H', 'YIZHU_PL'
  UNION ALL SELECT 90, '必要时', 'PRN', 'YIZHU_PL'
  UNION ALL SELECT 10, '单次领取', 'ST', 'YIZHU_LYPC'
  UNION ALL SELECT 20, '每日一次', 'QD', 'YIZHU_LYPC'
  UNION ALL SELECT 30, '每日两次', 'BID', 'YIZHU_LYPC'
  UNION ALL SELECT 40, '每日三次', 'TID', 'YIZHU_LYPC'
) seed
WHERE NOT EXISTS (
  SELECT 1 FROM dict_data current
  WHERE current.dict_type=seed.type_code AND current.dict_value=seed.value_code
);

INSERT INTO project_business_application_menus(
  project_id, application_id, parent_menu_id, node_type, menu_key, title,
  path, component_key, icon_key, group_name, permission_module,
  permission_mask, order_num, enabled, navigation_visible,
  patient_context_required
)
SELECT project.project_id, application.application_id, directory.menu_id, 'PAGE',
  'doctor-order-entry', '开设医嘱', '/doctor/order-entry', 'doctor-order-entry',
  'clipboard-plus', '诊疗工作台', 'DOCTOR_ORDER', 0, 15, 1, 0, 1
FROM projects project
JOIN project_business_applications application
  ON application.project_id=project.project_id
 AND application.application_key='doctor-workstation'
LEFT JOIN project_business_application_menus directory
  ON directory.project_id=project.project_id
 AND directory.application_id=application.application_id
 AND directory.node_type='DIRECTORY'
 AND directory.title='诊疗工作台'
WHERE project.system_id='2001705' AND project.enabled=1
  AND NOT EXISTS (
    SELECT 1 FROM project_business_application_menus current
    WHERE current.project_id=project.project_id
      AND (current.path='/doctor/order-entry' OR (
        current.application_id=application.application_id
        AND current.menu_key='doctor-order-entry'
      ))
  );

UPDATE project_business_application_menus menu
JOIN project_business_applications application
  ON application.application_id=menu.application_id
 AND application.project_id=menu.project_id
LEFT JOIN project_business_application_menus directory
  ON directory.project_id=menu.project_id
 AND directory.application_id=menu.application_id
 AND directory.node_type='DIRECTORY'
 AND directory.title='诊疗工作台'
SET menu.parent_menu_id=directory.menu_id,
  menu.node_type='PAGE',
  menu.title='开设医嘱',
  menu.path='/doctor/order-entry',
  menu.component_key='doctor-order-entry',
  menu.icon_key='clipboard-plus',
  menu.group_name='诊疗工作台',
  menu.permission_module='DOCTOR_ORDER',
  menu.enabled=1,
  menu.navigation_visible=0,
  menu.patient_context_required=1
WHERE application.application_key='doctor-workstation'
  AND (menu.menu_key='doctor-order-entry' OR menu.path='/doctor/order-entry');
