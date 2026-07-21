-- Pre-triage end-to-end test patient for the emergency project.
-- This file is intentionally outside migrations so production startup never
-- creates clinical test data. Change @case_no to create another isolated case.

START TRANSACTION;

SET @case_no := 'FLOW-001';
SET @project_id := (
  SELECT project_id
  FROM projects
  WHERE system_id = '2001705' AND enabled = 1
  ORDER BY project_id
  LIMIT 1
);
SET @owner_user_id := (
  SELECT user_id
  FROM users
  WHERE status = '0' AND (employee_no = 'admin' OR user_name = 'admin')
  ORDER BY user_id
  LIMIT 1
);
SET @owner_user_id := COALESCE(
  @owner_user_id,
  (
    SELECT ur.user_id
    FROM user_roles ur
    JOIN roles r ON r.role_id = ur.role_id
    WHERE r.project_id = @project_id AND r.status = '0'
    ORDER BY r.is_admin DESC, ur.user_id
    LIMIT 1
  )
);
SET @department_id := COALESCE(
  (
    SELECT u.dept_id
    FROM users u
    JOIN departments d ON d.dept_id = u.dept_id
    WHERE u.user_id = @owner_user_id
      AND d.project_id = @project_id
      AND d.status = '0'
    LIMIT 1
  ),
  (
    SELECT dept_id
    FROM departments
    WHERE project_id = @project_id AND status = '0'
    ORDER BY order_num, dept_id
    LIMIT 1
  ),
  0
);
SET @owner_name := COALESCE(
  (SELECT real_name FROM users WHERE user_id = @owner_user_id),
  '测试分诊护士'
);
SET @owner_username := COALESCE(
  (SELECT user_name FROM users WHERE user_id = @owner_user_id),
  'test-triage'
);
SET @owner_employee_no := COALESCE(
  (SELECT employee_no FROM users WHERE user_id = @owner_user_id),
  'TEST-NURSE'
);

SET @visit_card := CONCAT('TEST-TRIAGE-', @case_no);
SET @patient_business_id := CONCAT('TEST-PATIENT-', @case_no);
SET @outpatient_no := CONCAT('TEST-MZ-', @case_no);
SET @medical_record_no := CONCAT('TEST-BA-', @case_no);
SET @triage_time := DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s');
SET @existing_patient_id := (
  SELECT patient_id
  FROM patients
  WHERE project_id = @project_id AND vst_cad = @visit_card
  ORDER BY patient_id
  LIMIT 1
);
SET @emg_seq := COALESCE(
  (
    SELECT emg_seq
    FROM patients
    WHERE project_id = @project_id AND vst_cad = @visit_card
    ORDER BY patient_id
    LIMIT 1
  ),
  (
    SELECT next_emg_seq
    FROM (
      SELECT COALESCE(MAX(emg_seq), 0) + 1 AS next_emg_seq
      FROM patients
      WHERE project_id = @project_id
    ) sequence_source
  )
);

INSERT INTO patients(
  project_id, emg_seq, bingrenid, vst_cad, mzh, binganhao,
  sql_inpatient_num, cst_nam, cst_sex_cod, cst_sex_cod_name,
  id_nbr, phe_nbr, cst_adr, bth_dat, cst_age, cst_age_cod,
  cst_age_code_nam, emg_dat, emg_dep_cod, emg_dep_cod_name,
  emg_are_cod_name, emg_fk_code, emg_fk_cod_name, pre_dgn_cod,
  cst_dsp_cod, cst_dsp_cod_name, cst_dsp_cod_name_new,
  arv_chl_cod, arv_chl_cod_name, grn_chl, grn_chl_name,
  pre_usr_nam, new_emis_flag, twice_triage, state,
  department_id, owner_user_id
)
SELECT
  @project_id, @emg_seq, @patient_business_id, @visit_card,
  @outpatient_no, @medical_record_no, '', '流程测试患者', '0', '男',
  '', '', '测试数据，无真实地址', '1990-01-01', '36', '0', '岁',
  @triage_time, '2', '三级', 'C区诊区', '1:9', '内科门诊',
  '急性胃炎待查', '3', '急诊诊室', '急诊诊室',
  '2', '步行', '0', '否', @owner_name, '1', '0', 'TRIAGED',
  @department_id, @owner_user_id
WHERE @project_id IS NOT NULL
  AND @owner_user_id IS NOT NULL
  AND @existing_patient_id IS NULL;

SET @patient_id := (
  SELECT patient_id
  FROM patients
  WHERE project_id = @project_id AND vst_cad = @visit_card
  ORDER BY patient_id
  LIMIT 1
);

