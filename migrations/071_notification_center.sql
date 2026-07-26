CREATE TABLE IF NOT EXISTS user_notifications (
  notification_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL DEFAULT 0,
  recipient_user_id BIGINT NOT NULL,
  category VARCHAR(32) NOT NULL,
  severity VARCHAR(16) NOT NULL DEFAULT 'INFO',
  title VARCHAR(160) NOT NULL,
  content VARCHAR(1000) NOT NULL DEFAULT '',
  target_url VARCHAR(500) NOT NULL DEFAULT '',
  source_type VARCHAR(64) NOT NULL,
  source_id VARCHAR(128) NOT NULL,
  occurred_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  read_at DATETIME NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_user_notification_source (recipient_user_id, source_type, source_id),
  KEY idx_user_notification_inbox (recipient_user_id, status, read_at, occurred_at, notification_id),
  KEY idx_user_notification_category (recipient_user_id, status, category, read_at),
  KEY idx_user_notification_project (project_id, recipient_user_id, occurred_at),
  CONSTRAINT fk_user_notification_recipient FOREIGN KEY (recipient_user_id) REFERENCES users(user_id) ON DELETE CASCADE,
  CONSTRAINT chk_user_notification_category CHECK (category IN (
    'CRITICAL_VALUE', 'CONSULTATION', 'BED', 'EXAM_COMPLETED', 'PENDING_REVIEW'
  )),
  CONSTRAINT chk_user_notification_severity CHECK (severity IN ('CRITICAL', 'WARNING', 'INFO')),
  CONSTRAINT chk_user_notification_status CHECK (status IN ('ACTIVE', 'DELETED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
