-- +goose Up
-- Reconcile the canonical template-designer route after accepting the known
-- pre-commit checksum of migration 076. This statement is intentionally
-- idempotent because the legacy migration already created this menu in some
-- databases.

INSERT INTO project_business_application_menus(
  project_id, application_id, parent_menu_id, node_type, menu_key, title,
  path, component_key, icon_key, group_name, permission_module,
  permission_mask, order_num, enabled, navigation_visible,
  patient_context_required
)
SELECT
  application.project_id,
  application.application_id,
  template_page.parent_menu_id,
  'PAGE',
  'document-template-designer',
  '模板设计器',
  '/documents/templates/designer',
  'document-template-designer',
  'edit',
  '文书中心',
  'DOCUMENT_CENTER',
  0,
  40,
  1,
  0,
  0
FROM project_business_applications application
JOIN project_business_application_menus template_page
  ON template_page.project_id=application.project_id
 AND template_page.application_id=application.application_id
 AND template_page.node_type='PAGE'
 AND template_page.menu_key='document-templates'
WHERE application.application_key='document-center'
ON DUPLICATE KEY UPDATE
  parent_menu_id=VALUES(parent_menu_id),
  node_type=VALUES(node_type),
  menu_key=VALUES(menu_key),
  title=VALUES(title),
  path=VALUES(path),
  component_key=VALUES(component_key),
  icon_key=VALUES(icon_key),
  group_name=VALUES(group_name),
  permission_module=VALUES(permission_module),
  permission_mask=VALUES(permission_mask),
  order_num=VALUES(order_num),
  enabled=VALUES(enabled),
  navigation_visible=VALUES(navigation_visible),
  patient_context_required=VALUES(patient_context_required),
  version=project_business_application_menus.version+1;
