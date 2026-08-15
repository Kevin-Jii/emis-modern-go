-- +goose Up
CREATE TABLE customer_package_entitlements (
  customer_package_entitlement_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  customer_id BIGINT UNSIGNED NOT NULL,
  package_id BIGINT UNSIGNED NOT NULL,
  catalog_item_id BIGINT UNSIGNED NOT NULL,
  purchased_quantity DECIMAL(12,2) NOT NULL,
  remaining_quantity DECIMAL(12,2) NOT NULL,
  valid_from DATE NOT NULL,
  valid_until DATE NULL,
  source_batch_no VARCHAR(128) NOT NULL,
  source_row_no VARCHAR(128) NOT NULL,
  source_document_no VARCHAR(128) NOT NULL DEFAULT '',
  notes VARCHAR(1000) NOT NULL DEFAULT '',
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  import_job_id BIGINT UNSIGNED NOT NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (customer_package_entitlement_id),
  UNIQUE KEY uk_customer_package_entitlements_project_id (project_id, customer_package_entitlement_id),
  UNIQUE KEY uk_customer_package_entitlements_source (project_id, source_batch_no, source_row_no),
  KEY idx_customer_package_entitlements_customer (project_id, customer_id, status, valid_until),
  KEY idx_customer_package_entitlements_package (project_id, package_id, catalog_item_id),
  KEY idx_customer_package_entitlements_import (project_id, import_job_id),
  CONSTRAINT fk_customer_package_entitlements_customer FOREIGN KEY (project_id, customer_id)
    REFERENCES customers(project_id, customer_id) ON DELETE RESTRICT,
  CONSTRAINT fk_customer_package_entitlements_package FOREIGN KEY (project_id, package_id)
    REFERENCES packages(project_id, package_id) ON DELETE RESTRICT,
  CONSTRAINT fk_customer_package_entitlements_catalog FOREIGN KEY (project_id, catalog_item_id)
    REFERENCES catalog_items(project_id, catalog_item_id) ON DELETE RESTRICT,
  CONSTRAINT fk_customer_package_entitlements_import FOREIGN KEY (project_id, import_job_id)
    REFERENCES import_jobs(project_id, import_job_id) ON DELETE RESTRICT,
  CONSTRAINT chk_customer_package_entitlements_quantity CHECK (
    purchased_quantity > 0 AND remaining_quantity >= 0 AND remaining_quantity <= purchased_quantity
  ),
  CONSTRAINT chk_customer_package_entitlements_dates CHECK (
    valid_until IS NULL OR valid_until >= valid_from
  ),
  CONSTRAINT chk_customer_package_entitlements_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='Append-only imported package/item entitlement facts; balances are derived, never overwritten';

ALTER TABLE account_ledger
  DROP FOREIGN KEY fk_account_ledger_order,
  DROP CONSTRAINT chk_account_ledger_source;

ALTER TABLE account_ledger
  MODIFY COLUMN order_id BIGINT UNSIGNED NULL,
  ADD COLUMN import_job_id BIGINT UNSIGNED NULL AFTER refund_id,
  ADD COLUMN source_batch_no VARCHAR(128) NULL AFTER reference_no,
  ADD COLUMN source_row_no VARCHAR(128) NULL AFTER source_batch_no,
  ADD COLUMN source_document_no VARCHAR(128) NOT NULL DEFAULT '' AFTER source_row_no,
  ADD UNIQUE KEY uk_account_ledger_import_source (project_id, source_batch_no, source_row_no),
  ADD KEY idx_account_ledger_import (project_id, import_job_id),
  ADD CONSTRAINT fk_account_ledger_order FOREIGN KEY (project_id, order_id)
    REFERENCES orders(project_id, order_id) ON DELETE RESTRICT,
  ADD CONSTRAINT fk_account_ledger_import FOREIGN KEY (project_id, import_job_id)
    REFERENCES import_jobs(project_id, import_job_id) ON DELETE RESTRICT,
  ADD CONSTRAINT chk_account_ledger_source CHECK (
    (entry_type='PAYMENT' AND order_id IS NOT NULL AND payment_id IS NOT NULL AND refund_id IS NULL)
    OR (entry_type='REFUND' AND order_id IS NOT NULL AND refund_id IS NOT NULL AND payment_id IS NOT NULL)
    OR (entry_type='OPENING_BALANCE' AND order_id IS NULL AND payment_id IS NULL AND refund_id IS NULL
        AND import_job_id IS NOT NULL AND source_batch_no IS NOT NULL AND source_batch_no<>''
        AND source_row_no IS NOT NULL AND source_row_no<>'')
  );

ALTER TABLE follow_ups
  ADD COLUMN follow_up_no VARCHAR(64) NULL AFTER follow_up_id,
  ADD COLUMN notes VARCHAR(2000) NOT NULL DEFAULT '' AFTER outcome,
  ADD UNIQUE KEY uk_follow_ups_project_no (project_id, follow_up_no);

-- +goose Down
ALTER TABLE follow_ups
  DROP INDEX uk_follow_ups_project_no,
  DROP COLUMN notes,
  DROP COLUMN follow_up_no;

ALTER TABLE account_ledger
  DROP FOREIGN KEY fk_account_ledger_import,
  DROP FOREIGN KEY fk_account_ledger_order,
  DROP CONSTRAINT chk_account_ledger_source;

ALTER TABLE account_ledger
  DROP INDEX idx_account_ledger_import,
  DROP INDEX uk_account_ledger_import_source,
  DROP COLUMN source_document_no,
  DROP COLUMN source_row_no,
  DROP COLUMN source_batch_no,
  DROP COLUMN import_job_id,
  MODIFY COLUMN order_id BIGINT UNSIGNED NOT NULL,
  ADD CONSTRAINT fk_account_ledger_order FOREIGN KEY (project_id, order_id)
    REFERENCES orders(project_id, order_id) ON DELETE RESTRICT,
  ADD CONSTRAINT chk_account_ledger_source CHECK (
    (entry_type='PAYMENT' AND payment_id IS NOT NULL AND refund_id IS NULL)
    OR (entry_type='REFUND' AND refund_id IS NOT NULL AND payment_id IS NOT NULL)
  );

DROP TABLE IF EXISTS customer_package_entitlements;
