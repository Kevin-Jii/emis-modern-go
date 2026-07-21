-- Route the infusion-label menu to its dedicated Vue component. The existing
-- 049 migration is immutable and this follow-up updates only the known menu key.
UPDATE project_business_application_menus menu
JOIN project_business_applications application
  ON application.application_id=menu.application_id
  AND application.project_id=menu.project_id
SET menu.component_key='nurse-infusion-labels',
    menu.version=menu.version+1
WHERE application.application_key='nurse-workstation'
  AND menu.menu_key='infusion-labels'
  AND menu.path='/nurse/infusion-labels'
  AND menu.component_key<>'nurse-infusion-labels';

-- Manual verification: every project should expose the dedicated allowlisted key.
SELECT menu.project_id, menu.menu_id, menu.menu_key, menu.path, menu.component_key, menu.version
FROM project_business_application_menus menu
JOIN project_business_applications application
  ON application.application_id=menu.application_id
  AND application.project_id=menu.project_id
WHERE application.application_key='nurse-workstation'
  AND menu.menu_key='infusion-labels';
