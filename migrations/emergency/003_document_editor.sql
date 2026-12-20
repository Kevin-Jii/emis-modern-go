-- +goose Up
-- 电子病历编辑器后端支撑：文书结构化字段值、签名状态与版本历史。
-- 字段定义复用 document_templates.protected_fields_json（代码层做
-- schema 校验，见 internal/model/document_editor.go），不新增模板列。
-- 部署顺序：本迁移须在包含编辑器代码的 emergency 服务重启前执行，
-- 新代码的 documents 查询引用下列新列。

ALTER TABLE documents
  ADD COLUMN field_values_json JSON NULL COMMENT '结构化字段值，键为模板字段定义 key' AFTER content_html,
  ADD COLUMN signature_status VARCHAR(20) NOT NULL DEFAULT 'UNSIGNED' COMMENT 'UNSIGNED/SIGNED' AFTER status,
  ADD COLUMN signed_by BIGINT NOT NULL DEFAULT 0 COMMENT '签名人平台用户ID' AFTER signature_status,
  ADD COLUMN signed_by_name VARCHAR(150) NOT NULL DEFAULT '' COMMENT '签名人姓名快照' AFTER signed_by,
  ADD COLUMN signed_at DATETIME(6) NULL COMMENT '签名时间' AFTER signed_by_name,
  ADD COLUMN signature_image MEDIUMTEXT NULL COMMENT '签名图 data URI，可空（仅姓名/时间署名时为空，不造假）' AFTER signed_at,
  ADD CONSTRAINT chk_documents_signature_status CHECK (signature_status IN ('UNSIGNED', 'SIGNED'));

CREATE TABLE IF NOT EXISTS document_versions (
  version_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  campus_id BIGINT NOT NULL DEFAULT 0 COMMENT '院区ID，0=未归属/全院通用（随 documents）',
  document_id BIGINT NOT NULL,
  version BIGINT NOT NULL COMMENT '与 documents.version 对应',
  title VARCHAR(300) NOT NULL,
  content_html MEDIUMTEXT NOT NULL,
  field_values_json JSON NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
  signature_status VARCHAR(20) NOT NULL DEFAULT 'UNSIGNED',
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT '该版本保存/签名人平台用户ID',
  create_time DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  UNIQUE KEY uk_document_versions_document_version (document_id, version),
  KEY idx_document_versions_project_document (project_id, document_id, version),
  KEY idx_document_versions_project_campus (project_id, campus_id),
  CONSTRAINT fk_document_versions_document FOREIGN KEY (document_id, project_id)
    REFERENCES documents(document_id, project_id) ON DELETE CASCADE,
  CONSTRAINT chk_document_versions_status CHECK (status IN ('DRAFT', 'FINAL', 'VOID')),
  CONSTRAINT chk_document_versions_signature_status CHECK (signature_status IN ('UNSIGNED', 'SIGNED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- +goose Down
DROP TABLE IF EXISTS document_versions;

ALTER TABLE documents
  DROP CONSTRAINT chk_documents_signature_status,
  DROP COLUMN signature_image,
  DROP COLUMN signed_at,
  DROP COLUMN signed_by_name,
  DROP COLUMN signed_by,
  DROP COLUMN signature_status,
  DROP COLUMN field_values_json;
