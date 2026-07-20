-- Align the existing equipment inventory menu with the REST permission module.
-- The 023 seed used the parent navigation module, which made the menu visible
-- while BASIC_DEVICE API requests were denied for non-admin project roles.

UPDATE project_menus pm
JOIN projects p ON p.project_id = pm.project_id
SET pm.module_code = 'BASIC_DEVICE',
    pm.custom_action = NULL,
    pm.permission_code = CONCAT(pm.project_id, ':BASIC_DEVICE:0000')
WHERE p.system_id = '2001705'
  AND pm.menu_type = 'C'
  AND pm.path = 'basic-device-manage'
  AND pm.component = 'views/menu-manage-basic/basic-device-manage/index.vue';
