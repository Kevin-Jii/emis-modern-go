-- +goose Up
-- 三级模型三期（docs/campus-model-plan.md 3.2/7）：医美库 emis_aesthetic 业务表加院区维度。
-- campus_id BIGINT NOT NULL DEFAULT 0：0=未归属/全院通用，存量零回填；
-- 值引用平台库 campuses.campus_id，跨库不建外键（与 project_id 同口径）。
-- 写入取当前院区上下文、查询默认当前院区过滤、汇总显式包含 0（未归属单列），
-- 由业务代码批次落地；本迁移只加列与 (project_id, campus_id) 复合索引。
-- 医美表均带 project_id（门店/组织维度为 aesthetic_store_id/organization_id 等既有列
-- 及既有门店索引），故统一 (project_id, campus_id) 复合索引，门店过滤走既有索引。
-- 覆盖：本库共 45 表，加列 42 表，排除 3 表：
--   - audit_logs：审计流水：院区可由业务行/操作者推导，不作过滤/汇总维度。
--   - outbox_events：基础设施事件队列（瞬态投递）：院区随聚合根业务行，不作过滤/汇总维度。
--   - aesthetic_store_platform_mappings：纯关联表（门店-平台映射）：院区随 aesthetic_stores，不单独过滤。

ALTER TABLE customers
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_customers_project_campus (project_id, campus_id);

ALTER TABLE appointments
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_appointments_project_campus (project_id, campus_id);

ALTER TABLE treatment_plans
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_treatment_plans_project_campus (project_id, campus_id);

ALTER TABLE catalog_items
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_catalog_items_project_campus (project_id, campus_id);

ALTER TABLE packages
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_packages_project_campus (project_id, campus_id);

ALTER TABLE package_items
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_package_items_project_campus (project_id, campus_id);

ALTER TABLE resources
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_resources_project_campus (project_id, campus_id);

ALTER TABLE appointment_resources
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_appointment_resources_project_campus (project_id, campus_id);

ALTER TABLE appointment_resource_slots
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_appointment_resource_slots_project_campus (project_id, campus_id);

ALTER TABLE treatment_plan_items
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_treatment_plan_items_project_campus (project_id, campus_id);

ALTER TABLE orders
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_orders_project_campus (project_id, campus_id);

ALTER TABLE order_items
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_order_items_project_campus (project_id, campus_id);

ALTER TABLE payments
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_payments_project_campus (project_id, campus_id);

ALTER TABLE refunds
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_refunds_project_campus (project_id, campus_id);

ALTER TABLE treatment_records
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_treatment_records_project_campus (project_id, campus_id);

ALTER TABLE treatment_signatures
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_treatment_signatures_project_campus (project_id, campus_id);

ALTER TABLE treatment_corrections
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_treatment_corrections_project_campus (project_id, campus_id);

ALTER TABLE follow_ups
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_follow_ups_project_campus (project_id, campus_id);

ALTER TABLE daily_closures
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_daily_closures_project_campus (project_id, campus_id);

ALTER TABLE import_jobs
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_import_jobs_project_campus (project_id, campus_id);

ALTER TABLE treatment_attachments
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_treatment_attachments_project_campus (project_id, campus_id);

ALTER TABLE consultations
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_consultations_project_campus (project_id, campus_id);

ALTER TABLE customer_packages
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_customer_packages_project_campus (project_id, campus_id);

ALTER TABLE account_ledger
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_account_ledger_project_campus (project_id, campus_id);

ALTER TABLE resource_work_schedules
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_resource_work_schedules_project_campus (project_id, campus_id);

ALTER TABLE consent_templates
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_consent_templates_project_campus (project_id, campus_id);

ALTER TABLE consent_signatures
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_consent_signatures_project_campus (project_id, campus_id);

ALTER TABLE daily_closure_reopen_requests
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_daily_closure_reopen_requests_project_campus (project_id, campus_id);

ALTER TABLE import_job_rows
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_import_job_rows_project_campus (project_id, campus_id);

ALTER TABLE aesthetic_stores
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_aesthetic_stores_project_campus (project_id, campus_id);

ALTER TABLE customer_ownerships
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_customer_ownerships_project_campus (project_id, campus_id);

ALTER TABLE customer_service_relations
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_customer_service_relations_project_campus (project_id, campus_id);

