-- Nursing management shares the verified nurse workstation record store but
-- uses dedicated record types and permission modules. No clinical seed rows
-- are created by this migration.

ALTER TABLE nurse_workstation_records
  DROP CHECK chk_nurse_record_resource,
  ADD CONSTRAINT chk_nurse_record_resource CHECK (record_type IN (
    'orders', 'executions', 'charges', 'shifts', 'shift-templates',
    'inspections', 'consultations', 'handovers', 'documents', 'advice-groups',
    'nursing-condition', 'nursing-handover', 'nursing-drug',
    'nursing-admission-assessment', 'nursing-system-assessment'
  ));

UPDATE project_menus pm
JOIN projects p ON p.project_id = pm.project_id AND p.system_id = '2001705'
SET pm.module_code = 'NURSING_MANAGEMENT',
    pm.permission_code = CONCAT(pm.project_id, ':NURSING_MANAGEMENT:0000')
WHERE pm.menu_type = 'M'
  AND pm.path = 'nursing';

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id, parent.menu_id, item.menu_name, item.path, item.component, 'C',
  item.module_code, CONCAT(p.project_id, ':', item.module_code, ':0000'),
  item.icon, item.order_num, '0', '0'
FROM projects p
JOIN project_menus parent
  ON parent.project_id = p.project_id
 AND parent.menu_type = 'M'
 AND parent.path = 'nursing'
JOIN (
  SELECT '病情护理记录' AS menu_name,
    'nursing-management/condition-records' AS path,
    'views/menu-manage-nursing/nursing-sheet-condition/condition-record-sheet/index-Basic.vue' AS component,
    'NURSING_CONDITION_RECORD' AS module_code,
    'ClipboardPlus' AS icon, 10 AS order_num
  UNION ALL
  SELECT '交接单与告知书',
    'nursing-management/handover-records',
    'views/menu-manage-nursing/nursing-sheet-handover/handover-hospital-patients/index.vue',
    'NURSING_HANDOVER', 'ArrowLeftRight', 20
  UNION ALL
  SELECT '毒麻药品登记',
    'nursing-management/drug-registration',
    'views/menu-manage-nursing/nursing-drug-registration/index.vue',
    'NURSING_DRUG_REGISTRATION', 'Pill', 30
  UNION ALL
  SELECT '入院护理评估',
    'nursing-management/sheet-assessment',
    'views/menu-manage-nursing/nursing-sheet-assessment/index-In.vue',
    'NURSING_SHEET_ASSESSMENT', 'ClipboardCheck', 40
  UNION ALL
  SELECT '护理系统评估',
    'nursing-management/system-assessment',
    'views/menu-manage-nursing/nursing-sys-assessment/index.vue',
    'NURSING_SYSTEM_ASSESSMENT', 'ListChecks', 50
  UNION ALL
  SELECT '第三方护理单',
    'nursing-management/external-forms',
    'views/menu-manage-nursing/nursing-third-link/index.vue',
    'NURSING_EXTERNAL_LINK', 'ExternalLink', 60
) item ON 1 = 1
WHERE p.system_id = '2001705'
  AND p.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus existing
    WHERE existing.project_id = p.project_id
      AND existing.path = item.path
  );

UPDATE project_menus pm
SET pm.module_code = CASE pm.path
      WHEN 'nursing-management/condition-records' THEN 'NURSING_CONDITION_RECORD'
      WHEN 'nursing-management/handover-records' THEN 'NURSING_HANDOVER'
      WHEN 'nursing-management/drug-registration' THEN 'NURSING_DRUG_REGISTRATION'
      WHEN 'nursing-management/sheet-assessment' THEN 'NURSING_SHEET_ASSESSMENT'
      WHEN 'nursing-management/system-assessment' THEN 'NURSING_SYSTEM_ASSESSMENT'
      WHEN 'nursing-management/external-forms' THEN 'NURSING_EXTERNAL_LINK'
    END,
    pm.permission_code = CONCAT(
      pm.project_id, ':',
      CASE pm.path
        WHEN 'nursing-management/condition-records' THEN 'NURSING_CONDITION_RECORD'
        WHEN 'nursing-management/handover-records' THEN 'NURSING_HANDOVER'
        WHEN 'nursing-management/drug-registration' THEN 'NURSING_DRUG_REGISTRATION'
        WHEN 'nursing-management/sheet-assessment' THEN 'NURSING_SHEET_ASSESSMENT'
        WHEN 'nursing-management/system-assessment' THEN 'NURSING_SYSTEM_ASSESSMENT'
        WHEN 'nursing-management/external-forms' THEN 'NURSING_EXTERNAL_LINK'
      END,
      ':0000'
    ),
    pm.visible = '0',
    pm.status = '0'
WHERE pm.path IN (
  'nursing-management/condition-records',
  'nursing-management/handover-records',
  'nursing-management/drug-registration',
  'nursing-management/sheet-assessment',
  'nursing-management/system-assessment',
  'nursing-management/external-forms'
);
