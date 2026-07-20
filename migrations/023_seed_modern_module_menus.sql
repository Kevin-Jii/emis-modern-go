-- Expose the migrated Vue 3 module entry points in the project navigation.
-- Pages may still show a real unavailable/501 state when their external
-- backend contract is not implemented, and navigation must not hide that state.

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id, 0, item.menu_name, item.path, item.component, item.menu_type,
  item.module_code, CONCAT(p.project_id, ':', item.module_code, ':0000'),
  item.icon, item.order_num, '0', '0'
FROM projects p
JOIN (
  SELECT '急诊首页' AS menu_name, 'home/dashboard' AS path, 'views/emergency-homePage/homePage-index/index.vue' AS component, 'C' AS menu_type, 'emergency_homepage' AS module_code, 'House' AS icon, 5 AS order_num
  UNION ALL SELECT '评分评估', 'gradeforms', 'Layout', 'M', 'gradeforms', 'ListChecks', 30
  UNION ALL SELECT '基础管理', 'basic-manage', 'Layout', 'M', 'menu_basic_manage', 'Settings2', 40
  UNION ALL SELECT '数据列表', 'data/list', 'views/menu-data-list/index.vue', 'C', 'menu_data_list', 'List', 50
  UNION ALL SELECT '抢救与留观', 'grab-patient-list', 'views/menu-grab-observation-room/grab-patient-list/index.vue', 'C', 'menu_grab_observation_room', 'Bed', 60
  UNION ALL SELECT '基础管理', 'basic-management', 'Layout', 'M', 'menu_manage_basic', 'Database', 70
  UNION ALL SELECT '护理管理', 'nursing', 'Layout', 'M', 'menu_manage_nursing', 'HeartPulse', 80
  UNION ALL SELECT '人员维护', 'personnel', 'Layout', 'M', 'menu_personnel_maintain', 'UsersRound', 90
  UNION ALL SELECT '指标质量', 'quality/indicators', 'views/menu-quota-quality/index.vue', 'C', 'menu_quota_quality', 'ChartNoAxesCombined', 100
  UNION ALL SELECT '登记编辑', 'registration-edit/records', 'views/menu-register-edit/index.vue', 'C', 'menu_register_edit', 'FilePenLine', 110
  UNION ALL SELECT '留观病区', 'observation-room', 'Layout', 'M', 'menu_room_observation', 'Hospital', 120
  UNION ALL SELECT '医生工作站', 'doctor', 'Layout', 'M', 'menu_workstation_doctor', 'Stethoscope', 130
) item ON 1 = 1
WHERE p.system_id = '2001705'
  AND p.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus pm
    WHERE pm.project_id = p.project_id
      AND pm.path = item.path
  );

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
  SELECT '分级评估' AS menu_name, 'gradeforms/rating-list' AS path, 'views/gradeForms/rating-list/index.vue' AS component, 'gradeforms' AS module_code, 'ClipboardList' AS icon, 10 AS order_num, 'gradeforms' AS parent_path
  UNION ALL SELECT 'Braden 评分', 'gradeforms/braden-list', 'views/gradeForms/braden-list/index.vue', 'gradeforms', 'ClipboardCheck', 20, 'gradeforms'
  UNION ALL SELECT '系统评估', 'gradeforms/sys-assess', 'views/gradeForms/sysAssess/index.vue', 'gradeforms', 'ClipboardPenLine', 30, 'gradeforms'
  UNION ALL SELECT '数据字典', 'basic/manage/dictionary', 'views/menu-basic-manage/basic-manage-dictionary/index.vue', 'menu_basic_manage', 'BookOpen', 10, 'basic-manage'
  UNION ALL SELECT '设备台账', 'basic-device-manage', 'views/menu-manage-basic/basic-device-manage/index.vue', 'menu_manage_basic', 'HardDrive', 10, 'basic-management'
  UNION ALL SELECT '护理工作台', 'nursingManage', 'views/menu-manage-nursing/index.vue', 'menu_manage_nursing', 'LayoutDashboard', 10, 'nursing'
  UNION ALL SELECT '人员基础信息', 'personnel/basic-information', 'views/menu-personnel-maintain/maintain-basic-info/index.vue', 'menu_personnel_maintain', 'UserRoundCog', 10, 'personnel'
  UNION ALL SELECT '留观患者', 'menu-room-observation/observation-patient-list/index.vue', 'views/menu-room-observation/observation-patient-list/index.vue', 'menu_room_observation', 'BedDouble', 10, 'observation-room'
  UNION ALL SELECT '医嘱管理', 'doctor/orders', 'views/menu-workstation-doctor/doctor-advice-manage/index.vue', 'menu_workstation_doctor', 'ClipboardPlus', 10, 'doctor'
) item ON 1 = 1
JOIN project_menus parent
  ON parent.project_id = p.project_id
 AND parent.menu_type = 'M'
 AND parent.path = item.parent_path
WHERE p.system_id = '2001705'
  AND p.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus pm
    WHERE pm.project_id = p.project_id
      AND pm.path = item.path
  );
