-- Seed the project-scoped nurse workstation menu boundary.
-- The REST boundary is intentionally unavailable until clinical contracts are verified.

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT p.project_id, 0, '护士工作站', 'nurse', 'Layout', 'M',
  'menu_workstation_nurse', CONCAT(p.project_id, ':menu_workstation_nurse:0000'),
  'HeartPulse', 32, '0', '0'
FROM projects p
WHERE p.system_id = '2001705' AND p.enabled = 1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus pm
    WHERE pm.project_id = p.project_id AND pm.menu_type = 'M' AND pm.path = 'nurse'
  );

UPDATE project_menus pm
JOIN projects p ON p.project_id = pm.project_id AND p.system_id = '2001705'
SET pm.module_code = 'menu_workstation_nurse',
    pm.permission_code = CONCAT(pm.project_id, ':menu_workstation_nurse:0000'),
    pm.component = 'Layout'
WHERE pm.menu_type = 'M' AND pm.path = 'nurse';

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT p.project_id, parent.menu_id, route.menu_name, route.path, route.component, 'C',
  route.module_code, CONCAT(p.project_id, ':', route.module_code, ':0000'),
  'BadgePlus', route.order_num, '0', '0'
FROM projects p
JOIN project_menus parent ON parent.project_id = p.project_id
  AND parent.menu_type = 'M' AND parent.path = 'nurse'
JOIN (
  SELECT '费用撤销' AS menu_name, 'nurse/fee-cancellations' AS path, 'menu-workstation-nurse/doctor-fee-cancellation/index.vue' AS component, 'NURSE_FEE_CANCELLATION' AS module_code, 10 AS order_num
  UNION ALL SELECT '医嘱执行记录', 'nurse/order-records', 'menu-workstation-nurse/nurse-advice-implement-records/index.vue', 'NURSE_ORDER_RECORD', 20
  UNION ALL SELECT '医嘱执行', 'nurse/order-execution', 'menu-workstation-nurse/nurse-advice-implement/index.vue', 'NURSE_ORDER_EXECUTION', 30
  UNION ALL SELECT '医嘱拆分', 'nurse/order-splitting', 'menu-workstation-nurse/nurse-advice-split/index.vue', 'NURSE_ORDER_SPLIT', 40
  UNION ALL SELECT '计费核对', 'nurse/billing-checks', 'menu-workstation-nurse/nurse-billing-check/index.vue', 'NURSE_BILLING_CHECK', 50
  UNION ALL SELECT '科室统计', 'nurse/department-statistics', 'menu-workstation-nurse/nurse-branch-ststistics/index.vue', 'NURSE_DEPARTMENT_STATISTICS', 60
  UNION ALL SELECT '护士交班', 'nurse/shift-changes', 'menu-workstation-nurse/nurse-change-shifts/index.vue', 'NURSE_SHIFT_CHANGE', 70
  UNION ALL SELECT '费用录入', 'nurse/cost-entry', 'menu-workstation-nurse/nurse-cost-input/index.vue', 'NURSE_COST_ENTRY', 80
  UNION ALL SELECT '文书打印', 'nurse/document-printing', 'menu-workstation-nurse/nurse-document-printing/index.vue', 'NURSE_DOCUMENT_PRINT', 90
  UNION ALL SELECT '费用查询', 'nurse/expense-inquiries', 'menu-workstation-nurse/nurse-expense-inquiry/index.vue', 'NURSE_EXPENSE_INQUIRY', 100
  UNION ALL SELECT '药品交接', 'nurse/drug-handover', 'menu-workstation-nurse/nurse-handover-drugs/index.vue', 'NURSE_DRUG_HANDOVER', 110
  UNION ALL SELECT '交接统计', 'nurse/handover-statistics', 'menu-workstation-nurse/nurse-handover-statistics/index.vue', 'NURSE_HANDOVER_STATISTICS', 120
  UNION ALL SELECT '输液贴', 'nurse/infusion-labels', 'menu-workstation-nurse/nurse-infusion-paste/index.vue', 'NURSE_INFUSION_LABEL', 130
  UNION ALL SELECT '输液配方', 'nurse/infusion-formulas', 'menu-workstation-nurse/nurse-innfusion-formula/index.vue', 'NURSE_INFUSION_FORMULA', 140
  UNION ALL SELECT '检查查询', 'nurse/inspection-inquiries', 'menu-workstation-nurse/nurse-inspection-query/index.vue', 'NURSE_INSPECTION_INQUIRY', 150
  UNION ALL SELECT '长期医嘱', 'nurse/long-term-orders', 'menu-workstation-nurse/nurse-medical-long/index.vue', 'NURSE_LONG_TERM_ORDER', 160
  UNION ALL SELECT '护理统计', 'nurse/statistics', 'menu-workstation-nurse/nurse-tatistics-group/index.vue', 'NURSE_STATISTICS', 170
  UNION ALL SELECT '护理会诊', 'nurse/consultations', 'menu-workstation-nurse/nursing-consultation-records/index.vue', 'NURSE_CONSULTATION', 180
) route ON 1 = 1
WHERE p.system_id = '2001705' AND p.enabled = 1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus pm
    WHERE pm.project_id = p.project_id AND pm.path = route.path
  );
