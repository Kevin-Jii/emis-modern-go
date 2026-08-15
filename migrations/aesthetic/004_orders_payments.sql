-- +goose Up
CREATE TABLE orders (
  order_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  order_no VARCHAR(64) NOT NULL,
  customer_id BIGINT UNSIGNED NOT NULL,
  treatment_plan_id BIGINT UNSIGNED NULL,
  currency CHAR(3) NOT NULL DEFAULT 'CNY',
  subtotal DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  discount DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  total DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  paid DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  refunded DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  status VARCHAR(24) NOT NULL DEFAULT 'DRAFT',
  placed_at DATETIME(6) NULL,
  closed_at DATETIME(6) NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  updated_by BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; intentionally no foreign key',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (order_id),
  UNIQUE KEY uk_orders_project_no (project_id, order_no),
  UNIQUE KEY uk_orders_project_id (project_id, order_id),
  KEY idx_orders_customer_time (project_id, customer_id, created_at),
  KEY idx_orders_plan (project_id, treatment_plan_id),
  KEY idx_orders_status (project_id, status, created_at),
  CONSTRAINT fk_orders_customer FOREIGN KEY (project_id, customer_id)
    REFERENCES customers(project_id, customer_id) ON DELETE RESTRICT,
  CONSTRAINT fk_orders_plan FOREIGN KEY (project_id, treatment_plan_id)
    REFERENCES treatment_plans(project_id, treatment_plan_id) ON DELETE RESTRICT,
  CONSTRAINT chk_orders_totals CHECK (
    subtotal >= 0 AND discount >= 0 AND total >= 0 AND paid >= 0 AND refunded >= 0
    AND discount <= subtotal
    AND total = subtotal - discount
    AND paid <= total
    AND refunded <= paid
  ),
  CONSTRAINT chk_orders_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE order_items (
  order_item_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  order_id BIGINT UNSIGNED NOT NULL,
  catalog_item_id BIGINT UNSIGNED NULL,
  package_id BIGINT UNSIGNED NULL,
  treatment_plan_item_id BIGINT UNSIGNED NULL,
  item_type VARCHAR(24) NOT NULL,
  item_code VARCHAR(64) NOT NULL,
  item_name VARCHAR(200) NOT NULL,
  quantity DECIMAL(12,2) UNSIGNED NOT NULL DEFAULT 1,
  unit_price DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  discount DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  total DECIMAL(18,2) NOT NULL DEFAULT 0.00,
  fulfilled_quantity DECIMAL(12,2) UNSIGNED NOT NULL DEFAULT 0,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (order_item_id),
  UNIQUE KEY uk_order_items_project_id (project_id, order_item_id),
  KEY idx_order_items_order (project_id, order_id),
  KEY idx_order_items_catalog (project_id, catalog_item_id),
  KEY idx_order_items_package (project_id, package_id),
  KEY idx_order_items_plan_item (project_id, treatment_plan_item_id),
  CONSTRAINT fk_order_items_order FOREIGN KEY (project_id, order_id)
    REFERENCES orders(project_id, order_id) ON DELETE CASCADE,
  CONSTRAINT fk_order_items_catalog FOREIGN KEY (project_id, catalog_item_id)
    REFERENCES catalog_items(project_id, catalog_item_id) ON DELETE RESTRICT,
  CONSTRAINT fk_order_items_package FOREIGN KEY (project_id, package_id)
    REFERENCES packages(project_id, package_id) ON DELETE RESTRICT,
  CONSTRAINT fk_order_items_plan_item FOREIGN KEY (project_id, treatment_plan_item_id)
    REFERENCES treatment_plan_items(project_id, treatment_plan_item_id) ON DELETE RESTRICT,
  CONSTRAINT chk_order_items_quantity CHECK (quantity > 0 AND fulfilled_quantity <= quantity),
  CONSTRAINT chk_order_items_total CHECK (
    unit_price >= 0 AND discount >= 0 AND total >= 0
    AND discount <= unit_price * quantity
    AND total = unit_price * quantity - discount
  ),
  CONSTRAINT chk_order_items_source CHECK (
    (item_type = 'SERVICE' AND catalog_item_id IS NOT NULL AND package_id IS NULL)
    OR (item_type = 'PACKAGE' AND package_id IS NOT NULL AND catalog_item_id IS NULL)
  ),
  CONSTRAINT chk_order_items_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE payments (
  payment_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  order_id BIGINT UNSIGNED NOT NULL,
  payment_no VARCHAR(64) NOT NULL,
  operation_type VARCHAR(40) NOT NULL DEFAULT 'CAPTURE',
  idempotency_key VARCHAR(128) NOT NULL,
  payment_provider VARCHAR(40) NOT NULL,
  payment_method VARCHAR(40) NOT NULL,
  provider_transaction_no VARCHAR(128) NULL,
  amount DECIMAL(18,2) NOT NULL,
  currency CHAR(3) NOT NULL DEFAULT 'CNY',
  status VARCHAR(24) NOT NULL DEFAULT 'PENDING',
  paid_at DATETIME(6) NULL,
  failure_code VARCHAR(64) NOT NULL DEFAULT '',
  failure_message VARCHAR(500) NOT NULL DEFAULT '',
  provider_payload JSON NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (payment_id),
  UNIQUE KEY uk_payments_project_no (project_id, payment_no),
  UNIQUE KEY uk_payments_project_id (project_id, payment_id),
  UNIQUE KEY uk_payments_order_scope (project_id, payment_id, order_id),
  UNIQUE KEY uk_payments_idempotency (project_id, operation_type, idempotency_key),
  UNIQUE KEY uk_payments_provider_txn (project_id, payment_provider, provider_transaction_no),
  KEY idx_payments_order_status (project_id, order_id, status),
  CONSTRAINT fk_payments_order FOREIGN KEY (project_id, order_id)
    REFERENCES orders(project_id, order_id) ON DELETE RESTRICT,
  CONSTRAINT chk_payments_amount CHECK (amount > 0),
  CONSTRAINT chk_payments_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE refunds (
  refund_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  order_id BIGINT UNSIGNED NOT NULL,
  payment_id BIGINT UNSIGNED NOT NULL,
  refund_no VARCHAR(64) NOT NULL,
  operation_type VARCHAR(40) NOT NULL DEFAULT 'REFUND',
  idempotency_key VARCHAR(128) NOT NULL,
  provider_refund_no VARCHAR(128) NULL,
  amount DECIMAL(18,2) NOT NULL,
  reason VARCHAR(1000) NOT NULL DEFAULT '',
  status VARCHAR(24) NOT NULL DEFAULT 'PENDING',
  requested_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  completed_at DATETIME(6) NULL,
  provider_payload JSON NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (refund_id),
  UNIQUE KEY uk_refunds_project_no (project_id, refund_no),
  UNIQUE KEY uk_refunds_project_id (project_id, refund_id),
  UNIQUE KEY uk_refunds_idempotency (project_id, operation_type, idempotency_key),
  UNIQUE KEY uk_refunds_provider_no (project_id, provider_refund_no),
  KEY idx_refunds_payment_status (project_id, payment_id, status),
  KEY idx_refunds_order_status (project_id, order_id, status),
  CONSTRAINT fk_refunds_payment_order FOREIGN KEY (project_id, payment_id, order_id)
    REFERENCES payments(project_id, payment_id, order_id) ON DELETE RESTRICT,
  CONSTRAINT chk_refunds_amount CHECK (amount > 0),
  CONSTRAINT chk_refunds_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS refunds;
DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS order_items;
DROP TABLE IF EXISTS orders;
