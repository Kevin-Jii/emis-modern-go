-- Seed the logical registration module into the EMIS business project.
-- The three infectious-registration variants are collapsed into one logical
-- menu entry. Each page has an independent business module code so its CRUD
-- mask can be delegated without granting the other registration forms.

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id,
  0,
  '挂号表单',
  'registration',
  'Layout',
  'M',
  'FORM_REGISTRATION',
  CONCAT(p.project_id, ':FORM_REGISTRATION:0000'),
  'ClipboardPenLine',
  10,
  '0',
  '0'
FROM projects p
WHERE p.system_id = '2001705'
  AND p.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus pm
    WHERE pm.project_id = p.project_id
      AND pm.menu_type = 'M'
      AND pm.path = 'registration'
  );

UPDATE project_menus pm
JOIN projects p ON p.project_id=pm.project_id AND p.system_id='2001705'
SET
  pm.module_code='FORM_REGISTRATION',
  pm.permission_code=CONCAT(pm.project_id, ':FORM_REGISTRATION:0000')
WHERE pm.menu_type='M'
  AND pm.path='registration';

INSERT INTO project_menus(
  project_id, parent_id, menu_name, path, component, menu_type,
  module_code, permission_code, icon, order_num, visible, status
)
SELECT
  p.project_id,
  parent.menu_id,
  item.menu_name,
  item.path,
  item.component,
  'C',
  item.module_code,
  CONCAT(p.project_id, ':', item.module_code, ':0000'),
  item.icon,
  item.order_num,
  '0',
  '0'
FROM projects p
JOIN (
  SELECT project_id, MIN(menu_id) AS menu_id
  FROM project_menus
  WHERE menu_type = 'M'
    AND module_code = 'FORM_REGISTRATION'
    AND path = 'registration'
  GROUP BY project_id
) parent ON parent.project_id = p.project_id
JOIN (
  SELECT '犬伤注射登记' AS menu_name, 'registration/dog-injection' AS path, 'menu-form-registration/registration-dog-injection/index.vue' AS component, 'DOG_VACCINATION' AS module_code, 'Syringe' AS icon, 10 AS order_num
  UNION ALL
  SELECT '犬伤门诊登记', 'registration/dog-outpatient', 'menu-form-registration/registration-dog-outpatient/index.vue', 'DOG_INJURY', 'Stethoscope', 20
  UNION ALL
  SELECT '普通患者登记', 'registration/general-patients', 'menu-form-registration/registration-general-patients/index.vue', 'GENERAL_REGISTRATION', 'UserRound', 30
  UNION ALL
  SELECT '发热患者登记', 'registration/triage-fever', 'menu-form-registration/registration-triage-fever/index.vue', 'FEVER_REGISTRATION', 'Thermometer', 40
  UNION ALL
  SELECT '传染病登记', 'registration/triage-infectious', 'menu-form-registration/registration-triage-infectious/index-Sympotom.vue', 'INFECTIOUS_REGISTRATION', 'ShieldAlert', 50
) item
WHERE p.system_id = '2001705'
  AND p.enabled = 1
  AND NOT EXISTS (
    SELECT 1
    FROM project_menus pm
    WHERE pm.project_id = p.project_id
      AND pm.menu_type = 'C'
      AND pm.path = item.path
  );

UPDATE project_menus pm
JOIN projects p ON p.project_id=pm.project_id AND p.system_id='2001705'
SET
  pm.module_code=CASE pm.path
    WHEN 'registration/dog-injection' THEN 'DOG_VACCINATION'
    WHEN 'registration/dog-outpatient' THEN 'DOG_INJURY'
    WHEN 'registration/general-patients' THEN 'GENERAL_REGISTRATION'
    WHEN 'registration/triage-fever' THEN 'FEVER_REGISTRATION'
    WHEN 'registration/triage-infectious' THEN 'INFECTIOUS_REGISTRATION'
  END,
  pm.permission_code=CONCAT(
    pm.project_id,
    ':',
    CASE pm.path
      WHEN 'registration/dog-injection' THEN 'DOG_VACCINATION'
      WHEN 'registration/dog-outpatient' THEN 'DOG_INJURY'
      WHEN 'registration/general-patients' THEN 'GENERAL_REGISTRATION'
      WHEN 'registration/triage-fever' THEN 'FEVER_REGISTRATION'
      WHEN 'registration/triage-infectious' THEN 'INFECTIOUS_REGISTRATION'
    END,
    ':0000'
  )
WHERE pm.path IN (
  'registration/dog-injection',
  'registration/dog-outpatient',
  'registration/general-patients',
  'registration/triage-fever',
  'registration/triage-infectious'
);
