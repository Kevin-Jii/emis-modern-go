CREATE TABLE IF NOT EXISTS triage_timeout_rules (
  rule_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  triage_level_code VARCHAR(16) NOT NULL,
  triage_level_name VARCHAR(50) NOT NULL,
  timeout_minutes INT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status CHAR(1) NOT NULL DEFAULT '0',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_triage_timeout_project_level (project_id, triage_level_code),
  KEY idx_triage_timeout_project_status (project_id, status),
  KEY idx_triage_timeout_department (project_id, department_id),
  KEY idx_triage_timeout_owner (project_id, owner_user_id),
  CONSTRAINT fk_triage_timeout_project FOREIGN KEY (project_id) REFERENCES projects(project_id) ON DELETE CASCADE,
  CONSTRAINT chk_triage_timeout_minutes CHECK (timeout_minutes IS NULL OR timeout_minutes BETWEEN 1 AND 1440)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Existing projects receive the five levels used by the two legacy dialogs.
-- New projects can create missing rows through the version=0 PUT contract.
INSERT INTO triage_timeout_rules (
  project_id,
  triage_level_code,
  triage_level_name,
  timeout_minutes,
  department_id,
  owner_user_id,
  status,
  version
)
SELECT
  p.project_id,
  levels.level_code,
  levels.level_name,
  NULL,
  0,
  0,
  '0',
  1
FROM projects p
CROSS JOIN (
  SELECT '0' AS level_code, '一级' AS level_name
  UNION ALL SELECT '1', '二级'
  UNION ALL SELECT '2', '三级'
  UNION ALL SELECT '3', '四级a'
  UNION ALL SELECT '4', '四级b'
) levels
LEFT JOIN triage_timeout_rules existing
  ON existing.project_id = p.project_id
 AND existing.triage_level_code = levels.level_code
WHERE existing.rule_id IS NULL;
