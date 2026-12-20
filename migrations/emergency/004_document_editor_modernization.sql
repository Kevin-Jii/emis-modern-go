-- +goose Up
-- 电子病历编辑器现代化后端补齐（在 003_document_editor 之后执行，
-- 含编辑器现代化代码的 emergency 服务重启前须先跑本迁移）：
-- ①模板快照：文书创建固化字段定义/bodyHtml/printCss 等，模板改版
--   不回溯已建文书（template_snapshot_json，历史文书为 NULL 时代码
--   回退当前模板）；
-- ②修订模式：已签文书 fork 修订草稿（amendment_of/base_version/
--   amendment_reason），修订重新签名后原签名件 superseded_by 指向
--   修订件，原件保留可查；
-- ③版本快照补 change_type/change_reason/created_by_name；
-- ④渲染溯源与续打：render job 落 document_version/template_version/
--   content_hash/page_count（requested_by 已有）与续打参数
--   render_mode/since_version/top_blank_mm/page_range。

ALTER TABLE documents
  ADD COLUMN template_snapshot_json JSON NULL COMMENT '创建时固化的模板快照（字段定义/bodyHtml/printCss/页眉页脚/纸张/边距）' AFTER field_values_json,
  ADD COLUMN amendment_of BIGINT NOT NULL DEFAULT 0 COMMENT '修订来源已签文书ID，0=非修订文书' AFTER signature_image,
  ADD COLUMN base_version BIGINT NOT NULL DEFAULT 0 COMMENT 'fork 修订时原签名文书版本' AFTER amendment_of,
  ADD COLUMN amendment_reason VARCHAR(500) NOT NULL DEFAULT '' COMMENT '修订原因' AFTER base_version,
  ADD COLUMN superseded_by BIGINT NOT NULL DEFAULT 0 COMMENT '已被该修订文书取代，0=未取代' AFTER amendment_reason,
  ADD INDEX idx_documents_project_amendment (project_id, amendment_of);

ALTER TABLE document_versions
  ADD COLUMN change_type VARCHAR(20) NOT NULL DEFAULT 'EDIT' COMMENT 'CREATE/EDIT/DRAFT/SIGN/REVISE_FORK/REVISE_SIGN/SUPERSEDED' AFTER signature_status,
  ADD COLUMN change_reason VARCHAR(500) NOT NULL DEFAULT '' COMMENT '修订原因（修订链版本）' AFTER change_type,
  ADD COLUMN created_by_name VARCHAR(150) NOT NULL DEFAULT '' COMMENT '该版本保存/签名人姓名快照' AFTER created_by;

ALTER TABLE document_render_jobs
  ADD COLUMN document_version BIGINT NOT NULL DEFAULT 0 COMMENT '渲染时文书版本' AFTER document_id,
  ADD COLUMN template_version BIGINT NOT NULL DEFAULT 0 COMMENT '渲染时生效模板版本（快照版本优先）' AFTER document_version,
  ADD COLUMN content_hash CHAR(64) NOT NULL DEFAULT '' COMMENT '生效正文+打印样式+续打参数的 SHA-256' AFTER template_version,
  ADD COLUMN page_count INT NOT NULL DEFAULT 0 COMMENT 'PDF 页数（完成后回填，0=未完成/无法解析）' AFTER content_hash,
  ADD COLUMN render_mode VARCHAR(20) NOT NULL DEFAULT 'full' COMMENT 'full/continuation' AFTER page_count,
  ADD COLUMN since_version BIGINT NOT NULL DEFAULT 0 COMMENT '续打起始版本' AFTER render_mode,
  ADD COLUMN top_blank_mm DECIMAL(6,2) NOT NULL DEFAULT 0 COMMENT '续打页首预留空白毫米' AFTER since_version,
  ADD COLUMN page_range VARCHAR(50) NOT NULL DEFAULT '' COMMENT '选定页范围，如 2,4-5' AFTER top_blank_mm,
  ADD CONSTRAINT chk_document_render_job_mode CHECK (render_mode IN ('full', 'continuation'));

-- +goose Down
ALTER TABLE document_render_jobs
  DROP CONSTRAINT chk_document_render_job_mode,
  DROP COLUMN page_range,
  DROP COLUMN top_blank_mm,
  DROP COLUMN since_version,
  DROP COLUMN render_mode,
  DROP COLUMN page_count,
  DROP COLUMN content_hash,
  DROP COLUMN template_version,
  DROP COLUMN document_version;

ALTER TABLE document_versions
  DROP COLUMN created_by_name,
  DROP COLUMN change_reason,
  DROP COLUMN change_type;

ALTER TABLE documents
  DROP INDEX idx_documents_project_amendment,
  DROP COLUMN superseded_by,
  DROP COLUMN amendment_reason,
  DROP COLUMN base_version,
  DROP COLUMN amendment_of,
  DROP COLUMN template_snapshot_json;