INSERT INTO registration_edit_details(
  project_id, emg_seq, fields, department_id, owner_user_id, version
)
SELECT
  @project_id,
  @emg_seq,
  JSON_OBJECT(
    'yjlqType', 'YJDJ',
    'vstCad', @visit_card,
    'binganhao', @medical_record_no,
    'sqlInpatientNum', '',
    'emgDat', @triage_time,
    'cstNam', '流程测试患者',
    'cstSexCod', '0',
    'bthDat', '1990-01-01',
    'cstAge', '36',
    'cstAgeCod', '0',
    'idNbr', '',
    'pheNbr', '',
    'cstAdr', '测试数据，无真实地址',
    'ksfz', '',
    'arvChlCod', '2',
    'senRctCod', '0',
    'senStuCod', '0',
    'cspgFlg', '0',
    'gxyFlag', '0',
    'zdFlag', '0',
    'hxknFlg', '0',
    'xtFlg', '0',
    'czFlag', '0',
    'chiefComplaint', '上腹部隐痛2小时，无呕吐，无黑便',
    'preDgnCod', '急性胃炎待查',
    'cstDspCod', '3',
    'emgFkCod', '1:9',
    'algHon', '1',
    'grnChl', '0',
    'swChl', '0',
    'chkLvlCod', '2',
    'emgDepCod', '2',
    'emgAreCod', '2',
    'tmpNbr', 36.8,
    'hrtRte', 82,
    'breNbr', 18,
    'sbpupNbr', 126,
    'sbpdownNbr', 78,
    'oxyNbr', 98,
    'xt', 5.6,
    'nrsSco', 3,
    'nrsTtbw', '腹部',
    'nrsTtxz', '隐痛',
    'nrsTtsj', '2小时',
    'nrsTtkz', '可耐受',
    'nrsMemo', '流程联调用模拟数据',
    'mewsSco', 0,
    'gcsSco', 15,
    'eyeRctCod', '4',
    'lanRctCod', '5',
    'actRctCod', '6',
    'cramsSco', 10,
    'cirLvlCod', '2',
    'breLvlCod', '2',
    'bdyLvlCod', '2',
    'sptLvlCod', '2',
    'lanLvlCod', '2',
    'emgRemark', '仅用于开发环境预检分诊全流程测试',
    'cmpPsnCod', @owner_employee_no,
    'preUsrNam', @owner_name
  ),
  @department_id,
  @owner_user_id,
  1
WHERE @patient_id IS NOT NULL
ON DUPLICATE KEY UPDATE
  fields = VALUES(fields),
  department_id = VALUES(department_id),
  owner_user_id = VALUES(owner_user_id);

INSERT INTO audit_logs(
  user_id, username, module, action, method, path, ip, detail
)
SELECT
  @owner_user_id,
  @owner_username,
  'PRE_TRIAGE',
  'create',
  'SQL',
  '/scripts/dev-data/seed_pre_triage_test_patient.sql',
  '127.0.0.1',
  JSON_OBJECT(
    'message', '创建预检分诊流程测试患者',
    'resource', 'pre-triage-registration',
    'resourceId', @emg_seq,
    'version', 1,
    'visitCard', @visit_card
  )
WHERE @patient_id IS NOT NULL
  AND @existing_patient_id IS NULL;

COMMIT;

SELECT
  @patient_id AS patient_id,
  @project_id AS project_id,
  @emg_seq AS emg_seq,
  @visit_card AS visit_card,
  '流程测试患者' AS patient_name,
  @triage_time AS triage_time,
  CASE
    WHEN @project_id IS NULL THEN 'PROJECT_NOT_FOUND'
    WHEN @owner_user_id IS NULL THEN 'OWNER_USER_NOT_FOUND'
    WHEN @patient_id IS NULL THEN 'CREATE_FAILED'
    WHEN @existing_patient_id IS NULL THEN 'CREATED'
    ELSE 'ALREADY_EXISTS'
  END AS result;

-- Cleanup after the flow test. registration_edit_details and downstream rows
-- with ON DELETE CASCADE are removed with the patient row.
-- DELETE FROM audit_logs
-- WHERE path='/scripts/dev-data/seed_pre_triage_test_patient.sql'
--   AND JSON_UNQUOTE(JSON_EXTRACT(detail, '$.visitCard'))='TEST-TRIAGE-FLOW-001';
-- DELETE FROM patients
-- WHERE project_id=(SELECT project_id FROM projects WHERE system_id='2001705' LIMIT 1)
--   AND vst_cad='TEST-TRIAGE-FLOW-001';
