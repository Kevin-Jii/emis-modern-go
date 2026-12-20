-- +goose Up
-- 三级模型三期（docs/campus-model-plan.md 3.2/7）：急诊库 emis_emergency 业务表加院区维度。
-- campus_id BIGINT NOT NULL DEFAULT 0：0=未归属/全院通用，存量零回填；
-- 值引用平台库 campuses.campus_id，跨库不建外键（与 project_id 同口径）。
-- 写入取当前院区上下文、查询默认当前院区过滤、汇总显式包含 0（未归属单列），
-- 由业务代码批次落地；本迁移只加列与 (project_id, campus_id) 复合索引。
-- 配置/模板类表（document_templates、base_data_models、timeline_definitions、
-- triage_timeout_rules、medications 等）一并加列：0=全院通用配置/模板，
-- 非 0=院区专属，查询时通用回退，与一期菜单「未限定=全部院区」同口径。
-- 覆盖：本库共 45 表，加列 38 表，排除 7 表：
--   - audit_logs：审计流水：院区可由业务行/操作者推导，不作过滤/汇总维度。
--   - general_registration_details：登记从属明细（以 registration_id 为键、无 project_id）：院区随父表 registration_records。
--   - dog_injury_details：登记从属明细（以 registration_id 为键、无 project_id）：院区随父表 registration_records。
--   - fever_registration_details：登记从属明细（以 registration_id 为键、无 project_id）：院区随父表 registration_records。
--   - infectious_registration_details：登记从属明细（以 registration_id 为键、无 project_id）：院区随父表 registration_records。
--   - epidemiology_surveys：发热门诊登记从属明细（以 fever_registration_id 为键、无 project_id）：院区随父表 registration_records。
--   - document_template_permissions：纯关联表（模板-角色授权）：院区随 document_templates，不单独过滤。

ALTER TABLE patients
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_patients_project_campus (project_id, campus_id);

ALTER TABLE registration_records
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_registration_records_project_campus (project_id, campus_id);

ALTER TABLE dog_vaccinations
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_dog_vaccinations_project_campus (project_id, campus_id);

ALTER TABLE triage_timeout_rules
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_triage_timeout_rules_project_campus (project_id, campus_id);

ALTER TABLE mass_casualty_events
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_mass_casualty_events_project_campus (project_id, campus_id);

ALTER TABLE mass_casualty_coordinations
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_mass_casualty_coordinations_project_campus (project_id, campus_id);

ALTER TABLE mass_casualty_members
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_mass_casualty_members_project_campus (project_id, campus_id);

ALTER TABLE equipment_devices
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_equipment_devices_project_campus (project_id, campus_id);

ALTER TABLE equipment_loans
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_equipment_loans_project_campus (project_id, campus_id);

ALTER TABLE equipment_repairs
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_equipment_repairs_project_campus (project_id, campus_id);

ALTER TABLE nurse_workstation_records
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_nurse_workstation_records_project_campus (project_id, campus_id);

ALTER TABLE document_templates
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_document_templates_project_campus (project_id, campus_id);

ALTER TABLE documents
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_documents_project_campus (project_id, campus_id);

ALTER TABLE document_render_jobs
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_document_render_jobs_project_campus (project_id, campus_id);

ALTER TABLE gradeform_records
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_gradeform_records_project_campus (project_id, campus_id);

ALTER TABLE base_data_models
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_base_data_models_project_campus (project_id, campus_id);

ALTER TABLE base_data_model_fields
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_base_data_model_fields_project_campus (project_id, campus_id);

ALTER TABLE base_data_records
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_base_data_records_project_campus (project_id, campus_id);

ALTER TABLE personnel_staff_profiles
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_personnel_staff_profiles_project_campus (project_id, campus_id);

ALTER TABLE personnel_shifts
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_personnel_shifts_project_campus (project_id, campus_id);

ALTER TABLE personnel_week_schedules
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_personnel_week_schedules_project_campus (project_id, campus_id);

ALTER TABLE personnel_handovers
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_personnel_handovers_project_campus (project_id, campus_id);

ALTER TABLE personnel_morning_meetings
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_personnel_morning_meetings_project_campus (project_id, campus_id);

ALTER TABLE quality_indicator_reports
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_quality_indicator_reports_project_campus (project_id, campus_id);

ALTER TABLE quality_indicator_rules
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_quality_indicator_rules_project_campus (project_id, campus_id);

