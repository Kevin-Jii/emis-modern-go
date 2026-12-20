-- +goose Up

-- 三级模型三期平台数据隔离（用户明确）：知识库、手术/疾病字典（知识库行）、
-- 药品管理、文件管理、配置管理、数据字典，每个项目每个院区单独数据。
-- 审计现状：knowledge_bases/nodes/options、department_knowledge_bases、
-- project_dictionary_types/items、medications 已有 project_id 缺 campus_id；
-- files 有可空 project_id（083）缺 campus_id；dict_types/dict_data/configs
-- 为平台级无项目维度。本迁移统一补齐：
--   project_id/campus_id BIGINT NOT NULL DEFAULT 0，0=全项目/全院通用，
--   存量零回填、对各项目各院区可见（通用回退）；非 0=该项目/院区专属。
-- 唯一键同步扩维度，否则同编码无法在不同项目/院区各存一份。
-- medications 在急诊库的副本已由 migrations/emergency/002 加 campus_id，
-- 本迁移处理平台库副本（管理端 CRUD 所在库）；急诊库唯一键扩维度另行处理。
-- 查询/写入过滤由业务代码落地（当前项目+当前院区，汇总权限显式放行）。

ALTER TABLE dict_types
  ADD COLUMN project_id BIGINT NOT NULL DEFAULT 0 COMMENT '项目ID，0=全项目通用' AFTER dict_id,
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=全院通用' AFTER project_id,
  DROP INDEX uk_dict_types_type,
  ADD UNIQUE KEY uk_dict_types_scope_type (project_id, campus_id, dict_type),
  ADD INDEX idx_dict_types_project_campus (project_id, campus_id);

ALTER TABLE dict_data
  ADD COLUMN project_id BIGINT NOT NULL DEFAULT 0 COMMENT '项目ID，0=全项目通用' AFTER dict_code,
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=全院通用' AFTER project_id,
  ADD INDEX idx_dict_data_project_campus (project_id, campus_id, dict_type);

ALTER TABLE configs
  ADD COLUMN project_id BIGINT NOT NULL DEFAULT 0 COMMENT '项目ID，0=全项目通用' AFTER config_id,
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=全院通用' AFTER project_id,
  DROP INDEX uk_configs_key,
  ADD UNIQUE KEY uk_configs_scope_key (project_id, campus_id, config_key),
  ADD INDEX idx_configs_project_campus (project_id, campus_id);

ALTER TABLE files
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=全院通用' AFTER project_id,
  ADD INDEX idx_files_project_campus (project_id, campus_id);

ALTER TABLE project_dictionary_types
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=全院通用' AFTER project_id,
  DROP INDEX uk_project_dictionary_types_code,
  ADD UNIQUE KEY uk_project_dictionary_types_scope_code (project_id, campus_id, type_code),
  ADD INDEX idx_project_dictionary_types_project_campus (project_id, campus_id);

ALTER TABLE project_dictionary_items
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=全院通用' AFTER project_id,
  DROP INDEX uk_project_dictionary_items_code,
  ADD UNIQUE KEY uk_project_dictionary_items_scope_code (project_id, campus_id, type_code, info_code),
  ADD INDEX idx_project_dictionary_items_project_campus (project_id, campus_id);

ALTER TABLE knowledge_bases
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=全院通用' AFTER project_id,
  DROP INDEX uk_knowledge_bases_code,
  ADD UNIQUE KEY uk_knowledge_bases_scope_code (project_id, campus_id, base_code),
  ADD INDEX idx_knowledge_bases_project_campus (project_id, campus_id);

ALTER TABLE knowledge_base_nodes
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=全院通用，随知识库' AFTER project_id,
  ADD INDEX idx_knowledge_nodes_project_campus (project_id, campus_id);

ALTER TABLE knowledge_base_node_options
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=全院通用，随知识库' AFTER project_id,
  ADD INDEX idx_knowledge_options_project_campus (project_id, campus_id);

ALTER TABLE department_knowledge_bases
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=全院通用，随知识库' AFTER project_id,
  ADD INDEX idx_department_knowledge_bases_project_campus (project_id, campus_id);

ALTER TABLE medications
  ADD COLUMN campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=全院通用' AFTER project_id,
  DROP INDEX uk_medications_project_code,
  ADD UNIQUE KEY uk_medications_scope_code (project_id, campus_id, drug_code),
  ADD INDEX idx_medications_project_campus (project_id, campus_id);

-- +goose Down

-- 回滚恢复原唯一键：若已产生同编码多项目/多院区数据，回滚会因唯一键冲突失败，
-- 须先清理专属数据。campus_id/project_id 新增列数据随列删除。

ALTER TABLE medications
  DROP INDEX idx_medications_project_campus,
  DROP INDEX uk_medications_scope_code,
  ADD UNIQUE KEY uk_medications_project_code (project_id, drug_code),
  DROP COLUMN campus_id;

ALTER TABLE department_knowledge_bases
  DROP INDEX idx_department_knowledge_bases_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE knowledge_base_node_options
  DROP INDEX idx_knowledge_options_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE knowledge_base_nodes
  DROP INDEX idx_knowledge_nodes_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE knowledge_bases
  DROP INDEX idx_knowledge_bases_project_campus,
  DROP INDEX uk_knowledge_bases_scope_code,
  ADD UNIQUE KEY uk_knowledge_bases_code (project_id, base_code),
  DROP COLUMN campus_id;

ALTER TABLE project_dictionary_items
  DROP INDEX idx_project_dictionary_items_project_campus,
  DROP INDEX uk_project_dictionary_items_scope_code,
  ADD UNIQUE KEY uk_project_dictionary_items_code (project_id, type_code, info_code),
  DROP COLUMN campus_id;

ALTER TABLE project_dictionary_types
  DROP INDEX idx_project_dictionary_types_project_campus,
  DROP INDEX uk_project_dictionary_types_scope_code,
  ADD UNIQUE KEY uk_project_dictionary_types_code (project_id, type_code),
  DROP COLUMN campus_id;

ALTER TABLE files
  DROP INDEX idx_files_project_campus,
  DROP COLUMN campus_id;

ALTER TABLE configs
  DROP INDEX idx_configs_project_campus,
  DROP INDEX uk_configs_scope_key,
  ADD UNIQUE KEY uk_configs_key (config_key),
  DROP COLUMN campus_id,
  DROP COLUMN project_id;

ALTER TABLE dict_data
  DROP INDEX idx_dict_data_project_campus,
  DROP COLUMN campus_id,
  DROP COLUMN project_id;

ALTER TABLE dict_types
  DROP INDEX idx_dict_types_project_campus,
  DROP INDEX uk_dict_types_scope_type,
  ADD UNIQUE KEY uk_dict_types_type (dict_type),
  DROP COLUMN campus_id,
  DROP COLUMN project_id;
