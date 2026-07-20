-- Doctor orders share nurse_workstation_records with nurse execution so both
-- workstations observe one versioned clinical record and one audit trail.

ALTER TABLE nurse_workstation_records
  DROP CHECK chk_nurse_record_state,
  ADD CONSTRAINT chk_nurse_record_state CHECK (record_state IN (
    'ACTIVE', 'PENDING', 'EXECUTED', 'SPLIT', 'STOPPED', 'CHARGED',
    'VERIFIED', 'COMPLETED', 'CANCELLED'
  ));

UPDATE project_menus pm
SET pm.module_code = 'DOCTOR_ORDER',
    pm.permission_code = CONCAT(pm.project_id, ':DOCTOR_ORDER:0000'),
    pm.menu_name = '医嘱管理',
    pm.component = 'views/menu-workstation-doctor/doctor-advice-manage/index.vue',
    pm.icon = 'ClipboardPlus',
    pm.visible = '0',
    pm.status = '0'
WHERE pm.path = 'doctor/orders';

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id, parent.menu_id, item.menu_name, item.path, item.component, 'C',
  item.module_code, CONCAT(p.project_id, ':', item.module_code, ':0000'),
  item.icon, item.order_num, '0', '0'
FROM projects p
JOIN (
  SELECT '医嘱撤销' AS menu_name, 'doctor/order-revocations' AS path,
    'views/menu-workstation-doctor/doctor-advice-revoke/index.vue' AS component,
    'DOCTOR_ORDER_REVOCATION' AS module_code, 'ClipboardX' AS icon, 20 AS order_num
  UNION ALL
  SELECT '费用撤销', 'doctor/fee-cancellations',
    'views/menu-workstation-doctor/doctor-fee-cancellation/index.vue',
    'DOCTOR_FEE_CANCELLATION', 'ReceiptText', 30
) item ON 1 = 1
JOIN project_menus parent
  ON parent.project_id = p.project_id
 AND parent.menu_type = 'M'
 AND parent.path = 'doctor'
WHERE p.system_id = '2001705'
  AND p.enabled = 1
  AND NOT EXISTS (
    SELECT 1 FROM project_menus pm
    WHERE pm.project_id = p.project_id AND pm.path = item.path
  );

UPDATE project_menus pm
SET pm.module_code = CASE pm.path
      WHEN 'doctor/order-revocations' THEN 'DOCTOR_ORDER_REVOCATION'
      WHEN 'doctor/fee-cancellations' THEN 'DOCTOR_FEE_CANCELLATION'
    END,
    pm.permission_code = CONCAT(
      pm.project_id, ':',
      CASE pm.path
        WHEN 'doctor/order-revocations' THEN 'DOCTOR_ORDER_REVOCATION'
        WHEN 'doctor/fee-cancellations' THEN 'DOCTOR_FEE_CANCELLATION'
      END,
      ':0000'
    ),
    pm.visible = '0',
    pm.status = '0'
WHERE pm.path IN ('doctor/order-revocations', 'doctor/fee-cancellations');
