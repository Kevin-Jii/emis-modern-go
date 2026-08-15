-- +goose Up

-- Migration 084 registered the aesthetic workspace, permissions and role
-- templates in every enabled project. Bind the workspace to the actual
-- aesthetic frontend project and remove the cross-project seed records.

CREATE TEMPORARY TABLE aesthetic_project_target (
  project_id BIGINT PRIMARY KEY
);

INSERT INTO aesthetic_project_target(project_id)
SELECT project.project_id
FROM projects AS project
WHERE project.system_id = 'aesthetic-web'
   OR TRIM(TRAILING '/' FROM project.base_url) IN (
     'http://127.0.0.1:8713',
     'http://localhost:8713'
   )
   OR (
     project.name = '医美管理中心'
     AND project.base_url LIKE '%:8713%'
   )
ORDER BY
  (project.system_id = 'aesthetic-web') DESC,
  project.project_id DESC
LIMIT 1;

UPDATE projects AS project
JOIN aesthetic_project_target AS target
  ON target.project_id = project.project_id
LEFT JOIN projects AS canonical
  ON canonical.system_id = 'aesthetic-web'
SET project.system_id = 'aesthetic-web'
WHERE canonical.project_id IS NULL;

INSERT IGNORE INTO campus_projects(campus_id, project_id)
SELECT campus.campus_id, project.project_id
FROM campuses AS campus
JOIN projects AS project
  ON project.system_id = 'aesthetic-web'
WHERE campus.code = '00000001'
  AND campus.enabled = 1;

DELETE button
FROM project_business_application_menu_buttons AS button
JOIN project_business_application_menus AS menu
  ON menu.menu_id = button.menu_id
 AND menu.project_id = button.project_id
JOIN project_business_applications AS application
  ON application.application_id = menu.application_id
 AND application.project_id = menu.project_id
JOIN projects AS project
  ON project.project_id = application.project_id
WHERE application.application_key = 'aesthetic'
  AND project.system_id <> 'aesthetic-web';

DELETE menu
FROM project_business_application_menus AS menu
JOIN project_business_applications AS application
  ON application.application_id = menu.application_id
 AND application.project_id = menu.project_id
JOIN projects AS project
  ON project.project_id = application.project_id
WHERE application.application_key = 'aesthetic'
  AND project.system_id <> 'aesthetic-web';

DELETE application
FROM project_business_applications AS application
JOIN projects AS project
  ON project.project_id = application.project_id
WHERE application.application_key = 'aesthetic'
  AND project.system_id <> 'aesthetic-web';

DELETE permission
FROM role_menu_permissions AS permission
JOIN project_menus AS menu
  ON menu.menu_id = permission.menu_id
JOIN projects AS project
  ON project.project_id = menu.project_id
WHERE project.system_id <> 'aesthetic-web'
  AND menu.module_code IN (
    'AESTHETIC_CUSTOMER', 'AESTHETIC_CATALOG', 'AESTHETIC_APPOINTMENT',
    'AESTHETIC_CONSULTATION', 'AESTHETIC_TREATMENT', 'AESTHETIC_ORDER',
    'AESTHETIC_CASHIER', 'AESTHETIC_FOLLOWUP', 'AESTHETIC_REPORT',
    'AESTHETIC_IMPORT'
  );

DELETE menu
FROM project_menus AS menu
JOIN projects AS project
  ON project.project_id = menu.project_id
WHERE project.system_id <> 'aesthetic-web'
  AND menu.module_code IN (
    'AESTHETIC_CUSTOMER', 'AESTHETIC_CATALOG', 'AESTHETIC_APPOINTMENT',
    'AESTHETIC_CONSULTATION', 'AESTHETIC_TREATMENT', 'AESTHETIC_ORDER',
    'AESTHETIC_CASHIER', 'AESTHETIC_FOLLOWUP', 'AESTHETIC_REPORT',
    'AESTHETIC_IMPORT'
  );

CREATE TEMPORARY TABLE erroneous_aesthetic_roles (
  role_id BIGINT PRIMARY KEY
);

INSERT INTO erroneous_aesthetic_roles(role_id)
SELECT role.role_id
FROM roles AS role
JOIN projects AS project
  ON project.project_id = role.project_id
WHERE project.system_id <> 'aesthetic-web'
  AND role.role_key IN (
    'aesthetic_clinic_manager', 'aesthetic_consultant', 'aesthetic_cashier',
    'aesthetic_practitioner', 'aesthetic_followup_specialist'
  )
  AND role.remark = '医美门诊标准角色模板；上线前按项目复核并分配人员';

DELETE delegation
FROM role_delegations AS delegation
JOIN erroneous_aesthetic_roles AS role
  ON role.role_id = delegation.grantor_role_id;

DELETE delegation
FROM role_delegations AS delegation
JOIN erroneous_aesthetic_roles AS role
  ON role.role_id = delegation.grantee_role_id;

DELETE permission
FROM document_template_permissions AS permission
JOIN erroneous_aesthetic_roles AS role
  ON role.role_id = permission.role_id;

DELETE permission
FROM role_menu_permissions AS permission
JOIN erroneous_aesthetic_roles AS role
  ON role.role_id = permission.role_id;

DELETE permission
FROM role_permissions AS permission
JOIN erroneous_aesthetic_roles AS role
  ON role.role_id = permission.role_id;

DELETE department
FROM role_departments AS department
JOIN erroneous_aesthetic_roles AS role
  ON role.role_id = department.role_id;

DELETE user_role
FROM user_roles AS user_role
JOIN erroneous_aesthetic_roles AS role
  ON role.role_id = user_role.role_id;

DELETE role
FROM roles AS role
JOIN erroneous_aesthetic_roles AS erroneous
  ON erroneous.role_id = role.role_id;

DROP TEMPORARY TABLE erroneous_aesthetic_roles;
DROP TEMPORARY TABLE aesthetic_project_target;
