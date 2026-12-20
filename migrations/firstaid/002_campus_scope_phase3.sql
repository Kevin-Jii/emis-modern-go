-- +goose Up
-- 三级模型三期（docs/campus-model-plan.md 3.2/7）：院前急救库 emis_firstaid 业务表加院区维度。
-- campus_id BIGINT NOT NULL DEFAULT 0：0=未归属/全院通用，存量零回填；
-- 值引用平台库 campuses.campus_id，跨库不建外键（与 project_id 同口径）。
-- 写入取当前院区上下文、查询默认当前院区过滤、汇总显式包含 0（未归属单列），
-- 由业务代码批次落地；本迁移只加列与 (project_id, campus_id) 复合索引。
-- 动态表单两表与 forms 库同名表口径一致（firstaid 侧为迁移期保留副本）：
-- 定义 0=全院通用模板，记录 0=未归属。
-- 覆盖：本库共 6 表，加列 4 表，排除 2 表：
--   - audit_logs：审计流水：院区可由业务行/操作者推导，不作过滤/汇总维度。
--   - first_aid_encounter_events：就诊事件流水（以 encounter_id 为键、无 project_id，审计性质）：院区随父表 first_aid_encounters。

ALTER TABLE first_aid_dynamic_forms
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_first_aid_dynamic_forms_project_campus (project_id, campus_id);

ALTER TABLE first_aid_dynamic_form_records
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_first_aid_dynamic_form_records_project_campus (project_id, campus_id);

ALTER TABLE first_aid_patients
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_first_aid_patients_project_campus (project_id, campus_id);

ALTER TABLE first_aid_encounters
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_first_aid_encounters_project_campus (project_id, campus_id);

-- +goose Down

-- 回滚只删本迁移新增的索引与列（campus_id 数据随列删除，回滚前确认无需保留院区归属）。

ALTER TABLE first_aid_encounters
  DROP INDEX idx_first_aid_encounters_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE first_aid_patients
  DROP INDEX idx_first_aid_patients_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE first_aid_dynamic_form_records
  DROP INDEX idx_first_aid_dynamic_form_records_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE first_aid_dynamic_forms
  DROP INDEX idx_first_aid_dynamic_forms_project_campus,
  DROP COLUMN campus_id;