ALTER TABLE registration_edit_details
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_registration_edit_details_project_campus (project_id, campus_id);

ALTER TABLE registration_outcomes
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_registration_outcomes_project_campus (project_id, campus_id);

ALTER TABLE room_observation_beds
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_room_observation_beds_project_campus (project_id, campus_id);

ALTER TABLE consultation_registrations
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_consultation_registrations_project_campus (project_id, campus_id);

ALTER TABLE pre_triage_form_parameters
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_pre_triage_form_parameters_project_campus (project_id, campus_id);

ALTER TABLE patient_health_education_items
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_patient_health_education_items_project_campus (project_id, campus_id);

ALTER TABLE patient_health_education_records
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_patient_health_education_records_project_campus (project_id, campus_id);

ALTER TABLE patient_print_jobs
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_patient_print_jobs_project_campus (project_id, campus_id);

ALTER TABLE medications
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_medications_project_campus (project_id, campus_id);

ALTER TABLE doctor_order_catalog_items
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_doctor_order_catalog_items_project_campus (project_id, campus_id);

ALTER TABLE emergency_coordination_records
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_emergency_coordination_records_project_campus (project_id, campus_id);

ALTER TABLE emergency_coordination_events
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_emergency_coordination_events_project_campus (project_id, campus_id);

ALTER TABLE timeline_definitions
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_timeline_definitions_project_campus (project_id, campus_id);

-- +goose Down

-- 回滚只删本迁移新增的索引与列（campus_id 数据随列删除，回滚前确认无需保留院区归属）。

ALTER TABLE timeline_definitions
  DROP INDEX idx_timeline_definitions_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE emergency_coordination_events
  DROP INDEX idx_emergency_coordination_events_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE emergency_coordination_records
  DROP INDEX idx_emergency_coordination_records_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE doctor_order_catalog_items
  DROP INDEX idx_doctor_order_catalog_items_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE medications
  DROP INDEX idx_medications_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE patient_print_jobs
  DROP INDEX idx_patient_print_jobs_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE patient_health_education_records
  DROP INDEX idx_patient_health_education_records_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE patient_health_education_items
  DROP INDEX idx_patient_health_education_items_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE pre_triage_form_parameters
  DROP INDEX idx_pre_triage_form_parameters_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE consultation_registrations
  DROP INDEX idx_consultation_registrations_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE room_observation_beds
  DROP INDEX idx_room_observation_beds_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE registration_outcomes
  DROP INDEX idx_registration_outcomes_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE registration_edit_details
  DROP INDEX idx_registration_edit_details_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE quality_indicator_rules
  DROP INDEX idx_quality_indicator_rules_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE quality_indicator_reports
  DROP INDEX idx_quality_indicator_reports_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE personnel_morning_meetings
  DROP INDEX idx_personnel_morning_meetings_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE personnel_handovers
  DROP INDEX idx_personnel_handovers_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE personnel_week_schedules
  DROP INDEX idx_personnel_week_schedules_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE personnel_shifts
  DROP INDEX idx_personnel_shifts_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE personnel_staff_profiles
  DROP INDEX idx_personnel_staff_profiles_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE base_data_records
  DROP INDEX idx_base_data_records_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE base_data_model_fields
  DROP INDEX idx_base_data_model_fields_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE base_data_models
  DROP INDEX idx_base_data_models_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE gradeform_records
  DROP INDEX idx_gradeform_records_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE document_render_jobs
  DROP INDEX idx_document_render_jobs_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE documents
  DROP INDEX idx_documents_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE document_templates
  DROP INDEX idx_document_templates_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE nurse_workstation_records
  DROP INDEX idx_nurse_workstation_records_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE equipment_repairs
  DROP INDEX idx_equipment_repairs_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE equipment_loans
  DROP INDEX idx_equipment_loans_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE equipment_devices
  DROP INDEX idx_equipment_devices_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE mass_casualty_members
  DROP INDEX idx_mass_casualty_members_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE mass_casualty_coordinations
  DROP INDEX idx_mass_casualty_coordinations_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE mass_casualty_events
  DROP INDEX idx_mass_casualty_events_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE triage_timeout_rules
  DROP INDEX idx_triage_timeout_rules_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE dog_vaccinations
  DROP INDEX idx_dog_vaccinations_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE registration_records
  DROP INDEX idx_registration_records_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE patients
  DROP INDEX idx_patients_project_campus,
  DROP COLUMN campus_id;