ALTER TABLE visit_receptions
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_visit_receptions_project_campus (project_id, campus_id);

ALTER TABLE shift_definitions
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_shift_definitions_project_campus (project_id, campus_id);

ALTER TABLE employee_schedules
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_employee_schedules_project_campus (project_id, campus_id);

ALTER TABLE customer_package_entitlements
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_customer_package_entitlements_project_campus (project_id, campus_id);

ALTER TABLE aesthetic_organizations
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_aesthetic_organizations_project_campus (project_id, campus_id);

ALTER TABLE aesthetic_departments
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_aesthetic_departments_project_campus (project_id, campus_id);

ALTER TABLE aesthetic_employees
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_aesthetic_employees_project_campus (project_id, campus_id);

ALTER TABLE customer_service_assignments
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_customer_service_assignments_project_campus (project_id, campus_id);

ALTER TABLE department_schedules
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_department_schedules_project_campus (project_id, campus_id);

ALTER TABLE customer_service_assignment_transfer_batches
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（平台 campuses.campus_id，跨库无外键）' AFTER project_id,
  ADD INDEX idx_customer_service_assignment_transfer_batches_project_campus (project_id, campus_id);

-- +goose Down

-- 回滚只删本迁移新增的索引与列（campus_id 数据随列删除，回滚前确认无需保留院区归属）。

ALTER TABLE customer_service_assignment_transfer_batches
  DROP INDEX idx_customer_service_assignment_transfer_batches_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE department_schedules
  DROP INDEX idx_department_schedules_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE customer_service_assignments
  DROP INDEX idx_customer_service_assignments_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE aesthetic_employees
  DROP INDEX idx_aesthetic_employees_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE aesthetic_departments
  DROP INDEX idx_aesthetic_departments_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE aesthetic_organizations
  DROP INDEX idx_aesthetic_organizations_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE customer_package_entitlements
  DROP INDEX idx_customer_package_entitlements_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE employee_schedules
  DROP INDEX idx_employee_schedules_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE shift_definitions
  DROP INDEX idx_shift_definitions_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE visit_receptions
  DROP INDEX idx_visit_receptions_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE customer_service_relations
  DROP INDEX idx_customer_service_relations_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE customer_ownerships
  DROP INDEX idx_customer_ownerships_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE aesthetic_stores
  DROP INDEX idx_aesthetic_stores_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE import_job_rows
  DROP INDEX idx_import_job_rows_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE daily_closure_reopen_requests
  DROP INDEX idx_daily_closure_reopen_requests_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE consent_signatures
  DROP INDEX idx_consent_signatures_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE consent_templates
  DROP INDEX idx_consent_templates_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE resource_work_schedules
  DROP INDEX idx_resource_work_schedules_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE account_ledger
  DROP INDEX idx_account_ledger_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE customer_packages
  DROP INDEX idx_customer_packages_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE consultations
  DROP INDEX idx_consultations_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE treatment_attachments
  DROP INDEX idx_treatment_attachments_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE import_jobs
  DROP INDEX idx_import_jobs_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE daily_closures
  DROP INDEX idx_daily_closures_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE follow_ups
  DROP INDEX idx_follow_ups_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE treatment_corrections
  DROP INDEX idx_treatment_corrections_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE treatment_signatures
  DROP INDEX idx_treatment_signatures_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE treatment_records
  DROP INDEX idx_treatment_records_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE refunds
  DROP INDEX idx_refunds_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE payments
  DROP INDEX idx_payments_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE order_items
  DROP INDEX idx_order_items_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE orders
  DROP INDEX idx_orders_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE treatment_plan_items
  DROP INDEX idx_treatment_plan_items_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE appointment_resource_slots
  DROP INDEX idx_appointment_resource_slots_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE appointment_resources
  DROP INDEX idx_appointment_resources_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE resources
  DROP INDEX idx_resources_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE package_items
  DROP INDEX idx_package_items_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE packages
  DROP INDEX idx_packages_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE catalog_items
  DROP INDEX idx_catalog_items_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE treatment_plans
  DROP INDEX idx_treatment_plans_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE appointments
  DROP INDEX idx_appointments_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE customers
  DROP INDEX idx_customers_project_campus,
  DROP COLUMN campus_id;

